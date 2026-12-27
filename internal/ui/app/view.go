package app

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	lyr "kasaw/internal/lyrics"
	"kasaw/internal/model"
	"kasaw/internal/monochrome"
	"kasaw/internal/ui/dock"
	"kasaw/internal/ui/home"
	uilyrics "kasaw/internal/ui/lyrics"
	"kasaw/internal/ui/player"
	"kasaw/internal/ui/queue"
	"kasaw/internal/ui/theme"
)

func (a *playerApp) view() {
	c := ui.Current()
	c.SetTheme(theme.NewTheme())
	a.attach(c)

	a.registerShortcuts()

	root := ui.Box().Style(
		s.Width(s.Fill),
		s.Height(s.Fill),
		s.Background(theme.Colors.BgDark),
		s.Overflow(s.Clip),
	)
	winSize := c.Size()
	ui.Watch(func() float32 { return winSize.Get().Width }, func(w, _ float32) {
		if w > 0 {
			a.windowWidth.Set(w)
		}
	})

	root.Children(func() {
		// Base shell: (Sidebar | Main + optional QueueWindow) over Dock.
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			ui.Row().Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0)).Children(func() {
				dock.Sidebar(dock.SidebarOptions{
					Width:         a.sidebarWidth,
					ActiveNav:     a.activeNav,
					SessionActive: a.sessionActive,
					OnHome: func() {
						a.activeNav.Set("home")
						a.collectionOpen.Set(false)
						a.searchOpen.Set(false)
					},
					OnSearch: func() {
						a.activeNav.Set("search")
						a.searchOpen.Set(!a.searchOpen.Peek())
					},
					OnEffects:  func() { a.effectsNotice.Set(true) },
					OnSettings: func() { a.settingsOpen.Set(true) },
				})

				// Main content area (HomePage or CollectionView + anchored SearchOverlay).
				ui.Box().Style(s.Grow(1), s.MinWidth(0), s.Height(s.Fill), s.Background(theme.Colors.BgDark)).Children(func() {
					ui.Show(a.collectionOpen, func() {
						ui.Dynamic(func() {
							home.CollectionView(
								a.collectionTitle.Get(),
								a.collectionSub.Get(),
								a.collectionImg.Get(),
								a.collectionList,
								a.collectionLoad,
								func() { a.collectionOpen.Set(false) },
								a.PlayTracks,
							)
						})
					}, func() {
						home.View(&home.State{
							Page:            a.homePage,
							Loading:         a.homeLoading,
							BannerDismissed: a.bannerDismissed,
							ContainerWidth:  a.windowWidth,
							Scroll:          a.homeScroll,
							OnRefresh:       func() { a.RefreshHome(true) },
							OnPlayTracks:    a.PlayTracks,
							OnPlayNext:      a.InsertNext,
							OnAddQueue:      a.AppendQueue,
							OnReplacePlay:   func(ts []model.Track) { a.PlayTracks(ts, 0) },
							OnOpenAlbum:     a.openAlbum,
							OnOpenPlaylist:  a.openPlaylist,
						})
					})

					dock.SearchOverlay(dock.SearchOverlayOptions{
						Open:     a.searchOpen,
						Query:    a.query,
						Loading:  a.searchLoading,
						Error:    a.searchError,
						Results:  a.searchResults,
						OnSearch: a.SubmitSearch,
						OnPlay:   a.PlaySearchTrack,
						OnClose:  func() { a.searchOpen.Set(false) },
					})
				})

				// Main shell QueueWindow drawer (molow QueueWindow.svelte width clamp(256, 21vw, 310)).
				ui.Show(a.queueOpen, func() {
					ui.Box().Style(
						s.Width(func() float32 {
							w := a.windowWidth.Get() * 0.21
							if w < 256 {
								return 256
							}
							if w > 310 {
								return 310
							}
							return w
						}),
						s.Height(s.Fill),
						s.Shrink(0),
					).Children(func() {
						queue.Drawer(queue.DrawerOptions{
							Translucent:     false,
							Queue:           a.queueTracks,
							CurrentRef:      a.currentRef,
							IsPlaying:       a.isPlaying,
							UpNext:          a.upNextTracks,
							AutoMixEnabled:  a.autoMixEnabled,
							AutoMixLoading:  a.autoMixLoading,
							AccentColor:     a.ambientColor,
							SpectrumBands:   a.spectrumSnapshot,
							Selection:       a.queueSelection,
							OnPlayIndex:     a.PlayQueueIndex,
							OnMoveQueue:     a.MoveQueue,
							OnMoveGroup:     a.MoveQueueGroup,
							OnRemoveRefs:    a.RemoveQueueRefs,
							OnClearQueue:    a.ClearQueue,
							OnToggleAutoMix: func(on bool) {
								if on {
									a.lastUpNext = ""
									a.loadUpNextFor(a.currentTrack.Peek())
								}
							},
							OnPlayUpNext: a.PlayUpNext,
							OnClose:      func() { a.queueOpen.Set(false) },
						})
					})
				})
			})

			// Bottom Dock.
			dock.View(&dock.State{
				WindowWidth:    a.windowWidth,
				Track:          a.currentTrack,
				HasTrack:       a.hasTrack,
				IsPlaying:      a.isPlaying,
				IsBuffering:    a.isBuffering,
				IsFavorite:     a.isFavorite,
				Shuffled:       a.shuffled,
				RepeatMode:     a.repeatMode,
				QueueOpen:      a.queueOpen,
				QueueLen:       a.queueLen,
				SourceLabel:    a.sourceLabel,
				PosSec:         a.posSec,
				DurSec:         a.durSec,
				DurMax:         a.durMax.Get,
				Volume:         a.volume,
				Muted:          a.muted,
				OnTogglePlay:   a.TogglePlayPause,
				OnNext:         a.NextTrack,
				OnPrev:         a.PrevTrack,
				OnShuffle:      a.ToggleShuffle,
				OnRepeat:       a.CycleRepeat,
				OnFavorite:     a.ToggleFavorite,
				OnSeek:         a.SeekTo,
				OnVolume:       a.SetVolume,
				OnToggleMute:   a.ToggleMute,
				OnOpenPlayer:   func() { a.playerOpen.Set(true) },
				OnToggleQueue:  func() { a.queueOpen.Set(!a.queueOpen.Peek()) },
				OnOpenLyrics:   func() { a.lyricsOpen.Set(true); a.playerOpen.Set(true) },
				OnOpenEffects:  func() { a.effectsNotice.Set(true) },
				OnOpenSettings: func() { a.settingsOpen.Set(true) },
			})
		})

		// Full-screen AlbumPlayer sheet overlay.
		player.View(&player.State{
			Open:             a.playerOpen,
			Track:            a.currentTrack,
			HasTrack:         a.hasTrack,
			IsPlaying:        a.isPlaying,
			IsBuffering:      a.isBuffering,
			IsFavorite:       a.isFavorite,
			Shuffled:         a.shuffled,
			RepeatMode:       a.repeatMode,
			SourceLabel:      a.sourceLabel,
			PlayError:        a.playError,
			PosSec:           a.posSec,
			DurSec:           a.durSec,
			DurMax:           a.durMax.Get,
			CoverBitmap:      a.coverBitmap,
			PrevCoverBitmap:  a.prevCoverBitmap,
			AmbientColor:     a.ambientColor,
			LyricsOpen:       a.lyricsOpen,
			QueueOpen:        a.playerQueue,
			TranslateEnabled: a.translateOn,
			ShaderEnabled:    a.shaderEnabled,
			VisualizerStyle:  a.visualizerStyle,
			NoLyricsBehavior: a.noLyricsBehavior,
			LyricsEmpty:      a.lyricsEmpty,
			LyricsLoading:    a.lyricsLoading,
			SpectrumBands:    a.spectrumSnapshot,
			LyricsSlot: func() {
				uilyrics.View(&uilyrics.State{
					Doc:              a.lyricsDoc,
					PreviewDoc:       a.lyricsPreview,
					Loading:          a.lyricsLoading,
					TranslateVisible: a.translateOn,
					TrackRef:         a.currentRef,
					PosMs:            a.posMs,
					IsPlaying:        a.isPlaying,
					QueueVisible:     a.playerQueue,
					OnSeekMs:         func(ms int64) { a.SeekTo(float64(ms) / 1000.0) },
				})
			},
			QueueSlot: func() {
				queue.Drawer(queue.DrawerOptions{
					Translucent:    true,
					Queue:          a.queueTracks,
					CurrentRef:     a.currentRef,
					IsPlaying:      a.isPlaying,
					UpNext:         a.upNextTracks,
					AutoMixEnabled: a.autoMixEnabled,
					AutoMixLoading: a.autoMixLoading,
					AccentColor:    a.ambientColor,
					SpectrumBands:  a.spectrumSnapshot,
					Selection:      a.queueSelection,
					OnPlayIndex:    a.PlayQueueIndex,
					OnMoveQueue:    a.MoveQueue,
					OnMoveGroup:    a.MoveQueueGroup,
					OnRemoveRefs:   a.RemoveQueueRefs,
					OnClearQueue:   a.ClearQueue,
					OnPlayUpNext:   a.PlayUpNext,
					OnClose:        func() { a.playerQueue.Set(false) },
				})
			},
			OnClose:        func() { a.playerOpen.Set(false) },
			OnTogglePlay:   a.TogglePlayPause,
			OnNext:         a.NextTrack,
			OnPrev:         a.PrevTrack,
			OnShuffle:      a.ToggleShuffle,
			OnRepeat:       a.CycleRepeat,
			OnFavorite:     a.ToggleFavorite,
			OnSeek:         a.SeekTo,
			OnToggleLyrics: func() { a.lyricsOpen.Set(!a.lyricsOpen.Peek()) },
			OnToggleQueue:  func() { a.playerQueue.Set(!a.playerQueue.Peek()) },
			OnToggleTrans:  func() { a.translateOn.Set(!a.translateOn.Peek()) },
			OnSwitchLyrics: func() { a.switchOpen.Set(true) },
			OnOpenEffects:  func() { a.effectsNotice.Set(true) },
			OnOpenSettings: func() { a.settingsOpen.Set(true) },
		})

		// Modals & CommandPalette.
		dock.CommandPalette(dock.CommandPaletteOptions{
			Open:        a.paletteOpen,
			Mode:        a.paletteMode,
			Query:       a.paletteQuery,
			Queue:       a.queueTracks,
			YTMResults:  a.paletteResults,
			OnSearchYTM: a.SearchPaletteYTM,
			OnPlayTrack: func(tr model.Track) { a.PlayTracks([]model.Track{tr}, 0) },
		})

		uilyrics.SwitchLyricsModal(uilyrics.SwitchModalOptions{
			Open:       a.switchOpen,
			Rows:       a.switchRows,
			Previewing: a.switchPreviewId,
			OnPreview:  func(doc *lyr.Document, _ string) { a.lyricsPreview.Set(doc) },
			OnApply: func(row uilyrics.ProviderRow) {
				if row.Doc != nil {
					a.lyricsDoc.Set(row.Doc)
				}
				a.lyricsPreview.Set(nil)
			},
		})

		a.renderSettingsDialog()
		a.renderEffectsNotice()
	})
}

func (a *playerApp) registerShortcuts() {
	ui.Shortcut(ui.Cmd, ui.KeyP, func() {
		a.paletteMode.Set(dock.PaletteQueue)
		a.paletteOpen.Set(!a.paletteOpen.Peek())
	})
	ui.Shortcut(ui.Cmd, ui.KeyF, func() {
		a.paletteMode.Set(dock.PaletteYTM)
		a.paletteOpen.Set(true)
	})
	ui.Shortcut(ui.Cmd, ui.KeyK, func() {
		a.searchOpen.Set(true)
	})
	ui.Shortcut(ui.Cmd, ui.KeyI, func() {
		a.settingsOpen.Set(!a.settingsOpen.Peek())
	})
	ui.Shortcut(ui.Cmd, ui.KeyE, func() {
		a.effectsNotice.Set(true)
	})
	ui.Shortcut(0, ui.KeySpace, func() {
		if !a.settingsOpen.Peek() && !a.paletteOpen.Peek() && !a.searchOpen.Peek() && a.hasTrack.Peek() {
			a.TogglePlayPause()
		}
	})
	ui.Shortcut(0, ui.KeyQ, func() {
		if a.searchOpen.Peek() || a.paletteOpen.Peek() || a.settingsOpen.Peek() {
			return
		}
		if a.playerOpen.Peek() {
			a.playerQueue.Set(!a.playerQueue.Peek())
		} else {
			a.queueOpen.Set(!a.queueOpen.Peek())
		}
	})
	ui.Shortcut(0, ui.KeyA, func() {
		if !a.searchOpen.Peek() && !a.paletteOpen.Peek() && !a.settingsOpen.Peek() {
			a.playerOpen.Set(!a.playerOpen.Peek())
		}
	})
	ui.Shortcut(0, ui.KeyC, func() {
		if a.playerOpen.Peek() && !a.searchOpen.Peek() && !a.paletteOpen.Peek() {
			a.lyricsOpen.Set(!a.lyricsOpen.Peek())
		}
	})
	ui.Shortcut(0, ui.KeyT, func() {
		if a.playerOpen.Peek() && !a.searchOpen.Peek() && !a.paletteOpen.Peek() {
			a.translateOn.Set(!a.translateOn.Peek())
		}
	})
	ui.Shortcut(0, ui.KeyM, func() {
		if !a.searchOpen.Peek() && !a.paletteOpen.Peek() && !a.settingsOpen.Peek() {
			a.ToggleMute()
		}
	})
	ui.Shortcut(0, ui.KeyS, func() {
		if !a.searchOpen.Peek() && !a.paletteOpen.Peek() && !a.settingsOpen.Peek() {
			a.ToggleShuffle()
		}
	})
	ui.Shortcut(0, ui.KeyL, func() {
		if !a.searchOpen.Peek() && !a.paletteOpen.Peek() && !a.settingsOpen.Peek() {
			a.CycleRepeat()
		}
	})
	ui.Shortcut(0, ui.KeyEscape, func() {
		switch {
		case a.switchOpen.Peek():
			a.switchOpen.Set(false)
		case a.effectsNotice.Peek():
			a.effectsNotice.Set(false)
		case a.settingsOpen.Peek():
			a.settingsOpen.Set(false)
		case a.paletteOpen.Peek():
			a.paletteOpen.Set(false)
		case a.searchOpen.Peek():
			a.searchOpen.Set(false)
		case a.queueSelection.Count() > 0:
			a.queueSelection.Clear()
		case a.playerOpen.Peek():
			a.playerOpen.Set(false)
		case a.collectionOpen.Peek():
			a.collectionOpen.Set(false)
		}
	})
}

func (a *playerApp) renderSettingsDialog() {
	ui.Dialog(a.settingsOpen, func(panel ui.Element) {
		panel.Style(
			s.Width(s.Fill),
			s.MaxWidth(400),
			s.Background(theme.Colors.Bg),
			s.BorderColor(theme.Colors.Line),
			s.Padding(18),
			s.Gap(12),
			s.Radius(12),
		)
		ui.Text("Monochrome Server & Verification").Style(s.Font("Figtree"), s.FontSize(15), s.FontWeight(s.Semibold), s.TextColor(theme.Colors.Fg))

		ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
			ui.Text("Server URL").Style(s.FontSize(12), s.TextColor(theme.Colors.Muted))
			ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
				ui.TextInput(a.serverInput).
					Placeholder(monochrome.DefaultServer).
					OnSubmit(a.SaveServerURL).
					Label("Monochrome server URL").
					Style(s.Grow(1))
				ui.PrimaryButton("Save").
					Disabled(a.settingsBusy).
					OnClick(a.SaveServerURL)
			})
		})

		ui.Column().Style(s.Width(s.Fill), s.Gap(8), s.Padding(10), s.Radius(theme.RadiusLG), s.Background(theme.Colors.BgDark), s.BorderWidth(1), s.BorderColor(theme.Colors.Line)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center), s.Gap(8)).Children(func() {
				ui.Text("Stream verification").Style(s.FontSize(13), s.FontWeight(s.Medium), s.TextColor(theme.Colors.Fg))
				ui.Button("Open check").OnClick(a.startChallengeWebView)
			})
			ui.Text("Official Monochrome servers require a quick Turnstile check for priority FLAC streaming. When unavailable, KaSaW falls back to YouTube Music audio.").Style(s.FontSize(12), s.TextColor(theme.Colors.Muted))
			ui.Show(func() bool { return a.challengeWV.Get() != nil }, func() {
				ui.Box().Style(s.Width(s.Fill), s.Height(90), s.Radius(theme.RadiusLG), s.Overflow(s.Clip), s.BorderWidth(1), s.BorderColor(theme.Colors.Line)).Children(func() {
					ui.WebView(ui.Untrack(a.challengeWV.Get)).Style(s.Width(s.Fill), s.Height(s.Fill))
				})
			})
		})

		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8)).Children(func() {
			ui.Text("When there's no lyrics").Style(s.FontSize(12), s.TextColor(theme.Colors.Muted))
			ui.Row().Style(s.Gap(4), s.Padding(2), s.Radius(theme.RadiusMD), s.Background(theme.Colors.BgDark), s.BorderWidth(1), s.BorderColor(theme.Colors.Line)).Children(func() {
				for _, opt := range []struct {
					value string
					label string
				}{
					{"stay", "Stay in place"},
					{"center", "Center"},
				} {
					o := opt
					ui.ButtonBase().
						Label(o.label).
						OnClick(func() { a.noLyricsBehavior.Set(o.value) }).
						Style(
							s.Height(26),
							s.Padding(0, 10),
							s.Radius(theme.RadiusSM),
							s.Align(s.Center),
							s.Justify(s.Center),
							s.Cursor(s.CursorPointer),
							s.Background(func() s.Color {
								if a.noLyricsBehavior.Get() == o.value {
									return theme.Colors.Selected
								}
								return s.Transparent
							}),
							ui.Animate(theme.DockBtnTransition),
						).
						Children(func() {
							ui.Text(o.label).Style(
								s.FontSize(11),
								s.FontWeight(s.Medium),
								s.TextColor(func() s.Color {
									if a.noLyricsBehavior.Get() == o.value {
										return theme.Colors.Fg
									}
									return theme.Colors.Muted
								}),
							)
						})
				}
			})
		})

		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8)).Children(func() {
			ui.Text("Album player visualizer").Style(s.FontSize(12), s.TextColor(theme.Colors.Muted))
			ui.Row().Style(s.Gap(4), s.Padding(2), s.Radius(theme.RadiusMD), s.Background(theme.Colors.BgDark), s.BorderWidth(1), s.BorderColor(theme.Colors.Line)).Children(func() {
				for _, opt := range []struct {
					value string
					label string
				}{
					{"full", "Full"},
					{"minimal", "Minimal"},
					{"off", "Off"},
				} {
					o := opt
					ui.ButtonBase().
						Label("Visualizer " + o.label).
						OnClick(func() { a.SetVisualizerStyle(o.value) }).
						Style(
							s.Height(26),
							s.Padding(0, 10),
							s.Radius(theme.RadiusSM),
							s.Align(s.Center),
							s.Justify(s.Center),
							s.Cursor(s.CursorPointer),
							s.Background(func() s.Color {
								if a.visualizerStyle.Get() == o.value {
									return theme.Colors.Selected
								}
								return s.Transparent
							}),
							ui.Animate(theme.DockBtnTransition),
						).
						Children(func() {
							ui.Text(o.label).Style(
								s.FontSize(11),
								s.FontWeight(s.Medium),
								s.TextColor(func() s.Color {
									if a.visualizerStyle.Get() == o.value {
										return theme.Colors.Fg
									}
									return theme.Colors.Muted
								}),
							)
						})
				}
			})
		})

		ui.Show(func() bool { return a.settingsStatus.Get() != "" }, func() {
			ui.Text(a.settingsStatus).Style(s.FontSize(12), s.TextColor(theme.Colors.Muted))
		})

		ui.Row().Style(s.Width(s.Fill), s.Justify(s.End)).Children(func() {
			ui.Button("Close").OnClick(func() { a.settingsOpen.Set(false) })
		})
	})
}

func (a *playerApp) renderEffectsNotice() {
	ui.Dialog(a.effectsNotice, func(panel ui.Element) {
		panel.Style(s.Width(s.Fill), s.MaxWidth(380), s.Background(theme.Colors.Bg), s.BorderColor(theme.Colors.Line), s.Padding(18), s.Gap(10), s.Radius(12))
		ui.Text("Effects Window").Style(s.Font("Figtree"), s.FontSize(15), s.FontWeight(s.Semibold), s.TextColor(theme.Colors.Fg))
		ui.Text("Bundled Lua DSP effects (compressor, delay, eq20, lowpass, tremolo) and 6 EQ presets are loaded. The separate native Effects window is scheduled for Phase 6.").Style(s.FontSize(12), s.TextColor(theme.Colors.Muted))
		ui.Row().Style(s.Width(s.Fill), s.Justify(s.End)).Children(func() {
			ui.Button("Close").OnClick(func() { a.effectsNotice.Set(false) })
		})
	})
}
