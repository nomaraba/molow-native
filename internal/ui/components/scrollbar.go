package components

import (
	"math"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	scrollbarMinThumb      float32 = 28
	scrollbarRailWidth     float32 = 18
	scrollbarTrackRestW    float32 = 2
	scrollbarTrackExpandW  float32 = 10
	scrollbarPadY          float32 = 4
	scrollbarLingerMs              = 2000 * time.Millisecond
	scrollbarIdleMs                = 4000 * time.Millisecond
	scrollbarFadeDuration          = 200 * time.Millisecond
	scrollbarExpandDur             = 180 * time.Millisecond
)

var scrollbarExpandEase = ui.CubicBezier(0.2, 0.9, 0.2, 1)

// ScrollbarMetrics holds computed vertical overlay scrollbar geometry matching
// molow frontend/src/lib/ui/scrollbar.ts.
type ScrollbarMetrics struct {
	Scrollable     bool
	ThumbHeight    float32
	ThumbOffset    float32
	MaxScroll      float32
	MaxThumbOffset float32
	ScrollPercent  int
}

// ComputeScrollbarMetrics computes vertical overlay scrollbar geometry and
// clamped scroll percentage, ignoring sub-pixel overflow (<= 1 DIP).
func ComputeScrollbarMetrics(scrollTop, clientHeight, scrollHeight, trackHeight, minThumbHeight float32) ScrollbarMetrics {
	if minThumbHeight <= 0 {
		minThumbHeight = scrollbarMinThumb
	}
	if clientHeight <= 0 || scrollHeight <= 0 || trackHeight <= 0 {
		return ScrollbarMetrics{}
	}
	maxScroll := scrollHeight - clientHeight
	if maxScroll <= 1 {
		return ScrollbarMetrics{}
	}
	thumbHeight := (clientHeight / scrollHeight) * trackHeight
	if thumbHeight < minThumbHeight {
		thumbHeight = minThumbHeight
	}
	if thumbHeight > trackHeight {
		thumbHeight = trackHeight
	}
	maxThumbOffset := trackHeight - thumbHeight
	if maxThumbOffset < 0 {
		maxThumbOffset = 0
	}
	progress := scrollTop / maxScroll
	if progress < 0 {
		progress = 0
	} else if progress > 1 {
		progress = 1
	}
	thumbOffset := progress * maxThumbOffset
	scrollPercent := int(math.Round(float64(progress * 100)))
	return ScrollbarMetrics{
		Scrollable:     true,
		ThumbHeight:    thumbHeight,
		ThumbOffset:    thumbOffset,
		MaxScroll:      maxScroll,
		MaxThumbOffset: maxThumbOffset,
		ScrollPercent:  scrollPercent,
	}
}

// ScrollTopFromDrag maps a pointer drag delta along the track to a clamped scrollTop.
func ScrollTopFromDrag(startScrollTop, deltaY, maxScroll, maxThumbOffset float32) float32 {
	if maxScroll <= 0 || maxThumbOffset <= 0 {
		return 0
	}
	next := startScrollTop + (deltaY/maxThumbOffset)*maxScroll
	if next < 0 {
		return 0
	}
	if next > maxScroll {
		return maxScroll
	}
	return next
}

// ScrollTopFromTrackClick maps a track click offset to a scrollTop centering the thumb.
func ScrollTopFromTrackClick(clickOffsetY, thumbHeight, trackHeight, maxScroll float32) float32 {
	maxThumbOffset := trackHeight - thumbHeight
	if maxScroll <= 0 || maxThumbOffset <= 0 {
		return 0
	}
	targetOffset := clickOffsetY - thumbHeight/2
	if targetOffset < 0 {
		targetOffset = 0
	} else if targetOffset > maxThumbOffset {
		targetOffset = maxThumbOffset
	}
	return (targetOffset / maxThumbOffset) * maxScroll
}

// CustomScrollbar renders molow's ScrollBar.svelte overlay scrollbar along the
// right edge of container/scroller. Ensure scroller has ScrollbarAxes(false, false).
func CustomScrollbar(container ui.Element, scroller ui.Element, scroll *ui.ScrollState, smooth *SmoothScrollState, label string) {
	if scroller == (ui.Element{}) || scroll == nil {
		return
	}
	ctx := ui.Current()

	containerHovered := ui.NewSignal(false)
	railHovered := ui.NewSignal(false)
	dragging := ui.NewSignal(false)
	linger := ui.NewSignal(false)
	idleHidden := ui.NewSignal(false)

	var (
		cancelLinger func()
		cancelIdle   func()
		dragStartY   float32
		dragStartTop float32
	)

	stopLinger := func() {
		if cancelLinger != nil {
			cancelLinger()
			cancelLinger = nil
		}
		linger.Set(false)
	}
	startLinger := func() {
		if cancelLinger != nil {
			cancelLinger()
			cancelLinger = nil
		}
		linger.Set(true)
		if ctx != nil {
			cancelLinger = ctx.After(scrollbarLingerMs, func() {
				linger.Set(false)
				cancelLinger = nil
			})
		}
	}
	stopIdle := func() {
		if cancelIdle != nil {
			cancelIdle()
			cancelIdle = nil
		}
	}
	noteActivity := func() {
		idleHidden.Set(false)
		stopIdle()
		if ctx != nil {
			cancelIdle = ctx.After(scrollbarIdleMs, func() {
				cancelIdle = nil
				idleHidden.Set(true)
			})
		}
	}
	ui.OnCleanup(func() {
		stopLinger()
		stopIdle()
	})

	if container != (ui.Element{}) {
		container.OnHover(func(in bool) {
			containerHovered.Set(in)
			if in {
				stopLinger()
				noteActivity()
				return
			}
			stopIdle()
			idleHidden.Set(false)
			if !railHovered.Peek() && !dragging.Peek() {
				startLinger()
			}
		})
	}

	ui.Watch(scroll.Y, func(y, prev float32) {
		if y != prev {
			noteActivity()
		}
	})

	metricsFn := func() ScrollbarMetrics {
		vpH := scroller.Size().Get().Height
		maxY := scroll.MaxY()
		y := scroll.Y()
		trackH := vpH - 2*scrollbarPadY
		return ComputeScrollbarMetrics(y, vpH, vpH+maxY, trackH, scrollbarMinThumb)
	}
	visibleFn := func() bool {
		return dragging.Get() || (!idleHidden.Get() && (containerHovered.Get() || railHovered.Get() || linger.Get()))
	}
	expandedFn := func() bool {
		return railHovered.Get() || dragging.Get()
	}

	setScrollTop := func(y float32) {
		if smooth != nil {
			smooth.Restore(y)
			return
		}
		scroll.ScrollTo(0, y)
	}

	trackAnim := &ui.Transition{
		Animation: ui.Animation{Duration: scrollbarExpandDur, Ease: scrollbarExpandEase},
		Width:     true,
		Colors:    true,
	}
	thumbAnim := &ui.Transition{
		Animation: ui.Animation{Duration: scrollbarExpandDur, Ease: ui.EaseInOut},
		Colors:    true,
	}
	fadeAnim := &ui.Transition{
		Animation: ui.Animation{Duration: scrollbarFadeDuration, Ease: ui.EaseInOut},
		Opacity:   true,
	}

	ui.Show(func() bool { return metricsFn().Scrollable }, func() {
		rail := ui.Box().
			Label(label).
			IgnoreInput(func() bool { return !visibleFn() }).
			Style(
				s.Position(s.Absolute),
				s.Top(0),
				s.Bottom(0),
				s.Right(0),
				s.Width(scrollbarRailWidth),
				s.Padding(scrollbarPadY, 0),
				s.Align(s.Center),
				s.Cursor(s.CursorPointer),
				s.ZIndex(10),
				s.Opacity(func() float32 {
					if visibleFn() {
						return 1
					}
					return 0
				}),
				ui.Animate(fadeAnim),
			)

		rail.OnHover(func(in bool) {
			railHovered.Set(in)
			if in {
				stopLinger()
				noteActivity()
				return
			}
			if !containerHovered.Peek() && !dragging.Peek() {
				stopIdle()
				idleHidden.Set(false)
				startLinger()
			}
		})

		rail.OnScroll(func(ev ui.ScrollEvent) bool {
			_, dy := ev.Distance()
			if dy == 0 {
				return false
			}
			m := ui.Untrack(metricsFn)
			next := ui.Untrack(scroll.Y) + dy
			if next < 0 {
				next = 0
			} else if next > m.MaxScroll {
				next = m.MaxScroll
			}
			setScrollTop(next)
			noteActivity()
			return true
		})

		rail.OnPointer(func(ev ui.PointerEvent) {
			if ev.Button != 0 {
				return
			}
			switch ev.Kind {
			case ui.PointerPress:
				m := ui.Untrack(metricsFn)
				if !m.Scrollable {
					return
				}
				rb := rail.Bounds()
				localY := ev.Window.Y - (rb.Y + scrollbarPadY)
				if localY >= m.ThumbOffset && localY <= m.ThumbOffset+m.ThumbHeight {
					dragging.Set(true)
					dragStartY = ev.Window.Y
					dragStartTop = ui.Untrack(scroll.Y)
					return
				}
				trackH := rb.H - 2*scrollbarPadY
				nextTop := ScrollTopFromTrackClick(localY, m.ThumbHeight, trackH, m.MaxScroll)
				setScrollTop(nextTop)
				dragging.Set(true)
				dragStartY = ev.Window.Y
				dragStartTop = nextTop
			case ui.PointerMove:
				noteActivity()
				if !dragging.Peek() {
					return
				}
				m := ui.Untrack(metricsFn)
				nextTop := ScrollTopFromDrag(dragStartTop, ev.Window.Y-dragStartY, m.MaxScroll, m.MaxThumbOffset)
				setScrollTop(nextTop)
			case ui.PointerRelease, ui.PointerCancel:
				if !dragging.Peek() {
					return
				}
				dragging.Set(false)
				if containerHovered.Peek() || railHovered.Peek() {
					noteActivity()
				} else {
					startLinger()
				}
			}
		})

		rail.Children(func() {
			// Track rail (2px -> 10px, 14% -> 18% fg).
			ui.Box().Style(
				s.Height(s.Fill),
				s.Width(func() float32 {
					if expandedFn() {
						return scrollbarTrackExpandW
					}
					return scrollbarTrackRestW
				}),
				s.Radius(5),
				s.Background(func() s.Color {
					if expandedFn() {
						return s.RGBA(242, 240, 234, 0.18)
					}
					return s.RGBA(242, 240, 234, 0.14)
				}),
				s.Overflow(s.Clip),
				ui.Animate(trackAnim),
			).Children(func() {
				ui.Box().Style(
					s.Position(s.Absolute),
					s.Left(0),
					s.Right(0),
					s.Top(0),
					s.Height(func() float32 { return metricsFn().ThumbHeight }),
					s.Radius(5),
					s.Background(func() s.Color {
						if expandedFn() {
							return s.RGBA(255, 255, 255, 0.95)
						}
						return s.RGBA(242, 240, 234, 0.38)
					}),
					s.Dynamic(func() s.Attr {
						return s.Pose(s.Transform{Y: metricsFn().ThumbOffset})
					}),
					ui.Animate(thumbAnim),
				)
			})
		})
	})
}
