package qrx

import (
	"strings"
	"testing"
)

func TestMatrixAndSVG(t *testing.T) {
	m, err := Matrix("https://example.com", "M")
	if err != nil {
		t.Fatal(err)
	}
	if len(m) < 21 || len(m) != len(m[0]) {
		t.Fatalf("bad matrix size: %d", len(m))
	}
	svg, err := SVG("https://example.com", "H")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(svg, "<svg") || !strings.Contains(svg, "<path fill=\"#000000\"") {
		t.Fatalf("svg: %.80s", svg)
	}
	if _, err := SVG("", "L"); err == nil {
		t.Fatal("empty should error")
	}
	if _, err := Matrix(strings.Repeat("x", 5000), "H"); err == nil {
		t.Fatal("too long should error")
	}
}
