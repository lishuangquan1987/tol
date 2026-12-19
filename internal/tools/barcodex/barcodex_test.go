package barcodex

import (
	"bytes"
	"image/png"
	"strings"
	"testing"
)

func TestCode128PatternsValid(t *testing.T) {
	for i, p := range code128Patterns {
		if i == code128Stop {
			if len(p) != 13 || p[0] != '1' || p[len(p)-1] != '1' {
				t.Fatalf("停止符图案异常: %q", p)
			}
			continue
		}
		if len(p) != 11 || p[0] != '1' || p[len(p)-1] != '0' {
			t.Fatalf("符号 %d 图案异常: %q", i, p)
		}
		runs := 1
		ones := 0
		for j := 1; j < len(p); j++ {
			if p[j] != p[j-1] {
				runs++
			}
		}
		for j := 0; j < len(p); j++ {
			if p[j] == '1' {
				ones++
			}
		}
		if runs != 6 {
			t.Fatalf("符号 %d 应为 6 段且 6 个黑模块: runs=%d ones=%d %q", i, runs, ones, p)
		}
	}
}

func TestCode128DigitsUsesC(t *testing.T) {
	// 123456：StartC(105) + 12 + 34 + 56，校验位 (105+12+68+168)%103=44。
	pat, err := Encode("123456", Code128)
	if err != nil {
		t.Fatal(err)
	}
	want := code128Patterns[105] + code128Patterns[12] + code128Patterns[34] + code128Patterns[56] + code128Patterns[44] + code128Patterns[106]
	if got := modulesString(pat.Modules); got != want {
		t.Fatalf("编码不符\n got=%s\nwant=%s", got, want)
	}
	if pat.QuietLeft != 10 || pat.QuietRight != 10 {
		t.Fatalf("静区异常: %+v", pat)
	}
}

func TestCode128MixedSwitches(t *testing.T) {
	// "AB1234x"：StartB, A, B, CodeC, 12, 34, CodeB, x。
	pat, err := Encode("AB1234x", Code128)
	if err != nil {
		t.Fatal(err)
	}
	seq := []int{104, 'A' - 32, 'B' - 32, 99, 12, 34, 100, 'x' - 32}
	sum := seq[0]
	for i := 1; i < len(seq); i++ {
		sum += seq[i] * i
	}
	seq = append(seq, sum%103, 106)
	var b strings.Builder
	for _, v := range seq {
		b.WriteString(code128Patterns[v])
	}
	if got := modulesString(pat.Modules); got != b.String() {
		t.Fatalf("混合编码不符\n got=%s\nwant=%s", got, b.String())
	}
}

func TestCode128OddDigits(t *testing.T) {
	// 奇数位纯数字：首位留在 B，其后偶数位切 C。
	pat, err := Encode("12345", Code128)
	if err != nil {
		t.Fatal(err)
	}
	seq := []int{104, 17, 99, 23, 45}
	sum := seq[0]
	for i := 1; i < len(seq); i++ {
		sum += seq[i] * i
	}
	seq = append(seq, sum%103, 106)
	var want strings.Builder
	for _, v := range seq {
		want.WriteString(code128Patterns[v])
	}
	if got := modulesString(pat.Modules); got != want.String() {
		t.Fatalf("奇数位编码不符")
	}
}

func TestCode128Errors(t *testing.T) {
	if _, err := Encode("", Code128); err == nil {
		t.Fatal("空输入应报错")
	}
	if _, err := Encode("中文", Code128); err == nil {
		t.Fatal("非 ASCII 应报错")
	}
	if _, err := Encode("a\nb", Code128); err == nil {
		t.Fatal("控制字符应报错")
	}
}

func TestEAN13CheckDigit(t *testing.T) {
	// 标准示例 590123412345 -> 校验位 7。
	got, err := EAN13CheckDigit("590123412345")
	if err != nil {
		t.Fatal(err)
	}
	if got != 7 {
		t.Fatalf("check = %d, want 7", got)
	}
	if _, err := EAN13CheckDigit("123"); err == nil {
		t.Fatal("长度不足应报错")
	}
	if _, err := EAN13CheckDigit("12345678901x"); err == nil {
		t.Fatal("非数字应报错")
	}
}

func TestEAN13EncodeAndValidate(t *testing.T) {
	pat, err := Encode("5901234123457", EAN13)
	if err != nil {
		t.Fatal(err)
	}
	if len(pat.Modules) != 95 || pat.QuietLeft != 11 || pat.QuietRight != 7 {
		t.Fatalf("模块长度/静区异常: len=%d ql=%d qr=%d", len(pat.Modules), pat.QuietLeft, pat.QuietRight)
	}
	if got := modulesString(pat.Modules); len(got) != 95 || got[:3] != "101" || got[len(got)-3:] != "101" || got[45:50] != "01010" {
		t.Fatalf("保护符位置异常: %s", got)
	}
	// 12 位输入自动补校验位，应与 13 位结果一致。
	pat12, err := Encode("590123412345", EAN13)
	if err != nil {
		t.Fatal(err)
	}
	if modulesString(pat12.Modules) != modulesString(pat.Modules) {
		t.Fatal("12 位自动补校验位结果与 13 位不一致")
	}
	if _, err := Encode("5901234123458", EAN13); err == nil {
		t.Fatal("错误校验位应报错")
	}
	for _, bad := range []string{"", "12345678901", "12345678901234", "59012341234x"} {
		if _, err := Encode(bad, EAN13); err == nil {
			t.Fatalf("%q 应报错", bad)
		}
	}
	if _, err := Encode("abc", Symbology("code39")); err == nil {
		t.Fatal("不支持制式应报错")
	}
}

func TestRenderSVGAndPNG(t *testing.T) {
	svg, err := SVG("123456", Code128, 2, 60)
	if err != nil {
		t.Fatal(err)
	}
	// 123456 共 6 个符号（StartC + 3 数据 + 校验 + 停止），模块数 11*5+13=68，加 20 静区，宽 176。
	if !strings.Contains(svg, `width="176" height="60"`) || !strings.Contains(svg, `fill="#000000"`) {
		t.Fatalf("SVG 尺寸/内容异常: %s", svg)
	}
	if strings.Contains(svg, `fill="#000000"")`) {
		t.Fatal("SVG 不应有未闭合属性")
	}
	data, err := PNG("5901234123457", EAN13, 2, 50)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(data, []byte{0x89, 'P', 'N', 'G'}) {
		t.Fatal("PNG 魔数错误")
	}
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if b := img.Bounds(); b.Dx() != 113*2 || b.Dy() != 50 {
		t.Fatalf("PNG 尺寸异常: %v", b)
	}
	// 左侧静区应为白色，首个黑条从 11 个模块处开始。
	if r, g, bl, _ := img.At(5, 10).RGBA(); r>>8 != 0xff || g>>8 != 0xff || bl>>8 != 0xff {
		t.Fatal("左侧静区应为白色")
	}
	if r, _, _, _ := img.At(11*2, 10).RGBA(); r>>8 != 0 {
		t.Fatal("首模块应为黑色")
	}
}

func modulesString(mods []bool) string {
	var b strings.Builder
	for _, m := range mods {
		if m {
			b.WriteByte('1')
		} else {
			b.WriteByte('0')
		}
	}
	return b.String()
}
