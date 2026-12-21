package diffx

import (
	"runtime"
	"strings"
	"testing"
	"time"
)

func allocDelta(fn func()) uint64 {
	runtime.GC()
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	fn()
	runtime.ReadMemStats(&after)
	return after.TotalAlloc - before.TotalAlloc
}

func TestLinesGuardHugeEmptyLineInputIsBounded(t *testing.T) {
	// 4 MiB 全是换行：约 400 万空行。旧实现会切分两边 + 预分配 800 万条 Line
	// 并返回 limited=false（约 200+ MiB）；新实现应在切分前因行数上限直接返回。
	big := strings.Repeat("\n", 4<<20)
	var lines []Line
	var limited bool
	var elapsed time.Duration
	allocated := allocDelta(func() {
		start := time.Now()
		lines, limited = LinesGuard(big, big, DefaultLimit())
		elapsed = time.Since(start)
	})
	if !limited {
		t.Fatalf("4 MiB empty-line input must be limited, got %d lines", len(lines))
	}
	if len(lines) != 0 {
		t.Fatalf("over-limit guard should return no lines, got %d", len(lines))
	}
	if elapsed > time.Second {
		t.Fatalf("guard scan too slow: %v", elapsed)
	}
	if allocated > 8<<20 {
		t.Fatalf("guard allocated %d bytes; line split / output allocation bypassed the budget", allocated)
	}
}

func TestLinesGuardLineCountBudget(t *testing.T) {
	// 单侧行数上限为 5：6 行（无尾随换行）应直接 limited 且不返回内容。
	a := "1\n2\n3\n4\n5\n6"
	b := "1\n2\n3\n4\n5\nx"
	lines, limited := LinesGuard(a, b, Limit{MaxLines: 5, Timeout: time.Second})
	if !limited || len(lines) != 0 {
		t.Fatalf("MaxLines=5 on 6 lines: limited=%v lines=%d", limited, len(lines))
	}
	// 恰好 5 行应允许比较（切分元素数 = 换行数 + 1，与既有 splitLines 语义一致）。
	a5 := "1\n2\n3\n4\n5"
	b5 := "1\n2\n3\n4\nx"
	lines, limited = LinesGuard(a5, b5, Limit{MaxLines: 5, Timeout: time.Second})
	if limited {
		t.Fatalf("5 logical lines should fit MaxLines=5: %v", lines)
	}
	if s := Count(lines); s.Added != 1 || s.Removed != 1 {
		t.Fatalf("5-line diff stats: %+v", s)
	}
}

func TestLinesGuardByteBudgetBeforeSplitAndEqualOutput(t *testing.T) {
	// 行数很小但字节预算不足以覆盖「行索引 + 最坏输出（含 Equal 行）」时，
	// 应在切分前直接 limited，不分配完整输出。
	eq := strings.Repeat("same-line\n", 4000) // 4000 逻辑行（4001 个切分元素）
	allocated := allocDelta(func() {
		lines, limited := LinesGuard(eq, eq, Limit{MaxBytes: 256 << 10, Timeout: time.Second})
		if !limited || len(lines) != 0 {
			t.Fatalf("byte budget must reject before split: limited=%v lines=%d", limited, len(lines))
		}
	})
	if allocated > 8<<20 {
		t.Fatalf("over-byte-budget guard allocated %d bytes", allocated)
	}
	// 相同输入：若只算 trace（旧行为），没有回溯快照就会绕过 MaxBytes 返回全部
	// Equal 行；现在 Equal 输出也计入预算，因此小预算必须 limited。
	_, limited := LinesGuard(eq, eq, Limit{MaxCells: 1 << 60, MaxBytes: 300 << 10, Timeout: time.Second})
	if !limited {
		t.Fatal("equal-line output must be counted against MaxBytes")
	}
	// 预算充足时应正常返回全部 Equal 行且不丢内容。
	lines, limited := LinesGuard(eq, eq, DefaultLimit())
	if limited {
		t.Fatal("default budget should handle 4000 equal lines")
	}
	if len(lines) != 4001 { // 末尾换行会产生一个空行，与既有 splitLines 语义一致
		t.Fatalf("equal lines=%d, want 4001", len(lines))
	}
	for i, ln := range lines {
		if ln.Kind != Equal || ln.Text != "same-line" && i != len(lines)-1 {
			t.Fatalf("line %d = %+v", i, ln)
		}
	}
}

func TestLinesGuardOptHonorsPreSplitBudget(t *testing.T) {
	eq := strings.Repeat("Same Line\n", 3000)
	_, limited := LinesGuardOpt(eq, eq, Options{IgnoreCase: true, IgnoreSpace: true}, Limit{MaxBytes: 128 << 10, Timeout: time.Second})
	if !limited {
		t.Fatal("LinesGuardOpt must honor pre-split byte budget")
	}
	lines, limited := LinesGuardOpt("Hello  World\nkeep\n", "hello world\nkeep\n", Options{IgnoreCase: true, IgnoreSpace: true}, DefaultLimit())
	if limited {
		t.Fatal("small opt diff should not be limited")
	}
	if s := Count(lines); s.Added != 0 || s.Removed != 0 {
		t.Fatalf("ignore options should pair all lines: %+v / %v", s, lines)
	}
	if lines[0].Text != "Hello  World" || lines[0].RightText != "hello world" {
		t.Fatalf("display texts: %+v", lines[0])
	}
}
