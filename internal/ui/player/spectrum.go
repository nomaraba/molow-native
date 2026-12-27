package player

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"kasaw/internal/ui/theme"
)

const (
	SpectrumMinimalBars = 150
	SpectrumFullBars    = 256
	SpectrumLineWidth   = float32(3.8)
)

// Spectrum renders molow's rounded-bar audio visualizer (150 minimal / 256 full).
func Spectrum(bands func() []float32, height float32, barCount int, opacity float32) ui.Element {
	if height <= 0 {
		height = 72
	}
	if barCount <= 0 {
		barCount = SpectrumMinimalBars
	}
	if opacity <= 0 {
		opacity = 0.5
	}
	el := ui.Box().Style(s.Width(s.Fill), s.Height(height), s.Opacity(opacity))
	el.Draw(func(p *ui.Painter, r ui.Rect) {
		if bands == nil {
			return
		}
		if !p.ReduceMotion() {
			p.AnimationFrameRate(60)
		}
		raw := ui.Untrack(bands)
		if len(raw) == 0 {
			return
		}
		n := barCount
		if n > len(raw) {
			n = len(raw)
		}
		if n <= 0 {
			return
		}
		slot := r.W / float32(n)
		w := slot * 0.8
		if w < 1 {
			w = 1
		}
		if w > SpectrumLineWidth {
			w = SpectrumLineWidth
		}
		for i := 0; i < n; i++ {
			v := raw[i]
			if v < 0 {
				v = 0
			} else if v > 1 {
				v = 1
			}
			barH := w + v*(r.H-w)
			x := r.X + float32(i)*slot + (slot-w)/2
			y := r.Y + r.H - barH
			p.Fill(ui.Rect{X: x, Y: y, W: w, H: barH}, theme.Colors.Fg, w/2)
		}
	})
	return el
}
