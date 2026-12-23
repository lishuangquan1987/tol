package ocrx

import (
	"strings"
	"testing"
)

func sampleDoc() Document {
	l0 := Line{
		Rect: Rect{0.1, 0.1, 0.3, 0.15},
		Words: []Word{
			{Text: "Go", Rect: Rect{0.1, 0.1, 0.2, 0.15}, Confidence: 0.9},
			{Text: "语言", Rect: Rect{0.2, 0.1, 0.3, 0.15}, Confidence: 0.9},
		},
	}
	l0.Text = JoinWords(l0)
	l1 := Line{
		Rect: Rect{0.1, 0.2, 0.35, 0.25},
		Words: []Word{
			{Text: "hello", Rect: Rect{0.1, 0.2, 0.2, 0.25}, Confidence: 0.95},
			{Text: "world", Rect: Rect{0.23, 0.2, 0.35, 0.25}, Confidence: 0.94},
		},
	}
	l1.Text = JoinWords(l1)
	return Document{Lines: []Line{l0, l1}}
}

func TestJoinWordsCJKAndLatin(t *testing.T) {
	doc := sampleDoc()
	if doc.Lines[0].Text != "Go语言" {
		t.Fatalf("CJK join = %q, want Go语言", doc.Lines[0].Text)
	}
	if doc.Lines[1].Text != "hello world" {
		t.Fatalf("latin join = %q, want 'hello world'", doc.Lines[1].Text)
	}
	if got := FullText(doc); got != "Go语言\nhello world" {
		t.Fatalf("FullText = %q", got)
	}
	if got := JoinWords(Line{}); got != "" {
		t.Fatalf("empty join = %q", got)
	}
}

func TestCharIndexAndSelection(t *testing.T) {
	doc := sampleDoc()
	l := doc.Lines[1]
	if got := CharIndexAt(l, 0.105); got != 0 {
		t.Fatalf("CharIndexAt start = %d, want 0", got)
	}
	if got := CharIndexAt(l, 0.115); got != 1 {
		t.Fatalf("CharIndexAt after center = %d, want 1", got)
	}
	if got := CharIndexAt(l, 0.20); got != 5 { // "hello" 后边界
		t.Fatalf("CharIndexAt hello end = %d, want 5", got)
	}
	if got := CharIndexAt(l, 0.21); got != 5 { // 词间空隙
		t.Fatalf("CharIndexAt gap = %d, want 5", got)
	}
	if got := CharIndexAt(l, 0.35); got != 11 {
		t.Fatalf("CharIndexAt end = %d, want 11", got)
	}
	if got := SelectedText(doc, Selection{Anchor: Position{1, 5}, Focus: Position{0, 2}}); got != "语言\nhello" {
		t.Fatalf("reverse selection = %q, want 语言\\nhello", got)
	}
	if got := SelectedText(doc, Selection{Anchor: Position{0, 2}, Focus: Position{0, 2}}); got != "" {
		t.Fatalf("empty selection = %q", got)
	}
	if sel, ok := SelectLine(doc, 1); !ok || SelectedText(doc, sel) != "hello world" {
		t.Fatalf("SelectLine failed: %+v ok=%v", sel, ok)
	}
	if _, ok := SelectLine(doc, 9); ok {
		t.Fatal("SelectLine out of range should fail")
	}
	if got := SelectedText(doc, All(doc)); got != "Go语言\nhello world" {
		t.Fatalf("All text = %q", got)
	}
	// 超出范围的位置自动夹取。
	if got := SelectedText(doc, Selection{Anchor: Position{1, 999}, Focus: Position{1, -3}}); got != "hello world" {
		t.Fatalf("clamped selection = %q", got)
	}
}

func TestSelectionRectsAndLineHit(t *testing.T) {
	doc := sampleDoc()
	rects := SelectionRects(doc, Selection{Anchor: Position{1, 0}, Focus: Position{1, 11}})
	if len(rects) != 3 {
		t.Fatalf("rects = %d (%+v), want 3 (hello, gap, world)", len(rects), rects)
	}
	if rects[0].X0 > 0.1001 || rects[0].X1 < 0.1999 {
		t.Fatalf("hello rect = %+v", rects[0])
	}
	if rects[1].X0 > 0.2001 || rects[1].X1 < 0.2299 {
		t.Fatalf("gap rect = %+v", rects[1])
	}
	if rects[2].X0 > 0.2301 || rects[2].X1 < 0.3499 {
		t.Fatalf("world rect = %+v", rects[2])
	}
	for _, r := range rects {
		if r.X0 < 0 || r.X1 > 1 || r.Y0 < 0 || r.Y1 > 1 || r.Empty() {
			t.Fatalf("non-normalized rect: %+v", r)
		}
	}
	if li, ok := LineAt(doc, 0.2, 0.12); !ok || li != 0 {
		t.Fatalf("LineAt = %d,%v want 0,true", li, ok)
	}
	if _, ok := LineAt(doc, 0.9, 0.9); ok {
		t.Fatal("LineAt outside should be false")
	}
	if li, ok := NearestLine(doc, 0.9); !ok || li != 1 {
		t.Fatalf("NearestLine = %d,%v want 1,true", li, ok)
	}
}

func TestFallbackWhenWordsMismatch(t *testing.T) {
	l := Line{
		Text:  "abc",
		Rect:  Rect{0.0, 0.0, 0.3, 0.1},
		Words: []Word{{Text: "zz", Rect: Rect{0.0, 0.0, 0.1, 0.1}}},
	}
	if got := CharIndexAt(l, 0.15); got != 2 {
		t.Fatalf("fallback CharIndexAt = %d, want 2", got)
	}
	rects := SelectionRects(Document{Lines: []Line{l}}, Selection{Anchor: Position{0, 0}, Focus: Position{0, 3}})
	if len(rects) != 1 {
		t.Fatalf("fallback rects = %d (%+v), want one merged", len(rects), rects)
	}
}

func TestOrderLinesAndEmpty(t *testing.T) {
	d := Document{Lines: []Line{
		{Text: "c", Rect: Rect{0.2, 0.5, 0.4, 0.6}},
		{Text: "b", Rect: Rect{0.5, 0.1, 0.6, 0.2}},
		{Text: "a", Rect: Rect{0.1, 0.1, 0.3, 0.2}},
	}}
	d = OrderLines(d)
	if got := FullText(d); got != "a\nb\nc" {
		t.Fatalf("OrderLines = %q", got)
	}
	if !(Document{}).Empty() || !(Document{Lines: []Line{{}}}).Empty() {
		t.Fatal("empty document reported non-empty")
	}
	if _, _, ok := Normalized(Document{}, Selection{}); ok {
		t.Fatal("Normalized on empty document should be false")
	}
	if got := SelectedText(d, Selection{Anchor: Position{0, 0}, Focus: Position{0, 0}}); got != "" {
		t.Fatalf("empty selection = %q", got)
	}
	if !strings.Contains(SelectedText(d, Selection{Anchor: Position{-5, -5}, Focus: Position{99, 99}}), "a\nb\nc") {
		t.Fatal("clamped full selection missing text")
	}
}
