// Package player implements molow's AlbumPlayer full-screen sheet, Kage
// simplex-noise ambient backdrop shader, Spectrum visualizer, and tools pill.
package player

import (
	"strconv"
	"time"

	"github.com/dlcuy22/molo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/shader"

	"kasaw/internal/model"
	"kasaw/internal/ui/components"
	"kasaw/internal/ui/theme"
)

// State provides reactive state and slots for AlbumPlayer.
type State struct {
	Open             *ui.Signal[bool]
	Track            *ui.Signal[model.Track]
	HasTrack         *ui.Signal[bool]
	IsPlaying        *ui.Signal[bool]
	IsBuffering      *ui.Signal[bool]
	IsFavorite       *ui.Signal[bool]
	Shuffled         *ui.Signal[bool]
	RepeatMode       *ui.Signal[molo.RepeatMode]
	SourceLabel      *ui.Signal[string]
	PlayError        *ui.Signal[string]
	PosSec           *ui.Signal[float64]
	DurSec           *ui.Signal[float64]
	DurMax           func() float64
	CoverBitmap      *ui.Signal[*ui.Bitmap]
	PrevCoverBitmap  *ui.Signal[*ui.Bitmap]
	AmbientColor     *ui.Signal[s.Color]
	LyricsOpen       *ui.Signal[bool]
	QueueOpen        *ui.Signal[bool]
	TranslateEnabled *ui.Signal[bool]
	ShaderEnabled    *ui.Signal[bool]
	VisualizerStyle  *ui.Signal[string] // "minimal" (default) | "full" | "off"
	NoLyricsBehavior *ui.Signal[string] // "stay" | "center" (KaSaW default "center")
	LyricsEmpty      *ui.Memo[bool]
	LyricsLoading    *ui.Signal[bool]
	SpectrumBands    func() []float32
	LyricsSlot       func()
	QueueSlot        func()

	OnClose        func()
	OnTogglePlay   func()
	OnNext         func()
	OnPrev         func()
	OnShuffle      func()
	OnRepeat       func()
	OnFavorite     func()
	OnSeek         func(seconds float64)
	OnToggleLyrics func()
	OnToggleQueue  func()
	OnToggleTrans  func()
	OnSwitchLyrics func()
	OnOpenEffects  func()
	OnOpenSettings func()
}

type stageLayoutMode struct {
	Center     bool
	Queue      bool
	ShowLyrics bool
}

// View renders molow's full-screen AlbumPlayer sheet with Kage ambient backdrop,
// animated center/split stage layout, SeekBar, transport controls, 60Hz Spectrum,
// Lyrics, Queue drawer slot, and bottom-right AlbumPlayerTools pill.
func View(st *State) {
	sh, _ := CompileBackdropShader()
	startTime := time.Now()
	ctx := ui.Current()

	var lastBmp *ui.Bitmap
	var fadeStart time.Time
	blend := float32(1.0)

	// Match molow app.css .album-sheet: slide up from translateY(100%) over 320ms
	// on open, and back down over 420ms on close with cubic-bezier(0.4, 0, 0.2, 1).
	sheetEnterAnim := ui.Animation{Duration: theme.DurSheetIn, Ease: theme.EaseSheet}
	sheetExitAnim := ui.Animation{Duration: theme.DurSheetOut, Ease: theme.EaseSheet}
	initialOpen := st.Open != nil && st.Open.Peek()
	sheetRendered := ui.NewSignal(initialOpen)
	initialY := float32(100)
	if initialOpen {
		initialY = 0
	}
	sheetY := ui.NewAnimated(initialY, sheetEnterAnim)
	var cancelSheetExit func()
	if st.Open != nil {
		prevOpen := initialOpen
		ui.Watch(st.Open.Get, func(open, _ bool) {
			if open == prevOpen {
				return
			}
			prevOpen = open
			if cancelSheetExit != nil {
				cancelSheetExit()
				cancelSheetExit = nil
			}
			if open {
				if !sheetRendered.Peek() {
					sheetY.Jump(100)
				}
				sheetRendered.Set(true)
				sheetY.Animate(0, sheetEnterAnim)
				return
			}
			if ctx != nil && ctx.Preferences().ReduceMotion {
				sheetY.Jump(100)
				sheetRendered.Set(false)
				return
			}
			sheetY.Animate(100, sheetExitAnim)
			if ctx != nil {
				cancelSheetExit = ctx.After(theme.DurSheetOut, func() {
					if !st.Open.Peek() {
						sheetRendered.Set(false)
					}
				})
			} else {
				sheetRendered.Set(false)
			}
		})
	}

	clampF := func(v, lo, hi float32) float32 {
		if v < lo {
			return lo
		}
		if v > hi {
			return hi
		}
		return v
	}
	winSizeFn := func() ui.Size {
		if ctx == nil {
			return ui.Size{Width: 1280, Height: 720}
		}
		sz := ctx.Size().Get()
		if sz.Width <= 0 {
			sz.Width = 1280
		}
		if sz.Height <= 0 {
			sz.Height = 720
		}
		return sz
	}
	queueWidthFn := func() float32 {
		sz := ui.Untrack(winSizeFn)
		return clampF(sz.Width*0.21, 256, 310)
	}

	// Keep the AlbumPlayerQueue mounted through its 120ms exit slide (molow AlbumPlayerQueue.svelte).
	const queueSlideMs = 120
	queueWidth := queueWidthFn()
	queueInAnim := ui.Animation{Duration: theme.DurFast, Ease: theme.EaseQueueIn}
	queueOutAnim := ui.Animation{Duration: theme.DurFast, Ease: theme.EaseQueueOut}
	initialQueueOpen := st.QueueOpen != nil && st.QueueOpen.Peek()
	queueRendered := ui.NewSignal(initialQueueOpen)
	initialQueueX := queueWidth
	if initialQueueOpen {
		initialQueueX = 0
	}
	queueSlide := ui.NewAnimated(initialQueueX, queueInAnim)
	var cancelQueueExit func()
	if st.QueueOpen != nil {
		prevQueue := initialQueueOpen
		ui.Watch(st.QueueOpen.Get, func(open, _ bool) {
			if open == prevQueue {
				return
			}
			prevQueue = open
			if cancelQueueExit != nil {
				cancelQueueExit()
				cancelQueueExit = nil
			}
			qw := queueWidthFn()
			if open {
				if !queueRendered.Peek() {
					queueSlide.Jump(qw)
				}
				queueRendered.Set(true)
				queueSlide.Animate(0, queueInAnim)
			} else if ctx != nil && ctx.Preferences().ReduceMotion {
				queueSlide.Jump(qw)
				queueRendered.Set(false)
			} else if ctx != nil {
				queueSlide.Animate(qw, queueOutAnim)
				cancelQueueExit = ctx.After(queueSlideMs*time.Millisecond, func() {
					if !st.QueueOpen.Peek() {
						queueRendered.Set(false)
					}
				})
			} else {
				queueRendered.Set(false)
			}
		})
	}

	// Hold the loading state long enough (SPINNER_MIN_MS=480 + SPINNER_FADE_MS=300)
	// for the stage to park on the left and spinner to fade before moving to center
	// (matching molow AlbumPlayer.svelte lines 500-543).
	const spinnerMinMs = 480 * time.Millisecond
	const spinnerFadeMs = 300 * time.Millisecond
	spinnerHolding := ui.NewSignal(false)
	spinnerLeaving := ui.NewSignal(false)
	spinnerMounted := st.LyricsLoading != nil && st.LyricsLoading.Peek()
	var spinnerStartedAt time.Time
	if spinnerMounted {
		spinnerStartedAt = time.Now()
	}
	var cancelSpinnerHold func()
	var cancelSpinnerFade func()
	stopSpinnerTimers := func() {
		if cancelSpinnerHold != nil {
			cancelSpinnerHold()
			cancelSpinnerHold = nil
		}
		if cancelSpinnerFade != nil {
			cancelSpinnerFade()
			cancelSpinnerFade = nil
		}
	}
	if st.LyricsLoading != nil {
		prevLoad := spinnerMounted
		ui.Watch(st.LyricsLoading.Get, func(loading, _ bool) {
			if loading == prevLoad {
				return
			}
			prevLoad = loading
			stopSpinnerTimers()
			if loading {
				if !spinnerMounted {
					spinnerStartedAt = time.Now()
				}
				spinnerMounted = true
				spinnerHolding.Set(false)
				spinnerLeaving.Set(false)
				return
			}
			if !spinnerMounted {
				return
			}
			if ctx == nil || ctx.Preferences().ReduceMotion {
				spinnerHolding.Set(false)
				spinnerLeaving.Set(false)
				spinnerMounted = false
				return
			}
			elapsed := time.Since(spinnerStartedAt)
			hold := spinnerMinMs - elapsed
			startFade := func() {
				spinnerHolding.Set(false)
				spinnerLeaving.Set(true)
				cancelSpinnerFade = ctx.After(spinnerFadeMs, func() {
					spinnerLeaving.Set(false)
					spinnerMounted = false
				})
			}
			if hold > 0 {
				spinnerHolding.Set(true)
				cancelSpinnerHold = ctx.After(hold, startFade)
				return
			}
			startFade()
		})
	}

	showSpinner := func() bool {
		return (st.LyricsLoading != nil && st.LyricsLoading.Get()) ||
			spinnerHolding.Get() ||
			spinnerLeaving.Get()
	}

	centerPlayer := func() bool {
		if st.LyricsOpen == nil || !st.LyricsOpen.Get() {
			return true
		}
		if st.NoLyricsBehavior != nil && st.NoLyricsBehavior.Get() == "center" {
			empty := st.LyricsEmpty != nil && st.LyricsEmpty.Get()
			if !showSpinner() && empty {
				return true
			}
		}
		return false
	}

	// Stage X and minimal visualizer X glide smoothly over 420ms cubic-bezier(0.22, 1, 0.36, 1)
	// using normalized progress from old layout mode to new layout mode, so mid-flight
	// window resizes also stay proportional (matching molow .player-stage).
	readMode := func() stageLayoutMode {
		center := centerPlayer()
		return stageLayoutMode{
			Center:     center,
			Queue:      st.QueueOpen != nil && st.QueueOpen.Get(),
			ShowLyrics: !center && st.LyricsSlot != nil,
		}
	}
	stagePosX := func(m stageLayoutMode, sz ui.Size) float32 {
		sw := clampF(min(sz.Width*0.282, sz.Height*0.50), 240, 520)
		qw := clampF(sz.Width*0.21, 256, 310)
		if m.Center {
			if m.Queue {
				return (sz.Width-qw)/2 - sw/2
			}
			return sz.Width/2 - sw/2
		}
		if m.Queue && m.ShowLyrics {
			return sz.Width*0.22 - sw/2
		}
		return sz.Width*0.25 - sw/2
	}
	specPosX := func(m stageLayoutMode, sz ui.Size) float32 {
		if !m.Center {
			return 0
		}
		stripW := max(float32(120), sz.Width*0.5-24)
		qw := clampF(sz.Width*0.21, 256, 310)
		if m.Queue {
			return sz.Width*0.5 - stripW*0.5 - qw/2
		}
		return sz.Width*0.5 - stripW*0.5
	}

	stageAnim := ui.Animation{Duration: theme.DurStage, Ease: theme.EaseStage}
	initialMode := ui.Untrack(readMode)
	prevWatchedMode := initialMode
	fromMode := initialMode
	toMode := initialMode
	stageT := ui.NewAnimated(float32(1), stageAnim)
	ui.Watch(readMode, func(next, _ stageLayoutMode) {
		if next == prevWatchedMode {
			return
		}
		fromMode = prevWatchedMode
		toMode = next
		prevWatchedMode = next
		if ctx != nil && ctx.Preferences().ReduceMotion {
			stageT.Jump(1)
			return
		}
		stageT.Jump(0)
		stageT.Animate(1, stageAnim)
	})

	// Keep .lyrics-pane mounted during its 300ms opacity fade and 120ms queue padding slide.
	const lyricsFadeMs = 300 * time.Millisecond
	lyricsVisibleFn := func() bool { return !centerPlayer() && st.LyricsSlot != nil }
	initialLyricsVis := ui.Untrack(lyricsVisibleFn)
	prevLyricsVis := initialLyricsVis
	lyricsMounted := ui.NewSignal(initialLyricsVis)
	initialLyricsOp := float32(0)
	if initialLyricsVis {
		initialLyricsOp = 1
	}
	lyricsFadeAnim := ui.Animation{Duration: lyricsFadeMs, Ease: ui.EaseOut}
	lyricsOp := ui.NewAnimated(initialLyricsOp, lyricsFadeAnim)
	var cancelLyricsUnmount func()
	ui.Watch(lyricsVisibleFn, func(vis, _ bool) {
		if vis == prevLyricsVis {
			return
		}
		prevLyricsVis = vis
		if cancelLyricsUnmount != nil {
			cancelLyricsUnmount()
			cancelLyricsUnmount = nil
		}
		if vis {
			if !lyricsMounted.Peek() {
				lyricsOp.Jump(0)
			}
			lyricsMounted.Set(true)
			if ctx != nil && ctx.Preferences().ReduceMotion {
				lyricsOp.Jump(1)
				return
			}
			lyricsOp.Animate(1, lyricsFadeAnim)
			return
		}
		if ctx != nil && ctx.Preferences().ReduceMotion {
			lyricsOp.Jump(0)
			lyricsMounted.Set(false)
			return
		}
		lyricsOp.Animate(0, lyricsFadeAnim)
		if ctx != nil {
			cancelLyricsUnmount = ctx.After(lyricsFadeMs, func() {
				if !ui.Untrack(lyricsVisibleFn) {
					lyricsMounted.Set(false)
				}
			})
		} else {
			lyricsMounted.Set(false)
		}
	})

	initialPadT := float32(0)
	if initialQueueOpen {
		initialPadT = 1
	}
	lyricsPadT := ui.NewAnimated(initialPadT, queueInAnim)
	if st.QueueOpen != nil {
		prevPadQ := initialQueueOpen
		ui.Watch(st.QueueOpen.Get, func(open, _ bool) {
			if open == prevPadQ {
				return
			}
			prevPadQ = open
			if open {
				lyricsPadT.Animate(1, queueInAnim)
			} else {
				lyricsPadT.Animate(0, queueOutAnim)
			}
		})
	}

	ui.OnCleanup(func() {
		stopSpinnerTimers()
		if cancelSheetExit != nil {
			cancelSheetExit()
			cancelSheetExit = nil
		}
		if cancelQueueExit != nil {
			cancelQueueExit()
			cancelQueueExit = nil
		}
		if cancelLyricsUnmount != nil {
			cancelLyricsUnmount()
			cancelLyricsUnmount = nil
		}
	})

	ui.Show(sheetRendered, func() {
		ui.Box().
			IgnoreInput(func() bool { return st.Open != nil && !st.Open.Get() }).
			Style(
				s.Position(s.Absolute),
				s.Insets(0),
				s.ZIndex(30),
				s.Overflow(s.Clip),
				s.Background(theme.Colors.BgDark),
				s.Dynamic(func() s.Attr {
					return s.Pose(s.Transform{YPercent: sheetY.Get()})
				}),
			).Children(func() {
			// Ambient Kage shader or gradient fallback backdrop.
			backdrop := ui.Box().Style(s.Position(s.Absolute), s.Insets(0))
			backdrop.Draw(func(p *ui.Painter, r ui.Rect) {
				useShader := sh != nil && (st.ShaderEnabled == nil || ui.Untrack(st.ShaderEnabled.Get))
				var curBmp, prevBmp *ui.Bitmap
				if st.CoverBitmap != nil {
					curBmp = ui.Untrack(st.CoverBitmap.Get)
				}
				if st.PrevCoverBitmap != nil {
					prevBmp = ui.Untrack(st.PrevCoverBitmap.Get)
				}
				if curBmp != lastBmp {
					lastBmp = curBmp
					if prevBmp != nil && !p.ReduceMotion() {
						blend = 0
						fadeStart = time.Now()
					} else {
						blend = 1
					}
				}
				if blend < 1 {
					frac := float32(time.Since(fadeStart).Seconds() * 1000.0 / BackdropCrossfadeMs)
					if frac >= 1 {
						blend = 1
					} else if frac > 0 {
						blend = frac
					}
				}
				if useShader && curBmp != nil {
					if (ui.Untrack(st.IsPlaying.Get) || blend < 1) && !p.ReduceMotion() {
						p.AnimationFrameRate(BackdropMaxFPS)
					}
					sh.Draw(p, r, shader.Options{
						Images: [4]*ui.Bitmap{curBmp, prevBmp},
						Uniforms: map[string]any{
							"Time":       float32(time.Since(startTime).Seconds()),
							"Blend":      blend,
							"Intensity":  DefaultBackdropIntensity,
							"Scale":      DefaultBackdropScale,
							"Saturation": DefaultBackdropSaturation,
							"Dim":        DefaultBackdropDim,
						},
					})
					return
				}
				top := theme.DefaultAmbientTint
				if st.AmbientColor != nil {
					top = ui.Untrack(st.AmbientColor.Get)
				}
				p.FillGradient(r, ui.LinearGradient{
					From:  top,
					To:    theme.Colors.BgDark,
					Angle: 180,
					Oklab: true,
				}, 0)
			})

			// Subtle dark scrim so lyrics and controls stay legible above artwork.
			ui.Box().Style(
				s.Position(s.Absolute),
				s.Insets(0),
				ui.GradientFill(ui.LinearGradient{
					From:  s.RGBA(0, 0, 0, 0.18),
					To:    s.RGBA(0, 0, 0, 0.62),
					Angle: 180,
				}),
			)

			// Visualizer: "minimal" (default) sits calc(50%-1.5rem) under art column
			// and glides with the stage; "full" spans the full bottom width; "off" hides.
			visStyle := func() string {
				if st.VisualizerStyle == nil {
					return "minimal"
				}
				v := st.VisualizerStyle.Get()
				if v == "" {
					return "minimal"
				}
				return v
			}
			if st.SpectrumBands != nil {
				ui.Show(func() bool { return visStyle() != "off" }, func() {
					ui.Show(func() bool { return visStyle() == "full" }, func() {
						ui.Box().IgnoreInput(true).Style(s.Position(s.Absolute), s.Left(0), s.Right(0), s.Bottom(0)).Children(func() {
							Spectrum(st.SpectrumBands, 72, SpectrumFullBars, 0.5)
						})
					}, func() {
						ui.Box().IgnoreInput(true).Style(
							s.Position(s.Absolute),
							s.Left(0),
							s.Bottom(0),
							s.Width(func() float32 {
								return max(float32(120), winSizeFn().Width*0.5-24)
							}),
							s.Dynamic(func() s.Attr {
								sz := winSizeFn()
								t := stageT.Get()
								x0 := specPosX(fromMode, sz)
								x1 := specPosX(toMode, sz)
								return s.Pose(s.Transform{X: x0 + (x1-x0)*t})
							}),
						).Children(func() {
							Spectrum(st.SpectrumBands, 72, SpectrumMinimalBars, 0.5)
						})
					})
				})
			}

			// Top-right close chevron (bare icon button matching molow AlbumPlayer.svelte).
			ui.ButtonBase().
				Label("Close player").
				Tooltip("Close").
				OnClick(st.OnClose).
				Style(
					s.Position(s.Absolute),
					s.Right(13),
					s.Top(13),
					s.Width(32),
					s.Height(32),
					s.Radius(theme.RadiusMD),
					s.Background(s.Transparent),
					s.Align(s.Center),
					s.Justify(s.Center),
					s.Cursor(s.CursorPointer),
					s.ZIndex(20),
					s.Hover(s.Background(theme.Colors.Hover), s.Scale(1.12)),
					ui.Animate(theme.DockBtnTransition),
				).
				Children(func() {
					ui.Icon(theme.IconChevronDown).Style(s.Width(18), s.Height(18), s.TextColor(theme.Colors.Fg))
				})

			stageWFn := func() float32 {
				sz := winSizeFn()
				return clampF(min(sz.Width*0.282, sz.Height*0.50), 240, 520)
			}

			// Stage column positioned and animated via Pose.X matching molow .player-stage.
			ui.Box().Style(
				s.Position(s.Absolute),
				s.Left(0),
				s.Top(0),
				s.Bottom(0),
				s.Width(stageWFn),
				s.Align(s.Center),
				s.Justify(s.Center),
				s.Dynamic(func() s.Attr {
					sz := winSizeFn()
					t := stageT.Get()
					x0 := stagePosX(fromMode, sz)
					x1 := stagePosX(toMode, sz)
					return s.Pose(s.Transform{X: x0 + (x1-x0)*t})
				}),
			).Children(func() {
				renderStageColumn(st, stageWFn, winSizeFn, clampF)
			})

			// Lyrics column (left: 44%, right: 0; fades 300ms ease-out; pads 120ms for queue).
			ui.Show(lyricsMounted, func() {
				if st.LyricsSlot == nil {
					return
				}
				ui.Box().
					IgnoreInput(func() bool { return centerPlayer() }).
					Style(
						s.Position(s.Absolute),
						s.Top(0),
						s.Bottom(0),
						s.Right(0),
						s.Left(func() float32 { return winSizeFn().Width * 0.44 }),
						s.Opacity(lyricsOp.Get),
						s.Dynamic(func() s.Attr {
							sz := winSizeFn()
							qw := clampF(sz.Width*0.21, 256, 310)
							pt := lyricsPadT.Get()
							padL := sz.Width * 0.06 * (1 - pt)
							padR := 36 + ((qw + 24) - 36)*pt
							return s.Padding(0, padR, 0, padL)
						}),
					).
					Children(func() {
						st.LyricsSlot()
						// Full-mode bottom veil gradient over scrolled lyrics behind full-width visualizer.
						ui.Show(func() bool { return visStyle() == "full" }, func() {
							ui.Box().IgnoreInput(true).Style(
								s.Position(s.Absolute),
								s.Left(0),
								s.Right(0),
								s.Bottom(0),
								s.Height(168),
								ui.GradientFill(ui.LinearGradient{
									From:  s.Transparent,
									To:    s.RGBA(19, 19, 21, 0.70),
									Angle: 180,
								}),
							)
						})
					})
			})

			// Sliding AlbumPlayerQueue drawer overlay (molow AlbumPlayerQueue.svelte 120ms slide).
			ui.Show(queueRendered, func() {
				if st.QueueSlot == nil {
					return
				}
				ui.Box().Style(
					s.Position(s.Absolute),
					s.Top(0),
					s.Bottom(0),
					s.Right(0),
					s.Width(queueWidthFn),
					s.ZIndex(10),
					s.Dynamic(func() s.Attr {
						return s.Pose(s.Transform{X: queueSlide.Get()})
					}),
				).Children(st.QueueSlot)
			})

			// Bottom-right floating AlbumPlayerTools pill.
			ToolsPill(ToolsPillOptions{
				LyricsOpen:       st.LyricsOpen,
				QueueOpen:        st.QueueOpen,
				TranslateEnabled: st.TranslateEnabled,
				OnToggleLyrics:   st.OnToggleLyrics,
				OnToggleQueue:    st.OnToggleQueue,
				OnToggleTrans:    st.OnToggleTrans,
				OnSwitchLyrics:   st.OnSwitchLyrics,
				OnOpenEffects:    st.OnOpenEffects,
				OnOpenSettings:   st.OnOpenSettings,
			})
		})
	})
}

func renderStageColumn(st *State, stageWFn func() float32, winSizeFn func() ui.Size, clampF func(float32, float32, float32) float32) {
	ui.Column().Style(s.Width(s.Fill), s.Align(s.Stretch)).Children(func() {
		// Shadowless, borderless rounded cover matching molow AlbumPlayer.svelte.
		ui.Box().Style(
			s.Width(stageWFn),
			s.Height(stageWFn),
			s.Radius(theme.RadiusXL),
			s.Background(theme.Colors.Bg),
			s.Overflow(s.Clip),
		).Children(func() {
			ui.Dynamic(func() {
				tr := st.Track.Get()
				components.CoverFill(tr.BestImage(), theme.RadiusXL, 640)
			})
		})

		// Title + heart + artist + neutral source badge (same width as cover).
		ui.Column().Style(
			s.Width(s.Fill),
			s.Dynamic(func() s.Attr {
				return s.Margin(clampF(winSizeFn().Height*0.012, 10, 16), 0, 0, 0)
			}),
			s.Gap(2),
		).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
				ui.Box().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
					components.Marquee(func() string {
						if tr := st.Track.Get(); tr.Title != "" {
							return tr.Title
						}
						return "Nothing playing"
					}, func() s.Attr {
						sz := clampF(winSizeFn().Width*0.0155, 20, 28)
						return s.Of(
							s.Font("Figtree"),
							s.FontSize(sz),
							s.FontWeight(s.Semibold),
							s.TextColor(theme.Colors.Fg),
						)
					})
				})
				ui.ButtonBase().
					Label("Favorite track").
					Disabled(func() bool { return !st.HasTrack.Get() }).
					OnClick(st.OnFavorite).
					Style(
						s.Width(32),
						s.Height(32),
						s.Radius(theme.RadiusMD),
						s.Align(s.Center),
						s.Justify(s.Center),
						s.Cursor(s.CursorPointer),
						s.Hover(s.Background(theme.Colors.Hover), s.Scale(1.12)),
						ui.Animate(theme.DockBtnTransition),
					).
					Children(func() {
						ui.Show(st.IsFavorite, func() {
							ui.Icon(theme.IconHeartFilled).Style(s.Width(20), s.Height(20), s.TextColor(theme.Colors.Fg))
						}, func() {
							ui.Icon(theme.IconHeart).Style(s.Width(20), s.Height(20), s.TextColor(s.RGBA(242, 240, 234, 0.65)))
						})
					})
			})

			ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
				ui.Text(func() string {
					if tr := st.Track.Get(); tr.Artist != "" {
						return tr.Artist
					}
					return "KaSaW Guest"
				}).Style(
					s.FontSize(func() float32 { return clampF(winSizeFn().Width*0.0095, 12, 16) }),
					s.TextColor(s.RGBA(242, 240, 234, 0.56)),
					s.SingleLine(true),
					s.MinWidth(0),
				)

				if st.SourceLabel != nil {
					ui.Show(func() bool { return st.SourceLabel.Get() != "" }, func() {
						ui.Text(st.SourceLabel).Style(
							s.FontSize(10),
							s.FontWeight(s.Bold),
							s.Padding(1, 5),
							s.Radius(4),
							s.Background(s.RGBA(255, 255, 255, 0.12)),
							s.TextColor(theme.Colors.Muted),
						)
					})
				}
			})

			if st.PlayError != nil {
				ui.Show(func() bool { return st.PlayError.Get() != "" }, func() {
					ui.Text(st.PlayError).Style(s.FontSize(12), s.TextColor(theme.Colors.Danger), s.MaxLines(2))
				})
			}
		})

		// Timestamps (positive remaining, no minus sign) + SeekBar.
		ui.Column().Style(
			s.Width(s.Fill),
			s.Dynamic(func() s.Attr {
				return s.Margin(clampF(winSizeFn().Height*0.018, 14, 22), 0, 0, 0)
			}),
			s.Gap(6),
		).Children(func() {
			tsSize := func() float32 { return clampF(winSizeFn().Width*0.008, 10, 13) }
			ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween)).Children(func() {
				ui.Text(func() string { return formatClock(st.PosSec.Get()) }).Style(s.FontSize(tsSize), s.TextColor(s.RGBA(242, 240, 234, 0.78)))
				ui.Text(func() string {
					rem := st.DurSec.Get() - st.PosSec.Get()
					if rem < 0 {
						rem = 0
					}
					return formatClock(rem)
				}).Style(s.FontSize(tsSize), s.TextColor(s.RGBA(242, 240, 234, 0.78)))
			})
			components.SeekBar(components.SeekBarOptions{
				Label:    "Seek position",
				Variant:  components.SeekBarNormal,
				Value:    st.PosSec,
				Max:      st.DurMax,
				Disabled: func() bool { return !st.HasTrack.Get() || st.DurSec.Get() <= 0 },
				OnSeek:   st.OnSeek,
			})
		})

		// Transport row: Shuffle, Prev, Play/Pause, Next, Repeat (matching molow AlbumPlayer.svelte).
		ui.Row().Style(
			s.Width(s.Fill),
			s.Justify(s.Center),
			s.Dynamic(func() s.Attr {
				return s.Margin(clampF(winSizeFn().Height*0.018, 14, 22), 0, 0, 0)
			}),
		).Children(func() {
			ui.Row().Style(
				s.Width(func() float32 { return clampF(winSizeFn().Width*0.22, 240, 340) }),
				s.MaxWidth(s.Fill),
				s.Align(s.Center),
				s.Justify(s.SpaceBetween),
			).Children(func() {
				ui.Show(st.Shuffled, func() {
					ui.ButtonBase().Label("Shuffle").OnClick(st.OnShuffle).
						Style(s.Width(40), s.Height(40), s.Radius(theme.RadiusMD), s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer), s.Hover(s.Background(theme.Colors.Hover), s.Scale(1.12)), ui.Animate(theme.DockBtnTransition)).
						Children(func() {
							ui.Icon(theme.IconShuffleActive).Style(s.Width(26), s.Height(26), s.TextColor(theme.Colors.Fg))
						})
				}, func() {
					ui.ButtonBase().Label("Shuffle").OnClick(st.OnShuffle).
						Style(s.Width(40), s.Height(40), s.Radius(theme.RadiusMD), s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer), s.Hover(s.Background(theme.Colors.Hover), s.Scale(1.12)), ui.Animate(theme.DockBtnTransition)).
						Children(func() {
							ui.Icon(theme.IconShuffle).Style(s.Width(26), s.Height(26), s.TextColor(s.RGBA(242, 240, 234, 0.50)))
						})
				})

				ui.ButtonBase().Label("Previous track").OnClick(st.OnPrev).
					Style(s.Width(40), s.Height(40), s.Radius(theme.RadiusMD), s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer), s.Hover(s.Scale(1.12)), ui.Animate(theme.DockBtnTransition)).
					Children(func() {
						ui.Icon(theme.IconPrev).Style(s.Width(26), s.Height(26), s.TextColor(theme.Colors.Fg))
					})

				ui.ButtonBase().Label("Play or pause").OnClick(st.OnTogglePlay).
					Style(s.Width(48), s.Height(48), s.Radius(theme.RadiusMD), s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer), s.Hover(s.Background(theme.Colors.Hover), s.Scale(1.12)), ui.Animate(theme.DockBtnTransition)).
					Children(func() {
						ui.Show(st.IsBuffering, func() {
							components.LoadingSpinner(22)
						}, func() {
							ui.Show(st.IsPlaying, func() {
								ui.Icon(theme.IconPause).Style(s.Width(34), s.Height(34), s.TextColor(theme.Colors.Fg))
							}, func() {
								ui.Icon(theme.IconPlay).Style(s.Width(34), s.Height(34), s.TextColor(theme.Colors.Fg), s.Pose(s.Transform{X: -1.5}))
							})
						})
					})

				ui.ButtonBase().Label("Next track").OnClick(st.OnNext).
					Style(s.Width(40), s.Height(40), s.Radius(theme.RadiusMD), s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer), s.Hover(s.Scale(1.12)), ui.Animate(theme.DockBtnTransition)).
					Children(func() {
						ui.Icon(theme.IconNext).Style(s.Width(26), s.Height(26), s.TextColor(theme.Colors.Fg))
					})

				ui.Show(func() bool { return st.RepeatMode.Get() == molo.RepeatOne }, func() {
					ui.ButtonBase().Label("Repeat one").OnClick(st.OnRepeat).
						Style(s.Width(40), s.Height(40), s.Radius(theme.RadiusMD), s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer), s.Hover(s.Background(theme.Colors.Hover), s.Scale(1.12)), ui.Animate(theme.DockBtnTransition)).
						Children(func() {
							ui.Icon(theme.IconRepeatOne).Style(s.Width(26), s.Height(26), s.TextColor(theme.Colors.Fg))
						})
				}, func() {
					ui.Show(func() bool { return st.RepeatMode.Get() == molo.RepeatAll }, func() {
						ui.ButtonBase().Label("Repeat mode").OnClick(st.OnRepeat).
							Style(s.Width(40), s.Height(40), s.Radius(theme.RadiusMD), s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer), s.Hover(s.Background(theme.Colors.Hover), s.Scale(1.12)), ui.Animate(theme.DockBtnTransition)).
							Children(func() {
								ui.Icon(theme.IconRepeatActive).Style(s.Width(26), s.Height(26), s.TextColor(theme.Colors.Fg))
							})
					}, func() {
						ui.ButtonBase().Label("Repeat mode").OnClick(st.OnRepeat).
							Style(s.Width(40), s.Height(40), s.Radius(theme.RadiusMD), s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer), s.Hover(s.Background(theme.Colors.Hover), s.Scale(1.12)), ui.Animate(theme.DockBtnTransition)).
							Children(func() {
								ui.Icon(theme.IconRepeat).Style(s.Width(26), s.Height(26), s.TextColor(s.RGBA(242, 240, 234, 0.50)))
							})
					})
				})
			})
		})
	})
}

func formatClock(sec float64) string {
	if sec < 0 {
		sec = 0
	}
	total := int(sec)
	m := total / 60
	s := total % 60
	if s < 10 {
		return strconv.Itoa(m) + ":0" + strconv.Itoa(s)
	}
	return strconv.Itoa(m) + ":" + strconv.Itoa(s)
}
