package ui

import (
	"strings"
	"testing"
	"time"

	mgo "github.com/egoist/mygo/ui"

	"github.com/lishuangquan1987/tol/internal/i18n"
	"github.com/lishuangquan1987/tol/internal/tools/diffx"
)

func newDiffTestApp() *App {
	return &App{
		lang:            mgo.NewSignal(i18n.ZhHans),
		diffA:           mgo.NewSignal(""),
		diffB:           mgo.NewSignal(""),
		diffOut:         mgo.NewSignal(""),
		diffUni:         mgo.NewSignal(""),
		diffSum:         mgo.NewSignal(""),
		diffWord:        mgo.NewSignal(""),
		diffIgnoreSpace: mgo.NewSignal(false),
		diffIgnoreCase:  mgo.NewSignal(false),
		diffView:        mgo.NewSignal(&diffViewState{}),
		diffAutoPaused:  mgo.NewSignal(false),
		diffNote:        mgo.NewSignal(""),
		suppressHis:     true,
	}
}

func waitDiffAuto(t *testing.T, done <-chan struct{}) {
	t.Helper()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("scheduled diff did not execute within 2s")
	}
}

func TestDiffAutoRunAndSideView(t *testing.T) {
	oldHook := postUIHook
	done := make(chan struct{}, 4)
	postUIHook = func(fn func()) {
		fn()
		done <- struct{}{}
	}
	defer func() { postUIHook = oldHook }()

	a := newDiffTestApp()
	a.diffA.Set("alpha\nbeta\ngamma")
	a.diffB.Set("alpha\nBETA\ngamma\ndelta")
	a.scheduleDiff()
	waitDiffAuto(t, done)
	if a.diffSum.Peek() == "" || a.diffOut.Peek() == "" || a.diffUni.Peek() == "" {
		t.Fatalf("auto diff outputs missing: sum=%q out=%q uni=%q", a.diffSum.Peek(), a.diffOut.Peek(), a.diffUni.Peek())
	}
	st := a.diffView.Peek()
	if st == nil || st.Omitted || len(st.Rows) != 4 {
		t.Fatalf("auto side view = %+v", st)
	}
	var paired bool
	for _, row := range st.Rows {
		if row.Left.Present && row.Right.Present && row.Left.Kind == diffx.Del && row.Right.Kind == diffx.Add {
			paired = len(row.Left.Parts) > 0 && len(row.Right.Parts) > 0
		}
	}
	if !paired {
		t.Fatalf("changed row missing inline parts: %+v", st.Rows)
	}
	if len(a.history) != 0 {
		t.Fatal("automatic diff should not write history")
	}
	if a.diffWord.Peek() != "" {
		t.Fatalf("normal visual diff should not compute duplicate marked word text: %q", a.diffWord.Peek())
	}
}

func TestDiffOptionsRefreshAutomatically(t *testing.T) {
	oldHook := postUIHook
	done := make(chan struct{}, 4)
	postUIHook = func(fn func()) {
		fn()
		done <- struct{}{}
	}
	defer func() { postUIHook = oldHook }()

	a := newDiffTestApp()
	a.diffA.Set("Hello\nWorld")
	a.diffB.Set("hello\nworld")
	a.runDiff()
	first := a.diffView.Peek()
	if first == nil {
		t.Fatal("missing initial diff view")
	}
	changed := false
	for _, row := range first.Rows {
		if row.Left.Kind != diffx.Equal {
			changed = true
		}
	}
	if !changed {
		t.Fatal("case-sensitive diff should report changed lines")
	}

	a.diffIgnoreCase.Set(true)
	a.scheduleDiff()
	waitDiffAuto(t, done)
	after := a.diffView.Peek()
	if after == nil || len(after.Rows) != 2 {
		t.Fatalf("ignore-case view = %+v", after)
	}
	for _, row := range after.Rows {
		if row.Left.Kind != diffx.Equal || row.Right.Kind != diffx.Equal {
			t.Fatalf("ignore-case should treat rows as equal: %+v", row)
		}
	}
	if len(a.history) != 0 {
		t.Fatalf("automatic option refresh wrote history: %d", len(a.history))
	}
}

func TestDiffSwapAndClearCancelPending(t *testing.T) {
	oldHook := postUIHook
	done := make(chan struct{}, 4)
	postUIHook = func(fn func()) {
		fn()
		done <- struct{}{}
	}
	defer func() { postUIHook = oldHook }()

	a := newDiffTestApp()
	a.diffA.Set("old\nsame")
	a.diffB.Set("new\nsame")
	a.runDiff()
	a.swapDiff()
	if a.diffA.Peek() != "new\nsame" || a.diffB.Peek() != "old\nsame" {
		t.Fatalf("swap inputs = %q / %q", a.diffA.Peek(), a.diffB.Peek())
	}
	st := a.diffView.Peek()
	if st == nil || len(st.Rows) < 1 {
		t.Fatalf("swap view = %+v", st)
	}
	var leftDel, rightAdd bool
	for _, row := range st.Rows {
		if row.Left.Present && row.Left.Text == "new" && row.Left.Kind == diffx.Del {
			leftDel = true
		}
		if row.Right.Present && row.Right.Text == "old" && row.Right.Kind == diffx.Add {
			rightAdd = true
		}
	}
	if !leftDel || !rightAdd {
		t.Fatalf("swapped diff view should show new as removed and old as added: %+v", st.Rows)
	}

	a.diffA.Set("pending")
	a.scheduleDiff()
	a.clearDiff()
	waitDiffAuto(t, done)
	if a.diffA.Peek() != "" || a.diffB.Peek() != "" || a.diffSum.Peek() != "" || a.diffOut.Peek() != "" || a.diffUni.Peek() != "" {
		t.Fatalf("clear leaked diff state: A=%q B=%q sum=%q", a.diffA.Peek(), a.diffB.Peek(), a.diffSum.Peek())
	}
	if st := a.diffView.Peek(); st == nil || len(st.Rows) != 0 || st.Omitted {
		t.Fatalf("clear did not reset view: %+v", st)
	}
}

func TestDiffAutoPauseLargeAndResume(t *testing.T) {
	oldHook := postUIHook
	done := make(chan struct{}, 2)
	postUIHook = func(fn func()) {
		fn()
		done <- struct{}{}
	}
	defer func() { postUIHook = oldHook }()

	a := newDiffTestApp()
	a.diffA.Set(strings.Repeat("a", diffAutoMaxBytes+1))
	a.diffB.Set("b")
	a.scheduleDiff()
	if !a.diffAutoPaused.Peek() || a.diffSum.Peek() != "" || a.diffOut.Peek() != "" {
		t.Fatalf("large diff pause: paused=%v sum=%q", a.diffAutoPaused.Peek(), a.diffSum.Peek())
	}
	if st := a.diffView.Peek(); st == nil || len(st.Rows) != 0 || st.Omitted {
		t.Fatalf("large diff left stale view: %+v", st)
	}
	a.diffA.Set("a")
	a.diffB.Set("b")
	a.scheduleDiff()
	waitDiffAuto(t, done)
	if a.diffAutoPaused.Peek() || a.diffSum.Peek() == "" {
		t.Fatalf("resume after shrinking: paused=%v sum=%q", a.diffAutoPaused.Peek(), a.diffSum.Peek())
	}
}

func TestDiffVisualOmittedForManyRows(t *testing.T) {
	a := newDiffTestApp()
	a.diffA.Set(strings.Repeat("line\n", diffVisualMaxRows+1))
	a.diffB.Set(strings.Repeat("line\n", diffVisualMaxRows+1) + "tail\n")
	a.runDiff()
	st := a.diffView.Peek()
	if st == nil || !st.Omitted || len(st.Rows) != 0 {
		t.Fatalf("many rows should omit colored view: omitted=%v rows=%d", st != nil && st.Omitted, len(st.Rows))
	}
	if a.diffOut.Peek() == "" {
		t.Fatal("plain line result should remain available when visual preview is omitted")
	}
	if a.diffWord.Peek() == "" {
		t.Fatal("omitted visual preview should provide copyable marked word text as fallback")
	}
}

func TestDiffEmptyInputsClearResult(t *testing.T) {
	a := newDiffTestApp()
	a.diffA.Set("a")
	a.diffB.Set("b")
	a.runDiff()
	if a.diffSum.Peek() == "" {
		t.Fatal("expected a result before clearing")
	}
	a.diffA.Set("")
	a.diffB.Set("")
	a.scheduleDiff()
	if a.diffSum.Peek() != "" || a.diffOut.Peek() != "" || a.diffWord.Peek() != "" {
		t.Fatalf("empty diff should clear results: sum=%q", a.diffSum.Peek())
	}
	if st := a.diffView.Peek(); st == nil || len(st.Rows) != 0 || st.Omitted {
		t.Fatalf("empty diff should reset view: %+v", st)
	}
}
