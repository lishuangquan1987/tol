package ui

import (
	"strings"
	"testing"
	"time"

	mgo "github.com/egoist/mygo/ui"

	"github.com/lishuangquan1987/tol/internal/i18n"
)

func newBaseTestApp() *App {
	return &App{
		lang:           mgo.NewSignal(i18n.ZhHans),
		baseIn:         mgo.NewSignal(""),
		baseFrom:       mgo.NewSignal(0),
		baseOut:        mgo.NewSignal(""),
		baseErr:        mgo.NewSignal(""),
		baseRows:       mgo.NewSignal[*[]baseRow](nil),
		baseAutoPaused: mgo.NewSignal(false),
		historyRev:     mgo.NewSignal(0),
		suppressHis:    true,
	}
}

func waitBaseAuto(t *testing.T, done <-chan struct{}) {
	t.Helper()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("scheduled base conversion did not execute within 2s")
	}
}

func baseRowsOf(a *App) []baseRow {
	if p := a.baseRows.Peek(); p != nil {
		return *p
	}
	return nil
}

func baseRowValue(rows []baseRow, nameKey string) string {
	for _, r := range rows {
		if r.NameKey == nameKey {
			return r.Value
		}
	}
	return ""
}

func TestBaseAutoRowsAnyInputBaseAndHistory(t *testing.T) {
	oldHook := postUIHook
	done := make(chan struct{}, 8)
	postUIHook = func(fn func()) {
		fn()
		done <- struct{}{}
	}
	defer func() { postUIHook = oldHook }()

	a := newBaseTestApp()
	a.suppressHis = false
	a.baseIn.Set("0xFF")
	a.scheduleBase()
	waitBaseAuto(t, done)
	rows := baseRowsOf(a)
	if len(rows) != 5 {
		t.Fatalf("expected 5 base rows, got %d: %+v", len(rows), rows)
	}
	want := map[string]string{"base.bin": "11111111", "base.oct": "377", "base.dec": "255", "base.hex": "FF", "base.b36": "73"}
	for key, value := range want {
		if got := baseRowValue(rows, key); got != value {
			t.Errorf("%s = %q, want %q", key, got, value)
		}
	}
	for _, line := range []string{"二进制 (2)：11111111", "八进制 (8)：377", "十进制 (10)：255", "十六进制 (16)：FF", "三十六进制 (36)：73"} {
		if !strings.Contains(a.baseOut.Peek(), line) {
			t.Errorf("combined base report missing %q: %q", line, a.baseOut.Peek())
		}
	}
	if a.baseErr.Peek() != "" || len(a.history) != 0 {
		t.Fatalf("auto base state: err=%q hist=%d", a.baseErr.Peek(), len(a.history))
	}

	// 任意输入进制：此前 UI 只能选 0/2/8/10/16/36，现在 3 进制也可直接选。
	a.baseFrom.Set(3)
	a.baseIn.Set("2101")
	a.scheduleBase()
	waitBaseAuto(t, done)
	rows = baseRowsOf(a)
	if baseRowValue(rows, "base.dec") != "64" || baseRowValue(rows, "base.bin") != "1000000" || baseRowValue(rows, "base.oct") != "100" || baseRowValue(rows, "base.hex") != "40" || baseRowValue(rows, "base.b36") != "1S" {
		t.Fatalf("base 3 rows = %+v", rows)
	}
	if len(a.history) != 0 {
		t.Fatalf("auto arbitrary-base conversion wrote history: %d", len(a.history))
	}

	// 36 进制输入与负数
	a.baseFrom.Set(36)
	a.baseIn.Set("-ZZ")
	a.scheduleBase()
	waitBaseAuto(t, done)
	if baseRowValue(baseRowsOf(a), "base.dec") != "-1295" {
		t.Fatalf("base 36 negative rows = %+v", baseRowsOf(a))
	}

	// 非法数字：错误并清旧结果；改回有效数字自动恢复。
	a.baseFrom.Set(16)
	a.baseIn.Set("G")
	a.scheduleBase()
	waitBaseAuto(t, done)
	if a.baseErr.Peek() == "" || baseRowsOf(a) != nil || a.baseOut.Peek() != "" || len(a.history) != 0 {
		t.Fatalf("invalid base input: err=%q rows=%v out=%q", a.baseErr.Peek(), baseRowsOf(a), a.baseOut.Peek())
	}
	a.baseIn.Set("ff")
	a.scheduleBase()
	waitBaseAuto(t, done)
	if a.baseErr.Peek() != "" || baseRowValue(baseRowsOf(a), "base.dec") != "255" {
		t.Fatalf("base error recovery: err=%q rows=%+v", a.baseErr.Peek(), baseRowsOf(a))
	}

	// 显式转换写一次历史；后续自动转换不追加。
	a.baseFrom.Set(0)
	a.baseIn.Set("0x2A")
	a.runBase()
	if baseRowValue(baseRowsOf(a), "base.dec") != "42" || len(a.history) != 1 {
		t.Fatalf("explicit base: rows=%+v hist=%d", baseRowsOf(a), len(a.history))
	}
	a.baseIn.Set("0b101")
	a.scheduleBase()
	waitBaseAuto(t, done)
	if baseRowValue(baseRowsOf(a), "base.bin") != "101" || baseRowValue(baseRowsOf(a), "base.dec") != "5" || len(a.history) != 1 {
		t.Fatalf("auto base after explicit: rows=%+v hist=%d", baseRowsOf(a), len(a.history))
	}
}

func TestBasePauseClearAndOpenWith(t *testing.T) {
	oldHook := postUIHook
	done := make(chan struct{}, 5)
	postUIHook = func(fn func()) {
		fn()
		done <- struct{}{}
	}
	defer func() { postUIHook = oldHook }()

	a := newBaseTestApp()
	a.baseIn.Set(strings.Repeat("1", baseAutoMaxBytes+1))
	a.scheduleBase()
	if !a.baseAutoPaused.Peek() || baseRowsOf(a) != nil || a.baseOut.Peek() != "" || a.baseErr.Peek() != "" {
		t.Fatalf("large base pause: paused=%v", a.baseAutoPaused.Peek())
	}
	a.baseIn.Set("0xFF")
	a.scheduleBase()
	waitBaseAuto(t, done)
	if a.baseAutoPaused.Peek() || baseRowValue(baseRowsOf(a), "base.dec") != "255" || a.baseErr.Peek() != "" {
		t.Fatalf("base resume: paused=%v rows=%+v", a.baseAutoPaused.Peek(), baseRowsOf(a))
	}

	// 清空取消待执行任务并复位数字 / 结果 / 错误 / 暂停，但保留输入进制。
	a.baseFrom.Set(16)
	a.baseIn.Set("pending")
	a.scheduleBase()
	a.clearBase()
	waitBaseAuto(t, done)
	if a.baseIn.Peek() != "" || a.baseOut.Peek() != "" || a.baseErr.Peek() != "" || baseRowsOf(a) != nil || a.baseAutoPaused.Peek() {
		t.Fatalf("clearBase leaked state: in=%q out=%q rows=%+v", a.baseIn.Peek(), a.baseOut.Peek(), baseRowsOf(a))
	}
	if a.baseFrom.Peek() != 16 {
		t.Fatalf("clearBase should preserve baseFrom, got %d", a.baseFrom.Peek())
	}
	a.runBase()
	if a.baseErr.Peek() != "" || baseRowsOf(a) != nil {
		t.Fatalf("explicit convert on empty should stay quiet: err=%q rows=%v", a.baseErr.Peek(), baseRowsOf(a))
	}

	b := NewApp("ux-test")
	b.baseFrom.Set(16)
	b.baseIn.Set("10")
	b.runBase()
	hist := len(b.history)
	b.openWith("base", "  0xFF  ")
	if b.selected.Peek() != "base" || b.baseFrom.Peek() != 0 || b.baseIn.Peek() != "0xFF" || b.baseErr.Peek() != "" {
		t.Fatalf("openWith base state: selected=%q from=%d in=%q err=%q", b.selected.Peek(), b.baseFrom.Peek(), b.baseIn.Peek(), b.baseErr.Peek())
	}
	if baseRowValue(baseRowsOf(b), "base.dec") != "255" || baseRowValue(baseRowsOf(b), "base.bin") != "11111111" {
		t.Fatalf("openWith base rows=%+v", baseRowsOf(b))
	}
	if len(b.history) != hist {
		t.Fatalf("openWith base should not add history: %d -> %d", hist, len(b.history))
	}
}
