package regexx

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/lishuangquan1987/tol/internal/i18n"
)

// 大前缀 + 大量匹配：旧实现每个匹配 / 捕获组都从输入开头扫描 rune→byte，
// 1 MiB 前缀 × 8000 匹配会退化成数十亿次扫描并远超 2 秒预算。
func TestPCRERuneOffsetsManyMatchesFast(t *testing.T) {
	prefix := strings.Repeat("x", 1<<20)
	input := prefix + strings.Repeat("ab", 8000)
	start := time.Now()
	res, err := FindPCRE(`a(b)`, input)
	elapsed := time.Since(start)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Matches) != 8000 {
		t.Fatalf("matches=%d, want 8000", len(res.Matches))
	}
	if res.Truncated {
		t.Fatal("8000 matches should not be truncated")
	}
	first := res.Matches[0]
	if first.Index != len(prefix) || first.Text != "ab" {
		t.Fatalf("first match index=%d text=%q, want %d/ab", first.Index, first.Text, len(prefix))
	}
	if len(first.Groups) != 1 || first.Groups[0].Value != "b" || first.Groups[0].Index != len(prefix)+1 {
		t.Fatalf("first groups=%+v", first.Groups)
	}
	last := res.Matches[len(res.Matches)-1]
	if last.Index != len(prefix)+2*7999 {
		t.Fatalf("last index=%d, want %d", last.Index, len(prefix)+2*7999)
	}
	if elapsed > time.Second {
		t.Fatalf("many-match PCRE find took %v, want < 1s (rune offset table regressed?)", elapsed)
	}
}

func TestPCRERuneOffsetsMultibyte(t *testing.T) {
	prefix := strings.Repeat("你好", 2000) // 6000 bytes / 4000 runes
	input := prefix + "a1 a2"
	res, err := FindPCRE(`a(\d)`, input)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Matches) != 2 {
		t.Fatalf("matches=%d, want 2: %+v", len(res.Matches), res.Matches)
	}
	if res.Matches[0].Index != len(prefix) || res.Matches[1].Index != len(prefix)+3 {
		t.Fatalf("match byte indices=%d,%d want %d,%d", res.Matches[0].Index, res.Matches[1].Index, len(prefix), len(prefix)+3)
	}
	if res.Matches[0].Groups[0].Index != len(prefix)+1 || res.Matches[0].Groups[0].Value != "1" {
		t.Fatalf("group0=%+v, want byte index %d", res.Matches[0].Groups[0], len(prefix)+1)
	}
	if res.Matches[1].Groups[0].Index != len(prefix)+4 || res.Matches[1].Groups[0].Value != "2" {
		t.Fatalf("group1=%+v, want byte index %d", res.Matches[1].Groups[0], len(prefix)+4)
	}
}

func TestPCRETimeoutEnforcedForWholeFind(t *testing.T) {
	start := time.Now()
	res, err := findPCREWithin(`(a+)+$`, strings.Repeat("a", 40)+"!", Options{PCRE: true}, 200*time.Millisecond)
	elapsed := time.Since(start)
	if err == nil {
		t.Fatalf("catastrophic pattern should time out, got %d matches", len(res.Matches))
	}
	if len(res.Matches) != 0 {
		t.Fatalf("timed-out find should not return partial matches: %+v", res.Matches)
	}
	var ie *i18n.Error
	if !errors.As(err, &ie) || ie.Key != "err.regex.timeout" {
		t.Fatalf("want localized err.regex.timeout, got %T %v", err, err)
	}
	if elapsed > 2*time.Second {
		t.Fatalf("timeout path too slow: %v", elapsed)
	}
	zh := err.Error()
	if strings.Contains(zh, "%!") || !strings.Contains(zh, "超时") {
		t.Fatalf("zh timeout error malformed: %q", zh)
	}
	if en := i18n.FormatError(i18n.En, err); !strings.Contains(en, "timed out") {
		t.Fatalf("en timeout error malformed: %q", en)
	}
	// 已经耗尽的预算立即返回超时错误（不依赖灾难性回溯）。
	if _, err := findPCREWithin(`a`, "a", Options{PCRE: true}, -time.Second); err == nil {
		t.Fatal("expired budget should return timeout")
	} else if !errors.As(err, &ie) || ie.Key != "err.regex.timeout" {
		t.Fatalf("expired budget error: %T %v", err, err)
	}
}

func TestPCREFindStillTruncatesAtMaxMatches(t *testing.T) {
	input := strings.Repeat("a", MaxMatches+5)
	res, err := FindPCRE(`a`, input)
	if err != nil {
		t.Fatal(err)
	}
	if !res.Truncated || len(res.Matches) != MaxMatches {
		t.Fatalf("truncated=%v matches=%d, want true/%d", res.Truncated, len(res.Matches), MaxMatches)
	}
	if res.Matches[MaxMatches-1].Index != MaxMatches-1 {
		t.Fatalf("last index=%d", res.Matches[MaxMatches-1].Index)
	}
	// 恰好 MaxMatches 条不应标记截断。
	res, err = FindPCRE(`a`, strings.Repeat("a", MaxMatches))
	if err != nil {
		t.Fatal(err)
	}
	if res.Truncated || len(res.Matches) != MaxMatches {
		t.Fatalf("exact limit: truncated=%v matches=%d", res.Truncated, len(res.Matches))
	}
}

func TestPCREReplaceTokensMatchRegexp2Semantics(t *testing.T) {
	cases := []struct {
		pattern, input, replacement, want string
	}{
		{`(\w+)-(\w+)`, "a-b c-d", "$2_$1", "b_a d_c"},
		{`(\w+)-(\w+)`, "a-b c-d", "$$ $0 $& ${1} ${2}", "$ a-b a-b a b $ c-d c-d c d"},
		{`(\w+)-(\w+)`, "a-b c-d", "<$`|$'>", "<| c-d> <a-b |>"},
		{`(\w+)-(\w+)`, "a-b c-d", "$3$x${nope}$", "$3$x${nope}$ $3$x${nope}$"},
		{`(\w+)-(\w+)`, "a-b", "$12 ${12}", "$12 ${12}"},
		{`(?<word>\w+)`, "hi there", "${word}!", "hi! there!"},
		{`(?<word>\w+)`, "hi there", "$_", "hi there hi there"},
		{`(a)|(b)`, "ab", "[$+]", "[][b]"},
		{`(a)|(b)`, "ab", "[$1][$2]", "[a][][][b]"},
		// $+ 在没有任何捕获组时指向 group 0（整个匹配），不是空串。
		{`abc`, "abc", "[$+]", "[abc]"},
		{`abc`, "xabcx", "<$+>", "x<abc>x"},
		{`a(b)?`, "a ab", "[$+]", "[] [b]"},
		{`(你好)`, "前缀你好后缀", "[$1]", "前缀[你好]后缀"},
		{`x*`, "ab", "-", "-a-b-"},
	}
	for _, c := range cases {
		got, err := ReplacePCRE(c.pattern, c.input, c.replacement)
		if err != nil {
			t.Errorf("%s / %q: %v", c.pattern, c.replacement, err)
			continue
		}
		if got != c.want {
			t.Errorf("ReplacePCRE(%q, %q, %q) = %q, want %q", c.pattern, c.input, c.replacement, got, c.want)
		}
	}
}

func TestPCREReplaceTimeoutEnforced(t *testing.T) {
	start := time.Now()
	out, err := replacePCREWithin(`(a+)+$`, strings.Repeat("a", 40)+"!", "x", Options{PCRE: true}, 200*time.Millisecond)
	elapsed := time.Since(start)
	if err == nil {
		t.Fatalf("catastrophic replace should time out, got %q", out)
	}
	if out != "" {
		t.Fatalf("timed-out replace should return empty output, got %d bytes", len(out))
	}
	var ie *i18n.Error
	if !errors.As(err, &ie) || ie.Key != "err.regex.timeout" {
		t.Fatalf("want err.regex.timeout, got %T %v", err, err)
	}
	if elapsed > 2*time.Second {
		t.Fatalf("replace timeout path too slow: %v", elapsed)
	}
}
