// Package app wires KaSaW's MyGo window, reactive state, guestdb, ytm-go
// guest catalog, Monochrome FLAC priority client, HybridProvider, and molo.
package app

import (
	"bytes"
	"context"
	"errors"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/dlcuy22/molo"
	"github.com/dlcuy22/molo/provider"
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/netimage"

	"kasaw/assets"
	"kasaw/internal/artwork"
	"kasaw/internal/audio"
	"kasaw/internal/guestdb"
	lyr "kasaw/internal/lyrics"
	"kasaw/internal/model"
	"kasaw/internal/monochrome"
	"kasaw/internal/netclient"
	"kasaw/internal/spectrum"
	"kasaw/internal/trackcache"
	"kasaw/internal/ui/components"
	"kasaw/internal/ui/dock"
	uilyrics "kasaw/internal/ui/lyrics"
	"kasaw/internal/ui/queue"
	"kasaw/internal/ui/theme"
	"kasaw/internal/ytm"
)

type cachedArt struct {
	bmp     *ui.Bitmap
	ambient s.Color
}

type playerApp struct {
	win    *mygo.Window
	db     *guestdb.Store
	mono   *monochrome.Client
	ytm    *ytm.Client
	prov   *audio.HybridProvider
	cache  *trackcache.Store
	player molo.Player

	// Navigation & shell state.
	windowWidth   *ui.Signal[float32]
	sidebarWidth  *ui.Signal[float32]
	activeNav     *ui.Signal[string]
	playerOpen    *ui.Signal[bool]
	lyricsOpen    *ui.Signal[bool]
	queueOpen     *ui.Signal[bool]
	playerQueue   *ui.Signal[bool]
	translateOn      *ui.Signal[bool]
	shaderEnabled    *ui.Signal[bool]
	visualizerStyle  *ui.Signal[string]
	noLyricsBehavior *ui.Signal[string]
	effectsNotice    *ui.Signal[bool]

	// HomePage & collection sub-view state.
	homePage        *ui.Signal[model.Page]
	homeLoading     *ui.Signal[bool]
	bannerDismissed *ui.Signal[bool]
	homeScroll      *components.SmoothScrollState
	collectionOpen  *ui.Signal[bool]
	collectionTitle *ui.Signal[string]
	collectionSub   *ui.Signal[string]
	collectionImg   *ui.Signal[string]
	collectionList  *ui.Signal[[]model.Track]
	collectionLoad  *ui.Signal[bool]

	// Search & CommandPalette state.
	query          *ui.Signal[string]
	searchOpen     *ui.Signal[bool]
	searchLoading  *ui.Signal[bool]
	searchError    *ui.Signal[string]
	searchResults  *ui.Signal[[]model.Track]
	paletteOpen    *ui.Signal[bool]
	paletteMode    *ui.Signal[dock.PaletteMode]
	paletteQuery   *ui.Signal[string]
	paletteResults *ui.Signal[[]model.Track]

	// Queue & Up Next state.
	queueTracks    *ui.Signal[[]model.Track]
	queueLen       *ui.Signal[int]
	currentRef     *ui.Signal[string]
	upNextTracks   *ui.Signal[[]model.Track]
	autoMixEnabled *ui.Signal[bool]
	autoMixLoading *ui.Signal[bool]
	queueSelection *queue.Selection

	// Playback state.
	currentTrack *ui.Signal[model.Track]
	hasTrack     *ui.Signal[bool]
	isPlaying    *ui.Signal[bool]
	isBuffering  *ui.Signal[bool]
	playError    *ui.Signal[string]
	sourceLabel  *ui.Signal[string]
	posSec       *ui.Signal[float64]
	posMs        *ui.Signal[float64]
	durSec       *ui.Signal[float64]
	durMax       *ui.Memo[float64]
	shuffled     *ui.Signal[bool]
	repeatMode   *ui.Signal[molo.RepeatMode]
	isFavorite   *ui.Signal[bool]
	volume       *ui.Signal[float64]
	muted        *ui.Signal[bool]

	// Artwork & ambient backdrop state.
	coverBitmap     *ui.Signal[*ui.Bitmap]
	prevCoverBitmap *ui.Signal[*ui.Bitmap]
	ambientColor    *ui.Signal[s.Color]
	specMu          sync.Mutex
	specRunner      *spectrum.Runner
	specBands       atomic.Pointer[[]float32]
	specPlaying     atomic.Bool
	specPlayerOpen  atomic.Bool
	specEnabled     atomic.Bool

	// Lyrics & SwitchLyricsModal state.
	lyricsDoc       *ui.Signal[*lyr.Document]
	lyricsPreview   *ui.Signal[*lyr.Document]
	lyricsEmpty     *ui.Memo[bool]
	lyricsLoading   *ui.Signal[bool]
	switchOpen      *ui.Signal[bool]
	switchRows      *ui.Signal[[]uilyrics.ProviderRow]
	switchPreviewId *ui.Signal[string]

	// Monochrome settings & verification state.
	settingsOpen   *ui.Signal[bool]
	verifyNeeded   *ui.Signal[bool]
	serverInput    *ui.Signal[string]
	settingsStatus *ui.Signal[string]
	settingsBusy   *ui.Signal[bool]
	sessionActive  *ui.Signal[bool]
	challengeWV    *ui.Signal[*mygo.WebView]

	// Non-signal state.
	ctx          *ui.Context
	artHTTP      *http.Client
	artMu        sync.Mutex
	artCache     map[string]cachedArt
	artCancel    context.CancelFunc
	searchCancel context.CancelFunc
	lyricsCancel context.CancelFunc
	upNextCancel context.CancelFunc
	verifyCancel context.CancelFunc
	stopTick     func()
	stopEvents   chan struct{}
	hasWantRep   bool
	wantRepeat   molo.RepeatMode
	pendingRetry string
	lastRecorded string
	lastUpNext   string
	lastVol      float64
	homeLoaded   bool
}

// Run starts the KaSaW desktop application.
func Run() {
	theme.RegisterFonts()
	_, _ = audio.RegisterBundledEffects()
	netimage.SetClient(netclient.NewResilientHTTPClient(15 * time.Second))

	var appState *playerApp
	mygo.App.WhenReady(func() {
		var win *mygo.Window
		win = mygo.NewWindow(mygo.WindowOptions{
			Title:           "KaSaW",
			Width:           1280,
			Height:          720,
			MinWidth:        640,
			MinHeight:       480,
			BackgroundColor: "#131315",
			StateKey:        "main",
			Content: ui.View(func() {
				if appState == nil {
					var initErr error
					appState, initErr = newPlayerApp(win)
					if initErr != nil {
						log.Fatal(initErr)
					}
				}
				appState.view()
			}),
		})
		_ = win.SetIcon(assets.AppIconPNG)
		win.OnClosed(func() {
			if appState != nil {
				appState.Close()
			}
		})
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}

func newPlayerApp(win *mygo.Window) (*playerApp, error) {
	var db *guestdb.Store
	if cfgDir, err := os.UserConfigDir(); err == nil && cfgDir != "" {
		if st, derr := guestdb.Open(filepath.Join(cfgDir, "kasaw", "guest.db")); derr == nil {
			db = st
		}
	}

	var cache *trackcache.Store
	if cacheDir, err := trackcache.DefaultDir(); err == nil && cacheDir != "" {
		if c, cerr := trackcache.Open(filepath.Join(filepath.Dir(cacheDir), "kasaw", "tracks"), trackcache.DefaultMaxBytes); cerr == nil {
			cache = c
		}
	}

	monoClient := monochrome.NewClient()
	ytmClient := ytm.NewClient()
	prov := audio.NewHybridProvider(monoClient, ytmClient, cache, trackcache.NewStreamTracker(nil))

	pl, err := molo.New(
		molo.WithProviders(prov, provider.LocalAudio{}),
	)
	if err != nil {
		if db != nil {
			_ = db.Close()
		}
		return nil, err
	}
	return newPlayerAppWith(win, db, pl, monoClient, ytmClient, prov, cache), nil
}

func newPlayerAppWith(
	win *mygo.Window,
	db *guestdb.Store,
	pl molo.Player,
	monoClient *monochrome.Client,
	ytmClient *ytm.Client,
	prov *audio.HybridProvider,
	cache *trackcache.Store,
) *playerApp {
	durSec := ui.NewSignal(0.0)
	durMax := ui.NewMemo(func() float64 {
		d := durSec.Get()
		if d <= 0 {
			return 1
		}
		return d
	})
	lyricsDoc := ui.NewSignal[*lyr.Document](nil)
	lyricsPreview := ui.NewSignal[*lyr.Document](nil)
	lyricsEmpty := ui.NewMemo(func() bool {
		if p := lyricsPreview.Get(); p != nil {
			return len(p.Lines) == 0
		}
		d := lyricsDoc.Get()
		return d == nil || len(d.Lines) == 0
	})
	a := &playerApp{
		win:             win,
		db:              db,
		mono:            monoClient,
		ytm:             ytmClient,
		prov:            prov,
		cache:           cache,
		player:          pl,
		windowWidth:     ui.NewSignal(float32(1280)),
		sidebarWidth:    ui.NewSignal(dock.SidebarDefaultWidth),
		activeNav:       ui.NewSignal("home"),
		playerOpen:      ui.NewSignal(false),
		lyricsOpen:      ui.NewSignal(true),
		queueOpen:       ui.NewSignal(false),
		playerQueue:     ui.NewSignal(false),
		translateOn:      ui.NewSignal(false),
		shaderEnabled:    ui.NewSignal(true),
		visualizerStyle:  ui.NewSignal("minimal"),
		noLyricsBehavior: ui.NewSignal("center"),
		effectsNotice:    ui.NewSignal(false),
		homePage:        ui.NewSignalFunc(model.Page{}, func(a, b model.Page) bool { return false }),
		homeLoading:     ui.NewSignal(false),
		bannerDismissed: ui.NewSignal(false),
		homeScroll:      components.NewSmoothScrollState(),
		collectionOpen:  ui.NewSignal(false),
		collectionTitle: ui.NewSignal(""),
		collectionSub:   ui.NewSignal(""),
		collectionImg:   ui.NewSignal(""),
		collectionList:  ui.NewSignalFunc([]model.Track(nil), slices.Equal),
		collectionLoad:  ui.NewSignal(false),
		query:           ui.NewSignal(""),
		searchOpen:      ui.NewSignal(false),
		searchLoading:   ui.NewSignal(false),
		searchError:     ui.NewSignal(""),
		searchResults:   ui.NewSignalFunc([]model.Track(nil), slices.Equal),
		paletteOpen:     ui.NewSignal(false),
		paletteMode:     ui.NewSignal(dock.PaletteQueue),
		paletteQuery:    ui.NewSignal(""),
		paletteResults:  ui.NewSignalFunc([]model.Track(nil), slices.Equal),
		queueTracks:     ui.NewSignalFunc([]model.Track(nil), slices.Equal),
		queueLen:        ui.NewSignal(0),
		currentRef:      ui.NewSignal(""),
		upNextTracks:    ui.NewSignalFunc([]model.Track(nil), slices.Equal),
		autoMixEnabled:  ui.NewSignal(true),
		autoMixLoading:  ui.NewSignal(false),
		queueSelection:  queue.NewSelection(),
		currentTrack:    ui.NewSignal(model.Track{}),
		hasTrack:        ui.NewSignal(false),
		isPlaying:       ui.NewSignal(false),
		isBuffering:     ui.NewSignal(false),
		playError:       ui.NewSignal(""),
		sourceLabel:     ui.NewSignal(""),
		posSec:          ui.NewSignal(0.0),
		posMs:           ui.NewSignal(0.0),
		durSec:          durSec,
		durMax:          durMax,
		shuffled:        ui.NewSignal(pl.Shuffled()),
		repeatMode:      ui.NewSignal(pl.Snapshot().Repeat),
		isFavorite:      ui.NewSignal(false),
		volume:          ui.NewSignal(1.0),
		muted:           ui.NewSignal(false),
		coverBitmap:     ui.NewSignal[*ui.Bitmap](nil),
		prevCoverBitmap: ui.NewSignal[*ui.Bitmap](nil),
		ambientColor:    ui.NewSignal(theme.DefaultAmbientTint),
		lyricsDoc:       lyricsDoc,
		lyricsPreview:   lyricsPreview,
		lyricsEmpty:     lyricsEmpty,
		lyricsLoading:   ui.NewSignal(false),
		switchOpen:      ui.NewSignal(false),
		switchRows:      ui.NewSignalFunc([]uilyrics.ProviderRow(nil), func(a, b []uilyrics.ProviderRow) bool { return false }),
		switchPreviewId: ui.NewSignal(""),
		settingsOpen:    ui.NewSignal(false),
		verifyNeeded:    ui.NewSignal(false),
		serverInput:     ui.NewSignal(monoClient.ServerURL()),
		settingsStatus:  ui.NewSignal(""),
		settingsBusy:    ui.NewSignal(false),
		sessionActive:   ui.NewSignal(monoClient.HasValidSession()),
		challengeWV:     ui.NewSignal[*mygo.WebView](nil),
		artHTTP:         netclient.NewResilientHTTPClient(15 * time.Second),
		artCache:        make(map[string]cachedArt),
		stopTick:        func() {},
		lastVol:         1.0,
	}
	if prov != nil {
		prov.SetOnSourceResolved(func(_ string, q model.StreamQuality) {
			label := "YTM"
			if q.Source == model.SourceMonochrome {
				label = "FLAC"
			} else if q.Source == model.SourceLocal {
				label = "LOCAL"
			}
			if c := a.ctx; c != nil {
				c.Post(func() { a.sourceLabel.Set(label) })
			}
		})
	}
	a.specEnabled.Store(true)
	if tap := pl.Tap(); tap != nil {
		cfg := spectrum.DefaultConfig()
		cfg.Bars = 150
		cfg.Rate = 60
		if r, err := spectrum.New(tap, cfg); err == nil {
			a.specRunner = r
		}
	}
	return a
}

// SetVisualizerStyle updates visualizer layout ("minimal" | "full" | "off") and
// reconfigures the 60 Hz spectrum runner point count (150 minimal / 256 full).
func (a *playerApp) SetVisualizerStyle(style string) {
	switch style {
	case "full", "minimal", "off":
	default:
		style = "minimal"
	}
	a.visualizerStyle.Set(style)
	a.specEnabled.Store(style != "off")
	if style == "off" {
		a.specBands.Store(nil)
		return
	}
	tap := a.player.Tap()
	if tap == nil {
		return
	}
	bars := 150
	if style == "full" {
		bars = 256
	}
	cfg := spectrum.DefaultConfig()
	cfg.Bars = bars
	cfg.Rate = 60
	if r, err := spectrum.New(tap, cfg); err == nil {
		a.specMu.Lock()
		a.specRunner = r
		a.specMu.Unlock()
	}
}

func (a *playerApp) spectrumSnapshot() []float32 {
	if p := a.specBands.Load(); p != nil {
		return *p
	}
	return nil
}

func (a *playerApp) attach(c *ui.Context) {
	a.ctx = c
	a.stopEvents = make(chan struct{})
	events := a.player.Events()
	stopCh := a.stopEvents

	go func() {
		for {
			select {
			case <-stopCh:
				return
			case ev, ok := <-events:
				if !ok {
					return
				}
				c.Post(func() { a.handlePlayerEvent(ev) })
			}
		}
	}()

	go func() {
		ticker := time.NewTicker(time.Second / 60)
		defer ticker.Stop()
		for {
			select {
			case <-stopCh:
				return
			case <-ticker.C:
				if !a.specEnabled.Load() || !a.specPlayerOpen.Load() || !a.specPlaying.Load() {
					continue
				}
				a.specMu.Lock()
				r := a.specRunner
				var raw []float64
				if r != nil {
					raw = r.Frame()
				}
				a.specMu.Unlock()
				if len(raw) == 0 {
					continue
				}
				out := make([]float32, len(raw))
				for i, v := range raw {
					out[i] = float32(v)
				}
				a.specBands.Store(&out)
			}
		}
	}()

	var tick func()
	tick = func() {
		a.pollSnapshot()
		a.stopTick = c.After(250*time.Millisecond, tick)
	}
	a.stopTick = c.After(250*time.Millisecond, tick)

	if !a.homeLoaded && a.ytm != nil {
		a.homeLoaded = true
		a.RefreshHome(false)
	}

	ui.Watch(a.playerOpen.Get, func(open, _ bool) {
		a.specPlayerOpen.Store(open)
	})
	ui.Watch(a.isPlaying.Get, func(playing, _ bool) {
		a.specPlaying.Store(playing)
	})
	ui.Watch(a.settingsOpen.Get, func(open, _ bool) {
		if !open {
			a.stopChallenge()
		}
	})

	ui.OnCleanup(func() {
		a.stopTick()
		close(a.stopEvents)
		for _, fn := range []context.CancelFunc{a.searchCancel, a.artCancel, a.lyricsCancel, a.upNextCancel} {
			if fn != nil {
				fn()
			}
		}
		a.stopChallenge()
	})
}

// Close stops audio playback and closes the guest database.
func (a *playerApp) Close() {
	if a.player != nil {
		_ = a.player.Close()
	}
	if a.db != nil {
		_ = a.db.Close()
	}
}

func (a *playerApp) RefreshHome(force bool) {
	if a.ytm == nil {
		return
	}
	a.homeLoading.Set(true)
	a.bannerDismissed.Set(false)
	c := a.ctx
	go func() {
		var taste model.HomeTaste
		if a.db != nil {
			taste, _ = a.db.HomeTaste(time.Now())
		}
		ctx, cancel := context.WithTimeout(context.Background(), 18*time.Second)
		defer cancel()
		page, _ := a.ytm.HomePage(ctx, taste, force)
		for _, sh := range page.Shelves {
			for _, tr := range sh.Tracks {
				if a.prov != nil {
					a.prov.PutTrack(tr)
				}
			}
		}
		apply := func() {
			a.homeLoading.Set(false)
			a.homePage.Set(page)
		}
		if c != nil {
			c.Post(apply)
		} else {
			apply()
		}
	}()
}

func (a *playerApp) openAlbum(alb model.Album) {
	if a.ytm == nil || alb.ID == "" {
		return
	}
	a.collectionOpen.Set(true)
	a.collectionTitle.Set(alb.Name)
	a.collectionSub.Set(alb.Artist)
	a.collectionImg.Set(alb.ImageURL)
	a.collectionList.Set(nil)
	a.collectionLoad.Set(true)
	c := a.ctx
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		loaded, tracks, err := a.ytm.LoadAlbum(ctx, alb.ID)
		for _, tr := range tracks {
			if a.prov != nil {
				a.prov.PutTrack(tr)
			}
		}
		if c != nil {
			c.Post(func() {
				a.collectionLoad.Set(false)
				if err == nil {
					if loaded.Name != "" {
						a.collectionTitle.Set(loaded.Name)
					}
					if loaded.ImageURL != "" {
						a.collectionImg.Set(loaded.ImageURL)
					}
					a.collectionList.Set(tracks)
				}
			})
		}
	}()
}

func (a *playerApp) openPlaylist(pl model.Playlist) {
	if a.ytm == nil || pl.ID == "" {
		return
	}
	a.collectionOpen.Set(true)
	a.collectionTitle.Set(pl.Name)
	a.collectionSub.Set(pl.Subtitle)
	a.collectionImg.Set(pl.ImageURL)
	a.collectionList.Set(nil)
	a.collectionLoad.Set(true)
	c := a.ctx
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		_, tracks, err := a.ytm.LoadPlaylist(ctx, pl.ID)
		for _, tr := range tracks {
			if a.prov != nil {
				a.prov.PutTrack(tr)
			}
		}
		if c != nil {
			c.Post(func() {
				a.collectionLoad.Set(false)
				if err == nil {
					a.collectionList.Set(tracks)
				}
			})
		}
	}()
}

func (a *playerApp) handlePlayerEvent(ev molo.Event) {
	switch e := ev.(type) {
	case molo.StateChanged:
		a.isPlaying.Set(e.To == molo.Playing)
		if e.To == molo.Playing {
			a.isBuffering.Set(false)
			a.playError.Set("")
			a.recordPlayIfNew(a.currentTrack.Peek())
		}
		if e.To == molo.Stopped {
			a.isBuffering.Set(false)
		}
		a.pollSnapshot()

	case molo.TrackChanged:
		a.playError.Set("")
		a.syncTrackFromRef(e.Path)
		a.syncQueueFromPlayer()
		a.pollSnapshot()

	case molo.Seeked:
		sec := e.Position.Seconds()
		a.posSec.Set(sec)
		a.posMs.Set(float64(e.Position.Milliseconds()))

	case molo.RepeatChanged:
		if a.hasWantRep && e.Mode != a.wantRepeat {
			return
		}
		a.hasWantRep = false
		a.repeatMode.Set(e.Mode)

	case molo.TrackEnded:
		a.isPlaying.Set(false)
		a.isBuffering.Set(false)

	case molo.Failed:
		a.isPlaying.Set(false)
		a.isBuffering.Set(false)
		if errors.Is(e.Err, monochrome.ErrSessionRequired) {
			a.sessionActive.Set(false)
			a.pendingRetry = a.currentTrack.Peek().Ref
			a.playError.Set("Verification needed to stream from Monochrome.")
			a.openVerification()
			return
		}
		if e.Err != nil {
			a.playError.Set(netclient.SanitizeNetError(e.Err))
		}
	}
}

func (a *playerApp) recordPlayIfNew(tr model.Track) {
	if a.db == nil || tr.Ref == "" || tr.Ref == a.lastRecorded {
		return
	}
	a.lastRecorded = tr.Ref
	db := a.db
	go func() {
		_ = db.RecordPlay(tr, time.Now())
	}()
}

func (a *playerApp) pollSnapshot() {
	snap := a.player.Snapshot()
	a.isPlaying.Set(snap.State == molo.Playing)
	if snap.Path != "" {
		a.hasTrack.Set(true)
		if a.currentTrack.Peek().Ref != snap.Path {
			a.syncTrackFromRef(snap.Path)
		}
	}
	if snap.Duration > 0 {
		a.durSec.Set(snap.Duration.Seconds())
	} else if cur := a.currentTrack.Peek(); cur.BestDuration() > 0 {
		a.durSec.Set(cur.BestDuration().Seconds())
	}
	pos := snap.Position.Seconds()
	if snap.Duration > 0 && pos > snap.Duration.Seconds() {
		pos = snap.Duration.Seconds()
	}
	a.posSec.Set(pos)
	a.posMs.Set(pos * 1000.0)
}

func (a *playerApp) lookupTrack(ref string) (model.Track, bool) {
	if a.prov != nil {
		if tr, ok := a.prov.TrackByRef(ref); ok {
			return tr, true
		}
	}
	if a.ytm != nil {
		if tr, ok := a.ytm.TrackByRef(ref); ok {
			return tr, true
		}
	}
	if a.mono != nil {
		if tr, ok := a.mono.TrackByRef(ref); ok {
			return tr, true
		}
	}
	return model.Track{}, false
}

func (a *playerApp) trackIsLiked(tr model.Track) bool {
	if a.db != nil && a.db.IsLiked(tr.Ref) {
		return true
	}
	return a.mono != nil && a.mono.IsFavorite(tr.ID)
}

func (a *playerApp) syncTrackFromRef(ref string) {
	a.currentRef.Set(ref)
	if ref == "" {
		a.hasTrack.Set(false)
		a.currentTrack.Set(model.Track{})
		a.coverBitmap.Set(nil)
		a.ambientColor.Set(theme.DefaultAmbientTint)
		a.sourceLabel.Set("")
		a.lyricsDoc.Set(nil)
		return
	}
	a.hasTrack.Set(true)
	var tr model.Track
	if found, ok := a.lookupTrack(ref); ok {
		tr = found
	} else if local, coverBytes, err := audio.ReadLocalTrackTags(ref); err == nil {
		tr = local
		if a.prov != nil {
			a.prov.PutTrack(tr)
		}
		if len(coverBytes) > 0 {
			a.applyCoverBytes(ref, coverBytes)
		}
	} else {
		tr = model.Track{ID: ref, Ref: ref, Title: ref}
	}

	a.currentTrack.Set(tr)
	a.isFavorite.Set(a.trackIsLiked(tr))
	if d := tr.BestDuration(); d > 0 {
		a.durSec.Set(d.Seconds())
	}
	a.loadArtworkFor(tr)
	a.loadLyricsFor(tr)
	a.loadUpNextFor(tr)
}

func (a *playerApp) loadLyricsFor(tr model.Track) {
	if a.lyricsCancel != nil {
		a.lyricsCancel()
		a.lyricsCancel = nil
	}
	a.lyricsDoc.Set(nil)
	a.lyricsPreview.Set(nil)
	a.switchRows.Set(nil)
	if tr.Title == "" || a.ctx == nil {
		return
	}
	a.lyricsLoading.Set(true)
	ctx, cancel := context.WithTimeout(context.Background(), lyr.ChainBudget+2*time.Second)
	a.lyricsCancel = cancel
	c := a.ctx
	ref := tr.Ref
	var videoID string
	if scheme, id, ok := model.ParseRef(tr.Ref); ok && scheme == "ytm" {
		videoID = id
	}
	meta := lyr.TrackMeta{
		VideoID:     videoID,
		Title:       tr.Title,
		Artist:      tr.Artist,
		Album:       tr.Album,
		DurationSec: int(tr.BestDuration().Seconds()),
	}
	client := a.artHTTP
	go func() {
		raw, winner, results, err := lyr.FetchOrderDetailed(ctx, client, meta, lyr.ChainProviders, nil, nil)
		if ctx.Err() != nil {
			return
		}
		var doc *lyr.Document
		if err == nil && raw != "" {
			if parsed, perr := lyr.ParseDocument(raw); perr == nil && len(parsed.Lines) > 0 {
				doc = parsed
			}
		}
		rows := buildSwitchRows(results, winner)
		c.Post(func() {
			if a.currentRef.Peek() != ref {
				return
			}
			a.lyricsLoading.Set(false)
			a.lyricsDoc.Set(doc)
			a.switchRows.Set(rows)
		})
	}()
}

func buildSwitchRows(results []lyr.ProviderResult, winner string) []uilyrics.ProviderRow {
	if len(results) == 0 {
		return nil
	}
	rows := make([]uilyrics.ProviderRow, 0, len(results))
	for _, r := range results {
		row := uilyrics.ProviderRow{
			Provider: r.Provider,
			Name:     r.Provider,
			Status:   "empty",
			Active:   r.Provider == winner && winner != "",
		}
		if r.Err != nil {
			if !errors.Is(r.Err, lyr.ErrNoLyrics) {
				row.Status = "error"
			}
		} else if r.Raw != "" {
			if doc, err := lyr.ParseDocument(r.Raw); err == nil && len(doc.Lines) > 0 {
				row.Status = "found"
				row.Doc = doc
				row.LineSynced = doc.Synced
				for _, ln := range doc.Lines {
					if len(ln.Words) > 0 {
						row.WordSynced = true
						break
					}
				}
			}
		}
		rows = append(rows, row)
	}
	return rows
}

func (a *playerApp) loadUpNextFor(tr model.Track) {
	if a.ytm == nil || !a.autoMixEnabled.Peek() || a.ctx == nil {
		return
	}
	scheme, id, ok := model.ParseRef(tr.Ref)
	if !ok || scheme != "ytm" || tr.Ref == a.lastUpNext {
		return
	}
	a.lastUpNext = tr.Ref
	if a.upNextCancel != nil {
		a.upNextCancel()
	}
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	a.upNextCancel = cancel
	a.autoMixLoading.Set(true)
	c := a.ctx
	go func() {
		tracks, _, err := a.ytm.UpNext(ctx, id, "")
		if ctx.Err() != nil {
			return
		}
		for _, t := range tracks {
			if a.prov != nil {
				a.prov.PutTrack(t)
			}
		}
		c.Post(func() {
			a.autoMixLoading.Set(false)
			if err == nil && len(tracks) > 0 {
				a.upNextTracks.Set(tracks)
			}
		})
	}()
}

func (a *playerApp) syncQueueFromPlayer() {
	refs := a.player.Queue()
	tracks := make([]model.Track, 0, len(refs))
	for _, ref := range refs {
		if tr, ok := a.lookupTrack(ref); ok {
			tracks = append(tracks, tr)
		} else {
			tracks = append(tracks, model.Track{ID: ref, Ref: ref, Title: ref})
		}
	}
	a.queueTracks.Set(tracks)
	a.queueLen.Set(len(tracks))
}

func (a *playerApp) loadArtworkFor(tr model.Track) {
	if a.artCancel != nil {
		a.artCancel()
		a.artCancel = nil
	}
	artURL := tr.BestImage()
	if artURL == "" {
		return
	}
	a.artMu.Lock()
	cached, ok := a.artCache[artURL]
	a.artMu.Unlock()
	if ok {
		a.prevCoverBitmap.Set(a.coverBitmap.Peek())
		a.coverBitmap.Set(cached.bmp)
		a.ambientColor.Set(cached.ambient)
		return
	}
	if a.ctx == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	a.artCancel = cancel
	ref := tr.Ref
	c := a.ctx
	go func() {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, artURL, nil)
		if err != nil {
			return
		}
		resp, err := a.artHTTP.Do(req)
		if err != nil {
			return
		}
		defer resp.Body.Close()
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return
		}
		raw, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
		if err != nil {
			return
		}
		img, _, err := image.Decode(bytes.NewReader(raw))
		if err != nil {
			return
		}
		var bgImg image.Image = img
		if bd, berr := artwork.Backdrop(img); berr == nil && bd != nil {
			bgImg = bd
		}
		bmp := ui.NewBitmap(bgImg)
		amb := theme.SampleAmbientColor(img)
		a.artMu.Lock()
		if len(a.artCache) > 32 {
			clear(a.artCache)
		}
		a.artCache[artURL] = cachedArt{bmp: bmp, ambient: amb}
		a.artMu.Unlock()
		c.Post(func() {
			if a.currentRef.Peek() == ref {
				a.prevCoverBitmap.Set(a.coverBitmap.Peek())
				a.coverBitmap.Set(bmp)
				a.ambientColor.Set(amb)
			}
		})
	}()
}

func (a *playerApp) applyCoverBytes(ref string, raw []byte) {
	img, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return
	}
	if a.currentRef.Peek() == ref {
		var bgImg image.Image = img
		if bd, berr := artwork.Backdrop(img); berr == nil && bd != nil {
			bgImg = bd
		}
		a.prevCoverBitmap.Set(a.coverBitmap.Peek())
		a.coverBitmap.Set(ui.NewBitmap(bgImg))
		a.ambientColor.Set(theme.SampleAmbientColor(img))
	}
}

func (a *playerApp) SubmitSearch() {
	q := strings.TrimSpace(a.query.Peek())
	if q == "" {
		a.searchOpen.Set(false)
		return
	}
	if info, err := os.Stat(q); err == nil && !info.IsDir() {
		a.searchOpen.Set(false)
		a.playLocalPath(q)
		return
	}
	if a.searchCancel != nil {
		a.searchCancel()
	}
	a.searchOpen.Set(true)
	a.searchLoading.Set(true)
	a.searchError.Set("")
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	a.searchCancel = cancel
	c := a.ctx
	go func() {
		var (
			tracks []model.Track
			err    error
		)
		if a.ytm != nil {
			tracks, err = a.ytm.SearchTracks(ctx, q)
		}
		if (a.ytm == nil || err != nil) && a.mono != nil {
			tracks, err = a.mono.SearchTracks(ctx, q)
		}
		if ctx.Err() != nil {
			return
		}
		for _, tr := range tracks {
			if a.prov != nil {
				a.prov.PutTrack(tr)
			}
		}
		apply := func() {
			a.searchLoading.Set(false)
			if err != nil {
				if errors.Is(err, monochrome.ErrSessionRequired) {
					a.sessionActive.Set(false)
					a.searchError.Set("Monochrome verification required before searching.")
					a.openVerification()
					return
				}
				a.searchError.Set(err.Error())
				return
			}
			a.searchResults.Set(tracks)
		}
		if c != nil {
			c.Post(apply)
		} else {
			apply()
		}
	}()
}

func (a *playerApp) SearchPaletteYTM(q string) {
	if a.ytm == nil || strings.TrimSpace(q) == "" {
		return
	}
	c := a.ctx
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
		defer cancel()
		tracks, err := a.ytm.SearchTracks(ctx, q)
		if err != nil {
			return
		}
		for _, tr := range tracks {
			if a.prov != nil {
				a.prov.PutTrack(tr)
			}
		}
		if c != nil {
			c.Post(func() { a.paletteResults.Set(tracks) })
		}
	}()
}

func (a *playerApp) playLocalPath(path string) {
	tr, cover, err := audio.ReadLocalTrackTags(path)
	if err != nil {
		tr = model.Track{ID: path, Ref: path, Title: path}
	}
	if a.prov != nil {
		a.prov.PutTrack(tr)
	}
	a.currentTrack.Set(tr)
	a.currentRef.Set(path)
	a.hasTrack.Set(true)
	a.isFavorite.Set(a.trackIsLiked(tr))
	a.sourceLabel.Set("LOCAL")
	if len(cover) > 0 {
		a.applyCoverBytes(path, cover)
	}
	a.playError.Set("")
	a.isBuffering.Set(true)
	_ = a.player.Play(path)
	a.syncQueueFromPlayer()
}

func (a *playerApp) PlayTracks(tracks []model.Track, startIdx int) {
	if len(tracks) == 0 || startIdx < 0 || startIdx >= len(tracks) {
		return
	}
	for _, tr := range tracks {
		if a.prov != nil {
			a.prov.PutTrack(tr)
		}
	}
	picked := tracks[startIdx]
	refs := make([]string, 0, len(tracks))
	refs = append(refs, picked.Ref)
	for i, tr := range tracks {
		if i != startIdx {
			refs = append(refs, tr.Ref)
		}
	}
	a.searchOpen.Set(false)
	a.playError.Set("")
	a.sourceLabel.Set("")
	a.isBuffering.Set(true)
	a.posSec.Set(0)
	a.posMs.Set(0)
	a.syncTrackFromRef(picked.Ref)
	if err := a.player.PlayQueue(refs); err != nil {
		a.isBuffering.Set(false)
		a.playError.Set(err.Error())
		return
	}
	a.syncQueueFromPlayer()
}

func (a *playerApp) PlaySearchTrack(index int) {
	a.PlayTracks(a.searchResults.Peek(), index)
}

func (a *playerApp) InsertNext(tracks []model.Track) {
	if len(tracks) == 0 {
		return
	}
	refs := make([]string, 0, len(tracks))
	for _, tr := range tracks {
		if a.prov != nil {
			a.prov.PutTrack(tr)
		}
		refs = append(refs, tr.Ref)
	}
	idx := 0
	for i, tr := range a.queueTracks.Peek() {
		if tr.Ref == a.currentRef.Peek() {
			idx = i + 1
			break
		}
	}
	_ = a.player.InsertQueue(idx, refs)
	a.syncQueueFromPlayer()
}

func (a *playerApp) AppendQueue(tracks []model.Track) {
	if len(tracks) == 0 {
		return
	}
	refs := make([]string, 0, len(tracks))
	for _, tr := range tracks {
		if a.prov != nil {
			a.prov.PutTrack(tr)
		}
		refs = append(refs, tr.Ref)
	}
	_ = a.player.InsertQueue(len(a.queueTracks.Peek()), refs)
	a.syncQueueFromPlayer()
}

func (a *playerApp) PlayQueueIndex(index int) {
	a.playError.Set("")
	a.sourceLabel.Set("")
	a.isBuffering.Set(true)
	if err := a.player.PlayIndex(index); err != nil {
		a.isBuffering.Set(false)
		a.playError.Set(err.Error())
	}
}

func (a *playerApp) MoveQueue(from, to int) {
	if err := a.player.MoveQueue(from, to); err == nil {
		a.syncQueueFromPlayer()
	}
}

func (a *playerApp) MoveQueueGroup(indices []int, to int) {
	if len(indices) == 0 {
		return
	}
	if err := a.player.MoveQueueIndices(indices, to); err == nil {
		a.syncQueueFromPlayer()
	}
}

func (a *playerApp) RemoveQueueRefs(refs []string) {
	set := make(map[string]bool, len(refs))
	for _, r := range refs {
		set[r] = true
	}
	var idxs []int
	for i, tr := range a.queueTracks.Peek() {
		if set[tr.Ref] {
			idxs = append(idxs, i)
		}
	}
	sort.Ints(idxs)
	if len(idxs) > 0 && a.player.RemoveQueueIndices(idxs) == nil {
		a.syncQueueFromPlayer()
	}
}

func (a *playerApp) ClearQueue() {
	_ = a.player.ClearQueue()
	a.syncQueueFromPlayer()
	a.hasTrack.Set(false)
	a.isPlaying.Set(false)
	a.currentRef.Set("")
	a.currentTrack.Set(model.Track{})
}

func (a *playerApp) PlayUpNext(idx int) {
	list := a.upNextTracks.Peek()
	if idx < 0 || idx >= len(list) {
		return
	}
	tr := list[idx]
	next := append(append([]model.Track(nil), list[:idx]...), list[idx+1:]...)
	a.upNextTracks.Set(next)
	a.PlayTracks([]model.Track{tr}, 0)
}

func (a *playerApp) TogglePlayPause() {
	if !a.hasTrack.Peek() {
		return
	}
	snap := a.player.Snapshot()
	switch snap.State {
	case molo.Playing:
		_ = a.player.Pause()
		a.isPlaying.Set(false)
	case molo.Paused:
		_ = a.player.Resume()
		a.isPlaying.Set(true)
	default:
		if ref := a.currentTrack.Peek().Ref; ref != "" {
			a.playError.Set("")
			a.isBuffering.Set(true)
			_ = a.player.Play(ref)
		}
	}
}

func (a *playerApp) NextTrack() {
	if len(a.queueTracks.Peek()) == 0 {
		return
	}
	a.playError.Set("")
	a.isBuffering.Set(true)
	_ = a.player.Next()
}

func (a *playerApp) PrevTrack() {
	if len(a.queueTracks.Peek()) == 0 {
		return
	}
	a.playError.Set("")
	a.isBuffering.Set(true)
	_ = a.player.Prev()
}

func (a *playerApp) ToggleShuffle() {
	if len(a.queueTracks.Peek()) == 0 {
		return
	}
	next := !a.shuffled.Peek()
	if err := a.player.SetShuffle(next); err == nil {
		a.shuffled.Set(next)
		a.syncQueueFromPlayer()
	}
}

func (a *playerApp) CycleRepeat() {
	if len(a.queueTracks.Peek()) == 0 {
		return
	}
	var next molo.RepeatMode
	switch a.repeatMode.Peek() {
	case molo.RepeatOff:
		next = molo.RepeatAll
	case molo.RepeatAll:
		next = molo.RepeatOne
	default:
		next = molo.RepeatOff
	}
	a.wantRepeat = next
	a.hasWantRep = true
	a.repeatMode.Set(next)
	if err := a.player.SetRepeat(next); err != nil {
		a.hasWantRep = false
	}
}

func (a *playerApp) ToggleFavorite() {
	tr := a.currentTrack.Peek()
	if tr.ID == "" {
		return
	}
	liked := false
	if a.db != nil {
		if l, err := a.db.ToggleLike(tr); err == nil {
			liked = l
		}
	} else if a.mono != nil {
		liked = a.mono.ToggleFavorite(tr.ID)
	}
	a.isFavorite.Set(liked)
}

func (a *playerApp) SetVolume(v float64) {
	if v < 0 {
		v = 0
	} else if v > 1 {
		v = 1
	}
	if v > 0 {
		a.lastVol = v
		a.muted.Set(false)
	}
	a.player.SetVolume(v)
}

func (a *playerApp) ToggleMute() {
	if a.muted.Peek() {
		a.muted.Set(false)
		vol := a.lastVol
		if vol <= 0 {
			vol = 0.7
		}
		a.volume.Set(vol)
		a.player.SetVolume(vol)
		return
	}
	a.lastVol = a.volume.Peek()
	a.muted.Set(true)
	a.player.SetVolume(0)
}

func (a *playerApp) SeekTo(seconds float64) {
	if !a.hasTrack.Peek() {
		return
	}
	dur := a.durSec.Peek()
	if dur <= 0 {
		return
	}
	clamped := max(0, min(seconds, dur))
	a.posSec.Set(clamped)
	a.posMs.Set(clamped * 1000.0)
	_ = a.player.Seek(time.Duration(clamped * float64(time.Second)))
}

func (a *playerApp) openVerification() {
	a.verifyNeeded.Set(true)
	a.settingsOpen.Set(true)
	a.startChallengeWebView()
}

func (a *playerApp) startChallengeWebView() {
	if a.win == nil || a.challengeWV.Peek() != nil {
		return
	}
	wv, err := a.win.NewWebView(mygo.WebViewOptions{
		URL:             monochrome.ChallengeURL,
		BackgroundColor: "#1d1d20",
	})
	if err != nil {
		a.settingsStatus.Set("Could not open verification view: " + err.Error())
		return
	}
	a.challengeWV.Set(wv)
	a.settingsStatus.Set("Complete the check below to unlock Monochrome FLAC priority.")

	ctx, cancel := context.WithCancel(context.Background())
	a.verifyCancel = cancel
	c := a.ctx
	go func() {
		ticker := time.NewTicker(450 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				tok, err := mygo.EvalAs[string](wv.Page(), `(function(){var f=document.getElementsByName('cf-turnstile-response')[0];return f?String(f.value||''):'';})()`)
				if err != nil || strings.TrimSpace(tok) == "" {
					continue
				}
				exCtx, exCancel := context.WithTimeout(ctx, 15*time.Second)
				err = a.mono.ExchangeTurnstileToken(exCtx, strings.TrimSpace(tok))
				exCancel()
				if c != nil {
					c.Post(func() {
						if err != nil {
							a.settingsStatus.Set("Verification failed: " + err.Error())
							return
						}
						a.sessionActive.Set(true)
						a.verifyNeeded.Set(false)
						a.settingsStatus.Set("Verified. Monochrome FLAC priority unlocked.")
						a.settingsOpen.Set(false)
						a.stopChallenge()
						if retry := a.pendingRetry; retry != "" {
							a.pendingRetry = ""
							a.playError.Set("")
							a.isBuffering.Set(true)
							_ = a.player.Play(retry)
						}
					})
				}
				return
			}
		}
	}()
}

func (a *playerApp) stopChallenge() {
	if a.verifyCancel != nil {
		a.verifyCancel()
		a.verifyCancel = nil
	}
	if wv := a.challengeWV.Peek(); wv != nil {
		a.challengeWV.Set(nil)
		wv.Destroy()
	}
}

func (a *playerApp) SaveServerURL() {
	raw := strings.TrimSpace(a.serverInput.Peek())
	a.settingsBusy.Set(true)
	a.settingsStatus.Set("Checking server...")
	c := a.ctx
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
		defer cancel()
		err := a.mono.SetServer(ctx, raw)
		apply := func() {
			a.settingsBusy.Set(false)
			if err != nil {
				a.settingsStatus.Set(err.Error())
				return
			}
			a.serverInput.Set(a.mono.ServerURL())
			a.sessionActive.Set(a.mono.HasValidSession())
			a.settingsStatus.Set("Server updated.")
		}
		if c != nil {
			c.Post(apply)
		} else {
			apply()
		}
	}()
}
