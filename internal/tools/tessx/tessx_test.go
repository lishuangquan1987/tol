package tessx

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"strings"
	"testing"

	"github.com/lishuangquan1987/tol/internal/tools/ocrx"
)

const sampleTSV = "level\tpage_num\tblock_num\tpar_num\tline_num\tword_num\tleft\ttop\twidth\theight\tconf\ttext\n" +
	"1\t1\t0\t0\t0\t0\t0\t0\t1000\t500\t-1\t\n" +
	"4\t1\t1\t1\t1\t0\t100\t100\t300\t50\t-1\t\n" +
	"5\t1\t1\t1\t1\t1\t100\t100\t100\t50\t96.5\tHello\n" +
	"5\t1\t1\t1\t1\t2\t220\t100\t180\t50\t94.0\tworld\n" +
	"4\t1\t1\t1\t2\t0\t100\t200\t200\t50\t-1\t\n" +
	"5\t1\t1\t1\t2\t1\t100\t200\t100\t50\t91.2\t中\n" +
	"5\t1\t1\t1\t2\t2\t200\t200\t100\t50\t98.0\t文\n"

func TestParseTSV(t *testing.T) {
	doc, err := ParseTSV(strings.NewReader(sampleTSV))
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.Lines) != 2 {
		t.Fatalf("lines = %d, want 2", len(doc.Lines))
	}
	l0 := doc.Lines[0]
	if l0.Text != "Hello world" {
		t.Fatalf("line0 = %q, want Hello world", l0.Text)
	}
	if len(l0.Words) != 2 || l0.Words[0].Confidence < 0.96 || l0.Words[1].Confidence < 0.94 {
		t.Fatalf("line0 words = %+v", l0.Words)
	}
	if l0.Rect.X0 < 0.0999 || l0.Rect.X0 > 0.1001 || l0.Rect.X1 < 0.3999 || l0.Rect.X1 > 0.4001 {
		t.Fatalf("line0 rect = %+v", l0.Rect)
	}
	if l0.Rect.Y0 < 0.1999 || l0.Rect.Y0 > 0.2001 || l0.Rect.Y1 < 0.2999 || l0.Rect.Y1 > 0.3001 {
		t.Fatalf("line0 y rect = %+v", l0.Rect)
	}
	if doc.Lines[1].Text != "中文" {
		t.Fatalf("line1 = %q, want 中文", doc.Lines[1].Text)
	}
	// 选区 / 高亮能直接使用解析结果。
	sel := ocrx.Selection{Anchor: ocrx.Position{Line: 0, Offset: 6}, Focus: ocrx.Position{Line: 1, Offset: 1}}
	if got := ocrx.SelectedText(doc, sel); got != "world\n中" {
		t.Fatalf("selected = %q", got)
	}
	if got := len(ocrx.SelectionRects(doc, sel)); got == 0 {
		t.Fatal("expected selection rects")
	}
}

func TestParseTSVLineWithoutTrailingTabAndEmpty(t *testing.T) {
	// 非文字行没有末尾制表符（Tesseract 真实输出常如此）；空白结果返回空文档。
	tsv := "level\tpage_num\tblock_num\tpar_num\tline_num\tword_num\tleft\ttop\twidth\theight\tconf\ttext\r\n" +
		"1\t1\t0\t0\t0\t0\t0\t0\t100\t100\t-1\r\n" +
		"4\t1\t1\t1\t1\t0\t10\t10\t50\t20\t-1\r\n"
	doc, err := ParseTSV(strings.NewReader(tsv))
	if err != nil {
		t.Fatal(err)
	}
	if !doc.Empty() {
		t.Fatalf("want empty doc, got %+v", doc)
	}
	// BOM + 无词行表头仍合法。
	bom := "\ufeff" + sampleTSV
	if _, err := ParseTSV(strings.NewReader(bom)); err != nil {
		t.Fatalf("BOM TSV: %v", err)
	}
}

func TestParseTSVNormalizesClampsAndRejectsMalformed(t *testing.T) {
	// 词框超出页面范围时裁剪到 0–1；没有 level 1 时用词框最大范围兜底。
	noPage := "level\tpage_num\tblock_num\tpar_num\tline_num\tword_num\tleft\ttop\twidth\theight\tconf\ttext\n" +
		"5\t1\t1\t1\t1\t1\t-10\t-10\t120\t120\t50\tX\n"
	doc, err := ParseTSV(strings.NewReader(noPage))
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.Lines) != 1 || doc.Lines[0].Rect.X0 < 0 || doc.Lines[0].Rect.X1 > 1 || doc.Lines[0].Words[0].Confidence != 0.5 {
		t.Fatalf("clamped doc = %+v", doc)
	}

	cases := []struct {
		name string
		tsv  string
	}{
		{"missing header", "level\tpage_num\tleft\n1\t1\t0\n"},
		{"bad level", "level\tpage_num\tblock_num\tpar_num\tline_num\tword_num\tleft\ttop\twidth\theight\tconf\ttext\nx\t1\t0\t0\t0\t0\t0\t0\t1\t1\t-1\t\n"},
		{"bad number", "level\tpage_num\tblock_num\tpar_num\tline_num\tword_num\tleft\ttop\twidth\theight\tconf\ttext\n5\t1\t1\t1\t1\t1\tnope\t0\t10\t10\t90\thi\n"},
	}
	for _, c := range cases {
		if _, err := ParseTSV(strings.NewReader(c.tsv)); err == nil {
			t.Fatalf("%s: expected error", c.name)
		}
	}
}

func makeSolid(w, h int, bg color.Gray, box image.Rectangle, fg color.Gray) []byte {
	img := image.NewGray(image.Rect(0, 0, w, h))
	for i := range img.Pix {
		img.Pix[i] = bg.Y
	}
	for y := box.Min.Y; y < box.Max.Y; y++ {
		for x := box.Min.X; x < box.Max.X; x++ {
			img.SetGray(x, y, fg)
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		panic(err)
	}
	return buf.Bytes()
}

func TestPreprocessPNG(t *testing.T) {
	light := makeSolid(100, 50, color.Gray{Y: 250}, image.Rect(10, 10, 30, 20), color.Gray{Y: 5})
	out, err := PreprocessPNG(light)
	if err != nil {
		t.Fatal(err)
	}
	w, h, err := ProcessedSize(out)
	if err != nil || w != 200 || h != 100 {
		t.Fatalf("light processed size = %dx%d, err=%v, want 200x100", w, h, err)
	}
	img, _ := png.Decode(bytes.NewReader(out))
	if p := img.At(40, 30); color.GrayModel.Convert(p).(color.Gray).Y > 40 {
		t.Fatalf("light background not kept: %v", p)
	}
	if p := img.At(40, 30); color.GrayModel.Convert(p).(color.Gray).Y > 80 {
		// 原图 (10..30, 10..20) 经 2× 放大后为 (20..60, 20..40)。
		t.Fatalf("light text box not dark: %v", p)
	}

	dark := makeSolid(100, 50, color.Gray{Y: 10}, image.Rect(10, 10, 30, 20), color.Gray{Y: 245})
	outDark, err := PreprocessPNG(dark)
	if err != nil {
		t.Fatal(err)
	}
	img, _ = png.Decode(bytes.NewReader(outDark))
	if p := img.At(180, 80); color.GrayModel.Convert(p).(color.Gray).Y < 220 {
		t.Fatalf("dark background not inverted: %v", p)
	}
	if p := img.At(40, 30); color.GrayModel.Convert(p).(color.Gray).Y > 40 {
		t.Fatalf("dark text box not inverted to dark: %v", p)
	}

	// 长边 >2048 不放大，长边上限保持 4096 内。
	wide := makeSolid(2049, 8, color.Gray{Y: 250}, image.Rectangle{}, color.Gray{Y: 0})
	wOut, err := PreprocessPNG(wide)
	if err != nil {
		t.Fatal(err)
	}
	ww, hh, _ := ProcessedSize(wOut)
	if ww != 2049 || hh != 8 {
		t.Fatalf("wide processed = %dx%d, want unchanged 2049x8", ww, hh)
	}
	if _, err := PreprocessPNG([]byte("not png")); err == nil {
		t.Fatal("invalid PNG should fail")
	}
}
