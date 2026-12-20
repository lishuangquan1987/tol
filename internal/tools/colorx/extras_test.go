package colorx

import (
	"math"
	"testing"
)

func channelDiff(a, b RGB) int {
	max := func(x, y int) int {
		if x > y {
			return x
		}
		return y
	}
	d := func(x, y uint8) int {
		v := int(x) - int(y)
		if v < 0 {
			v = -v
		}
		return v
	}
	return max(d(a.R, b.R), max(d(a.G, b.G), d(a.B, b.B)))
}

func TestHSVCMYKRoundTripAndParse(t *testing.T) {
	colors := []RGB{
		{0x25, 0x63, 0xeb},
		{255, 128, 0},
		{0, 0, 0},
		{255, 255, 255},
		{0x80, 0x80, 0x80},
	}
	for _, c := range colors {
		if got := FromHSV(0, 0, 0); got != (RGB{}) {
			t.Fatalf("FromHSV black = %v", got)
		}
		got, err := Parse(FormatHSV(c))
		if err != nil {
			t.Fatalf("Parse(%s): %v", FormatHSV(c), err)
		}
		if d := channelDiff(got, c); d > 3 {
			t.Errorf("HSV roundtrip %v -> %s -> %v (max diff %d)", c, FormatHSV(c), got, d)
		}
		got, err = Parse(FormatCMYK(c))
		if err != nil {
			t.Fatalf("Parse(%s): %v", FormatCMYK(c), err)
		}
		if d := channelDiff(got, c); d > 3 {
			t.Errorf("CMYK roundtrip %v -> %s -> %v (max diff %d)", c, FormatCMYK(c), got, d)
		}
	}
	if got := FromHSV(0, 100, 100); got != (RGB{255, 0, 0}) {
		t.Errorf("hsv red = %v", got)
	}
	if got := FromHSV(120, 100, 100); got != (RGB{0, 255, 0}) {
		t.Errorf("hsv green = %v", got)
	}
	if got, err := Parse("hsv(0, 100%, 100%)"); err != nil || got != (RGB{255, 0, 0}) {
		t.Errorf("parse hsv = %v, %v", got, err)
	}
	if got, err := Parse("cmyk(0%, 100%, 100%, 0%)"); err != nil || got != (RGB{255, 0, 0}) {
		t.Errorf("parse cmyk = %v, %v", got, err)
	}
	if got := FormatCMYK(RGB{255, 128, 0}); got != "cmyk(0%, 50%, 100%, 0%)" {
		t.Errorf("orange CMYK = %s", got)
	}
	if got := FormatCMYK(RGB{0x25, 0x63, 0xeb}); got != "cmyk(84%, 58%, 0%, 8%)" {
		t.Errorf("#2563eb CMYK = %s", got)
	}
	for _, bad := range []string{"hsv(1, 2)", "hsv(1, 2%, x)", "cmyk(1%, 2%, 3%)", "cmyk(a,b,c,d)"} {
		if _, err := Parse(bad); err == nil {
			t.Errorf("Parse(%q) should error", bad)
		}
	}
}

func TestLuminanceAndContrast(t *testing.T) {
	black := RGB{0, 0, 0}
	white := RGB{255, 255, 255}
	if Luminance(black) != 0 || math.Abs(Luminance(white)-1) > 1e-12 {
		t.Fatalf("luminance black=%v white=%v", Luminance(black), Luminance(white))
	}
	if got := ContrastRatio(white, black); math.Abs(got-21) > 1e-9 {
		t.Fatalf("white/black contrast = %v", got)
	}
	if got := ContrastRatio(black, white); math.Abs(got-21) > 1e-9 {
		t.Fatalf("black/white contrast = %v", got)
	}
	blue := RGB{0x25, 0x63, 0xeb}
	if got := ContrastRatio(blue, white); math.Abs(got-5.169) > 0.002 {
		t.Errorf("#2563eb on white = %.4f, want ~5.17", got)
	}
	if got := ContrastRatio(blue, black); math.Abs(got-4.063) > 0.002 {
		t.Errorf("#2563eb on black = %.4f, want ~4.06", got)
	}
	if got := ContrastRatio(blue, blue); math.Abs(got-1) > 1e-12 {
		t.Errorf("same color contrast = %v", got)
	}
	cases := []struct {
		ratio float64
		want  ContrastLevel
	}{
		{21, ContrastAAA},
		{7, ContrastAAA},
		{6.999, ContrastAA},
		{4.5, ContrastAA},
		{4.499, ContrastAALarge},
		{3, ContrastAALarge},
		{2.999, ContrastFail},
		{1, ContrastFail},
	}
	for _, c := range cases {
		if got := ContrastLevelFor(c.ratio); got != c.want {
			t.Errorf("ContrastLevelFor(%v) = %v, want %v", c.ratio, got, c.want)
		}
	}
}
