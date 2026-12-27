package components

import (
	"math"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// LoadingSpinner renders molow's two orbiting square blocks cycling around a 2x2 grid.
func LoadingSpinner(size float32) ui.Element {
	if size <= 0 {
		size = 24
	}
	el := ui.Box().Style(s.Width(size), s.Height(size), s.Shrink(0))
	start := time.Now()
	el.Draw(func(p *ui.Painter, r ui.Rect) {
		if !p.ReduceMotion() {
			p.AnimationFrameRate(30)
		}
		inset := r.W * 0.12
		gap := r.W * 0.12
		block := float32(math.Floor(float64((r.W - 2*inset - gap) / 2)))
		if block < 2 {
			block = 2
		}
		step := block + gap
		elapsed := time.Since(start).Milliseconds()

		drawBlock := func(phaseMs int64, alpha float32) {
			const cycleMs = 1600
			t := float64((elapsed+phaseMs)%cycleMs) / float64(cycleMs)
			// 4 corner positions around the 2x2 grid.
			corners := [4][2]float32{
				{0, 0},
				{step, 0},
				{step, step},
				{0, step},
			}
			idx := int(t * 4) % 4
			next := (idx + 1) % 4
			local := float32(t*4 - math.Floor(t*4))
			// Hold first half of each segment, slide second half.
			var f float32
			if local > 0.5 {
				f = (local - 0.5) * 2
			}
			x := r.X + inset + corners[idx][0] + (corners[next][0]-corners[idx][0])*f
			y := r.Y + inset + corners[idx][1] + (corners[next][1]-corners[idx][1])*f
			p.Fill(ui.Rect{X: x, Y: y, W: block, H: block}, s.RGBA(242, 240, 234, alpha), 2)
		}
		drawBlock(0, 0.92)
		drawBlock(1000, 0.55)
	})
	return el
}
