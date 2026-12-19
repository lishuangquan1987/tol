//go:build !js

package platform

import (
	"bytes"
	"image"
	"image/draw"
	"image/png"
	"math"
	"os"

	"github.com/lishuangquan1987/tol/internal/i18n"
)

func captureFile(run func(out string) error) ([]byte, error) {
	f, err := os.CreateTemp("", "tol-shot-*.png")
	if err != nil {
		return nil, err
	}
	path := f.Name()
	_ = f.Close()
	defer func() { _ = os.Remove(path) }()
	if err := run(path); err != nil {
		return nil, err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if len(data) == 0 {
		return nil, i18n.E("err.platform.capture_empty")
	}
	return data, nil
}

// Rect 是屏幕物理像素矩形（窗口探测 / 裁剪 / 吸图共用）。
type Rect struct {
	X, Y, W, H int
}

// decodePNGRGBA 把 PNG 字节解码为 RGBA 图像（平台无关，供 RGBA 快速路径复用）。
func decodePNGRGBA(data []byte) (*image.RGBA, error) {
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	if rgba, ok := img.(*image.RGBA); ok {
		return rgba, nil
	}
	out := image.NewRGBA(img.Bounds())
	draw.Draw(out, out.Bounds(), img, img.Bounds().Min, draw.Src)
	return out, nil
}

// physicalRect 把显示器 DIP 矩形换算成物理像素矩形（非整数缩放按四舍五入对齐）。
func physicalRect(t DisplayTarget) image.Rectangle {
	scale := t.Scale
	if scale <= 0 {
		scale = 1
	}
	x1 := int(math.Round(float64(t.X) * scale))
	y1 := int(math.Round(float64(t.Y) * scale))
	w := int(math.Round(float64(t.Width) * scale))
	h := int(math.Round(float64(t.Height) * scale))
	if w < 1 {
		w = 1
	}
	if h < 1 {
		h = 1
	}
	return image.Rect(x1, y1, x1+w, y1+h)
}

// cropPNGPhysical 把整屏 PNG 裁剪到目标显示器的物理像素区域；坐标不匹配时退回 DIP 区域，
// 仍无法匹配则原样返回（不因裁剪失败而阻止截图）。
func cropPNGPhysical(data []byte, t DisplayTarget) ([]byte, error) {
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	b := img.Bounds()
	r := physicalRect(t).Intersect(b)
	if r.Empty() {
		r = image.Rect(t.X, t.Y, t.X+t.Width, t.Y+t.Height).Intersect(b)
	}
	if r.Empty() || r == b {
		return data, nil
	}
	out := image.NewRGBA(image.Rect(0, 0, r.Dx(), r.Dy()))
	draw.Draw(out, out.Bounds(), img, r.Min, draw.Src)
	var buf bytes.Buffer
	if err := png.Encode(&buf, out); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
