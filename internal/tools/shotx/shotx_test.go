package shotx

import (
	"image"
	"image/color"
	"testing"
)

func TestCompose(t *testing.T) {
	src := image.NewRGBA(image.Rect(0, 0, 100, 80))
	for y := 0; y < 80; y++ {
		for x := 0; x < 100; x++ {
			src.SetRGBA(x, y, color.RGBA{uint8(x), uint8(y), 10, 255})
		}
	}
	crop := image.Rect(10, 10, 60, 50)
	out := Compose(src, crop, []Annotation{
		{Tool: "rect", X1: 15, Y1: 15, X2: 45, Y2: 35, Color: "#ff0000", Width: 2},
		{Tool: "ellipse", X1: 20, Y1: 20, X2: 55, Y2: 45, Color: "#00ff00", Width: 2},
		{Tool: "arrow", X1: 15, Y1: 45, X2: 50, Y2: 12, Color: "#0000ff", Width: 2},
		{Tool: "pen", Points: [][2]float64{{15, 12}, {25, 20}, {35, 12}}, Color: "#ffcc00", Width: 2},
		{Tool: "mosaic", X1: 20, Y1: 20, X2: 35, Y2: 32},
		{Tool: "number", X1: 40, Y1: 40, Number: 1, Color: "#ff3b30", Width: 3},
		{Tool: "text", X1: 12, Y1: 12, Text: "HI", Color: "#ffffff", Width: 1},
	})
	if out.Bounds().Dx() != 50 || out.Bounds().Dy() != 40 {
		t.Fatalf("size: %v", out.Bounds())
	}
	// 裁剪后的角落应保留源图像素（10,10 -> 0,0）
	c := out.RGBAAt(0, 0)
	if c.R != 10 || c.G != 10 {
		t.Fatalf("corner: %+v", c)
	}
	// 矩形边应出现红色像素
	red := false
	for x := 4; x < 46 && !red; x++ {
		if c := out.RGBAAt(x, 4); c.R == 255 && c.G == 0 && c.B == 0 {
			red = true
		}
	}
	if !red {
		t.Fatal("rect border not drawn")
	}
}

func TestParseColor(t *testing.T) {
	if c := ParseColor("#abc"); c != (color.RGBA{0xaa, 0xbb, 0xcc, 255}) {
		t.Fatalf("short hex: %+v", c)
	}
	if c := ParseColor("zz"); c.R != 255 || c.G != 59 {
		t.Fatalf("fallback: %+v", c)
	}
}

func TestMosaicStrengthAndChineseText(t *testing.T) {
	if MosaicBlock(1) >= MosaicBlock(3) || MosaicBlock(3) >= MosaicBlock(6) {
		t.Fatalf("mosaic blocks should grow with width: %d %d %d", MosaicBlock(1), MosaicBlock(3), MosaicBlock(6))
	}
	if TextFontSize(1) >= TextFontSize(3) || TextFontSize(3) >= TextFontSize(6) {
		t.Fatalf("font sizes should grow with width: %v %v %v", TextFontSize(1), TextFontSize(3), TextFontSize(6))
	}
	src := image.NewRGBA(image.Rect(0, 0, 120, 80))
	for y := 0; y < 80; y++ {
		for x := 0; x < 120; x++ {
			src.SetRGBA(x, y, color.RGBA{0, 0, 0, 255})
		}
	}
	// 中文文字标注：系统字体可用时应有大量非黑像素（回退点阵只画 '?' 也会留下像素）
	out := Compose(src, src.Bounds(), []Annotation{
		{Tool: "text", X1: 10, Y1: 10, Text: "你好 TOL", Color: "#ffffff", Width: 3},
		{Tool: "number", X1: 40, Y1: 55, Number: 12, Color: "#ff3b30", Width: 3},
	})
	white := 0
	for y := 0; y < 80; y++ {
		for x := 0; x < 120; x++ {
			c := out.RGBAAt(x, y)
			if c.R > 200 && c.G > 200 && c.B > 200 {
				white++
			}
		}
	}
	if white < 40 {
		t.Fatalf("text annotation drew too few bright pixels: %d", white)
	}
	if systemFont() != nil && white < 120 {
		t.Fatalf("chinese text with system font drew too few pixels: %d", white)
	}
	// 马赛克强度：不同块大小导致输出不同
	base := image.NewRGBA(image.Rect(0, 0, 64, 64))
	for y := 0; y < 64; y++ {
		for x := 0; x < 64; x++ {
			v := uint8((x/3 + y/2) % 2 * 255)
			base.SetRGBA(x, y, color.RGBA{v, uint8(x * 4), uint8(y * 4), 255})
		}
	}
	weak := Compose(base, base.Bounds(), []Annotation{{Tool: "mosaic", X1: 4, Y1: 4, X2: 60, Y2: 60, Width: 1}})
	strong := Compose(base, base.Bounds(), []Annotation{{Tool: "mosaic", X1: 4, Y1: 4, X2: 60, Y2: 60, Width: 6}})
	same := true
	for y := 0; y < 64 && same; y++ {
		for x := 0; x < 64; x++ {
			if weak.RGBAAt(x, y) != strong.RGBAAt(x, y) {
				same = false
				break
			}
		}
	}
	if same {
		t.Fatal("mosaic strength has no effect")
	}
}
