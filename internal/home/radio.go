package home

import (
	"math/rand"
	"slices"
	"strings"

	"kasaw/internal/model"
	
)

const (
	defaultRadioLimit     = 18
	defaultRadioPerArtist = 2
)

// RadioPoolInput supplies remote similarity matches, listening taste, and
// exclusion filters used to assemble one Up Next mix batch.
type RadioPoolInput struct {
	Seed        model.Track
	Remote      []model.Track
	SeedGenre   []model.Track
	LikedGenre  []model.Track
	Taste       model.HomeTaste
	Catalog     []model.Track
	ExcludeRefs map[string]bool
	RecentRefs  map[string]bool
	PerArtist   int
	Limit       int
	AllowFilter func(model.Track) bool
}

// BuildRadioPool interleaves seed-similar tracks, personal favorites, recently
// played tracks, and catalog backfill while respecting skips and artist caps.
func BuildRadioPool(in RadioPoolInput, rng *rand.Rand) []model.Track {
	if rng == nil {
		rng = NewClockRNG(11)
	}
	limit := in.Limit
	if limit <= 0 {
		limit = defaultRadioLimit
	}
	perArtist := in.PerArtist
	if perArtist <= 0 {
		perArtist = defaultRadioPerArtist
	}

	seedPool := make([]model.Track, 0, len(in.Remote)+len(in.SeedGenre))
	seedPool = append(seedPool, in.Remote...)
	if len(in.SeedGenre) > 0 {
		seedPool = append(seedPool, WeightedSampleTracks(in.SeedGenre, in.Taste.TrackScores, len(in.SeedGenre), rng)...)
	}

	tasteRaw := make([]model.Track, 0, len(in.Taste.LikedTracks)+len(in.LikedGenre)+len(in.Taste.RankedTracks))
	tasteRaw = append(tasteRaw, in.Taste.LikedTracks...)
	tasteRaw = append(tasteRaw, in.LikedGenre...)
	tasteRaw = append(tasteRaw, in.Taste.RankedTracks...)
	tastePool := WeightedSampleTracks(tasteRaw, in.Taste.TrackScores, len(tasteRaw), rng)

	historyPool := make([]model.Track, 0, len(in.Taste.RecentTracks)+len(in.Taste.ForgottenFavorites))
	historyPool = append(historyPool, in.Taste.RecentTracks...)
	historyPool = append(historyPool, in.Taste.ForgottenFavorites...)
	Shuffle(historyPool, rng)

	catalogPool := slices.Clone(in.Catalog)
	Shuffle(catalogPool, rng)

	out := make([]model.Track, 0, limit)
	seen := make(map[string]bool, limit*2)
	artistCount := make(map[string]int, limit)

	runPass := func(allowRecent bool) {
		var si, ti, hi int
		take := func(pool []model.Track, idx *int, maxTake int) {
			taken := 0
			for *idx < len(pool) && len(out) < limit && taken < maxTake {
				tr := pool[*idx]
				*idx++
				if !eligibleRadioTrack(tr, in, seen, artistCount, perArtist, allowRecent) {
					continue
				}
				seen[tr.Ref] = true
				if ak := radioArtistKey(tr); ak != "" {
					artistCount[ak]++
				}
				out = append(out, tr)
				taken++
			}
		}

		for len(out) < limit && (si < len(seedPool) || ti < len(tastePool) || hi < len(historyPool)) {
			before := len(out)
			take(seedPool, &si, 2)
			take(tastePool, &ti, 2)
			take(historyPool, &hi, 1)
			if len(out) == before && si >= len(seedPool) && ti >= len(tastePool) && hi >= len(historyPool) {
				break
			}
		}
		ci := 0
		take(catalogPool, &ci, limit)
	}

	runPass(false)
	if len(out) < limit {
		runPass(true)
	}

	return out
}

func radioArtistKey(tr model.Track) string {
	return strings.ToLower(strings.TrimSpace(tr.Artist))
}

func eligibleRadioTrack(
	tr model.Track,
	in RadioPoolInput,
	seen map[string]bool,
	artistCount map[string]int,
	perArtist int,
	allowRecent bool,
) bool {
	if tr.Ref == "" || (in.Seed.Ref != "" && tr.Ref == in.Seed.Ref) {
		return false
	}
	if seen[tr.Ref] || in.ExcludeRefs[tr.Ref] || IsAvoided(in.Taste, tr) {
		return false
	}
	if !allowRecent && in.RecentRefs[tr.Ref] {
		return false
	}
	if in.AllowFilter != nil && !in.AllowFilter(tr) {
		return false
	}
	if ak := radioArtistKey(tr); ak != "" && artistCount[ak] >= perArtist {
		return false
	}

	return true
}
