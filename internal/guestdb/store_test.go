package guestdb

import (
	"testing"
	"time"

	"kasaw/internal/model"
)

func TestStorePlaysLikesSkipsAndTaste(t *testing.T) {
	st, err := Open(":memory:")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer st.Close()

	now := time.Now().Truncate(time.Second)
	a := model.Track{
		ID:         "vid1",
		Ref:        "ytm:vid1",
		Title:      "Track One",
		Artist:     "Artist A",
		ArtistID:   "artA",
		Album:      "Album A",
		ImageURL:   "https://example.com/a.jpg",
		DurationMs: 180000,
		Genre:      "J-Pop, Electronic",
	}
	b := model.Track{
		ID:         "vid2",
		Ref:        "ytm:vid2",
		Title:      "Track Two",
		Artist:     "Artist B",
		ArtistID:   "artB",
		DurationMs: 200000,
	}
	oldFav := model.Track{
		ID:         "vid3",
		Ref:        "ytm:vid3",
		Title:      "Old Favorite",
		Artist:     "Artist C",
		DurationMs: 210000,
	}

	if err := st.RecordPlay(a, now.Add(-1*time.Hour)); err != nil {
		t.Fatalf("RecordPlay a: %v", err)
	}
	if err := st.RecordPlay(a, now.Add(-30*time.Minute)); err != nil {
		t.Fatalf("RecordPlay a2: %v", err)
	}
	liked, err := st.ToggleLike(a)
	if err != nil || !liked {
		t.Fatalf("ToggleLike a: liked=%v err=%v", liked, err)
	}
	if !st.IsLiked(a.Ref) {
		t.Fatalf("expected %s to be liked", a.Ref)
	}

	// Record 3 skips for Artist B so it gets avoided.
	for i := 0; i < 3; i++ {
		if err := st.RecordSkip(b.Ref, b.Artist, now.Add(-time.Duration(i+1)*time.Minute)); err != nil {
			t.Fatalf("RecordSkip: %v", err)
		}
	}

	// Record 3 plays older than 21 days so oldFav shows up in ForgottenFavorites.
	for i := 0; i < 3; i++ {
		if err := st.RecordPlay(oldFav, now.Add(-time.Duration(30+i)*24*time.Hour)); err != nil {
			t.Fatalf("RecordPlay oldFav: %v", err)
		}
	}

	taste, err := st.HomeTaste(now)
	if err != nil {
		t.Fatalf("HomeTaste: %v", err)
	}
	if len(taste.RecentTracks) < 2 {
		t.Fatalf("expected recent tracks, got %d", len(taste.RecentTracks))
	}
	if len(taste.LikedTracks) != 1 || taste.LikedTracks[0].Ref != a.Ref {
		t.Fatalf("unexpected liked tracks: %+v", taste.LikedTracks)
	}
	if !taste.AvoidRefs[b.Ref] || !taste.AvoidArtists["artist b"] {
		t.Fatalf("expected Track Two and Artist B to be avoided: refs=%v artists=%v", taste.AvoidRefs, taste.AvoidArtists)
	}
	if len(taste.TopArtists) == 0 || taste.TopArtists[0].Name != "Artist A" {
		t.Fatalf("expected Artist A at top, got %+v", taste.TopArtists)
	}
	if len(taste.TopGenres) < 2 {
		t.Fatalf("expected top genres from J-Pop, Electronic, got %+v", taste.TopGenres)
	}
	if len(taste.ForgottenFavorites) != 1 || taste.ForgottenFavorites[0].Ref != oldFav.Ref {
		t.Fatalf("expected oldFav in forgotten favorites, got %+v", taste.ForgottenFavorites)
	}
	if len(taste.MonthMostPlayed) == 0 || taste.MonthMostPlayed[0].Ref != a.Ref {
		t.Fatalf("expected %s in MonthMostPlayed, got %+v", a.Ref, taste.MonthMostPlayed)
	}
}
