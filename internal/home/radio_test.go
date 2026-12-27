package home

import (
	"math/rand"
	"testing"

	"kasaw/internal/model"
)

func radioTestTrack(id, title, artist, genre string) model.Track {
	return model.Track{
		ID:       id,
		Ref:      "ytm:" + id,
		NativeID: id,
		Title:    title,
		Artist:   artist,
		Genre:    genre,
	}
}

func TestBuildRadioPoolBlendsRemoteAndTasteWithGuards(t *testing.T) {
	seed := radioTestTrack("seed", "Seed Track", "Seed Artist", "Electronic")
	liked := radioTestTrack("like1", "Liked Track", "Fav Artist", "City Pop")
	recent := radioTestTrack("rec1", "Recent Track", "Recent Artist", "Rock")
	ranked := radioTestTrack("top1", "Top Scored", "Top Artist", "Jazz")
	skipped := radioTestTrack("skip1", "Skipped Song", "Skipped Artist", "Electronic")
	queued := radioTestTrack("queued1", "Already Queued", "Queued Artist", "Electronic")

	remote := []model.Track{
		radioTestTrack("r1", "Remote 1", "Peer Artist", "Electronic"),
		radioTestTrack("r2", "Remote 2", "Peer Artist", "Electronic"),
		radioTestTrack("r3", "Remote 3", "Peer Artist", "Electronic"),
		queued,
		skipped,
		seed,
	}
	seedGenre := []model.Track{
		radioTestTrack("sg1", "Genre 1", "Synth Artist", "Electronic"),
		radioTestTrack("sg2", "Genre 2", "Bass Artist", "Electronic"),
	}
	likedGenre := []model.Track{
		radioTestTrack("lg1", "Because Like 1", "Pop Artist", "City Pop"),
	}

	got := BuildRadioPool(RadioPoolInput{
		Seed:       seed,
		Remote:     remote,
		SeedGenre:  seedGenre,
		LikedGenre: likedGenre,
		Taste: model.HomeTaste{
			LikedTracks:  []model.Track{liked},
			RankedTracks: []model.Track{ranked, liked},
			RecentTracks: []model.Track{recent},
			TrackScores: map[string]float64{
				ranked.Ref: 8.0,
				liked.Ref:  4.0,
				recent.Ref: 2.0,
			},
			AvoidRefs: map[string]bool{skipped.Ref: true},
		},
		ExcludeRefs: map[string]bool{queued.Ref: true},
		RecentRefs:  map[string]bool{},
		Limit:       10,
		PerArtist:   2,
	}, rand.New(rand.NewSource(7)))

	artistCounts := make(map[string]int)
	seen := make(map[string]bool)
	for _, tr := range got {
		if tr.Ref == seed.Ref || tr.Ref == queued.Ref || tr.Ref == skipped.Ref {
			t.Fatalf("unexpected excluded track in pool: %+v", tr)
		}
		if seen[tr.Ref] {
			t.Fatalf("duplicate track in pool: %s", tr.Ref)
		}
		seen[tr.Ref] = true
		artistCounts[tr.Artist]++
		if artistCounts[tr.Artist] > 2 {
			t.Fatalf("artist %q exceeded cap 2: %d", tr.Artist, artistCounts[tr.Artist])
		}
	}
	for _, wantRef := range []string{liked.Ref, ranked.Ref, recent.Ref, "ytm:r1", "ytm:sg1", "ytm:lg1"} {
		if !seen[wantRef] {
			t.Fatalf("missing expected blended ref %q in %+v", wantRef, got)
		}
	}
}
