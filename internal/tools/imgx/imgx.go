// Package imgx 提供图片压缩 / 缩放 / 格式转换（PNG ↔ JPEG）与多尺寸 favicon（ICO）生成。
package imgx

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/draw"
	_ "image/gif"
	"image/jpeg"
	"image/png"
	"math"
	"strings"

	"github.com/lishuangquan1987/tol/internal/i18n"
)

// ImageInfo 描述一张图片的基本信息。
type ImageInfo struct {
	Format string `json:"format"` // png / jpeg / gif / ico
	Width  int    `json:"width"`
	Height int    `json:"height"`
	Bytes  int    `json:"bytes"`
}

// MaxPixels 是 Resize / Favicon 完整解码前允许的最大像素数（6400 万）。
// 超过时在分配像素缓冲区之前返回本地化错误，避免 PNG 炸弹等输入耗尽内存。
// Info 只读取图片头，不在此限制内，便于 UI 先行提示并让用户决定是否继续。
const MaxPixels = 64_000_000

// Options 控制缩放与编码。
type Options struct {
	Format    string // "png" | "jpeg"；空则保持原格式（未知格式按 png）
	MaxWidth  int    // 0 表示不限制
	MaxHeight int    // 0 表示不限制
	Quality   int    // JPEG 质量 1..100，默认 82
}

// decodeConfig 只读取图片头（image.DecodeConfig），不分配像素数据。
func decodeConfig(data []byte) (image.Config, string, error) {
	if len(data) == 0 {
		return image.Config{}, "", i18n.E("err.image.empty")
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return image.Config{}, "", i18n.E("err.image.decode", err)
	}
	if cfg.Width <= 0 || cfg.Height <= 0 {
		return image.Config{}, "", i18n.E("err.image.decode", "invalid image dimensions")
	}
	return cfg, format, nil
}

func decode(data []byte) (image.Image, string, error) {
	cfg, _, err := decodeConfig(data)
	if err != nil {
		return nil, "", err
	}
	// 在完整解码（分配像素缓冲）之前先做像素预算检查。
	// 用除法比较避免极端宽高相乘时 int64 溢出绕过预算。
	if cfg.Width > MaxPixels/cfg.Height {
		return nil, "", i18n.E("err.image.too_large", cfg.Width, cfg.Height, MaxPixels/1_000_000)
	}
	img, format, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, "", i18n.E("err.image.decode", err)
	}
	return img, format, nil
}

// Info 读取图片格式与尺寸。只使用 image.DecodeConfig 读取文件头，不完整解码
// 像素数据，因此大图 / 像素炸弹在得到尺寸（供调用方做像素预算判断）之前不会
// 分配整张图的像素内存。ICO 返回最大帧的尺寸。
func Info(data []byte) (ImageInfo, error) {
	cfg, format, err := decodeConfig(data)
	if err != nil {
		return ImageInfo{}, err
	}
	return ImageInfo{Format: format, Width: cfg.Width, Height: cfg.Height, Bytes: len(data)}, nil
}

func targetSize(w, h, maxW, maxH int) (int, int) {
	if maxW <= 0 && maxH <= 0 {
		return w, h
	}
	nw, nh := w, h
	if maxW > 0 && nw > maxW {
		nh = int(float64(nh) * float64(maxW) / float64(nw))
		nw = maxW
	}
	if maxH > 0 && nh > maxH {
		nw = int(float64(nw) * float64(maxH) / float64(nh))
		nh = maxH
	}
	if nw < 1 {
		nw = 1
	}
	if nh < 1 {
		nh = 1
	}
	return nw, nh
}

func resizeImage(src image.Image, w, h int) *image.RGBA {
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	b := src.Bounds()
	sw, sh := b.Dx(), b.Dy()
	if sw == w && sh == h {
		draw.Draw(dst, dst.Bounds(), src, b.Min, draw.Src)
		return dst
	}
	for y := 0; y < h; y++ {
		sy := (float64(y)+0.5)*float64(sh)/float64(h) - 0.5
		y0 := int(math.Floor(sy))
		fy := sy - float64(y0)
		if y0 < 0 {
			y0, fy = 0, 0
		}
		y1 := y0 + 1
		if y1 >= sh {
			y1 = sh - 1
		}
		for x := 0; x < w; x++ {
			sx := (float64(x)+0.5)*float64(sw)/float64(w) - 0.5
			x0 := int(math.Floor(sx))
			fx := sx - float64(x0)
			if x0 < 0 {
				x0, fx = 0, 0
			}
			x1 := x0 + 1
			if x1 >= sw {
				x1 = sw - 1
			}
			r00, g00, b00, a00 := src.At(b.Min.X+x0, b.Min.Y+y0).RGBA()
			r10, g10, b10, a10 := src.At(b.Min.X+x1, b.Min.Y+y0).RGBA()
			r01, g01, b01, a01 := src.At(b.Min.X+x0, b.Min.Y+y1).RGBA()
			r11, g11, b11, a11 := src.At(b.Min.X+x1, b.Min.Y+y1).RGBA()
			lerp := func(v00, v10, v01, v11 uint32) uint8 {
				top := float64(v00)*(1-fx) + float64(v10)*fx
				bot := float64(v01)*(1-fx) + float64(v11)*fx
				return uint8((top*(1-fy) + bot*fy) / 257)
			}
			dst.SetRGBA(x, y, color.RGBA{
				R: lerp(r00, r10, r01, r11),
				G: lerp(g00, g10, g01, g11),
				B: lerp(b00, b10, b01, b11),
				A: lerp(a00, a10, a01, a11),
			})
		}
	}
	return dst
}

// Resize 按最大宽高等比缩放并重新编码。
func Resize(data []byte, opt Options) ([]byte, error) {
	img, format, err := decode(data)
	if err != nil {
		return nil, err
	}
	b := img.Bounds()
	w, h := targetSize(b.Dx(), b.Dy(), opt.MaxWidth, opt.MaxHeight)
	out := resizeImage(img, w, h)
	outFmt := strings.ToLower(strings.TrimSpace(opt.Format))
	if outFmt == "" {
		outFmt = formatFromSource(format)
	}
	if outFmt != "png" && outFmt != "jpeg" && outFmt != "jpg" {
		return nil, i18n.E("err.image.format", opt.Format)
	}
	var buf bytes.Buffer
	if outFmt == "jpeg" || outFmt == "jpg" {
		// JPEG 不支持透明通道，铺白底
		flat := image.NewRGBA(out.Bounds())
		draw.Draw(flat, flat.Bounds(), image.NewUniform(color.White), image.Point{}, draw.Src)
		draw.Draw(flat, flat.Bounds(), out, out.Bounds().Min, draw.Over)
		q := opt.Quality
		if q <= 0 || q > 100 {
			q = 82
		}
		if err := jpeg.Encode(&buf, flat, &jpeg.Options{Quality: q}); err != nil {
			return nil, i18n.E("err.image.encode", err)
		}
		return buf.Bytes(), nil
	}
	enc := png.Encoder{CompressionLevel: png.DefaultCompression}
	if err := enc.Encode(&buf, out); err != nil {
		return nil, i18n.E("err.image.encode", err)
	}
	return buf.Bytes(), nil
}

func formatFromSource(f string) string {
	switch strings.ToLower(f) {
	case "jpeg", "jpg":
		return "jpeg"
	default:
		return "png"
	}
}

// DefaultFaviconSizes 是 favicon 默认输出的尺寸（像素）。
var DefaultFaviconSizes = []int{16, 32, 48}

// Favicon 生成多尺寸 ICO（内嵌 PNG），默认 16 / 32 / 48。
func Favicon(data []byte) ([]byte, error) {
	return FaviconSizes(data, DefaultFaviconSizes)
}

// FaviconSizes 按指定尺寸生成 ICO。每个尺寸是正方形，取原图居中裁剪后缩放。
func FaviconSizes(data []byte, sizes []int) ([]byte, error) {
	img, _, err := decode(data)
	if err != nil {
		return nil, err
	}
	if len(sizes) == 0 {
		sizes = DefaultFaviconSizes
	}
	var pngs [][]byte
	for _, sz := range sizes {
		if sz <= 0 || sz > 256 {
			return nil, i18n.E("err.image.favicon_size", sz)
		}
		b := img.Bounds()
		side := b.Dx()
		if b.Dy() < side {
			side = b.Dy()
		}
		cx, cy := b.Min.X+b.Dx()/2, b.Min.Y+b.Dy()/2
		crop := image.Rect(cx-side/2, cy-side/2, cx-side/2+side, cy-side/2+side)
		cropRGBA := image.NewRGBA(image.Rect(0, 0, side, side))
		draw.Draw(cropRGBA, cropRGBA.Bounds(), img, crop.Min, draw.Src)
		sub := resizeImage(cropRGBA, sz, sz)
		var buf bytes.Buffer
		if err := png.Encode(&buf, sub); err != nil {
			return nil, i18n.E("err.image.encode", err)
		}
		pngs = append(pngs, buf.Bytes())
	}
	// ICO 文件：ICONDIR(6) + n * ICONDIRENTRY(16) + 各 PNG 数据
	var out bytes.Buffer
	_ = binary.Write(&out, binary.LittleEndian, uint16(0))
	_ = binary.Write(&out, binary.LittleEndian, uint16(1))
	_ = binary.Write(&out, binary.LittleEndian, uint16(len(pngs)))
	offset := 6 + 16*len(pngs)
	for i, p := range pngs {
		sz := sizes[i]
		wb := byte(sz)
		if sz >= 256 {
			wb = 0
		}
		out.WriteByte(wb)
		out.WriteByte(wb)
		out.WriteByte(0) // 调色板颜色数
		out.WriteByte(0) // 保留
		_ = binary.Write(&out, binary.LittleEndian, uint16(1))
		_ = binary.Write(&out, binary.LittleEndian, uint16(32))
		_ = binary.Write(&out, binary.LittleEndian, uint32(len(p)))
		_ = binary.Write(&out, binary.LittleEndian, uint32(offset))
		offset += len(p)
	}
	for _, p := range pngs {
		out.Write(p)
	}
	return out.Bytes(), nil
}

// Sample 生成一张 320×200 的示例 PNG（渐变底色 + 几何图形），用于在界面上快速试用。
func Sample() []byte {
	const w, h = 320, 200
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetRGBA(x, y, color.RGBA{
				R: uint8(30 + 180*x/w),
				G: uint8(60 + 120*y/h),
				B: uint8(200 - 120*x/w),
				A: 255,
			})
		}
	}
	// 中央白色圆与深色方块，缩放后可对比清晰度。
	draw.Draw(img, image.Rect(120, 60, 200, 140), &image.Uniform{C: color.RGBA{255, 255, 255, 255}}, image.Point{}, draw.Src)
	draw.Draw(img, image.Rect(136, 76, 184, 124), &image.Uniform{C: color.RGBA{24, 90, 219, 255}}, image.Point{}, draw.Src)
	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	return buf.Bytes()
}
