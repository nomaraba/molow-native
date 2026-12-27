package dock

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"kasaw/internal/ui/theme"
)

const (
	SidebarDefaultWidth  float32 = 200
	SidebarMinWidth      float32 = 56
	SidebarMaxWidth      float32 = 280
	SidebarCollapseWidth float32 = 100
)

// SidebarOptions configures KaSaW's slim guest Sidebar (no multi-library switcher).
type SidebarOptions struct {
	Width         *ui.Signal[float32]
	ActiveNav     *ui.Signal[string] // "home" | "search"
	SessionActive *ui.Signal[bool]
	OnHome        func()
	OnSearch      func()
	OnEffects     func()
	OnSettings    func()
}

// Sidebar renders the resizable left rail with Home, Search, Effects, and Settings.
func Sidebar(opts SidebarOptions) ui.Element {
	if opts.Width == nil {
		opts.Width = ui.NewSignal(SidebarDefaultWidth)
	}
	collapsed := func() bool { return opts.Width.Get() < SidebarCollapseWidth }

	var dragging bool
	var startX float32
	var startW float32

	return ui.Row().Style(s.Height(s.Fill), s.Shrink(0)).Children(func() {
		ui.Column().Style(
			s.Width(opts.Width),
			s.Height(s.Fill),
			s.Background(theme.Colors.Bg),
			s.BorderWidth(0, 1, 0, 0),
			s.BorderColor(theme.Colors.Line),
			s.Padding(12, 8),
			s.Justify(s.SpaceBetween),
		).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(12)).Children(func() {
				// Compact guest brand header (replaces molow's multi-library switcher).
				ui.Row().Style(
					s.Width(s.Fill),
					s.Padding(6, 8),
					s.Radius(theme.RadiusLG),
					s.Align(s.Center),
					s.Justify(func() s.Alignment {
						if collapsed() {
							return s.Center
						}
						return s.Start
					}),
					s.Gap(8),
				).Children(func() {
					ui.Box().Style(
						s.Width(28),
						s.Height(28),
						s.Radius(14),
						s.Background(theme.Colors.Surface),
						s.BorderWidth(1),
						s.BorderColor(theme.Colors.Line),
						s.Align(s.Center),
						s.Justify(s.Center),
						s.Shrink(0),
					).Children(func() {
						ui.Text("K").Style(s.Font("Figtree"), s.FontSize(13), s.FontWeight(s.Bold), s.TextColor(theme.Colors.Accent))
					})
					ui.Show(func() bool { return !collapsed() }, func() {
						ui.Text("KaSaW").Style(s.Font("Figtree"), s.FontSize(13), s.FontWeight(s.Bold), s.TextColor(theme.Colors.Fg), s.SingleLine(true), s.MinWidth(0))
					})
				})

				ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
					navButton("Home", theme.IconHome, theme.IconHomeFilled, func() bool {
						return opts.ActiveNav != nil && opts.ActiveNav.Get() == "home"
					}, collapsed, opts.OnHome)
					navButton("Search", theme.IconSearch, theme.IconSearch, func() bool {
						return opts.ActiveNav != nil && opts.ActiveNav.Get() == "search"
					}, collapsed, opts.OnSearch)
				})
			})

			ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
				navButton("Effects", theme.IconSliders, theme.IconSliders, func() bool { return false }, collapsed, opts.OnEffects)
				navButton("Settings", theme.IconSettings, theme.IconSettings, func() bool { return false }, collapsed, opts.OnSettings)
			})
		})

		// Resizable right edge handle (8px hit strip).
		handle := ui.Box().Style(
			s.Width(6),
			s.Height(s.Fill),
			s.Cursor(s.CursorResizeEW),
			s.Hover(s.Background(s.RGBA(54, 136, 228, 0.35))),
		)
		handle.OnPointer(func(ev ui.PointerEvent) {
			if ev.Button != 0 {
				return
			}
			switch ev.Kind {
			case ui.PointerPress:
				dragging = true
				startX = ev.Window.X
				startW = opts.Width.Peek()
			case ui.PointerMove:
				if dragging {
					next := startW + (ev.Window.X - startX)
					if next < SidebarMinWidth {
						next = SidebarMinWidth
					} else if next > SidebarMaxWidth {
						next = SidebarMaxWidth
					}
					opts.Width.Set(next)
				}
			case ui.PointerRelease, ui.PointerCancel:
				dragging = false
			}
		})
	})
}

func navButton(label string, icon, activeIcon *ui.SVG, active func() bool, collapsed func() bool, onClick func()) {
	ui.ButtonBase().
		Label(label).
		Tooltip(label).
		OnClick(onClick).
		Style(
			s.Width(s.Fill),
			s.Height(32),
			s.Padding(0, 8),
			s.Gap(10),
			s.Radius(theme.RadiusMD),
			s.Align(s.Center),
			s.Justify(func() s.Alignment {
				if collapsed() {
					return s.Center
				}
				return s.Start
			}),
			s.Cursor(s.CursorPointer),
			s.Background(func() s.Color {
				if active() {
					return theme.Colors.Selected
				}
				return s.Transparent
			}),
			s.Hover(s.Background(theme.Colors.Hover)),
			s.FocusVisible(s.BorderWidth(2), s.BorderColor(theme.Colors.Accent)),
		).
		Children(func() {
			ui.Show(active, func() {
				ui.Icon(activeIcon).Style(s.Width(19), s.Height(19), s.TextColor(theme.Colors.Fg))
			}, func() {
				ui.Icon(icon).Style(s.Width(19), s.Height(19), s.TextColor(theme.Colors.Muted))
			})
			ui.Show(func() bool { return !collapsed() }, func() {
				ui.Text(label).Style(
					s.Font("Figtree"),
					s.FontSize(12),
					s.FontWeight(s.Medium),
					s.TextColor(func() s.Color {
						if active() {
							return theme.Colors.Fg
						}
						return theme.Colors.Muted
					}),
					s.SingleLine(true),
				)
			})
		})
}
