package lyrics

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"kasaw/internal/lyrics"
	"kasaw/internal/ui/components"
	"kasaw/internal/ui/theme"
)

// DefaultProviderOrder matches molow SwitchLyricsModal.svelte.
var DefaultProviderOrder = []string{
	"unison",
	"betterlyrics",
	"lyricsplus",
	"petitlyrics",
	"kugou",
	"lrclib",
	"native",
}

// ProviderRow represents one probed provider row inside SwitchLyricsModal.
type ProviderRow struct {
	Provider   string
	Name       string
	Status     string // "loading" | "found" | "empty" | "error"
	WordSynced bool
	LineSynced bool
	MultiAgent bool
	Active     bool
	Doc        *lyrics.Document
}

// SwitchModalOptions configures SwitchLyricsModal.
type SwitchModalOptions struct {
	Open       *ui.Signal[bool]
	Rows       *ui.Signal[[]ProviderRow]
	Previewing *ui.Signal[string]
	OnPreview  func(doc *lyrics.Document, provider string)
	OnApply    func(row ProviderRow)
	OnRetry    func(provider string)
	OnReorder  func(order []string)
}

// SwitchLyricsModal renders molow's 430px SwitchLyricsModal with provider rows,
// sync badges (W/L), reorder arrows, hold-to-preview eye button, and Apply.
func SwitchLyricsModal(opts SwitchModalOptions) {
	ui.Dialog(opts.Open, func(panel ui.Element) {
		isPreviewing := func() bool { return opts.Previewing != nil && opts.Previewing.Get() != "" }
		panel.Style(
			s.Width(s.Fill),
			s.MaxWidth(430),
			s.Padding(20),
			s.Gap(10),
			s.Radius(12),
			s.Background(func() s.Color {
				if isPreviewing() {
					return s.Transparent
				}
				return s.RGBA(47, 47, 50, 0.88)
			}),
			s.BorderWidth(1),
			s.BorderColor(func() s.Color {
				if isPreviewing() {
					return s.Transparent
				}
				return theme.Colors.Line
			}),
		)

		ui.Show(func() bool { return !isPreviewing() }, func() {
			ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center)).Children(func() {
				ui.Text("Switch lyrics").Style(s.Font("Figtree"), s.FontSize(16), s.FontWeight(s.Bold), s.TextColor(theme.Colors.Fg))
				ui.ButtonBase().Label("Close switch lyrics").OnClick(func() { opts.Open.Set(false) }).
					Style(s.Width(28), s.Height(28), s.Radius(6), s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer), s.Hover(s.Background(theme.Colors.Hover))).
					Children(func() {
						ui.Icon(theme.IconClose).Style(s.Width(14), s.Height(14), s.TextColor(theme.Colors.Muted))
					})
			})
		})

		ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
			ui.For(opts.Rows, func(r ProviderRow) string { return r.Provider }, func(row ProviderRow) {
				showRow := func() bool {
					return !isPreviewing() || opts.Previewing.Get() == row.Provider
				}
				ui.Show(showRow, func() {
					ui.Row().Style(
						s.Width(s.Fill),
						s.Padding(8, 8),
						s.Gap(8),
						s.Radius(theme.RadiusLG),
						s.Align(s.Center),
						s.Background(func() s.Color {
							if row.Active {
								return s.RGBA(242, 240, 234, 0.14)
							}
							if isPreviewing() {
								return s.RGBA(47, 47, 50, 0.85)
							}
							return s.Transparent
						}),
					).Children(func() {
						ui.Icon(theme.IconGrip).Style(s.Width(16), s.Height(16), s.TextColor(theme.Colors.MutedSub), s.Shrink(0))

						switch row.Status {
						case "loading":
							components.LoadingSpinner(14)
						case "found":
							ui.Icon(theme.IconCheck).Style(s.Width(14), s.Height(14), s.TextColor(theme.Colors.MeterGreen), s.Shrink(0))
						case "error":
							ui.ButtonBase().Label("Retry " + row.Name).OnClick(func() {
								if opts.OnRetry != nil {
									opts.OnRetry(row.Provider)
								}
							}).Style(s.Cursor(s.CursorPointer)).Children(func() {
								ui.Icon(theme.IconWarning).Style(s.Width(14), s.Height(14), s.TextColor(theme.Colors.Danger))
							})
						default:
							ui.Icon(theme.IconClose).Style(s.Width(14), s.Height(14), s.TextColor(theme.Colors.MutedSub), s.Shrink(0))
						}

						badge := "—"
						if row.WordSynced {
							badge = "W"
						} else if row.LineSynced {
							badge = "L"
						}
						ui.Box().Style(
							s.Height(20),
							s.MinWidth(22),
							s.Padding(0, 5),
							s.Radius(4),
							s.Background(s.RGBA(242, 240, 234, 0.12)),
							s.Align(s.Center),
							s.Justify(s.Center),
							s.Shrink(0),
						).Children(func() {
							ui.Text(badge).Style(s.FontSize(11), s.FontWeight(s.Semibold), s.TextColor(theme.Colors.Fg))
						})

						ui.Text(row.Name).Style(s.Grow(1), s.MinWidth(0), s.FontSize(13), s.FontWeight(s.Medium), s.TextColor(theme.Colors.Fg), s.SingleLine(true))

						if row.Status == "found" && row.Doc != nil {
							eye := ui.ButtonBase().
								Label("Preview " + row.Name).
								Tooltip("Hold to preview").
								Style(s.Width(28), s.Height(28), s.Radius(6), s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer), s.Hover(s.Background(theme.Colors.Hover)))
							eye.OnPointer(func(ev ui.PointerEvent) {
								if opts.OnPreview == nil {
									return
								}
								switch ev.Kind {
								case ui.PointerPress:
									if opts.Previewing != nil {
										opts.Previewing.Set(row.Provider)
									}
									opts.OnPreview(row.Doc, row.Provider)
								case ui.PointerRelease, ui.PointerCancel:
									if opts.Previewing != nil {
										opts.Previewing.Set("")
									}
									opts.OnPreview(nil, "")
								}
							})
							eye.Children(func() {
								ui.Icon(theme.IconEye).Style(s.Width(16), s.Height(16), s.TextColor(theme.Colors.Fg))
							})

							ui.ButtonBase().
								Label("Apply " + row.Name).
								OnClick(func() {
									if opts.OnApply != nil {
										opts.OnApply(row)
									}
									opts.Open.Set(false)
								}).
								Style(s.Width(28), s.Height(28), s.Radius(6), s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer), s.Hover(s.Background(theme.Colors.Hover))).
								Children(func() {
									ui.Icon(theme.IconCheck).Style(s.Width(16), s.Height(16), s.TextColor(theme.Colors.Accent))
								})
						}
					})
				})
			})
		})
	})
}
