package theme

import (
	"math"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Radii matching molow app.css (--radius-sm, md, lg, xl).
const (
	RadiusSM float32 = 4
	RadiusMD float32 = 6
	RadiusLG float32 = 8
	RadiusXL float32 = 16
)

// Dual-layer shadows matching molow app.css.
var (
	ShadowMenu = []s.BoxShadow{
		{Y: 12, Blur: 32, Color: s.RGBA(0, 0, 0, 0.50)},
		{Y: 2, Blur: 6, Color: s.RGBA(0, 0, 0, 0.35)},
	}
	ShadowFloat = []s.BoxShadow{
		{Y: 18, Blur: 48, Color: s.RGBA(0, 0, 0, 0.45)},
		{Y: 2, Blur: 8, Color: s.RGBA(0, 0, 0, 0.30)},
	}
	ShadowLift = []s.BoxShadow{
		{Y: 10, Blur: 24, Color: s.RGBA(0, 0, 0, 0.55)},
		{Y: 1, Blur: 3, Color: s.RGBA(0, 0, 0, 0.40)},
	}
)

// Motion constants matching molow frontend/src/app.css.
const (
	DurFast      = 120 * time.Millisecond // --dur-fast (queue slide, row hover)
	DurDock      = 140 * time.Millisecond // .dock-btn, .dock-play, .seek-thumb, .volume-thumb
	DurZoom      = 150 * time.Millisecond // .frame-zoom
	DurCardBg    = 160 * time.Millisecond // .card-tile background
	DurPanel     = 180 * time.Millisecond // --dur-panel (scrim fade)
	DurPopover   = 250 * time.Millisecond // --dur-popover (popovers & dialogs)
	DurCardScale = 300 * time.Millisecond // .card-tile scale
	DurSheetIn   = 320 * time.Millisecond // .album-sheet.open entry
	DurSheetOut  = 420 * time.Millisecond // .album-sheet exit
	DurStage     = 420 * time.Millisecond // .player-stage shift
)

// Easing curves matching molow frontend/src/app.css and AlbumPlayer.svelte.
var (
	EasePanel    = ui.CubicBezier(0.4, 0, 0.2, 1)    // --ease-panel
	EaseSheet    = EasePanel                         // .album-sheet
	EaseOut      = ui.CubicBezier(0.16, 1, 0.3, 1)   // --ease-out
	EaseSpring   = ui.CubicBezier(0.22, 1.12, 0.36, 1) // --ease-spring
	EaseStage    = ui.CubicBezier(0.22, 1, 0.36, 1)  // .player-stage transform
	EaseCard     = ui.CubicBezier(0.32, 0.72, 0, 1)  // .card-tile scale
	EaseQueueIn  = ui.CubicBezier(0, 0, 0.58, 1)     // --queue-enter-ease
	EaseQueueOut = ui.CubicBezier(0.42, 0, 1, 1)     // --queue-exit-ease
)

// Shared compositor-only transitions matching molow app.css (MyGo automatically
// respects Preferences.ReduceMotion for Pose, Position, and Size).
var (
	DockBtnTransition = &ui.Transition{
		Animation: ui.Animation{Duration: DurDock, Ease: ui.EaseInOut},
		Colors:    true,
		Opacity:   true,
		Pose:      true,
	}
	DockPlayTransition = &ui.Transition{
		Animation: ui.Animation{Duration: DurDock, Ease: ui.EaseInOut},
		Colors:    true,
		Opacity:   true,
		Pose:      true,
	}
	CardTileTransition = &ui.Transition{
		Animation: ui.Animation{Duration: DurCardScale, Ease: EaseCard},
		Colors:    true,
		Pose:      true,
	}
	FrameZoomTransition = &ui.Transition{
		Animation: ui.Animation{Duration: DurZoom, Ease: ui.EaseOut},
		Pose:      true,
	}
	PopoverTransition = &ui.Transition{
		Animation: ui.Animation{Duration: DurPopover, Ease: EaseSpring},
		Opacity:   true,
		Pose:      true,
	}
	DialogTransition = &ui.Transition{
		Animation: ui.Animation{Duration: DurPopover, Ease: EaseSpring},
		Opacity:   true,
		Pose:      true,
	}
	StageTransition = &ui.Transition{
		Animation: ui.Animation{Duration: DurStage, Ease: EaseStage},
		Position:  true,
		Pose:      true,
	}
	LyricsFadeTransition = &ui.Transition{
		Animation: ui.Animation{Duration: DurCardScale, Ease: ui.EaseOut},
		Opacity:   true,
	}
)

// SpringSmooth is the critically-damped feel used for molow sheets and smooth scroll.
var SpringSmooth = ui.Animation{
	Spring: ui.SpringOptions{Stiffness: 170, Damping: 26, Mass: 1},
}

// EaseOutExpo matches molow --ease-out: cubic-bezier(0.16, 1, 0.3, 1).
func EaseOutExpo(t float32) float32 {
	if t >= 1 {
		return 1
	}
	if t <= 0 {
		return 0
	}
	return 1 - float32(math.Pow(2, float64(-10*t)))
}

// EaseInOutCubic matches molow lyrics glide curve.
func EaseInOutCubic(t float32) float32 {
	if t < 0.5 {
		return 4 * t * t * t
	}
	u := -2*t + 2
	return 1 - (u*u*u)/2
}

// ReadableAccent lifts an RGB accent color toward white so its relative
// luminance reaches at least targetLuma (0.62 in molow AlbumPlayerQueue).
func ReadableAccent(c s.Color, targetLuma float64) s.Color {
	if targetLuma <= 0 {
		targetLuma = 0.62
	}
	r := float64(c.R) / 255.0
	g := float64(c.G) / 255.0
	b := float64(c.B) / 255.0
	luma := 0.2126*r + 0.7152*g + 0.0722*b
	if luma >= targetLuma || luma >= 1.0 {
		return c
	}
	t := (targetLuma - luma) / (1.0 - luma)
	lift := func(v uint8) uint8 {
		return uint8(math.Round(float64(v) + (255.0-float64(v))*t))
	}
	return s.RGBA(lift(c.R), lift(c.G), lift(c.B), float32(c.A)/255.0)
}
