package player

import (
	"testing"
	"time"

	"github.com/dlcuy22/molo"
	"github.com/egoist/mygo/ui"

	"kasaw/internal/model"
)

func TestBackdropShaderCompiles(t *testing.T) {
	sh, err := CompileBackdropShader()
	if err != nil {
		t.Fatalf("CompileBackdropShader failed: %v", err)
	}
	if sh == nil {
		t.Fatalf("expected non-nil shader")
	}
}

func TestAlbumPlayerSheetRendersCleanly(t *testing.T) {
	durSec := ui.NewSignal(206.0)
	st := &State{
		Open:        ui.NewSignal(true),
		Track:       ui.NewSignal(model.Track{ID: "t1", Ref: "ytm:t1", Title: "Under Kids", Artist: "TUYU"}),
		HasTrack:    ui.NewSignal(true),
		IsPlaying:   ui.NewSignal(false),
		IsBuffering: ui.NewSignal(false),
		IsFavorite:  ui.NewSignal(false),
		Shuffled:    ui.NewSignal(false),
		RepeatMode:  ui.NewSignal(molo.RepeatOff),
		SourceLabel: ui.NewSignal("YTM"),
		PosSec:      ui.NewSignal(15.0),
		DurSec:      durSec,
		DurMax:      durSec.Get,
		LyricsOpen:  ui.NewSignal(false),
		QueueOpen:   ui.NewSignal(false),
		SpectrumBands: func() []float32 {
			return []float32{0.2, 0.5, 0.8, 0.4, 0.1}
		},
	}

	tt := ui.NewTester(func() { View(st) }, 1280, 720)
	if !tt.HasText("Under Kids") || !tt.HasText("TUYU") || !tt.HasText("0:15") {
		t.Fatalf("missing AlbumPlayer texts: %q", tt.Texts())
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked reads: %v", u)
	}
}

func TestAlbumPlayerSheetVerticalAnimation(t *testing.T) {
	open := ui.NewSignal(false)
	durSec := ui.NewSignal(180.0)
	st := &State{
		Open:        open,
		Track:       ui.NewSignal(model.Track{ID: "t1", Ref: "ytm:t1", Title: "Animated Track", Artist: "Artist"}),
		HasTrack:    ui.NewSignal(true),
		IsPlaying:   ui.NewSignal(false),
		IsBuffering: ui.NewSignal(false),
		IsFavorite:  ui.NewSignal(false),
		Shuffled:    ui.NewSignal(false),
		RepeatMode:  ui.NewSignal(molo.RepeatOff),
		PosSec:      ui.NewSignal(0.0),
		DurSec:      durSec,
		DurMax:      durSec.Get,
		LyricsOpen:  ui.NewSignal(false),
		QueueOpen:   ui.NewSignal(false),
	}

	tt := ui.NewTester(func() { View(st) }, 1280, 720)
	if tt.HasText("Animated Track") {
		t.Fatalf("expected sheet unmounted when initially closed")
	}

	open.Set(true)
	tt.Advance(16 * time.Millisecond)
	if !tt.HasText("Animated Track") {
		t.Fatalf("expected sheet mounted during open animation")
	}
	tt.Advance(350 * time.Millisecond)

	// Closing keeps the sheet mounted through the 420ms exit slide.
	open.Set(false)
	tt.Advance(100 * time.Millisecond)
	if !tt.HasText("Animated Track") {
		t.Fatalf("expected sheet still mounted during 420ms exit animation")
	}
	tt.Advance(400 * time.Millisecond)
	if tt.HasText("Animated Track") {
		t.Fatalf("expected sheet unmounted after 420ms exit animation")
	}
}

func TestAlbumPlayerNoLyricsCenterBehavior(t *testing.T) {
	behavior := ui.NewSignal("center")
	lyricsEmpty := ui.NewMemo(func() bool { return true })
	durSec := ui.NewSignal(180.0)
	st := &State{
		Open:             ui.NewSignal(true),
		Track:            ui.NewSignal(model.Track{ID: "t1", Ref: "ytm:t1", Title: "No Lyrics Track", Artist: "Artist"}),
		HasTrack:         ui.NewSignal(true),
		IsPlaying:        ui.NewSignal(false),
		IsBuffering:      ui.NewSignal(false),
		IsFavorite:       ui.NewSignal(false),
		Shuffled:         ui.NewSignal(false),
		RepeatMode:       ui.NewSignal(molo.RepeatOff),
		PosSec:           ui.NewSignal(0.0),
		DurSec:           durSec,
		DurMax:           durSec.Get,
		LyricsOpen:       ui.NewSignal(true),
		QueueOpen:        ui.NewSignal(false),
		NoLyricsBehavior: behavior,
		LyricsEmpty:      lyricsEmpty,
		LyricsLoading:    ui.NewSignal(false),
		LyricsSlot: func() {
			ui.Text("LYRICS_SLOT_MARKER")
		},
	}

	tt := ui.NewTester(func() { View(st) }, 1280, 720)
	if tt.HasText("LYRICS_SLOT_MARKER") {
		t.Fatalf("expected lyrics slot hidden in center mode when lyrics are empty")
	}
	titleRect, ok := tt.Find("No Lyrics Track")
	if !ok {
		t.Fatalf("title not found")
	}
	if cx := titleRect.X + titleRect.W/2; cx < 540 || cx > 740 {
		t.Fatalf("expected stage horizontally centered around 640px in center mode, got center=%f (rect=%+v)", cx, titleRect)
	}

	behavior.Set("stay")
	tt.Advance(450 * time.Millisecond)
	if !tt.HasText("LYRICS_SLOT_MARKER") {
		t.Fatalf("expected lyrics slot visible in stay mode even when lyrics are empty")
	}
}

func TestAlbumPlayerSpinnerHoldThenCenterAnimation(t *testing.T) {
	loading := ui.NewSignal(true)
	behavior := ui.NewSignal("center")
	lyricsEmpty := ui.NewMemo(func() bool { return true })
	durSec := ui.NewSignal(180.0)
	visStyle := ui.NewSignal("minimal")
	st := &State{
		Open:             ui.NewSignal(true),
		Track:            ui.NewSignal(model.Track{ID: "t1", Ref: "ytm:t1", Title: "Spin Center Track", Artist: "Artist"}),
		HasTrack:         ui.NewSignal(true),
		IsPlaying:        ui.NewSignal(false),
		IsBuffering:      ui.NewSignal(false),
		IsFavorite:       ui.NewSignal(false),
		Shuffled:         ui.NewSignal(false),
		RepeatMode:       ui.NewSignal(molo.RepeatOff),
		PosSec:           ui.NewSignal(0.0),
		DurSec:           durSec,
		DurMax:           durSec.Get,
		LyricsOpen:       ui.NewSignal(true),
		QueueOpen:        ui.NewSignal(false),
		VisualizerStyle:  visStyle,
		NoLyricsBehavior: behavior,
		LyricsEmpty:      lyricsEmpty,
		LyricsLoading:    loading,
		SpectrumBands: func() []float32 {
			return []float32{0.3, 0.7, 0.4}
		},
		LyricsSlot: func() {
			ui.Text("LYRICS_SPINNER_SLOT")
		},
	}

	tt := ui.NewTester(func() { View(st) }, 1280, 720)
	rStart, ok := tt.Find("Spin Center Track")
	if !ok {
		t.Fatalf("title not found")
	}
	if cx := rStart.X + rStart.W/2; cx > 400 {
		t.Fatalf("expected stage parked on left (~320px) while lyrics load, got center=%f", cx)
	}

	// Quick finish (<480ms): spinner must still hold stage on left until hold+fade complete.
	tt.Advance(50 * time.Millisecond)
	loading.Set(false)
	tt.Advance(200 * time.Millisecond)
	rHold, _ := tt.Find("Spin Center Track")
	if cx := rHold.X + rHold.W/2; cx > 400 {
		t.Fatalf("expected stage still held left during spinner hold/fade, got center=%f", cx)
	}

	// After 480ms min hold + 300ms fade + 420ms stage glide, stage must be centered (~640px).
	tt.Advance(1100 * time.Millisecond)
	rEnd, _ := tt.Find("Spin Center Track")
	if cx := rEnd.X + rEnd.W/2; cx < 540 || cx > 740 {
		t.Fatalf("expected stage animated to center (~640px), got center=%f", cx)
	}
}
