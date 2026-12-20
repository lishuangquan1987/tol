package ui

import (
	"strings"
	"testing"
	"time"

	mgo "github.com/egoist/mygo/ui"

	"github.com/lishuangquan1987/tol/internal/i18n"
	"github.com/lishuangquan1987/tol/internal/tools/regexx"
)

func newRegexTestApp() *App {
	return &App{
		lang:         mgo.NewSignal(i18n.ZhHans),
		rePattern:    mgo.NewSignal(""),
		reInput:      mgo.NewSignal(""),
		reRepl:       mgo.NewSignal(""),
		reOut:        mgo.NewSignal(""),
		reErr:        mgo.NewSignal(""),
		reCode:       mgo.NewSignal(""),
		rePCRE:       mgo.NewSignal(false),
		reIgnoreCase: mgo.NewSignal(false),
		reMultiline:  mgo.NewSignal(false),
		reDotAll:     mgo.NewSignal(false),
		reView:       mgo.NewSignal(&regexViewState{}),
		rePick:       mgo.NewSignal(0),
		suppressHis:  true,
	}
}

func joinRegexSegments(segments []regexSegment) string {
	var b strings.Builder
	for _, seg := range segments {
		b.WriteString(seg.Text)
	}
	return b.String()
}

func TestRegexHighlightSegmentsPreserveInputAndSelection(t *testing.T) {
	input := "name=tol version=2"
	res, err := regexx.Find(`(\w+)=(\w+)`, input)
	if err != nil {
		t.Fatal(err)
	}
	segments := regexHighlightSegments(input, res.Matches, 1, regexPreviewMaxMatches)
	if got := joinRegexSegments(segments); got != input {
		t.Fatalf("segments changed input: got %q, want %q", got, input)
	}
	selected := 0
	for _, seg := range segments {
		if seg.Selected {
			selected++
			if seg.Match != 1 {
				t.Fatalf("selected segment has match=%d, want 1", seg.Match)
			}
		}
	}
	if selected != 1 {
		t.Fatalf("selected segments=%d, want 1", selected)
	}
	// 越界的选中项不清空高亮，只是没有选中段。
	for _, seg := range regexHighlightSegments(input, res.Matches, 99, regexPreviewMaxMatches) {
		if seg.Selected {
			t.Fatal("out-of-range selected index should select nothing")
		}
	}
	// 上限只影响可浏览的高亮；输入本身必须完整保留。
	limited := regexHighlightSegments(input, res.Matches, 0, 1)
	if got := joinRegexSegments(limited); got != input {
		t.Fatalf("limited segments changed input: got %q", got)
	}
	if limited[0].Match != 0 || limited[0].Selected != true {
		t.Fatalf("first limited segment = %+v, want selected first match", limited[0])
	}
}

func TestRegexHighlightSegmentsZeroWidthAndOverlap(t *testing.T) {
	res, err := regexx.Find("^", "hello")
	if err != nil {
		t.Fatal(err)
	}
	segments := regexHighlightSegments("hello", res.Matches, 0, 10)
	if len(segments) < 2 || segments[0].Text != regexZeroMark || !segments[0].Zero || !segments[0].Selected {
		t.Fatalf("zero-width marker missing: %+v", segments)
	}
	if segments[1].Text != "hello" || segments[1].Match != -1 {
		t.Fatalf("text after zero-width match = %+v", segments[1])
	}

	// 人为给出重叠 / 越界匹配时只保留第一段，不重复输出原文，也不 panic。
	overlap := []regexx.Match{
		{Text: "ab", Index: 0},
		{Text: "bc", Index: 1},
		{Text: "x", Index: 99},
	}
	segments = regexHighlightSegments("abc", overlap, 0, 10)
	if got := joinRegexSegments(segments); got != "abc" {
		t.Fatalf("overlap segments = %q", got)
	}
}

func TestRegexLineColAndValueHelpers(t *testing.T) {
	cases := []struct {
		input string
		index int
		line  int
		col   int
	}{
		{"", 0, 1, 1},
		{"abc\nxyz", 0, 1, 1},
		{"abc\nxyz", 4, 2, 1},
		{"abc\nxyz", 6, 2, 3},
		{"你a\n好", len("你"), 1, 2},
		{"abc", -1, 1, 1},
		{"abc", 99, 1, 4},
	}
	for _, c := range cases {
		line, col := regexLineCol(c.input, c.index)
		if line != c.line || col != c.col {
			t.Errorf("regexLineCol(%q,%d) = %d:%d, want %d:%d", c.input, c.index, line, col, c.line, c.col)
		}
	}
	if got := regexVisibleValue("a\tb\r\nc"); got != `a\tb\r`+"\nc" {
		t.Fatalf("regexVisibleValue = %q", got)
	}
	long := strings.Repeat("字", regexValuePreviewRunes+1)
	if got := regexShorten(long); !strings.HasSuffix(got, "…") || len([]rune(got)) != regexValuePreviewRunes+1 {
		t.Fatalf("regexShorten length/content wrong: %q", got)
	}
	if got := regexShorten("短文本"); got != "短文本" {
		t.Fatalf("regexShorten changed short text: %q", got)
	}
}

func TestRegexAllMatchesAndGroupCopyText(t *testing.T) {
	matches := []regexx.Match{{Text: "one"}, {Text: "two"}}
	if got := regexAllMatchesText(matches); got != "one\ntwo" {
		t.Fatalf("all matches = %q", got)
	}
	if got := regexAllMatchesText([]regexx.Match{{Text: ""}, {Text: ""}}); got != "" {
		t.Fatalf("all-zero-width matches should return empty, got %q", got)
	}
	m := regexx.Match{Text: "a=1", Groups: []regexx.Group{
		{Name: "key", Value: "a", Set: true},
		{Name: "", Value: "1", Set: true},
		{Name: "", Set: false},
	}}
	want := "$0\ta=1\nkey\ta\n$2\t1\n$3\t(未参与匹配)"
	if got := regexGroupsText(m, "(未参与匹配)"); got != want {
		t.Fatalf("groups text:\n got %q\nwant %q", got, want)
	}
}

func TestRegexRunBuildsStructuredState(t *testing.T) {
	a := newRegexTestApp()
	a.rePattern.Set(`(\w+)=(\d+)`)
	a.reInput.Set("a=1\nb=22")
	a.runRegex("find")
	if a.reErr.Peek() != "" {
		t.Fatalf("find error: %s", a.reErr.Peek())
	}
	st := a.reView.Peek()
	if st.Mode != "find" || len(st.Matches) != 2 || st.Truncated {
		t.Fatalf("find state = %+v", st)
	}
	if st.Matches[1].Text != "b=22" || st.Matches[1].Groups[1].Value != "22" {
		t.Fatalf("second match = %+v", st.Matches[1])
	}
	if a.reOut.Peek() != "a=1\nb=22" || a.rePick.Peek() != 0 {
		t.Fatalf("find output/pick = %q/%d", a.reOut.Peek(), a.rePick.Peek())
	}

	a.stepRegex(-1)
	if a.rePick.Peek() != 1 {
		t.Fatalf("stepRegex(-1) pick = %d, want 1", a.rePick.Peek())
	}
	a.stepRegex(1)
	if a.rePick.Peek() != 0 {
		t.Fatalf("stepRegex(1) pick = %d, want 0", a.rePick.Peek())
	}

	a.reRepl.Set("<$1>")
	a.runRegex("replace")
	st = a.reView.Peek()
	if st.Mode != "replace" || st.Output != "<a>\n<b>" || a.reOut.Peek() != st.Output {
		t.Fatalf("replace state=%+v reOut=%q", st, a.reOut.Peek())
	}
	if len(st.Matches) != 2 {
		t.Fatalf("replace should keep matches for highlighting: %+v", st.Matches)
	}
}

func TestRegexRunUsesFlagsAndClearsErrorState(t *testing.T) {
	a := newRegexTestApp()
	a.rePattern.Set("abc")
	a.reInput.Set("ABC\nabc")
	a.reIgnoreCase.Set(true)
	a.runRegex("find")
	if st := a.reView.Peek(); st.Mode != "find" || len(st.Matches) != 2 {
		t.Fatalf("i flag state = %+v", st)
	}

	a.reMultiline.Set(true)
	a.reDotAll.Set(true)
	a.rePattern.Set("^a.c$")
	a.reInput.Set("A\nC\nabc")
	a.runRegex("find")
	if st := a.reView.Peek(); len(st.Matches) != 2 || st.Matches[0].Text != "A\nC" || st.Matches[1].Text != "abc" {
		t.Fatalf("i+m+s state = %+v", st.Matches)
	}

	// 无效表达式：清掉旧匹配结果、显示本地化错误；修正后可恢复。
	a.rePattern.Set("(")
	a.runRegex("find")
	if a.reErr.Peek() == "" || a.reView.Peek().Mode != "" || a.reOut.Peek() != "" {
		t.Fatalf("invalid pattern did not clear state: err=%q view=%+v out=%q", a.reErr.Peek(), a.reView.Peek(), a.reOut.Peek())
	}
	a.rePattern.Set("abc")
	a.runRegex("find")
	if a.reErr.Peek() != "" || a.reView.Peek().Mode != "find" {
		t.Fatalf("state did not recover: err=%q view=%+v", a.reErr.Peek(), a.reView.Peek())
	}

	// 单个空格是合法正则，不能按 TrimSpace 当成空表达式。
	a.reIgnoreCase.Set(false)
	a.rePattern.Set(" ")
	a.reInput.Set("a b")
	a.runRegex("find")
	if st := a.reView.Peek(); len(st.Matches) != 1 || st.Matches[0].Text != " " {
		t.Fatalf("whitespace pattern must match: %+v", st)
	}
}

func TestRegexScheduleAutoRunsWithCurrentFlags(t *testing.T) {
	oldHook := postUIHook
	done := make(chan struct{}, 1)
	postUIHook = func(fn func()) {
		fn()
		done <- struct{}{}
	}
	defer func() { postUIHook = oldHook }()

	a := newRegexTestApp()
	a.selected = mgo.NewSignal("regex")
	a.reIgnoreCase.Set(true)
	a.rePattern.Set("HELLO")
	a.reInput.Set("hello HELLO")
	a.scheduleRegex()

	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("scheduled auto-run did not execute within 2s")
	}
	st := a.reView.Peek()
	if a.reErr.Peek() != "" || st.Mode != "find" || len(st.Matches) != 2 {
		t.Fatalf("auto run ignored case-insensitive flag: err=%q state=%+v", a.reErr.Peek(), st)
	}
	if len(a.history) != 0 {
		t.Fatalf("auto run should not write history, got %d entries", len(a.history))
	}
}
