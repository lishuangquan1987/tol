package qrx

import (
	"archive/zip"
	"bytes"
	"image/png"
	"testing"
)

func TestBatchZIPStyledMatchesColors(t *testing.T) {
	data, err := BatchZIPStyled([]string{"alpha", "", "beta"}, "M", 200, nil, "#ff0000", "#00ff00")
	if err != nil {
		t.Fatal(err)
	}
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	if len(zr.File) != 2 {
		t.Fatalf("zip files = %d, want 2", len(zr.File))
	}
	rc, err := zr.File[0].Open()
	if err != nil {
		t.Fatal(err)
	}
	defer rc.Close()
	img, err := png.Decode(rc)
	if err != nil {
		t.Fatal(err)
	}
	r, g, b, _ := img.At(0, 0).RGBA()
	if r>>8 != 0 || g>>8 != 255 || b>>8 != 0 {
		t.Fatalf("background = %d,%d,%d; want green", r>>8, g>>8, b>>8)
	}
	foundRed := false
	bd := img.Bounds()
	for y := bd.Min.Y; y < bd.Max.Y && !foundRed; y++ {
		for x := bd.Min.X; x < bd.Max.X; x++ {
			r, g, b, _ := img.At(x, y).RGBA()
			if r>>8 == 255 && g>>8 == 0 && b>>8 == 0 {
				foundRed = true
				break
			}
		}
	}
	if !foundRed {
		t.Fatal("styled batch PNG should contain red modules")
	}
	if _, err := BatchZIPStyled([]string{"alpha"}, "M", 100, nil, "bad", "#ffffff"); err == nil {
		t.Fatal("invalid color should error")
	}
	if _, err := BatchZIPStyled([]string{" "}, "M", 100, nil, "#000000", "#ffffff"); err == nil {
		t.Fatal("empty batch should error")
	}
}
