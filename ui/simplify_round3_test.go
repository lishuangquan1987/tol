package ui

import (
	"strings"
	"testing"

	mgo "github.com/egoist/mygo/ui"

	"github.com/lishuangquan1987/tol/internal/i18n"
	"github.com/lishuangquan1987/tol/internal/platform"
)

// 格式转换：14 个方向按钮 → 「JSON→YAML | YAML→JSON | CSV→JSON | 更多…」+ 下拉 + 运行；
// 低频方向不再直接可见，选段即执行，自动转换跟随；手机端用全量下拉。
func TestConvertModeSelectorReplacesDirectionButtons(t *testing.T) {
	a := NewApp("ux-test")
	a.lang.Set(i18n.ZhHans)
	a.dark.Set(false)
	a.suppressHis = true
	a.selected.Set("convert")
	tt := mgo.NewTester(a.View, 1440, 1000)
	defer tt.Close()
	tr := func(key string, args ...any) string { return i18n.T(i18n.ZhHans, key, args...) }
	a.convIn.Set(`{"a":1,"b":[1,2]}`)
	tt.Frame()
	texts := testerTexts(tt)
	for _, gone := range []string{"convert.to_xml", "convert.to_sql_mysql", "convert.from_query", "convert.group_to_other"} {
		if tt.HasText(tr(gone)) {
			t.Fatalf("low-frequency direction %s must be tucked into More: %s", gone, texts)
		}
	}
	for _, kept := range []string{"convert.to_yaml", "convert.from_yaml", "convert.from_csv", "common.run"} {
		if !tt.HasText(tr(kept)) {
			t.Fatalf("mode row should show %s: %s", kept, texts)
		}
	}
	// 点「CSV → JSON」：先换成 CSV 输入，选中即执行，结果标题点明方向。
	a.convIn.Set("a,b\n1,2\n")
	tt.Frame()
	if err := tt.Click(tr("convert.from_csv")); err != nil {
		t.Fatalf("click segment CSV→JSON: %v", err)
	}
	tt.Frame()
	if a.lastConvOp != "from_csv" || a.convMode.Peek() != 2 || !tt.HasText(tr("common.result_op", tr("convert.from_csv"))) {
		t.Fatalf("segment click should run from_csv: op=%q mode=%d texts=%s", a.lastConvOp, a.convMode.Peek(), testerTexts(tt))
	}
	// 「更多」段只展开列表，不执行默认项；选 SQL 后才执行并同步到方言标签。
	if err := tt.Click(tr("common.more")); err != nil {
		t.Fatalf("click segment 更多: %v", err)
	}
	tt.Frame()
	if a.lastConvOp != "from_csv" || a.convMode.Peek() != convModeMore {
		t.Fatalf("more segment should not execute by itself: op=%q mode=%d", a.lastConvOp, a.convMode.Peek())
	}
	if err := tt.Click(tr("convert.to_toml")); err != nil {
		t.Fatalf("open the More direction dropdown: %v", err)
	}
	tt.Frame()
	if err := tt.Click(tr("convert.to_sql_mysql")); err != nil {
		t.Fatalf("choose SQL from the dropdown: %v", err)
	}
	tt.Frame()
	if a.convMore.Peek() != "to_sql" || !tt.HasText(tr("convert.to_sql_mysql")) {
		t.Fatalf("explicit SQL direction should be reflected by the dropdown: more=%q texts=%s", a.convMore.Peek(), testerTexts(tt))
	}
	a.clearConvert()
	if a.convMode.Peek() != 0 {
		t.Fatalf("clear should reset the mode: %d", a.convMode.Peek())
	}
	tt.Resize(390, 844)
	tt.Frame()
	if tt.HasText(tr("common.more")) || !tt.HasText(tr(convertOpLabelKey(a.convOpAll.Peek()))) {
		t.Fatalf("mobile should show one all-directions select: %s", testerTexts(tt))
	}
}

// 文本处理：3 组 19 个按钮 → 「去空行 | 去重 | 转大写 | 更多…」+ 下拉 + 运行；选段即执行。
func TestTextModeSelectorReplacesOperationGroups(t *testing.T) {
	a := NewApp("ux-test")
	a.lang.Set(i18n.ZhHans)
	a.dark.Set(false)
	a.suppressHis = true
	a.selected.Set("text")
	tt := mgo.NewTester(a.View, 1440, 1000)
	defer tt.Close()
	tr := func(key string, args ...any) string { return i18n.T(i18n.ZhHans, key, args...) }
	a.textIn.Set("b\na\nb\n\n")
	tt.Frame()
	texts := testerTexts(tt)
	for _, gone := range []string{"text.op_sort_len", "text.op_crlf_to_lf", "text.lines_title"} {
		if tt.HasText(tr(gone)) {
			t.Fatalf("low-frequency op %s must be tucked into More: %s", gone, texts)
		}
	}
	if tt.HasExactText(tr("text.find")) {
		t.Fatalf("find/replace inputs should start collapsed on desktop too: %s", texts)
	}
	if err := tt.Click(tr("text.op_dedupe")); err != nil {
		t.Fatalf("click segment 去重: %v", err)
	}
	tt.Frame()
	if a.textOp.Peek() != "dedupe" || a.textMode.Peek() != 1 || a.textOut.Peek() != "b\na\n\n" {
		t.Fatalf("segment click should dedupe: op=%q mode=%d out=%q", a.textOp.Peek(), a.textMode.Peek(), a.textOut.Peek())
	}
	if err := tt.Click(tr("common.more")); err != nil {
		t.Fatalf("open text More: %v", err)
	}
	tt.Frame()
	if a.textOp.Peek() != "dedupe" || a.textMode.Peek() != textModeMore {
		t.Fatalf("opening More must not execute the hidden default: op=%q mode=%d", a.textOp.Peek(), a.textMode.Peek())
	}
	if err := tt.Click(tr("text.op_dedupe_ci")); err != nil {
		t.Fatalf("open text More dropdown: %v", err)
	}
	tt.Frame()
	if err := tt.Click(tr("text.op_crlf_to_lf")); err != nil {
		t.Fatalf("choose CRLF→LF from More: %v", err)
	}
	tt.Frame()
	if a.textMore.Peek() != "crlf_to_lf" || a.textMode.Peek() != textModeMore || !tt.HasText(tr("text.op_crlf_to_lf")) {
		t.Fatalf("explicit more op should be reflected by the dropdown: more=%q mode=%d", a.textMore.Peek(), a.textMode.Peek())
	}
	a.clearText()
	if a.textMode.Peek() != 0 || strings.TrimSpace(a.textOut.Peek()) != "" {
		t.Fatalf("clear should reset the mode and result: mode=%d out=%q", a.textMode.Peek(), a.textOut.Peek())
	}
	if err := tt.Click(tr("text.replace_title")); err != nil {
		t.Fatalf("toggle find/replace on desktop: %v", err)
	}
	tt.Frame()
	if !tt.HasExactText(tr("text.find")) {
		t.Fatalf("find/replace should expand from the toolbar on desktop: %s", testerTexts(tt))
	}
	if !hasPrimaryAction("text") {
		t.Fatal("text page should support the primary action (run the selected op)")
	}
}

// 进入工具页时第一个主输入框自动获得焦点（粘贴即用）；主题 / 语言切换重建不抢焦点；
// 手机端不自动弹键盘。
func TestInputFocusesOnPageEnterOnly(t *testing.T) {
	a := NewApp("ux-test")
	a.lang.Set(i18n.ZhHans)
	a.dark.Set(false)
	a.selected.Set("home")
	tt := mgo.NewTester(a.View, 1440, 1000)
	defer tt.Close()
	tr := func(key string, args ...any) string { return i18n.T(i18n.ZhHans, key, args...) }
	tt.Frame()
	// 启动即焦点在首页输入框；切到 JSON 页后焦点在 JSON 输入框。
	if !tt.Focused(tr("home.aria")) {
		t.Fatalf("home input should be focused on launch: %s", testerTexts(tt))
	}
	a.navigate("json")
	tt.Frame()
	if !tt.Focused(tr("json.aria")) {
		t.Fatalf("json input should be focused after navigating: %s", testerTexts(tt))
	}
	// 焦点在 jq 字段时切换主题（整页重建）：不再把焦点抢回主输入框。
	// jq 输入只在选中 jq 操作后出现（默认首屏只露格式化）。
	a.runJSON("jq")
	tt.Frame()
	if err := tt.Focus(tr("json.jq_aria")); err != nil {
		t.Fatalf("focus jq: %v", err)
	}
	// 通过顶栏按钮切换主题（toggleTheme 需要窗口上下文，不能在测试里直接调）。
	if err := tt.Click(tr("common.theme_to_dark")); err != nil {
		t.Fatalf("click theme toggle: %v", err)
	}
	tt.Frame()
	if tt.Focused(tr("json.aria")) {
		t.Fatalf("theme rebuild must not steal focus back to the main input: %s", testerTexts(tt))
	}
	// 手机端切页不自动聚焦。
	tt.Resize(390, 844)
	a.navigate("escape")
	tt.Frame()
	if tt.Focused(tr("escape.aria")) {
		t.Fatalf("mobile must not auto-focus the input: %s", testerTexts(tt))
	}
	// 单行输入框的页面同样进入即聚焦。
	tt.Resize(1440, 1000)
	a.navigate("cidr")
	tt.Frame()
	if !tt.Focused(tr("net.cidr_aria")) {
		t.Fatalf("cidr input should be focused after navigating: %s", testerTexts(tt))
	}
}

// 文本对比：两侧完全一致时摘要直接说明「没有差异」，而不是 0 / 0 / N 让人怀疑没运行。
func TestDiffIdenticalSidesSaySo(t *testing.T) {
	a := NewApp("ux-test")
	a.lang.Set(i18n.ZhHans)
	a.suppressHis = true
	a.diffA.Set("alpha\nbeta\n")
	a.diffB.Set("alpha\nbeta\n")
	a.runDiffNow()
	if got, want := a.diffSum.Peek(), i18n.T(i18n.ZhHans, "diff.identical"); got != want {
		t.Fatalf("identical summary = %q, want %q", got, want)
	}
	a.diffB.Set("alpha\ngamma\n")
	a.runDiffNow()
	if got := a.diffSum.Peek(); got == "" || got == i18n.T(i18n.ZhHans, "diff.identical") {
		t.Fatalf("differing sides should show counts: %q", got)
	}
	// 忽略空白后一致也算一致。
	a.diffIgnoreSpace.Set(true)
	a.diffB.Set("alpha\n  beta\n")
	a.runDiffNow()
	if got := a.diffSum.Peek(); got != i18n.T(i18n.ZhHans, "diff.identical") {
		t.Fatalf("ignore-space identical summary = %q", got)
	}
}

// 启动时回到上次使用的工具（DevToys 习惯）：导航到工具页会记录，首页 / 设置页不覆盖记录，
// 记录失效（工具被移除）时回首页。
func TestRestoresLastToolOnLaunch(t *testing.T) {
	_ = platform.StoreSet(lastToolKey, "")
	a := NewApp("ux-test")
	if a.selected.Peek() != pageHome {
		t.Fatalf("without a record the app should start on home: %q", a.selected.Peek())
	}
	a.navigate("time")
	if v, _ := platform.StoreGet(lastToolKey); v != "time" {
		t.Fatalf("navigating to a tool should record it: %q", v)
	}
	a.navigate(pageSettings)
	a.navigate(pageHome)
	if v, _ := platform.StoreGet(lastToolKey); v != "time" {
		t.Fatalf("settings / home must not overwrite the record: %q", v)
	}
	b := NewApp("ux-test")
	if b.selected.Peek() != "time" {
		t.Fatalf("relaunch should restore the last tool: %q", b.selected.Peek())
	}
	_ = platform.StoreSet(lastToolKey, "no-such-tool")
	c := NewApp("ux-test")
	if c.selected.Peek() != pageHome {
		t.Fatalf("stale record should fall back to home: %q", c.selected.Peek())
	}
	_ = platform.StoreSet(lastToolKey, "")
}
