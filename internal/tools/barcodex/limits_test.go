package barcodex

import (
	"errors"
	"strings"
	"testing"

	"github.com/lishuangquan1987/tol/internal/i18n"
)

func TestCode128MaxLength(t *testing.T) {
	ok := strings.Repeat("A", MaxCode128Bytes)
	if _, err := Encode(ok, Code128); err != nil {
		t.Fatalf("exactly %d bytes should encode: %v", MaxCode128Bytes, err)
	}
	tooLong := strings.Repeat("A", MaxCode128Bytes+1)
	if _, err := Encode(tooLong, Code128); err == nil {
		t.Fatalf("%d bytes should be rejected", len(tooLong))
	}
	if _, err := SVG(tooLong, Code128, 2, 80); err == nil {
		t.Fatal("SVG should reject overlong Code 128 content")
	}
	if _, err := PNG(tooLong, Code128, 2, 80); err == nil {
		t.Fatal("PNG should reject overlong Code 128 content")
	}
}

func TestNormalizeSize(t *testing.T) {
	cases := []struct {
		module, height int
		wm, wh         int
	}{
		{0, 0, 2, 80},
		{20, 500, 12, 400},
		{3, 100, 3, 100},
		{1, 10, 1, 24},
	}
	for _, c := range cases {
		m, h := NormalizeSize(c.module, c.height)
		if m != c.wm || h != c.wh {
			t.Errorf("NormalizeSize(%d,%d)=(%d,%d), want (%d,%d)", c.module, c.height, m, h, c.wm, c.wh)
		}
	}
}

func TestFixBBarcodePNGPixelBudget(t *testing.T) {
	// Code 128 上限 512 字符 + 模块 8 + 高度 240：宽度 45496 px、高度 240 px，
	// 共约 1092 万像素（RGBA 约 43.7 MB），超过 800 万像素预算必须在分配前拒绝。
	content := strings.Repeat("A", MaxCode128Bytes)
	_, err := PNG(content, Code128, 8, 240)
	if err == nil {
		t.Fatal("oversized barcode bitmap should be rejected")
	}
	var ie *i18n.Error
	if !errors.As(err, &ie) || ie.Key != "err.barcode.too_large" {
		t.Fatalf("error = %v (%T), want key err.barcode.too_large", err, err)
	}
	// 错误文案应说明实际像素尺寸与上限（本地化结构化参数）。
	if len(ie.Args) != 3 {
		t.Fatalf("too_large args = %v, want width/height/megapixels", ie.Args)
	}
	if zh := ie.Localize(i18n.ZhHans); !strings.Contains(zh, "45496×240") {
		t.Fatalf("zh error should include dimensions: %s", zh)
	}
	if en := ie.Localize(i18n.En); !strings.Contains(en, "45496") || !strings.Contains(en, "megapixel") {
		t.Fatalf("en error should include dimensions/limit: %s", en)
	}

	// 同一内容的 SVG 是矢量输出，不分配像素缓冲，仍可生成（宽度与预算拒绝的位图一致）。
	svg, err := SVG(content, Code128, 8, 240)
	if err != nil {
		t.Fatalf("SVG should stay available at the same size: %v", err)
	}
	if !strings.Contains(svg, `width="45496" height="240"`) {
		t.Fatalf("SVG dimensions mismatch")
	}

	// 预算内的尺寸仍正常生成 PNG。
	for _, tc := range []struct {
		content string
		sym     Symbology
		module  int
		height  int
	}{
		{content, Code128, 2, 80},  // 11374 × 80 ≈ 0.91M px
		{content, Code128, 8, 100}, // 45496 × 100 ≈ 4.55M px
		{"5901234123457", EAN13, 12, 400},
	} {
		if data, err := PNG(tc.content, tc.sym, tc.module, tc.height); err != nil || len(data) == 0 {
			t.Fatalf("PNG within budget (%s, module=%d height=%d) failed: %v", tc.sym, tc.module, tc.height, err)
		}
	}
}
