package monochrome

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"kasaw/internal/model"
)

func TestMonochromeCatalogParsing(t *testing.T) {
	conductorJSON := []byte(`{
		"tracks": [
			{
				"id": "x:abc",
				"trackId": "x:abc",
				"title": "REVELATION",
				"artistNames": ["Aiobahn +81"],
				"albumTitle": "Drunken Goddess Reflux",
				"artwork": "https://example.com/cover.jpg",
				"duration": 69000,
				"playable": true
			},
			{
				"id": "x:unplayable",
				"title": "Hidden",
				"playable": false
			}
		]
	}`)
	tracks, err := parseTracksJSON(KindConductor, conductorJSON)
	if err != nil {
		t.Fatalf("parseTracksJSON conductor: %v", err)
	}
	if len(tracks) != 1 {
		t.Fatalf("got %d tracks, want 1", len(tracks))
	}
	if tracks[0].Title != "REVELATION" || tracks[0].Artist != "Aiobahn +81" || tracks[0].Duration != 69*time.Second {
		t.Fatalf("unexpected track: %+v", tracks[0])
	}

	relayJSON := []byte(`{
		"data": [
			{
				"id": "99",
				"title": "Relay Song",
				"artist": "Simon & Garfunkel&Art",
				"album": "Live",
				"duration": 185
			}
		]
	}`)
	relayTracks, err := parseTracksJSON(KindRelay, relayJSON)
	if err != nil {
		t.Fatalf("parseTracksJSON relay: %v", err)
	}
	if len(relayTracks) != 1 || relayTracks[0].Artist != "Simon & Garfunkel, Art" || relayTracks[0].Duration != 185*time.Second {
		t.Fatalf("unexpected relay track: %+v", relayTracks)
	}

	manifest := base64.StdEncoding.EncodeToString([]byte(`{"urls":["https://cdn.example/song.flac"]}`))
	if got := extractManifestURL([]byte(`{"manifest":"` + manifest + `"}`)); got != "https://cdn.example/song.flac" {
		t.Fatalf("extractManifestURL = %q", got)
	}
	if got := resolveRelativeURL("https://conductor.monochrome.st", "/v2/stream/1"); got != "https://conductor.monochrome.st/v2/stream/1" {
		t.Fatalf("resolveRelativeURL = %q", got)
	}
}

func TestServerFailoverOnDownHost(t *testing.T) {
	mirror := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/catalog/search/tracks" {
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"tracks": []map[string]any{
					{"id": "m1", "trackId": "m1", "title": "Mirror Track", "artistNames": []string{"Mirror Artist"}, "duration": 100000, "playable": true},
				},
			})
			return
		}
		http.NotFound(w, r)
	}))
	defer mirror.Close()

	dead := httptest.NewServer(http.NewServeMux())
	deadURL := dead.URL
	dead.Close()

	client := NewTestClient(deadURL)
	client.defaultMirrors = []serverEndpoint{{URL: mirror.URL, Kind: KindConductor}}

	tracks, err := client.SearchTracks(context.Background(), "mirror")
	if err != nil {
		t.Fatalf("SearchTracks failover: %v", err)
	}
	if len(tracks) != 1 || tracks[0].Title != "Mirror Track" {
		t.Fatalf("unexpected failover tracks: %+v", tracks)
	}
}

func TestSessionRequiredPromptsVerification(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/v2/play/") {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"error":"SESSION_REQUIRED"}`))
			return
		}
		http.NotFound(w, r)
	}))
	defer srv.Close()

	client := NewTestClient(srv.URL)
	_, _, _, err := client.ResolveStreamURL(context.Background(), "t1", "")
	if !errors.Is(err, ErrSessionRequired) {
		t.Fatalf("expected ErrSessionRequired, got %v", err)
	}
}

func TestMatchTrackScoring(t *testing.T) {
	cands := []model.Track{
		{ID: "wrong", Ref: "mono:wrong", Title: "Different Song", Artist: "Other", Duration: 180 * time.Second},
		{ID: "cover", Ref: "mono:cover", Title: "Eastside", Artist: "Piano Guy", Duration: 170 * time.Second},
		{ID: "exact", Ref: "mono:exact", Title: "Eastside", Artist: "benny blanco, Halsey, Khalid", Duration: 171 * time.Second, ISRC: "USUM71809132"},
	}
	got, ok := pickBestMatch(cands, "Eastside (Official Video)", "benny blanco", 173*time.Second, "")
	if !ok || got.ID != "exact" {
		t.Fatalf("expected exact match, got ok=%v track=%+v", ok, got)
	}
	gotISRC, ok := pickBestMatch(cands, "Renamed", "Someone", 0, "USUM71809132")
	if !ok || gotISRC.ID != "exact" {
		t.Fatalf("expected ISRC match, got ok=%v track=%+v", ok, gotISRC)
	}
	if _, ok := pickBestMatch(cands, "Unrelated Track", "Nobody", 200*time.Second, ""); ok {
		t.Fatalf("expected no match for unrelated track")
	}
}
