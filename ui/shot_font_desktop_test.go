//go:build !js

package ui

import (
	"image"
	"image/color"
	"testing"

	"github.com/lishuangquan1987/tol/internal/tools/shotx"
)

// 验证字体加载在 UI 层、绘制在 shotx：系统有中文字体时中文标注由字体绘制；
// 只有拉丁字体 / 无字体时 shotx 也会逐字符回退 5×7，不会出现空白或 tofu。
func TestShotFontFaceChineseRenderingOrFallback(t *testing.T) {
	src := image.NewRGBA(image.Rect(0, 0, 220, 90))
	for y := 0; y < 90; y++ {
		for x := 0; x < 220; x++ {
			src.SetRGBA(x, y, color.RGBA{0, 0, 0, 255})
		}
	}
	out := shotx.ComposeWithFace(src, src.Bounds(), []shotx.Annotation{
		{Tool: "text", X1: 10, Y1: 10, Text: "你好 TOL", Color: "#ffffff", Width: 3},
		{Tool: "number", X1: 60, Y1: 60, Number: 7, Color: "#ff3b30", Width: 3},
	}, shotFontFace)
	bright := 0
	for y := 0; y < 90; y++ {
		for x := 0; x < 220; x++ {
			c := out.RGBAAt(x, y)
			if c.R > 200 && c.G > 200 && c.B > 200 {
				bright++
			}
		}
	}
	if bright < 20 {
		t.Fatalf("text annotation drew too few bright pixels with UI font provider: %d", bright)
	}
	face := shotFontFace(18)
	hasCJK := false
	if face != nil {
		_, hasCJK = face.GlyphAdvance('你')
		if closer, ok := face.(interface{ Close() error }); ok {
			_ = closer.Close()
		}
	}
	if hasCJK && bright < 100 {
		t.Fatalf("system CJK font available but Chinese annotation drew too few pixels: %d (hasCJK=%v)", bright, hasCJK)
	}
	t.Logf("bright=%d hasCJK=%v", bright, hasCJK)
}
