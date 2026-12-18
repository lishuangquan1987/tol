package qrx

import (
	"archive/zip"
	"bytes"
	"image"
	"image/color"
	"image/png"
	"strings"
	"testing"
)

func TestTemplates(t *testing.T) {
	w, err := Template("wifi", TemplateFields{SSID: "My;Wifi", Password: "p:a\"ss", Hidden: true})
	if err != nil {
		t.Fatal(err)
	}
	if w != `WIFI:T:WPA;S:My\;Wifi;P:p\:a\"ss;H:true;;` {
		t.Fatalf("wifi: %q", w)
	}
	v, err := Template("vcard", TemplateFields{Name: "张三", Phone: "13800000000", Email: "a@b.c"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(v, "FN:张三") || !strings.Contains(v, "END:VCARD") {
		t.Fatalf("vcard: %q", v)
	}
	if g, _ := Template("geo", TemplateFields{Lat: "39.9", Lng: "116.4"}); g != "geo:39.9,116.4?q=39.9,116.4" {
		t.Fatalf("geo: %q", g)
	}
	if s, _ := Template("sms", TemplateFields{Number: "10086", Message: "hi"}); s != "SMSTO:10086:hi" {
		t.Fatalf("sms: %q", s)
	}
	if _, err := Template("nope", TemplateFields{}); err == nil {
		t.Fatal("unknown template should error")
	}
	if _, err := Template("wifi", TemplateFields{}); err == nil {
		t.Fatal("empty wifi should error")
	}
	if c, err := SVGColor("x", "M", "#112233", "#fafafa"); err != nil || !strings.Contains(c, "#112233") {
		t.Fatalf("svgcolor: %v %s", err, c)
	}
}

func TestPNGLogoAndBatch(t *testing.T) {
	data, err := EncodePNG("https://example.com/hello", "H", 480, nil)
	if err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if img.Bounds().Dx() < 200 {
		t.Fatalf("size: %v", img.Bounds())
	}
	// 带 Logo（一张纯红 32x32 图片）
	logo := image.NewRGBA(image.Rect(0, 0, 32, 32))
	for y := 0; y < 32; y++ {
		for x := 0; x < 32; x++ {
			logo.SetRGBA(x, y, color.RGBA{255, 0, 0, 255})
		}
	}
	var lb bytes.Buffer
	_ = png.Encode(&lb, logo)
	withLogo, err := EncodePNG("https://example.com/hello", "H", 480, lb.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Equal(data, withLogo) {
		t.Fatal("logo should change output")
	}
	got, err := Decode(withLogo)
	if err != nil || len(got) == 0 || got[0] != "https://example.com/hello" {
		t.Fatalf("decode logo qr: %v %v", got, err)
	}
	if _, err := EncodePNG("x", "H", 200, []byte("not image")); err == nil {
		t.Fatal("bad logo should error")
	}
	zdata, err := BatchZIP([]string{"a", "", "b"}, "M", 200, nil)
	if err != nil {
		t.Fatal(err)
	}
	zr, err := zip.NewReader(bytes.NewReader(zdata), int64(len(zdata)))
	if err != nil {
		t.Fatal(err)
	}
	if len(zr.File) != 2 {
		t.Fatalf("zip files: %d", len(zr.File))
	}
	if _, err := BatchZIP([]string{" "}, "M", 100, nil); err == nil {
		t.Fatal("empty batch should error")
	}
}

func TestEncodePNGStyled(t *testing.T) {
	data, err := EncodePNGStyled("hello", "M", 200, nil, "#ff0000", "#ffff00")
	if err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	r, g, b, _ := img.At(0, 0).RGBA()
	if r>>8 != 255 || g>>8 != 255 || b>>8 != 0 {
		t.Fatalf("corner color = %d,%d,%d", r>>8, g>>8, b>>8)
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
		t.Fatal("no red module pixel found")
	}
	if _, err := EncodePNGStyled("hello", "M", 200, nil, "bad", "#ffffff"); err == nil {
		t.Fatal("invalid color should error")
	}
}
