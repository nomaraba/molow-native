// Package audio provides KaSaW's hybrid molo AudioProvider: Monochrome FLAC
// has priority when available, and ytm-go serves as the lower-quality fallback
// stream when FLAC is unavailable, unverified, or fails to open.
package audio

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/dlcuy22/molo/core"
	"github.com/dlcuy22/molo/decode"
	"github.com/dlcuy22/molo/meta"
	"github.com/dlcuy22/molo/provider"
	"github.com/dlcuy22/molo/stream"
	dltag "github.com/dlcuy22/tag"

	"kasaw/internal/model"
	"kasaw/internal/monochrome"
	"kasaw/internal/netclient"
	"kasaw/internal/trackcache"
	"kasaw/internal/ytm"
)

const (
	maxPlayAttempts    = 3
	maxStreamFileBytes = 1 << 30
	// ytmChunkBytes bounds each ranged GET so googlevideo does not throttle
	// open-ended "bytes=0-" requests to ~32 KiB/s on long streams.
	ytmChunkBytes int64 = 8 << 20
)

// HybridProvider implements provider.AudioProvider for both "ytm:" and "mono:" refs.
// For any track, Monochrome lossless FLAC is attempted first; when unavailable,
// unverified, rate-limited, or failing before first audio byte, playback falls
// back seamlessly to ytm-go audio streaming (Opus/WebM or AAC/M4A).
type HybridProvider struct {
	mono    *monochrome.Client
	ytm     *ytm.Client
	cache   *trackcache.Store
	tracker *trackcache.StreamTracker
	log     *slog.Logger

	mu               sync.RWMutex
	tracks           map[string]model.Track
	onSourceResolved func(ref string, q model.StreamQuality)
	ytmResolve       func(ctx context.Context, videoID string) (streamURL, codec, ext string, err error)
}

// NewHybridProvider constructs a HybridProvider wired to Monochrome, YTM, and trackcache.
func NewHybridProvider(mono *monochrome.Client, ytmClient *ytm.Client, cache *trackcache.Store, tracker *trackcache.StreamTracker) *HybridProvider {
	return &HybridProvider{
		mono:    mono,
		ytm:     ytmClient,
		cache:   cache,
		tracker: tracker,
		tracks:  make(map[string]model.Track),
	}
}

// SetOnSourceResolved registers a callback notified when a track's active audio
// source (Monochrome FLAC vs YTM Audio) is resolved.
func (p *HybridProvider) SetOnSourceResolved(fn func(ref string, q model.StreamQuality)) {
	p.mu.Lock()
	p.onSourceResolved = fn
	p.mu.Unlock()
}

func (p *HybridProvider) emitSource(ref string, q model.StreamQuality) {
	p.mu.RLock()
	fn := p.onSourceResolved
	p.mu.RUnlock()
	if fn != nil {
		fn(ref, q)
	}
}

// PutTrack stores metadata used during Monochrome matching and molo Meta construction.
func (p *HybridProvider) PutTrack(t model.Track) {
	if t.Ref == "" {
		return
	}
	p.mu.Lock()
	p.tracks[t.Ref] = t
	p.mu.Unlock()
}

// TrackByRef returns cached track metadata from this provider, Monochrome, or YTM.
func (p *HybridProvider) TrackByRef(ref string) (model.Track, bool) {
	p.mu.RLock()
	tr, ok := p.tracks[ref]
	p.mu.RUnlock()
	if ok {
		return tr, true
	}
	if p.ytm != nil {
		if tr, ok := p.ytm.TrackByRef(ref); ok {
			return tr, true
		}
	}
	if p.mono != nil {
		if tr, ok := p.mono.TrackByRef(ref); ok {
			return tr, true
		}
	}
	return model.Track{}, false
}

func (p *HybridProvider) Name() string { return "KaSaW" }

func (p *HybridProvider) Match(ref string) bool {
	return strings.HasPrefix(ref, ytm.RefPrefix) || strings.HasPrefix(ref, monochrome.RefPrefix)
}

func (p *HybridProvider) Open(ctx context.Context, ref string) (provider.Source, error) {
	if err := ctx.Err(); err != nil {
		return provider.Source{}, err
	}
	scheme, nativeID, ok := model.ParseRef(ref)
	if !ok {
		return provider.Source{}, fmt.Errorf("kasaw: invalid ref %q", ref)
	}

	tr, _ := p.TrackByRef(ref)
	baseMeta := buildMeta(ref, tr)

	// Fast path: already cached as FLAC on disk.
	flacKey := cacheKey("flac", ref)
	if p.cache != nil {
		if rc, _, hit := p.cache.Get(flacKey); hit {
			p.emitSource(ref, model.StreamQuality{
				Source:   model.SourceMonochrome,
				Codec:    "flac",
				Lossless: true,
				Label:    "Monochrome FLAC",
			})
			return cachedSource(baseMeta, rc, "flac"), nil
		}
	}

	// Attempt 1: Monochrome FLAC priority.
	if p.mono != nil {
		var monoID string
		switch scheme {
		case "mono":
			monoID = nativeID
		case "ytm":
			if tr.Title == "" && p.ytm != nil {
				if loaded, err := p.ytm.LoadSong(ctx, nativeID); err == nil {
					tr = loaded
					baseMeta = buildMeta(ref, tr)
				}
			}
			if matched, found := p.mono.MatchTrack(ctx, tr.Title, tr.Artist, tr.BestDuration(), tr.ISRC); found {
				monoID = matched.ID
			}
		}
		if monoID != "" {
			if src, ok := p.tryOpenMonochrome(ctx, ref, flacKey, monoID, baseMeta); ok {
				return src, nil
			}
		}
	}

	// Fast path: lower-quality YTM cache hit.
	ytmKey := cacheKey("ytm", ref)
	if p.cache != nil {
		if rc, _, hit := p.cache.Get(ytmKey); hit {
			p.emitSource(ref, model.StreamQuality{
				Source:   model.SourceYTM,
				Codec:    "opus",
				Lossless: false,
				Label:    "YTM Audio",
			})
			return cachedSource(baseMeta, rc, "opus"), nil
		}
	}

	// Attempt 2: YTM lower-quality audio fallback.
	if p.ytm != nil {
		var videoID string
		switch scheme {
		case "ytm":
			videoID = nativeID
		case "mono":
			if tr.Title != "" {
				if results, err := p.ytm.SearchTracks(ctx, strings.TrimSpace(tr.Artist+" "+tr.Title)); err == nil && len(results) > 0 {
					videoID = results[0].ID
				}
			}
		}
		if videoID != "" {
			return p.openYTM(ctx, ref, ytmKey, videoID, baseMeta)
		}
	}

	return provider.Source{}, monochrome.ErrTrackUnavailable
}

func (p *HybridProvider) tryOpenMonochrome(ctx context.Context, ref, key, monoID string, baseMeta meta.Meta) (provider.Source, bool) {
	srvURL, streamURL, rid, err := p.mono.ResolveStreamURL(ctx, monoID, "")
	if err != nil {
		return provider.Source{}, false
	}

	baseMeta.Container = "flac"
	baseMeta.Codec = "flac"
	baseMeta.Source = "Monochrome"

	buf := trackcache.NewStreamBuffer(key, p.cache, p.log)
	buf.SetExt(".flac")
	if p.tracker != nil {
		p.tracker.Track(ref, buf)
	}

	var startOnce sync.Once
	start := func(stop <-chan struct{}) {
		startOnce.Do(func() {
			if err := buf.InitFile(); err != nil {
				buf.Finish(err)
				return
			}
			go func() {
				err := p.downloadMonochrome(ctx, stop, monoID, srvURL, streamURL, rid, buf)
				buf.Finish(err)
			}()
		})
	}

	// Start downloading immediately and wait only briefly for leading header/magic
	// so non-FLAC / 404 responses can fall back cleanly to YTM before molo commits.
	start(nil)
	p.emitSource(ref, model.StreamQuality{
		Source:   model.SourceMonochrome,
		Codec:    "flac",
		Lossless: true,
		Label:    "Monochrome FLAC",
	})

	return p.buildProgressiveSource(ctx, baseMeta, buf, start), true
}

func (p *HybridProvider) downloadMonochrome(parent context.Context, stop <-chan struct{}, monoID, srvURL, streamURL, rid string, buf *trackcache.StreamBuffer) error {
	dlCtx, cancel := withStop(parent, stop)
	defer cancel()

	failedRID := ""
	var lastErr error
	for attempt := 0; attempt < maxPlayAttempts; attempt++ {
		if err := dlCtx.Err(); err != nil {
			return err
		}
		if attempt > 0 {
			var err error
			srvURL, streamURL, rid, err = p.mono.ResolveStreamURL(dlCtx, monoID, failedRID)
			if err != nil {
				return err
			}
		}
		started := time.Now()
		err := p.streamHTTPIntoBuffer(dlCtx, streamURL, p.mono.StreamHTTP(), buf, true, false, func(ok bool) {
			p.mono.ReportPlay(srvURL, rid, ok, time.Since(started).Milliseconds(), ok)
		})
		if err == nil {
			return nil
		}
		if errors.Is(err, context.Canceled) {
			return err
		}
		lastErr = err
		if written, _, _, _ := buf.Progress(); written > 0 || rid == "" {
			return err
		}
		failedRID = rid
	}
	if lastErr == nil {
		lastErr = monochrome.ErrTrackUnavailable
	}
	return lastErr
}

func (p *HybridProvider) openYTM(ctx context.Context, ref, key, videoID string, baseMeta meta.Meta) (provider.Source, error) {
	resolveFn := p.ytmResolve
	if resolveFn == nil {
		if p.ytm == nil {
			return provider.Source{}, monochrome.ErrTrackUnavailable
		}
		resolveFn = p.ytm.ResolveAudioStream
	}
	streamURL, codec, ext, err := resolveFn(ctx, videoID)
	if err != nil {
		return provider.Source{}, err
	}

	baseMeta.Container = strings.TrimPrefix(ext, ".")
	baseMeta.Codec = codec
	baseMeta.Source = "YTM"

	buf := trackcache.NewStreamBuffer(key, p.cache, p.log)
	buf.SetExt(ext)
	if p.tracker != nil {
		p.tracker.Track(ref, buf)
	}

	var startOnce sync.Once
	start := func(stop <-chan struct{}) {
		startOnce.Do(func() {
			if err := buf.InitFile(); err != nil {
				buf.Finish(err)
				return
			}
			go func() {
				dlCtx, cancel := withStop(ctx, stop)
				defer cancel()
				// Bounded 8 MiB Range chunks avoid googlevideo's open-ended ~32 KiB/s throttle.
				err := p.streamYTMChunked(dlCtx, streamURL, p.ytm.StreamHTTP(), buf)
				buf.Finish(err)
			}()
		})
	}

	p.emitSource(ref, model.StreamQuality{
		Source:   model.SourceYTM,
		Codec:    codec,
		Lossless: false,
		Label:    "YTM Audio",
	})

	// Fast-start only for WebM/Opus; AAC/M4A waits for the complete file so
	// container index reads never stall or stutter on a growing body.
	if codec == "opus" {
		return p.buildYTMOpusSource(ctx, baseMeta, buf, start), nil
	}
	return p.buildWaitSource(ctx, baseMeta, buf, start), nil
}

func (p *HybridProvider) buildYTMOpusSource(ctx context.Context, baseMeta meta.Meta, buf *trackcache.StreamBuffer, start func(<-chan struct{})) provider.Source {
	src := provider.Source{
		Meta: baseMeta,
		Opener: func(stop <-chan struct{}) (decode.Decoder, error) {
			start(stop)
			r, err := buf.Reader()
			if err != nil {
				return nil, err
			}
			dec, err := decode.NewWebMOpusFactory().OpenReader(r)
			if err != nil {
				_ = r.Close()
				return nil, err
			}
			buf.MarkVerified()
			return wrapClosingDecoder(dec, r), nil
		},
		Upgrade: func(uctx context.Context) (stream.Opener, error) {
			start(nil)
			if err := buf.Wait(uctx); err != nil {
				return nil, err
			}
			return func(<-chan struct{}) (decode.Decoder, error) {
				return openSeekableBufferDecoder(buf)
			}, nil
		},
	}
	attachProbe(&src, ctx, baseMeta, buf)
	return src
}

func (p *HybridProvider) buildWaitSource(ctx context.Context, baseMeta meta.Meta, buf *trackcache.StreamBuffer, start func(<-chan struct{})) provider.Source {
	src := provider.Source{
		Meta: baseMeta,
		Opener: func(stop <-chan struct{}) (decode.Decoder, error) {
			start(stop)
			if err := buf.WaitStop(ctx, stop); err != nil {
				return nil, err
			}
			return openSeekableBufferDecoder(buf)
		},
	}
	attachProbe(&src, ctx, baseMeta, buf)
	return src
}

func attachProbe(src *provider.Source, ctx context.Context, baseMeta meta.Meta, buf *trackcache.StreamBuffer) {
	if baseMeta.Stream.TotalFrames > 0 {
		src.Probe = func(core.DurationMode) (core.StreamInfo, error) {
			return baseMeta.Stream, nil
		}
		return
	}
	src.Probe = func(core.DurationMode) (core.StreamInfo, error) {
		if err := buf.Wait(ctx); err != nil {
			return core.StreamInfo{Format: core.CanonicalFormat, TotalFrames: -1}, err
		}
		dec, err := openSeekableBufferDecoder(buf)
		if err != nil {
			return core.StreamInfo{Format: core.CanonicalFormat, TotalFrames: -1}, err
		}
		info := dec.Info()
		_ = dec.Close()
		return info, nil
	}
}

func (p *HybridProvider) streamYTMChunked(ctx context.Context, streamURL string, hc *http.Client, buf *trackcache.StreamBuffer) error {
	var offset int64
	var total int64
	retries := 0
	chunk := make([]byte, 64<<10)

	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		end := offset + ytmChunkBytes - 1
		if total > 0 && end >= total {
			end = total - 1
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, streamURL, nil)
		if err != nil {
			return err
		}
		req.Header.Set("Range", fmt.Sprintf("bytes=%d-%d", offset, end))
		resp, err := hc.Do(req)
		if err != nil {
			if retries < 2 && ctx.Err() == nil && offset > 0 {
				retries++
				continue
			}
			return errors.New(netclient.SanitizeNetError(err))
		}
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			resp.Body.Close()
			return fmt.Errorf("stream returned %s", resp.Status)
		}

		isPartial := resp.StatusCode == http.StatusPartialContent
		var serverTotal int64
		if !isPartial {
			if offset > 0 {
				resp.Body.Close()
				return fmt.Errorf("stream ignored Range at offset %d", offset)
			}
			if resp.ContentLength > 0 {
				buf.SetTotal(resp.ContentLength)
			}
		} else if start, _, crTotal, ok := parseContentRange(resp.Header.Get("Content-Range")); ok {
			if start != offset {
				resp.Body.Close()
				return fmt.Errorf("unexpected range start %d, want %d", start, offset)
			}
			serverTotal = crTotal
			if serverTotal > 0 {
				buf.SetTotal(serverTotal)
			}
		}

		var chunkRead int64
		readErr := func() error {
			defer resp.Body.Close()
			for {
				n, rerr := resp.Body.Read(chunk)
				if n > 0 {
					if offset+chunkRead+int64(n) > maxStreamFileBytes {
						return fmt.Errorf("stream exceeds %d bytes", maxStreamFileBytes)
					}
					if werr := buf.Append(chunk[:n]); werr != nil {
						return werr
					}
					chunkRead += int64(n)
				}
				if rerr != nil {
					if errors.Is(rerr, io.EOF) {
						return nil
					}
					return rerr
				}
			}
		}()

		if readErr != nil {
			if isPartial && retries < 2 && ctx.Err() == nil && !errors.Is(readErr, context.Canceled) {
				offset += chunkRead
				retries++
				continue
			}
			return readErr
		}
		if !isPartial {
			return nil
		}
		if chunkRead == 0 {
			return io.ErrUnexpectedEOF
		}
		offset += chunkRead
		if total == 0 && serverTotal > 0 {
			total = serverTotal
		}
		if (total > 0 && offset >= total) || (total == 0 && chunkRead < ytmChunkBytes) {
			return nil
		}
		retries = 0
	}
}

func parseContentRange(hdr string) (start, end, total int64, ok bool) {
	hdr = strings.TrimSpace(hdr)
	if !strings.HasPrefix(hdr, "bytes ") {
		return 0, 0, 0, false
	}
	spec := strings.TrimSpace(strings.TrimPrefix(hdr, "bytes "))
	rng, totStr, found := strings.Cut(spec, "/")
	if !found {
		return 0, 0, 0, false
	}
	startStr, endStr, found := strings.Cut(rng, "-")
	if !found {
		return 0, 0, 0, false
	}
	s, err1 := strconv.ParseInt(strings.TrimSpace(startStr), 10, 64)
	e, err2 := strconv.ParseInt(strings.TrimSpace(endStr), 10, 64)
	if err1 != nil || err2 != nil || s < 0 || e < s {
		return 0, 0, 0, false
	}
	var t int64
	totStr = strings.TrimSpace(totStr)
	if totStr != "*" {
		tv, err := strconv.ParseInt(totStr, 10, 64)
		if err != nil || tv <= 0 {
			return 0, 0, 0, false
		}
		t = tv
	}
	return s, e, t, true
}

func (p *HybridProvider) buildProgressiveSource(ctx context.Context, baseMeta meta.Meta, buf *trackcache.StreamBuffer, start func(<-chan struct{})) provider.Source {
	src := provider.Source{
		Meta: baseMeta,
		Opener: func(stop <-chan struct{}) (decode.Decoder, error) {
			start(stop)
			r, err := buf.Reader()
			if err != nil {
				return nil, err
			}
			dec, err := decode.Default.OpenReader(r)
			if err != nil {
				_ = r.Close()
				return nil, err
			}
			buf.MarkVerified()
			return wrapProgressiveDecoder(dec, r, buf), nil
		},
		Upgrade: func(uctx context.Context) (stream.Opener, error) {
			start(nil)
			if err := buf.Wait(uctx); err != nil {
				return nil, err
			}
			return func(<-chan struct{}) (decode.Decoder, error) {
				return openSeekableBufferDecoder(buf)
			}, nil
		},
	}
	if baseMeta.Stream.TotalFrames > 0 {
		src.Probe = func(core.DurationMode) (core.StreamInfo, error) {
			return baseMeta.Stream, nil
		}
	} else {
		attachProbe(&src, ctx, baseMeta, buf)
	}
	return src
}

func (p *HybridProvider) streamHTTPIntoBuffer(
	ctx context.Context,
	streamURL string,
	hc *http.Client,
	buf *trackcache.StreamBuffer,
	requireFLAC bool,
	forceRange bool,
	report func(ok bool),
) error {
	var offset int64
	reported := false
	chunk := make([]byte, 64<<10)

	for retries := 0; ; {
		if err := ctx.Err(); err != nil {
			return err
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, streamURL, nil)
		if err != nil {
			return err
		}
		if offset > 0 {
			req.Header.Set("Range", fmt.Sprintf("bytes=%d-", offset))
		} else if forceRange {
			req.Header.Set("Range", "bytes=0-")
		}
		resp, err := hc.Do(req)
		if err != nil {
			if offset > 0 && retries < 2 && ctx.Err() == nil {
				retries++
				continue
			}
			return errors.New(netclient.SanitizeNetError(err))
		}
		if resp.StatusCode == http.StatusUnauthorized {
			resp.Body.Close()
			if requireFLAC && p.mono != nil {
				p.mono.ClearSession()
			}
			return monochrome.ErrSessionRequired
		}
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			resp.Body.Close()
			return fmt.Errorf("stream returned %s", resp.Status)
		}
		if offset > 0 && resp.StatusCode != http.StatusPartialContent {
			resp.Body.Close()
			return fmt.Errorf("stream resume ignored Range at offset %d", offset)
		}
		if offset == 0 && resp.ContentLength > 0 {
			buf.SetTotal(resp.ContentLength)
		}

		streamErr := func() error {
			defer resp.Body.Close()
			var headerBuf [4]byte
			headerLen := 0
			for {
				n, rerr := resp.Body.Read(chunk)
				if n > 0 {
					if offset == 0 && !reported && requireFLAC {
						need := 4 - headerLen
						copyN := min(need, n)
						copy(headerBuf[headerLen:], chunk[:copyN])
						headerLen += copyN
						if headerLen == 4 {
							if !bytes.Equal(headerBuf[:], []byte("fLaC")) {
								if report != nil {
									report(false)
								}
								return errors.New("stream is not FLAC")
							}
							reported = true
							if report != nil {
								report(true)
							}
						}
					} else if offset == 0 && !reported {
						reported = true
						if report != nil {
							report(true)
						}
					}
					offset += int64(n)
					if offset > maxStreamFileBytes {
						return fmt.Errorf("stream exceeds %d bytes", maxStreamFileBytes)
					}
					if werr := buf.Append(chunk[:n]); werr != nil {
						return werr
					}
				}
				if rerr != nil {
					if errors.Is(rerr, io.EOF) {
						if requireFLAC && offset < 4 && !reported {
							if report != nil {
								report(false)
							}
							return errors.New("stream is not FLAC")
						}
						return nil
					}
					return rerr
				}
			}
		}()

		if streamErr == nil {
			return nil
		}
		if offset > 0 && retries < 2 && ctx.Err() == nil && !errors.Is(streamErr, context.Canceled) {
			retries++
			continue
		}
		return streamErr
	}
}

func cachedSource(baseMeta meta.Meta, rc io.ReadSeekCloser, codec string) provider.Source {
	baseMeta.Codec = codec
	baseMeta.Container = codec
	return provider.Source{
		Meta: baseMeta,
		Opener: func(<-chan struct{}) (decode.Decoder, error) {
			dec, err := openSeekableContainer(rc)
			if err != nil {
				_ = rc.Close()
				return nil, err
			}
			return wrapClosingDecoder(dec, rc), nil
		},
		Probe: func(core.DurationMode) (core.StreamInfo, error) {
			if baseMeta.Stream.TotalFrames > 0 {
				return baseMeta.Stream, nil
			}
			dec, err := openSeekableContainer(rc)
			if err != nil {
				return core.StreamInfo{Format: core.CanonicalFormat, TotalFrames: -1}, err
			}
			info := dec.Info()
			_ = dec.Close()
			return info, nil
		},
	}
}

func buildMeta(ref string, tr model.Track) meta.Meta {
	m := meta.Meta{
		Path: ref,
		Tags: meta.Tags{
			Title:  tr.Title,
			Artist: tr.Artist,
			Album:  tr.Album,
		},
	}
	if d := tr.BestDuration(); d > 0 {
		m.Stream = core.StreamInfo{
			Format:      core.CanonicalFormat,
			TotalFrames: int64(d.Seconds() * float64(core.CanonicalFormat.Rate)),
		}
	}
	return m
}

func withStop(parent context.Context, stop <-chan struct{}) (context.Context, context.CancelFunc) {
	if parent == nil {
		parent = context.Background()
	}
	ctx, cancel := context.WithCancel(parent)
	if stop != nil {
		go func() {
			select {
			case <-stop:
				cancel()
			case <-ctx.Done():
			}
		}()
	}
	return ctx, cancel
}

func cacheKey(prefix, ref string) string {
	safe := strings.NewReplacer(":", "_", "/", "_", "\\", "_", "?", "_", "&", "_").Replace(ref)
	return prefix + "_" + safe
}

// ReadLocalTrackTags reads embedded metadata and cover art from a local audio file
// using github.com/dlcuy22/tag.
func ReadLocalTrackTags(path string) (model.Track, []byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return model.Track{}, nil, err
	}
	defer f.Close()

	m, err := dltag.ReadFrom(f)
	if err != nil {
		return model.Track{}, nil, err
	}
	title := strings.TrimSpace(m.Title())
	if title == "" {
		title = filepath.Base(path)
	}
	var cover []byte
	if pic := m.Picture(); pic != nil && len(pic.Data) > 0 {
		cover = pic.Data
	}
	return model.Track{
		ID:     path,
		Ref:    path,
		Title:  title,
		Artist: strings.TrimSpace(m.Artist()),
		Album:  strings.TrimSpace(m.Album()),
	}, cover, nil
}
