package ui

import (
	"strings"
	"testing"
	"time"

	mgo "github.com/egoist/mygo/ui"

	"github.com/lishuangquan1987/tol/internal/i18n"
)

func newConvertTestApp() *App {
	return &App{
		lang:           mgo.NewSignal(i18n.ZhHans),
		convIn:         mgo.NewSignal(""),
		convOut:        mgo.NewSignal(""),
		convErr:        mgo.NewSignal(""),
		convOp:         mgo.NewSignal(""),
		convMode:       mgo.NewSignal(0),
		convMore:       mgo.NewSignal(convertMoreOps[0]),
		convOpAll:      mgo.NewSignal(convertPrimary[0]),
		convAutoPaused: mgo.NewSignal(false),
		historyRev:     mgo.NewSignal(0),
		suppressHis:    true,
	}
}

func waitConvertAuto(t *testing.T, done <-chan struct{}) {
	t.Helper()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("scheduled conversion did not execute within 2s")
	}
}

func TestConvertAutoDefaultsJSONAndRemembersDirection(t *testing.T) {
	oldHook := postUIHook
	done := make(chan struct{}, 6)
	postUIHook = func(fn func()) {
		fn()
		done <- struct{}{}
	}
	defer func() { postUIHook = oldHook }()

	a := newConvertTestApp()
	a.convIn.Set(`{"a":1,"b":[2,3]}`)
	a.scheduleConvert()
	waitConvertAuto(t, done)
	if a.lastConvOp != "to_yaml" || a.convOp.Peek() != "to_yaml" || a.convErr.Peek() != "" {
		t.Fatalf("default conversion state: last=%q op=%q err=%q", a.lastConvOp, a.convOp.Peek(), a.convErr.Peek())
	}
	if !strings.Contains(a.convOut.Peek(), "a: 1") || !strings.Contains(a.convOut.Peek(), "b:") {
		t.Fatalf("default YAML output = %q", a.convOut.Peek())
	}
	if len(a.history) != 0 {
		t.Fatalf("auto default conversion wrote history: %d", len(a.history))
	}

	a.convIn.Set(`{"a":9}`)
	a.scheduleConvert()
	waitConvertAuto(t, done)
	if !strings.Contains(a.convOut.Peek(), "a: 9") || a.convErr.Peek() != "" {
		t.Fatalf("auto rerun on new JSON = %q err=%q", a.convOut.Peek(), a.convErr.Peek())
	}
	if len(a.history) != 0 {
		t.Fatalf("auto rerun wrote history: %d", len(a.history))
	}

	// 显式切换方向后记住 YAML → JSON，输入变化自动重算。
	a.suppressHis = false
	a.convIn.Set("a: 2\nb: 3")
	a.runConvert("from_yaml")
	hist := len(a.history)
	if a.convErr.Peek() != "" || a.convOp.Peek() != "from_yaml" || !strings.Contains(a.convOut.Peek(), `"a"`) {
		t.Fatalf("explicit from_yaml: err=%q op=%q out=%q", a.convErr.Peek(), a.convOp.Peek(), a.convOut.Peek())
	}
	a.convIn.Set("a: 7\nb: 8")
	a.scheduleConvert()
	waitConvertAuto(t, done)
	if a.convErr.Peek() != "" || !strings.Contains(a.convOut.Peek(), "7") || a.convOp.Peek() != "from_yaml" {
		t.Fatalf("auto rerun from_yaml: err=%q out=%q", a.convErr.Peek(), a.convOut.Peek())
	}
	if len(a.history) != hist {
		t.Fatalf("automatic direction rerun wrote history: %d -> %d", hist, len(a.history))
	}
}

func TestConvertNoDefaultForNonJSONWithoutDirection(t *testing.T) {
	oldHook := postUIHook
	done := make(chan struct{}, 2)
	postUIHook = func(fn func()) {
		fn()
		done <- struct{}{}
	}
	defer func() { postUIHook = oldHook }()

	a := newConvertTestApp()
	a.convIn.Set("name: tol\nitems:\n  - a\n")
	a.scheduleConvert()
	waitConvertAuto(t, done)
	if a.convOut.Peek() != "" || a.convErr.Peek() != "" || a.lastConvOp != "" || a.convOp.Peek() != "" {
		t.Fatalf("non-JSON without chosen direction should stay quiet: out=%q err=%q last=%q", a.convOut.Peek(), a.convErr.Peek(), a.lastConvOp)
	}
}

func TestConvertAutoPauseClearAndEmpty(t *testing.T) {
	oldHook := postUIHook
	done := make(chan struct{}, 4)
	postUIHook = func(fn func()) {
		fn()
		done <- struct{}{}
	}
	defer func() { postUIHook = oldHook }()

	a := newConvertTestApp()
	a.convOut.Set("stale")
	a.convIn.Set(strings.Repeat(" ", convertAutoMaxBytes+1))
	a.scheduleConvert()
	if !a.convAutoPaused.Peek() || a.convOut.Peek() != "" || a.convErr.Peek() != "" {
		t.Fatalf("large input pause: paused=%v out=%q", a.convAutoPaused.Peek(), a.convOut.Peek())
	}
	a.convIn.Set(`{"ok":true}`)
	a.scheduleConvert()
	waitConvertAuto(t, done)
	if a.convAutoPaused.Peek() || a.convOut.Peek() == "" {
		t.Fatalf("resume after shrinking: paused=%v out=%q", a.convAutoPaused.Peek(), a.convOut.Peek())
	}

	a.convIn.Set(`{"pending":true}`)
	a.scheduleConvert()
	a.clearConvert()
	waitConvertAuto(t, done)
	if a.convIn.Peek() != "" || a.convOut.Peek() != "" || a.convErr.Peek() != "" || a.lastConvOp != "" || a.convOp.Peek() != "" || a.convAutoPaused.Peek() {
		t.Fatalf("clearConvert leaked state: in=%q out=%q last=%q op=%q", a.convIn.Peek(), a.convOut.Peek(), a.lastConvOp, a.convOp.Peek())
	}

	a.runConvert("to_yaml")
	if a.convOut.Peek() != "" || a.convErr.Peek() != "" {
		t.Fatalf("explicit convert on empty should stay quiet: out=%q err=%q", a.convOut.Peek(), a.convErr.Peek())
	}
}

func TestConvertApplyResultAndOpenWith(t *testing.T) {
	oldHook := postUIHook
	done := make(chan struct{}, 2)
	postUIHook = func(fn func()) {
		fn()
		done <- struct{}{}
	}
	defer func() { postUIHook = oldHook }()

	a := newConvertTestApp()
	a.convIn.Set(`{"a":1,"list":[2,3]}`)
	a.runConvert("to_yaml")
	yamlOut := a.convOut.Peek()
	if yamlOut == "" {
		t.Fatal("expected YAML output before apply")
	}
	a.applyConvertResult()
	if a.convIn.Peek() != yamlOut || a.convOut.Peek() != "" || a.convErr.Peek() != "" || a.lastConvOp != "" || a.convOp.Peek() != "" {
		t.Fatalf("apply result state: in=%q out=%q last=%q op=%q", a.convIn.Peek(), a.convOut.Peek(), a.lastConvOp, a.convOp.Peek())
	}
	a.runConvert("from_yaml")
	if a.convErr.Peek() != "" || !strings.Contains(a.convOut.Peek(), `"a"`) || !strings.Contains(a.convOut.Peek(), "3") {
		t.Fatalf("reverse convert after apply: err=%q out=%q", a.convErr.Peek(), a.convOut.Peek())
	}

	b := NewApp("ux-test")
	b.openWith("convert", `{"from":"home"}`)
	if b.selected.Peek() != "convert" || b.lastConvOp != "to_yaml" || b.convOp.Peek() != "to_yaml" {
		t.Fatalf("openWith convert state: selected=%q last=%q op=%q", b.selected.Peek(), b.lastConvOp, b.convOp.Peek())
	}
	if !strings.Contains(b.convOut.Peek(), "from: home") || b.convErr.Peek() != "" {
		t.Fatalf("openWith convert output = %q err=%q", b.convOut.Peek(), b.convErr.Peek())
	}
}
