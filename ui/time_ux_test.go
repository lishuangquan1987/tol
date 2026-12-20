package ui

import (
	"fmt"
	"strings"
	"testing"
	"time"

	mgo "github.com/egoist/mygo/ui"

	"github.com/lishuangquan1987/tol/internal/i18n"
	"github.com/lishuangquan1987/tol/internal/tools/timex"
)

func newTimeTestApp() *App {
	return &App{
		lang:           mgo.NewSignal(i18n.ZhHans),
		timeIn:         mgo.NewSignal(""),
		timeOut:        mgo.NewSignal(""),
		timeZone:       mgo.NewSignal(0),
		timeZoneOut:    mgo.NewSignal(""),
		timeZonesOn:    mgo.NewSignal(false),
		snowIn:         mgo.NewSignal(""),
		snowOut:        mgo.NewSignal(""),
		cronIn:         mgo.NewSignal(""),
		cronOut:        mgo.NewSignal(""),
		cronErr:        mgo.NewSignal(""),
		dateA:          mgo.NewSignal(""),
		dateB:          mgo.NewSignal(""),
		dateOffset:     mgo.NewSignal(""),
		dateOut:        mgo.NewSignal(""),
		dateErr:        mgo.NewSignal(""),
		timeAutoPaused: mgo.NewSignal(false),
		suppressHis:    true,
	}
}

func waitTimeAuto(t *testing.T, done <-chan struct{}) {
	t.Helper()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("scheduled time run did not execute within 2s")
	}
}

func TestTimeQuickFieldsCopyEveryFormat(t *testing.T) {
	tm := time.Unix(1704164645, 600000000).UTC()
	fields := timeQuickFields(tm)
	if len(fields) != 7 {
		t.Fatalf("fields=%d, want 7", len(fields))
	}
	want := map[string]string{
		"time.quick_seconds":      "1704164645",
		"time.quick_milliseconds": "1704164645600",
		"time.quick_microseconds": "1704164645600000",
		"time.quick_nanoseconds":  "1704164645600000000",
		"time.quick_utc":          "2024-01-02 03:04:05 UTC",
		"time.quick_iso":          "2024-01-02T03:04:05.6Z",
	}
	for _, f := range fields {
		if w, ok := want[f.LabelKey]; ok && f.Value != w {
			t.Errorf("%s = %q, want %q", f.LabelKey, f.Value, w)
		}
	}
	if got := fields[5]; got.LabelKey != "time.quick_local" || !strings.HasSuffix(got.Value, tm.In(time.Local).Format("MST")) {
		t.Errorf("local field = %+v", got)
	}
	if got := timeUnixNanoString(time.Date(2500, 1, 1, 0, 0, 0, 0, time.UTC)); got != "16725225600000000000" {
		t.Fatalf("out-of-range year 2500 UnixNano = %s", got)
	}
	if got := timeUnixNanoString(time.Unix(-2, 500000000)); got != "-1500000000" {
		t.Fatalf("negative UnixNano = %s, want -1500000000", got)
	}
}

func TestTimeFirstValidInputSkipsBlankAndInvalidLines(t *testing.T) {
	raw, tm, unit, ok := timeFirstValidInput("\n bad\n\n1700028800\nnot a time\n")
	if !ok || raw != "1700028800" || unit != timex.UnitSecond || tm.Unix() != 1700028800 {
		t.Fatalf("first valid input = %q %v %q %v", raw, tm, unit, ok)
	}
	if _, _, _, ok := timeFirstValidInput("\nnot a time\n\n"); ok {
		t.Fatal("invalid-only input must not produce a quick row")
	}
}

func TestTimeAutoRefreshAndZoneCoupling(t *testing.T) {
	oldHook := postUIHook
	done := make(chan struct{}, 8)
	postUIHook = func(fn func()) {
		fn()
		done <- struct{}{}
	}
	defer func() { postUIHook = oldHook }()

	a := newTimeTestApp()
	a.timeIn.Set("1700028800")
	a.scheduleTime()
	waitTimeAuto(t, done)
	if !strings.Contains(a.timeOut.Peek(), "2023-11-15 06:13:20 UTC") {
		t.Fatalf("auto timestamp output = %q", a.timeOut.Peek())
	}
	if len(a.history) != 0 {
		t.Fatal("auto time conversion should not write history")
	}

	// 已经开启多时区结果后，主输入变化会同时刷新时区结果（不额外写历史）。
	a.timeZoneOut.Set("placeholder")
	a.timeIn.Set("1700028800000")
	a.scheduleTime()
	waitTimeAuto(t, done)
	if !strings.HasPrefix(a.timeOut.Peek(), "1700028800000") || !strings.Contains(a.timeOut.Peek(), "毫秒") {
		t.Fatalf("timeOut looks stale after 13-digit input: %q", a.timeOut.Peek())
	}
	if !strings.Contains(a.timeZoneOut.Peek(), "UTC") || a.timeZoneOut.Peek() == "placeholder" {
		t.Fatalf("timeZoneOut did not refresh: %q", a.timeZoneOut.Peek())
	}
	if len(a.history) != 0 {
		t.Fatal("auto timezone refresh should not write history")
	}

	// 清空输入后主结果进入空态；取消尚未触发的定时任务，不让旧值回填。
	a.timeIn.Set("1700028800")
	a.scheduleTime()
	a.clearTime()
	waitTimeAuto(t, done)
	if a.timeIn.Peek() != "" || a.timeOut.Peek() != "" || a.timeZoneOut.Peek() != "" {
		t.Fatalf("clear leaked time state: in=%q out=%q zones=%q", a.timeIn.Peek(), a.timeOut.Peek(), a.timeZoneOut.Peek())
	}
}

func TestTimeAutoPauseForLargeInputAndResume(t *testing.T) {
	oldHook := postUIHook
	done := make(chan struct{}, 2)
	postUIHook = func(fn func()) {
		fn()
		done <- struct{}{}
	}
	defer func() { postUIHook = oldHook }()

	a := newTimeTestApp()
	a.timeAutoPaused.Set(false)
	a.timeOut.Set("stale")
	a.timeIn.Set(strings.Repeat("1", timeAutoMaxBytes+1))
	a.scheduleTime()
	if !a.timeAutoPaused.Peek() || a.timeOut.Peek() != "" {
		t.Fatalf("large time input: paused=%v out=%q", a.timeAutoPaused.Peek(), a.timeOut.Peek())
	}
	a.timeIn.Set("1700028800")
	a.scheduleTime()
	waitTimeAuto(t, done)
	if a.timeAutoPaused.Peek() || !strings.Contains(a.timeOut.Peek(), "2023-11-15 06:13:20 UTC") {
		t.Fatalf("resume after shrinking: paused=%v out=%q", a.timeAutoPaused.Peek(), a.timeOut.Peek())
	}
}

func TestTimeSnowCronDateAutoRun(t *testing.T) {
	oldHook := postUIHook
	done := make(chan struct{}, 8)
	postUIHook = func(fn func()) {
		fn()
		done <- struct{}{}
	}
	defer func() { postUIHook = oldHook }()

	a := newTimeTestApp()
	id, err := timex.EncodeSnowflake(time.UnixMilli(1700000000123), 1, 2, timex.DefaultSnowflake())
	if err != nil {
		t.Fatal(err)
	}
	a.snowIn.Set(fmt.Sprintf("%d", id))
	a.scheduleSnow()
	waitTimeAuto(t, done)
	if strings.TrimSpace(a.snowOut.Peek()) == "" {
		t.Fatal("snowflake auto decode produced no output")
	}
	a.snowIn.Set("")
	a.scheduleSnow()
	waitTimeAuto(t, done)
	if a.snowOut.Peek() != "" {
		t.Fatalf("empty snowflake input should clear output: %q", a.snowOut.Peek())
	}

	a.cronIn.Set("*/15 * * * *")
	a.scheduleCron()
	waitTimeAuto(t, done)
	if a.cronErr.Peek() != "" || strings.TrimSpace(a.cronOut.Peek()) == "" {
		t.Fatalf("cron auto run: err=%q out=%q", a.cronErr.Peek(), a.cronOut.Peek())
	}
	a.cronIn.Set("*/15 * *")
	a.scheduleCron()
	waitTimeAuto(t, done)
	if a.cronErr.Peek() == "" || a.cronOut.Peek() != "" {
		t.Fatalf("invalid cron auto run: err=%q out=%q", a.cronErr.Peek(), a.cronOut.Peek())
	}

	a.dateA.Set("2024-01-01")
	a.dateB.Set("2024-12-31")
	a.dateOffset.Set("30")
	a.scheduleDate()
	waitTimeAuto(t, done)
	if a.dateErr.Peek() != "" || !strings.Contains(a.dateOut.Peek(), "365") {
		t.Fatalf("date auto run: err=%q out=%q", a.dateErr.Peek(), a.dateOut.Peek())
	}
	a.dateB.Set("not-a-date")
	a.scheduleDate()
	waitTimeAuto(t, done)
	if a.dateErr.Peek() == "" || a.dateOut.Peek() != "" {
		t.Fatalf("invalid date auto run: err=%q out=%q", a.dateErr.Peek(), a.dateOut.Peek())
	}
	if len(a.history) != 0 {
		t.Fatalf("auto snow/cron/date runs should not write history: %d", len(a.history))
	}
}
