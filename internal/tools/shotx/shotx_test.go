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
