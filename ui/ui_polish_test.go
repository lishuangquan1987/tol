package ui

import (
	"strings"
	"testing"

	mgo "github.com/egoist/mygo/ui"

	"github.com/lishuangquan1987/tol/internal/i18n"
)

// 铺满页的结果区在没有输入时统一显示居中空状态（ant.Empty：图标 + 一句引导），
// 中英文都要有——不再有留白或一行孤零零的灰字。
func TestFillPagesShowCenteredEmptyState(t *testing.T) {
	cases := []struct{ id, key string }{
		{"json", "json.empty_hint"},
		{"escape", "escape.empty_hint"},
		{"convert", "convert.empty_hint"},
		{"text", "text.empty_hint"},
		{"diff", "diff.empty_hint"},
		{"regex", "regex.empty_hint"},
		{"jwt", "jwt.empty_hint"},
		{"cert", "cert.empty_hint"},
		{"compose", "compose.empty_hint"},
	}
	for _, lang := range []i18n.Lang{i18n.ZhHans, i18n.En} {
		for _, c := range cases {
			a := NewApp("ux-test")
			a.lang.Set(lang)
			a.dark.Set(false)
			a.suppressHis = true
			a.selected.Set(c.id)
			tt := mgo.NewTester(a.View, 1440, 900)
			tt.Frame()
			want := i18n.T(lang, c.key)
			if !tt.HasText(want) {
				texts := strings.Join(tt.Texts(), " | ")
				tt.Close()
				t.Fatalf("%s (%s): missing empty-state hint %q; texts=%s", c.id, lang, c.key, texts)
			}
			tt.Close()
		}
	}
}

// 手机端 JSON 操作选择器用全量下拉（与转义 / 转换 / 文本页一致）：选中即执行，
// 「示例 / 清空 / 运行」单独成行，不再把「运行」挤到下一行单独一个按钮。
func TestJSONMobileUsesAllOpsSelect(t *testing.T) {
	a := NewApp("ux-test")
	a.lang.Set(i18n.ZhHans)
	a.dark.Set(false)
	a.suppressHis = true
	a.selected.Set("json")
	tt := mgo.NewTester(a.View, 390, 844)
	defer tt.Close()
	tr := func(key string, args ...any) string { return i18n.T(i18n.ZhHans, key, args...) }

	a.jsonIn.Set(`{"b":2,"a":1}`)
	tt.Frame()
	if !tt.HasText(tr("json.format")) {
		t.Fatalf("mobile JSON should show the all-ops select with the current op: %s", strings.Join(tt.Texts(), " | "))
	}
	if tt.HasText(tr("common.more")) || tt.HasText(tr("json.validate")) {
		t.Fatalf("mobile JSON should not keep the desktop mode segments: %s", strings.Join(tt.Texts(), " | "))
	}
	// 打开下拉 → 选「压缩」→ 立即执行，并同步到下拉当前项。
	if err := tt.Click(tr("json.format")); err != nil {
		t.Fatalf("open mobile JSON op select: %v", err)
	}
	tt.Frame()
	if err := tt.Click(tr("json.minify")); err != nil {
		t.Fatalf("choose minify in mobile op select: %v", err)
	}
	tt.Frame()
	if a.lastJSONOp != "minify" || a.jsonOpAll.Peek() != "minify" || a.jsonOut.Peek() != `{"b":2,"a":1}` {
		t.Fatalf("mobile op select should run minify: op=%q all=%q out=%q", a.lastJSONOp, a.jsonOpAll.Peek(), a.jsonOut.Peek())
	}
	// 清空回到默认「格式化」。
	a.clearJSON()
	tt.Frame()
	if a.jsonOpAll.Peek() != "format" || !tt.HasText(tr("json.format")) {
		t.Fatalf("clear should reset the mobile op select to format: %q", a.jsonOpAll.Peek())
	}
}

// 手机窄屏下多 tab 的结果页使用短标签，三个 tab 都完整可见；桌面保持完整说明文字。
func TestResultTabsUseShortLabelsOnMobile(t *testing.T) {
	check := func(page string, mobileWant, desktopWant []string) {
		a := NewApp("ux-test")
		a.lang.Set(i18n.En)
		a.dark.Set(false)
		a.suppressHis = true
		a.selected.Set(page)
		tt := mgo.NewTester(a.View, 1440, 900)
		tt.Frame()
		for _, s := range desktopWant {
			if !tt.HasText(s) {
				tt.Close()
				t.Fatalf("%s desktop: missing tab %q", page, s)
			}
		}
		tt.Close()
		tt = mgo.NewTester(a.View, 390, 844)
		tt.Frame()
		for _, s := range mobileWant {
			if !tt.HasText(s) {
				tt.Close()
				t.Fatalf("%s mobile: missing short tab %q", page, s)
			}
		}
		// 手机上不再渲染桌面版的长标签（短标签替换生效，而不是两套并存）。
		for _, s := range desktopWant {
			if tt.HasText(s) {
				tt.Close()
				t.Fatalf("%s mobile: long desktop tab label %q should be replaced by its short form", page, s)
			}
		}
		tt.Close()
	}
	check("diff", []string{i18n.T(i18n.En, "diff.visual_short"), i18n.T(i18n.En, "diff.lines_short")},
		[]string{i18n.T(i18n.En, "diff.visual_title"), i18n.T(i18n.En, "diff.lines_title")})
	check("regex", []string{i18n.T(i18n.En, "regex.code_short"), i18n.T(i18n.En, "regex.presets_short")},
		[]string{i18n.T(i18n.En, "regex.code_title"), i18n.T(i18n.En, "regex.presets_title")})
	check("json", []string{i18n.T(i18n.En, "json.compare_short")},
		[]string{i18n.T(i18n.En, "json.compare_label")})
}
