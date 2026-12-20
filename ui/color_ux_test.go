package ui

import (
	"strings"
	"testing"
	"time"

	mgo "github.com/egoist/mygo/ui"

	"github.com/lishuangquan1987/tol/internal/i18n"
	"github.com/lishuangquan1987/tol/internal/tools/colorx"
)

func newColorTestApp() *App {
	return &App{
		lang:            mgo.NewSignal(i18n.ZhHans),
		colorIn:         mgo.NewSignal(""),
		colorOut:        mgo.NewSignal(""),
		colorErr:        mgo.NewSignal(""),
		colorRows:       mgo.NewSignal[*[]colorRow](nil),
		colorContrasts:  mgo.NewSignal[*[]colorContrastRow](nil),
		colorAutoPaused: mgo.NewSignal(false),
		historyRev:      mgo.NewSignal(0),
		suppressHis:     true,
	}
}

func waitColorAuto(t *testing.T, done <-chan struct{}) {
	t.Helper()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("scheduled color conversion did not execute within 2s")
	}
}

func colorRowsOf(a *App) []colorRow {
	if p := a.colorRows.Peek(); p != nil {
		return *p
	}
	return nil
}

func colorRowValue(rows []colorRow, nameKey string) string {
	for _, r := range rows {
		if r.NameKey == nameKey {
			return r.Value
		}
	}
	return ""
}

func colorContrastsOf(a *App) []colorContrastRow {
	if p := a.colorContrasts.Peek(); p != nil {
		return *p
	}
	return nil
}

func TestColorAutoRowsCMYKContrastAndHistory(t *testing.T) {
	oldHook := postUIHook
	done := make(chan struct{}, 8)
	postUIHook = func(fn func()) {
		fn()
		done <- struct{}{}
	}
	defer func() { postUIHook = oldHook }()

	a := newColorTestApp()
	a.suppressHis = false
	a.colorIn.Set("#2563eb")
	a.scheduleColor()
	waitColorAuto(t, done)
	rows := colorRowsOf(a)
	if len(rows) != 5 {
		t.Fatalf("expected 5 color rows, got %d: %+v", len(rows), rows)
	}
	want := map[string]string{
		"color.hex":  "#2563EB",
		"color.rgb":  "rgb(37, 99, 235)",
		"color.hsl":  "hsl(221, 83%, 53%)",
		"color.hsv":  "hsv(221, 84%, 92%)",
		"color.cmyk": "cmyk(84%, 58%, 0%, 8%)",
	}
	for key, value := range want {
		if got := colorRowValue(rows, key); got != value {
			t.Errorf("%s = %q, want %q", key, got, value)
		}
	}
	for _, line := range []string{"HEX: #2563EB", "RGB: rgb(37, 99, 235)", "HSL: hsl(221, 83%, 53%)", "HSV: hsv(221, 84%, 92%)", "CMYK: cmyk(84%, 58%, 0%, 8%)"} {
		if !strings.Contains(a.colorOut.Peek(), line) {
			t.Errorf("combined color report missing %q: %q", line, a.colorOut.Peek())
		}
	}
	contrasts := colorContrastsOf(a)
	if len(contrasts) != 2 {
		t.Fatalf("expected 2 contrast rows, got %d: %+v", len(contrasts), contrasts)
	}
	if contrasts[0].NameKey != "color.contrast_white" || contrasts[0].Ratio != "5.17 : 1" || contrasts[0].Level != colorx.ContrastAA {
		t.Errorf("white contrast = %+v", contrasts[0])
	}
	if contrasts[1].NameKey != "color.contrast_black" || contrasts[1].Ratio != "4.06 : 1" || contrasts[1].Level != colorx.ContrastAALarge {
		t.Errorf("black contrast = %+v", contrasts[1])
	}
	if a.colorErr.Peek() != "" || len(a.history) != 0 {
		t.Fatalf("auto color state: err=%q hist=%d", a.colorErr.Peek(), len(a.history))
	}

	// 新增输入格式：hsv() 与 cmyk() 均可解析并自动重算，不写历史。
	a.colorIn.Set("hsv(0, 100%, 100%)")
	a.scheduleColor()
	waitColorAuto(t, done)
	if colorRowValue(colorRowsOf(a), "color.hex") != "#FF0000" || len(a.history) != 0 {
		t.Fatalf("hsv input rows=%+v hist=%d", colorRowsOf(a), len(a.history))
	}
	contrasts = colorContrastsOf(a)
	if contrasts[0].Ratio != "4.00 : 1" || contrasts[0].Level != colorx.ContrastAALarge || contrasts[1].Ratio != "5.25 : 1" || contrasts[1].Level != colorx.ContrastAA {
		t.Fatalf("red contrast rows = %+v", contrasts)
	}
	a.colorIn.Set("cmyk(0%, 100%, 100%, 0%)")
	a.scheduleColor()
	waitColorAuto(t, done)
	if colorRowValue(colorRowsOf(a), "color.hex") != "#FF0000" || colorRowValue(colorRowsOf(a), "color.cmyk") != "cmyk(0%, 100%, 100%, 0%)" || len(a.history) != 0 {
		t.Fatalf("cmyk input rows=%+v hist=%d", colorRowsOf(a), len(a.history))
	}

	// 显式转换写一次历史；后续自动转换不追加。
	a.colorIn.Set("#000000")
	a.runColor(true)
	if colorRowValue(colorRowsOf(a), "color.hex") != "#000000" || len(a.history) != 1 {
		t.Fatalf("explicit color: rows=%+v hist=%d", colorRowsOf(a), len(a.history))
	}
	contrasts = colorContrastsOf(a)
	if contrasts[0].Ratio != "21.00 : 1" || contrasts[0].Level != colorx.ContrastAAA || contrasts[1].Ratio != "1.00 : 1" || contrasts[1].Level != colorx.ContrastFail {
		t.Fatalf("black contrast rows = %+v", contrasts)
	}
	a.colorIn.Set("#FFFFFF")
	a.scheduleColor()
	waitColorAuto(t, done)
	contrasts = colorContrastsOf(a)
	if colorRowValue(colorRowsOf(a), "color.hex") != "#FFFFFF" || contrasts[0].Level != colorx.ContrastFail || contrasts[1].Level != colorx.ContrastAAA || len(a.history) != 1 {
		t.Fatalf("auto color after explicit: rows=%+v contrasts=%+v hist=%d", colorRowsOf(a), contrasts, len(a.history))
	}

	// 非法颜色：错误并清旧行 / 对比度 / 报告；改回有效颜色自动恢复。
	a.colorIn.Set("not-a-color")
	a.scheduleColor()
	waitColorAuto(t, done)
	if a.colorErr.Peek() == "" || colorRowsOf(a) != nil || colorContrastsOf(a) != nil || a.colorOut.Peek() != "" || len(a.history) != 1 {
		t.Fatalf("invalid color: err=%q rows=%v contrasts=%v out=%q", a.colorErr.Peek(), colorRowsOf(a), colorContrastsOf(a), a.colorOut.Peek())
	}
	a.colorIn.Set("#777")
	a.scheduleColor()
	waitColorAuto(t, done)
	contrasts = colorContrastsOf(a)
	if a.colorErr.Peek() != "" || colorRowValue(colorRowsOf(a), "color.hex") != "#777777" || len(contrasts) != 2 {
		t.Fatalf("color error recovery: err=%q rows=%+v contrasts=%+v", a.colorErr.Peek(), colorRowsOf(a), contrasts)
	}
	if contrasts[0].Level != colorx.ContrastAALarge || contrasts[1].Level != colorx.ContrastAA {
		t.Errorf("#777 contrast levels = %+v", contrasts)
	}
}

func TestColorPauseClearAndOpenWith(t *testing.T) {
	oldHook := postUIHook
	done := make(chan struct{}, 5)
	postUIHook = func(fn func()) {
		fn()
		done <- struct{}{}
	}
	defer func() { postUIHook = oldHook }()

	a := newColorTestApp()
	a.colorIn.Set(strings.Repeat("f", colorAutoMaxBytes+1))
	a.scheduleColor()
	if !a.colorAutoPaused.Peek() || colorRowsOf(a) != nil || colorContrastsOf(a) != nil || a.colorOut.Peek() != "" || a.colorErr.Peek() != "" {
		t.Fatalf("large color pause: paused=%v", a.colorAutoPaused.Peek())
	}
	a.colorIn.Set("#2563eb")
	a.scheduleColor()
	waitColorAuto(t, done)
	if a.colorAutoPaused.Peek() || colorRowValue(colorRowsOf(a), "color.hex") != "#2563EB" || len(colorContrastsOf(a)) != 2 || a.colorErr.Peek() != "" {
		t.Fatalf("color resume: paused=%v rows=%+v", a.colorAutoPaused.Peek(), colorRowsOf(a))
	}

	a.colorIn.Set("#123456")
	a.scheduleColor()
	a.clearColor()
	waitColorAuto(t, done)
	if a.colorIn.Peek() != "" || a.colorOut.Peek() != "" || a.colorErr.Peek() != "" || colorRowsOf(a) != nil || colorContrastsOf(a) != nil || a.colorAutoPaused.Peek() {
		t.Fatalf("clearColor leaked state: in=%q out=%q rows=%+v", a.colorIn.Peek(), a.colorOut.Peek(), colorRowsOf(a))
	}
	a.runColor(false)
	if a.colorErr.Peek() != "" || colorRowsOf(a) != nil || colorContrastsOf(a) != nil {
		t.Fatalf("explicit convert on empty should stay quiet: err=%q rows=%v", a.colorErr.Peek(), colorRowsOf(a))
	}

	b := NewApp("ux-test")
	b.colorIn.Set("#000000")
	b.runColor(true)
	hist := len(b.history)
	b.openWith("color", "  #fff  ")
	if b.selected.Peek() != "color" || b.colorIn.Peek() != "#fff" || b.colorErr.Peek() != "" {
		t.Fatalf("openWith color state: selected=%q in=%q err=%q", b.selected.Peek(), b.colorIn.Peek(), b.colorErr.Peek())
	}
	if colorRowValue(colorRowsOf(b), "color.hex") != "#FFFFFF" || colorRowValue(colorRowsOf(b), "color.cmyk") != "cmyk(0%, 0%, 0%, 0%)" || len(colorContrastsOf(b)) != 2 {
		t.Fatalf("openWith color rows=%+v contrasts=%+v", colorRowsOf(b), colorContrastsOf(b))
	}
	if len(b.history) != hist {
		t.Fatalf("openWith color should not add history: %d -> %d", hist, len(b.history))
	}
	// 随机颜色：写入输入、产出五行与对比度、记录一次历史。
	b.randomColor()
	rows := colorRowsOf(b)
	if len(rows) != 5 || !strings.HasPrefix(colorRowValue(rows, "color.hex"), "#") || len(colorRowValue(rows, "color.hex")) != 7 || colorRowValue(rows, "color.cmyk") == "" || len(colorContrastsOf(b)) != 2 {
		t.Fatalf("randomColor rows=%+v", rows)
	}
	if len(b.history) != hist+1 {
		t.Fatalf("randomColor history: %d -> %d", hist, len(b.history))
	}
}
