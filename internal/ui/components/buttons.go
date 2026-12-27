package components

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"kasaw/internal/ui/theme"
)

// PlayButton renders molow's h-8 split pill button ("Play all" + queue menu dropdown).
func PlayButton(label string, onPlay func(), onPlayNext func(), onAddQueue func(), onReplace func()) ui.Element {
	if label == "" {
		label = "Play all"
	}
	menuOpen := ui.NewSignal(false)
	var anchor ui.Element

	wrap := ui.Row().Style(
		s.Height(32),
		s.Radius(16),
		s.Background(theme.Colors.Fg),
		s.Overflow(s.Clip),
		s.Align(s.Center),
	)
	anchor = wrap

	wrap.Children(func() {
		ui.ButtonBase().
			Label(label).
			OnClick(onPlay).
			Style(
				s.Height(32),
				s.Padding(0, 10, 0, 14),
				s.Gap(6),
				s.Align(s.Center),
				s.Cursor(s.CursorPointer),
				s.Hover(s.Background(s.RGBA(0, 0, 0, 0.08))),
				s.FocusVisible(s.BorderWidth(2), s.BorderColor(theme.Colors.Accent)),
			).
			Children(func() {
				ui.Icon(theme.IconPlay).Style(s.Width(13), s.Height(13), s.TextColor(theme.Colors.BgDark))
				ui.Text(label).Style(
					s.Font("Figtree"),
					s.FontSize(12),
					s.FontWeight(s.Bold),
					s.TextColor(theme.Colors.BgDark),
				)
			})

		ui.Box().Style(s.Width(1), s.Height(18), s.Background(s.RGBA(19, 19, 21, 0.18)))

		ui.ButtonBase().
			Label("More play options").
			OnClick(func() { menuOpen.Set(!menuOpen.Peek()) }).
			Style(
				s.Width(28),
				s.Height(32),
				s.Align(s.Center),
				s.Justify(s.Center),
				s.Cursor(s.CursorPointer),
				s.Hover(s.Background(s.RGBA(0, 0, 0, 0.08))),
			).
			Children(func() {
				ui.Icon(theme.IconChevronDown).Style(s.Width(13), s.Height(13), s.TextColor(theme.Colors.BgDark))
			})
	})

	ui.Popover(anchor, menuOpen, func(panel ui.Element) {
		panel.Style(
			s.Width(220),
			s.Padding(6),
			s.Gap(2),
			s.Radius(theme.RadiusMD),
			s.Background(theme.Colors.Surface),
			s.BorderWidth(1),
			s.BorderColor(theme.Colors.Line),
			s.Shadow(theme.ShadowMenu[0], theme.ShadowMenu[1:]...),
		)
		item := func(text string, fn func()) {
			ui.ButtonBase().
				Label(text).
				OnClick(func() {
					menuOpen.Set(false)
					if fn != nil {
						fn()
					}
				}).
				Style(
					s.Width(s.Fill),
					s.Height(32),
					s.Padding(0, 10),
					s.Radius(4),
					s.Justify(s.Start),
					s.Align(s.Center),
					s.Cursor(s.CursorPointer),
					s.Hover(s.Background(theme.Colors.Hover)),
				).
				Children(func() {
					ui.Text(text).Style(s.FontSize(12), s.TextColor(theme.Colors.Fg))
				})
		}
		item("Add to next", onPlayNext)
		item("Add to Queue", onAddQueue)
		item("Clear queue and play", onReplace)
	})

	return wrap
}

// CardPlayButton renders molow's 44x44 circular play button overlaid on cards.
func CardPlayButton(label string, visible func() bool, onClick func()) ui.Element {
	if label == "" {
		label = "Play"
	}
	btn := ui.ButtonBase().
		Label(label).
		Style(
			s.Width(44),
			s.Height(44),
			s.Radius(22),
			s.Background(s.RGBA(19, 19, 21, 0.72)),
			s.Align(s.Center),
			s.Justify(s.Center),
			s.Cursor(s.CursorPointer),
			s.Opacity(func() float32 {
				if visible == nil || visible() {
					return 1
				}
				return 0
			}),
			s.Hover(s.Background(theme.Colors.BgDark), s.Scale(1.08)),
			s.FocusVisible(s.Opacity(1), s.BorderWidth(2), s.BorderColor(theme.Colors.Accent)),
		)
	btn.OnClick(attachShelfDrag(btn, onClick))
	return btn.Children(func() {
		ui.Icon(theme.IconPlay).Style(s.Width(18), s.Height(18), s.TextColor(theme.Colors.Fg))
	})
}
