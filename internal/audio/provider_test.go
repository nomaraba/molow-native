package audio

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/dlcuy22/molo"
	"github.com/dlcuy22/molo/provider"

	"kasaw/internal/model"
	"kasaw/internal/monochrome"
	"kasaw/internal/trackcache"
	"kasaw/internal/ytm"
)

func TestProgressiveStreamAndUpgrade(t *testing.T) {
	flacBytes, err := os.ReadFile("../../testdata/sine_stereo_48k.flac")
	if err != nil {
		t.Fatalf("read test flac: %v", err)
	}
	releaseTail := make(chan struct{})
	var closeOnce sync.Once
	defer closeOnce.Do(func() { close(releaseTail) })

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasPrefix(r.URL.Path, "/v2/play/"):
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]string{
				"url": "/progressive.flac",
				"rid": "rid-prog",
			})
		case r.URL.Path == "/progressive.flac":
			w.Header().Set("Content-Type", "audio/flac")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(flacBytes[:12*1024])
			if fl, ok := w.(http.Flusher); ok {
				fl.Flush()
			}
			<-releaseTail
			_, _ = w.Write(flacBytes[12*1024:])
		case r.URL.Path == "/v2/report/rid-prog":
			w.WriteHeader(http.StatusNoContent)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	monoClient := monochrome.NewTestClient(srv.URL)
	cache, err := trackcache.Open(t.TempDir(), 16<<20)
	if err != nil {
		t.Fatalf("trackcache.Open: %v", err)
	}
	prov := NewHybridProvider(monoClient, nil, cache, trackcache.NewStreamTracker(nil))
	prov.PutTrack(model.Track{
		ID:       "prog-1",
		Ref:      monochrome.RefPrefix + "prog-1",
		Title:    "Progressive Track",
		Artist:   "Stream Tester",
		Duration: 250 * time.Millisecond,
	})

	pl, err := molo.New(
		molo.WithBackend("fake"),
		molo.WithProviders(prov, provider.LocalAudio{}),
	)
	if err != nil {
		t.Fatalf("molo.New: %v", err)
	}
	defer pl.Close()

	if err := pl.Play(monochrome.RefPrefix + "prog-1"); err != nil {
		t.Fatalf("Play: %v", err)
	}

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if pl.Snapshot().State == molo.Playing {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if pl.Snapshot().State != molo.Playing {
		t.Fatalf("expected Playing before download completed, got %v", pl.Snapshot().State)
	}

	closeOnce.Do(func() { close(releaseTail) })
	upgraded := false
	var seenEvents []string
	deadline = time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) && !upgraded {
		select {
		case ev := <-pl.Events():
			seenEvents = append(seenEvents, fmt.Sprintf("%T:%+v", ev, ev))
			if f, ok := ev.(molo.Failed); ok {
				t.Fatalf("unexpected playback failure: %v", f.Err)
			}
			if sw, ok := ev.(molo.Swapped); ok && sw.Kind == "decoder" {
				upgraded = true
			}
		default:
			if cache.Has(cacheKey("flac", monochrome.RefPrefix+"prog-1")) {
				upgraded = true
			}
			time.Sleep(10 * time.Millisecond)
		}
	}
	if !upgraded {
		t.Fatalf("expected seamless decoder upgrade or cache promotion; events=%v state=%v", seenEvents, pl.Snapshot().State)
	}
}

func TestHybridProviderFallbackAndPriority(t *testing.T) {
	flacBytes, err := os.ReadFile("../../testdata/sine_stereo_48k.flac")
	if err != nil {
		t.Fatalf("read test flac: %v", err)
	}

	var mode int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/catalog/search/tracks":
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"tracks": []map[string]any{
					{
						"id":          "m1",
						"trackId":     "m1",
						"title":       "Song One",
						"artistNames": []string{"Artist A"},
						"duration":    180000,
						"playable":    true,
					},
				},
			})
		case strings.HasPrefix(r.URL.Path, "/v2/play/"):
			if mode == 404 {
				http.NotFound(w, r)
				return
			}
			if mode == 401 {
				w.WriteHeader(http.StatusUnauthorized)
				_, _ = w.Write([]byte(`{"error":"SESSION_REQUIRED"}`))
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]string{"url": "/audio.flac", "rid": "r1"})
		case r.URL.Path == "/audio.flac":
			w.Header().Set("Content-Type", "audio/flac")
			http.ServeContent(w, r, "audio.flac", time.Unix(1, 0), bytes.NewReader(flacBytes))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	monoClient := monochrome.NewTestClient(srv.URL)
	ytmClient := ytm.NewClient()
	cache, err := trackcache.Open(t.TempDir(), 16<<20)
	if err != nil {
		t.Fatalf("trackcache.Open: %v", err)
	}
	prov := NewHybridProvider(monoClient, ytmClient, cache, trackcache.NewStreamTracker(nil))

	var resolved model.StreamQuality
	prov.SetOnSourceResolved(func(ref string, q model.StreamQuality) {
		resolved = q
	})

	ref := ytm.RefPrefix + "v1"
	prov.PutTrack(model.Track{
		ID:       "v1",
		Ref:      ref,
		Title:    "Song One",
		Artist:   "Artist A",
		Duration: 180 * time.Second,
	})

	// 1. Monochrome FLAC priority wins when available.
	mode = 200
	src, err := prov.Open(t.Context(), ref)
	if err != nil {
		t.Fatalf("Open priority: %v", err)
	}
	if src.Meta.Source != "Monochrome" || !resolved.Lossless {
		t.Fatalf("expected Monochrome FLAC priority, got meta=%+v resolved=%+v", src.Meta, resolved)
	}

	// 2. When Monochrome returns 404 or 401, Open falls back cleanly to YTM instead of returning ErrSessionRequired.
	prov.ytmResolve = func(_ context.Context, videoID string) (string, string, string, error) {
		if videoID != "v1" {
			t.Fatalf("unexpected fallback videoID %q", videoID)
		}
		return srv.URL + "/audio.flac", "opus", ".webm", nil
	}
	for _, code := range []int{404, 401} {
		mode = code
		resolved = model.StreamQuality{}
		src, err = prov.Open(t.Context(), ref)
		if err != nil {
			t.Fatalf("mode %d: expected YTM fallback to succeed, got %v", code, err)
		}
		if src.Meta.Source != "YTM" || resolved.Source != model.SourceYTM || resolved.Lossless {
			t.Fatalf("mode %d: expected YTM fallback, got meta=%+v resolved=%+v", code, src.Meta, resolved)
		}
	}
}

func TestBundledEffectsAndPresets(t *testing.T) {
	if _, err := RegisterBundledEffects(); err != nil {
		t.Fatalf("RegisterBundledEffects: %v", err)
	}
	presets, err := BundledEQPresets()
	if err != nil {
		t.Fatalf("BundledEQPresets: %v", err)
	}
	if len(presets) != 6 {
		t.Fatalf("expected 6 bundled EQ presets, got %d", len(presets))
	}
}
