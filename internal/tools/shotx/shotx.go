// Package shotx 实现截图标注的纯图像处理：裁剪、矩形/椭圆/箭头/画笔/马赛克/序号/文字，
// 不依赖任何平台 API，便于单元测试。
package shotx

import (
	"image"
	"image/color"
	"math"
	"strings"
	"unicode"

	"golang.org/x/image/font"
	"golang.org/x/image/math/fixed"
)

// Annotation 是一条标注，坐标均为源图像像素坐标。
type Annotation struct {
	Tool   string // rect / ellipse / arrow / pen / mosaic / number / text
	X1, Y1 float64
	X2, Y2 float64
	Points [][2]float64 // pen 轨迹
	Color  string       // #rrggbb
	Width  float64      // 线宽（像素）
	Number int
	Text   string
}

// ParseColor 解析 #rrggbb 或 #rgb，失败回退红色。
func ParseColor(s string) color.RGBA {
	s = strings.TrimSpace(s)
	if strings.HasPrefix(s, "#") {
		s = s[1:]
	}
	if len(s) == 3 {
		s = string([]byte{s[0], s[0], s[1], s[1], s[2], s[2]})
	}
	if len(s) == 6 {
		var r, g, b uint8
		if _, err := fmtHex(s, &r, &g, &b); err == nil {
			return color.RGBA{r, g, b, 255}
		}
	}
	return color.RGBA{255, 59, 48, 255}
}

func fmtHex(s string, r, g, b *uint8) (int, error) {
	v := func(c byte) (uint8, bool) {
		switch {
		case c >= '0' && c <= '9':
			return c - '0', true
		case c >= 'a' && c <= 'f':
			return c - 'a' + 10, true
		case c >= 'A' && c <= 'F':
			return c - 'A' + 10, true
		}
		return 0, false
	}
	if len(s) != 6 {
		return 0, errHex
	}
	hi, ok1 := v(s[0])
	lo, ok2 := v(s[1])
	h2, ok3 := v(s[2])
	l2, ok4 := v(s[3])
	h3, ok5 := v(s[4])
	l3, ok6 := v(s[5])
	if !ok1 || !ok2 || !ok3 || !ok4 || !ok5 || !ok6 {
		return 0, errHex
	}
	*r, *g, *b = hi<<4|lo, h2<<4|l2, h3<<4|l3
	return 3, nil
}

type hexErr struct{}

func (hexErr) Error() string { return "bad hex color" }

var errHex = hexErr{}

// Rect 把两对角点规范化为非负宽高的矩形。
func Rect(a, b image.Point) image.Rectangle {
	return image.Rect(min(a.X, b.X), min(a.Y, b.Y), max(a.X, b.X), max(a.Y, b.Y))
}

// FaceProvider 为指定像素字号提供字体 face。字体文件定位 / 读取属于平台能力，
// 由 UI 层注入；internal/tools 不接触文件系统或 runtime.GOOS。返回 nil（或
// face 缺少某个字形）时由内置 5×7 点阵字形回退。
type FaceProvider func(size float64) font.Face

// Compose 从 img 裁剪区域 crop 并绘制全部标注，返回新的 RGBA 图像。
// 文字标注使用内置 5×7 点阵字形；需要系统字体时调用 ComposeWithFace。
func Compose(img image.Image, crop image.Rectangle, anns []Annotation) *image.RGBA {
	return ComposeWithFace(img, crop, anns, nil)
}

// ComposeWithFace 与 Compose 相同，但用调用方注入的字体 face 绘制文字与序号；
// face 缺失字形（例如仅有拉丁字形的系统字体遇到中文）时逐字符回退 5×7 点阵，
// 不会输出空白 / tofu。
func ComposeWithFace(img image.Image, crop image.Rectangle, anns []Annotation, faces FaceProvider) *image.RGBA {
	b := img.Bounds()
	crop = crop.Intersect(b)
	if crop.Empty() {
		crop = b
	}
	out := image.NewRGBA(image.Rect(0, 0, crop.Dx(), crop.Dy()))
	for y := 0; y < crop.Dy(); y++ {
		for x := 0; x < crop.Dx(); x++ {
			out.Set(x, y, img.At(crop.Min.X+x, crop.Min.Y+y))
		}
	}
	for _, an := range anns {
		drawAnnotation(out, an, crop.Min, faces)
	}
	return out
}

func drawAnnotation(dst *image.RGBA, an Annotation, origin image.Point, faces FaceProvider) {
	col := ParseColor(an.Color)
	w := an.Width
	if w <= 0 {
		w = 3
	}
	x1, y1 := an.X1-float64(origin.X), an.Y1-float64(origin.Y)
	x2, y2 := an.X2-float64(origin.X), an.Y2-float64(origin.Y)
	switch an.Tool {
	case "rect":
		drawRect(dst, x1, y1, x2, y2, w, col)
	case "ellipse":
		drawEllipse(dst, x1, y1, x2, y2, w, col)
	case "arrow":
		drawLine(dst, x1, y1, x2, y2, w, col)
		ang := math.Atan2(y2-y1, x2-x1)
		l := math.Max(12, w*4)
		for _, d := range []float64{math.Pi / 6, -math.Pi / 6} {
			drawLine(dst, x2, y2, x2-l*math.Cos(ang+d), y2-l*math.Sin(ang+d), w, col)
		}
	case "pen":
		for i := 1; i < len(an.Points); i++ {
			ax, ay := an.Points[i-1][0]-float64(origin.X), an.Points[i-1][1]-float64(origin.Y)
			bx, by := an.Points[i][0]-float64(origin.X), an.Points[i][1]-float64(origin.Y)
			drawLine(dst, ax, ay, bx, by, w, col)
		}
	case "mosaic":
		drawMosaic(dst, x1, y1, x2, y2, MosaicBlock(w))
	case "number":
		r := math.Max(10, w*4)
		cx, cy := x1, y1
		for y := -r; y <= r; y++ {
			for x := -r; x <= r; x++ {
				if x*x+y*y <= r*r {
					setClip(dst, int(cx+x), int(cy+y), col)
				}
			}
		}
		drawCentered(dst, cx, cy, itoa(an.Number), math.Max(10, r*1.15), color.RGBA{255, 255, 255, 255}, faces)
	case "text":
		fontSize := TextFontSize(w)
		if !drawTextFont(dst, x1, y1, an.Text, fontSize, col, faces) {
			drawText5x7(dst, x1, y1, an.Text, max(1, int(math.Round(fontSize/14))), col)
		}
	}
}

func setClip(dst *image.RGBA, x, y int, c color.RGBA) {
	if image.Pt(x, y).In(dst.Bounds()) {
		dst.SetRGBA(x, y, c)
	}
}

func drawRect(dst *image.RGBA, x1, y1, x2, y2, w float64, c color.RGBA) {
	left, right := math.Min(x1, x2), math.Max(x1, x2)
	top, bottom := math.Min(y1, y2), math.Max(y1, y2)
	drawLine(dst, left, top, right, top, w, c)
	drawLine(dst, right, top, right, bottom, w, c)
	drawLine(dst, right, bottom, left, bottom, w, c)
	drawLine(dst, left, bottom, left, top, w, c)
}

func drawEllipse(dst *image.RGBA, x1, y1, x2, y2, w float64, c color.RGBA) {
	cx, cy := (x1+x2)/2, (y1+y2)/2
	rx, ry := math.Abs(x2-x1)/2, math.Abs(y2-y1)/2
	if rx < 1 || ry < 1 {
		return
	}
	steps := int(math.Max(rx, ry) * 3)
	if steps < 24 {
		steps = 24
	}
	prevX, prevY := cx+rx, cy
	for i := 1; i <= steps; i++ {
		a := 2 * math.Pi * float64(i) / float64(steps)
		x, y := cx+rx*math.Cos(a), cy+ry*math.Sin(a)
		drawLine(dst, prevX, prevY, x, y, w, c)
		prevX, prevY = x, y
	}
}

func drawLine(dst *image.RGBA, x1, y1, x2, y2, w float64, c color.RGBA) {
	dx, dy := x2-x1, y2-y1
	steps := int(math.Max(math.Abs(dx), math.Abs(dy)))
	rad := int(math.Max(0, w/2))
	if steps == 0 {
		steps = 1
	}
	for i := 0; i <= steps; i++ {
		x := int(x1 + dx*float64(i)/float64(steps))
		y := int(y1 + dy*float64(i)/float64(steps))
		for oy := -rad; oy <= rad; oy++ {
			for ox := -rad; ox <= rad; ox++ {
				setClip(dst, x+ox, y+oy, c)
			}
		}
	}
}

// MosaicBlock 返回给定线宽（强度）对应的马赛克块边长（像素）：线宽越大块越大。
func MosaicBlock(width float64) int {
	if width <= 0 {
		width = 3
	}
	block := int(math.Round(width * 4))
	if block < 8 {
		block = 8
	}
	if block > 48 {
		block = 48
	}
	return block
}

// TextFontSize 返回给定线宽对应的文字标注字号（像素）。
func TextFontSize(width float64) float64 {
	if width <= 0 {
		width = 2
	}
	size := width * 6
	if size < 14 {
		size = 14
	}
	if size > 96 {
		size = 96
	}
	return size
}

func drawMosaic(dst *image.RGBA, x1, y1, x2, y2 float64, block int) {
	if block < 2 {
		block = 2
	}
	left, right := int(math.Min(x1, x2)), int(math.Max(x1, x2))
	top, bottom := int(math.Min(y1, y2)), int(math.Max(y1, y2))
	for by := top; by < bottom; by += block {
		for bx := left; bx < right; bx += block {
			var r, g, b, n int
			for y := by; y < by+block && y < bottom; y++ {
				for x := bx; x < bx+block && x < right; x++ {
					if image.Pt(x, y).In(dst.Bounds()) {
						cr, cg, cb, _ := dst.At(x, y).RGBA()
						r += int(cr >> 8)
						g += int(cg >> 8)
						b += int(cb >> 8)
						n++
					}
				}
			}
			if n == 0 {
				continue
			}
			c := color.RGBA{uint8(r / n), uint8(g / n), uint8(b / n), 255}
			for y := by; y < by+block && y < bottom; y++ {
				for x := bx; x < bx+block && x < right; x++ {
					setClip(dst, x, y, c)
				}
			}
		}
	}
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}

// 5x7 点阵字体（大写字母、数字与少量符号），用于标注文字与序号。
var font5x7 = map[byte][7]string{
	'A': {"01110", "10001", "10001", "11111", "10001", "10001", "10001"},
	'B': {"11110", "10001", "10001", "11110", "10001", "10001", "11110"},
	'C': {"01110", "10001", "10000", "10000", "10000", "10001", "01110"},
	'D': {"11110", "10001", "10001", "10001", "10001", "10001", "11110"},
	'E': {"11111", "10000", "10000", "11110", "10000", "10000", "11111"},
	'F': {"11111", "10000", "10000", "11110", "10000", "10000", "10000"},
	'G': {"01110", "10001", "10000", "10111", "10001", "10001", "01110"},
	'H': {"10001", "10001", "10001", "11111", "10001", "10001", "10001"},
	'I': {"01110", "00100", "00100", "00100", "00100", "00100", "01110"},
	'J': {"00111", "00010", "00010", "00010", "00010", "10010", "01100"},
	'K': {"10001", "10010", "10100", "11000", "10100", "10010", "10001"},
	'L': {"10000", "10000", "10000", "10000", "10000", "10000", "11111"},
	'M': {"10001", "11011", "10101", "10101", "10001", "10001", "10001"},
	'N': {"10001", "11001", "10101", "10011", "10001", "10001", "10001"},
	'O': {"01110", "10001", "10001", "10001", "10001", "10001", "01110"},
	'P': {"11110", "10001", "10001", "11110", "10000", "10000", "10000"},
	'Q': {"01110", "10001", "10001", "10001", "10101", "10010", "01101"},
	'R': {"11110", "10001", "10001", "11110", "10100", "10010", "10001"},
	'S': {"01111", "10000", "10000", "01110", "00001", "00001", "11110"},
	'T': {"11111", "00100", "00100", "00100", "00100", "00100", "00100"},
	'U': {"10001", "10001", "10001", "10001", "10001", "10001", "01110"},
	'V': {"10001", "10001", "10001", "10001", "10001", "01010", "00100"},
	'W': {"10001", "10001", "10001", "10101", "10101", "11011", "10001"},
	'X': {"10001", "10001", "01010", "00100", "01010", "10001", "10001"},
	'Y': {"10001", "10001", "01010", "00100", "00100", "00100", "00100"},
	'Z': {"11111", "00001", "00010", "00100", "01000", "10000", "11111"},
	'0': {"01110", "10001", "10011", "10101", "11001", "10001", "01110"},
	'1': {"00100", "01100", "00100", "00100", "00100", "00100", "01110"},
	'2': {"01110", "10001", "00001", "00110", "01000", "10000", "11111"},
	'3': {"11110", "00001", "00001", "01110", "00001", "00001", "11110"},
	'4': {"00010", "00110", "01010", "10010", "11111", "00010", "00010"},
	'5': {"11111", "10000", "11110", "00001", "00001", "10001", "01110"},
	'6': {"00110", "01000", "10000", "11110", "10001", "10001", "01110"},
	'7': {"11111", "00001", "00010", "00100", "01000", "01000", "01000"},
	'8': {"01110", "10001", "10001", "01110", "10001", "10001", "01110"},
	'9': {"01110", "10001", "10001", "01111", "00001", "00010", "01100"},
	'-': {"00000", "00000", "00000", "11111", "00000", "00000", "00000"},
	'.': {"00000", "00000", "00000", "00000", "00000", "01100", "01100"},
	':': {"00000", "01100", "01100", "00000", "01100", "01100", "00000"},
	'!': {"00100", "00100", "00100", "00100", "00100", "00000", "00100"},
	'?': {"01110", "10001", "00001", "00110", "00100", "00000", "00100"},
	' ': {"00000", "00000", "00000", "00000", "00000", "00000", "00000"},
}

func drawText5x7(dst *image.RGBA, x, y float64, text string, scale int, c color.RGBA) {
	if scale < 1 {
		scale = 1
	}
	cx := int(x)
	for _, ch := range strings.ToUpper(text) {
		// 点阵字体只有 ASCII 字形；中文等非 ASCII 统一画 ?，不能截断成 byte
		// 撞到其它 ASCII 字形。
		glyph := font5x7['?']
		if ch < 0x80 {
			if g, ok := font5x7[byte(ch)]; ok {
				glyph = g
			}
		}
		for gy, row := range glyph {
			for gx := 0; gx < 5; gx++ {
				if row[gx] != '1' {
					continue
				}
				for sy := 0; sy < scale; sy++ {
					for sx := 0; sx < scale; sx++ {
						setClip(dst, cx+gx*scale+sx, int(y)+gy*scale+sy, c)
					}
				}
			}
		}
		cx += 6 * scale
	}
}

// closeFace 释放实现了 io.Closer 的字体 face（opentype.Face 等）。
func closeFace(face font.Face) {
	if closer, ok := face.(interface{ Close() error }); ok {
		_ = closer.Close()
	}
}

// drawTextFont 使用注入的字体在 (x, y)（左上角）绘制文字；无字体或文本为空时
// 返回 false，由调用方整体回退 5×7 点阵。
func drawTextFont(dst *image.RGBA, x, y float64, text string, size float64, c color.RGBA, faces FaceProvider) bool {
	if faces == nil || text == "" || size <= 0 {
		return false
	}
	face := faces(size)
	if face == nil {
		return false
	}
	defer closeFace(face)
	return drawTextWithFace(dst, x, y, text, size, c, face)
}

// drawTextWithFace 用给定 face 在 (x, y)（左上角）基线排版绘制一行文字。
// 字体没有对应字形的 rune（GlyphAdvance ok=false）会以 5×7 点阵 '?' 回退绘制
// ——Linux 上只有 DejaVu 等拉丁字体时，中文标注仍可见而不是缺字空白。
func drawTextWithFace(dst *image.RGBA, x, y float64, text string, size float64, c color.RGBA, face font.Face) bool {
	if face == nil || text == "" {
		return false
	}
	m := face.Metrics()
	baseline := int(math.Round(y + float64(m.Ascent.Ceil())))
	d := &font.Drawer{Dst: dst, Src: image.NewUniform(c), Face: face}
	penX := fixed.I(int(math.Round(x)))
	penY := fixed.I(baseline)
	fallbackScale := max(1, int(math.Round(size/14)))
	for _, r := range text {
		switch r {
		case '\n', '\r', '\t':
			continue
		}
		_, ok := face.GlyphAdvance(r)
		if !ok {
			if unicode.IsSpace(r) {
				penX += fixed.I(int(math.Round(size * 0.3)))
				continue
			}
			// 基线对齐：点阵块底部落在当前字体基线上。
			drawText5x7(dst, float64(penX.Round()), float64(baseline-7*fallbackScale), string(r), fallbackScale, c)
			penX += fixed.I(6 * fallbackScale)
			continue
		}
		d.Dot = fixed.Point26_6{X: penX, Y: penY}
		d.DrawString(string(r))
		penX = d.Dot.X
	}
	return true
}

// drawCentered 以 (cx, cy) 为中心绘制一行文字（优先注入字体，回退 5×7 点阵）。
func drawCentered(dst *image.RGBA, cx, cy float64, text string, size float64, c color.RGBA, faces FaceProvider) {
	if faces != nil && text != "" && size > 0 {
		if face := faces(size); face != nil {
			m := face.Metrics()
			adv := font.MeasureString(face, text)
			x := cx - float64(adv)/64/2
			if x < 0 {
				x = 0
			}
			// drawTextWithFace 的 y 是文字行顶部；把行垂直居中到 cy。
			y := cy - float64(m.Ascent.Ceil()+m.Descent.Ceil())/2
			ok := drawTextWithFace(dst, x, y, text, size, c, face)
			closeFace(face)
			if ok {
				return
			}
		}
	}
	scale := max(1, int(math.Round(size/14)))
	w := float64(len([]rune(text))*6*scale - scale)
	h := float64(7 * scale)
	drawText5x7(dst, cx-w/2, cy-h/2, text, scale, c)
}
