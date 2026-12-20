package ui

import (
	"strings"
	"testing"
	"time"

	mygo "github.com/egoist/mygo"

	"github.com/lishuangquan1987/tol/internal/i18n"
	"github.com/lishuangquan1987/tol/internal/tools/detect"
)

func setupTempHomeAppData(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	mygo.App.SetPath(mygo.PathUserData, dir)
	t.Cleanup(func() { mygo.App.SetPath(mygo.PathUserData, "") })
	return dir
}

func waitHome(t *testing.T, done <-chan struct{}, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(4 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		select {
		case <-done:
		case <-time.After(15 * time.Millisecond):
		}
	}
	t.Fatal("home condition not reached within 4s")
}

func TestHomeAnalysisDebouncePauseClearAndLanguageRefresh(t *testing.T) {
	setupTempHomeAppData(t)
	oldHook := postUIHook
	done := make(chan struct{}, 64)
	postUIHook = func(fn func()) {
		fn()
		done <- struct{}{}
	}
	defer func() { postUIHook = oldHook }()

	a := NewApp("ux-test")
	a.lang.Set(i18n.ZhHans)
	a.suppressHis = false
	a.history = nil
	if !a.homeAnalyzed || a.homeDetect.LabelKey != "detect.empty.label" || len(a.homeViewList) != 0 || a.homeAutoPaused.Peek() {
		t.Fatalf("initial home state: analyzed=%v label=%q views=%d paused=%v", a.homeAnalyzed, a.homeDetect.LabelKey, len(a.homeViewList), a.homeAutoPaused.Peek())
	}
	hist := len(a.history)

	// JSON 输入：180 ms 防抖自动识别并生成多视角（统计 / 格式化 / 转义 / Base64 / URL / 摘要），不写历史。
	a.homeIn.Set(`{"b":2,"a":1}`)
	a.scheduleHomeAnalysis()
	waitHome(t, done, func() bool {
		return a.homeAnalyzed && a.homeDetect.Kind == detect.KindJSON && len(a.homeViewList) > 3
	})
	if a.homeAutoPaused.Peek() || len(a.history) != hist {
		t.Fatalf("home JSON auto: paused=%v hist=%d->%d", a.homeAutoPaused.Peek(), hist, len(a.history))
	}
	if a.homeViewList[0].Name != i18n.T(i18n.ZhHans, "home.stat_name") {
		t.Fatalf("first view = %q", a.homeViewList[0].Name)
	}
	foundJSON, foundB64, foundSHA := false, false, false
	for _, v := range a.homeViewList {
		if v.Name == i18n.T(i18n.ZhHans, "home.view_json") && strings.Contains(v.Body, "\n  \"a\": 1") {
			foundJSON = true
		}
		if v.Name == i18n.T(i18n.ZhHans, "home.view_b64") && v.Body != "" {
			foundB64 = true
		}
		if v.Name == "SHA-256" && len(v.Body) == 64 {
			foundSHA = true
		}
	}
	if !foundJSON || !foundB64 || !foundSHA {
		t.Fatalf("home JSON views missing: json=%v b64=%v sha=%v views=%v", foundJSON, foundB64, foundSHA, a.homeViewList)
	}

	// 连续两次输入只应用最后一次结果（generation 丢弃过期任务）。
	a.homeIn.Set(`{"x":1}`)
	a.scheduleHomeAnalysis()
	a.homeIn.Set(`{"y":2}`)
	a.scheduleHomeAnalysis()
	waitHome(t, done, func() bool {
		for _, v := range a.homeViewList {
			if v.Name == i18n.T(i18n.ZhHans, "home.view_json") && strings.Contains(v.Body, `"y"`) {
				return true
			}
		}
		return false
	})
	time.Sleep(230 * time.Millisecond)
	for _, v := range a.homeViewList {
		if v.Name == i18n.T(i18n.ZhHans, "home.view_json") && strings.Contains(v.Body, `"x"`) {
			t.Fatalf("stale analysis result leaked: %q", v.Body)
		}
	}
	if len(a.history) != hist {
		t.Fatalf("home auto wrote history: %d", len(a.history))
	}

	// >256 KiB：清空过期识别并暂停；显式入口仍可立即分析一次（>20,000 字符只保留统计 + 提示）。
	huge := strings.Repeat("A", homeAutoMaxBytes+1)
	revBefore := a.homeRev.Peek()
	a.homeIn.Set(huge)
	a.scheduleHomeAnalysis()
	if !a.homeAutoPaused.Peek() || a.homeAnalyzed || len(a.homeViewList) != 0 || a.homeRev.Peek() <= revBefore || len(a.history) != hist {
		t.Fatalf("home pause: paused=%v analyzed=%v views=%d rev=%d", a.homeAutoPaused.Peek(), a.homeAnalyzed, len(a.homeViewList), a.homeRev.Peek())
	}
	a.runHomeAnalysis()
	if a.homeAutoPaused.Peek() || !a.homeAnalyzed || a.homeDetect.Kind != detect.KindText || len(a.homeViewList) != 2 || a.homeViewList[1].Name != i18n.T(i18n.ZhHans, "home.long_name") || len(a.history) != hist {
		t.Fatalf("home explicit analysis: paused=%v analyzed=%v kind=%q views=%d", a.homeAutoPaused.Peek(), a.homeAnalyzed, a.homeDetect.Kind, len(a.homeViewList))
	}
	// 换回小输入自动恢复。
	a.homeIn.Set(`[1,2,3]`)
	a.scheduleHomeAnalysis()
	waitHome(t, done, func() bool {
		return !a.homeAutoPaused.Peek() && a.homeAnalyzed && a.homeDetect.Kind == detect.KindJSON && len(a.homeViewList) > 3
	})

	// 清空取消待执行自动分析并复位输入 / 识别 / 多视角 / 暂停（保留历史）。
	a.homeIn.Set(`{"z":3}`)
	a.scheduleHomeAnalysis()
	a.clearHome()
	time.Sleep(240 * time.Millisecond)
	if a.homeIn.Peek() != "" || !a.homeAnalyzed || a.homeDetect.LabelKey != "detect.empty.label" || len(a.homeViewList) != 0 || a.homeAutoPaused.Peek() || len(a.history) != hist {
		t.Fatalf("clearHome leaked state: in=%q analyzed=%v label=%q views=%d paused=%v", a.homeIn.Peek(), a.homeAnalyzed, a.homeDetect.LabelKey, len(a.homeViewList), a.homeAutoPaused.Peek())
	}

	// 切语言（refreshOutputs）重建多视角名称；输入保持不变。
	a.homeIn.Set(`{"lang":"ok"}`)
	a.runHomeAnalysis()
	a.lang.Set(i18n.En)
	a.refreshOutputs()
	if a.homeIn.Peek() != `{"lang":"ok"}` || len(a.homeViewList) == 0 || a.homeViewList[0].Name != i18n.T(i18n.En, "home.stat_name") {
		t.Fatalf("home language refresh: in=%q views=%v", a.homeIn.Peek(), a.homeViewList)
	}
	if !strings.HasPrefix(a.homeViewList[0].Body, "13 chars") {
		t.Fatalf("home stats not localized: %q", a.homeViewList[0].Body)
	}
	// 显式识别空输入回到空状态，不产生多视角 / 历史。
	a.homeIn.Set("")
	a.runHomeAnalysis()
	if !a.homeAnalyzed || a.homeDetect.LabelKey != "detect.empty.label" || len(a.homeViewList) != 0 || a.homeAutoPaused.Peek() || len(a.history) != hist {
		t.Fatalf("empty explicit home: analyzed=%v label=%q views=%d", a.homeAnalyzed, a.homeDetect.LabelKey, len(a.homeViewList))
	}
}

func TestHomeHistoryFilterDeleteAndConfirm(t *testing.T) {
	setupTempHomeAppData(t)
	oldHook := postUIHook
	postUIHook = func(fn func()) { fn() }
	defer func() { postUIHook = oldHook }()

	a := NewApp("ux-test")
	a.lang.Set(i18n.ZhHans)
	seed := []historyItem{
		{ToolID: "json", Preview: `{"a":1}`, Text: `{"a":1}`, At: time.Date(2026, 12, 20, 10, 30, 0, 0, time.Local)},
		{ToolID: "hash", Preview: "hello", Text: "hello", At: time.Date(2026, 12, 20, 11, 0, 0, 0, time.Local)},
		{ToolID: "text", Preview: "some words", Text: "some words long", At: time.Date(2026, 12, 20, 12, 15, 0, 0, time.Local)},
	}
	reseed := func() {
		a.history = append([]historyItem(nil), seed...)
		a.homeHistoryQuery.Set("")
		a.homeHistoryClearAsk.Set(false)
		a.historyRev.Set(a.historyRev.Peek() + 1)
	}
	reseed()

	// 筛选：空查询全部；按中文工具名、工具 ID、预览 / 原文大小写不敏感匹配并保留原下标。
	all := a.historyRows(i18n.ZhHans, "")
	if len(all) != 3 || all[0].Index != 0 || all[2].Index != 2 || all[1].Label != "哈希与生成" {
		t.Fatalf("historyRows all = %+v", all)
	}
	hashRows := a.historyRows(i18n.ZhHans, "哈希")
	if len(hashRows) != 1 || hashRows[0].Index != 1 || hashRows[0].Item.ToolID != "hash" {
		t.Fatalf("historyRows 哈希 = %+v", hashRows)
	}
	if r := a.historyRows(i18n.ZhHans, "HELLO"); len(r) != 1 || r[0].Index != 1 {
		t.Fatalf("historyRows preview case-insensitive = %+v", r)
	}
	if r := a.historyRows(i18n.ZhHans, "hash"); len(r) != 1 || r[0].Index != 1 {
		t.Fatalf("historyRows tool id = %+v", r)
	}
	if r := a.historyRows(i18n.ZhHans, "words long"); len(r) != 1 || r[0].Index != 2 {
		t.Fatalf("historyRows full text = %+v", r)
	}
	if r := a.historyRows(i18n.ZhHans, "不存在的内容"); len(r) != 0 {
		t.Fatalf("historyRows no match = %+v", r)
	}
	if got := historyToolLabel(historyItem{ToolID: "unknown-tool"}, i18n.ZhHans); got != "unknown-tool" {
		t.Fatalf("unknown history label = %q", got)
	}

	// 单条删除：保序、写回后条数减少；越界无副作用。
	rev := a.historyRev.Peek()
	a.deleteHistoryItem(1)
	if len(a.history) != 2 || a.history[0].ToolID != "json" || a.history[1].ToolID != "text" || a.historyRev.Peek() != rev+1 {
		t.Fatalf("delete middle: history=%+v rev=%d->%d", a.history, rev, a.historyRev.Peek())
	}
	rev = a.historyRev.Peek()
	a.deleteHistoryItem(-1)
	a.deleteHistoryItem(99)
	if len(a.history) != 2 || a.historyRev.Peek() != rev {
		t.Fatalf("delete out of range mutated state: len=%d rev=%d", len(a.history), a.historyRev.Peek())
	}
	// 删空时清空筛选与确认态。
	a.homeHistoryQuery.Set("json")
	a.askClearHistory()
	a.deleteHistoryItem(0)
	a.deleteHistoryItem(0)
	if len(a.history) != 0 || a.homeHistoryQuery.Peek() != "" || a.homeHistoryClearAsk.Peek() || len(a.historyRows(i18n.ZhHans, "")) != 0 {
		t.Fatalf("delete all: len=%d query=%q ask=%v", len(a.history), a.homeHistoryQuery.Peek(), a.homeHistoryClearAsk.Peek())
	}

	// 清空确认：未进入确认态时 confirm 无效；进入后可取消；确认后清空历史 / 查询 / 确认态。
	reseed()
	a.confirmClearHistory()
	if len(a.history) != 3 {
		t.Fatalf("confirm without ask cleared history")
	}
	a.homeHistoryQuery.Set("哈希")
	a.askClearHistory()
	if !a.homeHistoryClearAsk.Peek() {
		t.Fatalf("askClearHistory did not set confirmation")
	}
	a.cancelClearHistory()
	if a.homeHistoryClearAsk.Peek() || len(a.history) != 3 || a.homeHistoryQuery.Peek() != "哈希" {
		t.Fatalf("cancel clear mutated state: ask=%v len=%d query=%q", a.homeHistoryClearAsk.Peek(), len(a.history), a.homeHistoryQuery.Peek())
	}
	a.askClearHistory()
	rev = a.historyRev.Peek()
	a.confirmClearHistory()
	if len(a.history) != 0 || a.homeHistoryQuery.Peek() != "" || a.homeHistoryClearAsk.Peek() || a.historyRev.Peek() != rev+1 || len(a.historyRows(i18n.ZhHans, "")) != 0 {
		t.Fatalf("confirm clear: len=%d query=%q ask=%v rev=%d->%d", len(a.history), a.homeHistoryQuery.Peek(), a.homeHistoryClearAsk.Peek(), rev, a.historyRev.Peek())
	}
}
