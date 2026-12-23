package ui

import (
	"strings"
	"testing"
	"time"

	mgo "github.com/egoist/mygo/ui"

	"github.com/lishuangquan1987/tol/internal/i18n"
	"github.com/lishuangquan1987/tol/internal/platform"
)

func testerTexts(tt *mgo.Tester) string { return strings.Join(tt.Texts(), " | ") }

// 侧栏只放首页、收藏与可折叠分组：默认只展开当前工具所在分组，点分组标题展开 / 收起并持久化；
// 「最近使用」不再出现在侧栏，行内 ☆ 全部移除（顶栏只剩一颗收藏当前工具的星）。
func TestSidebarCollapsibleGroupsNoRecentNoRowStars(t *testing.T) {
	a := NewApp("ux-test")
	a.lang.Set(i18n.ZhHans)
	a.dark.Set(false)
	a.favTools = nil
	a.navGroups = map[string]bool{}
	a.selected.Set("json") // 收藏 group.format；group.text 默认收起
	tt := mgo.NewTester(a.View, 1440, 1000)
	defer tt.Close()
	tt.Frame()
	texts := testerTexts(tt)
	tr := func(key string) string { return i18n.T(i18n.ZhHans, key) }
	if !strings.Contains(texts, tr("tool.json.name")) {
		t.Fatalf("current tool group should be expanded: %s", texts)
	}
	if strings.Contains(texts, tr("tool.regex.name")) {
		t.Fatalf("other groups must start collapsed: %s", texts)
	}
	if tt.HasExactText(tr("common.group_recent")) {
		t.Fatalf("sidebar must not show the recent group: %s", texts)
	}
	if tt.HasExactText(tr("common.group_favorites")) {
		t.Fatalf("no favorites yet, no favorites header expected: %s", texts)
	}
	// 行内星标全部移除：侧栏 26 行各一颗 ☆ 已不存在，顶栏只有当前工具那一颗收藏按钮（图标按钮，
	// 用 aria-label 计数）。
	stars := 0
	for _, s := range tt.Texts() {
		if s == "☆" || s == "★" || strings.HasPrefix(s, tr("common.fav_add_tip")+" ") {
			stars++
		}
	}
	if stars != 1 {
		t.Fatalf("expected exactly one favorite toggle (topbar), got %d: %s", stars, texts)
	}

	// 点分组标题展开并持久化；再点收起。
	if err := tt.Click(tr("group.text")); err != nil {
		t.Fatalf("click group header: %v", err)
	}
	tt.Frame()
	if !tt.HasText(tr("tool.regex.name")) {
		t.Fatalf("group.text should expand after clicking its header: %s", testerTexts(tt))
	}
	if raw, ok := platform.StoreGet("nav_groups.v1"); !ok || !strings.Contains(raw, "group.text=1") {
		t.Fatalf("expanded group not persisted: %q", raw)
	}
	if err := tt.Click(tr("group.text")); err != nil {
		t.Fatalf("click group header again: %v", err)
	}
	tt.Frame()
	if tt.HasText(tr("tool.regex.name")) {
		t.Fatalf("group.text should collapse after a second click: %s", testerTexts(tt))
	}

	// 顶栏 ☆ 收藏当前工具：收藏分组置顶出现 ★ 行，命令面板与首页快捷入口沿用同一状态。
	tip := tr("common.fav_add_tip") + " " + tr("tool.json.name")
	if err := tt.Click(tip); err != nil {
		t.Fatalf("click topbar favorite toggle: %v", err)
	}
	tt.Frame()
	if !a.isFavorite("json") || !tt.HasExactText(tr("tool.json.name")) {
		t.Fatalf("favorite should be pinned in the sidebar: fav=%v texts=%s", a.isFavorite("json"), testerTexts(tt))
	}
	if err := tt.Click(tr("common.fav_remove_tip") + " " + tr("tool.json.name")); err != nil {
		t.Fatalf("click topbar favorite toggle to remove: %v", err)
	}
	tt.Frame()
	if a.isFavorite("json") || tt.HasExactText(tr("common.group_favorites")) {
		t.Fatalf("favorite should be removed again: fav=%v texts=%s", a.isFavorite("json"), testerTexts(tt))
	}
}

// 侧栏显式折叠的分组即使成为当前工具所在分组也保持收起；未记录的分组随当前工具自动展开。
func TestNavGroupOpenFollowsSelectionUnlessExplicit(t *testing.T) {
	a := &App{selected: mgo.NewSignal("json"), navGroups: map[string]bool{}, navGroupsRev: mgo.NewSignal(0)}
	if !a.navGroupOpen("group.format", "json") || a.navGroupOpen("group.text", "json") {
		t.Fatal("unrecorded groups: only the current tool's group opens")
	}
	if a.navGroupOpen("group.format", pageHome) || a.navGroupOpen("group.format", pageSettings) {
		t.Fatal("home / settings have no group: every group collapses")
	}
	a.navGroups["group.format"] = false
	a.navGroups["group.dev"] = true
	if a.navGroupOpen("group.format", "json") {
		t.Fatal("explicitly collapsed group must stay collapsed even for the current tool")
	}
	if !a.navGroupOpen("group.dev", "json") {
		t.Fatal("explicitly expanded group must stay expanded")
	}
	a.toggleNavGroup("group.format") // 以视觉状态取反：收起 → 展开
	if !a.navGroupOpen("group.format", "json") {
		t.Fatal("toggle should flip the collapsed group to expanded")
	}
	if raw, ok := platform.StoreGet("nav_groups.v1"); !ok || raw == "" {
		t.Fatalf("toggle should persist: %q", raw)
	}
	a.toggleNavGroup("group.nope")
	if _, ok := a.navGroups["group.nope"]; ok {
		t.Fatal("unknown group must be ignored")
	}
	// 持久化只保留仍在注册表中的分组，坏数据不进入导航。
	_ = platform.StoreSet("nav_groups.v1", "group.text=1,group.nope=1,group.dev=0")
	loaded := loadNavGroups()
	if loaded["group.text"] != true || loaded["group.dev"] != false || len(loaded) != 2 {
		t.Fatalf("loadNavGroups should keep only known groups: %+v", loaded)
	}
}

// JSON 页：8 个同权重操作按钮改为「格式化 | 压缩 | 校验 | 更多…」分段 + 「更多」下拉 + 一颗「运行」；
// 分段即当前模式，结果标题点明操作；结构对比 / Schema 收进「更多」，B 面板不再重复入口。
func TestJSONModeSelectorReplacesButtonWall(t *testing.T) {
	a := NewApp("ux-test")
	a.lang.Set(i18n.ZhHans)
	a.dark.Set(false)
	a.suppressHis = true
	a.selected.Set("json")
	tt := mgo.NewTester(a.View, 1440, 1000)
	defer tt.Close()
	tr := func(key string, args ...any) string { return i18n.T(i18n.ZhHans, key, args...) }
	a.jsonIn.Set(`{"b":2,"a":1}`)
	tt.Frame()
	texts := testerTexts(tt)
	for _, gone := range []string{"json.stream_format", "json.ndjson", "json.gen_ts", "json.schema_check"} {
		if tt.HasText(tr(gone)) {
			t.Fatalf("low-frequency op %s must be tucked into More: %s", gone, texts)
		}
	}
	if !tt.HasText(tr("common.run")) || !tt.HasText(tr("common.more")) {
		t.Fatalf("mode row should expose Run and More: %s", texts)
	}
	// 切到「压缩」：立即执行压缩，标题点明操作，自动执行跟随当前模式。
	if err := tt.Click(tr("json.minify")); err != nil {
		t.Fatalf("click segment 压缩: %v", err)
	}
	tt.Frame()
	if a.lastJSONOp != "minify" || a.jsonMode.Peek() != 1 {
		t.Fatalf("segment click should run minify: op=%q mode=%d", a.lastJSONOp, a.jsonMode.Peek())
	}
	if a.jsonOut.Peek() != `{"b":2,"a":1}` {
		t.Fatalf("minify keeps key order (sort is a separate option): %q", a.jsonOut.Peek())
	}
	if !tt.HasText(tr("common.result_op", tr("json.minify"))) {
		t.Fatalf("result title should name the operation: %s", testerTexts(tt))
	}
	// 在输入框里继续输入：220 ms 后自动执行跟随当前模式（压缩），而不是回到格式化。
	a.jsonIn.Set(`{"c":3}`)
	tt.Frame()
	if err := tt.Focus(tr("json.aria")); err != nil {
		t.Fatalf("focus json input: %v", err)
	}
	tt.Type(" ")
	tt.Advance(400 * time.Millisecond)
	tt.Frame()
	if a.jsonOut.Peek() != `{"c":3}` {
		t.Fatalf("auto run should follow the selected mode: %q", a.jsonOut.Peek())
	}
	// 「更多」：下拉出现并执行其当前项（Go 结构体），选另一项（NDJSON）即切换。
	if err := tt.Click(tr("common.more")); err != nil {
		t.Fatalf("click segment 更多: %v", err)
	}
	tt.Frame()
	if a.lastJSONOp != "go" || a.jsonMode.Peek() != jsonModeMore || !tt.HasText(tr("json.go_struct")) {
		t.Fatalf("more segment should run the dropdown's current op: op=%q mode=%d texts=%s", a.lastJSONOp, a.jsonMode.Peek(), testerTexts(tt))
	}
	a.runJSON("ndjson")
	tt.Frame()
	if a.jsonMore.Peek() != "ndjson" || a.jsonMode.Peek() != jsonModeMore || !tt.HasText(tr("json.ndjson")) {
		t.Fatalf("explicit more op should be reflected by the dropdown: more=%q mode=%d", a.jsonMore.Peek(), a.jsonMode.Peek())
	}
	// 结构对比与 Schema 校验只剩「更多」一个入口；B 面板保留输入与示例。
	if !tt.HasText(tr("json.compare_label")) {
		t.Fatalf("compare card should still hold the B input and samples: %s", testerTexts(tt))
	}
	// B 面板在结果区的「对比 / Schema」tab 里：切过去能看到示例按钮。
	if err := tt.Click(tr("json.compare_label")); err != nil {
		t.Fatalf("open compare tab: %v", err)
	}
	tt.Frame()
	if !tt.HasText(tr("json.schema_sample")) {
		t.Fatalf("compare tab should hold the B input and samples: %s", testerTexts(tt))
	}
	a.tabState("json").Set(0)
	tt.Frame()
	// 清空回到默认「格式化」。
	a.clearJSON()
	if a.jsonMode.Peek() != 0 || a.lastJSONOp != "" {
		t.Fatalf("clear should reset the mode to format: mode=%d op=%q", a.jsonMode.Peek(), a.lastJSONOp)
	}
	// 首页带入 → 格式化，与直达即出格式化结果一致。
	a.jsonMode.Set(3)
	a.openWith("json", `{"x":1}`)
	if a.jsonMode.Peek() != 0 || a.lastJSONOp != "format" {
		t.Fatalf("openWith should select the format segment: mode=%d op=%q", a.jsonMode.Peek(), a.lastJSONOp)
	}
}

// 转义页：桌面端 3 段 + 「更多」下拉 + 「运行」，手机端单个全量下拉；原 16 个按钮不再铺三行。
func TestEscapeModeSelectorDesktopAndMobile(t *testing.T) {
	a := NewApp("ux-test")
	a.lang.Set(i18n.ZhHans)
	a.dark.Set(false)
	a.suppressHis = true
	a.selected.Set("escape")
	tt := mgo.NewTester(a.View, 1440, 1000)
	defer tt.Close()
	tr := func(key string, args ...any) string { return i18n.T(i18n.ZhHans, key, args...) }
	a.escIn.Set("a%20b")
	tt.Frame()
	texts := testerTexts(tt)
	for _, gone := range []string{"escape.hex_enc", "escape.b32_dec"} {
		if tt.HasText(tr(gone)) {
			t.Fatalf("op %s must be tucked into More: %s", gone, texts)
		}
	}
	if !tt.HasText(tr("common.run")) || !tt.HasText(tr("escape.b64_enc")) {
		t.Fatalf("mode row should expose Run and the primary segments: %s", texts)
	}
	if err := tt.Click(tr("escape.b64_enc")); err != nil {
		t.Fatalf("click segment Base64 编码: %v", err)
	}
	tt.Frame()
	if a.lastEscOp != "b64enc" || a.escOut.Peek() != "YSUyMGI=" || a.escMode.Peek() != 1 || a.escOpAll.Peek() != "b64enc" {
		t.Fatalf("segment click should run base64 encode: op=%q out=%q mode=%d all=%q", a.lastEscOp, a.escOut.Peek(), a.escMode.Peek(), a.escOpAll.Peek())
	}
	if !tt.HasText(tr("common.result_op", tr("escape.b64_enc"))) {
		t.Fatalf("result title should name the operation: %s", testerTexts(tt))
	}
	// 「更多」段：下拉当前项（URL 编码）立即执行，智能候选采用后下拉同步到该操作。
	if err := tt.Click(tr("common.more")); err != nil {
		t.Fatalf("click segment 更多: %v", err)
	}
	tt.Frame()
	if a.lastEscOp != "urlenc" || a.escMode.Peek() != escModeMore || !tt.HasText(tr("escape.url_enc")) {
		t.Fatalf("more segment should run the dropdown's current op: op=%q mode=%d texts=%s", a.lastEscOp, a.escMode.Peek(), testerTexts(tt))
	}
	a.runEscape("htmlenc")
	tt.Frame()
	if a.escMore.Peek() != "htmlenc" || a.escMode.Peek() != escModeMore || !tt.HasText(tr("escape.html_enc")) {
		t.Fatalf("explicit more op should be reflected by the dropdown: more=%q mode=%d", a.escMore.Peek(), a.escMode.Peek())
	}
	a.clearEscape()
	if a.escMode.Peek() != 0 || a.escOpAll.Peek() != "unescape" || a.lastEscOp != "" {
		t.Fatalf("clear should reset the mode to unescape: mode=%d all=%q op=%q", a.escMode.Peek(), a.escOpAll.Peek(), a.lastEscOp)
	}
	// 手机端：单个全量下拉 + 运行，不再有分段。
	tt.Resize(390, 844)
	a.selected.Set("escape")
	a.escIn.Set("a<b")
	tt.Frame()
	texts = testerTexts(tt)
	if !tt.HasText(tr("escape.unescape")) || tt.HasText(tr("common.more")) || tt.HasText(tr("escape.b64_enc")) {
		t.Fatalf("mobile should show one all-ops select instead of segments: %s", texts)
	}
	// 打开下拉后选择「HTML 转义」即执行。
	if err := tt.Click(tr("escape.unescape")); err != nil {
		t.Fatalf("open mobile select: %v", err)
	}
	tt.Frame()
	if err := tt.Click(tr("escape.html_enc")); err != nil {
		t.Fatalf("choose mobile option: %v", err)
	}
	tt.Frame()
	if a.lastEscOp != "htmlenc" || a.escOut.Peek() != "a&lt;b" {
		t.Fatalf("mobile select should run html escape: op=%q out=%q", a.lastEscOp, a.escOut.Peek())
	}
}
