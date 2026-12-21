package diffx

import (
	"strings"
	"testing"
	"time"
)

func TestCountLinesLogicalSemantics(t *testing.T) {
	cases := []struct {
		in   string
		want int
	}{
		{"", 0},
		{"\n", 1},
		{"a", 1},
		{"a\n", 1},
		{"a\nb", 2},
		{"a\nb\n", 2},
		{"a\n\n", 2},
		{"\n\n", 2},
		{"a\r\nb\r\n", 2},
	}
	for _, c := range cases {
		if got := countLines(c.in); got != c.want {
			t.Errorf("countLines(%q) = %d, want %d", c.in, got, c.want)
		}
	}
	// splitLines 实际元素数在尾随换行时比逻辑行数多 1，预检不能低估。
	for _, c := range []struct {
		in   string
		want int
	}{
		{"", 0},
		{"a", 1},
		{"a\n", 2},
		{"a\nb\n", 3},
		{"\n", 2},
	} {
		if got := splitElementCount(c.in); got != c.want {
			t.Errorf("splitElementCount(%q) = %d, want %d", c.in, got, c.want)
		}
	}
}

func TestLinesGuardLogicalLineBoundary(t *testing.T) {
	// 单侧恰好 200000 行且带尾随换行：按逻辑行数应允许（旧实现 Count("\n")+1
	// 会误算成 200001 行并拒绝）。尾随换行产生的额外空元素只进入内存估算。
	lines200k := strings.Repeat("x\n", 200_000)
	start := time.Now()
	lines, limited := LinesGuard(lines200k, lines200k, DefaultLimit())
	elapsed := time.Since(start)
	if limited {
		t.Fatalf("200000 logical lines with trailing newline should be allowed")
	}
	if len(lines) != 200_001 || Count(lines).Same != 200_001 {
		t.Fatalf("200000-line equal diff: got %d lines (same=%d)", len(lines), Count(lines).Same)
	}
	if elapsed > 2*time.Second {
		t.Fatalf("200000-line equal diff too slow: %v", elapsed)
	}

	// 200000 行不带尾随换行同样允许。
	noTrailing := strings.Repeat("x\n", 199_999) + "x"
	lines, limited = LinesGuard(noTrailing, noTrailing, Limit{MaxLines: 200_000, Timeout: time.Second})
	if limited || len(lines) != 200_000 {
		t.Fatalf("200000 logical lines without trailing newline: limited=%v lines=%d", limited, len(lines))
	}

	// 200001 行带尾随换行：超过单侧上限，必须快速拒绝且不分配结果。
	over := strings.Repeat("x\n", 200_001)
	start = time.Now()
	lines, limited = LinesGuard(over, over, DefaultLimit())
	if !limited || len(lines) != 0 {
		t.Fatalf("200001 logical lines should be limited with nil result: limited=%v lines=%d", limited, len(lines))
	}
	if elapsed := time.Since(start); elapsed > time.Second {
		t.Fatalf("over-limit rejection too slow: %v", elapsed)
	}
	// 200001 行不带尾随换行同样拒绝。
	overNoTrailing := strings.Repeat("x\n", 200_000) + "x"
	if lines, limited := LinesGuard(overNoTrailing, overNoTrailing, DefaultLimit()); !limited || len(lines) != 0 {
		t.Fatalf("200001 lines without trailing newline should be limited: limited=%v lines=%d", limited, len(lines))
	}
}
