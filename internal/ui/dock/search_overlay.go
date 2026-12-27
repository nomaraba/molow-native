package dock

import (
	"strconv"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"kasaw/internal/model"
	"kasaw/internal/ui/components"
	"kasaw/internal/ui/theme"
)

// SearchOverlayOptions configures molow's anchored 380px SearchOverlay dropdown.
type SearchOverlayOptions struct {
	Open    *ui.Signal[bool]
	Query   *ui.Signal[string]
	Loading *ui.Signal[bool]
	Error   *ui.Signal[string]
	Results *ui.Signal[[]model.Track]
	OnSearch func()
	OnPlay   func(index int)
	OnClose  func()
}

// SearchOverlay renders molow's anchored 380px search popover (52px header, 254px results).
func SearchOverlay(opts SearchOverlayOptions) {
	var sf *ui.TextInputElement

	ui.Show(opts.Open, func() {
		ui.Column().Style(
			s.Position(s.Absolute),
			s.Left(12),
			s.Top(16),
			s.Width(380),
			s.Radius(theme.RadiusLG),
			s.Background(theme.Colors.Surface),
			s.BorderWidth(1),
			s.BorderColor(theme.Colors.Line),
			s.Shadow(theme.ShadowMenu[0], theme.ShadowMenu[1:]...),
			s.Overflow(s.Clip),
			s.ZIndex(40),
		).Children(func() {
			ui.Row().Style(
				s.Width(s.Fill),
				s.Height(52),
				s.Padding(0, 14),
				s.Gap(10),
				s.Align(s.Center),
				s.BorderWidth(0, 0, 1, 0),
				s.BorderColor(theme.Colors.Line),
			).Children(func() {
				sf = ui.SearchField(opts.Query).
					Placeholder("Search YTM or Monochrome...").
					OnSubmit(opts.OnSearch)
				sf.Label("Search tracks").Style(
					s.Grow(1),
					s.FontSize(14),
					s.TextColor(theme.Colors.Fg),
					s.Background(s.Transparent),
					s.BorderWidth(0),
				)
				ui.ButtonBase().Label("Close search").OnClick(opts.OnClose).
					Style(s.Padding(2, 6), s.Radius(4), s.Background(theme.Colors.Bg), s.Cursor(s.CursorPointer)).
					Children(func() {
						ui.Text("Esc").Style(s.FontSize(10), s.TextColor(theme.Colors.Muted))
					})
			})
			ui.AfterFrame(func() {
				if sf != nil {
					sf.Focus()
				}
			})

			ui.Box().Style(s.Width(s.Fill), s.Height(254), s.Padding(8)).Children(func() {
				ui.Show(opts.Loading, func() {
					ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
						components.LoadingSpinner(22)
					})
				}, func() {
					ui.Show(func() bool { return opts.Error.Get() != "" }, func() {
						ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Padding(12)).Children(func() {
							ui.Text(opts.Error).Style(s.FontSize(12), s.TextColor(theme.Colors.Danger), s.TextAlign(s.Center))
						})
					}, func() {
						ui.Show(func() bool { return len(opts.Results.Get()) == 0 }, func() {
							ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
								ui.Text("Type a song or artist and press Enter").Style(s.FontSize(12), s.TextColor(theme.Colors.Muted))
							})
						}, func() {
							sScroll := ui.NewScrollState()
							sWrap := ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill))
							sWrap.Children(func() {
								sScroller := ui.ScrollView().TrackScroll(sScroll).ScrollbarAxes(false, false).Style(s.Width(s.Fill), s.Height(s.Fill))
								sScroller.Children(func() {
								ui.Column().Style(s.Width(s.Fill), s.Gap(2)).Children(func() {
									ui.For(opts.Results, func(tr model.Track) string { return tr.Ref }, func(tr model.Track) {
										ui.ButtonBase().
											Label(tr.Title + " by " + tr.Artist).
											OnClick(func() {
												for i, item := range opts.Results.Peek() {
													if item.Ref == tr.Ref && opts.OnPlay != nil {
														opts.OnPlay(i)
														return
													}
												}
											}).
											Style(
												s.Width(s.Fill),
												s.Height(44),
												s.Padding(0, 8),
												s.Gap(10),
												s.Radius(theme.RadiusMD),
												s.Align(s.Center),
												s.Justify(s.Start),
												s.Cursor(s.CursorPointer),
												s.Hover(s.Background(theme.Colors.Hover)),
											).
											Children(func() {
												components.Cover(tr.BestImage(), 32, theme.RadiusSM, false)
												ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(1)).Children(func() {
													ui.Text(tr.Title).Style(s.Font("Figtree"), s.FontSize(12), s.FontWeight(s.Medium), s.TextColor(theme.Colors.Fg), s.SingleLine(true))
													ui.Text(tr.Artist).Style(s.FontSize(10), s.TextColor(theme.Colors.Muted), s.SingleLine(true))
												})
												if d := tr.BestDuration(); d > 0 {
													ui.Text(formatDur(d)).Style(s.FontSize(10), s.TextColor(theme.Colors.Muted), s.Shrink(0))
												}
											})
									})
								})
								})
								components.CustomScrollbar(sWrap, sScroller, sScroll, nil, "Search results scroll")
							})
						})
					})
				})
			})

			ui.Row().Style(
				s.Width(s.Fill),
				s.Height(32),
				s.Padding(0, 14),
				s.Align(s.Center),
				s.BorderWidth(1, 0, 0, 0),
				s.BorderColor(theme.Colors.Line),
			).Children(func() {
				ui.Text("Enter to search/play · Esc to close").Style(s.FontSize(10), s.TextColor(theme.Colors.Muted))
			})
		})
	})
}

func formatDur(d time.Duration) string {
	total := int(d.Seconds())
	m := total / 60
	sec := total % 60
	if sec < 10 {
		return strconv.Itoa(m) + ":0" + strconv.Itoa(sec)
	}
	return strconv.Itoa(m) + ":" + strconv.Itoa(sec)
}
