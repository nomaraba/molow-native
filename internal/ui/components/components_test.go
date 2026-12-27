package components

import (
	"math"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"kasaw/internal/model"
)

func TestSmoothScrollConvergesWithoutOvershoot(t *testing.T) {
	ss := NewSmoothScrollState()
	ss.Current = 0
	ss.Target = 300
	settled := false
	for i := 0; i < 180; i++ {
		if ss.Current > ss.Target+1.0 {
			t.Fatalf("unexpected overshoot: current=%f target=%f", ss.Current, ss.Target)
		}
		if ss.Step(1.0 / 60.0) {
			settled = true
			break
		}
	}
	if !settled || math.Abs(ss.Current-300) > 0.1 {
		t.Fatalf("expected settle at 300, settled=%v current=%f vel=%f", settled, ss.Current, ss.Velocity)
	}
}

func TestShelfPhysicsRubberBandAndCoast(t *testing.T) {
	if got := RubberBand(10000); got > -54 || got < -56 {
		t.Fatalf("expected rubber band clamped near -56, got %f", got)
	}
	if got := RubberBand(-10000); got < 54 || got > 56 {
		t.Fatalf("expected rubber band clamped near +56, got %f", got)
	}
	if got := RubberBand(0); got != 0 {
		t.Fatalf("expected 0 at rest, got %f", got)
	}

	sp := &ShelfPhysics{MaxOffset: 400}
	sp.BeginDrag(200, 0)
	sp.MoveDrag(120, 40)
	if !sp.MovedPastDrag || sp.Target != 80 {
		t.Fatalf("expected drag target 80, got moved=%v target=%f", sp.MovedPastDrag, sp.Target)
	}
	if !sp.EndDrag(50) {
		t.Fatalf("expected click suppression after drag")
	}
	if sp.CoastVx <= 0 {
		t.Fatalf("expected positive coast velocity, got %f", sp.CoastVx)
	}
	settled := false
	for i := 0; i < 300; i++ {
		if sp.Step(1.0 / 60.0) {
			settled = true
			break
		}
	}
	if !settled {
		t.Fatalf("expected shelf physics to settle, offset=%f vx=%f over=%f", sp.Offset, sp.CoastVx, sp.OverscrollX)
	}
}

func TestDownsampleSpectrumBuckets(t *testing.T) {
	var out [coverBarCount]float32
	DownsampleSpectrumBuckets(nil, &out)
	for i, v := range out {
		if v != coverBarIdle {
			t.Fatalf("bucket %d = %f, want idle %f", i, v, coverBarIdle)
		}
	}
	bands := make([]float32, 60)
	bands[0] = 1.0
	DownsampleSpectrumBuckets(bands, &out)
	if out[0] <= coverBarIdle || out[0] > 1.0 {
		t.Fatalf("expected elevated first bucket, got %f", out[0])
	}
}

func TestHorizontalShelfDragOverTrackTile(t *testing.T) {
	ctrl := NewShelfController()
	played := 0
	tt := ui.NewTester(func() {
		HorizontalShelf(ShelfOptions{
			Title:      "Quick picks",
			Controller: ctrl,
			Content: func() {
				ui.Row().Style(s.Gap(8)).Children(func() {
					for i := 0; i < 6; i++ {
						tr := model.Track{
							ID:     string(rune('a' + i)),
							Ref:    "ytm:" + string(rune('a'+i)),
							Title:  "Track " + string(rune('A'+i)),
							Artist: "Artist",
						}
						TrackTile(tr, 0, 200, func() { played++ }, nil)
					}
				})
			},
		})
	}, 400, 200)

	r, ok := tt.Find("Track B by Artist")
	if !ok {
		t.Fatalf("Track B not found; texts=%q", tt.Texts())
	}
	cy := r.Y + r.H/2
	// Drag left directly over Track B: shelf must scroll right and click must be suppressed.
	tt.Drag(ui.Point{X: r.X + r.W/2, Y: cy}, ui.Point{X: r.X + r.W/2 - 120, Y: cy})
	if played != 0 {
		t.Fatalf("expected click suppressed after horizontal drag over track, played=%d", played)
	}
	if !ctrl.CanPrev.Peek() {
		t.Fatalf("expected shelf scrolled right (CanPrev=true) after dragging over Track B")
	}

	// Plain click on Track B (now centered inside viewport after scrolling left 120px) must still invoke onPlay.
	if err := tt.Click("Track B by Artist"); err != nil {
		t.Fatalf("click Track B: %v", err)
	}
	if played != 1 {
		t.Fatalf("expected plain click to play track, played=%d", played)
	}
}

func TestHorizontalShelfDragNeverSnapsBack(t *testing.T) {
	sp := &ShelfPhysics{MaxOffset: 600}
	sp.BeginDragAt(300, 50, 0)
	if !sp.MoveDragAt(200, 50, 20) {
		t.Fatalf("expected drag move to activate")
	}
	if sp.Offset != 100 || sp.Target != 100 {
		t.Fatalf("expected Offset == Target == 100 during drag, got offset=%f target=%f", sp.Offset, sp.Target)
	}
	// Advancing a physics frame mid-drag must never pull Offset backward.
	sp.Step(1.0 / 60.0)
	if sp.Offset != 100 || sp.Target != 100 {
		t.Fatalf("drag snapped back after Step: offset=%f target=%f", sp.Offset, sp.Target)
	}
	// Pausing >90ms before release zeroes coast velocity and stays put.
	if !sp.EndDrag(200) {
		t.Fatalf("expected suppressClick=true")
	}
	if sp.CoastVx != 0 {
		t.Fatalf("expected stale release to zero CoastVx, got %f", sp.CoastVx)
	}
	if !sp.Step(1.0 / 60.0) || sp.Offset != 100 {
		t.Fatalf("expected shelf to settle immediately at 100, got offset=%f", sp.Offset)
	}

	// Releasing while overscrolled must not carry residual coast velocity.
	sp.BeginDragAt(100, 50, 300)
	sp.MoveDragAt(250, 50, 316) // raw = 100 - 150 = -50 -> overscrolled past 0
	if sp.OverscrollX <= 0 {
		t.Fatalf("expected positive overscroll past start, got %f", sp.OverscrollX)
	}
	sp.EndDrag(320)
	if sp.CoastVx != 0 {
		t.Fatalf("expected zero CoastVx when releasing overscrolled, got %f", sp.CoastVx)
	}
}

func TestCustomScrollbarMetricsAndRender(t *testing.T) {
	m := ComputeScrollbarMetrics(0, 300, 900, 292, 28)
	if !m.Scrollable || m.MaxScroll != 600 || m.ThumbHeight < 96 || m.ThumbOffset != 0 {
		t.Fatalf("unexpected scrollbar metrics: %+v", m)
	}
	if top := ScrollTopFromDrag(0, m.MaxThumbOffset/2, m.MaxScroll, m.MaxThumbOffset); math.Abs(float64(top-300)) > 1 {
		t.Fatalf("ScrollTopFromDrag midpoint = %f, want 300", top)
	}
	if top := ScrollTopFromTrackClick(292, m.ThumbHeight, 292, m.MaxScroll); top != 600 {
		t.Fatalf("ScrollTopFromTrackClick end = %f, want 600", top)
	}

	scroll := ui.NewScrollState()
	tt := ui.NewTester(func() {
		wrap := ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill))
		wrap.Children(func() {
			sc := ui.ScrollView().TrackScroll(scroll).ScrollbarAxes(false, false).Style(s.Width(s.Fill), s.Height(s.Fill))
			sc.Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
					for i := 0; i < 40; i++ {
						ui.Text("Scrollable Row").Style(s.Height(24))
					}
				})
			})
			CustomScrollbar(wrap, sc, scroll, nil, "Test scroll")
		})
	}, 240, 200)

	// Hovering container reveals the overlay scrollbar rail (matching ScrollBar.svelte).
	tt.MoveTo(ui.Point{X: 120, Y: 100})
	tt.Advance(250 * time.Millisecond)

	r, ok := tt.Find("Test scroll")
	if !ok {
		t.Fatalf("expected Test scroll rail rendered when overflowing")
	}
	tt.MoveTo(ui.Point{X: r.X + r.W/2, Y: r.Y + 10})
	tt.Advance(200 * time.Millisecond)
	tt.Drag(ui.Point{X: r.X + r.W/2, Y: r.Y + 10}, ui.Point{X: r.X + r.W/2, Y: r.Y + r.H - 10})
	tt.Frame()
	if ui.Untrack(scroll.Y) <= 0 {
		t.Fatalf("expected scroll Y > 0 after dragging custom scrollbar, got %f", ui.Untrack(scroll.Y))
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked reads: %v", u)
	}
}
