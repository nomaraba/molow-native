package ytm

import (
	"context"
	"math/rand"
	"strings"
	"sync"
	"time"

	ytm "github.com/dlcuy22/ytm-go"

	libhome "kasaw/internal/home"
	"kasaw/internal/model"
)

const (
	homeFetchTimeout = 15 * time.Second
	homeMaxPages     = 5
)

type homeDeps struct {
	getBrowsePage  func(ctx context.Context, browseID string, params *string, cont *string, authed bool) (*ytm.FeedLoadResult, error)
	getSongRelated func(ctx context.Context, songID string) ([]ytm.RelatedGroup, error)
	loadArtist     func(ctx context.Context, artistID string) (*ytm.Artist, error)
	getArtistRadio func(ctx context.Context, artistID string) (*ytm.Playlist, error)
	lookupGenre    func(ctx context.Context, artist string) string
}

func (c *Client) resolveHomeDeps() homeDeps {
	if c.homeDeps != nil {
		return *c.homeDeps
	}
	return homeDeps{
		getBrowsePage: func(ctx context.Context, browseID string, params *string, cont *string, authed bool) (*ytm.FeedLoadResult, error) {
			return c.raw.GetSongFeedWithBrowse(ctx, browseID, 0, params, cont, authed)
		},
		getSongRelated: func(ctx context.Context, songID string) ([]ytm.RelatedGroup, error) {
			return c.raw.GetSongRelated(ctx, songID)
		},
		loadArtist: func(ctx context.Context, artistID string) (*ytm.Artist, error) {
			return c.raw.LoadArtist(ctx, artistID)
		},
		getArtistRadio: func(ctx context.Context, artistID string) (*ytm.Playlist, error) {
			return c.raw.GetArtistRadio(ctx, artistID, nil)
		},
		lookupGenre: func(ctx context.Context, artist string) string {
			return c.homeGenres.lookupArtistGenre(ctx, c.apiHTTP, artist)
		},
	}
}

// InvalidateHomeCache clears the session-static HomePage cache.
func (c *Client) InvalidateHomeCache() {
	c.homeMu.Lock()
	c.homeCache = nil
	c.homeMu.Unlock()
}

// HomePage fetches the guest YouTube Music FEmusic_home recommendation feed and
// merges it with local guestdb taste signals (plays, likes, skips) using
// internal/home builders. Video shelves are intentionally excluded.
func (c *Client) HomePage(ctx context.Context, taste model.HomeTaste, forceRefresh bool) (model.Page, error) {
	if !forceRefresh {
		c.homeMu.Lock()
		cached := c.homeCache
		c.homeMu.Unlock()
		if cached != nil {
			return *cached, nil
		}
	}

	c.homeFetchMu.Lock()
	defer c.homeFetchMu.Unlock()

	if !forceRefresh {
		c.homeMu.Lock()
		cached := c.homeCache
		c.homeMu.Unlock()
		if cached != nil {
			return *cached, nil
		}
	}

	fetchCtx, cancel := context.WithTimeout(ctx, homeFetchTimeout)
	defer cancel()

	page, err := c.fetchHomeDirect(fetchCtx, taste)
	if err != nil {
		return model.Page{DirectFailed: true}, err
	}

	c.homeMu.Lock()
	cp := page
	c.homeCache = &cp
	c.homeMu.Unlock()
	return page, nil
}

type tasteRecs struct {
	because     []model.Shelf
	moreLike    []model.Shelf
	newReleases *model.Shelf
}

func (c *Client) fetchHomeDirect(ctx context.Context, taste model.HomeTaste) (model.Page, error) {
	deps := c.resolveHomeDeps()
	rng := libhome.NewClockRNG(29)

	var (
		layouts []ytm.MediaItemLayout
		feedErr error
		recs    tasteRecs
		wg      sync.WaitGroup
	)

	wg.Add(1)
	go func() {
		defer wg.Done()
		var token *string
		for p := 0; p < homeMaxPages; p++ {
			res, err := deps.getBrowsePage(ctx, "FEmusic_home", nil, token, false)
			if err != nil {
				if p == 0 {
					feedErr = err
				}
				break
			}
			layouts = append(layouts, res.Layouts...)
			if res.Continuation == "" {
				break
			}
			next := res.Continuation
			token = &next
		}
	}()

	if len(taste.RankedTracks) > 0 || len(taste.TopArtists) > 0 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			recs = c.fetchTasteRecs(ctx, deps, taste, rng)
		}()
	}

	wg.Wait()
	if feedErr != nil && len(taste.RecentTracks) == 0 && len(recs.because) == 0 && len(recs.moreLike) == 0 {
		return model.Page{DirectFailed: true}, feedErr
	}

	shelves := c.mergeHomeShelves(layouts, taste, recs, rng)
	return model.Page{
		Shelves:      shelves,
		DirectFailed: feedErr != nil,
	}, nil
}

func (c *Client) fetchTasteRecs(ctx context.Context, deps homeDeps, taste model.HomeTaste, rng *rand.Rand) tasteRecs {
	var out tasteRecs
	var mu sync.Mutex
	var wg sync.WaitGroup

	// Seed up to 2 "Because you like <Song>" rows from top non-avoided guest tracks.
	seeds := libhome.PickSongSeeds(taste, 2, rng)
	for _, seed := range seeds {
		id := seed.NativeID
		if id == "" {
			id = seed.ID
		}
		if id == "" {
			continue
		}
		wg.Add(1)
		go func(tr model.Track, songID string) {
			defer wg.Done()
			groups, err := deps.getSongRelated(ctx, songID)
			if err != nil {
				return
			}
			var tracks []model.Track
			for _, g := range groups {
				for _, item := range g.Items {
					if s, ok := asYTMSong(item); ok && s.Type != ytm.SongTypeVideo {
						nt := normalizeSong(s)
						if !taste.IsAvoided(nt) {
							c.PutTrack(nt)
							tracks = append(tracks, nt)
						}
					}
				}
			}
			if len(tracks) >= 4 {
				mu.Lock()
				out.because = append(out.because, model.Shelf{
					ID:      "because_" + songID,
					Title:   "Because you like " + tr.Title,
					Kind:    "tracks",
					Layout:  "grid2",
					PlayAll: true,
					Tracks:  tracks,
				})
				mu.Unlock()
			}
		}(seed, id)
	}

	// Seed up to 2 "More like <Artist>" rows from top guest artists.
	for i, ta := range taste.TopArtists {
		if i >= 2 || ta.ArtistID == "" {
			continue
		}
		wg.Add(1)
		go func(artist model.TasteArtist) {
			defer wg.Done()
			pl, err := deps.getArtistRadio(ctx, artist.ArtistID)
			if err != nil || pl == nil {
				return
			}
			var tracks []model.Track
			for _, s := range pl.Items {
				if s.ID == "" || s.Type == ytm.SongTypeVideo {
					continue
				}
				nt := normalizeSong(s)
				if !taste.IsAvoided(nt) {
					c.PutTrack(nt)
					tracks = append(tracks, nt)
				}
			}
			if len(tracks) >= 4 {
				mu.Lock()
				out.moreLike = append(out.moreLike, model.Shelf{
					ID:      "morelike_" + artist.ArtistID,
					Title:   "More like " + artist.Name,
					Kind:    "tracks",
					Layout:  "grid2",
					PlayAll: true,
					Tracks:  tracks,
				})
				mu.Unlock()
			}
		}(ta)
	}

	wg.Wait()
	return out
}

func (c *Client) mergeHomeShelves(layouts []ytm.MediaItemLayout, taste model.HomeTaste, recs tasteRecs, rng *rand.Rand) []model.Shelf {
	var (
		feedTracks    []model.Track
		feedSpeed     []model.SpeedItem
		feedAlbums    []model.Album
		feedExtraRows []model.Shelf
		seenTracks    = make(map[string]bool)
		seenAlbums    = make(map[string]bool)
	)

	for idx, layout := range layouts {
		titleLower := strings.ToLower(strings.TrimSpace(layout.Title))
		// Skip video-only shelves (no video playback in KaSaW).
		if strings.Contains(titleLower, "video") {
			continue
		}

		var rowTracks []model.Track
		var rowAlbums []model.Album
		var rowSpeed []model.SpeedItem
		var rowPlaylists []model.Playlist
		for _, item := range layout.Items {
			if s, ok := asYTMSong(item); ok && s.Type != ytm.SongTypeVideo {
				tr := normalizeSong(s)
				if taste.IsAvoided(tr) {
					continue
				}
				c.PutTrack(tr)
				rowTracks = append(rowTracks, tr)
				rowSpeed = append(rowSpeed, model.SpeedItem{Title: tr.Title, ImageURL: tr.ImageURL, Track: &tr})
				if !seenTracks[tr.Ref] {
					seenTracks[tr.Ref] = true
					feedTracks = append(feedTracks, tr)
				}
			} else if pl, ok := asYTMPlaylist(item); ok {
				if pl.Type == ytm.PlaylistTypeAlbum {
					alb := normalizePlaylistAsAlbum(pl)
					rowAlbums = append(rowAlbums, alb)
					rowSpeed = append(rowSpeed, model.SpeedItem{Title: alb.Name, ImageURL: alb.ImageURL, Album: &alb})
					if !seenAlbums[alb.ID] {
						seenAlbums[alb.ID] = true
						feedAlbums = append(feedAlbums, alb)
					}
				} else {
					mp := normalizePlaylist(pl)
					rowPlaylists = append(rowPlaylists, mp)
					rowSpeed = append(rowSpeed, model.SpeedItem{Title: mp.Name, ImageURL: mp.ImageURL, Playlist: &mp})
				}
			}
		}

		if strings.Contains(titleLower, "quick picks") || strings.Contains(titleLower, "speed dial") || !layout.HasHeader {
			feedSpeed = append(feedSpeed, rowSpeed...)
			continue
		}
		if len(rowTracks) >= 4 {
			feedExtraRows = append(feedExtraRows, model.Shelf{
				ID:      "ytm_row_" + strings.ReplaceAll(titleLower, " ", "_") + "_" + string(rune('0'+idx%10)),
				Title:   layout.Title,
				Kind:    "tracks",
				Layout:  "grid2",
				PlayAll: true,
				Tracks:  rowTracks,
			})
		} else if len(rowAlbums) > 0 {
			// Merged into the primary Albums shelf below as well as kept if titled uniquely.
			if len(feedAlbums) == len(rowAlbums) {
				continue
			}
			feedExtraRows = append(feedExtraRows, model.Shelf{
				ID:     "ytm_albums_" + string(rune('0'+idx%10)),
				Title:  layout.Title,
				Kind:   "albums",
				Layout: "row",
				Albums: rowAlbums,
			})
		} else if len(rowPlaylists) > 0 {
			feedExtraRows = append(feedExtraRows, model.Shelf{
				ID:        "ytm_playlists_" + string(rune('0'+idx%10)),
				Title:     layout.Title,
				Kind:      "playlists",
				Layout:    "row",
				Playlists: rowPlaylists,
			})
		}
	}

	hero := libhome.BuildHero(taste, feedTracks, rng)
	heroRefs := make(map[string]bool, len(hero.Tracks))
	for _, tr := range hero.Tracks {
		heroRefs[tr.Ref] = true
	}

	mergedAlbums := libhome.MergeAlbums(taste.RecentAlbums, feedAlbums, 12)
	recentShelf := libhome.BuildRecentlyPlayed(taste, nil)
	speed := libhome.BuildSpeedDial(taste, nil, mergedAlbums, feedTracks, feedSpeed, heroRefs, recentShelf.SpeedItems, rng)
	mostPlayed := libhome.BuildMostPlayed(taste)
	forgotten := libhome.BuildForgottenFavorites(taste, nil)

	recSeen := make(map[string]bool)
	because := libhome.DedupTrackShelves(recs.because, recSeen, 4)
	moreLike := libhome.DedupTrackShelves(recs.moreLike, recSeen, 4)
	recShelves := libhome.InterleaveShelves(because, moreLike, nil, recs.newReleases)

	var shelves []model.Shelf
	if len(hero.Tracks) > 0 {
		shelves = append(shelves, hero)
	}
	if len(speed.SpeedItems) > 0 {
		shelves = append(shelves, speed)
	}
	if len(recentShelf.SpeedItems) > 0 {
		shelves = append(shelves, recentShelf)
	}
	if len(mostPlayed.Tracks) > 0 {
		shelves = append(shelves, mostPlayed)
	}
	if len(mergedAlbums) > 0 {
		shelves = append(shelves, model.Shelf{
			ID:     "albums",
			Title:  "Albums for you",
			Kind:   "albums",
			Layout: "row",
			Albums: mergedAlbums,
		})
	}
	shelves = append(shelves, recShelves...)
	shelves = append(shelves, feedExtraRows...)
	if len(forgotten.Tracks) > 0 {
		shelves = append(shelves, forgotten)
	}
	return shelves
}
