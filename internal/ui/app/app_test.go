package app

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/dlcuy22/molo"
	"github.com/dlcuy22/molo/provider"
	"github.com/egoist/mygo/ui"

	"kasaw/internal/audio"
	"kasaw/internal/model"
	"kasaw/internal/monochrome"
	"kasaw/internal/trackcache"
)

func makeTestPNG(c color.NRGBA) []byte {
	img := image.NewNRGBA(image.Rect(0, 0, 16, 16))
	for y := 0; y < 16; y++ {
		for x := 0; x < 16; x++ {
			img.SetNRGBA(x, y, c)
		}
	}
	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	return buf.Bytes()
}

func TestPlayerUIAndStreamingFlow(t *testing.T) {
	flacBytes, err := os.ReadFile("../../../testdata/sine_stereo_48k.flac")
	if err != nil {
		t.Fatalf("read test flac: %v", err)
	}
	coverPNG := makeTestPNG(color.NRGBA{R: 168, G: 68, B: 112, A: 255})

	var srvURL string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/catalog/search/tracks":
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"tracks": []map[string]any{
					{
						"id":          "t1",
						"trackId":     "t1",
						"title":       "REVELATION",
						"artistNames": []string{"Aiobahn +81"},
						"albumTitle":  "Drunken Goddess Reflux",
						"artwork":     srvURL + "/cover.png",
						"duration":    69000,
						"playable":    true,
					},
					{
						"id":          "t2",
						"trackId":     "t2",
						"title":       "Second Horizon",
						"artistNames": []string{"Monochrome Artist"},
						"albumTitle":  "Lossless EP",
						"artwork":     srvURL + "/cover.png",
						"duration":    125000,
						"playable":    true,
					},
				},
			})
		case strings.HasPrefix(r.URL.Path, "/v2/play/"):
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]string{
				"url": "/stream.flac",
				"rid": "rid-1",
			})
		case r.URL.Path == "/stream.flac":
			w.Header().Set("Content-Type", "audio/flac")
			http.ServeContent(w, r, "stream.flac", time.Unix(1, 0), bytes.NewReader(flacBytes))
		case r.URL.Path == "/cover.png":
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write(coverPNG)
		case r.URL.Path == "/v2/report/rid-1":
			w.WriteHeader(http.StatusNoContent)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	srvURL = srv.URL

	monoClient := monochrome.NewTestClient(srv.URL)
	cache, err := trackcache.Open(t.TempDir(), 16<<20)
	if err != nil {
		t.Fatalf("trackcache.Open: %v", err)
	}
	prov := audio.NewHybridProvider(monoClient, nil, cache, trackcache.NewStreamTracker(nil))
	pl, err := molo.New(
		molo.WithBackend("fake"),
		molo.WithProviders(prov, provider.LocalAudio{}),
	)
	if err != nil {
		t.Fatalf("molo.New: %v", err)
	}
	defer pl.Close()

	app := newPlayerAppWith(nil, nil, pl, monoClient, nil, prov, cache)
	tt := ui.NewTester(app.view, 1280, 720)
	defer app.Close()

	for _, txt := range []string{"KaSaW", "Home", "Search", "Effects", "Settings"} {
		if !tt.HasText(txt) {
			t.Fatalf("expected sidebar text %q, got %q", txt, tt.Texts())
		}
	}

	if err := tt.Click("Search"); err != nil {
		t.Fatalf("click Search nav: %v", err)
	}
	if err := tt.Click("Search tracks"); err != nil {
		t.Fatalf("click search input: %v", err)
	}
	tt.Type("revelation")
	app.SubmitSearch()

	waitForText(t, tt, "REVELATION", 2*time.Second)

	if err := tt.Click("REVELATION"); err != nil {
		t.Fatalf("click search result: %v", err)
	}

	waitForCondition(t, tt, 3*time.Second, func() bool {
		return app.currentTrack.Peek().Title == "REVELATION" && app.isPlaying.Peek()
	})

	if !tt.HasText("Aiobahn +81") {
		t.Fatalf("expected artist text, got %q", tt.Texts())
	}

	if err := tt.Click("Like track"); err != nil {
		t.Fatalf("click like track: %v", err)
	}
	if !monoClient.IsFavorite("t1") {
		t.Fatalf("expected t1 to be favorited")
	}

	if err := tt.Click("Play or pause"); err != nil {
		t.Fatalf("click pause: %v", err)
	}
	waitForCondition(t, tt, 2*time.Second, func() bool { return !app.isPlaying.Peek() })

	if err := tt.Click("Play or pause"); err != nil {
		t.Fatalf("click play: %v", err)
	}
	waitForCondition(t, tt, 2*time.Second, func() bool { return app.isPlaying.Peek() })

	if err := tt.Click("Shuffle"); err != nil {
		t.Fatalf("click shuffle: %v", err)
	}
	if !app.shuffled.Peek() {
		t.Fatalf("expected shuffle enabled")
	}

	if err := tt.Click("Repeat mode"); err != nil {
		t.Fatalf("click repeat 1: %v", err)
	}
	if app.repeatMode.Peek() != molo.RepeatAll {
		t.Fatalf("repeat = %v, want RepeatAll", app.repeatMode.Peek())
	}
	if err := tt.Click("Repeat mode"); err != nil {
		t.Fatalf("click repeat 2: %v", err)
	}
	if app.repeatMode.Peek() != molo.RepeatOne {
		t.Fatalf("repeat = %v, want RepeatOne", app.repeatMode.Peek())
	}
	if err := tt.Click("Repeat one"); err != nil {
		t.Fatalf("click repeat 3: %v", err)
	}
	if app.repeatMode.Peek() != molo.RepeatOff {
		t.Fatalf("repeat = %v, want RepeatOff", app.repeatMode.Peek())
	}

	if err := tt.Click("Next track"); err != nil {
		t.Fatalf("click next: %v", err)
	}
	waitForCondition(t, tt, 2*time.Second, func() bool {
		return app.currentTrack.Peek().Title == "Second Horizon"
	})
	if err := tt.Click("Previous track"); err != nil {
		t.Fatalf("click prev: %v", err)
	}
	waitForCondition(t, tt, 2*time.Second, func() bool {
		return app.currentTrack.Peek().Title == "REVELATION"
	})

	if err := tt.Click("Queue"); err != nil {
		t.Fatalf("click queue: %v", err)
	}
	if !tt.HasText("Second Horizon") {
		t.Fatalf("expected queued track in QueueWindow, got %q", tt.Texts())
	}
	if err := tt.Click("Queue"); err != nil {
		t.Fatalf("close queue: %v", err)
	}
	if tt.HasText("Second Horizon") {
		t.Fatalf("expected QueueWindow closed after toggling Queue, got %q", tt.Texts())
	}

	if err := tt.Click("Expand player"); err != nil {
		t.Fatalf("expand player: %v", err)
	}
	waitForCondition(t, tt, time.Second, func() bool { return app.playerOpen.Peek() })
	if err := tt.Click("Close player"); err != nil {
		t.Fatalf("close player: %v", err)
	}
	waitForCondition(t, tt, time.Second, func() bool { return !app.playerOpen.Peek() })

	if err := tt.Click("Settings"); err != nil {
		t.Fatalf("open settings: %v", err)
	}
	if !tt.HasText("Monochrome Server & Verification") {
		t.Fatalf("expected settings dialog, got %q", tt.Texts())
	}
	if err := tt.Click("Close"); err != nil {
		t.Fatalf("close settings: %v", err)
	}

	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked signal reads: %v", u)
	}
	if st := tt.StaticEffects(); len(st) > 0 {
		t.Errorf("static effects: %v", st)
	}
}

func TestSessionRequiredPromptsVerification(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/catalog/search/tracks":
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"error":"SESSION_REQUIRED"}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	monoClient := monochrome.NewTestClient(srv.URL)
	prov := audio.NewHybridProvider(monoClient, nil, nil, trackcache.NewStreamTracker(nil))
	pl, err := molo.New(
		molo.WithBackend("fake"),
		molo.WithProviders(prov, provider.LocalAudio{}),
	)
	if err != nil {
		t.Fatalf("molo.New: %v", err)
	}
	defer pl.Close()

	app := newPlayerAppWith(nil, nil, pl, monoClient, nil, prov, nil)
	tt := ui.NewTester(app.view, 1280, 720)
	defer app.Close()

	app.query.Set("track")
	app.SubmitSearch()

	waitForCondition(t, tt, 2*time.Second, func() bool {
		return app.verifyNeeded.Peek() && app.settingsOpen.Peek()
	})
}

func TestNarrowLayoutRendersCleanly(t *testing.T) {
	monoClient := monochrome.NewTestClient("http://127.0.0.1:0")
	prov := audio.NewHybridProvider(monoClient, nil, nil, trackcache.NewStreamTracker(nil))
	pl, err := molo.New(
		molo.WithBackend("fake"),
		molo.WithProviders(prov, provider.LocalAudio{}),
	)
	if err != nil {
		t.Fatalf("molo.New: %v", err)
	}
	defer pl.Close()

	app := newPlayerAppWith(nil, nil, pl, monoClient, nil, prov, nil)
	tr := model.Track{
		ID:       "preview-1",
		Ref:      monochrome.RefPrefix + "preview-1",
		Title:    "REVELATION",
		Artist:   "Aiobahn +81",
		Album:    "Drunken Goddess Reflux",
		Duration: 69 * time.Second,
	}
	prov.PutTrack(tr)
	app.currentTrack.Set(tr)
	app.hasTrack.Set(true)
	app.durSec.Set(69)
	app.posSec.Set(25)
	app.queueTracks.Set([]model.Track{tr})
	app.queueLen.Set(1)

	tt := ui.NewTester(app.view, 640, 480)
	defer app.Close()

	// At 640px (<= 879px), duration readout in the Dock must stay hidden.
	if tt.HasText("0:25 / 1:09") {
		t.Fatalf("expected dock duration readout hidden at 640px, got %q", tt.Texts())
	}
	for _, label := range []string{"Home", "Search", "Effects", "Settings", "Play or pause", "Queue", "Expand player"} {
		r, ok := tt.Find(label)
		if !ok {
			t.Fatalf("control %q not found at 640x480", label)
		}
		if r.X < 0 || r.Y < 0 || r.X+r.W > 640 || r.Y+r.H > 480 {
			t.Fatalf("control %q overflows 640x480 bounds: %+v", label, r)
		}
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked signal reads: %v", u)
	}
}

func waitForText(t *testing.T, tt *ui.Tester, sub string, limit time.Duration) {
	t.Helper()
	waitForCondition(t, tt, limit, func() bool { return tt.HasText(sub) })
}

func waitForCondition(t *testing.T, tt *ui.Tester, limit time.Duration, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(limit)
	for time.Now().Before(deadline) {
		tt.Advance(16 * time.Millisecond)
		if cond() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("condition not met within %v; texts=%q", limit, tt.Texts())
}
