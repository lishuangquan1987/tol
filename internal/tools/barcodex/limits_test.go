package barcodex

import (
	"strings"
	"testing"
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
