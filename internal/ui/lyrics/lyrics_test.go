package lyrics

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"kasaw/internal/lyrics"
)

func TestLyricClockAntiJitterAndActiveLine(t *testing.T) {
	c := &Clock{lastLineIdx: -1}
	c.Reanchor("ytm:1", 10000, true, 1000)
	// Slight backward jitter (120ms <= 250ms) should hold previous position.
	c.Reanchor("ytm:1", 9950, true, 1070)
	if got := c.Now(1070); got < 10070 {
		t.Fatalf("expected anti-jitter hold >= 10070, got %f", got)
	}

	lines := []lyrics.Line{
		{TimeMs: 0, Text: "Line 1"},
		{TimeMs: 5000, Text: "Line 2"},
		{TimeMs: 10000, Text: "Line 3"},
	}
	if idx := c.ActiveLineAt(lines, 5100); idx != 1 {
		t.Fatalf("active idx @ 5100 = %d, want 1", idx)
	}
	// 50ms backward crossing stays on line 1 (<= 80ms hold).
	if idx := c.ActiveLineAt(lines, 4950); idx != 1 {
		t.Fatalf("expected 80ms boundary hold on line 1, got %d", idx)
	}
}

func TestSweepSegmentsAndAlignment(t *testing.T) {
	line := lyrics.Line{
		Text: "Hello world",
		Words: []lyrics.Word{
			{Text: "Hello", StartMs: 0, EndMs: 500},
			{Text: "world", StartMs: 600, EndMs: 1200},
		},
	}
	segs := SweepSegments(line)
	if len(segs) != 3 || !segs[0].Timed || segs[1].Timed || !segs[2].Timed {
		t.Fatalf("unexpected segments: %+v", segs)
	}
	if got := WordOpacity(250, 0, 500); got < 0.64 || got > 0.66 {
		t.Fatalf("WordOpacity midpoint = %f, want ~0.65", got)
	}
	if !IsRTL("مرحبا") || IsRTL("Hello") {
		t.Fatalf("IsRTL check failed")
	}
	if LineAlign("v1000", true) != "center" || LineAlign("v2", true) != "right" || LineAlign("v1", true) != "left" {
		t.Fatalf("LineAlign rules failed")
	}
}

func TestLyricsViewRendersCleanly(t *testing.T) {
	doc := &lyrics.Document{
		Synced:   true,
		Provider: "lrclib",
		Lines: []lyrics.Line{
			{TimeMs: 0, Text: "夜に駆ける", Translation: "Racing into the night"},
			{TimeMs: 5000, Text: "♪"},
		},
	}
	st := &State{
		Doc:              ui.NewSignal(doc),
		TranslateVisible: ui.NewSignal(true),
		TrackRef:         ui.NewSignal("ytm:1"),
		PosMs:            ui.NewSignal(1000.0),
		IsPlaying:        ui.NewSignal(false),
	}
	tt := ui.NewTester(func() { View(st) }, 500, 700)
	if !tt.HasText("夜に駆ける") || !tt.HasText("Racing into the night") || !tt.HasText("Lyrics provided by lrclib (line synced)") {
		t.Fatalf("missing lyric texts: %q", tt.Texts())
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked reads: %v", u)
	}
}

func TestEmptyLyricsCenteredVertically(t *testing.T) {
	st := &State{
		Doc:       ui.NewSignal[*lyrics.Document](nil),
		Loading:   ui.NewSignal(false),
		TrackRef:  ui.NewSignal("ytm:empty"),
		PosMs:     ui.NewSignal(0.0),
		IsPlaying: ui.NewSignal(false),
	}
	tt := ui.NewTester(func() { View(st) }, 500, 700)
	r, ok := tt.Find("No lyrics available for this track")
	if !ok {
		t.Fatalf("empty lyrics label not found; texts=%q", tt.Texts())
	}
	cy := r.Y + r.H/2
	if cy < 300 || cy > 400 {
		t.Fatalf("expected empty lyrics vertically centered near 350px, got cy=%f (rect=%+v)", cy, r)
	}
	cx := r.X + r.W/2
	if cx < 200 || cx > 300 {
		t.Fatalf("expected empty lyrics horizontally centered near 250px, got cx=%f (rect=%+v)", cx, r)
	}
}

func TestQualityLyricsSweepAndInstrumentalProgress(t *testing.T) {
	lines := []lyrics.Line{
		{
			TimeMs: 0,
			Text:   "Hello world",
			Words: []lyrics.Word{
				{Text: "Hello", StartMs: 0, EndMs: 500},
				{Text: "world", StartMs: 600, EndMs: 1200},
			},
		},
		{TimeMs: 2000, Text: "♪"},
		{TimeMs: 12000, Text: "Next verse"},
	}
	segs := SweepSegments(lines[0])
	if len(segs) != 3 || segs[0].StartRune != 0 || segs[0].EndRune != 5 || segs[2].StartRune != 6 || segs[2].EndRune != 11 {
		t.Fatalf("unexpected rune offsets in segments: %+v", segs)
	}
	if prog := InstrumentalNoteProgress(lines, 1, 7000); prog < 0.49 || prog > 0.51 {
		t.Fatalf("InstrumentalNoteProgress midpoint = %f, want 0.5", prog)
	}
	if w := NextWakeMs(lines, 0, 200); w != 0 {
		t.Fatalf("NextWakeMs inside active word = %f, want 0", w)
	}

	c := &Clock{lastLineIdx: -1, SeekHoldMs: -1}
	c.Reanchor("ytm:1", 0, true, 900)
	c.HoldSeek("ytm:1", 12000, 1000)
	c.Reanchor("ytm:1", 500, true, 1200)
	if got := c.Now(1200); got != 12000 {
		t.Fatalf("expected HoldSeek to keep 12000 before settle, got %f", got)
	}
	c.Reanchor("ytm:1", 12300, true, 1300)
	if got := c.Now(1300); got != 12300 {
		t.Fatalf("expected HoldSeek to release once target reached, got %f", got)
	}

	doc := &lyrics.Document{Synced: true, Provider: "unison", Lines: lines}
	st := &State{
		Doc:       ui.NewSignal(doc),
		TrackRef:  ui.NewSignal("ytm:1"),
		PosMs:     ui.NewSignal(300.0),
		IsPlaying: ui.NewSignal(false),
	}
	tt := ui.NewTester(func() { View(st) }, 500, 700)
	if !tt.HasText("Hello world") {
		t.Fatalf("expected quality sweep lyric line visible, got %q", tt.Texts())
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked reads: %v", u)
	}
}
