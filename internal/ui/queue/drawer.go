package queue

import (
	"math"
	"strconv"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"kasaw/internal/model"
	"kasaw/internal/ui/components"
	"kasaw/internal/ui/theme"
)

// DrawerOptions configures both QueueWindow (opaque main shell, Translucent=false)
// and AlbumPlayerQueue (floating in-player drawer with Up Next / AutoMix, Translucent=true).
type DrawerOptions struct {
	Translucent    bool
	Queue          *ui.Signal[[]model.Track]
	CurrentRef     *ui.Signal[string]
	IsPlaying      *ui.Signal[bool]
	UpNext         *ui.Signal[[]model.Track]
	AutoMixEnabled *ui.Signal[bool]
	AutoMixLoading *ui.Signal[bool]
	AccentColor    *ui.Signal[s.Color]
	SpectrumBands  func() []float32
	Selection      *Selection

	OnPlayIndex     func(idx int)
	OnMoveQueue     func(from, to int)
	OnMoveGroup     func(indices []int, to int)
	OnRemoveRefs    func(refs []string)
	OnClearQueue    func()
	OnToggleAutoMix func(enabled bool)
	OnPlayUpNext    func(idx int)
	OnClose         func()
}

func trackRefs(list []model.Track) []string {
	out := make([]string, len(list))
	for i, tr := range list {
		out[i] = tr.Ref
	}
	return out
}

// Drawer renders molow's QueueWindow.svelte (Translucent=false) or
// AlbumPlayerQueue.svelte (Translucent=true) 1:1, with Shift+LMB range
// selection, Ctrl/Cmd+LMB toggle selection, single-row LMB drag reordering,
// and collapsed multi-select group LMB drag reordering.
func Drawer(opts DrawerOptions) ui.Element {
	sel := opts.Selection
	if sel == nil {
		sel = NewSelection()
	}

	// QueueWindow vs AlbumPlayerQueue chrome matching molow exactly.
	bg := theme.Colors.Bg
	borderWidth := s.BorderWidth(0, 0, 0, 1)
	borderCol := theme.Colors.Line
	padTop, padRight, padBot, padLeft := float32(8), float32(12), float32(8), float32(8)
	activeTitleColor := func() s.Color { return s.Hex("#a5c8f3") }
	activeRowBg := theme.Colors.Surface
	bottomSelOffset := float32(16)
	if opts.Translucent {
		bg = s.Transparent
		borderWidth = s.BorderWidth(0)
		borderCol = s.Transparent
		padTop, padRight, padBot, padLeft = 54, 12, 72, 12
		activeRowBg = s.RGBA(242, 240, 234, 0.08)
		bottomSelOffset = 78
		activeTitleColor = func() s.Color {
			if opts.AccentColor != nil {
				return theme.ReadableAccent(opts.AccentColor.Get(), 0.62)
			}
			return theme.Colors.Fg
		}
	}

	dragKey := ui.NewSignal("")
	dragStartIdx := ui.NewSignal(-1)
	dragTargetIdx := ui.NewSignal(-1)
	dragDeltaY := ui.NewSignal(float32(0))
	dragGroupCount := ui.NewSignal(0)
	var dragGroupIndices []int
	var dragRemainingLen int
	var dragGrabbedSlot int

	ctx := ui.Current()
	var (
		pendingRef        string
		pendingIdx        = -1
		pendingStartX     float32
		pendingStartY     float32
		dragAnchorY       float32
		lastWindowY       float32
		pendingMods       ui.Modifiers
		swipeSelectActive bool
		swipeDragged      bool
		swipeStartIdx     = -1
		swipeLastIdx      = -1
		swipeStartY       float32
		swipeListTop      float32
		swipeStartScrollY float32
		holdCancel        func()
	)
	cancelHold := func() {
		if holdCancel != nil {
			holdCancel()
			holdCancel = nil
		}
	}
	clearDrag := func() {
		cancelHold()
		pendingRef = ""
		pendingIdx = -1
		dragAnchorY = 0
		dragKey.Set("")
		dragStartIdx.Set(-1)
		dragTargetIdx.Set(-1)
		dragDeltaY.Set(0)
		dragGroupCount.Set(0)
		dragGroupIndices = nil
		dragRemainingLen = 0
		dragGrabbedSlot = -1
	}
	clampDragDelta := func(insertAt int, slotCount int, curY float32) (desiredTop float32, delta float32) {
		minTop := float32(-6)
		maxTop := float32(slotCount-1)*RowStep + 6
		if maxTop < minTop {
			maxTop = minTop
		}
		rawDesiredTop := float32(insertAt)*RowStep + (curY - dragAnchorY)
		desiredTop = rawDesiredTop
		if desiredTop < minTop {
			dragAnchorY -= minTop - rawDesiredTop
			desiredTop = minTop
		} else if desiredTop > maxTop {
			dragAnchorY += rawDesiredTop - maxTop
			desiredTop = maxTop
		}
		return desiredTop, desiredTop - float32(insertAt)*RowStep
	}
	activateDrag := func(ref string, idx int, curY float32) {
		cancelHold()
		startY := pendingStartY
		pendingRef = ""
		pendingIdx = -1

		q := opts.Queue.Peek()
		refs := trackRefs(q)
		selIdxs := sel.SelectedIndices(refs)
		if len(selIdxs) > 1 && sel.PeekContains(ref) {
			group, remaining, insertAt := CollapseSelectionForDrag(len(q), selIdxs, idx)
			slotCount := len(remaining) + 1
			// Compensate anchor Y for collapsed rows removed above idx so the
			// grabbed row stays pinned under the cursor with zero snap-back.
			dragAnchorY = startY - float32(idx-insertAt)*RowStep
			desiredTop, dy := clampDragDelta(insertAt, slotCount, curY)
			centerY := desiredTop + RowHeight/2
			slots := make([]SlotBounds, slotCount)
			for i := 0; i < slotCount; i++ {
				slots[i] = SlotBounds{Top: float32(i) * RowStep, Height: RowHeight}
			}
			target := StepSlotDrag(insertAt, centerY, slots)

			dragGroupIndices = group
			dragRemainingLen = len(remaining)
			dragGrabbedSlot = insertAt
			dragGroupCount.Set(len(group))
			dragKey.Set(ref)
			dragStartIdx.Set(insertAt)
			dragTargetIdx.Set(target)
			dragDeltaY.Set(dy)
			return
		}
		dragAnchorY = startY
		_, dy := clampDragDelta(idx, len(q), curY)
		dragGroupIndices = nil
		dragRemainingLen = 0
		dragGrabbedSlot = -1
		dragGroupCount.Set(0)
		dragKey.Set(ref)
		dragStartIdx.Set(idx)
		dragTargetIdx.Set(idx)
		dragDeltaY.Set(dy)
	}
	ui.OnCleanup(cancelHold)

	// Collapse non-grabbed rows in the active group while dragging a multi-selection.
	isCollapsedMember := func(ref string) bool {
		if dragGroupCount.Get() <= 1 || dragKey.Get() == ref {
			return false
		}
		return sel.Contains(ref)
	}

	// Slot position of a row in the visible (possibly collapsed) list.
	visibleSlotOf := func(ref string, q []model.Track) int {
		slot := 0
		draggingGrp := dragGroupCount.Peek() > 1
		grabbed := dragKey.Peek()
		for _, item := range q {
			if item.Ref == ref {
				return slot
			}
			if draggingGrp && item.Ref != grabbed && sel.PeekContains(item.Ref) {
				continue
			}
			slot++
		}
		return -1
	}

	return ui.Box().Style(
		s.Width(s.Fill),
		s.Height(s.Fill),
		s.Background(bg),
		borderWidth,
		s.BorderColor(borderCol),
		s.Padding(padTop, padRight, padBot, padLeft),
		s.Overflow(s.Clip),
	).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			// AlbumPlayerQueue renders a clean "Queue" heading (no count/trash/close X);
			// QueueWindow starts straight with the track list.
			if opts.Translucent {
				ui.Row().Style(s.Width(s.Fill), s.Padding(0, 8, 12, 8), s.Align(s.Center), s.Shrink(0)).Children(func() {
					ui.Text("Queue").Style(
						s.Font("Figtree"),
						s.FontSize(17),
						s.FontWeight(s.Bold),
						s.TextColor(theme.Colors.Fg),
					)
				})
			}

			qScroll := ui.NewScrollState()
			qWrap := ui.Box().Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill))
			qWrap.Children(func() {
				qScroller := ui.ScrollView().TrackScroll(qScroll).ScrollbarAxes(false, false).Style(s.Width(s.Fill), s.Height(s.Fill))
				qScroller.Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.Gap(2)).Children(func() {
					ui.Show(func() bool { return len(opts.Queue.Get()) == 0 }, func() {
						emptyText := "Nothing queued"
						if opts.Translucent {
							emptyText = "Nothing in the queue."
						}
						ui.Text(emptyText).Style(s.Padding(8, 8, 0, 8), s.FontSize(12), s.TextColor(s.RGBA(242, 240, 234, 0.50)))
					}, func() {
						ui.For(opts.Queue, func(tr model.Track) string { return tr.Ref }, func(tr model.Track) {
							ui.Show(func() bool { return !isCollapsedMember(tr.Ref) }, func() {
								isCur := func() bool { return opts.CurrentRef != nil && opts.CurrentRef.Get() == tr.Ref }
								isSel := func() bool { return sel.Contains(tr.Ref) }
								isDragged := func() bool { return dragKey.Get() == tr.Ref }
								hovered := ui.NewSignal(false)

								rowIdx := func() int {
									for i, item := range opts.Queue.Peek() {
										if item.Ref == tr.Ref {
											return i
										}
									}
									return -1
								}

								rowOffsetY := func() float32 {
									from := dragStartIdx.Get()
									if from < 0 {
										return 0
									}
									if dragKey.Get() == tr.Ref {
										return dragDeltaY.Get()
									}
									target := dragTargetIdx.Get()
									i := visibleSlotOf(tr.Ref, opts.Queue.Peek())
									if i < 0 {
										return 0
									}
									if target > from && i > from && i <= target {
										return -RowStep
									}
									if target < from && i >= target && i < from {
										return RowStep
									}
									return 0
								}

								row := ui.Row().Style(
									s.Width(s.Fill),
									s.Height(RowHeight),
									s.Padding(0, 8),
									s.Gap(10),
									s.Radius(theme.RadiusLG),
									s.Align(s.Center),
									s.Cursor(func() s.CursorShape {
										if isDragged() {
											return s.CursorGrabbing
										}
										return s.CursorPointer
									}),
									s.ZIndex(func() int {
										if isDragged() {
											return 10
										}
										return 0
									}),
									s.Background(func() s.Color {
										if isDragged() {
											return s.RGBA(242, 240, 234, 0.16)
										}
										if isSel() {
											if hovered.Get() {
												return s.RGBA(54, 136, 228, 0.24)
											}
											return s.RGBA(54, 136, 228, 0.18)
										}
										if hovered.Get() {
											if opts.Translucent {
												return s.RGBA(242, 240, 234, 0.08)
											}
											return theme.Colors.Hover
										}
										if isCur() {
											return activeRowBg
										}
										return s.Transparent
									}),
									s.Dynamic(func() s.Attr {
										if isDragged() {
											if dragGroupCount.Get() > 1 {
												return s.Of(
													s.BorderWidth(1),
													s.BorderColor(s.RGBA(242, 240, 234, 0.15)),
												)
											}
											if !opts.Translucent {
												return s.Shadow(theme.ShadowLift[0], theme.ShadowLift[1:]...)
											}
										}
										return s.BorderWidth(0)
									}),
									s.Dynamic(func() s.Attr {
										dy := rowOffsetY()
										scale := float32(1.0)
										if isDragged() {
											scale = 1.01
										}
										return s.Pose(s.Transform{Y: dy, ScaleX: scale, ScaleY: scale})
									}),
								)
								row.OnHover(func(in bool) { hovered.Set(in) })
								row.OnPointer(func(ev ui.PointerEvent) {
									if ev.Button != 0 {
										return
									}
									switch ev.Kind {
									case ui.PointerPress:
										idx := rowIdx()
										if idx < 0 {
											return
										}
										lastWindowY = ev.Window.Y
										pendingMods = ev.Mods
										cancelHold()
										if ev.Mods&ui.Shift != 0 {
											pendingRef = ""
											pendingIdx = -1
											swipeSelectActive = true
											swipeDragged = false
											swipeStartIdx = idx
											swipeLastIdx = -1
											swipeStartY = ev.Window.Y
											swipeStartScrollY = ui.Untrack(qScroll.Y)
											swipeListTop = row.Bounds().Y - float32(idx)*RowStep
											return
										}
										swipeSelectActive = false
										swipeDragged = false
										pendingRef = tr.Ref
										pendingIdx = idx
										pendingStartX = ev.Window.X
										pendingStartY = ev.Window.Y
										if ev.Mods&(ui.Cmd|ui.Shift) == 0 && ctx != nil && len(opts.Queue.Peek()) > 1 {
											refCap := tr.Ref
											idxCap := idx
											holdCancel = ctx.After(DragHoldMs*time.Millisecond, func() {
												if pendingRef == refCap {
													activateDrag(refCap, idxCap, lastWindowY)
												}
											})
										}
									case ui.PointerMove:
										lastWindowY = ev.Window.Y
										if swipeSelectActive {
											if !swipeDragged && math.Abs(float64(ev.Window.Y-swipeStartY)) >= DragThresholdPx {
												swipeDragged = true
											}
											if swipeDragged {
												q := opts.Queue.Peek()
												if len(q) > 0 {
													listTop := swipeListTop - (ui.Untrack(qScroll.Y) - swipeStartScrollY)
													hitIdx := int((ev.Window.Y - listTop) / RowStep)
													if hitIdx < 0 {
														hitIdx = 0
													} else if hitIdx >= len(q) {
														hitIdx = len(q) - 1
													}
													if hitIdx != swipeLastIdx {
														swipeLastIdx = hitIdx
														sel.Anchor = swipeStartIdx
														sel.Pick(trackRefs(q), hitIdx, false, true)
													}
												}
											}
											return
										}
										if pendingRef == tr.Ref && pendingMods&(ui.Cmd|ui.Shift) == 0 && len(opts.Queue.Peek()) > 1 {
											dx := math.Abs(float64(ev.Window.X - pendingStartX))
											dy := ev.Window.Y - pendingStartY
											if dx > DragMaxDriftX && math.Abs(float64(dy)) < DragThresholdPx {
												cancelHold()
												pendingRef = ""
												pendingIdx = -1
												return
											}
											if math.Abs(float64(dy)) >= DragThresholdPx {
												activateDrag(tr.Ref, pendingIdx, ev.Window.Y)
											} else {
												return
											}
										}
										if dragKey.Peek() == tr.Ref {
											from := dragStartIdx.Peek()
											slotCount := len(opts.Queue.Peek())
											if len(dragGroupIndices) > 1 {
												slotCount = dragRemainingLen + 1
											}
											desiredTop, dy := clampDragDelta(from, slotCount, ev.Window.Y)
											dragDeltaY.Set(dy)
											slots := make([]SlotBounds, slotCount)
											for i := 0; i < slotCount; i++ {
												slots[i] = SlotBounds{Top: float32(i) * RowStep, Height: RowHeight}
											}
											centerY := desiredTop + RowHeight/2
											next := StepSlotDrag(dragTargetIdx.Peek(), centerY, slots)
											if next != dragTargetIdx.Peek() {
												dragTargetIdx.Set(next)
											}
										}
									case ui.PointerRelease:
										if swipeSelectActive {
											wasDragged := swipeDragged
											startIdx := swipeStartIdx
											mods := pendingMods
											swipeSelectActive = false
											swipeDragged = false
											swipeStartIdx = -1
											swipeLastIdx = -1
											clearDrag()
											if !wasDragged && startIdx >= 0 {
												sel.Pick(trackRefs(opts.Queue.Peek()), startIdx, mods&ui.Cmd != 0, true)
											}
											return
										}
										if dragKey.Peek() == tr.Ref {
											from := dragStartIdx.Peek()
											to := dragTargetIdx.Peek()
											grp := append([]int(nil), dragGroupIndices...)
											origSlot := dragGrabbedSlot
											clearDrag()
											if len(grp) > 1 {
												if to >= 0 && to != origSlot {
													q := opts.Queue.Peek()
													refs := trackRefs(q)
													newOrder := ExpandSelectionAfterDrag(len(q), grp, to)
													nextRefs := make([]string, len(newOrder))
													for i, origIdx := range newOrder {
														nextRefs[i] = refs[origIdx]
													}
													nextSel := make([]int, len(grp))
													for i := range grp {
														nextSel[i] = to + i
													}
													sel.SetIndices(nextRefs, nextSel)
													if opts.OnMoveGroup != nil {
														opts.OnMoveGroup(grp, to)
													}
												}
												return
											}
											if from >= 0 && to >= 0 && from != to && opts.OnMoveQueue != nil {
												opts.OnMoveQueue(from, to)
											}
											return
										}
										wasPending := pendingRef == tr.Ref
										idx := pendingIdx
										mods := pendingMods
										clearDrag()
										if !wasPending || idx < 0 {
											return
										}
										// Shift+LMB extends range; Ctrl/Cmd+LMB toggles; plain LMB plays and clears selection.
										if mods&ui.Shift != 0 {
											sel.Pick(trackRefs(opts.Queue.Peek()), idx, mods&ui.Cmd != 0, true)
											return
										}
										if mods&ui.Cmd != 0 {
											sel.Pick(trackRefs(opts.Queue.Peek()), idx, true, false)
											return
										}
										sel.Clear()
										if opts.OnPlayIndex != nil {
											opts.OnPlayIndex(idx)
										}
									case ui.PointerCancel:
										swipeSelectActive = false
										swipeDragged = false
										swipeStartIdx = -1
										swipeLastIdx = -1
										clearDrag()
									}
								})

								row.Children(func() {
									ui.Box().Style(s.Width(40), s.Height(40), s.Radius(theme.RadiusMD), s.Overflow(s.Clip), s.Shrink(0)).Children(func() {
										components.Cover(tr.BestImage(), 40, theme.RadiusMD, false)
										ui.Show(isCur, func() {
											ui.Box().Style(
												s.Position(s.Absolute),
												s.Insets(0),
												s.Background(s.RGBA(0, 0, 0, 0.48)),
												s.Align(s.Center),
												s.Justify(s.Center),
											).Children(func() {
												components.CoverBars(func() bool {
													return opts.IsPlaying != nil && opts.IsPlaying.Get()
												}, opts.SpectrumBands)
											})
										}, func() {
											ui.Show(hovered, func() {
												ui.Box().Style(
													s.Position(s.Absolute),
													s.Insets(0),
													s.Background(s.RGBA(0, 0, 0, 0.45)),
													s.Align(s.Center),
													s.Justify(s.Center),
												).Children(func() {
													ui.Icon(theme.IconPlay).Style(s.Width(14), s.Height(14), s.TextColor(s.Hex("#ffffff")))
												})
											})
										})
									})

									ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
										ui.Text(tr.Title).Style(
											s.Font("Figtree"),
											s.FontSize(13),
											s.FontWeight(s.Semibold),
											s.SingleLine(true),
											s.TextColor(func() s.Color {
												if isCur() {
													return activeTitleColor()
												}
												return theme.Colors.Fg
											}),
										)
										ui.Text(tr.Artist).Style(s.FontSize(11), s.TextColor(func() s.Color {
											if opts.Translucent {
												return s.RGBA(242, 240, 234, 0.55)
											}
											return theme.Colors.Muted
										}), s.SingleLine(true))
									})

									ui.Show(func() bool { return isDragged() && dragGroupCount.Get() > 1 }, func() {
										ui.Text(func() string {
											return strconv.Itoa(dragGroupCount.Get()) + " tracks"
										}).Style(
											s.FontSize(11),
											s.FontWeight(s.Semibold),
											s.Padding(2, 8),
											s.Radius(12),
											s.Background(s.RGBA(242, 240, 234, 0.14)),
											s.TextColor(theme.Colors.Fg),
											s.Shrink(0),
										)
									})
								})
							})
						})
					})

					// Up Next / Auto Mix section (AlbumPlayerQueue only).
					if opts.Translucent && opts.UpNext != nil {
						ui.Column().Style(s.Width(s.Fill), s.Margin(16, 0, 0, 0), s.Gap(6)).Children(func() {
							ui.Text("Up Next").Style(s.Padding(0, 8), s.Font("Figtree"), s.FontSize(17), s.FontWeight(s.Bold), s.TextColor(theme.Colors.Fg))
							if opts.AutoMixEnabled != nil {
								ui.Row().Style(
									s.Width(s.Fill),
									s.Padding(6, 8),
									s.Radius(theme.RadiusLG),
									s.Align(s.Center),
									s.Justify(s.SpaceBetween),
									s.Gap(12),
									s.Hover(s.Background(s.RGBA(242, 240, 234, 0.06))),
								).Children(func() {
									ui.Text("Enable auto mix").Style(s.FontSize(12), s.FontWeight(s.Medium), s.TextColor(s.RGBA(242, 240, 234, 0.75)))
									ui.ButtonBase().
										Label("Enable auto mix").
										OnClick(func() {
											next := !opts.AutoMixEnabled.Peek()
											opts.AutoMixEnabled.Set(next)
											if opts.OnToggleAutoMix != nil {
												opts.OnToggleAutoMix(next)
											}
										}).
										Style(
											s.Width(28),
											s.Height(16),
											s.Radius(8),
											s.Padding(2),
											s.Background(func() s.Color {
												if opts.AutoMixEnabled.Get() {
													return theme.Colors.Accent
												}
												return s.RGBA(242, 240, 234, 0.20)
											}),
											s.Align(s.Center),
											s.Justify(func() s.Alignment {
												if opts.AutoMixEnabled.Get() {
													return s.End
												}
												return s.Start
											}),
											s.Cursor(s.CursorPointer),
											ui.Animate(theme.DockBtnTransition),
										).
										Children(func() {
											ui.Box().Style(s.Width(12), s.Height(12), s.Radius(6), s.Background(theme.Colors.Fg))
										})
								})
							}

							ui.Show(func() bool {
								return opts.AutoMixLoading != nil && opts.AutoMixLoading.Get() && len(opts.UpNext.Get()) == 0
							}, func() {
								ui.Row().Style(s.Padding(10, 8), s.Gap(8), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
									components.LoadingSpinner(16)
								})
							}, func() {
								ui.Show(func() bool { return opts.AutoMixEnabled == nil || opts.AutoMixEnabled.Get() }, func() {
									ui.For(opts.UpNext, func(tr model.Track) string { return "up:" + tr.Ref }, func(tr model.Track) {
										ui.ButtonBase().
											Label("Play up next " + tr.Title).
											OnClick(func() {
												if opts.OnPlayUpNext == nil {
													return
												}
												for i, item := range opts.UpNext.Peek() {
													if item.Ref == tr.Ref {
														opts.OnPlayUpNext(i)
														return
													}
												}
											}).
											Style(
												s.Width(s.Fill),
												s.Height(RowHeight),
												s.Padding(0, 8),
												s.Gap(10),
												s.Radius(theme.RadiusLG),
												s.Align(s.Center),
												s.Justify(s.Start),
												s.Cursor(s.CursorPointer),
												s.Hover(s.Background(s.RGBA(242, 240, 234, 0.08))),
											).
											Children(func() {
												components.Cover(tr.BestImage(), 40, theme.RadiusMD, false)
												ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
													ui.Text(tr.Title).Style(s.Font("Figtree"), s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(s.RGBA(242, 240, 234, 0.92)), s.SingleLine(true))
													ui.Text(tr.Artist).Style(s.FontSize(11), s.TextColor(s.RGBA(242, 240, 234, 0.55)), s.SingleLine(true))
												})
											})
									})
								})
							})
						})
					}
				})
				})
				components.CustomScrollbar(qWrap, qScroller, qScroll, nil, "Queue scroll")
			})
		})

		SelectionBar(sel, bottomSelOffset, opts.OnRemoveRefs)
	})
}
