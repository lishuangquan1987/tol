package ui

import (
	"strings"
	"testing"
	"time"

	mgo "github.com/egoist/mygo/ui"

	"github.com/lishuangquan1987/tol/internal/i18n"
)

func newJSONTestApp() *App {
	return &App{
		lang:            mgo.NewSignal(i18n.ZhHans),
		jsonIn:          mgo.NewSignal(""),
		jsonOut:         mgo.NewSignal(""),
		jsonErr:         mgo.NewSignal(""),
		jsonJQ:          mgo.NewSignal(""),
		jsonIndent:      mgo.NewSignal(0),
		jsonSort:        mgo.NewSignal(false),
		jsonEscapeASCII: mgo.NewSignal(false),
		jsonInB:         mgo.NewSignal(""),
		jsonMode:        mgo.NewSignal(0),
		jsonMore:        mgo.NewSignal("go"),
		jsonAutoPaused:  mgo.NewSignal(false),
		jsonErrCtx:      mgo.NewSignal[*jsonErrorContext](nil),
		suppressHis:     true,
	}
}

func waitJSONAuto(t *testing.T, done <-chan struct{}) {
	t.Helper()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("scheduled JSON run did not execute within 2s")
	}
}

func TestJSONScheduleAutoFormatsAndKeepsLastOperation(t *testing.T) {
	oldHook := postUIHook
	done := make(chan struct{}, 8)
	postUIHook = func(fn func()) {
		fn()
		done <- struct{}{}
	}
	defer func() { postUIHook = oldHook }()

	a := newJSONTestApp()
	a.jsonIn.Set(`{"b":2,"a":1}`)
	a.scheduleJSON()
	waitJSONAuto(t, done)
	if a.lastJSONOp != "format" || a.jsonOut.Peek() != "{\n  \"b\": 2,\n  \"a\": 1\n}" {
		t.Fatalf("initial auto format: op=%q out=%q err=%q", a.lastJSONOp, a.jsonOut.Peek(), a.jsonErr.Peek())
	}
	if len(a.history) != 0 {
		t.Fatalf("auto run should not write history, got %d entries", len(a.history))
	}

	// 修改格式化选项后沿用当前操作，自动刷新结果。
	a.jsonSort.Set(true)
	a.scheduleJSON()
	waitJSONAuto(t, done)
	if got := a.jsonOut.Peek(); got != "{\n  \"a\": 1,\n  \"b\": 2\n}" {
		t.Fatalf("auto sort result=%q", got)
	}

	// 显式生成 Go struct 后，改动输入继续用同一操作实时重算。
	a.runJSON("go")
	if a.lastJSONOp != "go" || !strings.Contains(a.jsonOut.Peek(), "type Root struct") {
		t.Fatalf("explicit go result: op=%q out=%q err=%q", a.lastJSONOp, a.jsonOut.Peek(), a.jsonErr.Peek())
	}
	a.jsonIn.Set(`{"x":1}`)
	a.scheduleJSON()
	waitJSONAuto(t, done)
	if a.lastJSONOp != "go" || !strings.Contains(a.jsonOut.Peek(), "X int64") {
		t.Fatalf("auto go result: op=%q out=%q err=%q", a.lastJSONOp, a.jsonOut.Peek(), a.jsonErr.Peek())
	}

	// jq 输入变化直接进入 jq 操作，不会被当前 format / go 操作吞掉。
	a.jsonIn.Set(`{"tags":["a","b"]}`)
	a.jsonJQ.Set(".tags[]")
	a.scheduleJSONJQ()
	waitJSONAuto(t, done)
	if a.lastJSONOp != "jq" || a.jsonOut.Peek() != "\"a\"\n\"b\"" {
		t.Fatalf("auto jq result: op=%q out=%q err=%q", a.lastJSONOp, a.jsonOut.Peek(), a.jsonErr.Peek())
	}
	if a.jsonCurrentOp() != "jq" || a.jsonMode.Peek() != jsonModeMore || a.jsonMore.Peek() != "jq" {
		t.Fatalf("jq auto run must sync the mode selector: current=%q mode=%d more=%q", a.jsonCurrentOp(), a.jsonMode.Peek(), a.jsonMore.Peek())
	}
	seen := map[string]bool{}
	for _, op := range jsonAllOps {
		if seen[op] {
			t.Fatalf("jsonAllOps contains duplicate %q", op)
		}
		seen[op] = true
	}
}

func TestJSONAutoErrorContextAndRecovery(t *testing.T) {
	oldHook := postUIHook
	done := make(chan struct{}, 4)
	postUIHook = func(fn func()) {
		fn()
		done <- struct{}{}
	}
	defer func() { postUIHook = oldHook }()

	a := newJSONTestApp()
	a.jsonIn.Set("{\n  \"a\": 1,\n  \"b\": }\n")
	a.scheduleJSON()
	waitJSONAuto(t, done)
	if a.jsonErr.Peek() == "" || a.jsonOut.Peek() != "" {
		t.Fatalf("invalid input should fail: err=%q out=%q", a.jsonErr.Peek(), a.jsonOut.Peek())
	}
	ctx := a.jsonErrCtx.Peek()
	if ctx == nil || ctx.Line != 3 || ctx.Col != 8 {
		t.Fatalf("error context = %+v, want line 3 col 8", ctx)
	}
	lines := strings.Split(ctx.Snippet, "\n")
	if len(lines) != 2 || !strings.Contains(lines[0], "\"b\": }") || lines[1] != "       ^" {
		t.Fatalf("snippet not aligned: %q", ctx.Snippet)
	}

	// 改为合法 JSON 后自动重算会清掉错误和上下文。
	a.jsonIn.Set(`{"ok":true}`)
	a.scheduleJSON()
	waitJSONAuto(t, done)
	if a.jsonErr.Peek() != "" || a.jsonErrCtx.Peek() != nil || a.jsonOut.Peek() != "{\n  \"ok\": true\n}" {
		t.Fatalf("recovery: err=%q ctx=%+v out=%q", a.jsonErr.Peek(), a.jsonErrCtx.Peek(), a.jsonOut.Peek())
	}
}

func TestJSONAutoPausesForLargeInputAndResumes(t *testing.T) {
	oldHook := postUIHook
	done := make(chan struct{}, 2)
	postUIHook = func(fn func()) {
		fn()
		done <- struct{}{}
	}
	defer func() { postUIHook = oldHook }()

	a := newJSONTestApp()
	a.jsonOut.Set("stale")
	a.jsonErr.Set("stale error")
	a.jsonIn.Set(strings.Repeat("a", jsonAutoMaxBytes+1))
	a.scheduleJSON()
	if a.jsonOut.Peek() != "" || a.jsonErr.Peek() != "" || !a.jsonAutoPaused.Peek() {
		t.Fatalf("large input state: out=%q err=%q paused=%v", a.jsonOut.Peek(), a.jsonErr.Peek(), a.jsonAutoPaused.Peek())
	}

	a.jsonIn.Set(`{"small":1}`)
	a.scheduleJSON()
	waitJSONAuto(t, done)
	if a.jsonAutoPaused.Peek() || a.jsonOut.Peek() != "{\n  \"small\": 1\n}" {
		t.Fatalf("resume after shrinking: paused=%v out=%q", a.jsonAutoPaused.Peek(), a.jsonOut.Peek())
	}
	if a.jsonErrCtx.Peek() != nil {
		t.Fatal("old error context must be cleared on resume")
	}

	// 对比 / Schema 同时使用 B 时，两边的总大小共同决定是否自动执行。
	a.lastJSONOp = "schema"
	a.jsonIn.Set(`{}`)
	a.jsonInB.Set(strings.Repeat(" ", jsonAutoMaxBytes))
	a.scheduleJSON()
	if !a.jsonAutoPaused.Peek() || a.jsonOut.Peek() != "" {
		t.Fatalf("schema auto threshold should include B: paused=%v out=%q", a.jsonAutoPaused.Peek(), a.jsonOut.Peek())
	}
}

func TestJSONClearCancelsPendingAutoRun(t *testing.T) {
	oldHook := postUIHook
	done := make(chan struct{}, 2)
	postUIHook = func(fn func()) {
		fn()
		done <- struct{}{}
	}
	defer func() { postUIHook = oldHook }()

	a := newJSONTestApp()
	a.jsonIn.Set(`{"a":1}`)
	a.scheduleJSON()
	a.clearJSON()
	waitJSONAuto(t, done)
	if a.jsonIn.Peek() != "" || a.jsonOut.Peek() != "" || a.lastJSONOp != "" {
		t.Fatalf("cleared run leaked state: in=%q out=%q op=%q", a.jsonIn.Peek(), a.jsonOut.Peek(), a.lastJSONOp)
	}
}

func TestJSONApplyResultAndErrorExcerpt(t *testing.T) {
	a := newJSONTestApp()
	a.jsonIn.Set(`{"b":2,"a":1}`)
	a.jsonSort.Set(true)
	a.runJSON("format")
	a.applyJSONResult()
	if got := a.jsonIn.Peek(); got != "{\n  \"a\": 1,\n  \"b\": 2\n}" {
		t.Fatalf("apply result input=%q", got)
	}
	if a.jsonOut.Peek() == "" || a.jsonErr.Peek() != "" {
		t.Fatalf("apply result should keep valid output: out=%q err=%q", a.jsonOut.Peek(), a.jsonErr.Peek())
	}

	if got := jsonErrorExcerpt("\tX", 1, 2); got != "    X\n    ^" {
		t.Fatalf("tab caret excerpt=%q", got)
	}
	if got := jsonErrorExcerpt("你好}", 1, 3); got != "你好}\n    ^" {
		t.Fatalf("wide character caret excerpt=%q", got)
	}
	if got := jsonErrorExcerpt("a\n中文错误", 2, 3); got != "中文错误\n    ^" {
		t.Fatalf("CJK line excerpt=%q", got)
	}
	if got := jsonErrorExcerpt("abc", 9, 1); got != "" {
		t.Fatalf("out-of-range line excerpt=%q, want empty", got)
	}
	long := "HEAD" + strings.Repeat("x", 300) + "BADTAIL"
	got := jsonErrorExcerpt(long, 1, len("HEAD")+len(strings.Repeat("x", 300))+1)
	lines := strings.Split(got, "\n")
	if len(lines) != 2 || !strings.HasPrefix(lines[0], "…") || !strings.Contains(lines[0], "BADTAIL") {
		t.Fatalf("long line excerpt unexpected: %q", got)
	}
	if !strings.HasSuffix(lines[1], "^") || strings.TrimSpace(strings.TrimSuffix(lines[1], "^")) != "" {
		t.Fatalf("long line caret line unexpected: %q", lines[1])
	}
}

func TestJSONBErrorContextUsesTheInvalidPanel(t *testing.T) {
	a := newJSONTestApp()
	a.jsonIn.Set(`{"ok":1}`)
	a.jsonInB.Set("{\n  \"bad\": ]}")
	a.runJSON("struct_diff")
	ctx := a.jsonErrCtx.Peek()
	if ctx == nil || ctx.Line != 2 || ctx.Col != 10 {
		t.Fatalf("B panel error context = %+v", ctx)
	}
	if !strings.Contains(ctx.Snippet, "\"bad\": ]") {
		t.Fatalf("context points at wrong panel: %q", ctx.Snippet)
	}
}
