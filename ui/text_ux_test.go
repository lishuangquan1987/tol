package ui

import (
	"strings"
	"testing"
	"time"

	mgo "github.com/egoist/mygo/ui"

	"github.com/lishuangquan1987/tol/internal/i18n"
)

func newTextTestApp() *App {
	return &App{
		lang:           mgo.NewSignal(i18n.ZhHans),
		textIn:         mgo.NewSignal(""),
		textOut:        mgo.NewSignal(""),
		textFind:       mgo.NewSignal(""),
		textRepl:       mgo.NewSignal(""),
		textIgnoreCase: mgo.NewSignal(false),
		textOp:         mgo.NewSignal(""),
		textMode:       mgo.NewSignal(0),
		textMore:       mgo.NewSignal(textMoreOps[0]),
		textOpAll:      mgo.NewSignal(textPrimary[0]),
		textAutoPaused: mgo.NewSignal(false),
		historyRev:     mgo.NewSignal(0),
		suppressHis:    true,
	}
}

func waitTextAuto(t *testing.T, done <-chan struct{}) {
	t.Helper()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("scheduled text re-run did not execute within 2s")
	}
}

func TestTextAutoRunsLastOperationAndReplace(t *testing.T) {
	oldHook := postUIHook
	done := make(chan struct{}, 6)
	postUIHook = func(fn func()) {
		fn()
		done <- struct{}{}
	}
	defer func() { postUIHook = oldHook }()

	a := newTextTestApp()
	a.textIn.Set("hello\nworld")
	a.scheduleText()
	waitTextAuto(t, done)
	if a.textOut.Peek() != "" || a.textOp.Peek() != "" {
		t.Fatalf("no previous operation should stay quiet: out=%q op=%q", a.textOut.Peek(), a.textOp.Peek())
	}

	a.suppressHis = false
	a.applyText("upper")
	if a.textOut.Peek() != "HELLO\nWORLD" || a.textOp.Peek() != "upper" {
		t.Fatalf("upper result: out=%q op=%q", a.textOut.Peek(), a.textOp.Peek())
	}
	hist := len(a.history)
	a.textIn.Set("one\ntwo")
	a.scheduleText()
	waitTextAuto(t, done)
	if a.textOut.Peek() != "ONE\nTWO" || a.textOp.Peek() != "upper" {
		t.Fatalf("auto upper rerun: out=%q op=%q", a.textOut.Peek(), a.textOp.Peek())
	}
	if len(a.history) != hist {
		t.Fatalf("auto text rerun wrote history: %d -> %d", hist, len(a.history))
	}

	a.textFind.Set("o")
	a.textRepl.Set("0")
	a.applyReplace()
	if a.textOut.Peek() != "0ne\ntw0" || a.textOp.Peek() != "replace" {
		t.Fatalf("replace result: out=%q op=%q", a.textOut.Peek(), a.textOp.Peek())
	}
	hist = len(a.history)
	a.textRepl.Set("X")
	a.scheduleText()
	waitTextAuto(t, done)
	if a.textOut.Peek() != "Xne\ntwX" || a.textOp.Peek() != "replace" {
		t.Fatalf("auto replace on repl change: out=%q op=%q", a.textOut.Peek(), a.textOp.Peek())
	}
	if len(a.history) != hist {
		t.Fatalf("auto replace rerun wrote history: %d -> %d", hist, len(a.history))
	}

	// 忽略大小写变化也自动重算；查找词清空时清掉旧结果。
	a.textIn.Set("x X")
	a.textFind.Set("x")
	a.textRepl.Set("Y")
	a.textIgnoreCase.Set(false)
	a.applyReplace()
	if a.textOut.Peek() != "Y X" {
		t.Fatalf("case-sensitive replace = %q", a.textOut.Peek())
	}
	hist = len(a.history)
	a.textIgnoreCase.Set(true)
	a.scheduleText()
	waitTextAuto(t, done)
	if a.textOut.Peek() != "Y Y" {
		t.Fatalf("ignore-case auto replace = %q", a.textOut.Peek())
	}
	if len(a.history) != hist {
		t.Fatalf("auto ignore-case replace wrote history: %d -> %d", hist, len(a.history))
	}
	a.textFind.Set("")
	a.scheduleText()
	waitTextAuto(t, done)
	if a.textOut.Peek() != "" || a.textOp.Peek() != "replace" {
		t.Fatalf("empty find should clear replace result and keep op: out=%q op=%q", a.textOut.Peek(), a.textOp.Peek())
	}
}

func TestTextAutoPauseClearAndApplyResult(t *testing.T) {
	oldHook := postUIHook
	done := make(chan struct{}, 5)
	postUIHook = func(fn func()) {
		fn()
		done <- struct{}{}
	}
	defer func() { postUIHook = oldHook }()

	a := newTextTestApp()
	a.textIn.Set("abc")
	a.applyText("upper")
	if a.textOut.Peek() != "ABC" {
		t.Fatalf("upper setup = %q", a.textOut.Peek())
	}
	a.textIn.Set(strings.Repeat("x", textAutoMaxBytes+1))
	a.scheduleText()
	if !a.textAutoPaused.Peek() || a.textOut.Peek() != "" || a.textOp.Peek() != "upper" {
		t.Fatalf("large text pause: paused=%v out=%q op=%q", a.textAutoPaused.Peek(), a.textOut.Peek(), a.textOp.Peek())
	}
	a.textIn.Set("back")
	a.scheduleText()
	waitTextAuto(t, done)
	if a.textAutoPaused.Peek() || a.textOut.Peek() != "BACK" || a.textOp.Peek() != "upper" {
		t.Fatalf("resume after shrinking: paused=%v out=%q op=%q", a.textAutoPaused.Peek(), a.textOut.Peek(), a.textOp.Peek())
	}

	// 回填结果：输入变为结果，结果 / 当前操作清空；之后编辑输入不自动重跑旧操作。
	a.textIn.Set("b\na\nb")
	a.applyText("dedupe")
	if a.textOut.Peek() != "b\na" {
		t.Fatalf("dedupe setup = %q", a.textOut.Peek())
	}
	a.applyTextResult()
	if a.textIn.Peek() != "b\na" || a.textOut.Peek() != "" || a.textOp.Peek() != "" || a.textAutoPaused.Peek() {
		t.Fatalf("apply text result: in=%q out=%q op=%q", a.textIn.Peek(), a.textOut.Peek(), a.textOp.Peek())
	}
	a.textIn.Set("b\na\nc")
	a.scheduleText()
	waitTextAuto(t, done)
	if a.textOut.Peek() != "" {
		t.Fatalf("editing applied input should not rerun old op, got %q", a.textOut.Peek())
	}

	// 清空取消待执行任务并复位所有字段。
	a.textOp.Set("upper")
	a.textFind.Set("q")
	a.textRepl.Set("r")
	a.textIgnoreCase.Set(true)
	a.textIn.Set("pending")
	a.scheduleText()
	a.clearText()
	waitTextAuto(t, done)
	if a.textIn.Peek() != "" || a.textOut.Peek() != "" || a.textFind.Peek() != "" || a.textRepl.Peek() != "" ||
		a.textIgnoreCase.Peek() || a.textOp.Peek() != "" || a.textAutoPaused.Peek() {
		t.Fatalf("clearText leaked state: in=%q find=%q repl=%q ignore=%v op=%q", a.textIn.Peek(), a.textFind.Peek(), a.textRepl.Peek(), a.textIgnoreCase.Peek(), a.textOp.Peek())
	}
}

func TestTextOpenWithAndSampleReuseLastOp(t *testing.T) {
	oldHook := postUIHook
	done := make(chan struct{}, 2)
	postUIHook = func(fn func()) {
		fn()
		done <- struct{}{}
	}
	defer func() { postUIHook = oldHook }()

	a := newTextTestApp()
	a.textIn.Set("old")
	a.applyText("upper")
	if a.textOut.Peek() != "OLD" {
		t.Fatal("setup upper failed")
	}
	b := NewApp("ux-test")
	b.textIn.Set("old")
	b.applyText("upper")
	b.openWith("text", "fresh")
	if b.selected.Peek() != "text" || b.textIn.Peek() != "fresh" || b.textOut.Peek() != "" || b.textOp.Peek() != "" {
		t.Fatalf("openWith text state: selected=%q in=%q out=%q op=%q", b.selected.Peek(), b.textIn.Peek(), b.textOut.Peek(), b.textOp.Peek())
	}

	// 填入示例时沿用当前操作自动出结果。
	a.fillTextSample()
	waitTextAuto(t, done)
	sample := i18n.T(i18n.ZhHans, "text.sample")
	if a.textOp.Peek() != "upper" || a.textIn.Peek() != sample || a.textOut.Peek() == "" || strings.ToLower(a.textOut.Peek()) != strings.ToLower(sample) {
		t.Fatalf("sample auto rerun: op=%q inSample=%v out=%q", a.textOp.Peek(), a.textIn.Peek() == sample, a.textOut.Peek())
	}
}
