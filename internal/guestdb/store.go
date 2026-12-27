// Package guestdb keeps a minimal pure-Go SQLite database for guest listening
// history, likes, early skips, and HomePage taste recommendations.
package guestdb

import (
	"database/sql"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	_ "github.com/ncruces/go-sqlite3/driver"

	"kasaw/internal/model"
)

const (
	tastePlayWindowDays      = 90
	tasteArtistWindowDays    = 30
	tasteSkipWindowDays      = 14
	tasteForgottenWindowDays = 21
	tasteDecayDays           = 14.0
	tasteLikeBoost           = 1.5
	tasteSkipArtistThreshold = 3
	tasteMostPlayedMax       = 32
)

const schemaSQL = `
CREATE TABLE IF NOT EXISTS tracks (
	ref TEXT PRIMARY KEY,
	id TEXT NOT NULL DEFAULT '',
	title TEXT NOT NULL DEFAULT '',
	artist TEXT NOT NULL DEFAULT '',
	artist_id TEXT NOT NULL DEFAULT '',
	album TEXT NOT NULL DEFAULT '',
	album_id TEXT NOT NULL DEFAULT '',
	image_url TEXT NOT NULL DEFAULT '',
	duration_ms INTEGER NOT NULL DEFAULT 0,
	isrc TEXT NOT NULL DEFAULT '',
	genre TEXT NOT NULL DEFAULT '',
	updated_at INTEGER NOT NULL DEFAULT 0
);

CREATE TABLE IF NOT EXISTS play_events (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	ref TEXT NOT NULL,
	artist TEXT NOT NULL DEFAULT '',
	album TEXT NOT NULL DEFAULT '',
	played_at INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_play_events_played_at ON play_events(played_at DESC);
CREATE INDEX IF NOT EXISTS idx_play_events_ref ON play_events(ref);

CREATE TABLE IF NOT EXISTS liked_tracks (
	ref TEXT PRIMARY KEY,
	liked_at INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS skip_events (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	ref TEXT NOT NULL,
	artist TEXT NOT NULL DEFAULT '',
	skipped_at INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_skip_events_skipped_at ON skip_events(skipped_at DESC);
`

// Store wraps the lightweight 4-table guest SQLite database.
type Store struct {
	db *sql.DB
}

// Open opens (or creates) the guest database at path, or ":memory:" for tests.
func Open(path string) (*Store, error) {
	if path == "" {
		return nil, errors.New("guestdb: empty path")
	}
	if path != ":memory:" {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return nil, fmt.Errorf("guestdb: mkdir: %w", err)
		}
	}
	dsn := path
	if path != ":memory:" {
		dsn = "file:" + path
	}
	db, err := sql.Open("sqlite3", dsn)
	if err != nil {
		return nil, fmt.Errorf("guestdb: open: %w", err)
	}
	db.SetMaxOpenConns(1)

	if path != ":memory:" {
		if _, err := db.Exec(`PRAGMA journal_mode=WAL;`); err != nil {
			_ = db.Close()
			return nil, fmt.Errorf("guestdb: wal: %w", err)
		}
	}
	if _, err := db.Exec(`PRAGMA busy_timeout=5000;`); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("guestdb: busy_timeout: %w", err)
	}
	if _, err := db.Exec(schemaSQL); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("guestdb: schema: %w", err)
	}
	return &Store{db: db}, nil
}

// Close closes the underlying database connection.
func (s *Store) Close() error {
	if s == nil || s.db == nil {
		return nil
	}
	return s.db.Close()
}

// UpsertTrack inserts or refreshes track metadata keyed by ref.
func (s *Store) UpsertTrack(t model.Track) error {
	if s == nil || t.Ref == "" {
		return nil
	}
	img := safeImageURL(t.BestImage())
	durMs := t.DurationMs
	if durMs <= 0 && t.Duration > 0 {
		durMs = t.Duration.Milliseconds()
	}
	_, err := s.db.Exec(
		`INSERT INTO tracks (ref, id, title, artist, artist_id, album, album_id, image_url, duration_ms, isrc, genre, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		 ON CONFLICT(ref) DO UPDATE SET
			id = COALESCE(NULLIF(excluded.id, ''), tracks.id),
			title = COALESCE(NULLIF(excluded.title, ''), tracks.title),
			artist = COALESCE(NULLIF(excluded.artist, ''), tracks.artist),
			artist_id = COALESCE(NULLIF(excluded.artist_id, ''), tracks.artist_id),
			album = COALESCE(NULLIF(excluded.album, ''), tracks.album),
			album_id = COALESCE(NULLIF(excluded.album_id, ''), tracks.album_id),
			image_url = COALESCE(NULLIF(excluded.image_url, ''), tracks.image_url),
			duration_ms = CASE WHEN excluded.duration_ms > 0 THEN excluded.duration_ms ELSE tracks.duration_ms END,
			isrc = COALESCE(NULLIF(excluded.isrc, ''), tracks.isrc),
			genre = COALESCE(NULLIF(excluded.genre, ''), tracks.genre),
			updated_at = excluded.updated_at`,
		t.Ref, t.ID, t.Title, t.Artist, t.ArtistID, t.Album, t.AlbumID, img, durMs, t.ISRC, t.Genre, time.Now().Unix(),
	)
	return err
}

// RecordPlay saves track metadata and records one play event.
func (s *Store) RecordPlay(t model.Track, at time.Time) error {
	if s == nil || t.Ref == "" {
		return nil
	}
	if at.IsZero() {
		at = time.Now()
	}
	if err := s.UpsertTrack(t); err != nil {
		return err
	}
	_, err := s.db.Exec(
		`INSERT INTO play_events (ref, artist, album, played_at) VALUES (?, ?, ?, ?)`,
		t.Ref, strings.TrimSpace(t.Artist), strings.TrimSpace(t.Album), at.Unix(),
	)
	return err
}

// RecordSkip records an early skip and prunes skips older than the skip window.
func (s *Store) RecordSkip(ref, artist string, at time.Time) error {
	if s == nil || ref == "" {
		return nil
	}
	if at.IsZero() {
		at = time.Now()
	}
	unix := at.Unix()
	if _, err := s.db.Exec(
		`INSERT INTO skip_events (ref, artist, skipped_at) VALUES (?, ?, ?)`,
		ref, strings.TrimSpace(artist), unix,
	); err != nil {
		return fmt.Errorf("guestdb: record skip: %w", err)
	}
	cutoff := unix - int64(tasteSkipWindowDays*86400)
	_, _ = s.db.Exec(`DELETE FROM skip_events WHERE skipped_at < ?`, cutoff)
	return nil
}

// ToggleLike flips the liked status for a track and returns the new state.
func (s *Store) ToggleLike(t model.Track) (bool, error) {
	if s == nil || t.Ref == "" {
		return false, nil
	}
	if err := s.UpsertTrack(t); err != nil {
		return false, err
	}
	if s.IsLiked(t.Ref) {
		if _, err := s.db.Exec(`DELETE FROM liked_tracks WHERE ref = ?`, t.Ref); err != nil {
			return false, err
		}
		return false, nil
	}
	if _, err := s.db.Exec(
		`INSERT OR REPLACE INTO liked_tracks (ref, liked_at) VALUES (?, ?)`,
		t.Ref, time.Now().Unix(),
	); err != nil {
		return false, err
	}
	return true, nil
}

// IsLiked reports whether ref is in liked_tracks.
func (s *Store) IsLiked(ref string) bool {
	if s == nil || ref == "" {
		return false
	}
	var one int
	err := s.db.QueryRow(`SELECT 1 FROM liked_tracks WHERE ref = ?`, ref).Scan(&one)
	return err == nil
}

// LikedRefs returns the set of all liked track refs.
func (s *Store) LikedRefs() map[string]bool {
	out := make(map[string]bool)
	if s == nil {
		return out
	}
	rows, err := s.db.Query(`SELECT ref FROM liked_tracks`)
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var ref string
		if rows.Scan(&ref) == nil && ref != "" {
			out[ref] = true
		}
	}
	return out
}

// HomeTaste computes guest play history, likes, skips, top artists, top genres,
// and forgotten favorites using the same decay weighting as molow/Mochy-Desktop.
func (s *Store) HomeTaste(now time.Time) (model.HomeTaste, error) {
	out := model.HomeTaste{
		TrackScores:  make(map[string]float64),
		AvoidRefs:    make(map[string]bool),
		AvoidArtists: make(map[string]bool),
		ArtistIDs:    make(map[string]string),
	}
	if s == nil {
		return out, nil
	}
	if now.IsZero() {
		now = time.Now()
	}

	if err := s.loadSkips(now, &out); err != nil {
		return model.HomeTaste{}, err
	}
	if err := s.loadArtistIDs(&out); err != nil {
		return model.HomeTaste{}, err
	}

	liked, err := s.loadLikedTracks()
	if err != nil {
		return model.HomeTaste{}, err
	}
	out.LikedTracks = liked

	type trackAgg struct {
		track      model.Track
		score      float64
		monthPlays int
		lastAt     int64
	}
	aggs := make(map[string]*trackAgg)
	ensureAgg := func(tr model.Track) *trackAgg {
		if a, ok := aggs[tr.Ref]; ok {
			if a.track.Title == "" && tr.Title != "" {
				a.track.Title = tr.Title
			}
			if a.track.Artist == "" && tr.Artist != "" {
				a.track.Artist = tr.Artist
			}
			if a.track.ArtistID == "" && tr.ArtistID != "" {
				a.track.ArtistID = tr.ArtistID
			}
			if a.track.Album == "" && tr.Album != "" {
				a.track.Album = tr.Album
			}
			if a.track.AlbumID == "" && tr.AlbumID != "" {
				a.track.AlbumID = tr.AlbumID
			}
			if a.track.ImageURL == "" && tr.ImageURL != "" {
				a.track.ImageURL = tr.ImageURL
				a.track.ArtworkURL = tr.ImageURL
			}
			if a.track.Genre == "" && tr.Genre != "" {
				a.track.Genre = tr.Genre
			}
			if a.track.DurationMs == 0 && tr.DurationMs > 0 {
				a.track.DurationMs = tr.DurationMs
				a.track.Duration = time.Duration(tr.DurationMs) * time.Millisecond
			}
			if tr.Liked {
				a.track.Liked = true
			}
			return a
		}
		a := &trackAgg{track: tr}
		aggs[tr.Ref] = a
		return a
	}

	artistScores := make(map[string]*model.TasteArtist)
	genreScores := make(map[string]*model.TasteGenre)
	recentAlbumSeen := make(map[string]bool)
	recentSeen := make(map[string]bool)

	nowUnix := now.Unix()
	playCutoff := nowUnix - int64(tastePlayWindowDays*86400)
	artistCutoff := nowUnix - int64(tasteArtistWindowDays*86400)
	monthStart := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location()).Unix()

	rows, err := s.db.Query(
		`SELECT e.ref,
		        COALESCE(t.id, ''),
		        COALESCE(t.title, ''),
		        COALESCE(NULLIF(t.artist, ''), e.artist),
		        COALESCE(t.artist_id, ''),
		        COALESCE(NULLIF(t.album, ''), e.album),
		        COALESCE(t.album_id, ''),
		        COALESCE(t.image_url, ''),
		        COALESCE(t.duration_ms, 0),
		        COALESCE(t.isrc, ''),
		        COALESCE(t.genre, ''),
		        e.played_at,
		        EXISTS(SELECT 1 FROM liked_tracks l WHERE l.ref = e.ref)
		 FROM play_events e
		 LEFT JOIN tracks t ON t.ref = e.ref
		 WHERE e.played_at >= ?
		 ORDER BY e.played_at DESC, e.id DESC`,
		playCutoff,
	)
	if err != nil {
		return model.HomeTaste{}, fmt.Errorf("guestdb: taste plays: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var (
			tr       model.Track
			playedAt int64
		)
		if err := rows.Scan(
			&tr.Ref, &tr.ID, &tr.Title, &tr.Artist, &tr.ArtistID,
			&tr.Album, &tr.AlbumID, &tr.ImageURL, &tr.DurationMs,
			&tr.ISRC, &tr.Genre, &playedAt, &tr.Liked,
		); err != nil {
			return model.HomeTaste{}, err
		}
		if tr.Ref == "" {
			continue
		}
		hydrateTrackDefaults(&tr)

		if tr.ArtistID != "" && tr.Artist != "" {
			out.ArtistIDs[strings.ToLower(tr.Artist)] = tr.ArtistID
		} else if tr.ArtistID == "" && tr.Artist != "" {
			tr.ArtistID = out.ArtistIDs[strings.ToLower(tr.Artist)]
		}

		if !recentSeen[tr.Ref] {
			recentSeen[tr.Ref] = true
			if len(out.RecentTracks) < 40 {
				out.RecentTracks = append(out.RecentTracks, tr)
			}
		}
		if tr.Album != "" && tr.Artist != "" {
			albKey := strings.ToLower(tr.Album) + "\x00" + strings.ToLower(tr.Artist)
			if !recentAlbumSeen[albKey] && len(out.RecentAlbums) < 15 {
				recentAlbumSeen[albKey] = true
				albID := tr.AlbumID
				if albID == "" {
					albID = tr.Album + "::" + tr.Artist
				}
				out.RecentAlbums = append(out.RecentAlbums, model.Album{
					ID:       albID,
					Name:     tr.Album,
					Artist:   tr.Artist,
					ArtistID: tr.ArtistID,
					ImageURL: tr.ImageURL,
				})
			}
		}

		ageDays := float64(max(0, nowUnix-playedAt)) / 86400.0
		w := math.Exp(-ageDays / tasteDecayDays)
		a := ensureAgg(tr)
		a.score += w
		if playedAt > a.lastAt {
			a.lastAt = playedAt
		}
		if playedAt >= monthStart {
			a.monthPlays++
		}

		if tr.Artist != "" && playedAt >= artistCutoff && !out.AvoidArtists[strings.ToLower(tr.Artist)] {
			key := strings.ToLower(tr.Artist)
			ta, ok := artistScores[key]
			if !ok {
				ta = &model.TasteArtist{
					Name:     tr.Artist,
					ArtistID: tr.ArtistID,
					ImageURL: tr.ImageURL,
				}
				artistScores[key] = ta
			}
			if ta.ArtistID == "" && tr.ArtistID != "" {
				ta.ArtistID = tr.ArtistID
			}
			if ta.ImageURL == "" && tr.ImageURL != "" {
				ta.ImageURL = tr.ImageURL
			}
			ta.Plays++
			ta.Score += w
		}

		if tr.Genre != "" {
			for _, g := range splitGenres(tr.Genre) {
				gk := strings.ToLower(g)
				tg, ok := genreScores[gk]
				if !ok {
					tg = &model.TasteGenre{Name: g}
					genreScores[gk] = tg
				}
				tg.Plays++
				tg.Score += w
			}
		}
	}
	if err := rows.Err(); err != nil {
		return model.HomeTaste{}, err
	}

	for _, tr := range liked {
		a := ensureAgg(tr)
		a.score += tasteLikeBoost
		if tr.Artist != "" && !out.AvoidArtists[strings.ToLower(tr.Artist)] {
			key := strings.ToLower(tr.Artist)
			ta, ok := artistScores[key]
			if !ok {
				ta = &model.TasteArtist{
					Name:     tr.Artist,
					ArtistID: out.ArtistIDs[key],
					ImageURL: tr.ImageURL,
				}
				artistScores[key] = ta
			}
			ta.Score += tasteLikeBoost * 0.5
		}
		if tr.Genre != "" {
			for _, g := range splitGenres(tr.Genre) {
				gk := strings.ToLower(g)
				tg, ok := genreScores[gk]
				if !ok {
					tg = &model.TasteGenre{Name: g}
					genreScores[gk] = tg
				}
				tg.Score += tasteLikeBoost * 0.5
			}
		}
	}

	type monthEntry struct {
		track  model.Track
		plays  int
		lastAt int64
	}
	var monthList []monthEntry
	for _, a := range aggs {
		out.TrackScores[a.track.Ref] = a.score
		if !out.IsAvoided(a.track) {
			out.RankedTracks = append(out.RankedTracks, a.track)
		}
		if a.monthPlays > 0 && !out.IsAvoided(a.track) {
			monthList = append(monthList, monthEntry{track: a.track, plays: a.monthPlays, lastAt: a.lastAt})
		}
	}

	sort.SliceStable(out.RankedTracks, func(i, j int) bool {
		return out.TrackScores[out.RankedTracks[i].Ref] > out.TrackScores[out.RankedTracks[j].Ref]
	})

	sort.SliceStable(monthList, func(i, j int) bool {
		if monthList[i].plays != monthList[j].plays {
			return monthList[i].plays > monthList[j].plays
		}
		return monthList[i].lastAt > monthList[j].lastAt
	})
	for i := 0; i < len(monthList) && i < tasteMostPlayedMax; i++ {
		out.MonthMostPlayed = append(out.MonthMostPlayed, monthList[i].track)
	}

	for _, ta := range artistScores {
		out.TopArtists = append(out.TopArtists, *ta)
	}
	sort.SliceStable(out.TopArtists, func(i, j int) bool {
		if out.TopArtists[i].Plays != out.TopArtists[j].Plays {
			return out.TopArtists[i].Plays > out.TopArtists[j].Plays
		}
		return out.TopArtists[i].Score > out.TopArtists[j].Score
	})
	if len(out.TopArtists) > 14 {
		out.TopArtists = out.TopArtists[:14]
	}

	for _, tg := range genreScores {
		out.TopGenres = append(out.TopGenres, *tg)
	}
	sort.SliceStable(out.TopGenres, func(i, j int) bool {
		if out.TopGenres[i].Score != out.TopGenres[j].Score {
			return out.TopGenres[i].Score > out.TopGenres[j].Score
		}
		return out.TopGenres[i].Plays > out.TopGenres[j].Plays
	})
	if len(out.TopGenres) > 8 {
		out.TopGenres = out.TopGenres[:8]
	}

	forgotten, err := s.loadForgottenFavorites(nowUnix-int64(tasteForgottenWindowDays*86400), &out)
	if err != nil {
		return model.HomeTaste{}, err
	}
	out.ForgottenFavorites = forgotten

	return out, nil
}

func (s *Store) loadSkips(now time.Time, out *model.HomeTaste) error {
	cutoff := now.Unix() - int64(tasteSkipWindowDays*86400)
	rows, err := s.db.Query(`SELECT ref, artist FROM skip_events WHERE skipped_at >= ?`, cutoff)
	if err != nil {
		return fmt.Errorf("guestdb: load skips: %w", err)
	}
	defer rows.Close()

	artistSkips := make(map[string]int)
	for rows.Next() {
		var ref, artist string
		if err := rows.Scan(&ref, &artist); err != nil {
			return err
		}
		if ref != "" {
			out.AvoidRefs[ref] = true
		}
		if artist != "" {
			artistSkips[strings.ToLower(strings.TrimSpace(artist))]++
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for artist, n := range artistSkips {
		if n >= tasteSkipArtistThreshold {
			out.AvoidArtists[artist] = true
		}
	}
	return nil
}

func (s *Store) loadArtistIDs(out *model.HomeTaste) error {
	rows, err := s.db.Query(`SELECT artist, artist_id FROM tracks WHERE artist <> '' AND artist_id <> '' GROUP BY artist`)
	if err != nil {
		return fmt.Errorf("guestdb: artist ids: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var artist, id string
		if err := rows.Scan(&artist, &id); err != nil {
			return err
		}
		out.ArtistIDs[strings.ToLower(artist)] = id
	}
	return rows.Err()
}

func (s *Store) loadLikedTracks() ([]model.Track, error) {
	rows, err := s.db.Query(
		`SELECT l.ref,
		        COALESCE(t.id, ''),
		        COALESCE(t.title, ''),
		        COALESCE(t.artist, ''),
		        COALESCE(t.artist_id, ''),
		        COALESCE(t.album, ''),
		        COALESCE(t.album_id, ''),
		        COALESCE(t.image_url, ''),
		        COALESCE(t.duration_ms, 0),
		        COALESCE(t.isrc, ''),
		        COALESCE(t.genre, '')
		 FROM liked_tracks l
		 LEFT JOIN tracks t ON t.ref = l.ref
		 ORDER BY l.liked_at DESC
		 LIMIT 80`,
	)
	if err != nil {
		return nil, fmt.Errorf("guestdb: liked tracks: %w", err)
	}
	defer rows.Close()

	var out []model.Track
	for rows.Next() {
		var tr model.Track
		if err := rows.Scan(
			&tr.Ref, &tr.ID, &tr.Title, &tr.Artist, &tr.ArtistID,
			&tr.Album, &tr.AlbumID, &tr.ImageURL, &tr.DurationMs,
			&tr.ISRC, &tr.Genre,
		); err != nil {
			return nil, err
		}
		tr.Liked = true
		hydrateTrackDefaults(&tr)
		out = append(out, tr)
	}
	return out, rows.Err()
}

func (s *Store) loadForgottenFavorites(cutoffUnix int64, taste *model.HomeTaste) ([]model.Track, error) {
	rows, err := s.db.Query(
		`SELECT e.ref,
		        MAX(COALESCE(t.id, '')),
		        MAX(COALESCE(t.title, '')),
		        MAX(COALESCE(NULLIF(t.artist, ''), e.artist)),
		        MAX(COALESCE(t.artist_id, '')),
		        MAX(COALESCE(NULLIF(t.album, ''), e.album)),
		        MAX(COALESCE(t.album_id, '')),
		        MAX(COALESCE(t.image_url, '')),
		        MAX(COALESCE(t.duration_ms, 0)),
		        COUNT(*) AS plays,
		        MAX(e.played_at) AS last_at
		 FROM play_events e
		 LEFT JOIN tracks t ON t.ref = e.ref
		 GROUP BY e.ref
		 HAVING plays >= 3 AND last_at < ?
		 ORDER BY plays DESC, last_at DESC
		 LIMIT 30`,
		cutoffUnix,
	)
	if err != nil {
		return nil, fmt.Errorf("guestdb: forgotten favorites: %w", err)
	}
	defer rows.Close()

	var out []model.Track
	for rows.Next() {
		var (
			tr     model.Track
			plays  int
			lastAt int64
		)
		if err := rows.Scan(
			&tr.Ref, &tr.ID, &tr.Title, &tr.Artist, &tr.ArtistID,
			&tr.Album, &tr.AlbumID, &tr.ImageURL, &tr.DurationMs,
			&plays, &lastAt,
		); err != nil {
			return nil, err
		}
		hydrateTrackDefaults(&tr)
		if taste.IsAvoided(tr) {
			continue
		}
		out = append(out, tr)
		if len(out) >= 20 {
			break
		}
	}
	return out, rows.Err()
}

func hydrateTrackDefaults(tr *model.Track) {
	tr.ImageURL = safeImageURL(tr.ImageURL)
	tr.ArtworkURL = tr.ImageURL
	if tr.ID == "" {
		if _, native, ok := model.ParseRef(tr.Ref); ok {
			tr.ID = native
		}
	}
	if tr.NativeID == "" {
		tr.NativeID = tr.ID
	}
	if tr.DurationMs > 0 {
		tr.Duration = time.Duration(tr.DurationMs) * time.Millisecond
	}
}

func safeImageURL(raw string) string {
	raw = strings.TrimSpace(raw)
	if strings.HasPrefix(raw, "https://") || strings.HasPrefix(raw, "http://") {
		return raw
	}
	return ""
}

func splitGenres(raw string) []string {
	var out []string
	for _, part := range strings.FieldsFunc(raw, func(r rune) bool {
		return r == ',' || r == ';' || r == '/'
	}) {
		if g := strings.TrimSpace(part); g != "" {
			out = append(out, g)
		}
	}
	return out
}
