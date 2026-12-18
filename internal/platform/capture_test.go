//go:build !js

package platform

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"testing"
)

func TestCropPNGPhysical(t *testing.T) {
	src := image.NewRGBA(image.Rect(0, 0, 200, 160))
	for y := 0; y < 160; y++ {
		for x := 0; x < 200; x++ {
			src.SetRGBA(x, y, color.RGBA{uint8(x), uint8(y), 7, 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, src); err != nil {
		t.Fatal(err)
	}
	// 150% 缩放，显示器位于 (20,10) DIP，尺寸 60x40 DIP -> 物理区域 (30,15)-(120,75)
	outBytes, err := cropPNGPhysical(buf.Bytes(), DisplayTarget{X: 20, Y: 10, Width: 60, Height: 40, Scale: 1.5})
	if err != nil {
		t.Fatal(err)
	}
	out, err := png.Decode(bytes.NewReader(outBytes))
	if err != nil {
		t.Fatal(err)
	}
	if out.Bounds().Dx() != 90 || out.Bounds().Dy() != 60 {
		t.Fatalf("cropped size = %v, want 90x60", out.Bounds())
	}
	c := color.RGBAModel.Convert(out.At(0, 0)).(color.RGBA)
	if c.R != 30 || c.G != 15 {
		t.Fatalf("corner pixel = %+v, want (30,15)", c)
	}
	// 越界目标原样返回
	same, err := cropPNGPhysical(buf.Bytes(), DisplayTarget{X: 500, Y: 500, Width: 10, Height: 10, Scale: 1})
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(same, buf.Bytes()) {
		t.Fatal("out-of-range crop should return original data")
	}
}
