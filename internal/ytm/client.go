// Package ytm wraps github.com/dlcuy22/ytm-go in guest (unauthenticated) mode
// for KaSaW's HomePage feed, search, artist/album/playlist browsing, Up Next
// radio, timed lyrics, and lower-quality audio fallback streaming.
package ytm

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	ytm "github.com/dlcuy22/ytm-go"

	"kasaw/internal/model"
	"kasaw/internal/netclient"
)

const (
	RefPrefix      = "ytm:"
	maxSearchItems = 25
)

// Client provides guest-only YouTube Music access with resilient HTTP transport.
type Client struct {
	raw        *ytm.Client
	apiHTTP    *http.Client
	streamHTTP *http.Client

	mu     sync.RWMutex
	tracks map[string]model.Track

	homeMu      sync.Mutex
	homeFetchMu sync.Mutex
	homeCache   *model.Page
	homeDeps    *homeDeps
	homeGenres  *genreCache
}

// NewClient constructs a guest-only YTM Client using KaSaW's resilient HTTP client.
func NewClient() *Client {
	apiHTTP := netclient.NewResilientHTTPClient(15 * time.Second)
	streamHTTP := netclient.NewResilientHTTPClient(0)
	raw := ytm.NewClientWithHTTP(apiHTTP)
	return &Client{
		raw:        raw,
		apiHTTP:    apiHTTP,
		streamHTTP: streamHTTP,
		tracks:     make(map[string]model.Track),
		homeGenres: newGenreCache(),
	}
}

// StreamHTTP returns the timeout-less HTTP client used for streaming audio bytes.
func (c *Client) StreamHTTP() *http.Client {
	return c.streamHTTP
}

// PutTrack caches track metadata keyed by ref.
func (c *Client) PutTrack(t model.Track) {
	if t.Ref == "" {
		return
	}
	c.mu.Lock()
	c.tracks[t.Ref] = t
	c.mu.Unlock()
}

// TrackByRef retrieves cached track metadata by ref.
func (c *Client) TrackByRef(ref string) (model.Track, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	t, ok := c.tracks[ref]
	return t, ok
}

// SearchTracks searches YouTube Music for playable audio tracks (excluding videos).
func (c *Client) SearchTracks(ctx context.Context, query string) ([]model.Track, error) {
	query = strings.TrimSpace(query)
	if query == "" {
		return nil, nil
	}
	res, err := c.raw.Search(ctx, query, "", false)
	if err != nil {
		return nil, errors.New(netclient.SanitizeNetError(err))
	}
	var out []model.Track
	seen := make(map[string]bool)
	for _, cat := range res.Categories {
		for _, item := range cat.Layout.Items {
			song, ok := asYTMSong(item)
			if !ok || song.Type == ytm.SongTypeVideo || seen[song.ID] {
				continue
			}
			seen[song.ID] = true
			tr := normalizeSong(song)
			c.PutTrack(tr)
			out = append(out, tr)
			if len(out) >= maxSearchItems {
				return out, nil
			}
		}
	}
	return out, nil
}

// UpNext fetches radio / AutoMix recommendations seeded from videoID.
func (c *Client) UpNext(ctx context.Context, videoID, continuation string) ([]model.Track, string, error) {
	var contPtr *string
	if continuation != "" {
		contPtr = &continuation
	}
	radio, err := c.raw.GetSongRadio(ctx, videoID, contPtr, nil)
	if err != nil {
		return nil, "", errors.New(netclient.SanitizeNetError(err))
	}
	out := make([]model.Track, 0, len(radio.Items))
	for _, song := range radio.Items {
		if song.ID == "" || song.Type == ytm.SongTypeVideo {
			continue
		}
		tr := normalizeSong(song)
		c.PutTrack(tr)
		out = append(out, tr)
	}
	return out, radio.Continuation, nil
}

// LoadSong fetches full metadata for one YTM track ID.
func (c *Client) LoadSong(ctx context.Context, videoID string) (model.Track, error) {
	song, err := c.raw.LoadSong(ctx, videoID)
	if err != nil {
		return model.Track{}, errors.New(netclient.SanitizeNetError(err))
	}
	tr := normalizeSong(*song)
	c.PutTrack(tr)
	return tr, nil
}

// LoadAlbum loads an album browse ID (MPREb_...) and its tracks.
func (c *Client) LoadAlbum(ctx context.Context, browseID string) (model.Album, []model.Track, error) {
	pl, err := c.raw.LoadPlaylist(ctx, browseID, nil, nil, nil, false)
	if err != nil {
		return model.Album{}, nil, errors.New(netclient.SanitizeNetError(err))
	}
	alb := normalizePlaylistAsAlbum(*pl)
	tracks := make([]model.Track, 0, len(pl.Items))
	for _, song := range pl.Items {
		if song.ID == "" {
			continue
		}
		tr := normalizeSong(song)
		if tr.Album == "" {
			tr.Album = alb.Name
		}
		if tr.AlbumID == "" {
			tr.AlbumID = alb.ID
		}
		if tr.ArtworkURL == "" {
			tr.ArtworkURL = alb.ImageURL
			tr.ImageURL = alb.ImageURL
		}
		c.PutTrack(tr)
		tracks = append(tracks, tr)
	}
	return alb, tracks, nil
}

// LoadPlaylist loads a playlist ID (VL... or PL...) and its tracks.
func (c *Client) LoadPlaylist(ctx context.Context, playlistID string) (model.Playlist, []model.Track, error) {
	pl, err := c.raw.LoadPlaylist(ctx, playlistID, nil, nil, nil, false)
	if err != nil {
		return model.Playlist{}, nil, errors.New(netclient.SanitizeNetError(err))
	}
	mp := model.Playlist{
		ID:         pl.ID,
		RemoteID:   pl.ID,
		Name:       pl.Name,
		Subtitle:   pl.Description,
		ImageURL:   thumbURL(pl.Thumbnail),
		TrackCount: len(pl.Items),
	}
	tracks := make([]model.Track, 0, len(pl.Items))
	for _, song := range pl.Items {
		if song.ID == "" {
			continue
		}
		tr := normalizeSong(song)
		c.PutTrack(tr)
		tracks = append(tracks, tr)
	}
	return mp, tracks, nil
}

// LoadArtist loads an artist profile and top shelves.
func (c *Client) LoadArtist(ctx context.Context, artistID string) (model.Artist, []model.Shelf, error) {
	art, err := c.raw.LoadArtist(ctx, artistID)
	if err != nil {
		return model.Artist{}, nil, errors.New(netclient.SanitizeNetError(err))
	}
	ma := model.Artist{
		ID:       art.ID,
		BrowseID: art.ID,
		Name:     art.Name,
		ImageURL: thumbURL(art.Thumbnail),
	}
	var shelves []model.Shelf
	for idx, layout := range art.Layouts {
		var tracks []model.Track
		var albums []model.Album
		for _, item := range layout.Items {
			if song, ok := asYTMSong(item); ok && song.Type != ytm.SongTypeVideo {
				tr := normalizeSong(song)
				c.PutTrack(tr)
				tracks = append(tracks, tr)
			} else if pl, ok := asYTMPlaylist(item); ok && pl.Type == ytm.PlaylistTypeAlbum {
				albums = append(albums, normalizePlaylistAsAlbum(pl))
			}
		}
		if len(tracks) > 0 {
			shelves = append(shelves, model.Shelf{
				ID:      fmt.Sprintf("artist_tracks_%d", idx),
				Title:   layout.Title,
				Kind:    "tracks",
				Layout:  "list",
				PlayAll: true,
				Tracks:  tracks,
			})
		} else if len(albums) > 0 {
			shelves = append(shelves, model.Shelf{
				ID:     fmt.Sprintf("artist_albums_%d", idx),
				Title:  layout.Title,
				Kind:   "albums",
				Layout: "row",
				Albums: albums,
			})
		}
	}
	return ma, shelves, nil
}

// TimedLyrics fetches YouTube Music lyrics for videoID if available.
func (c *Client) TimedLyrics(ctx context.Context, videoID string) (*ytm.Lyrics, error) {
	song, err := c.raw.LoadSong(ctx, videoID)
	if err != nil {
		return nil, errors.New(netclient.SanitizeNetError(err))
	}
	if song.LyricsBrowseID == "" {
		return nil, nil
	}
	lyr, err := c.raw.GetSongLyricsTimed(ctx, song.LyricsBrowseID)
	if err != nil {
		return nil, errors.New(netclient.SanitizeNetError(err))
	}
	return lyr, nil
}

// ResolveAudioStream resolves the best audio-only stream URL for videoID
// (preferring Opus/WebM, then AAC/M4A). Callers MUST send a Range header
// (e.g. "bytes=0-") when requesting googlevideo URLs.
func (c *Client) ResolveAudioStream(ctx context.Context, videoID string) (streamURL, codec, ext string, err error) {
	streams, err := c.raw.GetStream(ctx, videoID)
	if err != nil {
		return "", "", "", errors.New(netclient.SanitizeNetError(err))
	}
	f, ok := pickBestAudioFormat(streams)
	if !ok {
		return "", "", "", errors.New("no playable audio stream returned by YTM")
	}
	codecName, fileExt := formatCodecAndExt(f)
	return f.URL, codecName, fileExt, nil
}

func pickBestAudioFormat(streams *ytm.Streams) (ytm.StreamFormat, bool) {
	if streams == nil {
		return ytm.StreamFormat{}, false
	}
	var bestOpus *ytm.StreamFormat
	var bestAAC *ytm.StreamFormat
	for i := range streams.Formats {
		f := &streams.Formats[i]
		if f.URL == "" {
			continue
		}
		switch f.Codec {
		case ytm.CodecOpus:
			if bestOpus == nil || f.Bitrate > bestOpus.Bitrate {
				bestOpus = f
			}
		case ytm.CodecAAC:
			if bestAAC == nil || f.Bitrate > bestAAC.Bitrate {
				bestAAC = f
			}
		}
	}
	if bestOpus != nil {
		return *bestOpus, true
	}
	if bestAAC != nil {
		return *bestAAC, true
	}
	return streams.Best()
}

func formatCodecAndExt(f ytm.StreamFormat) (codec, ext string) {
	mime := strings.ToLower(f.MimeType)
	if f.Codec == ytm.CodecOpus || strings.Contains(mime, "webm") || strings.Contains(mime, "opus") {
		return "opus", ".webm"
	}
	if f.Codec == ytm.CodecAAC || strings.Contains(mime, "mp4") || strings.Contains(mime, "m4a") {
		return "aac", ".m4a"
	}
	return "audio", ".webm"
}

func normalizeSong(song ytm.Song) model.Track {
	artists := make([]string, 0, len(song.Artists))
	artistID := ""
	for _, a := range song.Artists {
		if a.Name != "" {
			artists = append(artists, a.Name)
		}
		if artistID == "" && a.ID != "" {
			artistID = a.ID
		}
	}
	album := ""
	albumID := ""
	if song.Album != nil {
		album = song.Album.Name
		albumID = song.Album.ID
	}
	img := thumbURL(song.Thumbnail)
	dur := time.Duration(song.DurationMs) * time.Millisecond
	return model.Track{
		ID:         song.ID,
		Ref:        RefPrefix + song.ID,
		NativeID:   song.ID,
		Title:      song.Name,
		Artist:     strings.Join(artists, ", "),
		ArtistID:   artistID,
		Album:      album,
		AlbumID:    albumID,
		ArtworkURL: img,
		ImageURL:   img,
		Duration:   dur,
		DurationMs: song.DurationMs,
		Explicit:   song.IsExplicit,
	}
}

func normalizePlaylistAsAlbum(pl ytm.Playlist) model.Album {
	artists := make([]string, 0, len(pl.Artists))
	artistID := ""
	for _, a := range pl.Artists {
		if a.Name != "" {
			artists = append(artists, a.Name)
		}
		if artistID == "" && a.ID != "" {
			artistID = a.ID
		}
	}
	return model.Album{
		ID:         pl.ID,
		Name:       pl.Name,
		Artist:     strings.Join(artists, ", "),
		ArtistID:   artistID,
		Year:       pl.Year,
		ImageURL:   thumbURL(pl.Thumbnail),
		TrackCount: pl.ItemCount,
	}
}

func normalizePlaylist(pl ytm.Playlist) model.Playlist {
	return model.Playlist{
		ID:         pl.ID,
		RemoteID:   pl.ID,
		Name:       pl.Name,
		Subtitle:   pl.Description,
		ImageURL:   thumbURL(pl.Thumbnail),
		TrackCount: pl.ItemCount,
	}
}

func thumbURL(tp *ytm.ThumbnailProvider) string {
	if tp == nil {
		return ""
	}
	if u := tp.GetThumbnailURL(ytm.ThumbnailQualityHigh); u != "" {
		return u
	}
	return tp.GetThumbnailURL(ytm.ThumbnailQualityLow)
}

func asYTMSong(item ytm.MediaItem) (ytm.Song, bool) {
	switch v := item.(type) {
	case *ytm.Song:
		if v == nil || v.ID == "" {
			return ytm.Song{}, false
		}
		return *v, true
	case ytm.Song:
		if v.ID == "" {
			return ytm.Song{}, false
		}
		return v, true
	default:
		return ytm.Song{}, false
	}
}

func asYTMPlaylist(item ytm.MediaItem) (ytm.Playlist, bool) {
	switch v := item.(type) {
	case *ytm.Playlist:
		if v == nil || v.ID == "" {
			return ytm.Playlist{}, false
		}
		return *v, true
	case ytm.Playlist:
		if v.ID == "" {
			return ytm.Playlist{}, false
		}
		return v, true
	default:
		return ytm.Playlist{}, false
	}
}
