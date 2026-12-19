//go:build js && wasm

package platform

import (
	"bytes"
	"image"
	"image/draw"
	"image/png"
)

// Rect 是屏幕物理像素矩形（js 构建占位：WindowRectAtPoint 返回零值）。
type Rect struct {
	X, Y, W, H int
}

// decodePNGRGBA 把 PNG 字节解码为 RGBA 图像（js 构建同款纯解码，供
// detect_js.go 的占位实现编译；浏览器端 CaptureScreenAt 恒返回错误，
// 实际不会走到这里）。
func decodePNGRGBA(data []byte) (*image.RGBA, error) {
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	if rgba, ok := img.(*image.RGBA); ok {
		return rgba, nil
	}
	b := img.Bounds()
	rgba := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(rgba, rgba.Bounds(), img, b.Min, draw.Src)
	return rgba, nil
}
