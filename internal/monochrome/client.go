// Package monochrome implements KaSaW's priority lossless FLAC client against
// Monochrome (conductor.monochrome.st and mirrors), including multi-server
// failover, Turnstile session persistence, and title/artist/duration/ISRC matching.
package monochrome

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"

	"kasaw/internal/model"
	"kasaw/internal/netclient"
)

const (
	DefaultServer      = "https://conductor.monochrome.st"
	ChallengeURL       = "https://monochrome.st/challenge"
	RefPrefix          = "mono:"
	sessionRenewMargin = 30 * time.Minute
	serverDownCooldown = 10 * time.Minute
	defaultRetryAfter  = 5 * time.Second
	maxRetryAfter      = 300 * time.Second
	matchMinScore      = 70
)

var (
	ErrSessionRequired  = errors.New("monochrome verification required")
	ErrTrackUnavailable = errors.New("no lossless stream on Monochrome")
	ErrRateLimited      = errors.New("monochrome server rate limited")

	scriptSrcRegex     = regexp.MustCompile(`(?i)<script[^>]+src=["']([^"']+)["']`)
	modulePreloadRegex = regexp.MustCompile(`(?i)<link[^>]+rel=["']modulepreload["'][^>]+href=["']([^"']+)["']|<link[^>]+href=["']([^"']+)["'][^>]+rel=["']modulepreload["']`)
	serverLinkRegex    = regexp.MustCompile(`https://[a-z0-9-]+(?:\.[a-z0-9-]+)+`)
	parenSuffixRegex   = regexp.MustCompile(`(?i)\s*[\(\[](?:official\s*(?:music\s*)?(?:video|audio|lyric(?:s)?\s*video)|mv|hd|4k|lyrics?|topic)[\)\]]`)
)

// ServerKind identifies the HTTP contract spoken by a Monochrome host.
type ServerKind string

const (
	KindConductor ServerKind = "conductor"
	KindStreamer  ServerKind = "streamer"
	KindRelay     ServerKind = "relay"
)

type serverEndpoint struct {
	URL  string
	Kind ServerKind
}

var officialConductorMirrors = []serverEndpoint{
	{URL: "https://conductor.monochrome.st", Kind: KindConductor},
	{URL: "https://apiv2.monochrome.st", Kind: KindConductor},
	{URL: "https://apiv2n2.monochrome.st", Kind: KindConductor},
}

type savedState struct {
	ServerURL     string   `json:"serverUrl,omitempty"`
	ServerKind    string   `json:"serverKind,omitempty"`
	Session       string   `json:"session,omitempty"`
	SessionExpiry int64    `json:"sessionExpiry,omitempty"`
	Favorites     []string `json:"favorites,omitempty"`
}

// Client handles Monochrome catalog search, track matching, lossless FLAC
// stream URL resolution, session verification persistence, and mirror failover.
type Client struct {
	apiHTTP    *http.Client
	streamHTTP *http.Client

	mu               sync.RWMutex
	serverURL        string
	serverKind       ServerKind
	defaultMirrors   []serverEndpoint
	downUntil        map[string]time.Time
	rateLimitedUntil map[string]time.Time
	session          string
	sessionExpiry    time.Time
	tracks           map[string]model.Track
	favorites        map[string]bool
	configPath       string
}

// NewClient creates a Monochrome Client persisting config under the user config directory.
func NewClient() *Client {
	cfgDir, err := os.UserConfigDir()
	cfgPath := ""
	if err == nil && cfgDir != "" {
		cfgPath = filepath.Join(cfgDir, "kasaw", "monochrome.json")
	}
	c := &Client{
		apiHTTP:          netclient.NewResilientHTTPClient(15 * time.Second),
		streamHTTP:       netclient.NewResilientHTTPClient(0),
		serverURL:        DefaultServer,
		serverKind:       KindConductor,
		defaultMirrors:   append([]serverEndpoint(nil), officialConductorMirrors...),
		downUntil:        make(map[string]time.Time),
		rateLimitedUntil: make(map[string]time.Time),
		tracks:           make(map[string]model.Track),
		favorites:        make(map[string]bool),
		configPath:       cfgPath,
	}
	c.loadState()
	if env := strings.TrimSpace(os.Getenv("MONOCHROME_SERVER")); env != "" {
		c.serverURL = strings.TrimRight(env, "/")
	}
	return c
}

// StreamHTTP returns the timeout-less HTTP client used for streaming FLAC audio.
func (c *Client) StreamHTTP() *http.Client {
	return c.streamHTTP
}

func (c *Client) loadState() {
	if c.configPath == "" {
		return
	}
	raw, err := os.ReadFile(c.configPath)
	if err != nil {
		return
	}
	var st savedState
	if json.Unmarshal(raw, &st) != nil {
		return
	}
	if st.ServerURL != "" {
		c.serverURL = strings.TrimRight(st.ServerURL, "/")
	}
	if st.ServerKind != "" {
		c.serverKind = ServerKind(st.ServerKind)
	}
	if st.Session != "" && st.SessionExpiry > time.Now().Unix() {
		c.session = st.Session
		c.sessionExpiry = time.Unix(st.SessionExpiry, 0)
	}
	for _, id := range st.Favorites {
		if id != "" {
			c.favorites[id] = true
		}
	}
}

func (c *Client) saveStateLocked() {
	if c.configPath == "" {
		return
	}
	favs := make([]string, 0, len(c.favorites))
	for id, on := range c.favorites {
		if on {
			favs = append(favs, id)
		}
	}
	st := savedState{
		ServerURL:     c.serverURL,
		ServerKind:    string(c.serverKind),
		Session:       c.session,
		SessionExpiry: c.sessionExpiry.Unix(),
		Favorites:     favs,
	}
	data, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return
	}
	if err := os.MkdirAll(filepath.Dir(c.configPath), 0o755); err != nil {
		return
	}
	_ = os.WriteFile(c.configPath, data, 0o600)
}

func (c *Client) ServerURL() string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.serverURL
}

func (c *Client) HasValidSession() bool {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.session != "" && time.Now().Before(c.sessionExpiry.Add(-sessionRenewMargin))
}

func (c *Client) IsFavorite(id string) bool {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.favorites[id]
}

func (c *Client) ToggleFavorite(id string) bool {
	if id == "" {
		return false
	}
	c.mu.Lock()
	next := !c.favorites[id]
	if next {
		c.favorites[id] = true
	} else {
		delete(c.favorites, id)
	}
	c.saveStateLocked()
	c.mu.Unlock()
	return next
}

func (c *Client) PutTrack(t model.Track) {
	if t.Ref == "" {
		return
	}
	c.mu.Lock()
	c.tracks[t.Ref] = t
	c.mu.Unlock()
}

func (c *Client) TrackByRef(ref string) (model.Track, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	t, ok := c.tracks[ref]
	return t, ok
}

func (c *Client) ClearSession() {
	c.mu.Lock()
	c.session = ""
	c.sessionExpiry = time.Time{}
	c.saveStateLocked()
	c.mu.Unlock()
}

// SetServer validates and persists a custom Monochrome server URL (including
// Mochy-style site discovery when given a web frontend origin).
func (c *Client) SetServer(ctx context.Context, rawURL string) error {
	clean := strings.TrimSpace(rawURL)
	if clean == "" {
		clean = DefaultServer
	}
	if !strings.Contains(clean, "://") {
		clean = "https://" + clean
	}
	u, err := url.Parse(clean)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return fmt.Errorf("invalid server URL %q", rawURL)
	}
	origin := u.Scheme + "://" + u.Host
	base := strings.TrimRight(origin+strings.TrimRight(u.Path, "/"), "/")

	ep := serverEndpoint{URL: base, Kind: KindConductor}
	if base != DefaultServer {
		detected, ok := c.identifyEndpoint(ctx, base)
		if !ok && origin != base {
			detected, ok = c.identifyEndpoint(ctx, origin)
		}
		if !ok {
			if siteEP, found := c.discoverServerInSite(ctx, origin); found {
				detected = siteEP
				ok = true
			}
		}
		if !ok {
			return fmt.Errorf("server %s did not answer a Monochrome search endpoint", base)
		}
		ep = detected
	}

	c.mu.Lock()
	c.serverURL = ep.URL
	c.serverKind = ep.Kind
	delete(c.downUntil, ep.URL)
	delete(c.rateLimitedUntil, ep.URL)
	c.saveStateLocked()
	c.mu.Unlock()
	return nil
}

func (c *Client) identifyEndpoint(ctx context.Context, base string) (serverEndpoint, bool) {
	probes := []struct {
		kind ServerKind
		url  string
		hdrs map[string]string
	}{
		{KindConductor, base + "/catalog/search/tracks?q=test&limit=1", nil},
		{KindStreamer, base + "/search/tracks?q=test&limit=1", nil},
		{KindRelay, base + "/search?q=test&n=1", map[string]string{"X-Relay-Client": "relay/2"}},
	}
	for _, p := range probes {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, p.url, nil)
		if err != nil {
			continue
		}
		req.Header.Set("Accept", "application/json")
		for k, v := range p.hdrs {
			req.Header.Set(k, v)
		}
		resp, err := c.apiHTTP.Do(req)
		if err != nil {
			continue
		}
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 256<<10))
		resp.Body.Close()
		if resp.StatusCode >= 200 && resp.StatusCode < 300 {
			if _, err := parseTracksJSON(p.kind, body); err == nil {
				return serverEndpoint{URL: base, Kind: p.kind}, true
			}
		}
	}
	return serverEndpoint{}, false
}

func (c *Client) discoverServerInSite(ctx context.Context, origin string) (serverEndpoint, bool) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, origin, nil)
	if err != nil {
		return serverEndpoint{}, false
	}
	resp, err := c.apiHTTP.Do(req)
	if err != nil {
		return serverEndpoint{}, false
	}
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 512<<10))
	resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return serverEndpoint{}, false
	}
	html := string(body)
	var candidates []string
	seen := make(map[string]bool)
	addLinks := func(text string) {
		for _, m := range serverLinkRegex.FindAllString(text, -1) {
			u, perr := url.Parse(m)
			if perr != nil {
				continue
			}
			h := strings.ToLower(u.Hostname())
			if (strings.HasPrefix(h, "conductor.") || strings.HasPrefix(h, "tracks.") || strings.HasPrefix(h, "apiv2") || strings.Contains(h, "relay")) && !seen[m] {
				seen[m] = true
				candidates = append(candidates, m)
			}
		}
	}
	addLinks(html)

	var scriptRefs []string
	for _, m := range scriptSrcRegex.FindAllStringSubmatch(html, 8) {
		scriptRefs = append(scriptRefs, m[1])
	}
	for _, m := range modulePreloadRegex.FindAllStringSubmatch(html, 8) {
		if m[1] != "" {
			scriptRefs = append(scriptRefs, m[1])
		} else if m[2] != "" {
			scriptRefs = append(scriptRefs, m[2])
		}
	}
	for _, ref := range scriptRefs {
		resolved := resolveRelativeURL(origin, ref)
		if !strings.HasPrefix(resolved, origin+"/") {
			continue
		}
		sreq, serr := http.NewRequestWithContext(ctx, http.MethodGet, resolved, nil)
		if serr != nil {
			continue
		}
		sresp, serr := c.apiHTTP.Do(sreq)
		if serr != nil {
			continue
		}
		sbody, _ := io.ReadAll(io.LimitReader(sresp.Body, 512<<10))
		sresp.Body.Close()
		if sresp.StatusCode >= 200 && sresp.StatusCode < 300 {
			addLinks(string(sbody))
		}
		if len(candidates) >= 8 {
			break
		}
	}
	for i, cand := range candidates {
		if i >= 8 {
			break
		}
		if ep, ok := c.identifyEndpoint(ctx, cand); ok {
			return ep, true
		}
	}
	return serverEndpoint{}, false
}

func (c *Client) allServers() []serverEndpoint {
	c.mu.RLock()
	primary := serverEndpoint{URL: c.serverURL, Kind: c.serverKind}
	mirrors := c.defaultMirrors
	c.mu.RUnlock()

	out := []serverEndpoint{primary}
	for _, m := range mirrors {
		if m.URL != primary.URL {
			out = append(out, m)
		}
	}
	return out
}

func (c *Client) usableServers() []serverEndpoint {
	all := c.allServers()
	now := time.Now()
	c.mu.RLock()
	var usable []serverEndpoint
	for _, s := range all {
		if until, ok := c.downUntil[s.URL]; ok && now.Before(until) {
			continue
		}
		if until, ok := c.rateLimitedUntil[s.URL]; ok && now.Before(until) {
			continue
		}
		usable = append(usable, s)
	}
	c.mu.RUnlock()
	if len(usable) == 0 {
		return all
	}
	return usable
}

func (c *Client) markDown(serverURL string) {
	c.mu.Lock()
	c.downUntil[serverURL] = time.Now().Add(serverDownCooldown)
	c.mu.Unlock()
}

func (c *Client) clearDown(serverURL string) {
	c.mu.Lock()
	delete(c.downUntil, serverURL)
	c.mu.Unlock()
}

func (c *Client) recordRateLimit(serverURL string, resp *http.Response) {
	wait := defaultRetryAfter
	if ra := strings.TrimSpace(resp.Header.Get("Retry-After")); ra != "" {
		if sec, err := strconv.ParseInt(ra, 10, 64); err == nil && sec > 0 {
			wait = time.Duration(sec) * time.Second
		}
	}
	if wait > maxRetryAfter {
		wait = maxRetryAfter
	}
	c.mu.Lock()
	c.rateLimitedUntil[serverURL] = time.Now().Add(wait)
	c.mu.Unlock()
}

func (c *Client) needsSession(server string) bool {
	u, err := url.Parse(server)
	if err != nil {
		return false
	}
	switch strings.ToLower(u.Hostname()) {
	case "conductor.monochrome.st",
		"apiv2.monochrome.st",
		"apiv2n2.monochrome.st",
		"search-api.monochrome.st",
		"tracks.monochrome.st",
		"senl.monochrome.st":
		return true
	default:
		return false
	}
}

func (c *Client) withSessionFor(serverURL, rawURL string) string {
	c.mu.RLock()
	sess := c.session
	c.mu.RUnlock()
	if sess == "" || !c.needsSession(serverURL) {
		return rawURL
	}
	sep := "?"
	if strings.Contains(rawURL, "?") {
		sep = "&"
	}
	return rawURL + sep + "s=" + url.QueryEscape(sess)
}

// ExchangeTurnstileToken trades a user-completed Cloudflare Turnstile token
// from https://monochrome.st/challenge for a playback session token.
func (c *Client) ExchangeTurnstileToken(ctx context.Context, token string) error {
	payload, err := json.Marshal(map[string]string{"token": token})
	if err != nil {
		return errors.New(netclient.SanitizeNetError(err))
	}
	c.mu.RLock()
	base := c.serverURL
	c.mu.RUnlock()

	sessionURL := DefaultServer + "/session"
	if c.needsSession(base) {
		sessionURL = base + "/session"
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, sessionURL, bytes.NewReader(payload))
	if err != nil {
		return errors.New(netclient.SanitizeNetError(err))
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")

	resp, err := c.apiHTTP.Do(req)
	if err != nil {
		return errors.New(netclient.SanitizeNetError(err))
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	if resp.StatusCode == http.StatusTooManyRequests {
		return ErrRateLimited
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("session verification failed (%d): %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	var out struct {
		Session string `json:"session"`
		Expires int64  `json:"expires"`
	}
	if err := json.Unmarshal(body, &out); err != nil {
		return err
	}
	expiry := time.Now().Add(40 * time.Minute)
	if out.Session != "" && out.Expires > time.Now().Unix() {
		expiry = time.Unix(out.Expires, 0)
	}
	c.mu.Lock()
	c.session = out.Session
	c.sessionExpiry = expiry
	c.saveStateLocked()
	c.mu.Unlock()
	return nil
}

// SearchTracks queries usable Monochrome servers in priority order for matching tracks.
func (c *Client) SearchTracks(ctx context.Context, query string) ([]model.Track, error) {
	query = strings.TrimSpace(query)
	if query == "" {
		return nil, nil
	}
	var lastErr error
	for _, srv := range c.usableServers() {
		tracks, err := c.searchOnServer(ctx, srv, query)
		if err == nil {
			for _, tr := range tracks {
				c.PutTrack(tr)
			}
			return tracks, nil
		}
		if errors.Is(err, ErrSessionRequired) {
			return nil, ErrSessionRequired
		}
		lastErr = err
	}
	if lastErr != nil {
		return nil, lastErr
	}
	return nil, errors.New("Monochrome catalog unavailable")
}

// MatchTrack searches Monochrome and picks the highest-scoring lossless candidate
// matching title, artist, duration, and optional ISRC.
func (c *Client) MatchTrack(ctx context.Context, title, artist string, duration time.Duration, isrc string) (model.Track, bool) {
	core := cleanTitle(title)
	if core == "" {
		return model.Track{}, false
	}
	query := strings.TrimSpace(leadArtist(artist) + " " + core)
	candidates, err := c.SearchTracks(ctx, query)
	if err != nil || len(candidates) == 0 {
		return model.Track{}, false
	}
	return pickBestMatch(candidates, title, artist, duration, isrc)
}

func pickBestMatch(candidates []model.Track, title, artist string, duration time.Duration, isrc string) (model.Track, bool) {
	var best model.Track
	bestScore := 0
	for _, cand := range candidates {
		sc := scoreTrackCandidate(cand, title, artist, duration, isrc)
		if sc > bestScore {
			bestScore = sc
			best = cand
		}
	}
	if bestScore < matchMinScore {
		return model.Track{}, false
	}
	return best, true
}

func scoreTrackCandidate(cand model.Track, targetTitle, targetArtist string, targetDur time.Duration, targetISRC string) int {
	if targetISRC != "" && cand.ISRC != "" && strings.EqualFold(strings.TrimSpace(targetISRC), strings.TrimSpace(cand.ISRC)) {
		return 150
	}
	score := 0
	cTitle := normalizeMatchText(cleanTitle(cand.Title))
	tTitle := normalizeMatchText(cleanTitle(targetTitle))
	if cTitle == "" || tTitle == "" {
		return 0
	}
	switch {
	case cTitle == tTitle:
		score += 55
	case strings.Contains(cTitle, tTitle) || strings.Contains(tTitle, cTitle):
		score += 35
	default:
		return 0
	}

	cArtist := normalizeMatchText(cand.Artist)
	tArtist := normalizeMatchText(leadArtist(targetArtist))
	if tArtist != "" && cArtist != "" {
		switch {
		case cArtist == tArtist:
			score += 35
		case strings.Contains(cArtist, tArtist) || strings.Contains(tArtist, cArtist):
			score += 25
		default:
			score -= 20
		}
	}

	candDur := cand.BestDuration()
	if targetDur > 0 && candDur > 0 {
		diff := math.Abs((candDur - targetDur).Seconds())
		switch {
		case diff <= 3:
			score += 25
		case diff <= 7:
			score += 10
		case diff > 20:
			score -= 30
		}
	}
	return score
}

func cleanTitle(raw string) string {
	return strings.TrimSpace(parenSuffixRegex.ReplaceAllString(raw, ""))
}

func leadArtist(raw string) string {
	parts := strings.FieldsFunc(raw, func(r rune) bool {
		return r == ',' || r == ';'
	})
	if len(parts) > 0 {
		return strings.TrimSpace(parts[0])
	}
	return strings.TrimSpace(raw)
}

func normalizeMatchText(s string) string {
	var b strings.Builder
	lastSpace := true
	for _, r := range strings.ToLower(strings.TrimSpace(s)) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
			lastSpace = false
		} else if !lastSpace {
			b.WriteByte(' ')
			lastSpace = true
		}
	}
	return strings.TrimSpace(b.String())
}

func (c *Client) searchOnServer(ctx context.Context, srv serverEndpoint, query string) ([]model.Track, error) {
	var rawURL string
	switch srv.Kind {
	case KindStreamer:
		rawURL = fmt.Sprintf("%s/search/tracks?q=%s&limit=25", srv.URL, url.QueryEscape(query))
	case KindRelay:
		rawURL = fmt.Sprintf("%s/search?q=%s&n=25", srv.URL, url.QueryEscape(query))
	default:
		rawURL = fmt.Sprintf("%s/catalog/search/tracks?q=%s&limit=25", srv.URL, url.QueryEscape(query))
	}

	reqURL := c.withSessionFor(srv.URL, rawURL)
	resp, err := c.doSearchGet(ctx, srv.Kind, reqURL)
	if err != nil {
		c.markDown(srv.URL)
		return nil, errors.New(netclient.SanitizeNetError(err))
	}
	if resp.StatusCode == http.StatusUnauthorized && reqURL != rawURL {
		resp.Body.Close()
		c.ClearSession()
		resp, err = c.doSearchGet(ctx, srv.Kind, rawURL)
		if err != nil {
			c.markDown(srv.URL)
			return nil, errors.New(netclient.SanitizeNetError(err))
		}
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusUnauthorized {
		c.ClearSession()
		return nil, ErrSessionRequired
	}
	if resp.StatusCode == http.StatusTooManyRequests {
		c.recordRateLimit(srv.URL, resp)
		return nil, ErrRateLimited
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return nil, errors.New(netclient.SanitizeNetError(err))
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("search failed (%d)", resp.StatusCode)
	}
	c.clearDown(srv.URL)
	return parseTracksJSON(srv.Kind, body)
}

func (c *Client) doSearchGet(ctx context.Context, kind ServerKind, reqURL string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, reqURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	if kind == KindRelay {
		req.Header.Set("X-Relay-Client", "relay/2")
	}
	return c.apiHTTP.Do(req)
}

func parseTracksJSON(kind ServerKind, raw []byte) ([]model.Track, error) {
	if kind == KindRelay {
		var payload struct {
			Data []struct {
				ID       string `json:"id"`
				Title    string `json:"title"`
				Artist   string `json:"artist"`
				Album    string `json:"album"`
				Duration int64  `json:"duration"`
				ISRC     string `json:"isrc"`
			} `json:"data"`
		}
		if err := json.Unmarshal(raw, &payload); err != nil {
			return nil, err
		}
		if payload.Data == nil {
			return nil, errors.New("not a relay response")
		}
		out := make([]model.Track, 0, len(payload.Data))
		for _, item := range payload.Data {
			if item.ID == "" || item.Title == "" {
				continue
			}
			parts := splitRelayArtists(item.Artist)
			dur := normalizeDuration(item.Duration)
			out = append(out, model.Track{
				ID:         item.ID,
				Ref:        RefPrefix + item.ID,
				NativeID:   item.ID,
				Title:      item.Title,
				Artist:     strings.Join(parts, ", "),
				Album:      item.Album,
				Duration:   dur,
				DurationMs: dur.Milliseconds(),
				ISRC:       item.ISRC,
			})
		}
		return out, nil
	}

	var payload struct {
		Tracks []struct {
			ID           string   `json:"id"`
			TrackID      string   `json:"trackId"`
			Title        string   `json:"title"`
			ArtistNames  []string `json:"artistNames"`
			Artists      []struct {
				Name        string `json:"name"`
				DisplayName string `json:"displayName"`
			} `json:"artists"`
			AlbumTitle   string `json:"albumTitle"`
			ReleaseTitle string `json:"releaseTitle"`
			Artwork      string `json:"artwork"`
			Cover        string `json:"cover"`
			Duration     int64  `json:"duration"`
			ISRC         string `json:"isrc"`
			Playable     *bool  `json:"playable"`
		} `json:"tracks"`
	}
	if err := json.Unmarshal(raw, &payload); err != nil {
		return nil, err
	}
	if payload.Tracks == nil {
		return nil, errors.New("missing tracks array")
	}

	seen := make(map[string]bool, len(payload.Tracks))
	out := make([]model.Track, 0, len(payload.Tracks))
	for _, item := range payload.Tracks {
		if item.Playable != nil && !*item.Playable {
			continue
		}
		id := item.TrackID
		if id == "" {
			id = item.ID
		}
		if id == "" || item.Title == "" || seen[id] {
			continue
		}
		seen[id] = true

		var artists []string
		for _, a := range item.ArtistNames {
			if strings.TrimSpace(a) != "" {
				artists = append(artists, strings.TrimSpace(a))
			}
		}
		if len(artists) == 0 {
			for _, a := range item.Artists {
				name := strings.TrimSpace(a.DisplayName)
				if name == "" {
					name = strings.TrimSpace(a.Name)
				}
				if name != "" {
					artists = append(artists, name)
				}
			}
		}
		album := item.AlbumTitle
		if album == "" {
			album = item.ReleaseTitle
		}
		art := item.Artwork
		if art == "" {
			art = item.Cover
		}
		dur := normalizeDuration(item.Duration)
		out = append(out, model.Track{
			ID:         id,
			Ref:        RefPrefix + id,
			NativeID:   id,
			Title:      item.Title,
			Artist:     strings.Join(artists, ", "),
			Album:      album,
			ArtworkURL: art,
			ImageURL:   art,
			Duration:   dur,
			DurationMs: dur.Milliseconds(),
			ISRC:       item.ISRC,
		})
	}
	return out, nil
}

func splitRelayArtists(s string) []string {
	var out []string
	start := 0
	for i := 0; i < len(s); i++ {
		if s[i] == '&' {
			prevSpace := i > 0 && s[i-1] == ' '
			nextSpace := i+1 < len(s) && s[i+1] == ' '
			if !prevSpace && !nextSpace {
				if part := strings.TrimSpace(s[start:i]); part != "" {
					out = append(out, part)
				}
				start = i + 1
			}
		}
	}
	if tail := strings.TrimSpace(s[start:]); tail != "" {
		out = append(out, tail)
	}
	return out
}

func normalizeDuration(raw int64) time.Duration {
	if raw <= 0 {
		return 0
	}
	if raw > 10_000 {
		return time.Duration(raw) * time.Millisecond
	}
	return time.Duration(raw) * time.Second
}

// ResolveStreamURL resolves a track ID to a direct lossless FLAC stream URL,
// failing over across usable Monochrome servers when a host is unreachable or rate limited.
func (c *Client) ResolveStreamURL(ctx context.Context, trackID, failedRID string) (serverURL, streamURL, rid string, err error) {
	var lastErr error
	for _, srv := range c.usableServers() {
		sURL, rID, serr := c.resolveStreamOnServer(ctx, srv, trackID, failedRID)
		if serr == nil {
			c.clearDown(srv.URL)
			return srv.URL, sURL, rID, nil
		}
		if errors.Is(serr, ErrSessionRequired) {
			return "", "", "", ErrSessionRequired
		}
		lastErr = serr
	}
	if lastErr == nil {
		lastErr = ErrTrackUnavailable
	}
	return "", "", "", lastErr
}

func (c *Client) resolveStreamOnServer(ctx context.Context, srv serverEndpoint, trackID, failedRID string) (streamURL, rid string, err error) {
	base := srv.URL
	switch srv.Kind {
	case KindRelay:
		reqURL := fmt.Sprintf("%s/s/%s?q=flac", base, url.PathEscape(trackID))
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, reqURL, nil)
		if err != nil {
			return "", "", err
		}
		req.Header.Set("X-Relay-Client", "relay/2")
		req.Header.Set("Range", "bytes=0-41")
		resp, err := c.apiHTTP.Do(req)
		if err != nil {
			c.markDown(base)
			return "", "", errors.New(netclient.SanitizeNetError(err))
		}
		resp.Body.Close()
		if resp.StatusCode == http.StatusTooManyRequests {
			c.recordRateLimit(base, resp)
			return "", "", ErrRateLimited
		}
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return "", "", fmt.Errorf("relay returned %d", resp.StatusCode)
		}
		link := resp.Header.Get("X-Relay-Stream")
		if link == "" {
			return "", "", errors.New("relay returned no X-Relay-Stream header")
		}
		return link, "", nil

	case KindStreamer:
		rawURL := c.withSessionFor(base, fmt.Sprintf("%s/track/%s", base, url.PathEscape(trackID)))
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
		if err != nil {
			return "", "", err
		}
		req.Header.Set("Range", "bytes=0-4095")
		resp, err := c.apiHTTP.Do(req)
		if err != nil {
			c.markDown(base)
			return "", "", errors.New(netclient.SanitizeNetError(err))
		}
		defer resp.Body.Close()
		if resp.StatusCode == http.StatusUnauthorized {
			c.ClearSession()
			return "", "", ErrSessionRequired
		}
		if resp.StatusCode == http.StatusTooManyRequests {
			c.recordRateLimit(base, resp)
			return "", "", ErrRateLimited
		}
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return "", "", fmt.Errorf("streamer returned %d", resp.StatusCode)
		}
		head, _ := io.ReadAll(io.LimitReader(resp.Body, 128<<10))
		if bytes.HasPrefix(head, []byte("fLaC")) {
			return rawURL, "", nil
		}
		if direct := extractManifestURL(head); direct != "" {
			return direct, "", nil
		}
		return "", "", ErrTrackUnavailable

	default: // KindConductor
		q := "q=lossless"
		if failedRID != "" {
			q += "&failed=" + url.QueryEscape(failedRID)
		}
		playURL := c.withSessionFor(base, fmt.Sprintf("%s/v2/play/%s?%s", base, url.PathEscape(trackID), q))
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, playURL, nil)
		if err != nil {
			return "", "", err
		}
		req.Header.Set("Accept", "application/json")
		resp, err := c.apiHTTP.Do(req)
		if err != nil {
			c.markDown(base)
			return "", "", errors.New(netclient.SanitizeNetError(err))
		}
		defer resp.Body.Close()

		if resp.StatusCode == http.StatusUnauthorized {
			c.ClearSession()
			return "", "", ErrSessionRequired
		}
		if resp.StatusCode == http.StatusTooManyRequests {
			c.recordRateLimit(base, resp)
			return "", "", ErrRateLimited
		}
		if resp.StatusCode == http.StatusNotFound {
			return "", "", ErrTrackUnavailable
		}
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 128<<10))
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return "", "", fmt.Errorf("play request failed (%d)", resp.StatusCode)
		}
		var out struct {
			URL string `json:"url"`
			RID string `json:"rid"`
		}
		if err := json.Unmarshal(body, &out); err != nil {
			return "", "", err
		}
		if out.URL == "" {
			return "", "", ErrTrackUnavailable
		}
		resolved := resolveRelativeURL(base, out.URL)
		if resolved == "" {
			return "", "", errors.New("invalid stream URL from conductor")
		}
		return resolved, out.RID, nil
	}
}

func resolveRelativeURL(base, target string) string {
	b, err := url.Parse(strings.TrimRight(base, "/") + "/")
	if err != nil {
		return ""
	}
	t, err := url.Parse(target)
	if err != nil {
		return ""
	}
	return b.ResolveReference(t).String()
}

func extractManifestURL(raw []byte) string {
	var envelope struct {
		Manifest string   `json:"manifest"`
		URLs     []string `json:"urls"`
		Data     struct {
			Manifest string `json:"manifest"`
		} `json:"data"`
	}
	if json.Unmarshal(raw, &envelope) != nil {
		return ""
	}
	if len(envelope.URLs) > 0 && envelope.URLs[0] != "" {
		return envelope.URLs[0]
	}
	m := envelope.Manifest
	if m == "" {
		m = envelope.Data.Manifest
	}
	if m == "" {
		return ""
	}
	decoded, err := base64.StdEncoding.DecodeString(m)
	if err != nil {
		decoded = []byte(m)
	}
	var manifest struct {
		URLs []string `json:"urls"`
	}
	if json.Unmarshal(decoded, &manifest) == nil && len(manifest.URLs) > 0 {
		return manifest.URLs[0]
	}
	return ""
}

// ReportPlay notifies the conductor about node health asynchronously.
func (c *Client) ReportPlay(base, rid string, ok bool, ms int64, lossless bool) {
	if rid == "" {
		return
	}
	if base == "" {
		c.mu.RLock()
		base = c.serverURL
		c.mu.RUnlock()
	}
	payload, err := json.Marshal(map[string]any{
		"ok":       ok,
		"ms":       ms,
		"lossless": lossless,
	})
	if err != nil {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		reportURL := fmt.Sprintf("%s/v2/report/%s", base, url.PathEscape(rid))
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, reportURL, bytes.NewReader(payload))
		if err != nil {
			return
		}
		req.Header.Set("Content-Type", "text/plain")
		resp, err := c.apiHTTP.Do(req)
		if err == nil {
			resp.Body.Close()
		}
	}()
}

// NewTestClient creates a Client pointing directly at a test HTTP server with no disk persistence.
func NewTestClient(serverURL string) *Client {
	return &Client{
		apiHTTP:          &http.Client{Timeout: 5 * time.Second},
		streamHTTP:       &http.Client{},
		serverURL:        strings.TrimRight(serverURL, "/"),
		serverKind:       KindConductor,
		downUntil:        make(map[string]time.Time),
		rateLimitedUntil: make(map[string]time.Time),
		tracks:           make(map[string]model.Track),
		favorites:        make(map[string]bool),
	}
}
