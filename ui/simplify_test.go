package ui

import (
	"strings"
	"testing"
	"time"

	mgo "github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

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

// JSON 页：默认只露「当前操作（格式化）」下拉与一颗运行；压缩 / 校验 / jq / 结构导出都收进
// 下拉，格式选项收进「高级选项」，jq 输入只在选中 jq 时出现，结果视图支持折叠。
func TestJSONPrimaryFormatAdvancedOptionsAndFolding(t *testing.T) {
	a := NewApp("ux-test")
	a.lang.Set(i18n.ZhHans)
	a.dark.Set(false)
	a.suppressHis = true
	a.selected.Set("json")
	a.jsonIn.Set(`{"b":2,"a":1}`)
	a.runJSON("format")
	tt := mgo.NewTester(a.View, 1440, 1000)
	defer tt.Close()
	tr := func(key string, args ...any) string { return i18n.T(i18n.ZhHans, key, args...) }
	tt.Frame()
	texts := testerTexts(tt)
	for _, gone := range []string{"json.stream_format", "json.ndjson", "json.gen_ts", "json.schema_check",
		"json.seg4", "json.sort", "json.escape_ascii", "json.jq_aria"} {
		if tt.HasText(tr(gone)) {
			t.Fatalf("secondary control %s must stay tucked away by default: %s", gone, texts)
		}
	}
	if !tt.HasText(tr("json.format")) || !tt.HasText(tr("common.run")) || !tt.HasText(tr("common.advanced")) {
		t.Fatalf("default view should expose only current op, Run and Advanced options: %s", texts)
	}
	// JSON 结果使用只读折叠视图（不显示折叠箭头的通用视图保持原样）。
	st, ok := a.viewers["json_out"]
	if !ok || st.NoFolding {
		t.Fatalf("json result viewer should be foldable: ok=%v state=%+v", ok, st)
	}
	if !st.Run(editor.FoldAll) || len(st.Folded()) == 0 {
		t.Fatalf("json result should fold grouped lines: folded=%v", st.Folded())
	}
	st.Run(editor.UnfoldAll)
	if err := tt.Click(tr("common.advanced")); err != nil {
		t.Fatalf("open advanced options: %v", err)
	}
	tt.Frame()
	for _, shown := range []string{"json.seg4", "json.sort", "json.escape_ascii"} {
		if !tt.HasText(tr(shown)) {
			t.Fatalf("advanced option %s should be visible after expanding: %s", shown, testerTexts(tt))
		}
	}
	// 从操作选择器切换到压缩：立即执行，结果标题与当前操作同步；当前操作不读取的
	// 缩进 / 排序选项不再展示。
	if err := tt.Click(tr("json.format")); err != nil {
		t.Fatalf("open op select: %v", err)
	}
	tt.Frame()
	if err := tt.Click(tr("json.minify")); err != nil {
		t.Fatalf("choose 压缩: %v", err)
	}
	tt.Frame()
	if a.jsonOp.Peek() != "minify" {
		t.Fatalf("selecting 压缩 should run minify: op=%q", a.jsonOp.Peek())
	}
	if a.jsonOut.Peek() != `{"b":2,"a":1}` {
		t.Fatalf("minify keeps key order (sort is a separate option): %q", a.jsonOut.Peek())
	}
	if !tt.HasText(tr("common.result_op", tr("json.minify"))) {
		t.Fatalf("result title should name the operation: %s", testerTexts(tt))
	}
	if tt.HasText(tr("json.seg4")) || tt.HasText(tr("json.sort")) {
		t.Fatalf("minify must not show irrelevant indent/sort controls: %s", testerTexts(tt))
	}
	if !tt.HasText(tr("json.escape_ascii")) {
		t.Fatalf("minify should still expose its escape option: %s", testerTexts(tt))
	}
	// 压缩状态下继续输入：自动执行跟随当前操作，而不是回到格式化。
	a.jsonIn.Set(`{"c":3}`)
	tt.Frame()
	if err := tt.Focus(tr("json.aria")); err != nil {
		t.Fatalf("focus json input: %v", err)
	}
	tt.Type(" ")
	tt.Advance(400 * time.Millisecond)
	tt.Frame()
	if a.jsonOut.Peek() != `{"c":3}` {
		t.Fatalf("auto run should follow the current op: %q", a.jsonOut.Peek())
	}
	// jq 只有显式选中时才显示输入框。
	if err := tt.Click(tr("json.minify")); err != nil {
		t.Fatalf("open op select for jq: %v", err)
	}
	tt.Frame()
	if err := tt.Click(tr("json.jq_op")); err != nil {
		t.Fatalf("choose jq: %v", err)
	}
	tt.Frame()
	if a.jsonOp.Peek() != "jq" || !tt.HasText(tr("json.jq_aria")) {
		t.Fatalf("jq input should appear only when jq is the current op: op=%q texts=%s", a.jsonOp.Peek(), testerTexts(tt))
	}
	// 回到格式化并检查对比 / Schema 面板仍保留 B 输入与示例。
	if err := tt.Click(tr("json.jq_op")); err != nil {
		t.Fatalf("open op select back: %v", err)
	}
	tt.Frame()
	if err := tt.Click(tr("json.format")); err != nil {
		t.Fatalf("choose 格式化: %v", err)
	}
	tt.Frame()
	if a.jsonOp.Peek() != "format" || !tt.HasText(tr("json.compare_label")) {
		t.Fatalf("return to format and keep compare tab: op=%q texts=%s", a.jsonOp.Peek(), testerTexts(tt))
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
	if a.jsonOp.Peek() != "format" {
		t.Fatalf("clear should reset the op to format: op=%q", a.jsonOp.Peek())
	}
	// 结构导出等操作不会在首屏常驻；被收进下拉后仍可由首页带入 / 当前操作路径触发。
	a.jsonOp.Set("ndjson")
	a.openWith("json", `{"x":1}`)
	if a.jsonOp.Peek() != "format" {
		t.Fatalf("openWith should reset to format: op=%q", a.jsonOp.Peek())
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
	// 「更多」段只展开下拉，不替用户执行当前项；选中下拉里的 URL 编码后才执行。
	if err := tt.Click(tr("common.more")); err != nil {
		t.Fatalf("click segment 更多: %v", err)
	}
	tt.Frame()
	if a.lastEscOp != "b64enc" || a.escMode.Peek() != escModeMore || !tt.HasText(tr("escape.url_enc")) {
		t.Fatalf("more segment should reveal the dropdown without executing it: op=%q mode=%d texts=%s", a.lastEscOp, a.escMode.Peek(), testerTexts(tt))
	}
	// 隐藏操作在下拉里：先打开下拉，再选一个具体操作（HTML 转义）才执行。
	if err := tt.Click(tr("escape.url_enc")); err != nil {
		t.Fatalf("open More dropdown: %v", err)
	}
	tt.Frame()
	if err := tt.Click(tr("escape.html_enc")); err != nil {
		t.Fatalf("choose HTML escape from the dropdown: %v", err)
	}
	tt.Frame()
	if a.lastEscOp != "htmlenc" || a.escMore.Peek() != "htmlenc" || a.escMode.Peek() != escModeMore {
		t.Fatalf("choosing from the dropdown should execute and sync it: op=%q more=%q mode=%d", a.lastEscOp, a.escMore.Peek(), a.escMode.Peek())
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
