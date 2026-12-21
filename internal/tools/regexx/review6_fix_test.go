package regexx

import (
	"errors"
	"regexp"
	"strings"
	"testing"

	"github.com/lishuangquan1987/tol/internal/i18n"
)

func TestRE2ReplaceMatchesStdlibExpansion(t *testing.T) {
	cases := []struct {
		pattern, input, repl string
	}{
		{`a`, "banana", "X"},
		{`(a)(b)?`, "aba", "[$1|$2]"},
		{`(?P<word>[a-z]+)`, "hi there 42", "<${word}:$0>"},
		{`(?m)^`, "a\nb\n", ">"},
		{`$`, "abc", "!"},
		{`x*`, "axbxc", "-"},
		{`a*`, "baaacaa", "[$0]"},
		{`(a)|(b)`, "ab", "$1$2"},
		{`a`, "aaa", "$$-$&-${1}-$1x-${missing}-$"},
		{`(.)`, "你好🙂", "$1$1"},
		{`(?i)ab`, "AB ab", "x"},
		{`(a)(b)(c)(d)(e)(f)(g)(h)(i)(j)`, "abcdefghij", "$10-$1"},
		{`foo`, "foo foo", "$"},
	}
	for _, tc := range cases {
		pat := re2Pattern(tc.pattern, Options{})
		re := regexp.MustCompile(pat)
		want := re.ReplaceAllString(tc.input, tc.repl)
		got, err := Replace(tc.pattern, tc.input, tc.repl)
		if err != nil || got != want {
			t.Errorf("Replace(%q,%q,%q) = %q, %v; want %q", tc.pattern, tc.input, tc.repl, got, err, want)
		}
	}
	// 选项路径与标准库内联标志语义一致。
	want := regexp.MustCompile(`(?im)^a`).ReplaceAllString("a\nA", "x")
	got, err := ReplaceWithOptions(`^a`, "a\nA", "x", Options{IgnoreCase: true, Multiline: true})
	if err != nil || got != want {
		t.Fatalf("flags replace = %q, %v; want %q", got, err, want)
	}
}

func TestReplaceOutputBudget(t *testing.T) {
	assertTooLarge := func(name, out string, err error) {
		t.Helper()
		var ie *i18n.Error
		if out != "" || !errors.As(err, &ie) || ie.Key != "err.regex.output_too_large" {
			t.Fatalf("%s: out len=%d err=%v, want empty + err.regex.output_too_large", name, len(out), err)
		}
		if msg := ie.Localize(i18n.ZhHans); strings.Contains(msg, "%!") || !strings.Contains(msg, "8 MiB") {
			t.Fatalf("%s: rendered budget error = %q", name, msg)
		}
	}
	// RE2：8 KiB 输入，每处替换成 8 KiB → 64 MiB 输出，必须被 8 MiB 预算拦下。
	big := strings.Repeat("a", 8192)
	out, err := Replace("a", big, strings.Repeat("x", 8192))
	assertTooLarge("RE2 literal amplification", out, err)
	// PCRE：整段输入引用 $_ 在每处重复展开。
	out, err = ReplacePCRE("a", big, "$_")
	assertTooLarge("PCRE $_ amplification", out, err)
	out, err = ReplacePCRE("(a)", strings.Repeat("a", 4096), "$`$'")
	assertTooLarge("PCRE prefix/suffix amplification", out, err)
	// 预算内的多匹配仍完整替换。
	okInput := strings.Repeat("a", 1000)
	got, err := Replace("a", okInput, "bb")
	if err != nil || got != strings.Repeat("bb", 1000) {
		t.Fatalf("within-budget replace len=%d err=%v", len(got), err)
	}
	// 空替换不会放大，直接走标准库且不受匹配数收集限制。
	got, err = Replace("a", strings.Repeat("a", 250_000), "")
	if err != nil || got != "" {
		t.Fatalf("empty replacement: len=%d err=%v", len(got), err)
	}
}

func TestReplaceMatchCountLimit(t *testing.T) {
	out, err := Replace(".", strings.Repeat("a", maxReplaceMatches+10), "$0")
	var ie *i18n.Error
	if out != "" || !errors.As(err, &ie) || ie.Key != "err.regex.replace_matches" {
		t.Fatalf("match count cap: out len=%d err=%v, want err.regex.replace_matches", len(out), err)
	}
	// 未超匹配数且输出在预算内正常。
	in := strings.Repeat("a", 1000)
	got, err := Replace(".", in, "$0")
	if err != nil || got != in {
		t.Fatalf("within-limit $0 replace = len %d, %v", len(got), err)
	}
}
