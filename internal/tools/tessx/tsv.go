// Package tessx 把 Tesseract 的 TSV 输出与待识别图片转换成 TOL 的纯 Go 模型。
// 不调用 Tesseract、不访问文件系统，便于单测与跨平台复用。
package tessx

import (
	"bufio"
	"fmt"
	"io"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/lishuangquan1987/tol/internal/tools/ocrx"
)

const (
	// MaxTSVBytes 限制读取的 TSV 总量（平台层还会限制子进程 stdout 大小）。
	MaxTSVBytes = 8 << 20
	maxTSVRows  = 200000
	maxTSVLine  = 64 * 1024
)

// ParseTSV 解析 `tesseract ... tsv` 的输出为按几何阅读顺序排列的行 / 词框。
// 表头按列名识别；level 5 是词行，按 block/par/line 聚合成行；坐标按 level 1
// 的页面宽高归一化到 0–1。没有任何词行返回空文档而不是错误。
func ParseTSV(r io.Reader) (ocrx.Document, error) {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 64*1024), maxTSVLine)
	var (
		header   []string
		col      map[string]int
		doc      ocrx.Document
		groups   []*tessLine
		byKey    = map[string]*tessLine{}
		pageW    float64
		pageH    float64
		total    int
		rows     int
		haveHead bool
	)
	for sc.Scan() {
		line := sc.Text()
		rows++
		total += len(line) + 1
		if total > MaxTSVBytes {
			return ocrx.Document{}, fmt.Errorf("tessx: TSV 超过 %d 字节上限", MaxTSVBytes)
		}
		if rows > maxTSVRows {
			return ocrx.Document{}, fmt.Errorf("tessx: TSV 行数超过 %d 上限", maxTSVRows)
		}
		line = strings.TrimSuffix(line, "\r")
		if !haveHead {
			line = strings.TrimPrefix(line, "\ufeff")
			if strings.TrimSpace(line) == "" {
				continue
			}
			header = strings.Split(line, "\t")
			col = make(map[string]int, len(header))
			for i, h := range header {
				col[strings.ToLower(strings.TrimSpace(h))] = i
			}
			for _, need := range []string{"level", "block_num", "par_num", "line_num", "left", "top", "width", "height", "conf", "text"} {
				if _, ok := col[need]; !ok {
					return ocrx.Document{}, fmt.Errorf("tessx: TSV 表头缺少列 %q", need)
				}
			}
			haveHead = true
			continue
		}
		if strings.TrimSpace(line) == "" {
			continue
		}
		parts := strings.Split(line, "\t")
		if len(parts) < len(header) {
			// Tesseract 的非文字行末尾常常没有最后的空 text 列。
			for len(parts) < len(header) {
				parts = append(parts, "")
			}
		} else if len(parts) > len(header) {
			parts[len(header)-1] = strings.Join(parts[len(header)-1:], "\t")
			parts = parts[:len(header)]
		}
		field := func(name string) string { return strings.TrimSpace(parts[col[name]]) }
		level, err := strconv.Atoi(field("level"))
		if err != nil {
			return ocrx.Document{}, fmt.Errorf("tessx: 第 %d 行 level 非整数: %w", rows, err)
		}
		if level == 1 {
			w, _ := strconv.ParseFloat(field("width"), 64)
			h, _ := strconv.ParseFloat(field("height"), 64)
			if w > 0 && h > 0 {
				pageW, pageH = w, h
			}
			continue
		}
		if level != 5 {
			continue
		}
		text := parts[col["text"]]
		if !utf8.ValidString(text) {
			text = strings.ToValidUTF8(text, "")
		}
		text = strings.TrimSpace(text)
		if text == "" {
			continue
		}
		f := func(name string) (float64, error) {
			v, err := strconv.ParseFloat(field(name), 64)
			if err != nil {
				return 0, fmt.Errorf("tessx: 第 %d 行 %s 非数字: %w", rows, name, err)
			}
			return v, nil
		}
		left, err := f("left")
		if err != nil {
			return ocrx.Document{}, err
		}
		top, err := f("top")
		if err != nil {
			return ocrx.Document{}, err
		}
		width, err := f("width")
		if err != nil {
			return ocrx.Document{}, err
		}
		height, err := f("height")
		if err != nil {
			return ocrx.Document{}, err
		}
		conf, err := f("conf")
		if err != nil {
			return ocrx.Document{}, err
		}
		if width <= 0 || height <= 0 {
			continue
		}
		block, _ := strconv.Atoi(field("block_num"))
		par, _ := strconv.Atoi(field("par_num"))
		lineNo, _ := strconv.Atoi(field("line_num"))
		key := fmt.Sprintf("%d/%d/%d", block, par, lineNo)
		g := byKey[key]
		if g == nil {
			g = &tessLine{key: key}
			byKey[key] = g
			groups = append(groups, g)
		}
		// Tesseract TSV 的 conf 是 0–100 的百分比；内部统一为 0–1。
		if conf > 0 {
			conf /= 100
		}
		if conf < 0 {
			conf = 0
		}
		if conf > 1 {
			conf = 1
		}
		g.raw = append(g.raw, rawWord{text: text, x0: left, y0: top, x1: left + width, y1: top + height, conf: conf})
	}
	if err := sc.Err(); err != nil {
		return ocrx.Document{}, fmt.Errorf("tessx: 读取 TSV 失败: %w", err)
	}
	if !haveHead {
		return ocrx.Document{}, fmt.Errorf("tessx: 缺少 TSV 表头")
	}
	// 页面尺寸未知时，用词框最大范围兜底。
	if pageW <= 0 || pageH <= 0 {
		for _, g := range groups {
			for _, w := range g.raw {
				pageW = max(pageW, w.x1)
				pageH = max(pageH, w.y1)
			}
		}
	}
	if pageW <= 0 || pageH <= 0 {
		return ocrx.Document{}, nil
	}
	for _, g := range groups {
		// 同一行按几何从左到右排词（不依赖 word_num，因为引擎偶尔会重排）。
		sort.SliceStable(g.raw, func(i, j int) bool { return g.raw[i].x0 < g.raw[j].x0 })
		line := ocrx.Line{}
		for _, w := range g.raw {
			rect := ocrx.Rect{X0: w.x0 / pageW, Y0: w.y0 / pageH, X1: w.x1 / pageW, Y1: w.y1 / pageH}.Clip01()
			if rect.Empty() {
				continue
			}
			line.Words = append(line.Words, ocrx.Word{Text: w.text, Rect: rect, Confidence: w.conf})
			line.Rect = line.Rect.Union(rect)
		}
		if len(line.Words) == 0 {
			continue
		}
		line.Text = ocrx.JoinWords(line)
		if strings.TrimSpace(line.Text) == "" {
			continue
		}
		doc.Lines = append(doc.Lines, line)
	}
	return ocrx.OrderLines(doc), nil
}

type rawWord struct {
	text   string
	x0, y0 float64
	x1, y1 float64
	conf   float64
}

type tessLine struct {
	key string
	raw []rawWord
}
