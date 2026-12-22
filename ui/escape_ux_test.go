package ui

import (
	"strings"
	"testing"
	"time"

	mgo "github.com/egoist/mygo/ui"

	"github.com/lishuangquan1987/tol/internal/i18n"
	"github.com/lishuangquan1987/tol/internal/tools/escape"
)

func newEscapeTestApp() *App {
	return &App{
		lang:          mgo.NewSignal(i18n.ZhHans),
		escIn:         mgo.NewSignal(""),
		escOut:        mgo.NewSignal(""),
		escErr:        mgo.NewSignal(""),
		escURLComp:    mgo.NewSignal(false),
		escB64URL:     mgo.NewSignal(false),
		escSmart:      mgo.NewSignal(&escapeSmartState{}),
		escAutoPaused: mgo.NewSignal(false),
		escRev:        mgo.NewSignal(0),
		escMode:       mgo.NewSignal(0),
		escMore:       mgo.NewSignal("urlenc"),
		escOpAll:      mgo.NewSignal("unescape"),
		escQueryIn:    mgo.NewSignal(""),
		queryRev:      mgo.NewSignal(0),
		queryOut:      mgo.NewSignal(""),
		historyRev:    mgo.NewSignal(0),
		suppressHis:   true,
	}
}

func waitEscapeAuto(t *testing.T, done <-chan struct{}) {
	t.Helper()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("scheduled escape run did not complete within 2s")
	}
}

func escapeSmartCandidate(t *testing.T, a *App, op string) (escape.DecodeCandidate, bool) {
	t.Helper()
	st := a.escSmart.Peek()
	if st == nil {
		return escape.DecodeCandidate{}, false
	}
	for _, c := range st.Candidates {
		if c.Operation == op {
			return c, true
		}
	}
	return escape.DecodeCandidate{}, false
}

func TestEscapeSmartCandidatesOnAutoAndAdopt(t *testing.T) {
	oldHook := postUIHook
	done := make(chan struct{}, 4)
	postUIHook = func(fn func()) {
		fn()
		done <- struct{}{}
	}
	defer func() { postUIHook = oldHook }()

	a := newEscapeTestApp()
	encoded := escape.Base64Encode("Hello, TOL", false)
	a.escIn.Set(encoded)
	a.scheduleEscape()
	waitEscapeAuto(t, done)
	if a.escOut.Peek() != "" {
		t.Fatalf("smart suggestion without explicit op should not fill main result: %q", a.escOut.Peek())
	}
	if a.escSmart.Peek().Input != encoded {
		t.Fatalf("smart state input = %q, want %q", a.escSmart.Peek().Input, encoded)
	}
	cand, ok := escapeSmartCandidate(t, a, escape.DecodeBase64)
	if !ok || cand.Output != "Hello, TOL" {
		t.Fatalf("base64 candidate = %+v, ok=%v", cand, ok)
	}
	if len(a.history) != 0 {
		t.Fatalf("automatic smart detection wrote history: %d", len(a.history))
	}
	revBefore := a.escRev.Peek()

	// 采用候选：写入完整结果并更新 lastEscOp；随后编辑输入会自动重跑上次操作。
	a.runEscape(cand.Operation)
	if a.escOut.Peek() != "Hello, TOL" || a.lastEscOp != escape.DecodeBase64 {
		t.Fatalf("adopt candidate: out=%q op=%q", a.escOut.Peek(), a.lastEscOp)
	}
	if a.escRev.Peek() <= revBefore {
		t.Fatal("runEscape should bump escRev for smart-card filtering")
	}
	manualHist := len(a.history)
	a.suppressHis = false
	next := escape.Base64Encode("Second payload", false)
	a.escIn.Set(next)
	a.scheduleEscape()
	waitEscapeAuto(t, done)
	if a.escOut.Peek() != "Second payload" {
		t.Fatalf("auto rerun after input change = %q, want %q", a.escOut.Peek(), "Second payload")
	}
	if len(a.history) != manualHist {
		t.Fatalf("auto rerun wrote history: %d -> %d", manualHist, len(a.history))
	}
}

func TestEscapeOptionsAutoRerunAndSmartURLMode(t *testing.T) {
	oldHook := postUIHook
	done := make(chan struct{}, 4)
	postUIHook = func(fn func()) {
		fn()
		done <- struct{}{}
	}
	defer func() { postUIHook = oldHook }()

	a := newEscapeTestApp()
	a.escIn.Set("a+b%20c")
	a.runEscape("urldec")
	if a.escOut.Peek() != "a b c" {
		t.Fatalf("form URL decode = %q", a.escOut.Peek())
	}
	a.escURLComp.Set(true)
	a.scheduleEscape()
	waitEscapeAuto(t, done)
	if a.escOut.Peek() != "a+b c" {
		t.Fatalf("component auto rerun = %q, want a+b c", a.escOut.Peek())
	}
	cand, ok := escapeSmartCandidate(t, a, escape.DecodeURL)
	if !ok || cand.Output != "a+b c" {
		t.Fatalf("smart URL candidate with component mode = %+v ok=%v", cand, ok)
	}
}

func TestEscapeAutoPauseAndResume(t *testing.T) {
	oldHook := postUIHook
	done := make(chan struct{}, 4)
	postUIHook = func(fn func()) {
		fn()
		done <- struct{}{}
	}
	defer func() { postUIHook = oldHook }()

	a := newEscapeTestApp()
	a.escIn.Set(escape.Base64Encode("ok", false))
	a.runEscape(escape.DecodeBase64)
	a.escIn.Set(strings.Repeat("A", escapeAutoMaxBytes+1))
	a.scheduleEscape()
	if !a.escAutoPaused.Peek() || a.escOut.Peek() != "" || a.escErr.Peek() != "" {
		t.Fatalf("large escape input pause: paused=%v out=%q err=%q", a.escAutoPaused.Peek(), a.escOut.Peek(), a.escErr.Peek())
	}
	if cands := a.escSmart.Peek().Candidates; len(cands) != 0 {
		t.Fatalf("paused smart candidates should be empty: %+v", cands)
	}
	a.escIn.Set(escape.Base64Encode("resumed", false))
	a.scheduleEscape()
	waitEscapeAuto(t, done)
	if a.escAutoPaused.Peek() || a.escOut.Peek() != "resumed" {
		t.Fatalf("resume after shrinking: paused=%v out=%q", a.escAutoPaused.Peek(), a.escOut.Peek())
	}
}

func TestEscapeClearCancelsPendingAndResetsSmart(t *testing.T) {
	oldHook := postUIHook
	done := make(chan struct{}, 2)
	postUIHook = func(fn func()) {
		fn()
		done <- struct{}{}
	}
	defer func() { postUIHook = oldHook }()

	a := newEscapeTestApp()
	a.escIn.Set(escape.Base64Encode("pending", false))
	a.scheduleEscape()
	a.clearEscape()
	waitEscapeAuto(t, done)
	if a.escIn.Peek() != "" || a.escOut.Peek() != "" || a.escErr.Peek() != "" || a.lastEscOp != "" {
		t.Fatalf("clear leaked escape state: in=%q out=%q err=%q op=%q", a.escIn.Peek(), a.escOut.Peek(), a.escErr.Peek(), a.lastEscOp)
	}
	st := a.escSmart.Peek()
	if st == nil || st.Input != "" || len(st.Candidates) != 0 {
		t.Fatalf("clear did not reset smart state: %+v", st)
	}
	if a.escAutoPaused.Peek() {
		t.Fatal("clear should clear auto-paused state")
	}
}

func TestEscapeEmptyInputClearsAutoError(t *testing.T) {
	oldHook := postUIHook
	done := make(chan struct{}, 3)
	postUIHook = func(fn func()) {
		fn()
		done <- struct{}{}
	}
	defer func() { postUIHook = oldHook }()

	a := newEscapeTestApp()
	a.escIn.Set("not-base64!")
	a.runEscape("b64dec")
	if a.escErr.Peek() == "" {
		t.Fatal("expected decode error for invalid base64")
	}
	a.escIn.Set("")
	a.scheduleEscape()
	waitEscapeAuto(t, done)
	if a.escOut.Peek() != "" || a.escErr.Peek() != "" {
		t.Fatalf("empty auto run should clear stale result/error: out=%q err=%q", a.escOut.Peek(), a.escErr.Peek())
	}
	if st := a.escSmart.Peek(); st == nil || len(st.Candidates) != 0 {
		t.Fatalf("empty input left smart candidates: %+v", st)
	}
}

func TestEscapeQueryAutoParseAndRebind(t *testing.T) {
	oldHook := postUIHook
	done := make(chan struct{}, 4)
	postUIHook = func(fn func()) {
		fn()
		done <- struct{}{}
	}
	defer func() { postUIHook = oldHook }()

	a := newEscapeTestApp()
	a.lastEscOp = "b64dec"
	a.escQueryIn.Set("https://example.com/search?q=tol%20toolbox&lang=zh#top")
	a.scheduleQueryParse()
	waitEscapeAuto(t, done)
	if a.lastEscOp != "b64dec" {
		t.Fatalf("query parsing must not clear last decode operation: %q", a.lastEscOp)
	}
	if a.queryBase != "https://example.com/search#top" {
		t.Fatalf("query base = %q", a.queryBase)
	}
	if len(a.queryRows) != 2 || a.queryRows[0].key.Peek() != "q" || a.queryRows[0].val.Peek() != "tol toolbox" || a.queryRows[1].key.Peek() != "lang" {
		t.Fatalf("parsed query rows = %#v", a.queryRows)
	}
	want := "https://example.com/search?q=tol+toolbox&lang=zh#top"
	if a.queryOut.Peek() != want {
		t.Fatalf("rebuilt query = %q, want %q", a.queryOut.Peek(), want)
	}

	// 手工修改参数值仍即时拼回；再改 URL 输入时自动重建行。
	a.queryRows[0].val.Set("new value")
	a.syncQuery()
	if got := a.queryOut.Peek(); got != "https://example.com/search?q=new+value&lang=zh#top" {
		t.Fatalf("query after edit = %q", got)
	}
	a.escQueryIn.Set("https://example.org/a?x=1&x=2")
	a.scheduleQueryParse()
	waitEscapeAuto(t, done)
	if len(a.queryRows) != 2 || a.queryRows[1].val.Peek() != "2" {
		t.Fatalf("auto reparse rows = %#v", a.queryRows)
	}
	if got := a.queryOut.Peek(); got != "https://example.org/a?x=1&x=2" {
		t.Fatalf("auto rebuilt URL = %q", got)
	}
}

func TestEscapeOpenWithPrecomputesSmart(t *testing.T) {
	a := NewApp("ux-test")
	encoded := escape.Base64Encode("from home", false)
	a.openWith("escape", encoded)
	if a.selected.Peek() != "escape" {
		t.Fatalf("openWith selected = %q", a.selected.Peek())
	}
	if a.escIn.Peek() != encoded || a.lastEscOp != "" || a.escOut.Peek() != "" {
		t.Fatalf("openWith escape state: in=%q op=%q out=%q", a.escIn.Peek(), a.lastEscOp, a.escOut.Peek())
	}
	st := a.escSmart.Peek()
	if st == nil || st.Input != encoded {
		t.Fatalf("openWith smart state = %+v", st)
	}
	cand, ok := escapeSmartCandidate(t, a, escape.DecodeBase64)
	if !ok || cand.Output != "from home" {
		t.Fatalf("openWith base64 candidate = %+v ok=%v", cand, ok)
	}
}
