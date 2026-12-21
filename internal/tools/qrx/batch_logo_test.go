package qrx

import (
	"archive/zip"
	"bytes"
	"image"
	"image/color"
	"image/png"
	"io"
	"strings"
	"testing"
	"time"
)

func fixBLargeLogoPNG(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetNRGBA(x, y, color.NRGBA{R: uint8(x), G: uint8(y), B: uint8((x + y) / 8), A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func fixBFirstZipEntry(t *testing.T, zdata []byte) []byte {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(zdata), int64(len(zdata)))
	if err != nil {
		t.Fatal(err)
	}
	if len(zr.File) == 0 {
		t.Fatal("zip has no files")
	}
	rc, err := zr.File[0].Open()
	if err != nil {
		t.Fatal(err)
	}
	defer rc.Close()
	b, err := io.ReadAll(rc)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestFixBBatchLogoDecodedOnceAndPixelIdentical(t *testing.T) {
	// 2000×2000（400 万像素，恰好处于 MaxLogoPixels 上限）Logo。
	logo := fixBLargeLogoPNG(t, 2000, 2000)
	// 单张与批量（单行）同内容同参数输出必须逐字节一致：预采样缓存不改变像素结果。
	single, err := EncodePNG("hello", "H", 480, logo)
	if err != nil {
		t.Fatal(err)
	}
	batchOne, err := BatchZIP([]string{"hello"}, "H", 480, logo)
	if err != nil {
		t.Fatal(err)
	}
	if got := fixBFirstZipEntry(t, batchOne); !bytes.Equal(got, single) {
		t.Fatalf("batch logo output differs from single EncodePNG (%d vs %d bytes)", len(got), len(single))
	}

	// 批量 12 行：Logo 只能完整解码一次（hook 计数），耗时远低于每行解码的旧实现。
	lines := make([]string, 12)
	for i := range lines {
		lines[i] = "https://example.com/item/" + strings.Repeat("x", i+1)
	}
	decodes := 0
	logoDecodeHook = func() { decodes++ }
	defer func() { logoDecodeHook = nil }()
	start := time.Now()
	zdata, err := BatchZIPStyled(lines, "M", 480, logo, "#112233", "#fafafa")
	elapsed := time.Since(start)
	if err != nil {
		t.Fatal(err)
	}
	if decodes != 1 {
		t.Fatalf("batch logo decoded %d times, want exactly 1", decodes)
	}
	if elapsed > 5*time.Second {
		t.Fatalf("batch with 4MP logo took %v; logo should be decoded once and cached", elapsed)
	}
	zr, err := zip.NewReader(bytes.NewReader(zdata), int64(len(zdata)))
	if err != nil {
		t.Fatal(err)
	}
	if len(zr.File) != len(lines) {
		t.Fatalf("zip entries = %d, want %d", len(zr.File), len(lines))
	}
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		img, err := png.Decode(rc)
		_ = rc.Close()
		if err != nil {
			t.Fatalf("%s: %v", f.Name, err)
		}
		if b := img.Bounds(); b.Dx() < 200 || b.Dx() > 480 || b.Dy() != b.Dx() {
			t.Fatalf("%s: unexpected size %v", f.Name, b)
		}
	}
}

func TestFixBBatchLogoSampleCache(t *testing.T) {
	ls, err := newLogoSource(fixBSmallLogoPNG(t))
	if err != nil {
		t.Fatal(err)
	}
	s1, err := ls.sample(4)
	if err != nil {
		t.Fatal(err)
	}
	s2, err := ls.sample(4)
	if err != nil {
		t.Fatal(err)
	}
	if s1 != s2 {
		t.Fatal("same target radius should reuse the cached pre-scaled logo sample")
	}
	if len(s1.rgba) != 8*8 {
		t.Fatalf("sample size = %d, want 64", len(s1.rgba))
	}
	s3, err := ls.sample(6)
	if err != nil {
		t.Fatal(err)
	}
	if s3 == s1 || len(s3.rgba) != 12*12 {
		t.Fatalf("different radius should produce its own cached sample: %p len=%d", s3, len(s3.rgba))
	}
}

func TestFixBBatchLogoErrorsAndLimitsPreserved(t *testing.T) {
	// 空输入优先于 Logo 校验（保持先校验批量行再处理 Logo 的顺序）。
	if _, err := BatchZIP([]string{" "}, "M", 200, []byte("bad logo")); err == nil {
		t.Fatal("empty batch should error")
	} else {
		fixBQRKey(t, err, "err.qr.empty")
	}
	// 坏 Logo：批量同样报 logo_decode。
	if _, err := BatchZIP([]string{"a", "b"}, "M", 200, []byte("not image")); err == nil {
		t.Fatal("bad logo should error")
	} else {
		fixBQRKey(t, err, "err.qr.logo_decode")
	}
	// 非法颜色先于 Logo 校验（与原先 BatchZIPStyled 的错误优先级一致）。
	if _, err := BatchZIPStyled([]string{"a"}, "M", 200, []byte("not image"), "bad", "#ffffff"); err == nil {
		t.Fatal("invalid color should error")
	} else {
		fixBQRKey(t, err, "err.qr.color")
	}
	// 超像素 Logo（只有 PNG 头，3000×3000 > 400 万像素）批量同样在解码前拒绝。
	if _, err := BatchZIP([]string{"a"}, "M", 200, fixBHeaderOnlyPNG(3000, 3000)); err == nil {
		t.Fatal("oversized logo pixels should error")
	} else {
		fixBQRKey(t, err, "err.qr.logo_pixels")
	}
	// Logo 字节上限批量同样生效。
	oversized := make([]byte, MaxLogoBytes+1)
	if _, err := BatchZIP([]string{"a"}, "M", 200, oversized); err == nil {
		t.Fatal("oversized logo bytes should error")
	} else {
		fixBQRKey(t, err, "err.qr.logo_too_large")
	}
	// 无 Logo 批量仍正常。
	if data, err := BatchZIP([]string{"a", "b"}, "M", 200, nil); err != nil || len(data) == 0 {
		t.Fatalf("batch without logo: len=%d err=%v", len(data), err)
	}
	// 单张带 Logo 仍正常（不因缓存改造回归）。
	if data, err := EncodePNG("hello", "H", 480, fixBSmallLogoPNG(t)); err != nil || len(data) == 0 {
		t.Fatalf("single encode with logo: len=%d err=%v", len(data), err)
	}
}
