package imgx

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
)

// 纯 Go ICO 解码器（无第三方依赖）：读取 ICONDIR，选最大帧，支持内嵌 PNG 帧与
// 常见 BMP DIB 帧（1/4/8/24/32 bpp、BI_RGB、含 AND 透明掩码）。注册到 image 包后
// image.Decode / image.DecodeConfig 都能识别 ICO，供 Info / Resize / FaviconSizes 使用。

const (
	icoHeaderSize   = 6
	icoEntrySize    = 16
	icoMaxEntries   = 256
	icoMaxDimension = 1 << 20
)

var icoPNGMagic = []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}

type icoFrame struct {
	width, height int
	encoding      string // "png" | "dib"
	payload       []byte
}

func readICO(data []byte) ([]icoFrame, error) {
	if len(data) < icoHeaderSize {
		return nil, errors.New("ico: truncated header")
	}
	if binary.LittleEndian.Uint16(data[0:2]) != 0 {
		return nil, errors.New("ico: invalid reserved field")
	}
	if typ := binary.LittleEndian.Uint16(data[2:4]); typ != 1 {
		return nil, fmt.Errorf("ico: unsupported resource type %d", typ)
	}
	count := int(binary.LittleEndian.Uint16(data[4:6]))
	if count <= 0 {
		return nil, errors.New("ico: no image frames")
	}
	if count > icoMaxEntries {
		return nil, fmt.Errorf("ico: too many image frames (%d)", count)
	}
	if len(data) < icoHeaderSize+count*icoEntrySize {
		return nil, errors.New("ico: truncated directory")
	}
	frames := make([]icoFrame, 0, count)
	for i := 0; i < count; i++ {
		e := data[icoHeaderSize+i*icoEntrySize : icoHeaderSize+(i+1)*icoEntrySize]
		sizeU := binary.LittleEndian.Uint32(e[8:12])
		offU := binary.LittleEndian.Uint32(e[12:16])
		if sizeU == 0 || uint64(offU)+uint64(sizeU) > uint64(len(data)) {
			return nil, fmt.Errorf("ico: frame %d is out of bounds", i)
		}
		payload := data[int(offU) : int(offU)+int(sizeU)]
		f := icoFrame{payload: payload}
		switch {
		case len(payload) >= len(icoPNGMagic) && bytes.Equal(payload[:len(icoPNGMagic)], icoPNGMagic):
			f.encoding = "png"
			cfg, err := png.DecodeConfig(bytes.NewReader(payload))
			if err != nil {
				return nil, fmt.Errorf("ico: frame %d PNG header: %w", i, err)
			}
			f.width, f.height = cfg.Width, cfg.Height
		case len(payload) >= 40:
			f.encoding = "dib"
			w, h, err := dibDimensions(payload)
			if err != nil {
				return nil, fmt.Errorf("ico: frame %d: %w", i, err)
			}
			f.width, f.height = w, h
		default:
			return nil, fmt.Errorf("ico: frame %d has an unsupported encoding", i)
		}
		if f.width <= 0 || f.height <= 0 || f.width > icoMaxDimension || f.height > icoMaxDimension {
			return nil, fmt.Errorf("ico: frame %d has invalid dimensions %dx%d", i, f.width, f.height)
		}
		frames = append(frames, f)
	}
	return frames, nil
}

// pickICO 选取面积最大的帧（面积相同取更宽的帧）。
func pickICO(frames []icoFrame) icoFrame {
	best := frames[0]
	bestArea := int64(best.width) * int64(best.height)
	for _, f := range frames[1:] {
		area := int64(f.width) * int64(f.height)
		if area > bestArea || (area == bestArea && f.width > best.width) {
			best, bestArea = f, area
		}
	}
	return best
}

func dibDimensions(payload []byte) (int, int, error) {
	if len(payload) < 40 {
		return 0, 0, errors.New("truncated bitmap header")
	}
	headerSize := int(binary.LittleEndian.Uint32(payload[0:4]))
	if headerSize < 40 || headerSize > len(payload) {
		return 0, 0, fmt.Errorf("unsupported bitmap header size %d", headerSize)
	}
	w := int(int32(binary.LittleEndian.Uint32(payload[4:8])))
	rawH := int(int32(binary.LittleEndian.Uint32(payload[8:12])))
	if w < 0 {
		w = -w
	}
	h := rawH
	if h < 0 {
		h = -h
	}
	// ICO 的 DIB 高度包含 XOR 位图与 AND 掩码两部分，实际高度为一半。
	h /= 2
	if w <= 0 || h <= 0 {
		return 0, 0, fmt.Errorf("invalid bitmap dimensions %dx%d", w, rawH)
	}
	return w, h, nil
}

func paletteAt(p []color.NRGBA, idx int) (color.NRGBA, error) {
	if idx < 0 || idx >= len(p) {
		return color.NRGBA{}, fmt.Errorf("palette index %d out of range", idx)
	}
	return p[idx], nil
}

func decodeDIB(payload []byte) (image.Image, error) {
	if len(payload) < 40 {
		return nil, errors.New("ico: truncated bitmap header")
	}
	headerSize := int(binary.LittleEndian.Uint32(payload[0:4]))
	if headerSize < 40 || headerSize > len(payload) {
		return nil, fmt.Errorf("ico: unsupported bitmap header size %d", headerSize)
	}
	width := int(int32(binary.LittleEndian.Uint32(payload[4:8])))
	rawHeight := int(int32(binary.LittleEndian.Uint32(payload[8:12])))
	bpp := int(binary.LittleEndian.Uint16(payload[14:16]))
	compression := binary.LittleEndian.Uint32(payload[16:20])
	clrUsed := int(binary.LittleEndian.Uint32(payload[32:36]))
	if width <= 0 || width > icoMaxDimension {
		return nil, fmt.Errorf("ico: invalid bitmap width %d", width)
	}
	topDown := rawHeight < 0
	height := rawHeight
	if topDown {
		height = -height
	}
	height /= 2
	if height <= 0 || height > icoMaxDimension {
		return nil, fmt.Errorf("ico: invalid bitmap height %d", rawHeight)
	}
	if compression != 0 {
		return nil, fmt.Errorf("ico: unsupported bitmap compression %d", compression)
	}
	switch bpp {
	case 1, 4, 8, 24, 32:
	default:
		return nil, fmt.Errorf("ico: unsupported bitmap depth %d", bpp)
	}
	var palette []color.NRGBA
	offset := headerSize
	if bpp <= 8 {
		n := clrUsed
		if n == 0 {
			n = 1 << uint(bpp)
		}
		if n < 1 || n > 256 {
			return nil, fmt.Errorf("ico: invalid palette size %d", n)
		}
		if offset+n*4 > len(payload) {
			return nil, errors.New("ico: truncated palette")
		}
		palette = make([]color.NRGBA, n)
		for i := 0; i < n; i++ {
			o := offset + i*4
			palette[i] = color.NRGBA{R: payload[o+2], G: payload[o+1], B: payload[o], A: 255}
		}
		offset += n * 4
	}
	rowBytes := ((width*bpp + 31) / 32) * 4
	if rowBytes <= 0 || offset > len(payload) {
		return nil, errors.New("ico: truncated bitmap data")
	}
	xorSize64 := int64(rowBytes) * int64(height)
	if xorSize64 <= 0 || xorSize64 > int64(len(payload)-offset) {
		return nil, errors.New("ico: truncated bitmap data")
	}
	xorSize := int(xorSize64)
	xor := payload[offset : offset+xorSize]
	maskRowBytes := ((width + 31) / 32) * 4
	maskSize64 := int64(maskRowBytes) * int64(height)
	maskOffset := offset + xorSize
	var mask []byte
	if maskSize64 > 0 && maskOffset < len(payload) && maskSize64 <= int64(len(payload)-maskOffset) {
		mask = payload[maskOffset : maskOffset+int(maskSize64)]
	}

	img := image.NewNRGBA(image.Rect(0, 0, width, height))
	hasAlpha := false
	for y := 0; y < height; y++ {
		srcRow := y
		if !topDown {
			srcRow = height - 1 - y
		}
		row := xor[srcRow*rowBytes : (srcRow+1)*rowBytes]
		dstOff := y * img.Stride
		for x := 0; x < width; x++ {
			var r, g, b, a uint8 = 0, 0, 0, 255
			switch bpp {
			case 32:
				p := row[x*4 : x*4+4] // BGRA
				b, g, r, a = p[0], p[1], p[2], p[3]
				if a != 0 {
					hasAlpha = true
				}
			case 24:
				p := row[x*3 : x*3+3] // BGR
				b, g, r = p[0], p[1], p[2]
			case 8:
				c, err := paletteAt(palette, int(row[x]))
				if err != nil {
					return nil, err
				}
				r, g, b = c.R, c.G, c.B
			case 4:
				v := row[x/2]
				if x%2 == 0 {
					v >>= 4
				} else {
					v &= 0x0f
				}
				c, err := paletteAt(palette, int(v))
				if err != nil {
					return nil, err
				}
				r, g, b = c.R, c.G, c.B
			case 1:
				v := row[x/8]
				bit := (v >> uint(7-x%8)) & 1
				c, err := paletteAt(palette, int(bit))
				if err != nil {
					return nil, err
				}
				r, g, b = c.R, c.G, c.B
			}
			px := dstOff + x*4
			img.Pix[px] = r
			img.Pix[px+1] = g
			img.Pix[px+2] = b
			img.Pix[px+3] = a
		}
	}
	// 32 位但 alpha 字节全 0 的旧式图标按不透明处理（透明信息由 AND 掩码
	// 表达），必须先填 255 再应用掩码；否则掩码位为 0 的像素仍是 alpha=0，
	// 整张图会变成全透明。
	if bpp == 32 && !hasAlpha {
		for i := 3; i < len(img.Pix); i += 4 {
			img.Pix[i] = 255
		}
	}
	// 低于 32 位（以及 32 位旧式图标带掩码时）用 AND 掩码决定透明：
	// 掩码位为 1 表示透明。
	if bpp < 32 || (bpp == 32 && !hasAlpha && mask != nil) {
		if mask != nil {
			for y := 0; y < height; y++ {
				srcRow := y
				if !topDown {
					srcRow = height - 1 - y
				}
				mrow := mask[srcRow*maskRowBytes : (srcRow+1)*maskRowBytes]
				dstOff := y * img.Stride
				for x := 0; x < width; x++ {
					if (mrow[x/8]>>uint(7-x%8))&1 == 1 {
						img.Pix[dstOff+x*4+3] = 0
					}
				}
			}
		}
	}
	return img, nil
}

func decodeICO(r io.Reader) (image.Image, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return nil, err
	}
	frames, err := readICO(data)
	if err != nil {
		return nil, err
	}
	f := pickICO(frames)
	if f.encoding == "png" {
		img, err := png.Decode(bytes.NewReader(f.payload))
		if err != nil {
			return nil, fmt.Errorf("ico: PNG frame: %w", err)
		}
		return img, nil
	}
	return decodeDIB(f.payload)
}

func decodeICOConfig(r io.Reader) (image.Config, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return image.Config{}, err
	}
	frames, err := readICO(data)
	if err != nil {
		return image.Config{}, err
	}
	f := pickICO(frames)
	return image.Config{ColorModel: color.NRGBAModel, Width: f.width, Height: f.height}, nil
}

func init() {
	image.RegisterFormat("ico", "\x00\x00\x01\x00", decodeICO, decodeICOConfig)
}
