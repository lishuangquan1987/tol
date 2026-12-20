// Package diffx 实现行级与字符级文本对比（Myers 差分），并输出 unified diff。
package diffx

import (
	"fmt"
	"strings"
	"unicode"
)

// Kind 是差异行的类型。
type Kind byte

const (
	// Equal 两边相同。
	Equal Kind = ' '
	// Del 只出现在左边（删除）。
	Del Kind = '-'
	// Add 只出现在右边（新增）。
	Add Kind = '+'
)

// Line 是差异结果中的一行。
type Line struct {
	Kind Kind
	Text string
	// RightText 是忽略大小写 / 空白配对成功时右侧的原文；普通 Equal 行可为空，
	// 此时右侧文案与 Text 相同。并排视图据此保留两侧各自的大小写与空白。
	RightText string
}

// Stats 汇总增删行数。
type Stats struct {
	Added   int
	Removed int
	Same    int
}

// Lines 对比两段文本（按行），返回差异序列。
func Lines(a, b string) []Line {
	al := splitLines(a)
	bl := splitLines(b)
	return diffSlices(al, bl)
}

// Options 控制对比时是否忽略大小写 / 空白（仅影响配对判断，显示保留原文）。
type Options struct {
	IgnoreCase  bool
	IgnoreSpace bool
}

func normalizeLine(s string, opt Options) string {
	if opt.IgnoreSpace {
		s = strings.Join(strings.Fields(s), " ")
	}
	if opt.IgnoreCase {
		s = strings.ToLower(s)
	}
	return s
}

// LinesOpt 按行对比，并按选项忽略大小写 / 空白差异。
func LinesOpt(a, b string, opt Options) []Line {
	if !opt.IgnoreCase && !opt.IgnoreSpace {
		return Lines(a, b)
	}
	al, bl := splitLines(a), splitLines(b)
	ka := make([]string, len(al))
	for i, l := range al {
		ka[i] = normalizeLine(l, opt)
	}
	kb := make([]string, len(bl))
	for i, l := range bl {
		kb[i] = normalizeLine(l, opt)
	}
	ops := diffSlices(ka, kb)
	ia, ib := 0, 0
	out := make([]Line, 0, len(ops))
	for _, op := range ops {
		switch op.Kind {
		case Equal:
			out = append(out, Line{Kind: Equal, Text: al[ia], RightText: bl[ib]})
			ia++
			ib++
		case Del:
			out = append(out, Line{Del, al[ia], ""})
			ia++
		case Add:
			out = append(out, Line{Add, bl[ib], ""})
			ib++
		}
	}
	return out
}

// wordTokens 把文本切成词与标点（连续字母 / 数字 / 下划线 / 连字符算一个词，
// 中日韩字符逐字切分，空白单独成 token）。
func wordTokens(s string) []string {
	var out []string
	var cur []rune
	flush := func() {
		if len(cur) > 0 {
			out = append(out, string(cur))
			cur = cur[:0]
		}
	}
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' || r == '-' {
			if r >= 0x2E80 { // CJK 等宽字符逐字切分
				flush()
				out = append(out, string(r))
				continue
			}
			cur = append(cur, r)
			continue
		}
		flush()
		out = append(out, string(r))
	}
	flush()
	return out
}

// Words 按词对比两段文本，供词级视图使用；结合 RenderInline 输出标记文本。
func Words(a, b string, opt Options) []Line {
	ad, bd, ka, kb := wordDiffInputs(a, b, opt)
	ops := diffSlices(ka, kb)
	return expandWordOps(ops, ad, bd)
}

// wordDiffInputs 返回两侧词序列及用于比较的（可能小写化的）键序列。
func wordDiffInputs(a, b string, opt Options) (ad, bd, ka, kb []string) {
	if opt.IgnoreSpace {
		a = strings.Join(strings.Fields(a), " ")
		b = strings.Join(strings.Fields(b), " ")
	}
	ad, bd = wordTokens(a), wordTokens(b)
	if !opt.IgnoreCase {
		return ad, bd, ad, bd
	}
	ka = make([]string, len(ad))
	for i, w := range ad {
		ka[i] = strings.ToLower(w)
	}
	kb = make([]string, len(bd))
	for i, w := range bd {
		kb[i] = strings.ToLower(w)
	}
	return ad, bd, ka, kb
}

// expandWordOps 把基于比较键的差异序列还原为两侧原文词序列。
func expandWordOps(ops []Line, ad, bd []string) []Line {
	ia, ib := 0, 0
	out := make([]Line, 0, len(ops))
	for _, op := range ops {
		switch op.Kind {
		case Equal:
			out = append(out, Line{Equal, ad[ia], ""})
			ia++
			ib++
		case Del:
			out = append(out, Line{Del, ad[ia], ""})
			ia++
		case Add:
			out = append(out, Line{Add, bd[ib], ""})
			ib++
		}
	}
	return out
}

// RenderInline 把词级差异渲染为单行文本：删除用 [-...-]，新增用 {+...+}。
func RenderInline(lines []Line) string {
	var b strings.Builder
	for _, l := range lines {
		switch l.Kind {
		case Equal:
			b.WriteString(l.Text)
		case Del:
			b.WriteString("[-")
			b.WriteString(l.Text)
			b.WriteString("-]")
		case Add:
			b.WriteString("{+")
			b.WriteString(l.Text)
			b.WriteString("+}")
		}
	}
	return b.String()
}

// Chars 按字符（rune）对比两段文本。
func Chars(a, b string) []Line {
	ar := make([]string, 0, len(a))
	for _, r := range a {
		ar = append(ar, string(r))
	}
	br := make([]string, 0, len(b))
	for _, r := range b {
		br = append(br, string(r))
	}
	return diffSlices(ar, br)
}

// Count 统计增删（忽略 Equal 行数）。
func Count(lines []Line) Stats {
	var s Stats
	for _, l := range lines {
		switch l.Kind {
		case Add:
			s.Added++
		case Del:
			s.Removed++
		default:
			s.Same++
		}
	}
	return s
}

func splitLines(s string) []string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	if s == "" {
		return nil
	}
	return strings.Split(s, "\n")
}

func diffSlices(a, b []string) []Line {
	n, m := len(a), len(b)
	pre := 0
	for pre < n && pre < m && a[pre] == b[pre] {
		pre++
	}
	suf := 0
	for suf < n-pre && suf < m-pre && a[n-1-suf] == b[m-1-suf] {
		suf++
	}
	out := make([]Line, 0, n+m)
	for i := 0; i < pre; i++ {
		out = append(out, Line{Equal, a[i], ""})
	}
	out = append(out, myers(a[pre:n-suf], b[pre:m-suf])...)
	for i := n - suf; i < n; i++ {
		out = append(out, Line{Equal, a[i], ""})
	}
	return out
}

// myers 是 Myers O(ND) 差分算法，返回编辑序列。
func myers(a, b []string) []Line {
	n, m := len(a), len(b)
	if n == 0 {
		out := make([]Line, 0, m)
		for _, s := range b {
			out = append(out, Line{Add, s, ""})
		}
		return out
	}
	if m == 0 {
		out := make([]Line, 0, n)
		for _, s := range a {
			out = append(out, Line{Del, s, ""})
		}
		return out
	}
	max := n + m
	offset := max
	v := make([]int, 2*max+3)
	// trace[d] 只保存第 d 轮开始前的有效带（宽度 2d-1），避免每轮拷贝整条 v
	// 导致回溯内存为 O(D·N)。
	trace := make([]traceBand, 1, 1+minInt(max, 1024))
	dFound := 0
	found := false
	for d := 0; d <= max && !found; d++ {
		if d > 0 {
			width := 2*d - 1
			xs := make([]int, width)
			copy(xs, v[offset-(d-1):offset+d])
			trace = append(trace, traceBand{start: -(d - 1), xs: xs})
		}
		for k := -d; k <= d; k += 2 {
			var x int
			if k == -d || (k != d && v[offset+k-1] < v[offset+k+1]) {
				x = v[offset+k+1]
			} else {
				x = v[offset+k-1] + 1
			}
			y := x - k
			for x < n && y < m && a[x] == b[y] {
				x++
				y++
			}
			v[offset+k] = x
			if x >= n && y >= m {
				dFound = d
				found = true
				break
			}
		}
	}
	// 回溯
	x, y := n, m
	rev := make([]Line, 0, n+m)
	for d := dFound; d > 0; d-- {
		vPrev := trace[d]
		k := x - y
		var prevK int
		if k == -d || (k != d && vPrev.at(k-1) < vPrev.at(k+1)) {
			prevK = k + 1
		} else {
			prevK = k - 1
		}
		prevX := vPrev.at(prevK)
		prevY := prevX - prevK
		for x > prevX && y > prevY {
			x--
			y--
			rev = append(rev, Line{Equal, a[x], ""})
		}
		if x == prevX {
			y--
			rev = append(rev, Line{Add, b[y], ""})
		} else {
			x--
			rev = append(rev, Line{Del, a[x], ""})
		}
	}
	for x > 0 && y > 0 {
		x--
		y--
		rev = append(rev, Line{Equal, a[x], ""})
	}
	// 反转
	for i, j := 0, len(rev)-1; i < j; i, j = i+1, j-1 {
		rev[i], rev[j] = rev[j], rev[i]
	}
	return rev
}

// Render 把差异序列渲染成带前缀的文本（空间做行首标记）。
func Render(lines []Line) string {
	var b strings.Builder
	for _, l := range lines {
		b.WriteByte(byte(l.Kind))
		b.WriteByte(' ')
		b.WriteString(l.Text)
		b.WriteByte('\n')
	}
	return b.String()
}

// Unified 生成 unified diff 文本（上下文 3 行）。
func Unified(a, b, nameA, nameB string) string {
	return UnifiedOpt(a, b, nameA, nameB, Options{})
}

// UnifiedOpt 与 Unified 相同，但按选项忽略大小写 / 空白差异。
func UnifiedOpt(a, b, nameA, nameB string, opt Options) string {
	return UnifiedFromLines(LinesOpt(a, b, opt), nameA, nameB)
}

// UnifiedFromLines 根据已有的差异序列生成 unified diff 文本（上下文 3 行），
// 供已带资源上限的行对比复用，避免再次执行一遍无保护 diff。
func UnifiedFromLines(lines []Line, nameA, nameB string) string {
	if nameA == "" {
		nameA = "a"
	}
	if nameB == "" {
		nameB = "b"
	}
	var bld strings.Builder
	fmt.Fprintf(&bld, "--- %s\n+++ %s\n", nameA, nameB)
	const ctx = 3
	// 收集所有变更行的下标
	var changes []int
	for i, l := range lines {
		if l.Kind != Equal {
			changes = append(changes, i)
		}
	}
	if len(changes) == 0 {
		return bld.String()
	}
	// 按上下文距离合并为 hunk
	type span struct{ start, end int } // [start, end)
	var hunks []span
	cs := changes[0] - ctx
	if cs < 0 {
		cs = 0
	}
	ce := changes[0] + ctx + 1
	for _, idx := range changes[1:] {
		if idx-ctx <= ce { // 间隔不超过 2*ctx 就并进同一个 hunk
			if idx+ctx+1 > ce {
				ce = idx + ctx + 1
			}
			continue
		}
		if ce > len(lines) {
			ce = len(lines)
		}
		hunks = append(hunks, span{cs, ce})
		cs = idx - ctx
		if cs < 0 {
			cs = 0
		}
		ce = idx + ctx + 1
	}
	if ce > len(lines) {
		ce = len(lines)
	}
	hunks = append(hunks, span{cs, ce})

	for _, h := range hunks {
		oldStart, oldCount, newStart, newCount := 1, 0, 1, 0
		for t := 0; t < h.start; t++ {
			if lines[t].Kind != Add {
				oldStart++
			}
			if lines[t].Kind != Del {
				newStart++
			}
		}
		for t := h.start; t < h.end; t++ {
			if lines[t].Kind != Add {
				oldCount++
			}
			if lines[t].Kind != Del {
				newCount++
			}
		}
		if oldCount == 0 {
			oldStart--
		}
		if newCount == 0 {
			newStart--
		}
		fmt.Fprintf(&bld, "@@ -%d,%d +%d,%d @@\n", oldStart, oldCount, newStart, newCount)
		for t := h.start; t < h.end; t++ {
			l := lines[t]
			bld.WriteByte(byte(l.Kind))
			bld.WriteString(l.Text)
			bld.WriteByte('\n')
		}
	}
	return bld.String()
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
