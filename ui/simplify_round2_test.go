package ui

import (
	"strings"
	"testing"

	mgo "github.com/egoist/mygo/ui"

	"github.com/lishuangquan1987/tol/internal/i18n"
	"github.com/lishuangquan1987/tol/internal/platform"
)

// 结果区超过 24 行时限高内部滚动并提供「展开全部 / 收起」，结果变化后复位。
func TestResultBlockScrollsAndExpands(t *testing.T) {
	a := NewApp("ux-test")
	a.lang.Set(i18n.ZhHans)
	a.dark.Set(false)
	a.suppressHis = true
	a.selected.Set("json")
	tt := mgo.NewTester(a.View, 1440, 1000)
	defer tt.Close()
	tr := func(key string, args ...any) string { return i18n.T(i18n.ZhHans, key, args...) }

	// 短结果原样显示：没有滚动区域与展开按钮。
	a.jsonIn.Set(`{"a":1}`)
	a.runJSON("format")
	tt.Frame()
	if tt.HasText(tr("common.expand_all")) || tt.HasText(tr("common.result_region")) {
		t.Fatalf("short result must render as-is: %s", testerTexts(tt))
	}

	// 长结果：限高滚动区域出现，高度约 24 行；「展开全部」后放开。
	a.jsonIn.Set(`{"k": [` + strings.Repeat("1,", 100) + `0]}`)
	a.runJSON("format")
	tt.Frame()
	region, ok := tt.Find(tr("common.result_region"))
	if !ok {
		t.Fatalf("long result should be clamped into a scroll region: %s", testerTexts(tt))
	}
	if region.H < 20*20 || region.H > 26*26 {
		t.Fatalf("clamped result height %.1f DIP is not about 24 lines", region.H)
	}
	if err := tt.Click(tr("common.expand_all")); err != nil {
		t.Fatalf("click expand: %v", err)
	}
	tt.Frame()
	if _, ok := tt.Find(tr("common.result_region")); ok || !tt.HasText(tr("common.collapse")) {
		t.Fatalf("expand should remove the clamp and offer collapse: %s", testerTexts(tt))
	}

	// 结果变化后复位收起。
	a.jsonIn.Set(`{"k": [` + strings.Repeat("2,", 100) + `0]}`)
	a.runJSON("format")
	tt.Frame()
	if _, ok := tt.Find(tr("common.result_region")); !ok || !tt.HasText(tr("common.expand_all")) {
		t.Fatalf("a new long result should start collapsed: %s", testerTexts(tt))
	}
}

// 顶栏只留四个控件（收藏 / 命令面板 / 语言 / 主题）：无标语、密度、版本；
// 设置页有「外观」密度开关与版本号；手机整屏菜单不再有密度按钮与版本 Tag。
func TestTopbarTrimmedSettingsCarryDensityAndVersion(t *testing.T) {
	a := NewApp("ux-test")
	a.lang.Set(i18n.ZhHans)
	a.dark.Set(false)
	a.selected.Set("json")
	tt := mgo.NewTester(a.View, 1440, 1000)
	defer tt.Close()
	tr := func(key string, args ...any) string { return i18n.T(i18n.ZhHans, key, args...) }
	tt.Frame()
	texts := testerTexts(tt)
	for _, gone := range []string{"本地优先", tr("common.density_comfortable"), tr("common.density_compact"), "vux-test", tr("common.cmd_toggle_density")} {
		if strings.Contains(texts, gone) {
			t.Fatalf("topbar must not show %q anymore: %s", gone, texts)
		}
	}
	for _, kept := range []string{tr("common.cmd_button"), "English", tr("common.theme_to_dark")} {
		if !strings.Contains(texts, kept) {
			t.Fatalf("topbar should keep %q: %s", kept, texts)
		}
	}

	// 设置页：外观卡 + 版本；Switch 切换密度并持久化。
	a.selected.Set(pageSettings)
	tt.Frame()
	texts = testerTexts(tt)
	for _, want := range []string{tr("settings.appearance_card"), tr("settings.density_label"), tr("settings.version", "ux-test")} {
		if !strings.Contains(texts, want) {
			t.Fatalf("settings page should show %q: %s", want, texts)
		}
	}
	if a.compact.Peek() {
		a.setCompact(false)
		tt.Frame()
	}
	if err := tt.Click(tr("common.density_aria")); err != nil {
		t.Fatalf("click density switch: %v", err)
	}
	tt.Frame()
	if !a.compact.Peek() {
		t.Fatalf("density switch should turn compact on")
	}
	if v, ok := platform.StoreGet("density"); !ok || v != "compact" {
		t.Fatalf("density preference not persisted: %q", v)
	}

	// 手机整屏菜单：没有密度按钮与版本 Tag，仍可打开命令面板。
	tt.Resize(390, 844)
	a.selected.Set("json")
	a.navOpen.Set(true)
	tt.Frame()
	texts = testerTexts(tt)
	if strings.Contains(texts, "vux-test") || strings.Contains(texts, tr("common.density_aria")) {
		t.Fatalf("mobile menu must not carry version tag or density toggle: %s", texts)
	}
	if !strings.Contains(texts, tr("common.cmd_button")) {
		t.Fatalf("mobile menu should still offer the command palette: %s", texts)
	}
}
