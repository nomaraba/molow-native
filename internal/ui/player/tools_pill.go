package player

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"kasaw/internal/ui/theme"
)

// ToolsPillOptions configures molow's bottom-right 180x45 AlbumPlayerTools pill.
type ToolsPillOptions struct {
	LyricsOpen       *ui.Signal[bool]
	QueueOpen        *ui.Signal[bool]
	TranslateEnabled *ui.Signal[bool]
	OnToggleLyrics   func()
	OnToggleQueue    func()
	OnToggleTrans    func()
	OnSwitchLyrics   func()
	OnOpenEffects    func()
	OnOpenSettings   func()
}

// ToolsPill renders the 5-button floating translucent pill in AlbumPlayer
// matching molow AlbumPlayerTools.svelte (180x45, bg-surface/30, 5 equal cols).
func ToolsPill(opts ToolsPillOptions) ui.Element {
	return ui.Row().Style(
		s.Position(s.Absolute),
		s.Right(13),
		s.Bottom(13),
		s.Width(180),
		s.Height(45),
		s.Padding(0, 6),
		s.Radius(23),
		s.Background(s.RGBA(47, 47, 50, 0.30)),
		s.Align(s.Center),
		s.ZIndex(20),
	).Children(func() {
		toolBtn("Lyrics", theme.IconLyrics, func() bool {
			return opts.LyricsOpen != nil && opts.LyricsOpen.Get()
		}, opts.OnToggleLyrics, opts.OnSwitchLyrics)

		toolBtn("Queue", theme.IconQueue, func() bool {
			return opts.QueueOpen != nil && opts.QueueOpen.Get()
		}, opts.OnToggleQueue, nil)

		toolBtn("Translate lyrics", theme.IconTranslate, func() bool {
			return opts.TranslateEnabled != nil && opts.TranslateEnabled.Get()
		}, opts.OnToggleTrans, nil)

		toolBtn("Effects", theme.IconSliders, nil, opts.OnOpenEffects, nil)
		toolBtn("Settings", theme.IconSettings, nil, opts.OnOpenSettings, nil)
	})
}

func toolBtn(label string, icon *ui.SVG, active func() bool, onClick func(), onRightClick func()) {
	btn := ui.ButtonBase().
		Label(label).
		Tooltip(label).
		OnClick(onClick).
		Style(
			s.Grow(1),
			s.MinWidth(0),
			s.Height(36),
			s.Radius(18),
			s.Align(s.Center),
			s.Justify(s.Center),
			s.Cursor(s.CursorPointer),
			s.Hover(s.Background(s.RGBA(47, 47, 50, 0.55))),
			s.FocusVisible(s.BorderWidth(2), s.BorderColor(theme.Colors.Accent)),
			ui.Animate(theme.DockBtnTransition),
		)
	if onRightClick != nil {
		btn.OnMenuPress(func(ui.Point) { onRightClick() })
	}
	btn.Children(func() {
		ui.Icon(icon).Style(s.Width(21), s.Height(21), s.TextColor(func() s.Color {
			if active != nil && active() {
				return theme.Colors.Fg
			}
			return s.RGBA(242, 240, 234, 0.80)
		}))

		// Full-width bottom row keeps the 4px indicator dead-center under the glyph.
		ui.Row().
			IgnoreInput(true).
			Style(
				s.Position(s.Absolute),
				s.Left(0),
				s.Right(0),
				s.Bottom(3),
				s.Justify(s.Center),
				s.Align(s.Center),
			).
			Children(func() {
				ui.Box().Style(
					s.Width(4),
					s.Height(4),
					s.Radius(2),
					s.Background(func() s.Color {
						if active != nil && active() {
							return theme.Colors.Fg
						}
						return s.Transparent
					}),
				)
			})
	})
}
