package home

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"kasaw/internal/model"
)

func TestComputeMostPlayedGrid(t *testing.T) {
	if r, c := ComputeMostPlayedGrid(8, 1280); r != 2 || c != 4 {
		t.Fatalf("8 items @ 1280 = (%d, %d), want (2, 4)", r, c)
	}
	if r, c := ComputeMostPlayedGrid(14, 1280); r != 3 || c != 5 {
		t.Fatalf("14 items @ 1280 = (%d, %d), want (3, 5)", r, c)
	}
	if r, _ := ComputeMostPlayedGrid(30, 840); r != 4 {
		t.Fatalf("30 items @ 840 rows = %d, want 4", r)
	}
}

func TestHomePageRendersShelvesWithoutUntrackedReads(t *testing.T) {
	page := model.Page{
		Shelves: []model.Shelf{
			{
				ID:     "hero",
				Layout: "hero",
				Kind:   "tracks",
				Tracks: []model.Track{
					{ID: "1", Ref: "ytm:1", Title: "Hero Song", Artist: "Hero Artist"},
					{ID: "2", Ref: "ytm:2", Title: "Tile Song", Artist: "Tile Artist"},
				},
			},
			{
				ID:     "albums",
				Title:  "Albums for you",
				Layout: "row",
				Kind:   "albums",
				Albums: []model.Album{
					{ID: "a1", Name: "Sample Album", Artist: "Album Artist", Year: 2025},
				},
			},
		},
	}

	st := &State{
		Page:           ui.NewSignalFunc(page, func(a, b model.Page) bool { return false }),
		Loading:        ui.NewSignal(false),
		ContainerWidth: ui.NewSignal(float32(1080)),
	}
	tt := ui.NewTester(func() { View(st) }, 1080, 720)

	wantGreeting := Greeting(time.Now())
	if !tt.HasText(wantGreeting) || !tt.HasText("Hero Song") || !tt.HasText("Albums for you") || !tt.HasText("Sample Album") {
		t.Fatalf("missing HomePage texts; got %q", tt.Texts())
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked reads: %v", u)
	}
}
