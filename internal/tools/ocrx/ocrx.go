// Package ocrx 是 OCR 结果的引擎无关模型：文本行 / 词框与视觉选区。
// 纯 Go，不依赖具体 OCR 引擎、文件系统或 UI，可供 Tesseract TSV 解析与钉图选字复用。
package ocrx

import (
	"math"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Rect 是归一化矩形（左上原点，0–1，X0<=X1，Y0<=Y1）。
type Rect struct {
	X0, Y0, X1, Y1 float64
}

// Width 返回矩形宽度。
func (r Rect) Width() float64 { return r.X1 - r.X0 }

// Height 返回矩形高度。
func (r Rect) Height() float64 { return r.Y1 - r.Y0 }

// Empty 报告矩形是否没有面积。
func (r Rect) Empty() bool { return r.X1 <= r.X0 || r.Y1 <= r.Y0 }

// Union 返回两个矩形的包围盒。
func (r Rect) Union(o Rect) Rect {
	if r.Empty() {
		return o
	}
	if o.Empty() {
		return r
	}
	return Rect{
		X0: min(r.X0, o.X0),
		Y0: min(r.Y0, o.Y0),
		X1: max(r.X1, o.X1),
		Y1: max(r.Y1, o.Y1),
	}
}

// Clip01 将矩形夹到 [0,1]。
func (r Rect) Clip01() Rect {
	return Rect{X0: clamp01(r.X0), Y0: clamp01(r.Y0), X1: clamp01(r.X1), Y1: clamp01(r.Y1)}
}

func clamp01(v float64) float64 {
	if v < 0 || v != v {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

// Word 是识别出的一个词（英文单词 / 中文词组或单字），带归一化框。
type Word struct {
	Text       string
	Rect       Rect
	Confidence float64 // 0–1；未知为 0
}

// Line 是一行识别文本。Words 可为空（引擎只给出整行框时）。
type Line struct {
	Text  string
	Rect  Rect
	Words []Word
}

// Document 是一次识别的完整文本层。
type Document struct {
	Lines []Line
}

// Empty 报告文档是否没有任何文字。
func (d Document) Empty() bool {
	for _, l := range d.Lines {
		if len([]rune(l.Text)) > 0 {
			return false
		}
	}
	return true
}

// Position 是文字光标位置：第 Line 行的 rune 间隙 Offset（0..行 rune 数）。
type Position struct {
	Line   int
	Offset int
}

// Selection 是锚点到焦点的选区；锚点可以晚于焦点（反向拖选）。
type Selection struct {
	Anchor Position
	Focus  Position
}

// runeCount 返回字符串的 rune 数（无效 UTF-8 按一个替换符计）。
func runeCount(s string) int { return utf8.RuneCountInString(s) }

// textForSelection 在行没有 Words 或 Words 无法完整覆盖时使用行文本。
func lineText(l Line) string { return l.Text }

// Normalized 把任意 Position 夹到文档合法范围，返回文档顺序的 start/end。
func Normalized(doc Document, sel Selection) (start, end Position, ok bool) {
	if len(doc.Lines) == 0 {
		return Position{}, Position{}, false
	}
	clamp := func(p Position) Position {
		if p.Line < 0 {
			p.Line = 0
			p.Offset = 0
		}
		if p.Line >= len(doc.Lines) {
			p.Line = len(doc.Lines) - 1
			p.Offset = runeCount(lineText(doc.Lines[p.Line]))
		}
		n := runeCount(lineText(doc.Lines[p.Line]))
		if p.Offset < 0 {
			p.Offset = 0
		}
		if p.Offset > n {
			p.Offset = n
		}
		return p
	}
	a, b := clamp(sel.Anchor), clamp(sel.Focus)
	if a.Line > b.Line || (a.Line == b.Line && a.Offset > b.Offset) {
		a, b = b, a
	}
	return a, b, true
}

// SelectedText 返回选区文本：行内原样拼接，跨行用 '\n' 分隔，不额外补空格或连字符。
func SelectedText(doc Document, sel Selection) string {
	a, b, ok := Normalized(doc, sel)
	if !ok || (a == b) {
		return ""
	}
	var sb strings.Builder
	for li := a.Line; li <= b.Line && li < len(doc.Lines); li++ {
		runes := []rune(lineText(doc.Lines[li]))
		lo, hi := 0, len(runes)
		if li == a.Line {
			lo = a.Offset
		}
		if li == b.Line {
			hi = b.Offset
		}
		if lo > hi {
			lo = hi
		}
		if li > a.Line {
			sb.WriteByte('\n')
		}
		if lo < len(runes) && hi <= len(runes) {
			sb.WriteString(string(runes[lo:hi]))
		}
	}
	return sb.String()
}

// FullText 返回整篇文档文本（行间 '\n'）。
func FullText(doc Document) string {
	var b strings.Builder
	for i, l := range doc.Lines {
		if i > 0 {
			b.WriteByte('\n')
		}
		b.WriteString(l.Text)
	}
	return b.String()
}

// SelectLine 返回整行选区；无效行返回 ok=false。
func SelectLine(doc Document, line int) (Selection, bool) {
	if line < 0 || line >= len(doc.Lines) {
		return Selection{}, false
	}
	n := runeCount(doc.Lines[line].Text)
	return Selection{Anchor: Position{line, 0}, Focus: Position{line, n}}, true
}

// All 返回整篇文档的选区。
func All(doc Document) Selection {
	if len(doc.Lines) == 0 {
		return Selection{}
	}
	last := len(doc.Lines) - 1
	return Selection{
		Anchor: Position{Line: 0, Offset: 0},
		Focus:  Position{Line: last, Offset: runeCount(doc.Lines[last].Text)},
	}
}

// charCell 给出行内第 i 个 rune 的近似框（0–1 行内）。词框存在时按词框及 rune 均分，
// 否则按整行框及 rune 均分。gap 区域不属于任何字符。
type charCell struct {
	rect Rect
	word int // 所属词下标；-1 表示整行兜底
}

func lineCells(l Line) []charCell {
	runes := []rune(l.Text)
	if len(runes) == 0 {
		return nil
	}
	fallback := func() []charCell {
		out := make([]charCell, len(runes))
		for i := range runes {
			x0 := l.Rect.X0 + l.Rect.Width()*float64(i)/float64(len(runes))
			x1 := l.Rect.X0 + l.Rect.Width()*float64(i+1)/float64(len(runes))
			out[i] = charCell{rect: Rect{X0: x0, Y0: l.Rect.Y0, X1: x1, Y1: l.Rect.Y1}, word: -1}
		}
		return out
	}
	if len(l.Words) == 0 {
		return fallback()
	}
	// 逐个词把词框内的 rune 映射到 line.Text；JoinWords 在词间插入的空格对应
	// 几何空隙（零宽或 gap 宽的单元格）。对不上则整行均分兜底。
	cells := make([]charCell, len(runes))
	idx := 0
	prevEnd := l.Rect.X0
	ok := true
	for wi, w := range l.Words {
		wt := strings.TrimSpace(w.Text)
		wrs := []rune(wt)
		if len(wrs) == 0 || w.Rect.Empty() {
			continue
		}
		// 词间空格：只吞掉文本中紧随其后的空白。
		for idx < len(runes) && unicode.IsSpace(runes[idx]) {
			cells[idx] = charCell{
				rect: Rect{X0: min(prevEnd, w.Rect.X0), Y0: w.Rect.Y0, X1: max(prevEnd, w.Rect.X0), Y1: w.Rect.Y1},
				word: -2,
			}
			idx++
		}
		if idx+len(wrs) > len(runes) {
			ok = false
			break
		}
		for j, r := range wrs {
			if runes[idx+j] != r {
				ok = false
				break
			}
			x0 := w.Rect.X0 + w.Rect.Width()*float64(j)/float64(len(wrs))
			x1 := w.Rect.X0 + w.Rect.Width()*float64(j+1)/float64(len(wrs))
			cells[idx+j] = charCell{rect: Rect{X0: x0, Y0: w.Rect.Y0, X1: x1, Y1: w.Rect.Y1}, word: wi}
		}
		if !ok {
			break
		}
		idx += len(wrs)
		prevEnd = w.Rect.X1
	}
	if !ok || idx != len(runes) {
		return fallback()
	}
	return cells
}

// CharIndexAt 把行内横坐标 x（归一化 0–1）映射为 rune 边界 0..rune 数。
// 指针落在字符中心左侧取该字符前边界，右侧取字符后边界；落在词间空隙时取最近边界。
func CharIndexAt(line Line, x float64) int {
	cells := lineCells(line)
	if len(cells) == 0 {
		return 0
	}
	best, bestDist := 0, 1e9
	for i, c := range cells {
		// 前边界 / 后边界距离。
		d0 := abs(x - c.rect.X0)
		if d0 < bestDist {
			bestDist, best = d0, i
		}
		if x >= c.rect.X0 && x < c.rect.X1 {
			if x < (c.rect.X0+c.rect.X1)/2 {
				return i
			}
			return i + 1
		}
		d1 := abs(x - c.rect.X1)
		if d1 < bestDist {
			bestDist, best = d1, i+1
		}
	}
	return best
}

func abs(v float64) float64 {
	if v < 0 {
		return -v
	}
	return v
}

// LineAt 返回包含归一化点 (x,y) 的行下标；若都不包含返回 false。
func LineAt(doc Document, x, y float64) (int, bool) {
	for i, l := range doc.Lines {
		r := l.Rect
		if r.Empty() {
			continue
		}
		if x >= r.X0 && x <= r.X1 && y >= r.Y0 && y <= r.Y1 {
			return i, true
		}
	}
	return 0, false
}

// NearestLine 返回纵向最近的行（用于拖选移出文字区域时仍延续选区）。
func NearestLine(doc Document, y float64) (int, bool) {
	if len(doc.Lines) == 0 {
		return 0, false
	}
	best, bestDist := 0, 1e9
	for i, l := range doc.Lines {
		r := l.Rect
		var d float64
		switch {
		case y < r.Y0:
			d = r.Y0 - y
		case y > r.Y1:
			d = y - r.Y1
		default:
			d = 0
		}
		if d < bestDist {
			bestDist, best = d, i
		}
	}
	return best, true
}

// SelectionRects 返回选区高亮矩形（归一化）。同一行内相邻 rune 的连续单元会合并，
// 词间空隙不画高亮（整行框兜底时按连续文字区间画）。
func SelectionRects(doc Document, sel Selection) []Rect {
	a, b, ok := Normalized(doc, sel)
	if !ok || (a == b) {
		return nil
	}
	var out []Rect
	var cur *Rect
	flush := func() {
		if cur != nil {
			out = append(out, *cur)
			cur = nil
		}
	}
	for li := a.Line; li <= b.Line && li < len(doc.Lines); li++ {
		runes := []rune(doc.Lines[li].Text)
		cells := lineCells(doc.Lines[li])
		lo, hi := 0, len(runes)
		if li == a.Line {
			lo = a.Offset
		}
		if li == b.Line {
			hi = b.Offset
		}
		if lo < 0 {
			lo = 0
		}
		if hi > len(cells) {
			hi = len(cells)
		}
		prevWord := -2
		for i := lo; i < hi && i < len(cells); i++ {
			c := cells[i].rect
			if cur == nil {
				cc := c
				cur = &cc
				prevWord = cells[i].word
				continue
			}
			// 同一行、同属一个词（或整行兜底），且几何上连续才合并。
			if cells[i].word == prevWord && cur.X0 <= c.X0 && abs(c.Y0-cur.Y0) < 1e-6 && abs(c.Y1-cur.Y1) < 1e-6 && abs(c.X0-cur.X1) < 1e-6 {
				cur.X1 = c.X1
			} else {
				flush()
				cc := c
				cur = &cc
			}
			prevWord = cells[i].word
		}
		flush()
	}
	return out
}

// OrderLines 按页面几何阅读顺序排列行（先上后下、同一水平带再左到右；稳定）。
func OrderLines(doc Document) Document {
	sort.SliceStable(doc.Lines, func(i, j int) bool {
		a, b := doc.Lines[i].Rect, doc.Lines[j].Rect
		// 约 1.5% 页高的行带让同一视觉行的左右两段归到一起；用取整后的键保证
		// 比较函数可传递。
		ya, yb := math.Round(a.Y0/0.015), math.Round(b.Y0/0.015)
		if ya != yb {
			return ya < yb
		}
		return a.X0 < b.X0
	})
	return doc
}

// isCJK 报告 rune 是否属于 CJK / 日韩表意文字（这些文字之间通常没有词间空格）。
func isCJK(r rune) bool {
	return unicode.Is(unicode.Han, r) || unicode.Is(unicode.Hiragana, r) ||
		unicode.Is(unicode.Katakana, r) || unicode.Is(unicode.Hangul, r)
}

// isWidePunct 报告全角标点。
func isWidePunct(r rune) bool {
	return (r >= 0x3000 && r <= 0x303F) || (r >= 0xFF00 && r <= 0xFFEF) || (r >= 0xFE30 && r <= 0xFE4F)
}

// JoinWords 把同一行的词按 Tesseract TSV 词框拼成行文本：中文逐字 / 词组不插空格，
// 英文词间有几何空隙才补一个空格，避免 CJK 变成“中 文”。
func JoinWords(l Line) string {
	if len(l.Words) == 0 {
		return l.Text
	}
	var b strings.Builder
	prev := Word{}
	have := false
	for _, w := range l.Words {
		t := strings.TrimSpace(w.Text)
		if t == "" {
			continue
		}
		if have {
			gap := w.Rect.X0 - prev.Rect.X1
			h := min(prev.Rect.Height(), w.Rect.Height())
			if h <= 0 {
				h = max(prev.Rect.Height(), w.Rect.Height())
			}
			if h <= 0 {
				h = 0.05
			}
			pr, _ := utf8.DecodeLastRuneInString(prev.Text)
			nr, _ := utf8.DecodeRuneInString(t)
			cjkEdge := isCJK(pr) || isCJK(nr) || isWidePunct(pr) || isWidePunct(nr)
			threshold := 0.12
			if cjkEdge {
				threshold = 0.8
			}
			if gap > threshold*h {
				b.WriteByte(' ')
			}
		}
		b.WriteString(t)
		prev = w
		prev.Text = t
		have = true
	}
	return b.String()
}
