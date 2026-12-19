package shotx

import (
	"image"
	"image/color"
	"testing"
)

func TestDrawTextNonASCIIFallsBackToQuestionMark(t *testing.T) {
	render := func(text string) *image.RGBA {
		dst := image.NewRGBA(image.Rect(0, 0, 24, 12))
		drawText5x7(dst, 0, 0, text, 1, color.RGBA{255, 255, 255, 255})
		return dst
	}
	cn := render("中")
	q := render("?")
	for y := 0; y < 12; y++ {
		for x := 0; x < 24; x++ {
			if cn.RGBAAt(x, y) != q.RGBAAt(x, y) {
				t.Fatalf("non-ASCII glyph differs from '?' at (%d,%d)", x, y)
			}
		}
	}
}
