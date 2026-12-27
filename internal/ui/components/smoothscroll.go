package components

import (
	"math"
	"time"

	"github.com/egoist/mygo/ui"
)

// Spring constants matching molow frontend/src/lib/ui/smooth-scroll.ts.
const (
	SmoothScrollStiffness = 170.0
	SmoothScrollDamping   = 26.0
	SmoothScrollMaxStep   = 0.008
	SmoothScrollSettlePos = 0.05
	SmoothScrollSettleVel = 2.0
)

// SmoothScrollState drives a near-critically-damped vertical spring scroll
// (STIFFNESS=170, DAMPING=26, sub-stepped semi-implicit Euler).
type SmoothScrollState struct {
	Scroll   *ui.ScrollState
	Target   float64
	Current  float64
	Velocity float64
	running  bool
	lastAt   time.Time
	cancel   func()
}

// NewSmoothScrollState returns an initialized SmoothScrollState.
func NewSmoothScrollState() *SmoothScrollState {
	return &SmoothScrollState{
		Scroll: ui.NewScrollState(),
	}
}

// Step advances the spring by dt seconds using sub-stepped semi-implicit Euler.
// Returns true if the spring has settled at Target.
func (ss *SmoothScrollState) Step(dt float64) bool {
	if dt < 0.001 {
		dt = 0.001
	}
	if dt > 0.05 {
		dt = 0.05
	}
	steps := int(math.Ceil(dt / SmoothScrollMaxStep))
	if steps < 1 {
		steps = 1
	}
	h := dt / float64(steps)
	for i := 0; i < steps; i++ {
		acc := -SmoothScrollStiffness*(ss.Current-ss.Target) - SmoothScrollDamping*ss.Velocity
		ss.Velocity += acc * h
		ss.Current += ss.Velocity * h
	}
	if math.Abs(ss.Target-ss.Current) < SmoothScrollSettlePos && math.Abs(ss.Velocity) < SmoothScrollSettleVel {
		ss.Current = ss.Target
		ss.Velocity = 0
		return true
	}
	return false
}

// Stop halts any active spring flight and snaps to the container's current Y.
func (ss *SmoothScrollState) Stop() {
	if ss.cancel != nil {
		ss.cancel()
		ss.cancel = nil
	}
	ss.running = false
	ss.Velocity = 0
	if ss.Scroll != nil {
		y := float64(ss.Scroll.Y())
		ss.Current = y
		ss.Target = y
	}
}

// Restore jumps immediately to y without animation.
func (ss *SmoothScrollState) Restore(y float32) {
	ss.Stop()
	if y < 0 {
		y = 0
	}
	ss.Current = float64(y)
	ss.Target = float64(y)
	if ss.Scroll != nil {
		ss.Scroll.ScrollTo(0, y)
	}
}

// Attach wires wheel events on el to SmoothScrollState's spring loop.
func (ss *SmoothScrollState) Attach(el ui.Element, ctx *ui.Context) {
	el.TrackScroll(ss.Scroll)
	el.OnScroll(func(ev ui.ScrollEvent) bool {
		if ev.Precise {
			// Touchpad gestures already provide momentum; sync target directly.
			ss.Stop()
			return false
		}
		_, dy := ev.Distance()
		if dy == 0 {
			return false
		}
		if ctx != nil && ctx.Preferences().ReduceMotion {
			maxY := float64(ss.Scroll.MaxY())
			next := clampF64(float64(ss.Scroll.Y())+float64(dy), 0, maxY)
			ss.Restore(float32(next))
			return true
		}
		if !ss.running {
			ss.Current = float64(ss.Scroll.Y())
			ss.Target = ss.Current
			ss.Velocity = 0
		}
		maxY := float64(ss.Scroll.MaxY())
		ss.Target = clampF64(ss.Target+float64(dy), 0, maxY)
		ss.startLoop(ctx)
		return true
	})
	ui.OnCleanup(ss.Stop)
}

func (ss *SmoothScrollState) startLoop(ctx *ui.Context) {
	if ss.running || ctx == nil {
		return
	}
	ss.running = true
	ss.lastAt = time.Now()
	var tick func()
	tick = func() {
		if !ss.running {
			return
		}
		now := time.Now()
		dt := now.Sub(ss.lastAt).Seconds()
		ss.lastAt = now
		maxY := float64(ss.Scroll.MaxY())
		if ss.Target > maxY {
			ss.Target = maxY
		}
		done := ss.Step(dt)
		ss.Scroll.ScrollTo(0, float32(clampF64(ss.Current, 0, maxY)))
		if done {
			ss.running = false
			ss.cancel = nil
			return
		}
		ss.cancel = ctx.After(16*time.Millisecond, tick)
	}
	ss.cancel = ctx.After(16*time.Millisecond, tick)
}

func clampF64(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if hi < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
