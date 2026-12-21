package imgx

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image/color"
	"image/png"
	"strings"
	"testing"

	"github.com/lishuangquan1987/tol/internal/i18n"
)

func review6DIB32Masked(w, h int, px []color.NRGBA, mask []byte) []byte {
	header := make([]byte, 40)
	binary.LittleEndian.PutUint32(header[0:4], 40)
	binary.LittleEndian.PutUint32(header[4:8], uint32(w))
	binary.LittleEndian.PutUint32(header[8:12], uint32(h*2))
	binary.LittleEndian.PutUint16(header[12:14], 1)
	binary.LittleEndian.PutUint16(header[14:16], 32)
	out := append([]byte(nil), header...)
	// px 按图像 y=0 在上的顺序提供；DIB 像素在文件中自底向上存放。
	for y := h - 1; y >= 0; y-- {
		for x := 0; x < w; x++ {
			c := px[y*w+x]
			out = append(out, c.B, c.G, c.R, c.A) // alpha 全 0 的旧式图标
		}
	}
	return append(out, mask...)
}

func TestICOLegacy32bppZeroAlphaUsesANDMask(t *testing.T) {
	px := []color.NRGBA{
		{R: 255, A: 0}, {G: 255, A: 0},
		{B: 255, A: 0}, {R: 255, G: 255, A: 0},
	}
	// 2×2 每行掩码 4 字节；文件自底向上：底行全 0 不透明，顶行 x=1 标记透明。
	mask := []byte{0, 0, 0, 0, 0x40, 0, 0, 0}
	payload := review6DIB32Masked(2, 2, px, mask)
	ico := fixBBuildICO([]fixBIcoTestFrame{{w: 2, h: 2, payload: payload}})
	out, err := Resize(ico, Options{})
	if err != nil {
		t.Fatalf("Resize legacy 32bpp ICO: %v", err)
	}
	img, err := png.Decode(bytes.NewReader(out))
	if err != nil {
		t.Fatalf("decode result PNG: %v", err)
	}
	check := func(x, y int, want color.NRGBA) {
		t.Helper()
		r, g, b, a := img.At(x, y).RGBA()
		got := color.NRGBA{R: uint8(r >> 8), G: uint8(g >> 8), B: uint8(b >> 8), A: uint8(a >> 8)}
		if got != want {
			t.Fatalf("pixel (%d,%d) = %+v, want %+v", x, y, got, want)
		}
	}
	check(0, 0, color.NRGBA{R: 255, A: 255})         // 掩码位 0 → 不透明（不能整张全透明）
	check(1, 0, color.NRGBA{})                       // 掩码位 1 → 透明
	check(0, 1, color.NRGBA{B: 255, A: 255})         // 底行不透明
	check(1, 1, color.NRGBA{R: 255, G: 255, A: 255}) // 底行不透明
}

func TestImageErrorCallsHaveNoExtraFormatArgs(t *testing.T) {
	_, err := FaviconSizes(Sample(), []int{300})
	if err == nil {
		t.Fatal("out-of-range favicon size should error")
	}
	var ie *i18n.Error
	if !errors.As(err, &ie) || ie.Key != "err.image.favicon_size" {
		t.Fatalf("favicon size err = %v", err)
	}
	for _, lang := range []i18n.Lang{i18n.ZhHans, i18n.En} {
		msg := ie.Localize(lang)
		if strings.Contains(msg, "%!") || strings.Contains(msg, "%q") {
			t.Fatalf("favicon error %s rendered raw placeholders: %q", lang, msg)
		}
	}
}
