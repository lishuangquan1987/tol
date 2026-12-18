package colorx

import "testing"

func TestParseAndConvert(t *testing.T) {
	c, err := Parse("#2563eb")
	if err != nil || c != (RGB{0x25, 0x63, 0xeb}) {
		t.Fatalf("hex: %v %v", c, err)
	}
	if got, err := Parse("#fff"); err != nil || got != (RGB{255, 255, 255}) {
		t.Fatalf("short hex: %v %v", got, err)
	}
	if got, err := Parse("rgb(37, 99, 235)"); err != nil || got != c {
		t.Fatalf("rgb: %v %v", got, err)
	}
	if got, err := Parse(FormatHSL(c)); err != nil {
		t.Fatalf("hsl parse: %v", err)
	} else {
		d := int(got.R) - int(c.R)
		if d < 0 {
			d = -d
		}
		if d > 2 {
			t.Fatalf("hsl roundtrip got %v want %v", got, c)
		}
	}
	if _, err := Parse("not-a-color"); err == nil {
		t.Fatal("invalid should error")
	}
	if c.Hex() != "#2563EB" {
		t.Fatalf("hex out: %s", c.Hex())
	}
}
