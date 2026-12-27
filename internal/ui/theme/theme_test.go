package theme

import (
	"image"
	"image/color"
	"testing"
)

func TestSampleAmbientColorStaysDark(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 12, 12))
	for y := 0; y < 12; y++ {
		for x := 0; x < 12; x++ {
			img.SetNRGBA(x, y, color.NRGBA{R: 255, G: 120, B: 180, A: 255})
		}
	}
	amb := SampleAmbientColor(img)
	if amb.R > 110 || amb.G > 80 || amb.B > 90 {
		t.Fatalf("ambient color %+v too bright for dark AA contrast", amb)
	}
}
