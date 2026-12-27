package components

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"kasaw/internal/ui/theme"
)

// SeekBarVariant selects AlbumPlayer's bar style or Dock's edge strip style.
type SeekBarVariant int

const (
	SeekBarNormal SeekBarVariant = iota
	SeekBarEdge
)

// SeekBarOptions configures a molow-style SeekBar.
type SeekBarOptions struct {
	Label    string
	Variant  SeekBarVariant
	Value    *ui.Signal[float64]
	Max      func() float64
	Disabled func() bool
	OnSeek   func(seconds float64)
}

// SeekBar renders either the AlbumPlayer 4px bar (fg fill, 10px hover thumb) or
// the Dock 3px->5px edge bar (accent fill, 10px hover thumb).
func SeekBar(opts SeekBarOptions) ui.Element {
	if opts.Label == "" {
		opts.Label = "Seek position"
	}
	height := float32(16)
	if opts.Variant == SeekBarEdge {
		height = 14
	}
	sl := ui.SliderBase(opts.Value, 0, opts.Max).
		Label(opts.Label).
		Disabled(opts.Disabled).
		Style(
			s.Width(s.Fill),
			s.Height(height),
			s.Cursor(s.CursorPointer),
			s.FocusVisible(s.Radius(4), s.BorderWidth(1), s.BorderColor(theme.Colors.Accent)),
		)

	hovered := false
	dragging := false

	sl.OnHover(func(on bool) {
		hovered = on
		sl.Repaint()
	})
	sl.OnPointer(func(ev ui.PointerEvent) {
		switch ev.Kind {
		case ui.PointerPress:
			dragging = true
			sl.Repaint()
		case ui.PointerRelease:
			if dragging {
				dragging = false
				if opts.OnSeek != nil {
					opts.OnSeek(opts.Value.Peek())
				}
				sl.Repaint()
			}
		case ui.PointerCancel:
			dragging = false
			sl.Repaint()
		}
	})
	sl.OnChange(func() {
		if !dragging && opts.OnSeek != nil {
			opts.OnSeek(opts.Value.Peek())
		}
		sl.Repaint()
	})

	ui.Effect(func() {
		opts.Value.Get()
		opts.Max()
		sl.Repaint()
	})

	sl.Draw(func(p *ui.Painter, r ui.Rect) {
		var (
			trackH float32
			fillC  s.Color
			trackC s.Color
		)
		if opts.Variant == SeekBarEdge {
			trackH = 3
			if hovered || dragging {
				trackH = 5
			}
			fillC = theme.Colors.Accent
			trackC = s.RGBA(242, 240, 234, 0.16)
		} else {
			trackH = 4
			fillC = theme.Colors.Fg
			trackC = s.RGBA(69, 69, 72, 0.55)
		}

		cy := r.Y + r.H/2
		if opts.Variant == SeekBarEdge {
			cy = r.Y + trackH/2
		}
		p.Fill(ui.Rect{X: r.X, Y: cy - trackH/2, W: r.W, H: trackH}, trackC, trackH/2)

		maxVal := ui.Untrack(opts.Max)
		frac := float32(0)
		if maxVal > 0 {
			frac = float32(clampF64(opts.Value.Peek()/maxVal, 0, 1))
		}
		fillW := r.W * frac
		if fillW > 0 {
			p.Fill(ui.Rect{X: r.X, Y: cy - trackH/2, W: fillW, H: trackH}, fillC, trackH/2)
		}
		if (hovered || dragging) && maxVal > 0 {
			const kr float32 = 5
			cx := max(r.X+kr, min(r.X+fillW, r.X+r.W-kr))
			p.Fill(ui.Rect{X: cx - kr, Y: cy - kr, W: kr * 2, H: kr * 2}, fillC, kr)
		}
	})
	return sl
}
