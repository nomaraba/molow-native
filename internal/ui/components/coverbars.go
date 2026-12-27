package components

import (
	"math/rand"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"kasaw/internal/ui/theme"
)

const (
	coverBarCount = 6
	coverBarIdle  = float32(0.18)
)

// DownsampleSpectrumBuckets reduces the first 75% of FFT bands into 6 buckets
// using molow's formula (0.6*avg + 0.4*peak, clamped [0.18, 1]).
func DownsampleSpectrumBuckets(bands []float32, out *[coverBarCount]float32) {
	if len(bands) == 0 {
		for i := range out {
			out[i] = coverBarIdle
		}
		return
	}
	usable := int(float32(len(bands)) * 0.75)
	if usable < coverBarCount {
		usable = len(bands)
	}
	step := float32(usable) / float32(coverBarCount)
	for b := 0; b < coverBarCount; b++ {
		lo := int(float32(b) * step)
		hi := int(float32(b+1) * step)
		if hi <= lo {
			hi = lo + 1
		}
		if hi > len(bands) {
			hi = len(bands)
		}
		var sum, peak float32
		count := 0
		for i := lo; i < hi; i++ {
			v := bands[i]
			if v < 0 {
				v = 0
			} else if v > 1 {
				v = 1
			}
			sum += v
			if v > peak {
				peak = v
			}
			count++
		}
		avg := float32(0)
		if count > 0 {
			avg = sum / float32(count)
		}
		lvl := 0.6*avg + 0.4*peak
		if lvl < coverBarIdle {
			lvl = coverBarIdle
		} else if lvl > 1 {
			lvl = 1
		}
		out[b] = lvl
	}
}

// CoverBars renders molow's 6 animated vertical white bars overlaid on an active track cover.
func CoverBars(playing func() bool, bands func() []float32) ui.Element {
	var levels [coverBarCount]float32
	for i := range levels {
		levels[i] = coverBarIdle
	}
	ctx := ui.Current()
	el := ui.Box().Style(s.Width(28), s.Height(24))

	var cancel func()
	rng := rand.New(rand.NewSource(time.Now().UnixNano()))
	var tick func()
	tick = func() {
		if playing() {
			if b := bands; b != nil {
				if raw := b(); len(raw) > 0 {
					DownsampleSpectrumBuckets(raw, &levels)
					el.Repaint()
					cancel = ctx.After(33*time.Millisecond, tick)
					return
				}
			}
			for i := range levels {
				levels[i] = 0.2 + rng.Float32()*0.8
			}
		} else {
			for i := range levels {
				levels[i] = coverBarIdle
			}
		}
		el.Repaint()
		cancel = ctx.After(140*time.Millisecond, tick)
	}
	if ctx != nil {
		cancel = ctx.After(140*time.Millisecond, tick)
	}
	ui.OnCleanup(func() {
		if cancel != nil {
			cancel()
		}
	})

	el.Draw(func(p *ui.Painter, r ui.Rect) {
		const barW float32 = 3.5
		gap := (r.W - float32(coverBarCount)*barW) / float32(coverBarCount-1)
		if gap < 1 {
			gap = 1
		}
		for i := 0; i < coverBarCount; i++ {
			h := r.H * levels[i]
			if h < barW {
				h = barW
			}
			x := r.X + float32(i)*(barW+gap)
			y := r.Y + r.H - h
			p.Fill(ui.Rect{X: x, Y: y, W: barW, H: h}, theme.Colors.Fg, barW/2)
		}
	})
	return el
}
