package queue

import (
	"reflect"
	"testing"

	"github.com/egoist/mygo/ui"

	"kasaw/internal/model"
)

func TestVirtualRangeAndCenter(t *testing.T) {
	vr := ComputeVirtualRange(540, 270, 50, 54, 5)
	if vr.Start != 5 || vr.End != 21 {
		t.Fatalf("unexpected virtual range: %+v", vr)
	}
	if vr.TopPad != 5*54 || vr.BottomPad != 29*54 {
		t.Fatalf("unexpected spacers: top=%f bot=%f", vr.TopPad, vr.BottomPad)
	}
	if got := RowScrollTopForCenter(0, 300, 54, 20); got != 0 {
		t.Fatalf("center(0) = %f, want 0", got)
	}
}

func TestStepSlotDragHysteresis(t *testing.T) {
	slots := []SlotBounds{
		{Top: 0, Height: 52},
		{Top: 54, Height: 52},
		{Top: 108, Height: 52},
	}
	// Barely past midpoint between slot 0 and 1 should stay on slot 0 due to hysteresis.
	if idx := StepSlotDrag(0, 54, slots); idx != 0 {
		t.Fatalf("expected hysteresis to hold slot 0, got %d", idx)
	}
	// Clearly inside slot 1 should switch to slot 1.
	if idx := StepSlotDrag(0, 82, slots); idx != 1 {
		t.Fatalf("expected switch to slot 1, got %d", idx)
	}
}

func TestCollapseAndExpandSelection(t *testing.T) {
	group, remaining, insertAt := CollapseSelectionForDrag(5, []int{1, 3}, 3)
	if !reflect.DeepEqual(group, []int{1, 3}) || !reflect.DeepEqual(remaining, []int{0, 2, 4}) || insertAt != 2 {
		t.Fatalf("unexpected collapse: group=%v rem=%v insert=%d", group, remaining, insertAt)
	}
	expanded := ExpandSelectionAfterDrag(5, group, 0)
	want := []int{1, 3, 0, 2, 4}
	if !reflect.DeepEqual(expanded, want) {
		t.Fatalf("expanded = %v, want %v", expanded, want)
	}
}

func TestDrawerRendersQueueAndUpNextCleanly(t *testing.T) {
	q := []model.Track{
		{ID: "1", Ref: "ytm:1", Title: "Current Song", Artist: "Artist A"},
		{ID: "2", Ref: "ytm:2", Title: "Next Song", Artist: "Artist B"},
	}
	up := []model.Track{
		{ID: "3", Ref: "ytm:3", Title: "Auto Mix Pick", Artist: "Artist C"},
	}
	tt := ui.NewTester(func() {
		Drawer(DrawerOptions{
			Translucent:    true,
			Queue:          ui.NewSignalFunc(q, func(a, b []model.Track) bool { return false }),
			CurrentRef:     ui.NewSignal("ytm:1"),
			IsPlaying:      ui.NewSignal(false),
			UpNext:         ui.NewSignalFunc(up, func(a, b []model.Track) bool { return false }),
			AutoMixEnabled: ui.NewSignal(true),
			AutoMixLoading: ui.NewSignal(false),
		})
	}, 300, 640)

	if !tt.HasText("Queue") || !tt.HasText("Current Song") || !tt.HasText("Up Next") || !tt.HasText("Auto Mix Pick") {
		t.Fatalf("missing queue texts: %q", tt.Texts())
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked reads: %v", u)
	}
}

func TestDrawerVerticalDragReordersQueue(t *testing.T) {
	q := []model.Track{
		{ID: "1", Ref: "ytm:1", Title: "Row One", Artist: "A"},
		{ID: "2", Ref: "ytm:2", Title: "Row Two", Artist: "B"},
		{ID: "3", Ref: "ytm:3", Title: "Row Three", Artist: "C"},
	}
	gotFrom, gotTo := -1, -1
	tt := ui.NewTester(func() {
		Drawer(DrawerOptions{
			Queue:      ui.NewSignalFunc(q, func(a, b []model.Track) bool { return false }),
			CurrentRef: ui.NewSignal("ytm:1"),
			IsPlaying:  ui.NewSignal(false),
			OnMoveQueue: func(from, to int) {
				gotFrom, gotTo = from, to
			},
		})
	}, 300, 640)

	r, ok := tt.Find("Row One")
	if !ok {
		t.Fatalf("Row One not found; texts=%q", tt.Texts())
	}
	cx := r.X + r.W/2
	cy := r.Y + r.H/2
	tt.Drag(ui.Point{X: cx, Y: cy}, ui.Point{X: cx, Y: cy + RowStep*2})
	if gotFrom != 0 || gotTo != 2 {
		t.Fatalf("OnMoveQueue got (%d, %d), want (0, 2)", gotFrom, gotTo)
	}
}

func TestSelectionPickSemantics(t *testing.T) {
	refs := []string{"ytm:0", "ytm:1", "ytm:2", "ytm:3", "ytm:4"}
	sel := NewSelection()

	sel.Pick(refs, 1, true, false)
	if got := sel.SelectedIndices(refs); !reflect.DeepEqual(got, []int{1}) {
		t.Fatalf("ctrl click 1 -> %v, want [1]", got)
	}

	sel.Pick(refs, 3, false, true)
	if got := sel.SelectedIndices(refs); !reflect.DeepEqual(got, []int{1, 2, 3}) {
		t.Fatalf("shift click 3 -> %v, want [1 2 3]", got)
	}

	sel.Pick(refs, 2, true, false)
	if got := sel.SelectedIndices(refs); !reflect.DeepEqual(got, []int{1, 3}) {
		t.Fatalf("ctrl toggle 2 off -> %v, want [1 3]", got)
	}

	sel.Pick(refs, 0, true, true)
	if got := sel.SelectedIndices(refs); !reflect.DeepEqual(got, []int{0, 1, 2, 3}) {
		t.Fatalf("ctrl+shift extend 0 -> %v, want [0 1 2 3]", got)
	}
}

func TestDrawerShiftSelectAndGroupDrag(t *testing.T) {
	q := []model.Track{
		{ID: "1", Ref: "ytm:1", Title: "Row One", Artist: "A"},
		{ID: "2", Ref: "ytm:2", Title: "Row Two", Artist: "B"},
		{ID: "3", Ref: "ytm:3", Title: "Row Three", Artist: "C"},
		{ID: "4", Ref: "ytm:4", Title: "Row Four", Artist: "D"},
	}
	sel := NewSelection()
	var gotGroup []int
	gotTo := -1
	tt := ui.NewTester(func() {
		Drawer(DrawerOptions{
			Queue:      ui.NewSignalFunc(q, func(a, b []model.Track) bool { return false }),
			CurrentRef: ui.NewSignal("ytm:1"),
			IsPlaying:  ui.NewSignal(false),
			Selection:  sel,
			OnMoveGroup: func(indices []int, to int) {
				gotGroup = append([]int(nil), indices...)
				gotTo = to
			},
		})
	}, 300, 640)

	clickWith := func(label string, mods ui.Modifiers) {
		t.Helper()
		r, ok := tt.Find(label)
		if !ok {
			t.Fatalf("%q not found; texts=%q", label, tt.Texts())
		}
		p := ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2}
		tt.Press(p, mods)
		tt.Release(p)
		tt.Frame()
	}

	clickWith("Row One", ui.Cmd)
	clickWith("Row Two", ui.Shift)
	if got := sel.SelectedIndices(trackRefs(q)); !reflect.DeepEqual(got, []int{0, 1}) {
		t.Fatalf("selected after Cmd+Shift = %v, want [0 1]", got)
	}
	if !tt.HasText("2 selected") {
		t.Fatalf("expected selection bar text, got %q", tt.Texts())
	}

	r, ok := tt.Find("Row One")
	if !ok {
		t.Fatalf("Row One not found before drag")
	}
	cx := r.X + r.W/2
	cy := r.Y + r.H/2
	tt.Drag(ui.Point{X: cx, Y: cy}, ui.Point{X: cx, Y: cy + RowStep*2})
	if !reflect.DeepEqual(gotGroup, []int{0, 1}) || gotTo != 2 {
		t.Fatalf("OnMoveGroup got (%v, %d), want ([0 1], 2)", gotGroup, gotTo)
	}
}

func TestDrawerShiftSwipeSelectAndBottomGrabGroupDrag(t *testing.T) {
	q := []model.Track{
		{ID: "0", Ref: "ytm:0", Title: "Row Zero", Artist: "A"},
		{ID: "1", Ref: "ytm:1", Title: "Row One", Artist: "B"},
		{ID: "2", Ref: "ytm:2", Title: "Row Two", Artist: "C"},
		{ID: "3", Ref: "ytm:3", Title: "Row Three", Artist: "D"},
		{ID: "4", Ref: "ytm:4", Title: "Row Four", Artist: "E"},
	}
	sel := NewSelection()
	var gotGroup []int
	gotTo := -1
	tt := ui.NewTester(func() {
		Drawer(DrawerOptions{
			Queue:      ui.NewSignalFunc(q, func(a, b []model.Track) bool { return false }),
			CurrentRef: ui.NewSignal("ytm:0"),
			IsPlaying:  ui.NewSignal(false),
			Selection:  sel,
			OnMoveGroup: func(indices []int, to int) {
				gotGroup = append([]int(nil), indices...)
				gotTo = to
			},
		})
	}, 300, 640)

	r0, ok := tt.Find("Row Zero")
	if !ok {
		t.Fatalf("Row Zero not found")
	}
	cx := r0.X + r0.W/2
	startY := r0.Y + r0.H/2

	// Shift+LMB press on Row Zero and drag down across Row One and Row Two.
	tt.Press(ui.Point{X: cx, Y: startY}, ui.Shift)
	tt.MoveTo(ui.Point{X: cx, Y: startY + RowStep})
	tt.MoveTo(ui.Point{X: cx, Y: startY + RowStep*2})
	tt.Release(ui.Point{X: cx, Y: startY + RowStep*2})
	tt.Frame()
	if got := sel.SelectedIndices(trackRefs(q)); !reflect.DeepEqual(got, []int{0, 1, 2}) {
		t.Fatalf("Shift+LMB swipe selected %v, want [0 1 2]", got)
	}

	// Grab bottom selected row (Row Two) and drag down 1 row: must keep card under cursor and commit [0 1 2] -> 1.
	r2, ok := tt.Find("Row Two")
	if !ok {
		t.Fatalf("Row Two not found")
	}
	r2y := r2.Y + r2.H/2
	tt.Press(ui.Point{X: cx, Y: r2y}, 0)
	tt.MoveTo(ui.Point{X: cx, Y: r2y + RowStep})
	tt.Frame()
	r2Mid, _ := tt.Find("Row Two")
	if r2Mid.Y < r0.Y+RowStep {
		t.Fatalf("dragged Row Two snapped back toward top! startRow0Y=%f, row2MidY=%f", r0.Y, r2Mid.Y)
	}
	tt.Release(ui.Point{X: cx, Y: r2y + RowStep})
	tt.Frame()
	if !reflect.DeepEqual(gotGroup, []int{0, 1, 2}) || gotTo != 2 {
		t.Fatalf("OnMoveGroup got (%v, %d), want ([0 1 2], 2)", gotGroup, gotTo)
	}
}
