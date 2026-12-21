// Package colorx 提供颜色格式解析与转换：HEX / RGB / HSL / HSV。
package colorx

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/lishuangquan1987/tol/internal/i18n"
)

// RGB 是 8 位 sRGB 颜色。
type RGB struct {
	R, G, B uint8
}

// Hex 返回大写的 #RRGGBB。
func (c RGB) Hex() string {
	return fmt.Sprintf("#%02X%02X%02X", c.R, c.G, c.B)
}

func clampByte(v float64) uint8 {
	if v <= 0 {
		return 0
	}
	if v >= 255 {
		return 255
	}
	return uint8(math.Round(v))
}

func hexVal(s string) (int, bool) {
	if len(s) != 1 {
		return 0, false
	}
	c := s[0]
	switch {
	case c >= '0' && c <= '9':
		return int(c - '0'), true
	case c >= 'a' && c <= 'f':
		return int(c-'a') + 10, true
	case c >= 'A' && c <= 'F':
		return int(c-'A') + 10, true
	}
	return 0, false
}

func parseHex(s string) (RGB, bool) {
	s = strings.TrimPrefix(s, "#")
	switch len(s) {
	case 3:
		r, ok1 := hexVal(s[0:1])
		g, ok2 := hexVal(s[1:2])
		b, ok3 := hexVal(s[2:3])
		if !ok1 || !ok2 || !ok3 {
			return RGB{}, false
		}
		return RGB{uint8(r * 17), uint8(g * 17), uint8(b * 17)}, true
	case 6:
		vals := make([]int, 6)
		for i := 0; i < 6; i++ {
			v, ok := hexVal(s[i : i+1])
			if !ok {
				return RGB{}, false
			}
			vals[i] = v
		}
		return RGB{uint8(vals[0]<<4 | vals[1]), uint8(vals[2]<<4 | vals[3]), uint8(vals[4]<<4 | vals[5])}, true
	case 8:
		// 忽略透明度通道
		return parseHex(s[:6])
	}
	return RGB{}, false
}

func parsePercent(tok string) (float64, bool) {
	tok = strings.TrimSpace(strings.TrimSuffix(tok, "%"))
	v, err := strconv.ParseFloat(tok, 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, false
	}
	return v, true
}

// Parse 解析 #RGB / #RRGGBB（# 可省略）、rgb(r,g,b) 或 hsl(h,s%,l%)。
func Parse(s string) (RGB, error) {
	t := strings.TrimSpace(strings.ToLower(s))
	if t == "" {
		return RGB{}, i18n.E("err.color.parse", s)
	}
	if strings.HasPrefix(t, "#") || (len(t) == 3 || len(t) == 6 || len(t) == 8) {
		if strings.HasPrefix(t, "#") || !strings.ContainsAny(t, "(),% ") {
			if c, ok := parseHex(t); ok {
				return c, nil
			}
		}
	}
	if strings.HasPrefix(t, "rgb") && strings.Contains(t, "(") {
		inner := t[strings.Index(t, "(")+1:]
		inner = strings.TrimSuffix(strings.TrimSpace(inner), ")")
		inner = strings.ReplaceAll(inner, "/", " ")
		parts := strings.FieldsFunc(inner, func(r rune) bool { return r == ',' || r == ' ' || r == '\t' })
		if len(parts) >= 3 {
			r, e1 := strconv.ParseFloat(strings.TrimSpace(parts[0]), 64)
			g, e2 := strconv.ParseFloat(strings.TrimSpace(parts[1]), 64)
			b, e3 := strconv.ParseFloat(strings.TrimSpace(parts[2]), 64)
			if e1 == nil && e2 == nil && e3 == nil &&
				!math.IsNaN(r) && !math.IsInf(r, 0) &&
				!math.IsNaN(g) && !math.IsInf(g, 0) &&
				!math.IsNaN(b) && !math.IsInf(b, 0) {
				return RGB{clampByte(r), clampByte(g), clampByte(b)}, nil
			}
		}
	}
	if strings.HasPrefix(t, "hsl") && strings.Contains(t, "(") {
		inner := t[strings.Index(t, "(")+1:]
		inner = strings.TrimSuffix(strings.TrimSpace(inner), ")")
		parts := strings.FieldsFunc(inner, func(r rune) bool { return r == ',' || r == ' ' || r == '\t' })
		if len(parts) >= 3 {
			h, ok1 := parsePercent(parts[0])
			s, ok2 := parsePercent(parts[1])
			l, ok3 := parsePercent(parts[2])
			if ok1 && ok2 && ok3 {
				return FromHSL(h, s, l), nil
			}
		}
	}
	if strings.HasPrefix(t, "hsv") && strings.Contains(t, "(") {
		inner := t[strings.Index(t, "(")+1:]
		inner = strings.TrimSuffix(strings.TrimSpace(inner), ")")
		parts := strings.FieldsFunc(inner, func(r rune) bool { return r == ',' || r == ' ' || r == '\t' })
		if len(parts) >= 3 {
			h, ok1 := parsePercent(parts[0])
			s, ok2 := parsePercent(parts[1])
			v, ok3 := parsePercent(parts[2])
			if ok1 && ok2 && ok3 {
				return FromHSV(h, s, v), nil
			}
		}
	}
	if strings.HasPrefix(t, "cmyk") && strings.Contains(t, "(") {
		inner := t[strings.Index(t, "(")+1:]
		inner = strings.TrimSuffix(strings.TrimSpace(inner), ")")
		parts := strings.FieldsFunc(inner, func(r rune) bool { return r == ',' || r == ' ' || r == '\t' })
		if len(parts) >= 4 {
			cy, ok1 := parsePercent(parts[0])
			m, ok2 := parsePercent(parts[1])
			y, ok3 := parsePercent(parts[2])
			k, ok4 := parsePercent(parts[3])
			if ok1 && ok2 && ok3 && ok4 {
				return FromCMYK(cy, m, y, k), nil
			}
		}
	}
	return RGB{}, i18n.E("err.color.parse", s)
}

// FromHSL 把 HSL（色相 0-360，饱和度 / 亮度 0-100）转为 RGB。
func FromHSL(h, s, l float64) RGB {
	h = math.Mod(h, 360)
	if h < 0 {
		h += 360
	}
	if s < 0 {
		s = 0
	}
	if s > 100 {
		s = 100
	}
	if l < 0 {
		l = 0
	}
	if l > 100 {
		l = 100
	}
	hn := h / 360
	sn := s / 100
	ln := l / 100
	var r, g, b float64
	if sn == 0 {
		r, g, b = ln, ln, ln
	} else {
		var q float64
		if ln < 0.5 {
			q = ln * (1 + sn)
		} else {
			q = ln + sn - ln*sn
		}
		p := 2*ln - q
		hue := func(t float64) float64 {
			if t < 0 {
				t++
			}
			if t > 1 {
				t--
			}
			switch {
			case t < 1.0/6:
				return p + (q-p)*6*t
			case t < 0.5:
				return q
			case t < 2.0/3:
				return p + (q-p)*(2.0/3-t)*6
			}
			return p
		}
		r = hue(hn + 1.0/3)
		g = hue(hn)
		b = hue(hn - 1.0/3)
	}
	return RGB{clampByte(r * 255), clampByte(g * 255), clampByte(b * 255)}
}

// ToHSL 把 RGB 转为 HSL。
func ToHSL(c RGB) (h, s, l float64) {
	r := float64(c.R) / 255
	g := float64(c.G) / 255
	b := float64(c.B) / 255
	maxv := math.Max(r, math.Max(g, b))
	minv := math.Min(r, math.Min(g, b))
	l = (maxv + minv) / 2
	if maxv == minv {
		return 0, 0, l * 100
	}
	d := maxv - minv
	if l > 0.5 {
		s = d / (2 - maxv - minv)
	} else {
		s = d / (maxv + minv)
	}
	switch maxv {
	case r:
		h = (g - b) / d
		if g < b {
			h += 6
		}
	case g:
		h = (b-r)/d + 2
	default:
		h = (r-g)/d + 4
	}
	h *= 60
	return h, s * 100, l * 100
}

// ToHSV 把 RGB 转为 HSV。
func ToHSV(c RGB) (h, s, v float64) {
	r := float64(c.R) / 255
	g := float64(c.G) / 255
	b := float64(c.B) / 255
	maxv := math.Max(r, math.Max(g, b))
	minv := math.Min(r, math.Min(g, b))
	v = maxv
	d := maxv - minv
	if maxv == 0 {
		return 0, 0, 0
	}
	s = d / maxv
	if d == 0 {
		return 0, s * 100, v * 100
	}
	switch maxv {
	case r:
		h = (g - b) / d
		if g < b {
			h += 6
		}
	case g:
		h = (b-r)/d + 2
	default:
		h = (r-g)/d + 4
	}
	return h * 60, s * 100, v * 100
}

// FormatRGB / FormatHSL / FormatHSV 生成常用 CSS / 调试文本。
func FormatRGB(c RGB) string {
	return fmt.Sprintf("rgb(%d, %d, %d)", c.R, c.G, c.B)
}

func FormatHSL(c RGB) string {
	h, s, l := ToHSL(c)
	return fmt.Sprintf("hsl(%d, %d%%, %d%%)", int(math.Round(h)), int(math.Round(s)), int(math.Round(l)))
}

func FormatHSV(c RGB) string {
	h, s, v := ToHSV(c)
	return fmt.Sprintf("hsv(%d, %d%%, %d%%)", int(math.Round(h)), int(math.Round(s)), int(math.Round(v)))
}
