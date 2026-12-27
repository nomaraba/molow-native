package components

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/netimage"

	"kasaw/internal/ui/theme"
)

// Cover renders remote artwork via ui/netimage with a crisp fallback glyph.
func Cover(url string, size, radius float32, circular bool) ui.Element {
	if circular {
		radius = size / 2
	}
	return ui.Box().
		Style(
			s.Width(size),
			s.Height(size),
			s.Radius(radius),
			s.Background(theme.Colors.Surface),
			s.Overflow(s.Clip),
			s.Align(s.Center),
			s.Justify(s.Center),
			s.Shrink(0),
		).
		Children(func() {
			if url != "" {
				netimage.Image(url, netimage.Options{
					Placeholder: theme.Colors.Surface,
					Fit:         ui.Cover,
					MaxSide:     int(size * 2),
				}).Style(s.Width(s.Fill), s.Height(s.Fill))
			} else {
				icon := theme.IconMusicNote
				if circular {
					icon = theme.IconUser
				}
				iconSize := size * 0.42
				if iconSize > 52 {
					iconSize = 52
				}
				if iconSize < 14 {
					iconSize = 14
				}
				ui.Icon(icon).Style(s.Width(iconSize), s.Height(iconSize), s.TextColor(theme.Colors.MutedSub))
			}
		})
}

// CoverFill renders artwork filling its parent width/height box (used by hero and album cover).
func CoverFill(url string, radius float32, maxSide int) ui.Element {
	return ui.Box().
		Style(
			s.Width(s.Fill),
			s.Height(s.Fill),
			s.Radius(radius),
			s.Background(theme.Colors.Surface),
			s.Overflow(s.Clip),
			s.Align(s.Center),
			s.Justify(s.Center),
		).
		Children(func() {
			if url != "" {
				netimage.Image(url, netimage.Options{
					Placeholder: theme.Colors.Surface,
					Fit:         ui.Cover,
					MaxSide:     maxSide,
				}).Style(s.Width(s.Fill), s.Height(s.Fill))
			} else {
				ui.Icon(theme.IconMusicNote).Style(s.Width(40), s.Height(40), s.TextColor(theme.Colors.MutedSub))
			}
		})
}
