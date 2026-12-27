// Package home builds personalized HomePage shelves from SQLite listening
// taste signals (plays, likes, early skips) and catalogue/remote sources.
//
// Taste weighting, shelf structure, and recommendation interleaving are
// adapted from Mochy Desktop (https://github.com/ryukeicii/Mochy-Desktop).
package home

import (
	"math"
	"math/rand"
	"sort"
	"strings"
	"time"

	"kasaw/internal/model"
	
)

const (
	heroTileCount       = 20
	heroTotalCount      = heroTileCount + 1
	speedDialMax        = 16
	recentlyPlayedMax   = 15
	recRowTrackLimit    = 12
	recRowMinTracks     = 4
	recPerArtistCap     = 2
	moreLikePerArtist   = 1
	newFromArtistsLimit = 12
	newFromArtistsMin   = 2
)

// NewClockRNG returns a per-call RNG so refreshes vary weighted picks.
func NewClockRNG(salt int64) *rand.Rand {
	return rand.New(rand.NewSource(time.Now().UnixNano() ^ (salt * 0x517cc1b727220a95)))
}

// TrackScoreMap returns a lookup map of track ref to weighted taste score.
func TrackScoreMap(taste model.HomeTaste) map[string]float64 {
	return taste.TrackScores
}

// WeightedSampleTracks selects up to count tracks without replacement,
// favoring higher scores via Efraimidis-Spirakis weighted sampling.
func WeightedSampleTracks(tracks []model.Track, scores map[string]float64, count int, rng *rand.Rand) []model.Track {
	if count <= 0 || len(tracks) == 0 {
		return nil
	}
	if rng == nil {
		rng = NewClockRNG(1)
	}
	type keyed struct {
		tr  model.Track
		key float64
	}
	pool := make([]keyed, 0, len(tracks))
	for _, tr := range tracks {
		w := scores[tr.Ref]
		if w <= 0 {
			w = 1.0
		}
		u := rng.Float64()
		if u < 1e-9 {
			u = 1e-9
		}
		pool = append(pool, keyed{tr: tr, key: math.Log(u) / w})
	}
	sort.SliceStable(pool, func(i, j int) bool {
		return pool[i].key > pool[j].key
	})
	n := min(count, len(pool))
	out := make([]model.Track, n)
	for i := 0; i < n; i++ {
		out[i] = pool[i].tr
	}
	return out
}

// PickSongSeeds returns up to limit weighted non-avoided seed tracks with
// distinct lead artists so recommendation rows cover varied artists.
func PickSongSeeds(taste model.HomeTaste, limit int, rng *rand.Rand) []model.Track {
	if limit <= 0 || len(taste.RankedTracks) == 0 {
		return nil
	}
	seenArtist := make(map[string]bool)
	candidates := make([]model.Track, 0, 14)
	for _, tr := range taste.RankedTracks {
		if IsAvoided(taste, tr) || tr.Ref == "" {
			continue
		}
		key := strings.ToLower(strings.TrimSpace(tr.Artist))
		if key == "" {
			key = tr.Ref
		}
		if seenArtist[key] {
			continue
		}
		seenArtist[key] = true
		candidates = append(candidates, tr)
		if len(candidates) >= 14 {
			break
		}
	}
	return WeightedSampleTracks(candidates, taste.TrackScores, limit, rng)
}

// IsAvoided reports whether tr or its artist is suppressed by recent early skips.
func IsAvoided(taste model.HomeTaste, tr model.Track) bool {
	if tr.Ref != "" && taste.AvoidRefs[tr.Ref] {
		return true
	}
	return tr.Artist != "" && taste.AvoidArtists[strings.ToLower(strings.TrimSpace(tr.Artist))]
}

// BuildHero constructs the 20(+1) hero shelf from taste first, then backfill.
func BuildHero(taste model.HomeTaste, backfill []model.Track, rng *rand.Rand) model.Shelf {
	if rng == nil {
		rng = NewClockRNG(2)
	}
	var lead *model.Track
	for _, src := range [][]model.Track{taste.RecentTracks, taste.RankedTracks, backfill} {
		for i := range src {
			tr := src[i]
			if tr.Ref == "" || IsAvoided(taste, tr) {
				continue
			}
			lead = &tr
			break
		}
		if lead != nil {
			break
		}
	}
	if lead == nil {
		return model.Shelf{}
	}

	items := []model.Track{*lead}
	seen := map[string]bool{lead.Ref: true}

	// Build a personal pool (ranked taste + likes) and sample 20 tiles from it.
	var personalPool []model.Track
	poolSeen := map[string]bool{lead.Ref: true}
	for _, tr := range append(append([]model.Track{}, taste.RankedTracks...), taste.LikedTracks...) {
		if tr.Ref == "" || poolSeen[tr.Ref] || IsAvoided(taste, tr) {
			continue
		}
		poolSeen[tr.Ref] = true
		personalPool = append(personalPool, tr)
		if len(personalPool) >= 60 {
			break
		}
	}
	sampled := WeightedSampleTracks(personalPool, taste.TrackScores, heroTileCount, rng)
	for _, tr := range sampled {
		if len(items) >= heroTotalCount {
			break
		}
		if seen[tr.Ref] {
			continue
		}
		seen[tr.Ref] = true
		items = append(items, tr)
	}

	for _, tr := range backfill {
		if len(items) >= heroTotalCount {
			break
		}
		if tr.Ref == "" || seen[tr.Ref] || IsAvoided(taste, tr) {
			continue
		}
		seen[tr.Ref] = true
		items = append(items, tr)
	}

	return model.Shelf{
		ID:      "mix",
		Title:   "",
		Layout:  "hero",
		Kind:    "tracks",
		PlayAll: true,
		Tracks:   items,
	}
}

// BuildSpeedDial interleaves personal tracks, playlists, and albums, then appends
// extra YTM/catalogue tiles while skipping heroRef preference conflicts and any
// track, album, or playlist already shown in excluded.
func BuildSpeedDial(
	taste model.HomeTaste,
	playlists []model.Playlist,
	albums []model.Album,
	backfillTracks []model.Track,
	extraSpeed []model.SpeedItem,
	heroRefs map[string]bool,
	excluded []model.SpeedItem,
	rng *rand.Rand,
) model.Shelf {
	if rng == nil {
		rng = NewClockRNG(3)
	}

	usedRef := make(map[string]bool)
	usedPl := make(map[string]bool)
	usedAlb := make(map[string]bool)
	for _, item := range excluded {
		switch {
		case item.Track != nil && item.Track.Ref != "":
			usedRef[item.Track.Ref] = true
		case item.Playlist != nil && item.Playlist.ID != "":
			usedPl[item.Playlist.ID] = true
		case item.Album != nil && item.Album.ID != "":
			usedAlb[item.Album.ID] = true
		}
	}

	// Prefer non-hero taste tracks first so Speed dial does not repeat the hero verbatim.
	var trackCands []model.Track
	trackSeen := make(map[string]bool)
	addTrack := func(tr model.Track) {
		if tr.Ref == "" || trackSeen[tr.Ref] || usedRef[tr.Ref] || IsAvoided(taste, tr) {
			return
		}
		trackSeen[tr.Ref] = true
		trackCands = append(trackCands, tr)
	}
	for _, list := range [][]model.Track{taste.RecentTracks, taste.LikedTracks, taste.RankedTracks, backfillTracks} {
		for _, tr := range list {
			if !heroRefs[tr.Ref] {
				addTrack(tr)
			}
		}
	}
	for _, list := range [][]model.Track{taste.RecentTracks, taste.LikedTracks, taste.RankedTracks, backfillTracks} {
		for _, tr := range list {
			addTrack(tr)
		}
	}

	var plCands []model.Playlist
	for _, p := range playlists {
		if p.TrackCount == 0 || usedPl[p.ID] {
			continue
		}
		plCands = append(plCands, p)
		if len(plCands) >= 6 {
			break
		}
	}

	var albCands []model.Album
	albSeen := make(map[string]bool)
	for _, a := range append(append([]model.Album{}, taste.RecentAlbums...), albums...) {
		if a.ID == "" || albSeen[a.ID] || usedAlb[a.ID] {
			continue
		}
		albSeen[a.ID] = true
		albCands = append(albCands, a)
		if len(albCands) >= 6 {
			break
		}
	}

	var (
		out        []model.SpeedItem
		playAll    []model.Track
		ti, pi, ai int
	)

	pushTrack := func(tr model.Track) bool {
		if tr.Ref == "" || usedRef[tr.Ref] || IsAvoided(taste, tr) {
			return false
		}
		usedRef[tr.Ref] = true
		t := tr
		out = append(out, model.SpeedItem{Title: t.Title, ImageURL: t.ImageURL, Track: &t})
		playAll = append(playAll, t)
		return true
	}
	pushPlaylist := func(p model.Playlist) bool {
		if p.ID == "" || usedPl[p.ID] {
			return false
		}
		usedPl[p.ID] = true
		pl := p
		if pl.CoverID == "" && len(pl.CoverIDs) > 0 {
			pl.CoverID = pl.CoverIDs[0]
		}
		out = append(out, model.SpeedItem{Title: pl.Name, Playlist: &pl})
		return true
	}
	pushAlbum := func(a model.Album) bool {
		if a.ID == "" || usedAlb[a.ID] {
			return false
		}
		usedAlb[a.ID] = true
		alb := a
		out = append(out, model.SpeedItem{Title: alb.Name, ImageURL: alb.ImageURL, Album: &alb})
		return true
	}

	// Interleave 2 tracks, 1 album/playlist in rounds so the 2-row grid feels lively.
	for len(out) < speedDialMax && (ti < len(trackCands) || pi < len(plCands) || ai < len(albCands)) {
		before := len(out)
		for k := 0; k < 2 && len(out) < speedDialMax && ti < len(trackCands); k++ {
			pushTrack(trackCands[ti])
			ti++
		}
		if len(out) < speedDialMax && ai < len(albCands) {
			pushAlbum(albCands[ai])
			ai++
		}
		if len(out) < speedDialMax && pi < len(plCands) {
			pushPlaylist(plCands[pi])
			pi++
		}
		if len(out) == before {
			break
		}
	}

	for _, item := range extraSpeed {
		if len(out) >= speedDialMax {
			break
		}
		switch {
		case item.Track != nil:
			if heroRefs[item.Track.Ref] && len(out) > 4 {
				continue
			}
			pushTrack(*item.Track)
		case item.Playlist != nil:
			pushPlaylist(*item.Playlist)
		case item.Album != nil:
			pushAlbum(*item.Album)
		}
	}

	if len(out) == 0 {
		return model.Shelf{}
	}
	return model.Shelf{
		ID:         "speed_dial",
		Title:      "Speed dial",
		Layout:     "speeddial",
		Kind:       "speeddial",
		PlayAll:    len(playAll) > 0,
		Tracks:      playAll,
		SpeedItems: out,
	}
}

// BuildRecentlyPlayed interleaves recently played tracks, albums, and playlists.
func BuildRecentlyPlayed(taste model.HomeTaste, playlists []model.Playlist) model.Shelf {
	if len(taste.RecentTracks) == 0 && len(taste.RecentAlbums) == 0 {
		return model.Shelf{}
	}
	var pls []model.Playlist
	for _, p := range playlists {
		if p.TrackCount > 0 {
			pls = append(pls, p)
			if len(pls) >= 6 {
				break
			}
		}
	}

	maxSongs := min(len(taste.RecentTracks), 8)
	maxAlbs := min(len(taste.RecentAlbums), 6)
	maxPls := len(pls)
	rounds := max(maxSongs, max(maxAlbs, maxPls))

	var (
		out     []model.SpeedItem
		playAll []model.Track
		seenTr  = make(map[string]bool)
		seenAlb = make(map[string]bool)
		seenPl  = make(map[string]bool)
	)
	for i := 0; i < rounds && len(out) < recentlyPlayedMax; i++ {
		if i < maxSongs && len(out) < recentlyPlayedMax {
			tr := taste.RecentTracks[i]
			if tr.Ref != "" && !seenTr[tr.Ref] {
				seenTr[tr.Ref] = true
				out = append(out, model.SpeedItem{Title: tr.Title, ImageURL: tr.ImageURL, Track: &tr})
				playAll = append(playAll, tr)
			}
		}
		if i < maxAlbs && len(out) < recentlyPlayedMax {
			alb := taste.RecentAlbums[i]
			if alb.ID != "" && !seenAlb[alb.ID] {
				seenAlb[alb.ID] = true
				out = append(out, model.SpeedItem{Title: alb.Name, ImageURL: alb.ImageURL, Album: &alb})
			}
		}
		if i < maxPls && len(out) < recentlyPlayedMax {
			pl := pls[i]
			if pl.ID != "" && !seenPl[pl.ID] {
				seenPl[pl.ID] = true
				if pl.CoverID == "" && len(pl.CoverIDs) > 0 {
					pl.CoverID = pl.CoverIDs[0]
				}
				out = append(out, model.SpeedItem{Title: pl.Name, Playlist: &pl})
			}
		}
	}
	if len(out) == 0 {
		return model.Shelf{}
	}
	return model.Shelf{
		ID:         "recently_played",
		Title:      "Recently played",
		Layout:     "speeddial",
		Kind:       "speeddial",
		PlayAll:    len(playAll) > 0,
		Tracks:      playAll,
		SpeedItems: out,
	}
}

// BuildMostPlayed returns the ranked current-month top tracks shelf.
func BuildMostPlayed(taste model.HomeTaste) model.Shelf {
	if len(taste.MonthMostPlayed) == 0 {
		return model.Shelf{}
	}
	return model.Shelf{
		ID:      "most_played",
		Title:   "Most played",
		Layout:  "grid2",
		Kind:    "tracks",
		PlayAll: true,
		Ranked:  true,
		Tracks:   taste.MonthMostPlayed,
	}
}

// BuildForgottenFavorites merges local forgotten favorites with optional remote picks.
func BuildForgottenFavorites(taste model.HomeTaste, extra []model.Track) model.Shelf {
	var items []model.Track
	seen := make(map[string]bool)
	for _, list := range [][]model.Track{taste.ForgottenFavorites, extra} {
		for _, tr := range list {
			if tr.Ref == "" || seen[tr.Ref] || IsAvoided(taste, tr) {
				continue
			}
			seen[tr.Ref] = true
			items = append(items, tr)
			if len(items) >= 20 {
				break
			}
		}
	}
	if len(items) == 0 {
		return model.Shelf{}
	}
	return model.Shelf{
		ID:      "forgotten",
		Title:   "Don't forget these songs",
		Layout:  "grid2",
		Kind:    "tracks",
		PlayAll: true,
		Tracks:   items,
	}
}

// MergeAlbums returns up to limit unique albums prioritizing personal entries before extra.
func MergeAlbums(personal, extra []model.Album, limit int) []model.Album {
	if limit <= 0 {
		limit = 12
	}
	var out []model.Album
	seen := make(map[string]bool)
	add := func(a model.Album) {
		if a.ID == "" && a.Name == "" {
			return
		}
		key := a.ID
		if key == "" {
			key = strings.ToLower(a.Name) + "\x00" + strings.ToLower(a.Artist)
		}
		nameKey := strings.ToLower(a.Name) + "\x00" + strings.ToLower(a.Artist)
		if seen[key] || seen[nameKey] {
			return
		}
		seen[key] = true
		seen[nameKey] = true
		out = append(out, a)
	}
	for _, a := range personal {
		if len(out) >= limit {
			break
		}
		add(a)
	}
	for _, a := range extra {
		if len(out) >= limit {
			break
		}
		add(a)
	}
	return out
}

// PickTracks selects up to limit tracks avoiding skips, capping tracks per artist,
// and mixing mostly unheard tracks with up to 25% familiar heard tracks.
func PickTracks(candidates []model.Track, taste model.HomeTaste, limit, perArtist int, rng *rand.Rand) []model.Track {
	if limit <= 0 || len(candidates) == 0 {
		return nil
	}
	if rng == nil {
		rng = NewClockRNG(4)
	}
	seen := make(map[string]bool, len(candidates))
	var unheard, heard []model.Track
	for _, tr := range candidates {
		if tr.Ref == "" || seen[tr.Ref] || IsAvoided(taste, tr) {
			continue
		}
		seen[tr.Ref] = true
		if taste.TrackScores[tr.Ref] > 0 {
			heard = append(heard, tr)
		} else {
			unheard = append(unheard, tr)
		}
	}

	familiarCap := max(1, limit/4)
	if len(unheard) > limit*2 {
		unheard = unheard[:limit*2]
	}
	Shuffle(unheard, rng)
	Shuffle(heard, rng)

	takeFamiliar := min(familiarCap, len(heard))
	takeUnheard := min(len(unheard), limit-takeFamiliar)
	if takeUnheard < limit-takeFamiliar {
		takeFamiliar = min(len(heard), limit-takeUnheard)
	}

	chosen := make([]model.Track, 0, takeUnheard+takeFamiliar)
	chosen = append(chosen, unheard[:takeUnheard]...)
	chosen = append(chosen, heard[:takeFamiliar]...)
	Shuffle(chosen, rng)
	// Append remaining unheard/heard candidates so perArtist filtering still fills up to limit.
	if perArtist > 0 {
		chosen = append(chosen, unheard[takeUnheard:]...)
		chosen = append(chosen, heard[takeFamiliar:]...)
	}

	if perArtist <= 0 {
		if len(chosen) > limit {
			return chosen[:limit]
		}
		return chosen
	}
	artistCount := make(map[string]int)
	out := make([]model.Track, 0, min(limit, len(chosen)))
	for _, tr := range chosen {
		ak := strings.ToLower(strings.TrimSpace(tr.Artist))
		if ak != "" {
			if artistCount[ak] >= perArtist {
				continue
			}
			artistCount[ak]++
		}
		out = append(out, tr)
		if len(out) >= limit {
			break
		}
	}
	return out
}

// Shuffle performs an in-place Fisher-Yates shuffle using rng.
func Shuffle[T any](items []T, rng *rand.Rand) {
	if rng == nil || len(items) < 2 {
		return
	}
	for i := len(items) - 1; i > 0; i-- {
		j := rng.Intn(i + 1)
		items[i], items[j] = items[j], items[i]
	}
}

// DedupTrackShelves drops items already present in previous track shelves and
// filters out rows left below minItems.
func DedupTrackShelves(shelves []model.Shelf, seen map[string]bool, minItems int) []model.Shelf {
	if seen == nil {
		seen = make(map[string]bool)
	}
	var out []model.Shelf
	for _, s := range shelves {
		kept := make([]model.Track, 0, len(s.Tracks))
		for _, tr := range s.Tracks {
			if tr.Ref == "" || seen[tr.Ref] {
				continue
			}
			kept = append(kept, tr)
		}
		if len(kept) < minItems {
			continue
		}
		for _, tr := range kept {
			seen[tr.Ref] = true
		}
		s.Tracks = kept
		out = append(out, s)
	}
	return out
}

// InterleaveShelves deals rounds of because/moreLike/genre rows with newReleases
// placed after the first round, matching Mochy's shelf rhythm.
func InterleaveShelves(because, moreLike, genres []model.Shelf, newReleases *model.Shelf) []model.Shelf {
	rounds := max(len(because), max(len(moreLike), len(genres)))
	var ordered []model.Shelf
	for i := 0; i < rounds; i++ {
		if i < len(because) {
			ordered = append(ordered, because[i])
		}
		if i < len(moreLike) {
			ordered = append(ordered, moreLike[i])
		}
		if i < len(genres) {
			ordered = append(ordered, genres[i])
		}
		if i == 0 && newReleases != nil && len(newReleases.Albums) > 0 {
			ordered = append(ordered, *newReleases)
		}
	}
	if rounds == 0 && newReleases != nil && len(newReleases.Albums) > 0 {
		ordered = append(ordered, *newReleases)
	}
	return ordered
}


func slug(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		} else if b.Len() > 0 {
			b.WriteByte('_')
		}
	}
	res := strings.Trim(b.String(), "_")
	if res == "" {
		return "item"
	}
	return res
}
