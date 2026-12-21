package shotx

import (
	"image"
	"image/color"
	"testing"

	"golang.org/x/image/font"
	"golang.org/x/image/font/basicfont"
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

func countBrightPixels(img *image.RGBA, r image.Rectangle) int {
	n := 0
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			c := img.RGBAAt(x, y)
			if c.R > 200 && c.G > 200 && c.B > 200 {
				n++
			}
		}
	}
	return n
}

// TestComposeWithFaceMissingGlyphsFallBack 使用只有 ASCII 字形的 basicfont 作为
// 注入字体（等价于 Linux 上只有 DejaVu 的情况）：中文字形必须逐字符回退 5×7
// 点阵（画出 '?' 而非空白 / tofu），ASCII 仍由注入字体绘制。
func TestComposeWithFaceMissingGlyphsFallBack(t *testing.T) {
	// 前提：basicfont 没有中文字形，而 ASCII 有。
	if _, ok := basicfont.Face7x13.GlyphAdvance('中'); ok {
		t.Fatal("basicfont unexpectedly provides a CJK glyph; test premise broken")
	}
	if _, ok := basicfont.Face7x13.GlyphAdvance('A'); !ok {
		t.Fatal("basicfont should provide ASCII glyphs")
	}
	provider := func(float64) font.Face { return basicfont.Face7x13 }
	src := image.NewRGBA(image.Rect(0, 0, 200, 100))
	for y := 0; y < 100; y++ {
		for x := 0; x < 200; x++ {
			src.SetRGBA(x, y, color.RGBA{0, 0, 0, 255})
		}
	}

	// 纯中文：所有 rune 都缺字形 → 全部走 5×7 回退，仍应留下可见像素。
	cn := ComposeWithFace(src, src.Bounds(), []Annotation{
		{Tool: "text", X1: 10, Y1: 10, Text: "中文", Color: "#ffffff", Width: 3},
	}, provider)
	if got := countBrightPixels(cn, cn.Bounds()); got < 15 {
		t.Fatalf("missing-glyph fallback drew too few bright pixels for 中文: %d", got)
	}

	// 混合：ASCII 由注入字体绘制，中文回退；整体亮度应高于纯中文文本。
	mixed := ComposeWithFace(src, src.Bounds(), []Annotation{
		{Tool: "text", X1: 10, Y1: 10, Text: "A中B", Color: "#ffffff", Width: 3},
	}, provider)
	if got := countBrightPixels(mixed, mixed.Bounds()); got < 15 {
		t.Fatalf("mixed text drew too few bright pixels: %d", got)
	}

	// 序号（数字）在注入字体下有字形，应绘制出来。
	num := ComposeWithFace(src, src.Bounds(), []Annotation{
		{Tool: "number", X1: 60, Y1: 60, Number: 12, Color: "#ff0000", Width: 3},
	}, provider)
	colored := 0
	for y := 40; y < 80; y++ {
		for x := 40; x < 80; x++ {
			c := num.RGBAAt(x, y)
			if c.R > 150 && c.G < 100 && c.B < 100 {
				colored++
			}
		}
	}
	if colored < 20 {
		t.Fatalf("number disc with injected font drew too few red pixels: %d", colored)
	}

	// 注入的字体为 nil（如系统无字体）：调用方路径应整体回退 5×7，而不是空白。
	nilFace := ComposeWithFace(src, src.Bounds(), []Annotation{
		{Tool: "text", X1: 10, Y1: 10, Text: "中文", Color: "#ffffff", Width: 3},
	}, func(float64) font.Face { return nil })
	if got := countBrightPixels(nilFace, nilFace.Bounds()); got < 15 {
		t.Fatalf("nil-face fallback drew too few bright pixels: %d", got)
	}
	// 默认 Compose（无 provider）等价于 5×7 回退。
	plain := Compose(src, src.Bounds(), []Annotation{
		{Tool: "text", X1: 10, Y1: 10, Text: "中文", Color: "#ffffff", Width: 3},
	})
	if got := countBrightPixels(plain, plain.Bounds()); got < 15 {
		t.Fatalf("default 5x7 fallback drew too few bright pixels: %d", got)
	}
}
