package imgx

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/gif"
	"image/png"
	"testing"
)

func samplePNG(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetRGBA(x, y, color.RGBA{R: uint8(x), G: uint8(y), B: 128, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestInfoResizeAndFavicon(t *testing.T) {
	data := samplePNG(t, 100, 50)
	info, err := Info(data)
	if err != nil {
		t.Fatal(err)
	}
	if info.Format != "png" || info.Width != 100 || info.Height != 50 || info.Bytes != len(data) {
		t.Fatalf("info: %+v", info)
	}
	out, err := Resize(data, Options{MaxWidth: 50, Format: "jpeg", Quality: 70})
	if err != nil {
		t.Fatal(err)
	}
	info2, err := Info(out)
	if err != nil {
		t.Fatal(err)
	}
	if info2.Format != "jpeg" || info2.Width != 50 || info2.Height != 25 {
		t.Fatalf("resized: %+v", info2)
	}
	// 限制高度
	out2, err := Resize(data, Options{MaxHeight: 10})
	if err != nil {
		t.Fatal(err)
	}
	info3, _ := Info(out2)
	if info3.Width != 20 || info3.Height != 10 {
		t.Fatalf("resized2: %+v", info3)
	}
	ico, err := Favicon(data)
	if err != nil {
		t.Fatal(err)
	}
	if len(ico) < 6 || binary.LittleEndian.Uint16(ico[2:4]) != 1 || binary.LittleEndian.Uint16(ico[4:6]) != 3 {
		t.Fatalf("ico header: % x", ico[:6])
	}
	if ico[6] != 16 || ico[7] != 16 {
		t.Fatalf("first entry: %d x %d", ico[6], ico[7])
	}
	if _, err := Info([]byte("not an image")); err == nil {
		t.Fatal("bad image should error")
	}
	if _, err := Resize(data, Options{Format: "webp"}); err == nil {
		t.Fatal("bad format should error")
	}
	if _, err := FaviconSizes(data, []int{300}); err == nil {
		t.Fatal("bad size should error")
	}
}

func TestSampleImage(t *testing.T) {
	data := Sample()
	info, err := Info(data)
	if err != nil {
		t.Fatal(err)
	}
	if info.Format != "png" || info.Width != 320 || info.Height != 200 || info.Bytes != len(data) {
		t.Fatalf("info=%+v", info)
	}
}

func TestGIFDecodeRegistered(t *testing.T) {
	pal := color.Palette{color.Black, color.White}
	img := image.NewPaletted(image.Rect(0, 0, 2, 2), pal)
	img.SetColorIndex(1, 1, 1)
	var buf bytes.Buffer
	if err := gif.Encode(&buf, img, nil); err != nil {
		t.Fatal(err)
	}
	info, err := Info(buf.Bytes())
	if err != nil {
		t.Fatalf("GIF should decode: %v", err)
	}
	if info.Format != "gif" || info.Width != 2 || info.Height != 2 {
		t.Fatalf("gif info = %+v", info)
	}
	out, err := Resize(buf.Bytes(), Options{})
	if err != nil || len(out) == 0 {
		t.Fatalf("GIF resize/convert should work: %v", err)
	}
}
