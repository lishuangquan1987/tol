package textx

import "testing"

func TestStatsOf(t *testing.T) {
	src := "Hello, 世界 123\n\nfoo bar\r\n"
	st := StatsOf(src)
	// 24 字符；空白共 7 个（空格 3 + 换行 4）→ 17 个不含空白；
	// UTF-8：ASCII 22 字节 + 世界 2 字 6 字节 = 28 字节。
	if st.Runes != 24 || st.RunesNoSpace != 17 || st.Bytes != 28 ||
		st.Lines != 3 || st.NonEmptyLines != 2 || st.Words != 4 || st.CJK != 2 {
		t.Fatalf("StatsOf = %+v", st)
	}
	if st.ReadingSeconds <= 0 {
		t.Fatalf("ReadingSeconds = %d, want > 0", st.ReadingSeconds)
	}
	if z := StatsOf(""); z != (Stats{}) {
		t.Fatalf("empty stats = %+v", z)
	}
	zh := StatsOf("你好，世界")
	if zh.CJK != 4 || zh.Words != 0 || zh.Lines != 1 || zh.Bytes != 15 {
		t.Fatalf("zh stats = %+v", zh)
	}
}

func TestApplyLineOps(t *testing.T) {
	src := "  b  \n\na\nA\na\n  c\n"
	cases := []struct {
		op   string
		want string
	}{
		{"trim", "b  \n\na\nA\na\n  c"},
		{"trim_lines", "  b\n\na\nA\na\n  c\n"},
		{"strip_blank", "  b  \na\nA\na\n  c\n"},
		{"dedupe", "  b  \n\na\nA\n  c\n"},
		{"dedupe_ci", "  b  \n\na\n  c\n"},
		{"sort_asc", "\n  b  \n  c\nA\na\na\n"},
		{"sort_desc", "a\na\nA\n  c\n  b  \n\n"},
		{"sort_len", "\nA\na\na\n  c\n  b  \n"},
		{"reverse_lines", "  c\na\nA\na\n\n  b  \n"},
		{"collapse_spaces", "b\n\na\nA\na\nc\n"},
		{"crlf_to_lf", "  b  \n\na\nA\na\n  c\n"},
		{"lf_to_crlf", "  b  \r\n\r\na\r\nA\r\na\r\n  c\r\n"},
	}
	for _, c := range cases {
		if got := Apply(src, c.op); got != c.want {
			t.Errorf("%s: got %q, want %q", c.op, got, c.want)
		}
	}
	if got := Apply("a\r\nb\r\n", "crlf_to_lf"); got != "a\nb\n" {
		t.Fatalf("crlf normalize = %q", got)
	}
	if got := Apply("\uFEFF{\"a\":1}", "strip_bom"); got != "{\"a\":1}" {
		t.Fatalf("strip_bom = %q", got)
	}
	if got := Apply("abc", "nope"); got != "abc" {
		t.Fatalf("unknown op = %q", got)
	}
	if got := Apply("", "upper"); got != "" {
		t.Fatalf("empty apply = %q", got)
	}
	// 末尾换行在行操作后保留
	if got := Apply("b\na\n", "sort_asc"); got != "a\nb\n" {
		t.Fatalf("sort keep trailing = %q", got)
	}
	// 只有空行的文本去空行后得到空串
	if got := Apply("\n\n", "strip_blank"); got != "" {
		t.Fatalf("blank strip = %q", got)
	}
}

func TestApplyCaseAndWidth(t *testing.T) {
	if got := Apply("hello WORLD", "upper"); got != "HELLO WORLD" {
		t.Fatalf("upper = %q", got)
	}
	if got := Apply("Hello WORLD", "lower"); got != "hello world" {
		t.Fatalf("lower = %q", got)
	}
	if got := Apply("hello-world foo_bar 3rd", "title"); got != "Hello-World Foo_Bar 3rd" {
		t.Fatalf("title = %q", got)
	}
	if got := Apply("中文ＡＢＣ１２３　", "full_to_half"); got != "中文ABC123 " {
		t.Fatalf("full_to_half = %q", got)
	}
	if got := Apply("ABC123 ", "half_to_full"); got != "ＡＢＣ１２３　" {
		t.Fatalf("half_to_full = %q", got)
	}
	if got := Apply("中文abc", "reverse_text"); got != "cba文中" {
		t.Fatalf("reverse_text = %q", got)
	}
}

func TestReplaceAll(t *testing.T) {
	if got := ReplaceAll("a-b-a", "a", "x", false); got != "x-b-x" {
		t.Fatalf("replace = %q", got)
	}
	if got := ReplaceAll("Foo foo FOO", "foo", "bar", true); got != "bar bar bar" {
		t.Fatalf("replace ci = %q", got)
	}
	if got := ReplaceAll("a$b (a$b)", "$", "$$", false); got != "a$$b (a$$b)" {
		t.Fatalf("replace literal = %q", got)
	}
	if got := ReplaceAll("a.b A.B", "a.b", "X", true); got != "X X" {
		t.Fatalf("replace dot ci = %q", got)
	}
	if got := ReplaceAll("abc", "", "x", false); got != "abc" {
		t.Fatalf("empty find = %q", got)
	}
}
