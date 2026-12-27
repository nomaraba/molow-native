package home

import (
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"kasaw/internal/model"
	"kasaw/internal/ui/components"
	"kasaw/internal/ui/theme"
)

type collectionSort string

const (
	sortOrder    collectionSort = "order"
	sortTitle    collectionSort = "title"
	sortArtist   collectionSort = "artist"
	sortDuration collectionSort = "duration"
)

func sortLabel(mode collectionSort) string {
	switch mode {
	case sortTitle:
		return "Title A-Z"
	case sortArtist:
		return "Artist A-Z"
	case sortDuration:
		return "Duration"
	default:
		return "Playlist order"
	}
}

func sortCollectionTracks(src []model.Track, mode collectionSort) []model.Track {
	if len(src) == 0 || mode == sortOrder {
		return src
	}
	out := append([]model.Track(nil), src...)
	sort.SliceStable(out, func(i, j int) bool {
		switch mode {
		case sortTitle:
			return strings.ToLower(out[i].Title) < strings.ToLower(out[j].Title)
		case sortArtist:
			ai := strings.ToLower(out[i].Artist)
			aj := strings.ToLower(out[j].Artist)
			if ai != aj {
				return ai < aj
			}
			return strings.ToLower(out[i].Title) < strings.ToLower(out[j].Title)
		case sortDuration:
			return out[i].BestDuration() < out[j].BestDuration()
		default:
			return false
		}
	})
	return out
}

func formatTrackCount(n int) string {
	if n == 1 {
		return "1 track"
	}
	return strconv.Itoa(n) + " tracks"
}

func formatTotalDuration(tracks []model.Track) string {
	var total time.Duration
	for _, tr := range tracks {
		total += tr.BestDuration()
	}
	if total <= 0 {
		return ""
	}
	mins := int(total.Minutes())
	if mins >= 60 {
		h := mins / 60
		m := mins % 60
		if m == 0 {
			return strconv.Itoa(h) + " hr"
		}
		return strconv.Itoa(h) + " hr " + strconv.Itoa(m) + " min"
	}
	if mins < 1 {
		mins = 1
	}
	return strconv.Itoa(mins) + " min"
}

func formatTrackDuration(d time.Duration) string {
	if d <= 0 {
		return "--:--"
	}
	sec := int(d.Seconds())
	m := sec / 60
	r := sec % 60
	if r < 10 {
		return strconv.Itoa(m) + ":0" + strconv.Itoa(r)
	}
	return strconv.Itoa(m) + ":" + strconv.Itoa(r)
}

// CollectionView renders molow's 2-column PlaylistView / Album detail screen:
// left-aligned Back button, 240px centered artwork rail with circular Play button,
// and right-hand sorted track list with cover thumbnails and durations.
func CollectionView(title, subtitle, imageURL string, tracks *ui.Signal[[]model.Track], loading *ui.Signal[bool], onBack func(), onPlay func(tracks []model.Track, idx int)) ui.Element {
	sortMode := ui.NewSignal(sortOrder)
	sortMenuOpen := ui.NewSignal(false)
	sorted := ui.NewMemoFunc(func() []model.Track {
		return sortCollectionTracks(tracks.Get(), sortMode.Get())
	}, slices.Equal)

	var sortAnchor ui.Element
	ctx := ui.Current()
	scroll := components.NewSmoothScrollState()

	return ui.Column().Style(
		s.Width(s.Fill),
		s.Height(s.Fill),
		s.Padding(24, 36, 0, 50),
		s.Overflow(s.Clip),
	).Children(func() {
		// Top-left Back button (never stretched across width).
		ui.Row().Style(s.Width(s.Fill), s.Padding(0, 0, 20, 0), s.Justify(s.Start), s.Shrink(0)).Children(func() {
			ui.ButtonBase().Label("Back").OnClick(onBack).
				Style(
					s.Height(32),
					s.Padding(0, 10, 0, 8),
					s.Gap(6),
					s.Radius(theme.RadiusMD),
					s.Align(s.Center),
					s.Cursor(s.CursorPointer),
					s.Hover(s.Background(theme.Colors.Hover)),
					s.FocusVisible(s.BorderWidth(2), s.BorderColor(theme.Colors.Accent)),
				).
				Children(func() {
					ui.Icon(theme.IconChevronLeft).Style(s.Width(15), s.Height(15), s.TextColor(theme.Colors.Muted))
					ui.Text("Back to Home").Style(s.FontSize(12), s.FontWeight(s.Medium), s.TextColor(theme.Colors.Muted))
				})
		})

		// Two-column body: left 240px metadata rail + right scrollable track list.
		ui.Row().Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill), s.Gap(40), s.Align(s.Start)).Children(func() {
			// Left rail.
			ui.Column().Style(s.Width(240), s.Shrink(0), s.Align(s.Center), s.Padding(4, 0, 0, 0)).Children(func() {
				ui.Box().Style(
					s.Width(220),
					s.Height(220),
					s.Radius(theme.RadiusLG),
					s.Background(theme.Colors.Surface),
					s.Overflow(s.Clip),
					s.Shrink(0),
				).Children(func() {
					components.CoverFill(imageURL, theme.RadiusLG, 512)
				})

				ui.Text(title).Style(
					s.Margin(20, 0, 0, 0),
					s.Width(s.Fill),
					s.Font("Figtree"),
					s.FontSize(22),
					s.FontWeight(s.Bold),
					s.LineHeight(1.25),
					s.TextColor(theme.Colors.Fg),
					s.TextAlign(s.Center),
					s.MaxLines(2),
				)

				if strings.TrimSpace(subtitle) != "" {
					ui.Text(subtitle).Style(
						s.Margin(6, 0, 0, 0),
						s.FontSize(12),
						s.FontWeight(s.Medium),
						s.TextColor(theme.Colors.Fg),
						s.SingleLine(true),
						s.TextAlign(s.Center),
					)
				}

				ui.Text(func() string {
					list := tracks.Get()
					count := formatTrackCount(len(list))
					if total := formatTotalDuration(list); total != "" {
						return count + " · " + total
					}
					return count
				}).Style(
					s.Margin(6, 0, 0, 0),
					s.FontSize(12),
					s.TextColor(theme.Colors.Muted),
					s.TextAlign(s.Center),
				)

				// Centered large circular Play button (matches PlaylistView.svelte PlayButton circular size="lg").
				ui.Row().Style(s.Margin(20, 0, 0, 0), s.Align(s.Center), s.Justify(s.Center), s.Gap(12)).Children(func() {
					ui.ButtonBase().
						Label("Play all").
						Disabled(func() bool { return len(sorted.Get()) == 0 }).
						OnClick(func() {
							list := sorted.Peek()
							if onPlay != nil && len(list) > 0 {
								onPlay(list, 0)
							}
						}).
						Style(
							s.Width(52),
							s.Height(52),
							s.Radius(26),
							s.Background(theme.Colors.Fg),
							s.Align(s.Center),
							s.Justify(s.Center),
							s.Cursor(s.CursorPointer),
							s.Hover(s.Scale(1.05)),
							s.Pressed(s.Scale(0.96)),
							s.Disabled(s.Opacity(0.35), s.Cursor(s.CursorNotAllowed)),
							s.FocusVisible(s.BorderWidth(2), s.BorderColor(theme.Colors.Accent)),
						).
						Children(func() {
							ui.Icon(theme.IconPlay).Style(s.Width(22), s.Height(22), s.TextColor(theme.Colors.BgDark))
						})
				})
			})

			// Right pane: sort control + scrollable rows.
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Height(s.Fill)).Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Padding(0, 0, 12, 0), s.Justify(s.Start), s.Shrink(0)).Children(func() {
					sortAnchor = ui.ButtonBase().
						Label("Sort tracks").
						OnClick(func() { sortMenuOpen.Set(!sortMenuOpen.Peek()) }).
						Style(
							s.Height(32),
							s.Padding(0, 10),
							s.Gap(6),
							s.Radius(theme.RadiusMD),
							s.Align(s.Center),
							s.Cursor(s.CursorPointer),
							s.Hover(s.Background(theme.Colors.Hover)),
							s.FocusVisible(s.BorderWidth(2), s.BorderColor(theme.Colors.Accent)),
						)
					sortAnchor.Children(func() {
						ui.Text(func() string { return sortLabel(sortMode.Get()) }).Style(s.FontSize(12), s.FontWeight(s.Medium), s.TextColor(theme.Colors.Muted))
						ui.Icon(theme.IconChevronDown).Style(s.Width(13), s.Height(13), s.TextColor(theme.Colors.Muted))
					})

					ui.Popover(sortAnchor, sortMenuOpen, func(panel ui.Element) {
						panel.Style(
							s.Width(170),
							s.Padding(6),
							s.Gap(2),
							s.Radius(theme.RadiusLG),
							s.Background(theme.Colors.Surface),
							s.BorderWidth(1),
							s.BorderColor(theme.Colors.Line),
							s.Shadow(theme.ShadowMenu[0], theme.ShadowMenu[1:]...),
						)
						for _, opt := range []collectionSort{sortOrder, sortTitle, sortArtist, sortDuration} {
							m := opt
							ui.ButtonBase().
								Label(sortLabel(m)).
								OnClick(func() {
									sortMode.Set(m)
									sortMenuOpen.Set(false)
								}).
								Style(
									s.Width(s.Fill),
									s.Height(30),
									s.Padding(0, 10),
									s.Radius(theme.RadiusMD),
									s.Align(s.Center),
									s.Justify(s.Start),
									s.Cursor(s.CursorPointer),
									s.Background(func() s.Color {
										if sortMode.Get() == m {
											return theme.Colors.Selected
										}
										return s.Transparent
									}),
									s.Hover(s.Background(theme.Colors.Hover)),
								).
								Children(func() {
									ui.Text(sortLabel(m)).Style(s.FontSize(12), s.TextColor(theme.Colors.Fg))
								})
						}
					})
				})

				scrollWrap := ui.Box().Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill))
				scrollWrap.Children(func() {
					scroller := ui.ScrollView().ScrollbarAxes(false, false).Style(s.Width(s.Fill), s.Height(s.Fill))
					scroll.Attach(scroller, ctx)
					scroller.Children(func() {
					ui.Show(func() bool { return loading.Get() && len(tracks.Get()) == 0 }, func() {
						ui.Box().Style(s.Width(s.Fill), s.Padding(48, 0), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
							components.LoadingSpinner(24)
						})
					}, func() {
						ui.Show(func() bool { return len(sorted.Get()) == 0 }, func() {
							ui.Box().Style(s.Padding(16, 8)).Children(func() {
								ui.Text("No songs found in this collection.").Style(s.FontSize(12), s.TextColor(theme.Colors.Muted))
							})
						}, func() {
							ui.Column().Style(s.Width(s.Fill), s.Padding(0, 22, 24, 0), s.Gap(2)).Children(func() {
								ui.For(sorted, func(tr model.Track) string { return tr.Ref }, func(tr model.Track) {
									hovered := ui.NewSignal(false)
									row := ui.ButtonBase().
										Label(tr.Title).
										OnClick(func() {
											list := sorted.Peek()
											if onPlay == nil || len(list) == 0 {
												return
											}
											idx := 0
											for i, item := range list {
												if item.Ref == tr.Ref {
													idx = i
													break
												}
											}
											onPlay(list, idx)
										}).
										Style(
											s.Width(s.Fill),
											s.Height(52),
											s.Padding(6, 8),
											s.Gap(12),
											s.Radius(theme.RadiusMD),
											s.Align(s.Center),
											s.Justify(s.Start),
											s.Cursor(s.CursorPointer),
											s.Hover(s.Background(theme.Colors.Hover)),
											s.FocusVisible(s.BorderWidth(2), s.BorderColor(theme.Colors.Accent)),
										)
									row.OnHover(func(in bool) { hovered.Set(in) })
									row.Children(func() {
										ui.Box().Style(s.Width(40), s.Height(40), s.Radius(4), s.Overflow(s.Clip), s.Shrink(0)).Children(func() {
											components.Cover(tr.BestImage(), 40, 4, false)
											ui.Show(hovered, func() {
												ui.Box().Style(
													s.Position(s.Absolute),
													s.Insets(0),
													s.Background(s.RGBA(0, 0, 0, 0.50)),
													s.Align(s.Center),
													s.Justify(s.Center),
												).Children(func() {
													ui.Icon(theme.IconPlay).Style(s.Width(16), s.Height(16), s.TextColor(s.Hex("#ffffff")))
												})
											})
										})

										ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
											ui.Text(tr.Title).Style(
												s.Font("Figtree"),
												s.FontSize(13),
												s.FontWeight(s.Bold),
												s.TextColor(theme.Colors.Fg),
												s.SingleLine(true),
											)
											meta := tr.Artist
											if tr.Album != "" {
												if meta != "" {
													meta += " · " + tr.Album
												} else {
													meta = tr.Album
												}
											}
											if meta != "" {
												ui.Text(meta).Style(s.FontSize(11), s.TextColor(theme.Colors.Muted), s.SingleLine(true))
											}
										})

										ui.Text(formatTrackDuration(tr.BestDuration())).Style(
											s.Width(48),
											s.FontSize(12),
											s.TextColor(theme.Colors.Muted),
											s.TextAlign(s.End),
											s.Shrink(0),
										)
									})
								})
							})
						})
					})
					})
					components.CustomScrollbar(scrollWrap, scroller, scroll.Scroll, scroll, "Track list scroll")
				})
			})
		})
	})
}
