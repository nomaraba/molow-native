package dock

import (
	"strconv"
	"time"

	"github.com/dlcuy22/molo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"kasaw/internal/model"
	"kasaw/internal/ui/components"
	"kasaw/internal/ui/theme"
)

// DockMode selects docked bottom, docked top, or floating bar placement.
type DockMode int

const (
	DockDocked DockMode = iota
	DockTop
	DockFloating
)

// DockStyle selects large (95px) or slim (56px) dock height.
type DockStyle int

const (
	DockLarge DockStyle = iota
	DockSlim
)

// State provides reactive state and callbacks consumed by Dock.
type State struct {
	Mode         *ui.Signal[DockMode]
	Style        *ui.Signal[DockStyle]
	WindowWidth  *ui.Signal[float32]
	Track        *ui.Signal[model.Track]
	HasTrack     *ui.Signal[bool]
	IsPlaying    *ui.Signal[bool]
	IsBuffering  *ui.Signal[bool]
	IsFavorite   *ui.Signal[bool]
	Shuffled     *ui.Signal[bool]
	RepeatMode   *ui.Signal[molo.RepeatMode]
	QueueOpen    *ui.Signal[bool]
	QueueLen     *ui.Signal[int]
	SourceLabel  *ui.Signal[string]
	PosSec       *ui.Signal[float64]
	DurSec       *ui.Signal[float64]
	DurMax       func() float64
	Volume       *ui.Signal[float64]
	Muted        *ui.Signal[bool]

	OnTogglePlay   func()
	OnNext         func()
	OnPrev         func()
	OnShuffle      func()
	OnRepeat       func()
	OnFavorite     func()
	OnSeek         func(seconds float64)
	OnVolume       func(vol float64)
	OnToggleMute   func()
	OnOpenPlayer   func()
	OnToggleQueue  func()
	OnOpenLyrics   func()
	OnOpenEffects  func()
	OnOpenSettings func()
}

// View renders molow's Dock (large 95px / slim 56px, edge SeekBar, volume rail).
func View(st *State) ui.Element {
	slim := func() bool { return st.Style != nil && st.Style.Get() == DockSlim }
	mode := func() DockMode {
		if st.Mode == nil {
			return DockDocked
		}
		return st.Mode.Get()
	}

	bar := ui.Box().Style(
		s.Width(s.Fill),
		s.Height(func() float32 {
			if slim() {
				return 56
			}
			return 95
		}),
		s.Background(theme.Colors.Bg),
		s.Overflow(s.Clip),
		s.Dynamic(func() s.Attr {
			switch mode() {
			case DockFloating:
				return s.Of(
					s.Radius(theme.RadiusXL),
					s.BorderWidth(1),
					s.BorderColor(theme.Colors.Line),
					s.Shadow(theme.ShadowFloat[0], theme.ShadowFloat[1:]...),
				)
			case DockTop:
				return s.Of(s.BorderWidth(0, 0, 1, 0), s.BorderColor(theme.Colors.Line))
			default:
				return s.Of(s.BorderWidth(1, 0, 0, 0), s.BorderColor(s.RGBA(255, 255, 255, 0.06)))
			}
		}),
	)

	return bar.Children(func() {
		// Edge SeekBar on top (docked) or bottom (top mode).
		ui.Show(func() bool { return st.Mode == nil || mode() != DockFloating }, func() {
			ui.Box().Style(
				s.Position(s.Absolute),
				s.Left(0),
				s.Right(0),
				s.ZIndex(5),
				s.Dynamic(func() s.Attr {
					if mode() == DockTop {
						return s.Bottom(0)
					}
					return s.Top(0)
				}),
			).Children(func() {
				components.SeekBar(components.SeekBarOptions{
					Label:    "Dock seek",
					Variant:  components.SeekBarEdge,
					Value:    st.PosSec,
					Max:      st.DurMax,
					Disabled: func() bool { return !st.HasTrack.Get() || st.DurSec.Get() <= 0 },
					OnSeek:   st.OnSeek,
				})
			})
		})

		// Left cluster: cover, title marquee, artist, like heart.
		coverHovered := ui.NewSignal(false)
		ui.Row().Style(
			s.Position(s.Absolute),
			s.Left(8),
			s.Top(0),
			s.Bottom(0),
			s.Right(func() float32 {
				w := float32(1280)
				if st.WindowWidth != nil && st.WindowWidth.Get() > 0 {
					w = st.WindowWidth.Get()
				}
				pad := float32(128)
				if slim() {
					pad = 112
				}
				r := w/2 + pad
				if r > w-120 {
					r = w - 120
				}
				return r
			}),
			s.Align(s.Center),
			s.Gap(10),
			s.MinWidth(0),
		).Children(func() {
			covBtn := ui.ButtonBase().
				Label("Open player").
				Tooltip("Open full player").
				OnClick(st.OnOpenPlayer).
				Style(
					s.Width(func() float32 {
						if slim() {
							return 40
						}
						return 68
					}),
					s.Height(func() float32 {
						if slim() {
							return 40
						}
						return 68
					}),
					s.Radius(func() float32 {
						if slim() {
							return theme.RadiusMD
						}
						return theme.RadiusLG
					}),
					s.Overflow(s.Clip),
					s.Shrink(0),
					s.Cursor(s.CursorPointer),
				)
			covBtn.OnHover(func(in bool) { coverHovered.Set(in) })
			covBtn.Children(func() {
				ui.Dynamic(func() {
					tr := st.Track.Get()
					components.CoverFill(tr.BestImage(), theme.RadiusLG, 160)
				})
				ui.Show(coverHovered, func() {
					ui.Box().Style(
						s.Position(s.Absolute),
						s.Insets(0),
						s.Background(s.RGBA(0, 0, 0, 0.55)),
						s.Align(s.Center),
						s.Justify(s.Center),
					).Children(func() {
						ui.Icon(theme.IconExpand).Style(s.Width(18), s.Height(18), s.TextColor(theme.Colors.Fg))
					})
				})
			})

			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
				components.Marquee(func() string {
					if tr := st.Track.Get(); tr.Title != "" {
						return tr.Title
					}
					return "Nothing playing"
				}, func() s.Attr {
					size := float32(15)
					if slim() {
						size = 13
					}
					return s.Of(
						s.Font("Figtree"),
						s.FontSize(size),
						s.FontWeight(s.Bold),
						s.TextColor(theme.Colors.Fg),
					)
				})

			ui.Row().Style(s.Align(s.Center), s.Gap(6), s.MinWidth(0)).Children(func() {
					ui.Text(func() string {
						if tr := st.Track.Get(); tr.Title != "" {
							if tr.Artist != "" {
								return tr.Artist
							}
							return "Unknown artist"
						}
						return "KaSaW Guest"
					}).Style(s.FontSize(11), s.TextColor(theme.Colors.Muted), s.SingleLine(true), s.MinWidth(0))

					if st.SourceLabel != nil {
						ui.Show(func() bool { return st.SourceLabel.Get() != "" }, func() {
							ui.Text(st.SourceLabel).Style(
								s.FontSize(9),
								s.FontWeight(s.Bold),
								s.Padding(1, 4),
								s.Radius(3),
								s.Shrink(0),
								s.Background(theme.Colors.Surface),
								s.TextColor(theme.Colors.Muted),
							)
						})
					}
				})
			})

			ui.ButtonBase().
				Label("Like track").
				Disabled(func() bool { return !st.HasTrack.Get() }).
				OnClick(st.OnFavorite).
				Style(
					s.Width(32),
					s.Height(32),
					s.Radius(16),
					s.Shrink(0),
					s.Align(s.Center),
					s.Justify(s.Center),
					s.Cursor(s.CursorPointer),
					s.Hover(s.Background(theme.Colors.Hover)),
					s.Disabled(s.Opacity(0.35)),
				).
				Children(func() {
					ui.Show(st.IsFavorite, func() {
						ui.Icon(theme.IconHeartFilled).Style(s.Width(18), s.Height(18), s.TextColor(theme.Colors.Accent))
					}, func() {
						ui.Icon(theme.IconHeart).Style(s.Width(18), s.Height(18), s.TextColor(theme.Colors.Muted))
					})
				})
		})

		// Center cluster: transport controls dead-center + duration readout.
		ui.Row().Style(
			s.Position(s.Absolute),
			s.Left(0),
			s.Right(0),
			s.Top(0),
			s.Bottom(0),
			s.Align(s.Center),
			s.Justify(s.Center),
		).Children(func() {
			hasQueue := func() bool { return st.QueueLen == nil || st.QueueLen.Get() > 0 }
			ui.Row().Style(
				s.Width(func() float32 {
					if slim() {
						return 196
					}
					return 223
				}),
				s.Align(s.Center),
				s.Justify(s.SpaceBetween),
			).Children(func() {
				shuffleSize := func() float32 {
					if slim() {
						return 16
					}
					return 19
				}
				prevNextSize := func() float32 {
					if slim() {
						return 18
					}
					return 22
				}
				playSize := func() float32 {
					if slim() {
						return 24
					}
					return 32
				}
				iconBtnFn := func(label string, icon *ui.SVG, sizeFn func() float32, dimmed func() bool, disabled func() bool, onClick func()) {
					ui.ButtonBase().
						Label(label).
						Disabled(disabled).
						OnClick(onClick).
						Style(
							s.Width(func() float32 {
								if slim() {
									return 28
								}
								return 32
							}),
							s.Height(func() float32 {
								if slim() {
									return 28
								}
								return 32
							}),
							s.Radius(theme.RadiusMD),
							s.Align(s.Center),
							s.Justify(s.Center),
							s.Cursor(s.CursorPointer),
							s.Hover(s.Background(theme.Colors.Hover), s.Scale(1.12)),
							s.Disabled(s.Opacity(0.35), s.Cursor(s.CursorNotAllowed)),
							s.FocusVisible(s.BorderWidth(2), s.BorderColor(theme.Colors.Accent)),
							ui.Animate(theme.DockBtnTransition),
						).
						Children(func() {
							ui.Icon(icon).Style(s.Width(sizeFn), s.Height(sizeFn), s.TextColor(func() s.Color {
								if dimmed != nil && dimmed() {
									return s.RGBA(242, 240, 234, 0.50)
								}
								return theme.Colors.Fg
							}))
						})
				}

				ui.Show(func() bool { return st.Shuffled.Get() && hasQueue() }, func() {
					iconBtnFn("Shuffle", theme.IconShuffleActive, shuffleSize, nil, func() bool { return !hasQueue() }, st.OnShuffle)
				}, func() {
					iconBtnFn("Shuffle", theme.IconShuffle, shuffleSize, func() bool { return true }, func() bool { return !hasQueue() }, st.OnShuffle)
				})

				iconBtnFn("Previous track", theme.IconPrev, prevNextSize, nil, func() bool { return !hasQueue() }, st.OnPrev)

				// Simple play/pause style (molow Dock.svelte playStyle="simple"):
				// bare glyph in fg inside a rounded-md chip with no background disc.
				ui.ButtonBase().
					Label("Play or pause").
					Disabled(func() bool { return !st.HasTrack.Get() }).
					OnClick(st.OnTogglePlay).
					Style(
						s.Width(func() float32 {
							if slim() {
								return 32
							}
							return 40
						}),
						s.Height(func() float32 {
							if slim() {
								return 32
							}
							return 40
						}),
						s.Radius(theme.RadiusMD),
						s.Background(s.Transparent),
						s.Align(s.Center),
						s.Justify(s.Center),
						s.Cursor(s.CursorPointer),
						s.Hover(s.Background(theme.Colors.Hover), s.Scale(1.12)),
						s.Disabled(s.Opacity(0.40), s.Cursor(s.CursorNotAllowed)),
						s.FocusVisible(s.BorderWidth(2), s.BorderColor(theme.Colors.Accent)),
						ui.Animate(theme.DockBtnTransition),
					).
					Children(func() {
						ui.Show(st.IsBuffering, func() {
							ui.Show(slim, func() {
								components.LoadingSpinner(18)
							}, func() {
								components.LoadingSpinner(22)
							})
						}, func() {
							ui.Show(st.IsPlaying, func() {
								ui.Icon(theme.IconPause).Style(s.Width(playSize), s.Height(playSize), s.TextColor(theme.Colors.Fg))
							}, func() {
								ui.Icon(theme.IconPlay).Style(s.Width(playSize), s.Height(playSize), s.TextColor(theme.Colors.Fg), s.Pose(s.Transform{X: -1.5}))
							})
						})
					})

				iconBtnFn("Next track", theme.IconNext, prevNextSize, nil, func() bool { return !hasQueue() }, st.OnNext)

				ui.Show(func() bool { return st.RepeatMode.Get() == molo.RepeatOne }, func() {
					iconBtnFn("Repeat one", theme.IconRepeatOne, shuffleSize, nil, func() bool { return !hasQueue() }, st.OnRepeat)
				}, func() {
					ui.Show(func() bool { return st.RepeatMode.Get() == molo.RepeatAll && hasQueue() }, func() {
						iconBtnFn("Repeat mode", theme.IconRepeatActive, shuffleSize, nil, func() bool { return !hasQueue() }, st.OnRepeat)
					}, func() {
						iconBtnFn("Repeat mode", theme.IconRepeat, shuffleSize, func() bool { return true }, func() bool { return !hasQueue() }, st.OnRepeat)
					})
				})
			})
		})

		// Duration label (vertically centered right of transport; hidden <= 879px per molow app.css).
		ui.Show(func() bool {
			return st.WindowWidth == nil || st.WindowWidth.Get() == 0 || st.WindowWidth.Get() > 879
		}, func() {
			ui.Row().Style(
				s.Position(s.Absolute),
				s.Left(func() float32 {
					w := float32(1280)
					if st.WindowWidth != nil && st.WindowWidth.Get() > 0 {
						w = st.WindowWidth.Get()
					}
					if slim() {
						return w/2 + 120
					}
					return w/2 + 136
				}),
				s.Top(0),
				s.Bottom(0),
				s.Align(s.Center),
			).Children(func() {
				ui.Text(func() string {
					if !st.HasTrack.Get() {
						return "0:00 / 0:00"
					}
					return formatClock(st.PosSec.Get()) + " / " + formatClock(st.DurSec.Get())
				}).Style(
					s.FontSize(11),
					s.TextColor(theme.Colors.Muted),
					s.SingleLine(true),
				)
			})
		})

		// Right cluster: Lyrics, Queue, Mute + Volume rail, Expand chevron.
		ui.Row().Style(
			s.Position(s.Absolute),
			s.Right(13),
			s.Top(0),
			s.Bottom(0),
			s.Align(s.Center),
			s.Gap(12),
		).Children(func() {
			ui.ButtonBase().
				Label("Lyrics").
				Tooltip("Lyrics").
				OnClick(st.OnOpenLyrics).
				Style(s.Width(30), s.Height(30), s.Radius(6), s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer), s.Hover(s.Background(theme.Colors.Hover))).
				Children(func() {
					ui.Icon(theme.IconLyrics).Style(s.Width(17), s.Height(17), s.TextColor(theme.Colors.Fg))
				})

			ui.ButtonBase().
				Label("Queue").
				Tooltip("Queue").
				OnClick(st.OnToggleQueue).
				Style(
					s.Width(30),
					s.Height(30),
					s.Radius(8),
					s.Align(s.Center),
					s.Justify(s.Center),
					s.Cursor(s.CursorPointer),
					s.Hover(s.Background(theme.Colors.Hover)),
					s.When(st.QueueOpen, s.Background(s.RGBA(217, 217, 217, 0.25))),
				).
				Children(func() {
					ui.Icon(theme.IconQueue).Style(s.Width(17), s.Height(17), s.TextColor(theme.Colors.Fg))
				})

			ui.Row().Style(s.Align(s.Center), s.Gap(4)).Children(func() {
				ui.ButtonBase().
					Label("Toggle mute").
					OnClick(st.OnToggleMute).
					Style(s.Width(28), s.Height(28), s.Radius(6), s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer), s.Hover(s.Background(theme.Colors.Hover))).
					Children(func() {
						ui.Show(func() bool { return st.Muted.Get() || st.Volume.Get() <= 0.001 }, func() {
							ui.Icon(theme.IconVolumeMute).Style(s.Width(16), s.Height(16), s.TextColor(theme.Colors.Muted))
						}, func() {
							ui.Icon(theme.IconVolume).Style(s.Width(16), s.Height(16), s.TextColor(theme.Colors.Fg))
						})
					})

				renderVolumeRail(st.Volume, st.Muted, st.OnVolume)
			})

			ui.ButtonBase().
				Label("Expand player").
				Tooltip("Expand full player").
				OnClick(st.OnOpenPlayer).
				Style(s.Width(28), s.Height(28), s.Radius(6), s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer), s.Hover(s.Background(theme.Colors.Hover))).
				Children(func() {
					ui.Icon(theme.IconChevronUp).Style(s.Width(16), s.Height(16), s.TextColor(theme.Colors.Fg))
				})
		})
	})
}

func renderVolumeRail(vol *ui.Signal[float64], muted *ui.Signal[bool], onVol func(float64)) {
	hovered := false
	sl := ui.SliderBase(vol, 0, 1).
		Label("Volume").
		Style(s.Width(60), s.Height(18), s.Cursor(s.CursorPointer))
	sl.OnHover(func(in bool) {
		hovered = in
		sl.Repaint()
	})
	sl.OnChange(func() {
		sl.Repaint()
		if onVol != nil {
			onVol(vol.Peek())
		}
	})
	ui.Effect(func() {
		vol.Get()
		muted.Get()
		sl.Repaint()
	})
	sl.Draw(func(p *ui.Painter, r ui.Rect) {
		const h float32 = 4
		cy := r.Y + r.H/2
		p.Fill(ui.Rect{X: r.X, Y: cy - h/2, W: r.W, H: h}, theme.Colors.Track, h/2)
		f := float32(vol.Peek())
		if muted.Peek() {
			f = 0
		}
		if f < 0 {
			f = 0
		} else if f > 1 {
			f = 1
		}
		fillW := r.W * f
		if fillW > 0 {
			p.Fill(ui.Rect{X: r.X, Y: cy - h/2, W: fillW, H: h}, theme.Colors.Accent, h/2)
		}
		if hovered {
			const kr float32 = 4
			cx := max(r.X+kr, min(r.X+fillW, r.X+r.W-kr))
			p.Fill(ui.Rect{X: cx - kr, Y: cy - kr, W: kr * 2, H: kr * 2}, theme.Colors.Accent, kr)
		}
	})
}

func formatClock(sec float64) string {
	if sec < 0 {
		sec = 0
	}
	total := int(time.Duration(sec * float64(time.Second)).Seconds())
	m := total / 60
	s := total % 60
	if s < 10 {
		return strconv.Itoa(m) + ":0" + strconv.Itoa(s)
	}
	return strconv.Itoa(m) + ":" + strconv.Itoa(s)
}
