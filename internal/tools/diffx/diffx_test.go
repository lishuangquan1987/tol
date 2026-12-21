package diffx

import (
	"math/rand"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestLinesBasic(t *testing.T) {
	a := "a\nb\nc\nd"
	b := "a\nx\nc\nd\ne"
	lines := Lines(a, b)
	var ra, rb []string
	for _, l := range lines {
		switch l.Kind {
		case Equal:
			ra = append(ra, l.Text)
			rb = append(rb, l.Text)
		case Del:
			ra = append(ra, l.Text)
		case Add:
			rb = append(rb, l.Text)
		}
	}
	if strings.Join(ra, "\n") != a {
		t.Fatalf("A 重建失败：%q", strings.Join(ra, "\n"))
	}
	if strings.Join(rb, "\n") != b {
		t.Fatalf("B 重建失败：%q", strings.Join(rb, "\n"))
	}
	st := Count(lines)
	if st.Added != 2 || st.Removed != 1 {
		t.Fatalf("stats=%+v", st)
	}
}

func TestLinesEmpty(t *testing.T) {
	if l := Lines("", ""); len(l) != 0 {
		t.Fatalf("both empty: %v", l)
	}
	l := Lines("", "a\nb")
	if len(l) != 2 || l[0].Kind != Add {
		t.Fatalf("empty a: %v", l)
	}
}

func TestChars(t *testing.T) {
	l := Chars("abc", "axc")
	if len(l) != 4 || l[1].Kind != Del || l[2].Kind != Add {
		t.Fatalf("chars: %v", l)
	}
}

// lcsLen 用 DP 计算最长公共子序列长度，给 Myers 结果做最小编辑距离校验。
func lcsLen(a, b []string) int {
	n, m := len(a), len(b)
	dp := make([][]int, n+1)
	for i := range dp {
		dp[i] = make([]int, m+1)
	}
	for i := 1; i <= n; i++ {
		for j := 1; j <= m; j++ {
			if a[i-1] == b[j-1] {
				dp[i][j] = dp[i-1][j-1] + 1
			} else if dp[i-1][j] > dp[i][j-1] {
				dp[i][j] = dp[i-1][j]
			} else {
				dp[i][j] = dp[i][j-1]
			}
		}
	}
	return dp[n][m]
}

func TestMyersRandomMinimal(t *testing.T) {
	r := rand.New(rand.NewSource(42))
	alpha := []string{"a", "b", "c", "d"}
	gen := func() []string {
		n := r.Intn(9)
		out := make([]string, n)
		for i := range out {
			out[i] = alpha[r.Intn(len(alpha))]
		}
		return out
	}
	for iter := 0; iter < 300; iter++ {
		a, b := gen(), gen()
		lines := diffSlices(a, b)
		var ra, rb []string
		edits := 0
		for _, l := range lines {
			switch l.Kind {
			case Equal:
				ra = append(ra, l.Text)
				rb = append(rb, l.Text)
			case Del:
				ra = append(ra, l.Text)
				edits++
			case Add:
				rb = append(rb, l.Text)
				edits++
			}
		}
		if strings.Join(ra, ",") != strings.Join(a, ",") {
			t.Fatalf("iter %d: A 重建失败\na=%v\nb=%v\nlines=%v", iter, a, b, lines)
		}
		if strings.Join(rb, ",") != strings.Join(b, ",") {
			t.Fatalf("iter %d: B 重建失败\na=%v\nb=%v\nlines=%v", iter, a, b, lines)
		}
		want := len(a) + len(b) - 2*lcsLen(a, b)
		if edits != want {
			t.Fatalf("iter %d: 编辑数 %d，最小应为 %d\na=%v b=%v", iter, edits, want, a, b)
		}
	}
}

func TestUnified(t *testing.T) {
	a := "1\n2\n3\n4\n5\n6\n7\n8\n9\n10"
	b := "1\n2\n3\n4\n5\n6\n7\n8\n9\nTEN"
	out := Unified(a, b, "a.txt", "b.txt")
	if !strings.Contains(out, "--- a.txt") || !strings.Contains(out, "+++ b.txt") {
		t.Fatalf("缺头部：\n%s", out)
	}
	if !strings.Contains(out, "@@ -7,4 +7,4 @@") {
		t.Fatalf("hunk 头不对：\n%s", out)
	}
	if !strings.Contains(out, "-10") || !strings.Contains(out, "+TEN") {
		t.Fatalf("缺变更行：\n%s", out)
	}
	// 完全相同时没有 hunk
	if out := Unified("same", "same", "", ""); strings.Contains(out, "@@") {
		t.Fatalf("相同文本不应有 hunk：%s", out)
	}
}

func TestLinesGuard(t *testing.T) {
	a := "a\nb\nc\nd\n"
	b := "a\nx\nc\ny\n"
	lines, limited := LinesGuard(a, b, DefaultLimit())
	if limited {
		t.Fatal("small diff should not be limited")
	}
	if s := Count(lines); s.Added != 2 || s.Removed != 2 {
		t.Fatalf("stats: %+v", s)
	}
	// 极小的预算强制触发保底分支
	var bigA, bigB strings.Builder
	for i := 0; i < 2000; i++ {
		bigA.WriteString("line-a-" + strconv.Itoa(i) + "\n")
		bigB.WriteString("line-b-" + strconv.Itoa(i) + "\n")
	}
	lines2, limited2 := LinesGuard(bigA.String(), bigB.String(), Limit{MaxCells: 100, Timeout: time.Second})
	if !limited2 {
		t.Fatal("tiny budget should be limited")
	}
	s := Count(lines2)
	if s.Removed != 2000 || s.Added != 2000 {
		t.Fatalf("fallback must keep all content: %+v", s)
	}
	// 极短时间预算（1ns，不依赖 sleep / 机器速度）：deadline 在进入 Myers 循环前
	// 必然已过期，必须确定性地走超时保底分支并保留两侧全部内容。
	lines3, limited3 := LinesGuard(bigA.String(), bigB.String(), Limit{MaxCells: 1 << 60, MaxBytes: 1 << 20, Timeout: time.Nanosecond})
	if !limited3 {
		t.Fatal("1ns timeout budget should deterministically trigger fallback")
	}
	if s := Count(lines3); s.Removed != 2000 || s.Added != 2000 {
		t.Fatalf("timeout fallback must keep all content: %+v", s)
	}
}

func TestLinesOptionsAndWords(t *testing.T) {
	a := "Hello   World\nkeep\nfoo bar"
	b := "hello world\nkeep\nfoo baz"
	lines := LinesOpt(a, b, Options{IgnoreCase: true, IgnoreSpace: true})
	st := Count(lines)
	if st.Added != 1 || st.Removed != 1 {
		t.Fatalf("ignore options should only change line 3: %+v %v", st, lines)
	}
	if lines[0].Kind != Equal || lines[0].Text != "Hello   World" {
		t.Fatalf("display should preserve original text: %v", lines[0])
	}
	// 不忽略时应识别为 3 个变更
	plain := Count(LinesOpt(a, b, Options{}))
	if plain.Added != 2 || plain.Removed != 2 {
		t.Fatalf("plain diff stats=%+v", plain)
	}
	w := Words("foo bar", "foo baz", Options{})
	inline := RenderInline(w)
	if !strings.Contains(inline, "[-bar-]") || !strings.Contains(inline, "{+baz+}") || !strings.HasPrefix(inline, "foo ") {
		t.Fatalf("inline=%q", inline)
	}
	wu := Words("FOO", "foo", Options{IgnoreCase: true})
	if Count(wu).Added != 0 || Count(wu).Removed != 0 {
		t.Fatalf("ignore case words: %v", wu)
	}
	uni := UnifiedOpt("a b", "a c", "a.txt", "b.txt", Options{IgnoreSpace: true})
	if !strings.Contains(uni, "-a b") || !strings.Contains(uni, "+a c") {
		t.Fatalf("unified:\n%s", uni)
	}
}

func TestGuardTraceMemoryBudget(t *testing.T) {
	var a, b strings.Builder
	for i := 0; i < 3000; i++ {
		a.WriteString("a-" + strconv.Itoa(i) + "\n")
		b.WriteString("b-" + strconv.Itoa(i) + "\n")
	}
	// 编辑距离 6000，若仍按 O(D·N) 拷贝整条 v 会占用数百 MB；
	// 带快照 + 1 MiB 内存预算应在少量迭代后停下并返回完整保底结果。
	lines, limited := LinesGuard(a.String(), b.String(), Limit{MaxCells: 1 << 60, MaxBytes: 1 << 20, Timeout: 10 * time.Second})
	if !limited {
		t.Fatal("tiny memory budget should limit large diff")
	}
	st := Count(lines)
	if st.Removed != 3000 || st.Added != 3000 {
		t.Fatalf("fallback must preserve all lines: %+v", st)
	}
}

func TestWordsGuardMatchesWordsAndHonorsBudget(t *testing.T) {
	a, b := "foo bar baz", "foo qux baz"
	want := Words(a, b, Options{})
	got, limited := WordsGuard(a, b, Options{}, DefaultLimit())
	if limited {
		t.Fatal("small word diff should not be limited")
	}
	if RenderInline(got) != RenderInline(want) {
		t.Fatalf("WordsGuard differs from Words:\n%s\n%s", RenderInline(got), RenderInline(want))
	}

	// 两侧各 2000 个互不相同的词，强制极小格数预算应尽快保底并置 limited。
	bigA := strings.TrimSpace(strings.Repeat("alpha ", 2000))
	bigB := strings.TrimSpace(strings.Repeat("beta ", 2000))
	lines, limited := WordsGuard(bigA, bigB, Options{}, Limit{MaxCells: 100, Timeout: 2 * time.Second})
	if !limited {
		t.Fatal("tiny cell budget should limit large word diff")
	}
	wantTokens := len(wordTokens(bigA))
	if st := Count(lines); st.Removed != wantTokens || st.Added != wantTokens {
		t.Fatalf("fallback must preserve word tokens: %+v", st)
	}
}
