package tessx

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/png"

	xdraw "golang.org/x/image/draw"
)

const (
	// preprocessDarkMeanThreshold 以下的平均亮度按深色底处理（反色成白底黑字）。
	preprocessDarkMeanThreshold = 110
	// preprocessMaxPixels 限制输入尺寸，避免恶意 / 损坏 PNG 造成超大分配。
	preprocessMaxPixels = 40_000_000
	// preprocessMaxSide 是放大后图片长边上限（不裁剪、不加边，保持归一化坐标一致）。
	preprocessMaxSide = 4096
)

// PreprocessPNG 把钉图合成的 PNG 变成更适合 Tesseract 的灰度图：
// 先合成到白底、转灰度，深色截图自动反色，小图等比放大最多 2 倍且长边不超过 4096。
// 不做裁剪 / 补边，因此 TSV 的归一化坐标仍可直接映射到钉图窗口。
func PreprocessPNG(data []byte) ([]byte, error) {
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= 0 || h <= 0 || w > preprocessMaxPixels/h {
		return nil, errors.New("tessx: 图片尺寸超出上限")
	}
	gray := image.NewGray(image.Rect(0, 0, w, h))
	var sum int64
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			c := color.NRGBAModel.Convert(img.At(b.Min.X+x, b.Min.Y+y)).(color.NRGBA)
			// 源图的 alpha 按白底合成，避免透明截图变黑。
			r := (uint32(c.R)*uint32(c.A) + 255*(255-uint32(c.A)) + 127) / 255
			g := (uint32(c.G)*uint32(c.A) + 255*(255-uint32(c.A)) + 127) / 255
			bl := (uint32(c.B)*uint32(c.A) + 255*(255-uint32(c.A)) + 127) / 255
			lum := (299*r + 587*g + 114*bl + 500) / 1000
			gray.SetGray(x, y, color.Gray{Y: uint8(lum)})
			sum += int64(lum)
		}
	}
	if sum/int64(w*h) < preprocessDarkMeanThreshold {
		for i := range gray.Pix {
			gray.Pix[i] = 255 - gray.Pix[i]
		}
	}
	scale := 1
	if max(w, h) <= 2048 && max(w, h)*2 <= preprocessMaxSide {
		scale = 2
	}
	out := gray
	if scale == 2 {
		dst := image.NewGray(image.Rect(0, 0, w*2, h*2))
		xdraw.CatmullRom.Scale(dst, dst.Bounds(), gray, gray.Bounds(), xdraw.Over, nil)
		out = dst
	}
	var buf bytes.Buffer
	enc := png.Encoder{CompressionLevel: png.BestSpeed}
	if err := enc.Encode(&buf, out); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// ProcessedSize 返回预处理后图片的宽高（供调用方理解 / 测试，不参与坐标换算）。
func ProcessedSize(data []byte) (w, h int, err error) {
	cfg, err := png.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return 0, 0, err
	}
	return cfg.Width, cfg.Height, nil
}
