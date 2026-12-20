package ui

import (
	"strings"
	"testing"
	"time"

	mgo "github.com/egoist/mygo/ui"

	"github.com/lishuangquan1987/tol/internal/i18n"
)

func newUnitTestApp() *App {
	return &App{
		lang:           mgo.NewSignal(i18n.ZhHans),
		unitCat:        mgo.NewSignal(0),
		unitFrom:       mgo.NewSignal(0),
		unitValue:      mgo.NewSignal(""),
		unitOut:        mgo.NewSignal(""),
		unitErr:        mgo.NewSignal(""),
		unitRows:       mgo.NewSignal[*[]unitRow](nil),
		unitSource:     mgo.NewSignal(""),
		unitAutoPaused: mgo.NewSignal(false),
		historyRev:     mgo.NewSignal(0),
		suppressHis:    true,
	}
}

func waitUnitAuto(t *testing.T, done <-chan struct{}) {
	t.Helper()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("scheduled unit conversion did not execute within 2s")
	}
}

func unitRowsOf(a *App) []unitRow {
	if p := a.unitRows.Peek(); p != nil {
		return *p
	}
	return nil
}

func unitRowValue(rows []unitRow, nameKey string) string {
	for _, r := range rows {
		if r.NameKey == nameKey {
			return r.Value
		}
	}
	return ""
}

func TestUnitAutoStructuredRowsAndHistory(t *testing.T) {
	oldHook := postUIHook
	done := make(chan struct{}, 8)
	postUIHook = func(fn func()) {
		fn()
		done <- struct{}{}
	}
	defer func() { postUIHook = oldHook }()

	a := newUnitTestApp()
	a.suppressHis = false
	a.unitValue.Set("100")
	a.scheduleUnit()
	waitUnitAuto(t, done)
	rows := unitRowsOf(a)
	if len(rows) != 8 {
		t.Fatalf("length category should list 8 target units, got %d: %+v", len(rows), rows)
	}
	if unitRowValue(rows, "unit.len.km") != "0.1" || unitRowValue(rows, "unit.len.cm") != "10000" || unitRowValue(rows, "unit.len.m") != "" {
		t.Fatalf("length rows = %+v", rows)
	}
	if !strings.Contains(a.unitSource.Peek(), "100") || !strings.Contains(a.unitSource.Peek(), "=") {
		t.Fatalf("unit source header = %q", a.unitSource.Peek())
	}
	if a.unitErr.Peek() != "" || a.unitOut.Peek() == "" || len(a.history) != 0 {
		t.Fatalf("auto unit state: err=%q out=%q hist=%d", a.unitErr.Peek(), a.unitOut.Peek(), len(a.history))
	}

	// 数值变化：自动重算，不写历史。
	a.unitValue.Set("2.5")
	a.scheduleUnit()
	waitUnitAuto(t, done)
	if unitRowValue(unitRowsOf(a), "unit.len.km") != "0.0025" || len(a.history) != 0 {
		t.Fatalf("auto value rerun: rows=%+v hist=%d", unitRowsOf(a), len(a.history))
	}

	// 输入单位变化：排除源单位，目标数值重算。
	a.unitFrom.Set(1) // km
	a.scheduleUnit()
	waitUnitAuto(t, done)
	rows = unitRowsOf(a)
	if len(rows) != 8 || unitRowValue(rows, "unit.len.km") != "" || unitRowValue(rows, "unit.len.m") != "2500" || !strings.Contains(a.unitSource.Peek(), "2.5") {
		t.Fatalf("auto from-unit rerun: source=%q rows=%+v", a.unitSource.Peek(), rows)
	}

	// 类别变化：温度换算。
	a.unitCat.Set(2)
	a.unitFrom.Set(0) // Celsius
	a.unitValue.Set("100")
	a.scheduleUnit()
	waitUnitAuto(t, done)
	rows = unitRowsOf(a)
	if len(rows) != 2 || unitRowValue(rows, "unit.temp.f") != "212" || unitRowValue(rows, "unit.temp.k") != "373.15" || len(a.history) != 0 {
		t.Fatalf("auto temperature rerun: rows=%+v hist=%d", rows, len(a.history))
	}

	// 显式换算写一次历史；后续自动重算不追加历史。
	a.unitValue.Set("1")
	a.runUnit()
	if len(unitRowsOf(a)) != 2 || len(a.history) != 1 {
		t.Fatalf("explicit unit: rows=%+v hist=%d", unitRowsOf(a), len(a.history))
	}
	a.unitValue.Set("2")
	a.scheduleUnit()
	waitUnitAuto(t, done)
	if unitRowValue(unitRowsOf(a), "unit.temp.f") != "35.6" || len(a.history) != 1 {
		t.Fatalf("auto unit after explicit: rows=%+v hist=%d", unitRowsOf(a), len(a.history))
	}

	// 非法数值：错误并清旧结果；改回有效值自动恢复。
	a.unitValue.Set("abc")
	a.scheduleUnit()
	waitUnitAuto(t, done)
	if a.unitErr.Peek() == "" || unitRowsOf(a) != nil || a.unitOut.Peek() != "" || a.unitSource.Peek() != "" || len(a.history) != 1 {
		t.Fatalf("invalid unit value: err=%q rows=%v out=%q", a.unitErr.Peek(), unitRowsOf(a), a.unitOut.Peek())
	}
	a.unitValue.Set("0")
	a.scheduleUnit()
	waitUnitAuto(t, done)
	if a.unitErr.Peek() != "" || unitRowValue(unitRowsOf(a), "unit.temp.f") != "32" || len(a.history) != 1 {
		t.Fatalf("unit error recovery: err=%q rows=%+v", a.unitErr.Peek(), unitRowsOf(a))
	}
}

func TestUnitPauseClearAndOpenWith(t *testing.T) {
	oldHook := postUIHook
	done := make(chan struct{}, 5)
	postUIHook = func(fn func()) {
		fn()
		done <- struct{}{}
	}
	defer func() { postUIHook = oldHook }()

	a := newUnitTestApp()
	a.unitValue.Set(strings.Repeat("1", unitAutoMaxBytes+1))
	a.scheduleUnit()
	if !a.unitAutoPaused.Peek() || unitRowsOf(a) != nil || a.unitOut.Peek() != "" || a.unitErr.Peek() != "" || a.unitSource.Peek() != "" {
		t.Fatalf("large unit pause: paused=%v", a.unitAutoPaused.Peek())
	}
	a.unitValue.Set("100")
	a.scheduleUnit()
	waitUnitAuto(t, done)
	if a.unitAutoPaused.Peek() || unitRowValue(unitRowsOf(a), "unit.len.km") != "0.1" || a.unitErr.Peek() != "" {
		t.Fatalf("unit resume: paused=%v rows=%+v", a.unitAutoPaused.Peek(), unitRowsOf(a))
	}

	// 清空取消待执行任务，数值 / 结果 / 错误复位，但保留类别与输入单位。
	a.unitCat.Set(2)
	a.unitFrom.Set(1)
	a.unitValue.Set("pending")
	a.scheduleUnit()
	a.clearUnit()
	waitUnitAuto(t, done)
	if a.unitValue.Peek() != "" || a.unitOut.Peek() != "" || a.unitErr.Peek() != "" || unitRowsOf(a) != nil || a.unitSource.Peek() != "" || a.unitAutoPaused.Peek() {
		t.Fatalf("clearUnit leaked state: value=%q out=%q rows=%+v", a.unitValue.Peek(), a.unitOut.Peek(), unitRowsOf(a))
	}
	if a.unitCat.Peek() != 2 || a.unitFrom.Peek() != 1 {
		t.Fatalf("clearUnit should preserve category/from, got cat=%d from=%d", a.unitCat.Peek(), a.unitFrom.Peek())
	}
	a.runUnit()
	if a.unitErr.Peek() != "" || unitRowsOf(a) != nil {
		t.Fatalf("explicit convert on empty should stay quiet: err=%q rows=%v", a.unitErr.Peek(), unitRowsOf(a))
	}

	b := NewApp("ux-test")
	b.unitCat.Set(1) // weight
	b.unitFrom.Set(0)
	b.unitValue.Set("2")
	b.runUnit()
	hist := len(b.history)
	b.openWith("unit", " 3 ")
	if b.selected.Peek() != "unit" || b.unitValue.Peek() != "3" || b.unitErr.Peek() != "" {
		t.Fatalf("openWith unit state: selected=%q value=%q err=%q", b.selected.Peek(), b.unitValue.Peek(), b.unitErr.Peek())
	}
	if unitRowValue(unitRowsOf(b), "unit.wt.g") != "3000" || unitRowValue(unitRowsOf(b), "unit.wt.kg") != "" || !strings.Contains(b.unitSource.Peek(), "3") {
		t.Fatalf("openWith unit rows=%+v source=%q", unitRowsOf(b), b.unitSource.Peek())
	}
	if len(b.history) != hist {
		t.Fatalf("openWith unit should not add history: %d -> %d", hist, len(b.history))
	}
}
