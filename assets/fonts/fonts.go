// Package fonts embeds static Figtree Latin faces (400, 500, 600, 700) and
// Noto Sans JP (500) for CJK lyric rendering.
package fonts

import _ "embed"

// Figtree Latin faces.
var (
	//go:embed figtree-400.ttf
	Regular []byte
	//go:embed figtree-500.ttf
	Medium []byte
	//go:embed figtree-600.ttf
	SemiBold []byte
	//go:embed figtree-700.ttf
	Bold []byte

	//go:embed noto-sans-jp-500.ttf
	NotoSansJPMedium []byte
)

// All returns the embedded Figtree TTF byte slices in weight order.
func All() [][]byte {
	return [][]byte{Regular, Medium, SemiBold, Bold}
}
