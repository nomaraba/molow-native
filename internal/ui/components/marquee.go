package components

import (
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const marqueeGap float32 = 32

// Marquee renders text that gently scrolls horizontally at display refresh rate
// when wider than its container (matching molow Marquee.svelte: 10% hold,
// 80% sweep, 10% hold, pauses in place on hover).
// textStyle must be a constant style bundle (no reactive closures) for ShapeText.
func Marquee(text func() string, textStyle func() s.Attr) ui.Element {
	hovered := false
	pausedAt := time.Duration(0)
	cycleStart := time.Now()
	lastText := ""
	pausedOffset := float32(0)

	wrap := ui.Box().Style(s.Width(s.Fill), s.MinWidth(0), s.Overflow(s.Clip))
	wrap.OnHover(func(in bool) {
		if in == hovered {
			return
		}
		hovered = in
		if in {
			pausedAt = time.Since(cycleStart)
		} else {
			cycleStart = time.Now().Add(-pausedAt)
		}
		wrap.Repaint()
	})
	wrap.Draw(func(p *ui.Painter, r ui.Rect) {
		txt := text()
		if txt == "" {
			lastText = ""
			return
		}
		if txt != lastText {
			lastText = txt
			cycleStart = time.Now()
			pausedAt = 0
			pausedOffset = 0
		}
		layout := p.ShapeText(txt, ui.Untrack(textStyle), s.Unbounded)
		textW := layout.Width
		y := r.Y + (r.H-layout.Height)/2

		p.Clip(r, 0, func() {
			if textW <= r.W+1 {
				cycleStart = time.Now()
				pausedAt = 0
				pausedOffset = 0
				p.Text(layout, r.X, y, s.Hex("#f2f0ea"))
				return
			}
			shift := textW + marqueeGap
			durSec := float64(shift) / 30.0
			if durSec < 7 {
				durSec = 7
			}

			var off float32
			if hovered || p.ReduceMotion() {
				off = pausedOffset
			} else {
				p.AnimationFrameRate(60)
				elapsed := time.Since(cycleStart).Seconds()
				prog := elapsed / durSec
				prog -= float64(int(prog))
				switch {
				case prog < 0.10:
					off = 0
				case prog < 0.90:
					t := float32((prog - 0.10) / 0.80)
					off = -shift * t
				default:
					off = -shift
				}
				pausedOffset = off
			}

			x := r.X + off
			p.Text(layout, x, y, s.Hex("#f2f0ea"))
			p.Text(layout, x+shift, y, s.Hex("#f2f0ea"))
		})
	})

	// Reserve layout height based on textStyle via an invisible spacer.
	return wrap.Children(func() {
		ui.Text(text).Style(s.Dynamic(textStyle), s.SingleLine(true), s.Invisible(true))
	})
}
