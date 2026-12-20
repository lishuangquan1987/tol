package colorx

import (
	"fmt"
	"math"
)

func clampPercent(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 100 {
		return 100
	}
	return v
}

// FromHSV 把 HSV（色相 0-360，饱和度 / 明度 0-100）转成 sRGB。
func FromHSV(h, s, v float64) RGB {
	h = math.Mod(h, 360)
	if h < 0 {
		h += 360
	}
	sn := clampPercent(s) / 100
	vn := clampPercent(v) / 100
	c := vn * sn
	hp := h / 60
	x := c * (1 - math.Abs(math.Mod(hp, 2)-1))
	var r, g, b float64
	switch int(hp) {
	case 0:
		r, g, b = c, x, 0
	case 1:
		r, g, b = x, c, 0
	case 2:
		r, g, b = 0, c, x
	case 3:
		r, g, b = 0, x, c
	case 4:
		r, g, b = x, 0, c
	case 5:
		r, g, b = c, 0, x
	default:
		r, g, b = 0, 0, 0
	}
	m := vn - c
	return RGB{clampByte((r + m) * 255), clampByte((g + m) * 255), clampByte((b + m) * 255)}
}

// ToCMYK 把 sRGB 转为不使用 ICC 配置的简易 CMYK 百分比（0-100）。
func ToCMYK(c RGB) (cy, m, y, k float64) {
	// 直接用 0-255 通道计算，避免先归一化的舍入误差。
	r8, g8, b8 := float64(c.R), float64(c.G), float64(c.B)
	maxv := math.Max(r8, math.Max(g8, b8))
	if maxv <= 0 {
		return 0, 0, 0, 100
	}
	cy = (maxv - r8) / maxv * 100
	m = (maxv - g8) / maxv * 100
	y = (maxv - b8) / maxv * 100
	k = (1 - maxv/255) * 100
	return cy, m, y, k
}

// FromCMYK 把简易 CMYK 百分比（0-100）转回 sRGB。
func FromCMYK(cy, m, y, k float64) RGB {
	cy = clampPercent(cy) / 100
	m = clampPercent(m) / 100
	y = clampPercent(y) / 100
	k = clampPercent(k) / 100
	r := 255 * (1 - cy) * (1 - k)
	g := 255 * (1 - m) * (1 - k)
	b := 255 * (1 - y) * (1 - k)
	return RGB{clampByte(r), clampByte(g), clampByte(b)}
}

// FormatCMYK 生成 cmyk(C%, M%, Y%, K%) 文本（四舍五入到整数百分比）。
func FormatCMYK(c RGB) string {
	cy, m, y, k := ToCMYK(c)
	return fmt.Sprintf("cmyk(%d%%, %d%%, %d%%, %d%%)", int(math.Round(cy)), int(math.Round(m)), int(math.Round(y)), int(math.Round(k)))
}

func srgbLinear(v float64) float64 {
	if v <= 0.04045 {
		return v / 12.92
	}
	return math.Pow((v+0.055)/1.055, 2.4)
}

// Luminance 返回 WCAG 2.x 定义的 sRGB 相对亮度（黑 0，白 1）。
func Luminance(c RGB) float64 {
	r := srgbLinear(float64(c.R) / 255)
	g := srgbLinear(float64(c.G) / 255)
	b := srgbLinear(float64(c.B) / 255)
	return 0.2126*r + 0.7152*g + 0.0722*b
}

// ContrastRatio 返回两色的 WCAG 对比度（1–21），使用未舍入的亮度。
func ContrastRatio(a, b RGB) float64 {
	la := Luminance(a)
	lb := Luminance(b)
	if la < lb {
		la, lb = lb, la
	}
	return (la + 0.05) / (lb + 0.05)
}

// ContrastLevel 是 WCAG 文本对比度等级判定（针对普通文字与大字的阈值）。
type ContrastLevel int

const (
	// ContrastFail 未达到 3:1 的文本对比度最低线。
	ContrastFail ContrastLevel = iota
	// ContrastAALarge 仅达到大字 AA（≥3:1，未到 4.5:1）。
	ContrastAALarge
	// ContrastAA 达到普通文字 AA（≥4.5:1，未到 7:1）。
	ContrastAA
	// ContrastAAA 达到 AAA（≥7:1）。
	ContrastAAA
)

// ContrastLevelFor 按未舍入的对比度阈值判定文本等级（WCAG 2.x AA / AAA）。
func ContrastLevelFor(ratio float64) ContrastLevel {
	switch {
	case ratio >= 7:
		return ContrastAAA
	case ratio >= 4.5:
		return ContrastAA
	case ratio >= 3:
		return ContrastAALarge
	default:
		return ContrastFail
	}
}
