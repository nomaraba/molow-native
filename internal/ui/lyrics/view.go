package lyrics

import (
	"math"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"kasaw/internal/lyrics"
	"kasaw/internal/ui/components"
	"kasaw/internal/ui/theme"
)

// State holds reactive state and callbacks for the synced Lyrics pane.
type State struct {
	Doc              *ui.Signal[*lyrics.Document]
	PreviewDoc       *ui.Signal[*lyrics.Document]
	Loading          *ui.Signal[bool]
	TranslateVisible *ui.Signal[bool]
	TrackRef         *ui.Signal[string]
	PosMs            *ui.Signal[float64]
	IsPlaying        *ui.Signal[bool]
	QueueVisible     *ui.Signal[bool]

	OnSeekMs func(ms int64)
}

func docIsSynced(doc *lyrics.Document) bool {
	if doc == nil {
		return false
	}
	if doc.Synced {
		return true
	}
	for _, ln := range doc.Lines {
		if ln.TimeMs >= 0 {
			return true
		}
	}
	return false
}

func clampF32(v, lo, hi float32) float32 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// View renders molow's right-side synced lyrics pane with 60 Hz Quality word-sweep
// horizontal gradient masking, anti-jitter clock interpolation across 4 Hz backend
// snapshots, measured center-line glide, 3-note instrumental indicator, translation
// tier, click-to-seek with seek-hold, and provider credit footer.
func View(st *State) ui.Element {
	clock := &Clock{lastLineIdx: -1, SeekHoldMs: -1}
	clockMs := ui.NewSignal(0.0)
	activeIdx := ui.NewSignal(0)
	userScrolling := false
	scroll := ui.NewScrollState()
	ctx := ui.Current()
	var cancelReturn func()
	var cancelLineCheck func()
	var lineEls []ui.Element
	var listEl ui.Element
	var scroller ui.Element
	var lastCenteredDoc *lyrics.Document

	activeDoc := func() *lyrics.Document {
		if st.PreviewDoc != nil {
			if p := st.PreviewDoc.Get(); p != nil {
				return p
			}
		}
		if st.Doc == nil {
			return nil
		}
		return st.Doc.Get()
	}

	centerLine := func(idx int, animate bool) {
		if idx < 0 || idx >= len(lineEls) || userScrolling {
			return
		}
		vpH := scroller.Size().Peek().Height
		if vpH <= 0 {
			vpH = 560
		}
		el := lineEls[idx]
		lb := el.LayoutBounds()
		if lb.H <= 0 {
			lb = el.Bounds()
		}
		listB := listEl.LayoutBounds()
		var targetY float32
		if lb.H > 0 {
			relTop := lb.Y - listB.Y
			targetY = relTop + lb.H/2 - vpH/2
		} else {
			targetY = float32(math.Max(0, float64(idx)*72-float64(vpH)/2))
		}
		if targetY < 0 {
			targetY = 0
		}
		if animate {
			scroll.ScrollTo(0, targetY, ui.Animation{
				Duration: time.Duration(GlideMs) * time.Millisecond,
				Ease:     theme.EaseInOutCubic,
			})
		} else {
			scroll.ScrollTo(0, targetY)
		}
	}

	// scheduleNextLineWake wakes the line clock cleanly at line boundaries even
	// during long silent/line-synced intervals when no 60Hz sweep canvas is active.
	var scheduleNextLineWake func()
	stepActiveLine := func() {
		nowMs := float64(time.Now().UnixMilli())
		t := clock.Now(nowMs)
		doc := ui.Untrack(activeDoc)
		if docIsSynced(doc) && len(doc.Lines) > 0 {
			idx := clock.ActiveLineAt(doc.Lines, t)
			if idx != activeIdx.Peek() {
				activeIdx.Set(idx)
				clockMs.Set(t)
				if !userScrolling && idx >= 0 {
					centerLine(idx, true)
				}
			}
		}
		scheduleNextLineWake()
	}
	scheduleNextLineWake = func() {
		if cancelLineCheck != nil {
			cancelLineCheck()
			cancelLineCheck = nil
		}
		if ctx == nil || st.IsPlaying == nil || !st.IsPlaying.Peek() {
			return
		}
		doc := ui.Untrack(activeDoc)
		if !docIsSynced(doc) || len(doc.Lines) == 0 {
			return
		}
		nowMs := float64(time.Now().UnixMilli())
		t := clock.Now(nowMs)
		idx := activeIdx.Peek()
		wake := NextWakeMs(doc.Lines, idx, t)
		if wake < 0 {
			return
		}
		delay := time.Duration(math.Ceil(max(16, wake))) * time.Millisecond
		cancelLineCheck = ctx.After(delay, stepActiveLine)
	}

	syncClock := func() {
		nowMs := float64(time.Now().UnixMilli())
		ref := ""
		if st.TrackRef != nil {
			ref = st.TrackRef.Peek()
		}
		pos := 0.0
		if st.PosMs != nil {
			pos = st.PosMs.Peek()
		}
		playing := st.IsPlaying != nil && st.IsPlaying.Peek()
		clock.Reanchor(ref, pos, playing, nowMs)
		t := clock.Now(nowMs)
		clockMs.Set(t)

		doc := ui.Untrack(activeDoc)
		if docIsSynced(doc) && len(doc.Lines) > 0 {
			idx := clock.ActiveLineAt(doc.Lines, t)
			prev := activeIdx.Peek()
			activeIdx.Set(idx)
			if doc != lastCenteredDoc {
				lastCenteredDoc = doc
				if ctx != nil {
					ctx.After(16*time.Millisecond, func() { centerLine(idx, false) })
				}
			} else if idx != prev && !userScrolling {
				centerLine(idx, true)
			}
		} else {
			activeIdx.Set(0)
		}
		scheduleNextLineWake()
	}

	scroller = ui.ScrollView().
		TrackScroll(scroll).
		ScrollbarAxes(false, false).
		Style(
			s.Width(s.Fill),
			s.Height(s.Fill),
			s.Dynamic(func() s.Attr {
				if st.QueueVisible != nil && st.QueueVisible.Get() {
					return s.Padding(0, 24, 0, 8)
				}
				return s.Padding(0, 36, 0, 24)
			}),
		)

	vpSize := scroller.Size()
	fontSizeFn := func() float32 {
		w := vpSize.Get().Width
		if w <= 0 {
			return 28
		}
		return clampF32(w*0.045, 24, 40)
	}
	lineGapFn := func() float32 {
		h := vpSize.Get().Height
		if h <= 0 {
			return 26
		}
		return clampF32(h*0.036, 20, 34)
	}
	vertPadFn := func() float32 {
		h := vpSize.Get().Height
		if h <= 0 {
			return 220
		}
		p := h/2 - 22
		if p < 60 {
			return 60
		}
		return p
	}

	if ctx != nil {
		type syncKey struct {
			ref     string
			pos     float64
			playing bool
			doc     *lyrics.Document
		}
		readSyncKey := func() syncKey {
			var k syncKey
			if st.TrackRef != nil {
				k.ref = st.TrackRef.Get()
			}
			if st.PosMs != nil {
				k.pos = st.PosMs.Get()
			}
			if st.IsPlaying != nil {
				k.playing = st.IsPlaying.Get()
			}
			k.doc = activeDoc()
			return k
		}
		ui.Watch(readSyncKey, func(_, _ syncKey) {
			syncClock()
		})
	}
	ui.OnCleanup(func() {
		if cancelLineCheck != nil {
			cancelLineCheck()
		}
		if cancelReturn != nil {
			cancelReturn()
		}
	})

	scroller.OnScroll(func(ui.ScrollEvent) bool {
		userScrolling = true
		if cancelReturn != nil {
			cancelReturn()
		}
		if ctx != nil {
			cancelReturn = ctx.After(time.Duration(UserScrollIdleMs)*time.Millisecond, func() {
				userScrolling = false
				centerLine(activeIdx.Peek(), true)
			})
		}
		return false
	})

	emptyHeightFn := func() float32 {
		if h := vpSize.Get().Height; h > 0 {
			return h
		}
		if ctx != nil {
			if h := ctx.Size().Get().Height; h > 0 {
				return h
			}
		}
		return 480
	}

	currentTimeFn := func() float64 {
		// Subscribe to clockMs so explicit seeks / snapshot reanchors trigger immediate paint.
		_ = clockMs.Get()
		return clock.Now(float64(time.Now().UnixMilli()))
	}

	return scroller.Children(func() {
		ui.Show(func() bool {
			return st.Loading != nil && st.Loading.Get() && activeDoc() == nil
		}, func() {
			ui.Column().Style(
				s.Width(s.Fill),
				s.MinHeight(emptyHeightFn),
				s.Align(s.Center),
				s.Justify(s.Center),
				s.Gap(12),
			).Children(func() {
				components.LoadingSpinner(24)
				ui.Text("Loading lyrics...").Style(s.FontSize(12), s.TextColor(theme.Colors.Muted))
			})
		}, func() {
			ui.Show(func() bool {
				doc := activeDoc()
				return doc == nil || len(doc.Lines) == 0
			}, func() {
				ui.Box().Style(
					s.Width(s.Fill),
					s.MinHeight(emptyHeightFn),
					s.Align(s.Center),
					s.Justify(s.Center),
				).Children(func() {
					ui.Text("No lyrics available for this track").Style(
						s.FontSize(13),
						s.TextColor(theme.Colors.Muted),
						s.TextAlign(s.Center),
					)
				})
			}, func() {
				listEl = ui.Column().Style(
					s.Width(s.Fill),
					s.Dynamic(func() s.Attr {
						vp := vertPadFn()
						return s.Of(
							s.Padding(vp, 24, vp, 8),
							s.Gap(lineGapFn()),
						)
					}),
				)
				listEl.Children(func() {
					ui.Dynamic(func() {
						doc := activeDoc()
						if doc == nil {
							lineEls = nil
							return
						}
						synced := docIsSynced(doc)
						multi := HasMultiAgent(doc.Lines)
						lineEls = make([]ui.Element, len(doc.Lines))
						for i, line := range doc.Lines {
							idx := i
							ln := line
							el := renderLyricLine(
								doc.Lines,
								ln,
								idx,
								synced,
								multi,
								activeIdx,
								st.IsPlaying,
								currentTimeFn,
								st.TranslateVisible,
								fontSizeFn,
								func() {
									if synced && ln.TimeMs >= 0 {
										userScrolling = false
										nowMs := float64(time.Now().UnixMilli())
										ref := ""
										if st.TrackRef != nil {
											ref = st.TrackRef.Peek()
										}
										clock.HoldSeek(ref, float64(ln.TimeMs), nowMs)
										clockMs.Set(float64(ln.TimeMs))
										activeIdx.Set(idx)
										scheduleNextLineWake()
										if st.OnSeekMs != nil {
											st.OnSeekMs(ln.TimeMs)
										}
										centerLine(idx, true)
									}
								},
							)
							lineEls[idx] = el
						}
						if doc.Source != "" || doc.Provider != "" {
							credit := doc.Provider
							if credit == "" {
								credit = doc.Source
							}
							mode := "plain"
							if synced {
								mode = "line synced"
								for _, l := range doc.Lines {
									if len(l.Words) > 0 {
										mode = "word synced"
										break
									}
								}
							}
							ui.Text("Lyrics provided by " + credit + " (" + mode + ")").Style(
								s.Margin(24, 0, 0, 0),
								s.FontSize(13),
								s.TextColor(s.RGBA(242, 240, 234, 0.50)),
								s.TextAlign(s.Center),
							)
						}
					})
				})
			})
		})
	})
}

func renderLyricLine(
	allLines []lyrics.Line,
	ln lyrics.Line,
	idx int,
	synced bool,
	multiAgent bool,
	activeIdx *ui.Signal[int],
	isPlaying *ui.Signal[bool],
	currentTimeFn func() float64,
	translateVis *ui.Signal[bool],
	fontSizeFn func() float32,
	onClick func(),
) ui.Element {
	isActive := func() bool {
		return !synced || activeIdx.Get() == idx
	}
	align := LineAlign(ln.Agent, multiAgent)
	textAlign := s.Start
	if align == "center" {
		textAlign = s.Center
	} else if align == "right" {
		textAlign = s.End
	}

	btn := ui.ButtonBase().
		Label(ln.Text).
		OnClick(onClick).
		Style(
			s.Width(s.Fill),
			s.Direction(s.Vertical),
			s.Align(textAlign),
			s.Gap(4),
			s.Cursor(s.CursorPointer),
			s.Opacity(func() float32 {
				if isActive() {
					return 1.0
				}
				return 0.28
			}),
			s.Hover(s.Opacity(0.85)),
		)
	btn.Children(func() {
		if strings.TrimSpace(ln.Text) == "♪" {
			// Quality 3-note instrumental marker (Phosphor MusicNote fill, 300ms ease-out scale + opacity).
			instrAnim := &ui.Transition{Animation: ui.Animation{Duration: 300 * time.Millisecond, Ease: ui.EaseOut}, Opacity: true, Pose: true}
			noteBox := ui.Row().Style(s.Gap(4), s.Align(s.Center))
			noteBox.Draw(func(p *ui.Painter, _ ui.Rect) {
				if synced && ui.Untrack(isActive) && isPlaying != nil && ui.Untrack(isPlaying.Get) && !p.ReduceMotion() {
					p.AnimationFrameRate(60)
				}
			})
			noteBox.Children(func() {
				for n := 0; n < 3; n++ {
					noteIdx := n
					litFn := func() bool {
						if !isActive() {
							return false
						}
						t := currentTimeFn()
						prog := InstrumentalNoteProgress(allLines, idx, t)
						return noteIdx < InstrumentalNotesLit(prog)
					}
					ui.Icon(theme.IconMusicNote).Style(
						s.Width(fontSizeFn),
						s.Height(fontSizeFn),
						s.TextColor(theme.Colors.Fg),
						s.Opacity(func() float32 {
							if litFn() {
								return 1.0
							}
							return 0.35
						}),
						s.Dynamic(func() s.Attr {
							if litFn() {
								return s.Scale(1.0)
							}
							return s.Scale(0.75)
						}),
						ui.Animate(instrAnim),
					)
				}
			})
			return
		}

		if len(ln.Words) > 0 {
			segs := SweepSegments(ln)
			hasTimed := false
			for _, sg := range segs {
				if sg.Timed {
					hasTimed = true
					break
				}
			}
			if hasTimed {
				renderQualitySweepText(ln.Text, segs, align, textAlign, isActive, isPlaying, currentTimeFn, fontSizeFn)
			} else {
				ui.Text(ln.Text).Style(
					s.Width(s.Fill),
					s.Font("Noto Sans JP"),
					s.FontSize(fontSizeFn),
					s.FontWeight(s.Medium),
					s.LineHeight(1.4),
					s.TextColor(theme.Colors.Fg),
					s.TextAlign(textAlign),
				)
			}
		} else {
			ui.Text(ln.Text).Style(
				s.Width(s.Fill),
				s.Font("Noto Sans JP"),
				s.FontSize(fontSizeFn),
				s.FontWeight(s.Medium),
				s.LineHeight(1.4),
				s.TextColor(theme.Colors.Fg),
				s.TextAlign(textAlign),
			)
		}

		if ln.Translation != "" && translateVis != nil {
			ui.Show(translateVis, func() {
				ui.Text(ln.Translation).Style(
					s.Width(s.Fill),
					s.Font("Noto Sans JP"),
					s.FontSize(func() float32 { return clampF32(fontSizeFn()*0.62, 15, 24) }),
					s.FontWeight(s.Semibold),
					s.LineHeight(1.4),
					s.TextColor(theme.Colors.Fg),
					s.Opacity(func() float32 {
						if isActive() {
							return 0.65
						}
						return 0.20
					}),
					s.TextAlign(textAlign),
				)
			})
		}
	})
	return btn
}

// renderQualitySweepText draws a word-synced line using a 60 Hz GPU-composited
// horizontal gradient sweep mask across each timed word (matching molow
// karaokeStyle="quality": 45% solid -> 55% 0.30 opacity across 225% mask width).
func renderQualitySweepText(
	text string,
	segs []Segment,
	align string,
	textAlign s.Alignment,
	isActive func() bool,
	isPlaying *ui.Signal[bool],
	currentTimeFn func() float64,
	fontSizeFn func() float32,
) {
	wrap := ui.Box().Style(s.Width(s.Fill))
	wrap.Draw(func(p *ui.Painter, r ui.Rect) {
		if r.W <= 0 || r.H <= 0 || text == "" {
			return
		}
		active := ui.Untrack(isActive)
		playing := isPlaying != nil && ui.Untrack(isPlaying.Get)
		fs := ui.Untrack(fontSizeFn)
		textStyle := s.Of(
			s.Font("Noto Sans JP"),
			s.FontSize(fs),
			s.FontWeight(s.Medium),
			s.LineHeight(1.4),
			s.TextAlign(textAlign),
		)
		layout := p.ShapeText(text, textStyle, r.W)
		if layout == nil {
			return
		}

		if !active {
			p.Text(layout, r.X, r.Y, theme.Colors.Fg)
			return
		}

		t := currentTimeFn()
		if playing && !p.ReduceMotion() {
			p.AnimationFrameRate(60)
		}

		// Base layer at 0.30 unsung opacity.
		p.Text(layout, r.X, r.Y, s.RGBA(242, 240, 234, 0.30))

		const fadeSlices = 6
		for _, sg := range segs {
			if !sg.Timed || sg.EndRune <= sg.StartRune {
				continue
			}
			prog := WordProgress(t, sg.StartMs, sg.EndMs)
			if prog <= 0 {
				continue
			}
			rects := layout.SelectionVisual(sg.StartRune, sg.EndRune, false)
			if len(rects) == 0 {
				continue
			}
			rtl := IsRTL(sg.Text)
			for _, wr := range rects {
				box := ui.Rect{
					X: r.X + wr.X - 1,
					Y: r.Y + wr.Y - 4,
					W: wr.W + 2,
					H: wr.H + 8,
				}
				if prog >= 1 {
					p.Clip(box, 0, func() {
						p.Text(layout, r.X, r.Y, theme.Colors.Fg)
					})
					continue
				}
				softW := max(float32(6), box.W*0.14)
				front := (box.W+softW)*prog - softW*0.5
				litEnd := front - softW*0.5

				if !rtl {
					if litEnd > 0 {
						clipW := min(box.W, litEnd)
						p.Clip(ui.Rect{X: box.X, Y: box.Y, W: clipW, H: box.H}, 0, func() {
							p.Text(layout, r.X, r.Y, theme.Colors.Fg)
						})
					}
					for k := 0; k < fadeSlices; k++ {
						f0 := litEnd + softW*float32(k)/fadeSlices
						f1 := litEnd + softW*float32(k+1)/fadeSlices
						sx := max(box.X, box.X+f0)
						ex := min(box.X+box.W, box.X+f1)
						if ex <= sx {
							continue
						}
						frac := 1 - (float32(k)+0.5)/fadeSlices
						topAlpha := frac
						p.Clip(ui.Rect{X: sx, Y: box.Y, W: ex - sx, H: box.H}, 0, func() {
							p.Text(layout, r.X, r.Y, s.RGBA(242, 240, 234, topAlpha))
						})
					}
				} else {
					if litEnd > 0 {
						clipW := min(box.W, litEnd)
						sx := box.X + box.W - clipW
						p.Clip(ui.Rect{X: sx, Y: box.Y, W: clipW, H: box.H}, 0, func() {
							p.Text(layout, r.X, r.Y, theme.Colors.Fg)
						})
					}
					for k := 0; k < fadeSlices; k++ {
						f0 := litEnd + softW*float32(k)/fadeSlices
						f1 := litEnd + softW*float32(k+1)/fadeSlices
						ex := min(box.X+box.W, box.X+box.W-f0)
						sx := max(box.X, box.X+box.W-f1)
						if ex <= sx {
							continue
						}
						frac := 1 - (float32(k)+0.5)/fadeSlices
						topAlpha := frac
						p.Clip(ui.Rect{X: sx, Y: box.Y, W: ex - sx, H: box.H}, 0, func() {
							p.Text(layout, r.X, r.Y, s.RGBA(242, 240, 234, topAlpha))
						})
					}
				}
			}
		}
		_ = align
		_ = fadeSlices
	})
	wrap.Children(func() {
		// Invisible text spacer keeps exact layout height and accessibility text for Tester.
		ui.Text(text).Style(
			s.Width(s.Fill),
			s.Font("Noto Sans JP"),
			s.FontSize(fontSizeFn),
			s.FontWeight(s.Medium),
			s.LineHeight(1.4),
			s.TextAlign(textAlign),
			s.Invisible(true),
		)
	})
}
