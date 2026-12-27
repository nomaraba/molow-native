package dock

import (
	"testing"

	"github.com/dlcuy22/molo"
	"github.com/egoist/mygo/ui"

	"kasaw/internal/model"
)

func TestMatchQueueRanking(t *testing.T) {
	tracks := []model.Track{
		{ID: "1", Ref: "ytm:1", Title: "Some Ballad", Artist: "Alpha"},
		{ID: "2", Ref: "ytm:2", Title: "Alpha Dawn", Artist: "Beta"},
		{ID: "3", Ref: "ytm:3", Title: "Night Drive", Artist: "Gamma"},
	}
	got := MatchQueue(tracks, "alpha")
	if len(got) != 2 {
		t.Fatalf("expected 2 matches, got %d", len(got))
	}
	if got[0].ID != "2" {
		t.Fatalf("expected title-prefix match 'Alpha Dawn' first, got %+v", got)
	}
}

func TestDockAndSidebarRenderCleanly(t *testing.T) {
	durSec := ui.NewSignal(180.0)
	st := &State{
		Mode:        ui.NewSignal(DockDocked),
		Style:       ui.NewSignal(DockLarge),
		WindowWidth: ui.NewSignal(float32(1280)),
		Track:       ui.NewSignal(model.Track{ID: "t1", Ref: "ytm:t1", Title: "Under Kids", Artist: "TUYU"}),
		HasTrack:    ui.NewSignal(true),
		IsPlaying:   ui.NewSignal(false),
		IsBuffering: ui.NewSignal(false),
		IsFavorite:  ui.NewSignal(false),
		Shuffled:    ui.NewSignal(false),
		RepeatMode:  ui.NewSignal(molo.RepeatOff),
		QueueOpen:   ui.NewSignal(false),
		QueueLen:    ui.NewSignal(2),
		SourceLabel: ui.NewSignal("FLAC"),
		PosSec:      ui.NewSignal(42.0),
		DurSec:      durSec,
		DurMax:      durSec.Get,
		Volume:      ui.NewSignal(0.8),
		Muted:       ui.NewSignal(false),
	}

	tt := ui.NewTester(func() {
		ui.Row().Children(func() {
			Sidebar(SidebarOptions{
				ActiveNav: ui.NewSignal("home"),
			})
			View(st)
		})
	}, 1280, 720)

	if !tt.HasText("KaSaW") || !tt.HasText("Under Kids") || !tt.HasText("0:42 / 3:00") {
		t.Fatalf("expected dock/sidebar texts, got %q", tt.Texts())
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked reads: %v", u)
	}

	// Below 879px the duration readout hides.
	st.WindowWidth.Set(800)
	tt.Advance(16)
	if tt.HasText("0:42 / 3:00") {
		t.Fatalf("expected duration readout hidden at width 800")
	}
}
