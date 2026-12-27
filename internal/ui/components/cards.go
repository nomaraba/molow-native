package components

import (
	"strconv"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"kasaw/internal/model"
	"kasaw/internal/ui/theme"
)

// TrackTile renders molow's 44px compact horizontal track tile (optional 1-based rank).
func TrackTile(tr model.Track, rank int, width float32, onPlay func(), onArtist func()) ui.Element {
	if width <= 0 {
		width = 200
	}
	btn := ui.ButtonBase().
		Label(tr.Title + " by " + tr.Artist).
		Style(
			s.Width(width),
			s.Height(44),
			s.Padding(0, 8, 0, 6),
			s.Gap(10),
			s.Radius(theme.RadiusLG),
			s.Align(s.Center),
			s.Justify(s.Start),
			s.Cursor(s.CursorPointer),
			s.Hover(s.Background(theme.Colors.Hover)),
			s.Pressed(s.Scale(0.97)),
			s.FocusVisible(s.BorderWidth(2), s.BorderColor(theme.Colors.Accent)),
			ui.Animate(theme.CardTileTransition),
		)
	btn.OnClick(attachShelfDrag(btn, onPlay))
	return btn.Children(func() {
			if rank > 0 {
				rankColor := theme.Colors.Muted
				if rank <= 3 {
					rankColor = theme.Colors.Fg
				}
				ui.Text(strconv.Itoa(rank)).Style(
					s.Width(16),
					s.FontSize(11),
					s.FontWeight(s.Semibold),
					s.TextColor(rankColor),
					s.TextAlign(s.End),
					s.Shrink(0),
				)
			}
			Cover(tr.BestImage(), 40, theme.RadiusSM, false)
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
				ui.Text(tr.Title).Style(
					s.Font("Figtree"),
					s.FontSize(12),
					s.FontWeight(s.Bold),
					s.TextColor(theme.Colors.Fg),
					s.SingleLine(true),
				)
				if tr.Artist != "" {
					if onArtist != nil && tr.ArtistID != "" {
						ui.Text(tr.Artist).Style(
							s.FontSize(10),
							s.TextColor(theme.Colors.Muted),
							s.SingleLine(true),
							s.Hover(s.TextColor(theme.Colors.Fg)),
						)
					} else {
						ui.Text(tr.Artist).Style(
							s.FontSize(10),
							s.TextColor(theme.Colors.Muted),
							s.SingleLine(true),
						)
					}
				}
			})
		})
}

// SpeedTile renders molow's 168x168 square speed-dial tile with bottom gradient scrim.
func SpeedTile(title, imageURL string, isCollection bool, onClick func()) ui.Element {
	hovered := ui.NewSignal(false)
	tile := ui.ButtonBase().
		Label(title).
		Style(
			s.Width(168),
			s.Height(168),
			s.Radius(theme.RadiusLG),
			s.Background(theme.Colors.Surface),
			s.Overflow(s.Clip),
			s.Cursor(s.CursorPointer),
			s.Pressed(s.Scale(0.97)),
			s.FocusVisible(s.BorderWidth(2), s.BorderColor(theme.Colors.Accent)),
			ui.Animate(theme.CardTileTransition),
		)
	tile.OnClick(attachShelfDrag(tile, onClick))
	tile.OnHover(func(in bool) { hovered.Set(in) })

	return tile.Children(func() {
		ui.Box().Style(s.Position(s.Absolute), s.Insets(0)).Children(func() {
			CoverFill(imageURL, theme.RadiusLG, 360)
		})
		ui.Box().Style(
			s.Position(s.Absolute),
			s.Left(0),
			s.Right(0),
			s.Bottom(0),
			s.Height(64),
			ui.GradientFill(ui.LinearGradient{
				From:  s.Transparent,
				To:    s.RGBA(0, 0, 0, 0.72),
				Angle: 180,
			}),
		)
		ui.Row().Style(
			s.Position(s.Absolute),
			s.Left(10),
			s.Right(10),
			s.Bottom(8),
			s.Align(s.Center),
			s.Gap(4),
		).Children(func() {
			ui.Text(title).Style(
				s.Grow(1),
				s.MinWidth(0),
				s.Font("Figtree"),
				s.FontSize(12),
				s.FontWeight(s.Semibold),
				s.TextColor(s.Hex("#ffffff")),
				s.SingleLine(true),
			)
			if isCollection {
				ui.Icon(theme.IconChevronRight).Style(s.Width(12), s.Height(12), s.TextColor(s.Hex("#ffffff")))
			}
		})
		ui.Box().Style(s.Position(s.Absolute), s.Right(8), s.Bottom(8)).Children(func() {
			CardPlayButton("Play "+title, hovered.Get, onClick)
		})
	})
}

// AlbumCard renders molow's 178px HomePage album card (166x175 cover).
func AlbumCard(alb model.Album, onOpen func(), onPlay func()) ui.Element {
	hovered := ui.NewSignal(false)
	card := ui.ButtonBase().
		Label(alb.Name).
		Style(
			s.Width(178),
			s.Padding(6),
			s.Radius(12),
			s.Direction(s.Vertical),
			s.Gap(6),
			s.Align(s.Start),
			s.Cursor(s.CursorPointer),
			s.Hover(s.Background(theme.Colors.Hover)),
			s.Pressed(s.Scale(0.97)),
			s.FocusVisible(s.BorderWidth(2), s.BorderColor(theme.Colors.Accent)),
			ui.Animate(theme.CardTileTransition),
		)
	card.OnClick(attachShelfDrag(card, onOpen))
	card.OnHover(func(in bool) { hovered.Set(in) })

	return card.Children(func() {
		ui.Box().Style(s.Width(166), s.Height(175), s.Radius(theme.RadiusLG), s.Overflow(s.Clip)).Children(func() {
			CoverFill(alb.ImageURL, theme.RadiusLG, 360)
			if onPlay != nil {
				ui.Box().Style(s.Position(s.Absolute), s.Right(8), s.Bottom(8)).Children(func() {
					CardPlayButton("Play "+alb.Name, hovered.Get, onPlay)
				})
			}
		})
		ui.Column().Style(s.Width(s.Fill), s.Gap(2)).Children(func() {
			ui.Text(alb.Name).Style(
				s.Font("Figtree"),
				s.FontSize(16),
				s.FontWeight(s.Bold),
				s.TextColor(theme.Colors.Fg),
				s.SingleLine(true),
			)
			sub := alb.Artist
			if alb.Year > 0 {
				yr := strconv.Itoa(alb.Year)
				if sub != "" {
					sub += " · " + yr
				} else {
					sub = yr
				}
			}
			if sub != "" {
				ui.Text(sub).Style(s.FontSize(12), s.TextColor(theme.Colors.Muted), s.SingleLine(true))
			}
		})
	})
}

// BigArtistCard renders molow's 182px circular artist card (166px avatar).
func BigArtistCard(art model.Artist, onOpen func()) ui.Element {
	card := ui.ButtonBase().
		Label(art.Name).
		Style(
			s.Width(182),
			s.Padding(8),
			s.Radius(12),
			s.Direction(s.Vertical),
			s.Align(s.Center),
			s.Gap(10),
			s.Cursor(s.CursorPointer),
			s.Hover(s.Background(theme.Colors.Hover)),
			s.Pressed(s.Scale(0.97)),
			s.FocusVisible(s.BorderWidth(2), s.BorderColor(theme.Colors.Accent)),
			ui.Animate(theme.CardTileTransition),
		)
	card.OnClick(attachShelfDrag(card, onOpen))
	return card.Children(func() {
			Cover(art.ImageURL, 166, 83, true)
			ui.Column().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(2)).Children(func() {
				ui.Text(art.Name).Style(
					s.Font("Figtree"),
					s.FontSize(15),
					s.FontWeight(s.Bold),
					s.TextColor(theme.Colors.Fg),
					s.SingleLine(true),
				)
				if art.Subscribers != "" {
					ui.Text(art.Subscribers).Style(s.FontSize(12), s.TextColor(theme.Colors.Muted), s.SingleLine(true))
				}
			})
		})
}
