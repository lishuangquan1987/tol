package qrx

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"strings"
	"testing"
)

func renderQR(content, level string, scale, border int) []byte {
	m, err := Matrix(content, level)
	if err != nil {
		panic(err)
	}
	dim := len(m)
	size := (dim + border*2) * scale
	img := image.NewRGBA(image.Rect(0, 0, size, size))
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			img.SetRGBA(x, y, color.RGBA{R: 255, G: 255, B: 255, A: 255})
		}
	}
	for r := 0; r < dim; r++ {
		for c := 0; c < dim; c++ {
			if !m[r][c] {
				continue
			}
			for dy := 0; dy < scale; dy++ {
				for dx := 0; dx < scale; dx++ {
					img.SetRGBA((c+border)*scale+dx, (r+border)*scale+dy, color.RGBA{A: 255})
				}
			}
		}
	}
	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	return buf.Bytes()
}

func TestDecodeGenerated(t *testing.T) {
	cases := []struct {
		content string
		level   string
	}{
		{"hello", "L"},
		{"https://lishuangquan1987.github.io/tol/?q=1&x=abc", "M"},
		{"你好，世界！TOL 工具箱", "Q"},
		{strings.Repeat("TOL-0123456789-", 20), "H"},
		{"1234567890123456789012345678901234567890", "M"},
	}
	for _, tc := range cases {
		data := renderQR(tc.content, tc.level, 6, 4)
		got, err := Decode(data)
		if err != nil {
			t.Fatalf("decode %q (%s): %v", tc.content, tc.level, err)
		}
		if len(got) == 0 || got[0] != tc.content {
			t.Fatalf("decode %q wrong: %q", tc.content, got)
		}
	}
}

func TestDecodeRotatedAndDamaged(t *testing.T) {
	content := "https://example.com/path?token=abc123"
	data := renderQR(content, "H", 8, 4)
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	// 旋转 90 度
	rot := image.NewRGBA(image.Rect(0, 0, img.Bounds().Dy(), img.Bounds().Dx()))
	for y := 0; y < img.Bounds().Dy(); y++ {
		for x := 0; x < img.Bounds().Dx(); x++ {
			rot.SetRGBA(img.Bounds().Dy()-1-y, x, color.RGBAModel.Convert(img.At(x, y)).(color.RGBA))
		}
	}
	got, err := DecodeImage(rot)
	if err != nil || len(got) == 0 || got[0] != content {
		t.Fatalf("rotated decode: got=%v err=%v", got, err)
	}
	// 中心贴一块白色（模拟 logo / 打码）—— H 级纠错应仍可读出
	patched := image.NewRGBA(img.Bounds())
	for y := 0; y < img.Bounds().Dy(); y++ {
		for x := 0; x < img.Bounds().Dx(); x++ {
			patched.SetRGBA(x, y, color.RGBAModel.Convert(img.At(x, y)).(color.RGBA))
		}
	}
	b := img.Bounds()
	cx, cy := b.Dx()/2, b.Dy()/2
	half := b.Dx() / 10
	for y := cy - half; y < cy+half; y++ {
		for x := cx - half; x < cx+half; x++ {
			patched.SetRGBA(x, y, color.RGBA{R: 255, G: 255, B: 255, A: 255})
		}
	}
	got2, err := DecodeImage(patched)
	if err != nil || len(got2) == 0 || got2[0] != content {
		t.Fatalf("damaged decode: got=%v err=%v", got2, err)
	}
}

func TestDecodeEmptyAndInvalid(t *testing.T) {
	if _, err := Decode(nil); err == nil {
		t.Fatal("empty should error")
	}
	if _, err := Decode([]byte("not an image")); err == nil {
		t.Fatal("bad image should error")
	}
	img := image.NewRGBA(image.Rect(0, 0, 64, 64))
	if _, err := DecodeImage(img); err == nil {
		t.Fatal("blank image should not decode")
	}
}
