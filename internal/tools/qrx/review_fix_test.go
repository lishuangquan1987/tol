package qrx

import (
	"bytes"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"image"
	"image/color"
	"image/png"
	"strings"
	"testing"
	"time"

	"github.com/lishuangquan1987/tol/internal/i18n"
)

func fixBQRKey(t *testing.T, err error, key string) {
	t.Helper()
	if err == nil {
		t.Fatalf("expected error with key %s, got nil", key)
	}
	var ie *i18n.Error
	if !errors.As(err, &ie) || ie.Key != key {
		t.Fatalf("error = %v (%T), want key %s", err, err, key)
	}
}

// fixBHeaderOnlyPNG 只有签名 + IHDR + IEND，DecodeConfig 可读尺寸但无像素数据。
// 用它验证解码器在完整解码（分配像素）之前就按配置完成像素预算检查。
func fixBHeaderOnlyPNG(w, h uint32) []byte {
	sig := []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}
	ihdrData := make([]byte, 13)
	binary.BigEndian.PutUint32(ihdrData[0:4], w)
	binary.BigEndian.PutUint32(ihdrData[4:8], h)
	ihdrData[8] = 8 // bit depth
	ihdrData[9] = 2 // color type RGB
	chunk := func(typ string, data []byte) []byte {
		b := make([]byte, 0, 12+len(data))
		b = binary.BigEndian.AppendUint32(b, uint32(len(data)))
		b = append(b, typ...)
		b = append(b, data...)
		crc := crc32.NewIEEE()
		_, _ = crc.Write([]byte(typ))
		_, _ = crc.Write(data)
		b = binary.BigEndian.AppendUint32(b, crc.Sum32())
		return b
	}
	out := append([]byte(nil), sig...)
	out = append(out, chunk("IHDR", ihdrData)...)
	out = append(out, chunk("IEND", nil)...)
	return out
}

func TestFixBDecodeRejectsHugeImageBeforeFullDecode(t *testing.T) {
	huge := fixBHeaderOnlyPNG(100000, 100000)
	start := time.Now()
	_, err := Decode(huge)
	fixBQRKey(t, err, "err.qr.decode_too_large")
	if d := time.Since(start); d > time.Second {
		t.Fatalf("Decode took %v; should reject from the header only", d)
	}
	// 4000 万像素上限边界：超过 1 像素即拒绝，恰好等于上限时通过预算检查，
	// 随后完整解码因缺少像素数据失败（err.qr.decode_image）。
	_, err = Decode(fixBHeaderOnlyPNG(8000, 5001))
	fixBQRKey(t, err, "err.qr.decode_too_large")
	_, err = Decode(fixBHeaderOnlyPNG(8000, 5000))
	fixBQRKey(t, err, "err.qr.decode_image")
}

// fixBBitStream 是测试用的按位写入器（MSB 优先）。
type fixBBitStream struct {
	bytes []byte
	nbits int
}

func (b *fixBBitStream) put(v, n int) {
	for i := n - 1; i >= 0; i-- {
		if b.nbits%8 == 0 {
			b.bytes = append(b.bytes, 0)
		}
		if (v>>uint(i))&1 == 1 {
			b.bytes[len(b.bytes)-1] |= 1 << uint(7-b.nbits%8)
		}
		b.nbits++
	}
}

func TestFixBDecodeSegmentsUnsupportedModes(t *testing.T) {
	for _, mode := range []int{3, 6, 8, 10, 11, 12, 13, 14, 15} {
		var b fixBBitStream
		b.put(mode, 4)
		b.put(0, 16) // 给不支持的模式补一些位，旧实现会在 default 分支返回部分结果
		_, err := decodeSegments(b.bytes, 1)
		fixBQRKey(t, err, "err.qr.decode_unsupported")
		var ie *i18n.Error
		if errors.As(err, &ie) && len(ie.Args) != 1 {
			t.Errorf("mode %d: unsupported error args = %v", mode, ie.Args)
		}
	}
	// Kanji（模式 8）：旧实现会跳过 13 位/字符并在文本为空时返回成功；现在必须报错。
	var kanji fixBBitStream
	kanji.put(8, 4)
	kanji.put(1, 8) // 版本 1 的汉字字符数 8 位
	kanji.put(0, 13)
	if _, err := decodeSegments(kanji.bytes, 1); err == nil {
		t.Fatal("Kanji segment must not silently decode as empty success")
	} else {
		fixBQRKey(t, err, "err.qr.decode_unsupported")
	}
}

func TestFixBDecodeSegmentsEmptyResult(t *testing.T) {
	if _, err := decodeSegments(nil, 1); err == nil {
		t.Fatal("empty data must fail")
	} else {
		fixBQRKey(t, err, "err.qr.decode_empty_result")
	}
	var term fixBBitStream
	term.put(0, 4) // 只有结束符
	if _, err := decodeSegments(term.bytes, 1); err == nil {
		t.Fatal("terminator-only payload must fail")
	} else {
		fixBQRKey(t, err, "err.qr.decode_empty_result")
	}
	// 只有 FNC1 + 结束符也没有可读内容。
	var fnc1Only fixBBitStream
	fnc1Only.put(5, 4)
	fnc1Only.put(0, 4)
	_, err := decodeSegments(fnc1Only.bytes, 1)
	fixBQRKey(t, err, "err.qr.decode_empty_result")
}

func TestFixBDecodeSegmentsFNC1SecondPositionConsumesIndicator(t *testing.T) {
	// FNC1 第一位置（模式 5）：无附加位。
	var first fixBBitStream
	first.put(5, 4)
	first.put(4, 4)
	first.put(1, 8)
	first.put('A', 8)
	first.put(0, 4)
	got, err := decodeSegments(first.bytes, 1)
	if err != nil || got != "A" {
		t.Fatalf("FNC1 first position = %q, %v", got, err)
	}
	// FNC1 第二位置（模式 9）：后跟 8 位应用指示符（0x2A），必须被消费，
	// 否则接下来的 4 位会被误当成新的段模式。
	var second fixBBitStream
	second.put(5, 4) // FNC1
	second.put(9, 4) // 第二位置
	second.put(0x2A, 8)
	second.put(4, 4) // 字节模式
	second.put(2, 8)
	second.put('O', 8)
	second.put('K', 8)
	second.put(0, 4)
	got, err = decodeSegments(second.bytes, 1)
	if err != nil || got != "OK" {
		t.Fatalf("FNC1 second position = %q, %v", got, err)
	}
}

func fixBSmallLogoPNG(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 8, 8))
	for y := 0; y < 8; y++ {
		for x := 0; x < 8; x++ {
			img.SetRGBA(x, y, color.RGBA{R: 255, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestFixBLogoLimits(t *testing.T) {
	// 像素预算：只有 PNG 头、声称 3000×3000（900 万像素 > 400 万）的 Logo 在完整
	// 解码前被拒绝（单张与批量一致）。
	hugeLogo := fixBHeaderOnlyPNG(3000, 3000)
	_, err := EncodePNG("hello", "M", 200, hugeLogo)
	fixBQRKey(t, err, "err.qr.logo_pixels")
	_, err = EncodePNGStyled("hello", "M", 200, hugeLogo, "#000000", "#ffffff")
	fixBQRKey(t, err, "err.qr.logo_pixels")
	_, err = BatchZIP([]string{"a", "b"}, "M", 200, hugeLogo)
	fixBQRKey(t, err, "err.qr.logo_pixels")
	_, err = BatchZIPStyled([]string{"a", "b"}, "M", 200, hugeLogo, "#000000", "#ffffff")
	fixBQRKey(t, err, "err.qr.logo_pixels")

	// 字节预算：超过 2 MiB 的 Logo 在解码前被拒绝。
	oversized := bytes.Repeat([]byte{0}, MaxLogoBytes+1)
	_, err = EncodePNG("hello", "M", 200, oversized)
	fixBQRKey(t, err, "err.qr.logo_too_large")
	_, err = BatchZIP([]string{"a"}, "M", 200, oversized)
	fixBQRKey(t, err, "err.qr.logo_too_large")

	// 无效图片仍然报 logo_decode；正常小 Logo 批量导出不受影响。
	_, err = EncodePNG("hello", "M", 200, []byte("not image"))
	fixBQRKey(t, err, "err.qr.logo_decode")
	if data, err := BatchZIP([]string{"a", "b"}, "M", 200, fixBSmallLogoPNG(t)); err != nil || len(data) == 0 {
		t.Fatalf("valid small logo batch: %v", err)
	}
}

func TestFixBSVGColorInvalidMatchesPNG(t *testing.T) {
	_, errSVG := SVGColor("hello", "M", "bad", "#ffffff")
	fixBQRKey(t, errSVG, "err.qr.color")
	_, errPNG := EncodePNGStyled("hello", "M", 200, nil, "bad", "#ffffff")
	fixBQRKey(t, errPNG, "err.qr.color")
	_, errSVG = SVGColor("hello", "M", "#000000", "")
	fixBQRKey(t, errSVG, "err.qr.color")
	_, errPNG = EncodePNGStyled("hello", "M", 200, nil, "#000000", "")
	fixBQRKey(t, errPNG, "err.qr.color")
	_, errSVG = SVGColor("hello", "M", "", "#ffffff")
	fixBQRKey(t, errSVG, "err.qr.color")

	// 合法颜色仍正常输出并写入 SVG。
	svg, err := SVGColor("hello", "M", "#112233", "#fafafa")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(svg, `fill="#112233"`) || !strings.Contains(svg, `fill="#fafafa"`) {
		t.Fatalf("valid SVGColor output: %.120s", svg)
	}
}
