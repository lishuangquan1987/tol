package imgx

import (
	"bytes"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"image"
	"image/color"
	"image/gif"
	"image/png"
	"testing"
	"time"

	"github.com/lishuangquan1987/tol/internal/i18n"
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

func fixBImgxKey(t *testing.T, err error, key string) {
	t.Helper()
	if err == nil {
		t.Fatalf("expected error with key %s, got nil", key)
	}
	var ie *i18n.Error
	if !errors.As(err, &ie) || ie.Key != key {
		t.Fatalf("error = %v (%T), want key %s", err, err, key)
	}
}

// fixBHeaderOnlyPNG 生成只有签名 + IHDR + IEND 的 PNG：DecodeConfig 能读取尺寸，
// 但没有任何像素数据，不需要分配真实大图即可验证像素预算。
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

func TestFixBInfoHeaderOnlyAndPixelBudget(t *testing.T) {
	// 100000 × 100000 = 100 亿像素（如果完整解码会瞬间耗尽内存）。Info 必须只读
	// 头部并立即返回尺寸；Resize 必须在完整解码前以本地化错误拒绝。
	huge := fixBHeaderOnlyPNG(100000, 100000)
	start := time.Now()
	info, err := Info(huge)
	if err != nil {
		t.Fatalf("Info on header-only huge PNG should work: %v", err)
	}
	if info.Format != "png" || info.Width != 100000 || info.Height != 100000 || info.Bytes != len(huge) {
		t.Fatalf("huge info = %+v", info)
	}
	if d := time.Since(start); d > time.Second {
		t.Fatalf("Info took %v; should only read the header", d)
	}
	_, err = Resize(huge, Options{MaxWidth: 100})
	fixBImgxKey(t, err, "err.image.too_large")
	_, err = Favicon(huge)
	fixBImgxKey(t, err, "err.image.too_large")

	// 普通小图行为不变（仍完整解码并缩放）。
	small := samplePNG(t, 10, 8)
	info2, err := Info(small)
	if err != nil || info2.Width != 10 || info2.Height != 8 || info2.Format != "png" {
		t.Fatalf("small info = %+v err=%v", info2, err)
	}
	// 大于 MaxPixels 的配置被拒绝；恰好等于上限的空壳 PNG 通过预算检查，但因像素
	// 数据缺失会在完整解码阶段报 decode 错误（证明预算检查先于完整解码）。
	_, err = Resize(fixBHeaderOnlyPNG(8001, 8000), Options{})
	fixBImgxKey(t, err, "err.image.too_large")
	_, err = Resize(fixBHeaderOnlyPNG(8000, 8000), Options{})
	fixBImgxKey(t, err, "err.image.decode")
}

type fixBIcoTestFrame struct {
	w, h    int
	payload []byte
}

func fixBBuildICO(frames []fixBIcoTestFrame) []byte {
	var out bytes.Buffer
	_ = binary.Write(&out, binary.LittleEndian, uint16(0))
	_ = binary.Write(&out, binary.LittleEndian, uint16(1))
	_ = binary.Write(&out, binary.LittleEndian, uint16(len(frames)))
	offset := 6 + 16*len(frames)
	for _, f := range frames {
		wb := byte(f.w)
		hb := byte(f.h)
		if f.w >= 256 {
			wb = 0
		}
		if f.h >= 256 {
			hb = 0
		}
		out.WriteByte(wb)
		out.WriteByte(hb)
		out.WriteByte(0)
		out.WriteByte(0)
		_ = binary.Write(&out, binary.LittleEndian, uint16(1))
		_ = binary.Write(&out, binary.LittleEndian, uint16(32))
		_ = binary.Write(&out, binary.LittleEndian, uint32(len(f.payload)))
		_ = binary.Write(&out, binary.LittleEndian, uint32(offset))
		offset += len(f.payload)
	}
	for _, f := range frames {
		out.Write(f.payload)
	}
	return out.Bytes()
}

func fixBPNGPageBytes(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetNRGBA(x, y, color.NRGBA{R: uint8(20 + x), G: 80, B: 200, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func fixBDIB32Payload(w, h int, px []color.NRGBA) []byte {
	header := make([]byte, 40)
	binary.LittleEndian.PutUint32(header[0:4], 40)
	binary.LittleEndian.PutUint32(header[4:8], uint32(w))
	binary.LittleEndian.PutUint32(header[8:12], uint32(h*2))
	binary.LittleEndian.PutUint16(header[12:14], 1)
	binary.LittleEndian.PutUint16(header[14:16], 32)
	out := append([]byte(nil), header...)
	for y := h - 1; y >= 0; y-- { // 底向上存放
		for x := 0; x < w; x++ {
			c := px[y*w+x]
			out = append(out, c.B, c.G, c.R, c.A) // BGRA
		}
	}
	// AND 掩码：每行 4 字节对齐（w=2 时为 4 字节），全 0 表示不透明。
	out = append(out, make([]byte, ((w+31)/32)*4*h)...)
	return out
}

func fixBDIB24MaskedPayload(w, h int) []byte {
	// 2×2 24bpp：上排 (0,0) 红、(1,0) 绿；下排 (0,1) 蓝、(1,1) 白；
	// 掩码把 (1,0) 与 (1,1) 标为透明。
	header := make([]byte, 40)
	binary.LittleEndian.PutUint32(header[0:4], 40)
	binary.LittleEndian.PutUint32(header[4:8], uint32(w))
	binary.LittleEndian.PutUint32(header[8:12], uint32(h*2))
	binary.LittleEndian.PutUint16(header[12:14], 1)
	binary.LittleEndian.PutUint16(header[14:16], 24)
	out := append([]byte(nil), header...)
	// BGR + 2 字节行填充：底行 y=1 蓝、白；顶行 y=0 红、绿。
	out = append(out, 255, 0, 0, 255, 255, 255, 0, 0)
	out = append(out, 0, 0, 255, 0, 255, 0, 0, 0)
	// AND 掩码：每行 4 字节，位 1 = 透明。x=1 对应 bit 6（0x40）。
	out = append(out, 0x40, 0x00, 0x00, 0x00) // 底行 y=1：x=1 白 → 透明
	out = append(out, 0x40, 0x00, 0x00, 0x00) // 顶行 y=0：x=1 绿 → 透明
	return out
}

func TestFixBICODecodePNGAndBMPFrames(t *testing.T) {
	// 多帧 PNG ICO：应选最大帧。
	icoData := fixBBuildICO([]fixBIcoTestFrame{
		{w: 16, h: 16, payload: fixBPNGPageBytes(t, 16, 16)},
		{w: 48, h: 48, payload: fixBPNGPageBytes(t, 48, 48)},
		{w: 32, h: 32, payload: fixBPNGPageBytes(t, 32, 32)},
	})
	info, err := Info(icoData)
	if err != nil {
		t.Fatalf("Info(ICO): %v", err)
	}
	if info.Format != "ico" || info.Width != 48 || info.Height != 48 {
		t.Fatalf("ICO info = %+v, want ico 48x48", info)
	}
	out, err := Resize(icoData, Options{MaxWidth: 24})
	if err != nil {
		t.Fatalf("Resize(ICO): %v", err)
	}
	outInfo, err := Info(out)
	if err != nil || outInfo.Format != "png" || outInfo.Width != 24 || outInfo.Height != 24 {
		t.Fatalf("resized ICO info = %+v err=%v", outInfo, err)
	}
	if ico, err := Favicon(icoData); err != nil || len(ico) < 6 {
		t.Fatalf("Favicon from ICO: %v", err)
	}

	// 单帧 32bpp BMP DIB（带 alpha）：2×2 红 / 透明 / 绿 / 蓝。
	px := []color.NRGBA{
		{R: 255, G: 0, B: 0, A: 255}, // (0,0) 红
		{R: 0, G: 0, B: 0, A: 0},     // (1,0) 透明
		{R: 0, G: 255, B: 0, A: 255}, // (0,1) 绿
		{R: 0, G: 0, B: 255, A: 255}, // (1,1) 蓝
	}
	dibICO := fixBBuildICO([]fixBIcoTestFrame{{w: 2, h: 2, payload: fixBDIB32Payload(2, 2, px)}})
	info, err = Info(dibICO)
	if err != nil || info.Format != "ico" || info.Width != 2 || info.Height != 2 {
		t.Fatalf("DIB ICO info = %+v err=%v", info, err)
	}
	out, err = Resize(dibICO, Options{})
	if err != nil {
		t.Fatalf("Resize(DIB ICO): %v", err)
	}
	img, err := png.Decode(bytes.NewReader(out))
	if err != nil {
		t.Fatal(err)
	}
	check := func(x, y int, want color.NRGBA) {
		t.Helper()
		c := color.NRGBAModel.Convert(img.At(x, y)).(color.NRGBA)
		if c != want {
			t.Errorf("pixel (%d,%d) = %+v, want %+v", x, y, c, want)
		}
	}
	check(0, 0, color.NRGBA{R: 255, A: 255})
	check(1, 0, color.NRGBA{})
	check(0, 1, color.NRGBA{G: 255, A: 255})
	check(1, 1, color.NRGBA{B: 255, A: 255})

	// 24bpp BMP DIB + AND 掩码：掩码位 1 的像素透明。
	masked := fixBBuildICO([]fixBIcoTestFrame{{w: 2, h: 2, payload: fixBDIB24MaskedPayload(2, 2)}})
	out, err = Resize(masked, Options{})
	if err != nil {
		t.Fatalf("Resize(24bpp masked ICO): %v", err)
	}
	img, err = png.Decode(bytes.NewReader(out))
	if err != nil {
		t.Fatal(err)
	}
	check(0, 0, color.NRGBA{R: 255, A: 255}) // 红，不透明
	check(1, 0, color.NRGBA{})               // 绿 → 掩码透明
	check(0, 1, color.NRGBA{B: 255, A: 255}) // 蓝，不透明
	check(1, 1, color.NRGBA{})               // 白 → 掩码透明

	// 损坏 / 非 ICO 数据仍返回错误。
	if _, err := Info([]byte{0, 0, 1, 0, 1, 0}); err == nil {
		t.Fatal("truncated ICO should error")
	}
}

func TestFixBICOHeaderOnlyHugeFrameRejected(t *testing.T) {
	// ICO 内嵌一张只有 PNG 头、声称 100000×100000 的帧：Info 只读头并报实际尺寸，
	// Resize 在完整解码前按像素预算拒绝。
	huge := fixBHeaderOnlyPNG(100000, 100000)
	icoData := fixBBuildICO([]fixBIcoTestFrame{{w: 256, h: 256, payload: huge}})
	info, err := Info(icoData)
	if err != nil {
		t.Fatalf("Info(huge ICO frame): %v", err)
	}
	if info.Width != 100000 || info.Height != 100000 {
		t.Fatalf("huge ICO info = %+v", info)
	}
	_, err = Resize(icoData, Options{})
	fixBImgxKey(t, err, "err.image.too_large")
}
