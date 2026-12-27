package home

import (
	"math/rand"
	"testing"

	"kasaw/internal/model"
)

func ytmTestTrack(id, title, artist, genre string) model.Track {
	return model.Track{
		ID:       id,
		Ref:      "ytm:" + id,
		NativeID: id,
		Title:    title,
		Artist:   artist,
		Genre:    genre,
		ImageURL: "https://example.com/" + id + ".jpg",
	}
}

func TestBuildHeroAndSpeedDialAndDedup(t *testing.T) {
	rng := rand.New(rand.NewSource(42))
	recent := []model.Track{
		ytmTestTrack("1", "Song One", "Artist A", "Pop"),
		ytmTestTrack("2", "Song Two", "Artist B", "Rock"),
		ytmTestTrack("3", "Song Three", "Artist C", "Jazz"),
		ytmTestTrack("4", "Song Four", "Artist D", "Electronic"),
		ytmTestTrack("5", "Song Five", "Artist E", "Pop"),
	}
	skipped := ytmTestTrack("bad", "Skipped Song", "Bad Artist", "Pop")

	taste := model.HomeTaste{
		RecentTracks: recent,
		RankedTracks: recent,
		LikedTracks:  []model.Track{recent[1], skipped},
		TrackScores: map[string]float64{
			recent[0].Ref: 3.0,
			recent[1].Ref: 5.0,
			recent[2].Ref: 2.0,
		},
		AvoidRefs:    map[string]bool{skipped.Ref: true},
		AvoidArtists: map[string]bool{"bad artist": true},
	}

	hero := BuildHero(taste, nil, rng)
	if hero.Layout != "hero" || len(hero.Tracks) == 0 {
		t.Fatalf("expected non-empty hero shelf, got %+v", hero)
	}
	for _, tr := range hero.Tracks {
		if tr.Ref == skipped.Ref {
			t.Fatalf("skipped track leaked into hero: %+v", tr)
		}
	}

	speed := BuildSpeedDial(taste, nil, nil, recent, nil, nil, nil, rng)
	if speed.Layout != "speeddial" || len(speed.SpeedItems) == 0 {
		t.Fatalf("expected non-empty speed dial shelf, got %+v", speed)
	}

	rec1 := model.Shelf{ID: "r1", Kind: "tracks", Tracks: []model.Track{recent[0], recent[1], recent[2], recent[3]}}
	rec2 := model.Shelf{ID: "r2", Kind: "tracks", Tracks: []model.Track{recent[0], recent[4]}}
	deduped := DedupTrackShelves([]model.Shelf{rec1, rec2}, nil, 1)
	if len(deduped) != 2 || len(deduped[1].Tracks) != 1 {
		t.Fatalf("expected second shelf deduplicated to 1 track, got %+v", deduped)
	}
}

func TestPickSongSeedsAvoidsDuplicatesAndSkips(t *testing.T) {
	rng := rand.New(rand.NewSource(7))
	taste := model.HomeTaste{
		RankedTracks: []model.Track{
			ytmTestTrack("1", "A1", "Artist A", "Pop"),
			ytmTestTrack("2", "A2", "Artist A", "Pop"),
			ytmTestTrack("3", "B1", "Artist B", "Rock"),
			ytmTestTrack("4", "Skip", "Artist C", "Pop"),
		},
		TrackScores: map[string]float64{
			"ytm:1": 5, "ytm:2": 4, "ytm:3": 3, "ytm:4": 10,
		},
		AvoidRefs: map[string]bool{"ytm:4": true},
	}
	seeds := PickSongSeeds(taste, 5, rng)
	if len(seeds) != 2 {
		t.Fatalf("expected 2 distinct non-avoided seeds, got %+v", seeds)
	}
}
