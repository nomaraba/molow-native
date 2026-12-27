package home

import (
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"kasaw/internal/model"
	"kasaw/internal/ui/components"
	"kasaw/internal/ui/theme"
)

// Greeting returns molow's time-of-day HomePage greeting.
func Greeting(now time.Time) string {
	h := now.Hour()
	switch {
	case h < 12:
		return "For you this morning"
	case h < 18:
		return "For you this afternoon"
	default:
		return "For you this evening"
	}
}

// State holds reactive state and callbacks for HomePage.
type State struct {
	Page            *ui.Signal[model.Page]
	Loading         *ui.Signal[bool]
	BannerDismissed *ui.Signal[bool]
	ContainerWidth  *ui.Signal[float32]
	Scroll          *components.SmoothScrollState

	OnRefresh     func()
	OnPlayTracks  func(tracks []model.Track, startIdx int)
	OnPlayNext    func(tracks []model.Track)
	OnAddQueue    func(tracks []model.Track)
	OnReplacePlay func(tracks []model.Track)
	OnOpenAlbum   func(alb model.Album)
	OnOpenArtist  func(art model.Artist)
	OnOpenPlaylist func(pl model.Playlist)
}

// View renders molow's HomePage (greeting header, hero shelf, speed dial,
// recently played, most played responsive grid, albums, artists, and rec rows).
func View(st *State) ui.Element {
	if st.Scroll == nil {
		st.Scroll = components.NewSmoothScrollState()
	}
	heroCtrl := components.NewShelfController()
	ctx := ui.Current()

	wrap := ui.Box().Style(s.Grow(1), s.Width(s.Fill), s.Height(s.Fill))
	scroller := ui.ScrollView().ScrollbarAxes(false, false).Style(s.Width(s.Fill), s.Height(s.Fill))
	st.Scroll.Attach(scroller, ctx)

	return wrap.Children(func() {
		scroller.Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Padding(24, 24, 40, 24), s.Gap(0)).Children(func() {
			// Header row: greeting + refresh + hero play all + prev/next arrows.
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(16)).Children(func() {
				ui.Text(Greeting(time.Now())).Style(
					s.Font("Figtree"),
					s.FontSize(40),
					s.FontWeight(s.Bold),
					s.TextColor(theme.Colors.Fg),
					s.LetterSpacing(-0.5),
					s.SingleLine(true),
					s.MinWidth(0),
				)

				ui.Row().Style(s.Align(s.Center), s.Gap(8), s.Shrink(0)).Children(func() {
					ui.ButtonBase().
						Label("Refresh home").
						Tooltip("Refresh recommendations").
						OnClick(st.OnRefresh).
						Style(
							s.Width(32),
							s.Height(32),
							s.Radius(theme.RadiusMD),
							s.Background(theme.Colors.Surface),
							s.BorderWidth(1),
							s.BorderColor(s.RGBA(69, 69, 72, 0.6)),
							s.Align(s.Center),
							s.Justify(s.Center),
							s.Cursor(s.CursorPointer),
							s.Hover(s.Background(theme.Colors.Hover)),
							s.FocusVisible(s.BorderWidth(2), s.BorderColor(theme.Colors.Accent)),
						).
						Children(func() {
							ui.Icon(theme.IconRefresh).Style(s.Width(15), s.Height(15), s.TextColor(theme.Colors.Muted))
						})

					ui.Show(func() bool {
						_, ok := findHeroShelf(st.Page.Get().Shelves)
						return ok
					}, func() {
						ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
							components.PlayButton("Play all",
								func() {
									if sh, ok := findHeroShelf(st.Page.Peek().Shelves); ok && st.OnPlayTracks != nil {
										st.OnPlayTracks(sh.Tracks, 0)
									}
								},
								func() {
									if sh, ok := findHeroShelf(st.Page.Peek().Shelves); ok && st.OnPlayNext != nil {
										st.OnPlayNext(sh.Tracks)
									}
								},
								func() {
									if sh, ok := findHeroShelf(st.Page.Peek().Shelves); ok && st.OnAddQueue != nil {
										st.OnAddQueue(sh.Tracks)
									}
								},
								func() {
									if sh, ok := findHeroShelf(st.Page.Peek().Shelves); ok && st.OnReplacePlay != nil {
										st.OnReplacePlay(sh.Tracks)
									}
								},
							)
							components.ShelfNavButtons(heroCtrl)
						})
					})
				})
			})

			// Direct-fetch failure banner (when fallback shelves exist).
			ui.Show(func() bool {
				pg := st.Page.Get()
				dismissed := st.BannerDismissed != nil && st.BannerDismissed.Get()
				return pg.DirectFailed && !dismissed && len(pg.Shelves) > 0
			}, func() {
				ui.Row().Style(
					s.Width(s.Fill),
					s.Margin(16, 0, 0, 0),
					s.Padding(10, 14),
					s.Gap(12),
					s.Radius(theme.RadiusMD),
					s.Background(theme.Colors.Surface),
					s.BorderWidth(1),
					s.BorderColor(theme.Colors.Line),
					s.Align(s.Center),
				).Children(func() {
					ui.Text("Could not refresh your YouTube Music homepage. Showing cached shelves instead.").
						Style(s.Grow(1), s.FontSize(12), s.TextColor(theme.Colors.Muted))
					ui.ButtonBase().Label("Retry home").OnClick(st.OnRefresh).
						Style(s.Height(28), s.Padding(0, 12), s.Radius(theme.RadiusMD), s.Background(theme.Colors.Fg), s.Cursor(s.CursorPointer)).
						Children(func() {
							ui.Text("Retry").Style(s.FontSize(12), s.FontWeight(s.Medium), s.TextColor(theme.Colors.BgDark))
						})
					if st.BannerDismissed != nil {
						ui.ButtonBase().Label("Dismiss banner").OnClick(func() { st.BannerDismissed.Set(true) }).
							Style(s.Width(28), s.Height(28), s.Radius(theme.RadiusMD), s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer)).
							Children(func() {
								ui.Icon(theme.IconClose).Style(s.Width(14), s.Height(14), s.TextColor(theme.Colors.Muted))
							})
					}
				})
			})

			// Loading state (cold fetch).
			ui.Show(func() bool {
				return st.Loading.Get() && len(st.Page.Get().Shelves) == 0
			}, func() {
				ui.Column().Style(s.Width(s.Fill), s.Padding(64, 0), s.Align(s.Center), s.Gap(14)).Children(func() {
					components.LoadingSpinner(24)
					ui.Text("Building your homepage...").Style(s.FontSize(12), s.TextColor(theme.Colors.Muted))
				})
			}, func() {
				// Empty fallback state.
				ui.Show(func() bool { return len(st.Page.Get().Shelves) == 0 }, func() {
					ui.Column().Style(s.Width(s.Fill), s.Padding(64, 24), s.Align(s.Center), s.Gap(10)).Children(func() {
						ui.Text("Welcome to KaSaW").Style(s.Font("Figtree"), s.FontSize(28), s.FontWeight(s.Bold), s.TextColor(theme.Colors.Fg))
						ui.Text("Search YouTube Music or play a track to start shaping your guest homepage.").
							Style(s.MaxWidth(420), s.FontSize(12), s.TextColor(theme.Colors.Muted), s.TextAlign(s.Center))
						ui.ButtonBase().Label("Try loading home").OnClick(st.OnRefresh).
							Style(s.Margin(8, 0, 0, 0), s.Height(32), s.Padding(0, 14), s.Radius(theme.RadiusMD), s.Background(theme.Colors.Fg), s.Cursor(s.CursorPointer)).
							Children(func() {
								ui.Text("Retry feed").Style(s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(theme.Colors.BgDark))
							})
					})
				}, func() {
					// Shelves list.
					ui.Column().Style(s.Width(s.Fill)).Children(func() {
						ui.For(func() []model.Shelf { return st.Page.Get().Shelves }, func(sh model.Shelf) string {
							return sh.ID + ":" + sh.Title
						}, func(sh model.Shelf) {
							renderShelf(st, sh, heroCtrl)
						})
					})
				})
			})
		})
		})
		components.CustomScrollbar(wrap, scroller, st.Scroll.Scroll, st.Scroll, "Home page scroll")
	})
}

func renderShelf(st *State, sh model.Shelf, heroCtrl *components.ShelfController) {
	topMargin := float32(36)
	if sh.Layout == "hero" {
		topMargin = 16
	}
	ui.Box().Style(s.Width(s.Fill), s.Margin(topMargin, 0, 0, 0)).Children(func() {
		switch {
		case sh.Layout == "hero" && len(sh.Tracks) > 0:
			lead := sh.Tracks[0]
			rest := sh.Tracks[1:]
			components.HorizontalShelf(components.ShelfOptions{
				HideHeader:     true,
				Controller:     heroCtrl,
				ContainerWidth: st.ContainerWidth,
				Leading: func() {
					renderHeroCard(lead, func() {
						if st.OnPlayTracks != nil {
							st.OnPlayTracks(sh.Tracks, 0)
						}
					})
				},
				Content: func() {
					renderMultiRowTracks(rest, 5, false, func(idx int) {
						if st.OnPlayTracks != nil {
							st.OnPlayTracks(sh.Tracks, idx+1)
						}
					})
				},
			})

		case sh.Layout == "speeddial" && len(sh.SpeedItems) > 0:
			components.HorizontalShelf(components.ShelfOptions{
				Title: sh.Title,
				Content: func() {
					renderSpeedDialGrid(sh.SpeedItems, st)
				},
			})

		case sh.Kind == "albums" && len(sh.Albums) > 0:
			components.HorizontalShelf(components.ShelfOptions{
				Title: sh.Title,
				Content: func() {
					ui.Row().Style(s.Gap(16)).Children(func() {
						for _, alb := range sh.Albums {
							a := alb
							components.AlbumCard(a, func() {
								if st.OnOpenAlbum != nil {
									st.OnOpenAlbum(a)
								}
							}, nil)
						}
					})
				},
			})

		case sh.Kind == "artists" && len(sh.Artists) > 0:
			components.HorizontalShelf(components.ShelfOptions{
				Title: sh.Title,
				Content: func() {
					ui.Row().Style(s.Gap(16)).Children(func() {
						for _, art := range sh.Artists {
							a := art
							components.BigArtistCard(a, func() {
								if st.OnOpenArtist != nil {
									st.OnOpenArtist(a)
								}
							})
						}
					})
				},
			})

		case sh.Kind == "playlists" && len(sh.Playlists) > 0:
			components.HorizontalShelf(components.ShelfOptions{
				Title: sh.Title,
				Content: func() {
					ui.Row().Style(s.Gap(12)).Children(func() {
						for _, pl := range sh.Playlists {
							p := pl
							components.SpeedTile(p.Name, p.ImageURL, true, func() {
								if st.OnOpenPlaylist != nil {
									st.OnOpenPlaylist(p)
								}
							})
						}
					})
				},
			})

		case len(sh.Tracks) > 0:
			ranked := sh.Ranked || sh.ID == "most_played" || sh.ID == "most-played"
			rows := 2
			if ranked {
				w := float64(1080)
				if st.ContainerWidth != nil && ui.Untrack(st.ContainerWidth.Get) > 0 {
					w = float64(ui.Untrack(st.ContainerWidth.Get)) - 48
				}
				rows, _ = ComputeMostPlayedGrid(len(sh.Tracks), w)
			}
			components.HorizontalShelf(components.ShelfOptions{
				Title: sh.Title,
				Content: func() {
					renderMultiRowTracks(sh.Tracks, rows, ranked, func(idx int) {
						if st.OnPlayTracks != nil {
							st.OnPlayTracks(sh.Tracks, idx)
						}
					})
				},
			})
		}
	})
}

func renderHeroCard(lead model.Track, onPlay func()) {
	hovered := ui.NewSignal(false)
	card := ui.ButtonBase().
		Label("Play " + lead.Title).
		OnClick(onPlay).
		Style(
			s.Width(400),
			s.Height(225),
			s.Radius(12),
			s.Background(theme.Colors.Surface),
			s.Overflow(s.Clip),
			s.Cursor(s.CursorPointer),
			s.Pressed(s.Scale(0.98)),
			s.FocusVisible(s.BorderWidth(2), s.BorderColor(theme.Colors.Accent)),
		)
	card.OnHover(func(in bool) { hovered.Set(in) })

	card.Children(func() {
		ui.Box().Style(s.Position(s.Absolute), s.Insets(0)).Children(func() {
			components.CoverFill(lead.BestImage(), 12, 640)
		})
		ui.Box().Style(
			s.Position(s.Absolute),
			s.Left(0),
			s.Right(0),
			s.Top(0),
			s.Height(92),
			ui.GradientFill(ui.LinearGradient{
				From:  s.RGBA(0, 0, 0, 0.72),
				To:    s.Transparent,
				Angle: 180,
			}),
		)
		ui.Column().Style(s.Position(s.Absolute), s.Left(14), s.Right(56), s.Top(12), s.Gap(2)).Children(func() {
			ui.Text(lead.Title).Style(
				s.Font("Figtree"),
				s.FontSize(18),
				s.FontWeight(s.Bold),
				s.TextColor(s.Hex("#ffffff")),
				s.SingleLine(true),
			)
			if lead.Artist != "" {
				ui.Text(lead.Artist).Style(
					s.FontSize(13),
					s.TextColor(s.RGBA(255, 255, 255, 0.82)),
					s.SingleLine(true),
				)
			}
		})
		ui.Box().Style(s.Position(s.Absolute), s.Right(10), s.Bottom(10)).Children(func() {
			components.CardPlayButton("Play "+lead.Title, hovered.Get, onPlay)
		})
	})
}

func renderMultiRowTracks(tracks []model.Track, rows int, ranked bool, onPlay func(idx int)) {
	if rows < 1 {
		rows = 1
	}
	if len(tracks) == 0 {
		return
	}
	cols := (len(tracks) + rows - 1) / rows
	ui.Row().Style(s.Gap(8), s.Align(s.Start)).Children(func() {
		for col := 0; col < cols; col++ {
			ui.Column().Style(s.Gap(2), s.Shrink(0)).Children(func() {
				for row := 0; row < rows; row++ {
					idx := col*rows + row
					if idx >= len(tracks) {
						break
					}
					i := idx
					rank := 0
					if ranked {
						rank = i + 1
					}
					components.TrackTile(tracks[i], rank, 200, func() {
						if onPlay != nil {
							onPlay(i)
						}
					}, nil)
				}
			})
		}
	})
}

func renderSpeedDialGrid(items []model.SpeedItem, st *State) {
	const rows = 2
	cols := (len(items) + rows - 1) / rows
	ui.Row().Style(s.Gap(8), s.Align(s.Start)).Children(func() {
		for col := 0; col < cols; col++ {
			ui.Column().Style(s.Gap(8), s.Shrink(0)).Children(func() {
				for row := 0; row < rows; row++ {
					idx := col*rows + row
					if idx >= len(items) {
						break
					}
					it := items[idx]
					img := it.ImageURL
					isCollection := it.Album != nil || it.Playlist != nil
					if img == "" && it.Track != nil {
						img = it.Track.BestImage()
					}
					if img == "" && it.Album != nil {
						img = it.Album.ImageURL
					}
					if img == "" && it.Playlist != nil {
						img = it.Playlist.ImageURL
					}
					components.SpeedTile(it.Title, img, isCollection, func() {
						switch {
						case it.Track != nil && st.OnPlayTracks != nil:
							st.OnPlayTracks([]model.Track{*it.Track}, 0)
						case it.Album != nil && st.OnOpenAlbum != nil:
							st.OnOpenAlbum(*it.Album)
						case it.Playlist != nil && st.OnOpenPlaylist != nil:
							st.OnOpenPlaylist(*it.Playlist)
						}
					})
				}
			})
		}
	})
}

func findHeroShelf(shelves []model.Shelf) (model.Shelf, bool) {
	for _, sh := range shelves {
		if sh.Layout == "hero" && len(sh.Tracks) > 0 {
			return sh, true
		}
	}
	return model.Shelf{}, false
}
