package dock

import (
	"slices"
	"sort"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"kasaw/internal/model"
	"kasaw/internal/ui/components"
	"kasaw/internal/ui/theme"
)

// PaletteMode selects client-side Queue search or remote YTM search.
type PaletteMode int

const (
	PaletteQueue PaletteMode = iota
	PaletteYTM
)

// MatchQueue filters and ranks tracks using molow-style tokenized prefix matching.
func MatchQueue(tracks []model.Track, query string) []model.Track {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return append([]model.Track(nil), tracks...)
	}
	tokens := strings.Fields(q)
	type scored struct {
		tr    model.Track
		score int
	}
	var matches []scored
	for _, tr := range tracks {
		title := strings.ToLower(tr.Title)
		artist := strings.ToLower(tr.Artist)
		album := strings.ToLower(tr.Album)
		hay := title + " " + artist + " " + album

		ok := true
		score := 0
		for _, tok := range tokens {
			if !strings.Contains(hay, tok) {
				ok = false
				break
			}
			switch {
			case strings.HasPrefix(title, tok):
				score += 30
			case strings.Contains(title, " "+tok):
				score += 20
			case strings.Contains(title, tok):
				score += 12
			case strings.HasPrefix(artist, tok):
				score += 10
			default:
				score += 4
			}
		}
		if ok {
			matches = append(matches, scored{tr: tr, score: score})
		}
	}
	sort.SliceStable(matches, func(i, j int) bool {
		return matches[i].score > matches[j].score
	})
	out := make([]model.Track, len(matches))
	for i, m := range matches {
		out[i] = m.tr
	}
	return out
}

// CommandPaletteOptions configures KaSaW's modal CommandPalette (Ctrl/Cmd+P / Ctrl/Cmd+F).
type CommandPaletteOptions struct {
	Open       *ui.Signal[bool]
	Mode       *ui.Signal[PaletteMode]
	Query      *ui.Signal[string]
	Queue      *ui.Signal[[]model.Track]
	YTMResults *ui.Signal[[]model.Track]
	OnSearchYTM func(q string)
	OnPlayTrack func(tr model.Track)
}

// CommandPalette renders molow's centered max-w-xl command palette modal.
func CommandPalette(opts CommandPaletteOptions) {
	items := ui.NewMemoFunc(func() []model.Track {
		if opts.Mode.Get() == PaletteYTM {
			return opts.YTMResults.Get()
		}
		return MatchQueue(opts.Queue.Get(), opts.Query.Get())
	}, slices.Equal)

	ui.Dialog(opts.Open, func(panel ui.Element) {
		panel.Style(
			s.Width(s.Fill),
			s.MaxWidth(576),
			s.Radius(theme.RadiusMD),
			s.Background(theme.Colors.Surface),
			s.BorderWidth(1),
			s.BorderColor(theme.Colors.Line),
			s.Padding(0),
			s.Overflow(s.Clip),
		)

		ui.Row().Style(
			s.Width(s.Fill),
			s.Height(48),
			s.Padding(0, 14),
			s.Gap(10),
			s.Align(s.Center),
			s.BorderWidth(0, 0, 1, 0),
			s.BorderColor(theme.Colors.Line),
		).Children(func() {
			ui.SearchField(opts.Query).
				Placeholder("Jump in queue or search YouTube Music...").
				OnSubmit(func() {
					if opts.Mode.Peek() == PaletteYTM && opts.OnSearchYTM != nil {
						opts.OnSearchYTM(opts.Query.Peek())
						return
					}
					if list := items.Peek(); len(list) > 0 && opts.OnPlayTrack != nil {
						opts.Open.Set(false)
						opts.OnPlayTrack(list[0])
					}
				}).
				Label("Command palette query").
				Style(s.Grow(1), s.FontSize(14), s.Background(s.Transparent), s.BorderWidth(0), s.TextColor(theme.Colors.Fg))
		})

		ui.Box().Style(s.Width(s.Fill), s.Height(320), s.Padding(6)).Children(func() {
			ui.Show(func() bool { return len(items.Get()) == 0 }, func() {
				ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
					ui.Text("No matching tracks").Style(s.FontSize(12), s.TextColor(theme.Colors.Muted))
				})
			}, func() {
				pScroll := ui.NewScrollState()
				pWrap := ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill))
				pWrap.Children(func() {
					pScroller := ui.ScrollView().TrackScroll(pScroll).ScrollbarAxes(false, false).Style(s.Width(s.Fill), s.Height(s.Fill))
					pScroller.Children(func() {
					ui.Column().Style(s.Width(s.Fill), s.Gap(2)).Children(func() {
						ui.For(items, func(tr model.Track) string { return tr.Ref }, func(tr model.Track) {
							ui.ButtonBase().
								Label(tr.Title + " by " + tr.Artist).
								OnClick(func() {
									opts.Open.Set(false)
									if opts.OnPlayTrack != nil {
										opts.OnPlayTrack(tr)
									}
								}).
								Style(
									s.Width(s.Fill),
									s.Height(48),
									s.Padding(0, 10),
									s.Gap(10),
									s.Radius(theme.RadiusSM),
									s.Align(s.Center),
									s.Justify(s.Start),
									s.Cursor(s.CursorPointer),
									s.Hover(s.Background(theme.Colors.Selected)),
								).
								Children(func() {
									components.Cover(tr.BestImage(), 32, theme.RadiusSM, false)
									ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
										ui.Text(tr.Title).Style(s.Font("Figtree"), s.FontSize(14), s.TextColor(theme.Colors.Fg), s.SingleLine(true))
										ui.Text(tr.Artist).Style(s.FontSize(12), s.TextColor(theme.Colors.Muted), s.SingleLine(true))
									})
									if d := tr.BestDuration(); d > 0 {
										ui.Text(formatDur(d)).Style(s.FontSize(11), s.TextColor(theme.Colors.Muted), s.Shrink(0))
									}
								})
						})
					})
					})
					components.CustomScrollbar(pWrap, pScroller, pScroll, nil, "Command palette scroll")
				})
			})
		})
	})
}
