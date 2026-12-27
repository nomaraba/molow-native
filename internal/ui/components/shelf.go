package components

import (
	"math"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"kasaw/internal/ui/theme"
)

// Physics constants matching molow frontend/src/lib/ui/HorizontalShelf.svelte.
const (
	ShelfDragThreshold      = 5.0
	ShelfDragLerpRate       = 24.0
	ShelfCoastDamping       = 3.6
	ShelfMaxCoastSpeed      = 3200.0
	ShelfMaxOverscroll      = 56.0
	ShelfOverscrollResist   = 140.0
	ShelfSpringStiffness    = 260.0
	ShelfSpringDamping      = 24.0
	ShelfSampleWindowMs     = 100.0
	ShelfOverscrollSnapDone = 0.2
)

// RubberBand applies molow's hyperbolic asymptotic overscroll resistance, capped at +-56px.
func RubberBand(over float64) float64 {
	if over == 0 {
		return 0
	}
	sign := 1.0
	if over < 0 {
		sign = -1.0
	}
	absOver := math.Abs(over)
	return -sign * (ShelfMaxOverscroll * absOver) / (absOver + ShelfOverscrollResist)
}

type dragSample struct {
	x float64
	t float64
}

// ShelfPhysics encapsulates pointer drag, velocity coasting, wall bounce, and
// hyperbolic rubber-band overscroll math for HorizontalShelf.
type ShelfPhysics struct {
	Offset           float64
	Target           float64
	MaxOffset        float64
	TargetOverscroll float64
	OverscrollX      float64
	OverscrollV      float64
	CoastVx          float64

	Dragging      bool
	MovedPastDrag bool
	startX        float64
	startY        float64
	startOffset   float64
	samples       []dragSample
}

// BeginDrag arms a pointer drag gesture.
func (sp *ShelfPhysics) BeginDrag(clientX, nowMs float64) {
	sp.BeginDragAt(clientX, 0, nowMs)
}

// BeginDragAt arms a pointer drag gesture recording both X and Y start coords.
func (sp *ShelfPhysics) BeginDragAt(clientX, clientY, nowMs float64) {
	sp.Dragging = true
	sp.MovedPastDrag = false
	sp.CoastVx = 0
	sp.OverscrollV = 0
	sp.TargetOverscroll = 0
	sp.OverscrollX = 0
	sp.Target = sp.Offset
	sp.startX = clientX
	sp.startY = clientY
	sp.startOffset = sp.Offset
	sp.samples = []dragSample{{x: clientX, t: nowMs}}
}

// MoveDrag updates target offset and rubber-band overscroll during pointer drag.
func (sp *ShelfPhysics) MoveDrag(clientX, nowMs float64) bool {
	return sp.MoveDragAt(clientX, sp.startY, nowMs)
}

// MoveDragAt updates Offset/Target directly (1:1 pointer tracking, avoiding any
// Offset-vs-Target tug-of-war or snap-back) once horizontal motion meets the
// threshold and dominates vertical motion.
func (sp *ShelfPhysics) MoveDragAt(clientX, clientY, nowMs float64) bool {
	if !sp.Dragging {
		return false
	}
	dx := clientX - sp.startX
	dy := clientY - sp.startY
	if !sp.MovedPastDrag && math.Abs(dx) >= ShelfDragThreshold && math.Abs(dx) >= math.Abs(dy) {
		sp.MovedPastDrag = true
	}
	if !sp.MovedPastDrag {
		return false
	}
	sp.samples = append(sp.samples, dragSample{x: clientX, t: nowMs})
	cutoff := nowMs - ShelfSampleWindowMs
	for len(sp.samples) > 2 && sp.samples[0].t < cutoff {
		sp.samples = sp.samples[1:]
	}

	raw := sp.startOffset - dx
	sp.Target = clampF64(raw, 0, sp.MaxOffset)
	sp.Offset = sp.Target
	over := raw - sp.Target
	sp.TargetOverscroll = RubberBand(over)
	sp.OverscrollX = sp.TargetOverscroll
	return true
}

// EndDrag releases the pointer and starts coasting velocity from recent samples
// (matching HorizontalShelf.svelte: no coast when stale or overscrolled).
func (sp *ShelfPhysics) EndDrag(nowMs float64) (suppressClick bool) {
	if !sp.Dragging {
		return false
	}
	moved := sp.MovedPastDrag
	sp.Dragging = false
	sp.MovedPastDrag = false
	sp.TargetOverscroll = 0
	sp.Target = sp.Offset
	if !moved {
		sp.samples = nil
		return false
	}

	sp.CoastVx = 0
	if n := len(sp.samples); n >= 2 {
		newest := sp.samples[n-1]
		oldest := sp.samples[0]
		dtMs := newest.t - oldest.t
		if nowMs-newest.t <= 90 && dtMs >= 8 && math.Abs(sp.OverscrollX) < 1 {
			vx := -(newest.x - oldest.x) / (dtMs / 1000.0)
			if vx > ShelfMaxCoastSpeed {
				vx = ShelfMaxCoastSpeed
			} else if vx < -ShelfMaxCoastSpeed {
				vx = -ShelfMaxCoastSpeed
			}
			sp.CoastVx = vx
		}
	}
	sp.samples = nil
	return true
}

// Step advances lerp, coast deceleration, wall bounce, and overscroll spring.
// Returns true when all motion has settled.
func (sp *ShelfPhysics) Step(dt float64) bool {
	if dt < 0.001 {
		dt = 0.001
	}
	if dt > 0.05 {
		dt = 0.05
	}

	if sp.Dragging {
		alpha := 1.0 - math.Exp(-ShelfDragLerpRate*dt)
		sp.Offset += (sp.Target - sp.Offset) * alpha
		sp.OverscrollX += (sp.TargetOverscroll - sp.OverscrollX) * alpha
		sp.OverscrollV = 0
		return false
	}

	active := false
	if math.Abs(sp.CoastVx) >= 2.0 {
		decay := math.Exp(-ShelfCoastDamping * dt)
		avgScale := (1.0 - decay) / (ShelfCoastDamping * dt)
		next := sp.Offset + sp.CoastVx*dt*avgScale
		sp.CoastVx *= decay

		if next <= 0 {
			if math.Abs(sp.CoastVx) > 40 {
				sp.OverscrollV = clampF64(-sp.CoastVx*0.45, -650, 650)
			}
			sp.Offset = 0
			sp.Target = 0
			sp.CoastVx = 0
		} else if next >= sp.MaxOffset {
			if math.Abs(sp.CoastVx) > 40 {
				sp.OverscrollV = clampF64(-sp.CoastVx*0.45, -650, 650)
			}
			sp.Offset = sp.MaxOffset
			sp.Target = sp.MaxOffset
			sp.CoastVx = 0
		} else {
			sp.Offset = next
			sp.Target = next
			active = true
		}
	} else {
		sp.CoastVx = 0
		if math.Abs(sp.Target-sp.Offset) >= 0.05 {
			alpha := 1.0 - math.Exp(-ShelfDragLerpRate*dt)
			sp.Offset += (sp.Target - sp.Offset) * alpha
			active = true
		} else {
			sp.Offset = sp.Target
		}
	}

	if math.Abs(sp.OverscrollX) >= ShelfOverscrollSnapDone || math.Abs(sp.OverscrollV) >= 1.0 {
		force := -ShelfSpringStiffness*sp.OverscrollX - ShelfSpringDamping*sp.OverscrollV
		sp.OverscrollV += force * dt
		sp.OverscrollX += sp.OverscrollV * dt
		active = true
	} else {
		sp.OverscrollX = 0
		sp.OverscrollV = 0
	}

	return !active
}

// ShelfOptions configures HorizontalShelf rendering and behavior.
type ShelfOptions struct {
	Title        string
	HideHeader   bool
	HeaderAction func()
	Leading      func()
	Content      func()
	// Exposed scroll controller for external Prev/Next buttons (e.g. HomePage hero header).
	Controller     *ShelfController
	ContainerWidth *ui.Signal[float32]
}

// ShelfController lets a parent header trigger Prev/Next scrolling and inspect state.
type ShelfController struct {
	CanPrev *ui.Signal[bool]
	CanNext *ui.Signal[bool]
	prevFn  func()
	nextFn  func()
}

// NewShelfController allocates a ShelfController.
func NewShelfController() *ShelfController {
	return &ShelfController{
		CanPrev: ui.NewSignal(false),
		CanNext: ui.NewSignal(false),
	}
}

func (sc *ShelfController) Prev() {
	if sc != nil && sc.prevFn != nil {
		sc.prevFn()
	}
}

func (sc *ShelfController) Next() {
	if sc != nil && sc.nextFn != nil {
		sc.nextFn()
	}
}

// shelfDragBridge forwards LMB pointer drag events from clickable cards/tracks
// inside a HorizontalShelf to the shelf's ShelfPhysics (because MyGo routes
// captured press/move/release exclusively to the child button that was pressed).
type shelfDragBridge struct {
	begin func(ev ui.PointerEvent)
	move  func(ev ui.PointerEvent)
	end   func(ev ui.PointerEvent) (suppressClick bool)
}

var activeShelfDrag *shelfDragBridge

// attachShelfDrag wraps a button's onClick so holding and dragging LMB horizontally
// over the button scrolls the enclosing HorizontalShelf and suppresses the click
// on release, while a normal click still invokes onClick.
func attachShelfDrag(btn ui.Element, onClick func()) func() {
	sd := activeShelfDrag
	if sd == nil {
		return onClick
	}
	skipClick := false
	btn.OnPointer(func(ev ui.PointerEvent) {
		if ev.Button != 0 || ev.Pointer == ui.PointerTouch {
			return
		}
		switch ev.Kind {
		case ui.PointerPress:
			skipClick = false
			sd.begin(ev)
		case ui.PointerMove:
			sd.move(ev)
		case ui.PointerRelease, ui.PointerCancel:
			if sd.end(ev) {
				skipClick = true
			}
		}
	})
	if onClick == nil {
		return nil
	}
	return func() {
		if skipClick {
			skipClick = false
			return
		}
		onClick()
	}
}

// HorizontalShelf renders a molow-style horizontal shelf with drag-to-scroll,
// inertia coasting, hyperbolic rubber-band overscroll, wheel panning, and
// optional prev/next circular buttons.
func HorizontalShelf(opts ShelfOptions) ui.Element {
	ctrl := opts.Controller
	if ctrl == nil {
		ctrl = NewShelfController()
	}

	scroll := ui.NewScrollState()
	phys := &ShelfPhysics{}
	overscrollX := ui.NewSignal(float32(0))
	ctx := ui.Current()
	var cancelAnim func()
	var lastAt time.Time
	animating := false

	syncButtons := func() {
		maxX := scroll.MaxX()
		if !phys.Dragging && maxX >= 0 {
			phys.MaxOffset = float64(maxX)
		}
		cur := scroll.X()
		ctrl.CanPrev.Set(cur > 1)
		ctrl.CanNext.Set(maxX-cur > 1)
	}

	stopGlide := func() {
		animating = false
		if cancelAnim != nil {
			cancelAnim()
			cancelAnim = nil
		}
		phys.CoastVx = 0
		phys.TargetOverscroll = 0
		phys.OverscrollX = 0
		phys.OverscrollV = 0
		overscrollX.Set(0)
	}

	startAnim := func() {
		if animating || ctx == nil {
			return
		}
		animating = true
		lastAt = time.Now()
		var tick func()
		tick = func() {
			if !animating {
				return
			}
			now := time.Now()
			dt := now.Sub(lastAt).Seconds()
			lastAt = now
			if !phys.Dragging {
				phys.MaxOffset = float64(scroll.MaxX())
			}
			done := phys.Step(dt)
			scroll.ScrollTo(float32(clampF64(phys.Offset, 0, phys.MaxOffset)), 0)
			overscrollX.Set(float32(phys.OverscrollX))
			syncButtons()
			if done {
				animating = false
				cancelAnim = nil
				return
			}
			cancelAnim = ctx.After(16*time.Millisecond, tick)
		}
		cancelAnim = ctx.After(16*time.Millisecond, tick)
	}

	scrollByPage := func(dir float64, viewportW float32) {
		stopGlide()
		step := float64(viewportW) * 0.75
		if step < 240 {
			step = 240
		}
		phys.MaxOffset = float64(scroll.MaxX())
		phys.Offset = float64(scroll.X())
		phys.Target = clampF64(phys.Offset+dir*step, 0, phys.MaxOffset)
		startAnim()
	}

	var scroller ui.Element
	ctrl.prevFn = func() {
		w := float32(640)
		if scroller.Bounds().W > 0 {
			w = scroller.Bounds().W
		}
		scrollByPage(-1, w)
	}
	ctrl.nextFn = func() {
		w := float32(640)
		if scroller.Bounds().W > 0 {
			w = scroller.Bounds().W
		}
		scrollByPage(1, w)
	}

	ui.OnCleanup(stopGlide)

	return ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
		if !opts.HideHeader {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8)).Children(func() {
				ui.Text(opts.Title).Style(
					s.Font("Figtree"),
					s.FontSize(20),
					s.FontWeight(s.Bold),
					s.TextColor(theme.Colors.Fg),
					s.SingleLine(true),
				)
				ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
					if opts.HeaderAction != nil {
						opts.HeaderAction()
					}
					ui.Show(func() bool { return ctrl.CanPrev.Get() || ctrl.CanNext.Get() }, func() {
						ShelfNavButtons(ctrl)
					})
				})
			})
		}

		stack := func() bool {
			return opts.Leading != nil && opts.ContainerWidth != nil && opts.ContainerWidth.Get() > 0 && opts.ContainerWidth.Get() < 900
		}
		ui.Box().Style(
			s.Width(s.Fill),
			s.Gap(20),
			s.Align(s.Start),
			s.Dynamic(func() s.Attr {
				if stack() {
					return s.Direction(s.Vertical)
				}
				return s.Direction(s.Horizontal)
			}),
		).Children(func() {
			if opts.Leading != nil {
				ui.Box().Style(s.Shrink(0)).Children(opts.Leading)
			}

			dragBridge := &shelfDragBridge{
				begin: func(ev ui.PointerEvent) {
					maxX := float64(scroll.MaxX())
					if maxX <= 0 {
						return
					}
					stopGlide()
					nowMs := float64(time.Now().UnixMilli())
					phys.MaxOffset = maxX
					phys.Offset = float64(scroll.X())
					phys.Target = phys.Offset
					phys.BeginDragAt(float64(ev.Window.X), float64(ev.Window.Y), nowMs)
				},
				move: func(ev ui.PointerEvent) {
					nowMs := float64(time.Now().UnixMilli())
					if phys.MoveDragAt(float64(ev.Window.X), float64(ev.Window.Y), nowMs) {
						scroll.ScrollTo(float32(phys.Offset), 0)
						overscrollX.Set(float32(phys.OverscrollX))
						syncButtons()
					}
				},
				end: func(_ ui.PointerEvent) bool {
					nowMs := float64(time.Now().UnixMilli())
					if phys.EndDrag(nowMs) {
						if math.Abs(phys.CoastVx) >= 2.0 || math.Abs(phys.OverscrollX) >= ShelfOverscrollSnapDone {
							startAnim()
						}
						return true
					}
					return false
				},
			}

			scroller = ui.Box().
				TrackScroll(scroll).
				ScrollbarAxes(false, false).
				Style(
					s.Grow(1),
					s.MinWidth(0),
					s.Padding(0, 0, 8, 0),
					s.Overflow(s.ScrollX),
					s.Dynamic(func() s.Attr {
						if stack() {
							return s.Width(s.Fill)
						}
						return s.Of()
					}),
				).
				Children(func() {
					ui.Box().Style(
						s.Shrink(0),
						s.Dynamic(func() s.Attr {
							return s.Pose(s.Transform{X: overscrollX.Get()})
						}),
					).Children(func() {
						if opts.Content == nil {
							return
						}
						prev := activeShelfDrag
						activeShelfDrag = dragBridge
						defer func() { activeShelfDrag = prev }()
						opts.Content()
					})
				})

			scrollerSize := scroller.Size()
			ui.Effect(func() {
				scrollerSize.Get()
				scroll.X()
				scroll.MaxX()
				syncButtons()
			})

			scroller.OnScroll(func(ev ui.ScrollEvent) bool {
				dx, dy := ev.Distance()
				delta := dx
				if delta == 0 && (ev.Mods&ui.Shift != 0) {
					delta = dy
				}
				if delta == 0 {
					return false
				}
				maxX := float64(scroll.MaxX())
				if maxX <= 0 {
					return false
				}
				phys.MaxOffset = maxX
				phys.Offset = float64(scroll.X())
				if !animating {
					phys.Target = phys.Offset
				}
				phys.Target = clampF64(phys.Target+float64(delta), 0, maxX)
				phys.CoastVx = 0
				startAnim()
				return true
			})

			scroller.OnPointer(func(ev ui.PointerEvent) {
				if ev.Button != 0 || ev.Pointer == ui.PointerTouch {
					return
				}
				switch ev.Kind {
				case ui.PointerPress:
					dragBridge.begin(ev)
				case ui.PointerMove:
					dragBridge.move(ev)
				case ui.PointerRelease, ui.PointerCancel:
					dragBridge.end(ev)
				}
			})
		})
	})
}

// ShelfNavButtons renders molow's 32x32 circular prev/next shelf buttons.
func ShelfNavButtons(ctrl *ShelfController) {
	btnStyle := s.Of(
		s.Width(32),
		s.Height(32),
		s.Radius(16),
		s.Background(theme.Colors.Bg),
		s.BorderWidth(1),
		s.BorderColor(theme.Colors.Line),
		s.Cursor(s.CursorPointer),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.Hover(s.Background(theme.Colors.Surface)),
		s.Disabled(s.Opacity(0.35), s.Cursor(s.CursorNotAllowed)),
		s.FocusVisible(s.BorderWidth(2), s.BorderColor(theme.Colors.Accent)),
	)
	ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
		ui.ButtonBase().
			Label("Scroll shelf left").
			Disabled(func() bool { return !ctrl.CanPrev.Get() }).
			OnClick(ctrl.Prev).
			Style(btnStyle).
			Children(func() {
				ui.Icon(theme.IconChevronLeft).Style(s.Width(15), s.Height(15), s.TextColor(theme.Colors.Fg))
			})
		ui.ButtonBase().
			Label("Scroll shelf right").
			Disabled(func() bool { return !ctrl.CanNext.Get() }).
			OnClick(ctrl.Next).
			Style(btnStyle).
			Children(func() {
				ui.Icon(theme.IconChevronRight).Style(s.Width(15), s.Height(15), s.TextColor(theme.Colors.Fg))
			})
	})
}
