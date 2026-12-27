// Package model defines the lightweight data structures shared across KaSaW's
// YTM guest catalog, Monochrome FLAC client, guest taste DB, home builder,
// audio engine, and MyGo UI.
package model

import (
	"strings"
	"time"
)

// StreamSource identifies which backend supplied the audio bytes for a track.
type StreamSource string

const (
	SourceMonochrome StreamSource = "monochrome"
	SourceYTM        StreamSource = "ytm"
	SourceLocal      StreamSource = "local"
)

// StreamQuality describes the resolved playback source and codec shown in the UI.
type StreamQuality struct {
	Source   StreamSource `json:"source"`
	Codec    string       `json:"codec"`
	Lossless bool         `json:"lossless"`
	Label    string       `json:"label"`
}

// Track holds normalized metadata for a YTM, Monochrome, or local audio track.
type Track struct {
	ID          string        `json:"id"`
	Ref         string        `json:"ref"`
	NativeID    string        `json:"nativeId,omitempty"`
	Title       string        `json:"title"`
	Artist      string        `json:"artist"`
	ArtistID    string        `json:"artistId,omitempty"`
	Album       string        `json:"album,omitempty"`
	AlbumID     string        `json:"albumId,omitempty"`
	AlbumArtist string        `json:"albumArtist,omitempty"`
	ArtworkURL  string        `json:"artworkUrl,omitempty"`
	CoverID     string        `json:"coverId,omitempty"`
	ImageURL    string        `json:"imageUrl,omitempty"`
	Duration    time.Duration `json:"duration,omitempty"`
	DurationMs  int64         `json:"durationMs,omitempty"`
	ISRC        string        `json:"isrc,omitempty"`
	Genre       string        `json:"genre,omitempty"`
	Year        int           `json:"year,omitempty"`
	TrackNum    int           `json:"trackNum,omitempty"`
	Explicit    bool          `json:"explicit,omitempty"`
	Liked       bool          `json:"liked,omitempty"`
}

// BestImage returns the preferred cover URL for display.
func (t Track) BestImage() string {
	if t.ArtworkURL != "" {
		return t.ArtworkURL
	}
	return t.ImageURL
}

// BestDuration returns Duration, falling back to DurationMs.
func (t Track) BestDuration() time.Duration {
	if t.Duration > 0 {
		return t.Duration
	}
	if t.DurationMs > 0 {
		return time.Duration(t.DurationMs) * time.Millisecond
	}
	return 0
}

// Album represents a release shown on HomePage shelves or album views.
type Album struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Artist     string `json:"artist"`
	ArtistID   string `json:"artistId,omitempty"`
	Year       int    `json:"year,omitempty"`
	CoverID    string `json:"coverId,omitempty"`
	ImageURL   string `json:"imageUrl,omitempty"`
	TrackCount int    `json:"trackCount,omitempty"`
}

// Artist represents an artist card on HomePage shelves or artist views.
type Artist struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	BrowseID    string `json:"browseId,omitempty"`
	CoverID     string `json:"coverId,omitempty"`
	ImageURL    string `json:"imageUrl,omitempty"`
	Subscribers string `json:"subscribers,omitempty"`
}

// Playlist represents a YTM playlist/mix tile on HomePage shelves.
type Playlist struct {
	ID         string   `json:"id"`
	Name       string   `json:"name"`
	Subtitle   string   `json:"subtitle,omitempty"`
	RemoteID   string   `json:"remoteId,omitempty"`
	CoverID    string   `json:"coverId,omitempty"`
	CoverIDs   []string `json:"coverIds,omitempty"`
	ImageURL   string   `json:"imageUrl,omitempty"`
	TrackCount int      `json:"trackCount,omitempty"`
}

// SpeedItem is one square tile on a speed-dial or recently-played shelf.
type SpeedItem struct {
	Title    string    `json:"title"`
	ImageURL string    `json:"imageUrl,omitempty"`
	Track    *Track    `json:"track,omitempty"`
	Album    *Album    `json:"album,omitempty"`
	Playlist *Playlist `json:"playlist,omitempty"`
}

// Shelf is one horizontal row on HomePage.
type Shelf struct {
	ID         string      `json:"id"`
	Title      string      `json:"title"`
	Subtitle   string      `json:"subtitle,omitempty"`
	Kind       string      `json:"kind"`             // "tracks" | "albums" | "artists" | "speeddial" | "playlists"
	Layout     string      `json:"layout,omitempty"` // "hero" | "speeddial" | "grid2" | "row" | ""
	PlayAll    bool        `json:"playAll,omitempty"`
	Ranked     bool        `json:"ranked,omitempty"`
	Tracks     []Track     `json:"tracks,omitempty"`
	Albums     []Album     `json:"albums,omitempty"`
	Artists    []Artist    `json:"artists,omitempty"`
	SpeedItems []SpeedItem `json:"speedItems,omitempty"`
	Playlists  []Playlist  `json:"playlists,omitempty"`
}

// Page holds the shelves returned by the HomePage recommendation builder.
type Page struct {
	Shelves      []Shelf `json:"shelves"`
	DirectFailed bool    `json:"directFailed,omitempty"`
	Continuation string  `json:"continuation,omitempty"`
}

// SkipEvent records an early-skipped track so recommendations avoid it.
type SkipEvent struct {
	Ref       string
	Artist    string
	SkippedAt int64
}

// TasteArtist summarizes listening affinity for one artist.
type TasteArtist struct {
	Name     string
	ArtistID string
	Plays    int
	Score    float64
	CoverID  string
	ImageURL string
}

// TasteGenre summarizes weighted listening affinity for one genre.
type TasteGenre struct {
	Name  string
	Plays int
	Score float64
}

// HomeTaste aggregates guest play history, likes, and early skips for HomePage shelves.
type HomeTaste struct {
	RecentTracks       []Track
	RecentAlbums       []Album
	MonthMostPlayed    []Track
	ForgottenFavorites []Track
	LikedTracks        []Track
	RankedTracks       []Track
	TrackScores        map[string]float64
	AvoidRefs          map[string]bool
	AvoidArtists       map[string]bool
	TopArtists         []TasteArtist
	TopGenres          []TasteGenre
	ArtistIDs          map[string]string
}

// IsAvoided reports whether a track or its artist should be excluded from recommendations.
func (t HomeTaste) IsAvoided(tr Track) bool {
	if t.AvoidRefs[tr.Ref] {
		return true
	}
	return tr.Artist != "" && t.AvoidArtists[strings.ToLower(strings.TrimSpace(tr.Artist))]
}

// ParseRef splits a "scheme:id" ref into prefix and native ID.
func ParseRef(ref string) (scheme, id string, ok bool) {
	s, rest, found := strings.Cut(ref, ":")
	if !found || s == "" || rest == "" {
		return "", "", false
	}
	switch s {
	case "http", "https", "file":
		return "", "", false
	}
	return s, rest, true
}
