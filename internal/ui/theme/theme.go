// Package theme holds KaSaW's molow color tokens, Figtree font registration,
// MyGo theme builder, and ambient cover-color sampling.
package theme

import (
	"image"
	"sync"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"kasaw/assets/fonts"
)

// Colors holds the exact palette tokens from github.com/dlcuy22/molow/frontend/src/app.css.
var Colors = struct {
	BgDark      s.Color
	Bg          s.Color
	Surface     s.Color
	RowActive   s.Color
	Hover       s.Color
	Selected    s.Color
	Fg          s.Color
	Muted       s.Color
	MutedSub    s.Color
	Line        s.Color
	Accent      s.Color
	AccentHov   s.Color
	AccentTxt   s.Color
	Focus       s.Color
	Danger      s.Color
	Track       s.Color
	Disabled    s.Color
	MeterGreen  s.Color
	MeterYellow s.Color
	MeterRed    s.Color
	CoverEdge   s.Color
}{
	BgDark:      s.Hex("#131315"), // hsl(240 5% 7.8%)
	Bg:          s.Hex("#1d1d20"), // hsl(240 4.9% 12%)
	Surface:     s.Hex("#2f2f32"), // hsl(240 3.1% 19%)
	RowActive:   s.Hex("#2b2b33"),
	Hover:       s.RGBA(242, 240, 234, 0.04),
	Selected:    s.Hex("#434347"), // hsl(240 2.9% 27.1%)
	Fg:          s.Hex("#f2f0ea"), // hsl(45 23.5% 93.3%)
	Muted:       s.Hex("#b0ada4"), // hsl(42.9 8.1% 66.3%)
	MutedSub:    s.Hex("#8e8e99"),
	Line:        s.Hex("#454548"), // hsl(240 2.1% 27.6%)
	Accent:      s.Hex("#3688e4"), // hsl(212.9 76.4% 55.1%)
	AccentHov:   s.Hex("#589fe9"),
	AccentTxt:   s.Hex("#131315"),
	Focus:       s.Hex("#648dc2"), // hsl(214.2 42.9% 57.5%)
	Danger:      s.Hex("#c44436"), // hsl(6.3 56.8% 49%)
	Track:       s.Hex("#454548"), // hsl(240 2.1% 27.6%)
	Disabled:    s.Hex("#6e6e72"), // hsl(240 1.8% 43.9%)
	MeterGreen:  s.Hex("#6ac555"), // hsl(112.6 49.3% 55.1%)
	MeterYellow: s.Hex("#e7c34b"), // hsl(46.5 75.7% 59.6%)
	MeterRed:    s.Hex("#d94b4b"), // hsl(0 65.1% 57.3%)
	CoverEdge:   s.RGBA(255, 255, 255, 0.10),
}

// DefaultAmbientTint is the muted slate tint shown before artwork loads.
var DefaultAmbientTint = s.Hex("#202026")

var registerFontsOnce sync.Once

// RegisterFonts registers embedded Figtree faces (400-700) and Noto Sans JP (500) once per process.
func RegisterFonts() {
	registerFontsOnce.Do(func() {
		for _, data := range fonts.All() {
			_ = ui.RegisterFont(data, "Figtree")
		}
		if len(fonts.NotoSansJPMedium) > 0 {
			_ = ui.RegisterFont(fonts.NotoSansJPMedium, "Noto Sans JP")
		}
	})
}

// NewTheme returns KaSaW's dark MyGo theme using molow's palette tokens.
func NewTheme() *ui.Theme {
	t := ui.DarkTheme()
	t.Background = Colors.BgDark
	t.Surface = Colors.Bg
	t.SurfaceHover = Colors.Hover
	t.SurfacePressed = Colors.Surface
	t.Border = Colors.Line
	t.BorderStrong = Colors.Track
	t.Text = Colors.Fg
	t.TextMuted = Colors.Muted
	t.Accent = Colors.Accent
	t.AccentHover = Colors.AccentHov
	t.AccentPressed = Colors.Accent
	t.AccentText = Colors.AccentTxt
	t.Danger = Colors.Danger
	t.Selection = s.RGBA(54, 136, 228, 0.30)
	t.Focus = s.RGBA(100, 141, 194, 0.85)
	t.Scrollbar = s.RGBA(242, 240, 234, 0.25)
	t.Radius = 8
	t.Spacing = 4
	return t
}

// SampleAmbientColor extracts a darkened cover tint so the player backdrop
// echoes the artwork without reducing text contrast below WCAG AA.
func SampleAmbientColor(img image.Image) s.Color {
	if img == nil {
		return DefaultAmbientTint
	}
	b := img.Bounds()
	if b.Empty() {
		return DefaultAmbientTint
	}
	const grid = 12
	var sumR, sumG, sumB, weightSum uint64
	stepX := max(1, b.Dx()/grid)
	stepY := max(1, b.Dy()/grid)
	for y := b.Min.Y; y < b.Max.Y; y += stepY {
		for x := b.Min.X; x < b.Max.X; x += stepX {
			r, g, bl, a := img.At(x, y).RGBA()
			if a == 0 {
				continue
			}
			r8, g8, b8 := r>>8, g>>8, bl>>8
			mx := max(r8, max(g8, b8))
			mn := min(r8, min(g8, b8))
			w := uint64(1 + (mx - mn)/16)
			sumR += uint64(r8) * w
			sumG += uint64(g8) * w
			sumB += uint64(b8) * w
			weightSum += w
		}
	}
	if weightSum == 0 {
		return DefaultAmbientTint
	}
	avgR := uint8(sumR / weightSum)
	avgG := uint8(sumG / weightSum)
	avgB := uint8(sumB / weightSum)
	return Colors.BgDark.Mix(s.RGB(avgR, avgG, avgB), 0.28)
}
