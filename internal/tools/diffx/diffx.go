// Package diffx 实现行级与字符级文本对比（Myers 差分），并输出 unified diff。
package diffx

import (
	"fmt"
	"strings"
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
		out = append(out, Line{Equal, a[i]})
	}
	out = append(out, myers(a[pre:n-suf], b[pre:m-suf])...)
	for i := n - suf; i < n; i++ {
		out = append(out, Line{Equal, a[i]})
	}
	return out
}

// myers 是 Myers O(ND) 差分算法，返回编辑序列。
func myers(a, b []string) []Line {
	n, m := len(a), len(b)
	if n == 0 {
		out := make([]Line, 0, m)
		for _, s := range b {
			out = append(out, Line{Add, s})
		}
		return out
	}
	if m == 0 {
		out := make([]Line, 0, n)
		for _, s := range a {
			out = append(out, Line{Del, s})
		}
		return out
	}
	max := n + m
	offset := max
	v := make([]int, 2*max+3)
	// trace[d] 是第 d 轮开始前的 v（即第 d-1 轮结束后的状态）
	trace := make([][]int, 0, max+1)
	dFound := 0
	found := false
	for d := 0; d <= max && !found; d++ {
		snap := make([]int, len(v))
		copy(snap, v)
		trace = append(trace, snap)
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
		if k == -d || (k != d && vPrev[offset+k-1] < vPrev[offset+k+1]) {
			prevK = k + 1
		} else {
			prevK = k - 1
		}
		prevX := vPrev[offset+prevK]
		prevY := prevX - prevK
		for x > prevX && y > prevY {
			x--
			y--
			rev = append(rev, Line{Equal, a[x]})
		}
		if x == prevX {
			y--
			rev = append(rev, Line{Add, b[y]})
		} else {
			x--
			rev = append(rev, Line{Del, a[x]})
		}
	}
	for x > 0 && y > 0 {
		x--
		y--
		rev = append(rev, Line{Equal, a[x]})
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
	if nameA == "" {
		nameA = "a"
	}
	if nameB == "" {
		nameB = "b"
	}
	lines := Lines(a, b)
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
