package ytm

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

const genreLookupTimeout = 4 * time.Second

type genreTile struct {
	Name   string
	Params string
}

type genreCache struct {
	mu      sync.RWMutex
	artists map[string]string
	tiles   []genreTile
	tileExp time.Time
}

func newGenreCache() *genreCache {
	return &genreCache{
		artists: make(map[string]string),
	}
}

func (g *genreCache) lookupArtistGenre(ctx context.Context, hc *http.Client, artist string) string {
	key := strings.ToLower(strings.TrimSpace(artist))
	if key == "" || hc == nil {
		return ""
	}
	g.mu.RLock()
	cached, ok := g.artists[key]
	g.mu.RUnlock()
	if ok {
		return cached
	}

	gctx, cancel := context.WithTimeout(ctx, genreLookupTimeout)
	defer cancel()
	reqURL := "https://itunes.apple.com/search?term=" + url.QueryEscape(artist) + "&entity=musicArtist&limit=1"
	req, err := http.NewRequestWithContext(gctx, http.MethodGet, reqURL, nil)
	if err != nil {
		return ""
	}
	resp, err := hc.Do(req)
	if err != nil {
		return ""
	}
	defer resp.Body.Close()

	var parsed struct {
		Results []struct {
			PrimaryGenreName string `json:"primaryGenreName"`
		} `json:"results"`
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 || json.NewDecoder(resp.Body).Decode(&parsed) != nil {
		return ""
	}
	genre := ""
	if len(parsed.Results) > 0 {
		genre = strings.TrimSpace(parsed.Results[0].PrimaryGenreName)
	}
	g.mu.Lock()
	g.artists[key] = genre
	g.mu.Unlock()
	return genre
}
