package ui

import (
	"strings"
	"testing"

	mgo "github.com/egoist/mygo/ui"

	"github.com/lishuangquan1987/tol/internal/i18n"
)

// 二维码默认只露「生成」：模板与解码是页级模式，纠错 / 配色 / Logo / 批量放进
// 高级选项；保存出口跟着预览，不再埋在 Logo 卡片里。
func TestQRDefaultGenerateAndAdvancedDisclosure(t *testing.T) {
	setupTempHomeAppData(t)
	a := NewApp("ux-test")
	a.lang.Set(i18n.ZhHans)
	a.dark.Set(false)
	a.suppressHis = true
	a.selected.Set("qr")
	a.qrIn.Set("https://lishuangquan1987.github.io/tol/")
	a.runQRNow(false)
	tt := mgo.NewTester(a.View, 1440, 900)
	defer tt.Close()
	tr := func(key string, args ...any) string { return i18n.T(i18n.ZhHans, key, args...) }
	tt.Frame()

	if !tt.HasText(tr("qr.mode_generate")) || !tt.HasText(tr("qr.mode_template")) || !tt.HasText(tr("qr.mode_decode")) {
		t.Fatalf("QR modes should be visible: %s", testerTexts(tt))
	}
	for _, gone := range []string{"qr.template_kind", "qr.level", "qr.logo_pick", "qr.batch_zip"} {
		if tt.HasText(tr(gone)) {
			t.Fatalf("secondary QR control %s should start hidden: %s", gone, testerTexts(tt))
		}
	}
	if _, ok := tt.AccessByRole(mgo.RoleImage, tr("qr.preview_title")); !ok {
		t.Fatalf("QR preview should be visible by default: %s", testerTexts(tt))
	}
	for _, label := range []string{"qr.save_png", "qr.save_svg"} {
		if _, ok := tt.AccessByRole(mgo.RoleButton, tr(label)); !ok {
			t.Fatalf("save action %s should sit next to the preview: %s", label, testerTexts(tt))
		}
	}
	if !tt.HasText(tr("common.advanced")) {
		t.Fatalf("advanced options entry missing: %s", testerTexts(tt))
	}
	if err := tt.Click(tr("common.advanced")); err != nil {
		t.Fatalf("open QR advanced options: %v", err)
	}
	tt.Frame()
	for _, shown := range []string{"qr.level", "qr.logo_pick", "qr.batch_zip"} {
		if !tt.HasText(tr(shown)) {
			t.Fatalf("open QR advanced options should reveal %s: %s", shown, testerTexts(tt))
		}
	}

	// 模板是独立模式：主输入消失、模板字段出现。
	if err := tt.Click(tr("qr.mode_template")); err != nil {
		t.Fatalf("switch to QR template mode: %v", err)
	}
	tt.Frame()
	if !tt.HasText(tr("qr.template_kind")) {
		t.Fatalf("template mode should show its form: %s", testerTexts(tt))
	}
	// 解码模式同样只露自己的输入。
	if err := tt.Click(tr("qr.mode_decode")); err != nil {
		t.Fatalf("switch to QR decode mode: %v", err)
	}
	tt.Frame()
	if !tt.HasText(tr("qr.decode_btn")) {
		t.Fatalf("decode mode should show its own controls: %s", testerTexts(tt))
	}
}

// 时间戳：逐格式复制紧跟主结果，多时区配置收进「高级选项」。
func TestTimeQuickCopyBeforeCollapsedTimeZones(t *testing.T) {
	setupTempHomeAppData(t)
	a := NewApp("ux-test")
	a.lang.Set(i18n.ZhHans)
	a.dark.Set(false)
	a.suppressHis = true
	a.selected.Set("time")
	a.timeIn.Set(sampleTime)
	a.runTimeAll()
	a.runTimeZones()
	tt := mgo.NewTester(a.View, 1440, 900)
	defer tt.Close()
	tr := func(key string, args ...any) string { return i18n.T(i18n.ZhHans, key, args...) }
	tt.Frame()

	if !tt.HasText(tr("time.zone_card")) {
		t.Fatalf("time zone advanced options entry missing: %s", testerTexts(tt))
	}
	if tt.HasText(tr("time.zone_btn")) {
		t.Fatalf("time zone controls should start collapsed: %s", testerTexts(tt))
	}
	quick, okQuick := tt.Find(tr("time.quick_title"))
	adv, okAdv := tt.Find(tr("time.zone_card"))
	if !okQuick || !okAdv || quick.Y >= adv.Y {
		t.Fatalf("quick copy card should come before time zone options: quick=%+v ok=%v adv=%+v ok=%v texts=%s", quick, okQuick, adv, okAdv, testerTexts(tt))
	}
	// 逐格式复制在首屏更靠前，时区折叠在它下面；测试先滚到可见位置再点击。
	tt.Scroll(mgo.Point{X: 700, Y: 400}, 0, 900)
	tt.Frame()
	if err := tt.Click(tr("time.zone_card")); err != nil {
		t.Fatalf("open time zone advanced options: %v", err)
	}
	tt.Frame()
	if !tt.HasText(tr("time.zone_btn")) || !tt.HasText(tr("time.zone_result")) {
		t.Fatalf("expanded time zone panel should expose its controls: %s", testerTexts(tt))
	}
}

// GitHub 桌面端默认进入最常用的链接转换；仓库下载与镜像 / hosts 工具各自独立成层。
func TestGitHubStartsOnLinkConverterTab(t *testing.T) {
	setupTempGhAppData(t)
	a := NewApp("ux-test")
	a.lang.Set(i18n.ZhHans)
	a.dark.Set(false)
	a.suppressHis = true
	a.selected.Set("github")
	tt := mgo.NewTester(a.View, 1440, 900)
	defer tt.Close()
	tr := func(key string, args ...any) string { return i18n.T(i18n.ZhHans, key, args...) }
	tt.Frame()

	if !tt.HasText(tr("gh.mirrors_result")) {
		t.Fatalf("link conversion should be the default GitHub tab: %s", testerTexts(tt))
	}
	if tt.HasText(tr("gh.browse_title")) || tt.HasText(tr("gh.speed_title")) {
		t.Fatalf("other GitHub tasks should not be on the first screen: %s", testerTexts(tt))
	}
	if err := tt.Click(tr("gh.tab_repo")); err != nil {
		t.Fatalf("switch to GitHub repo tab: %v", err)
	}
	tt.Frame()
	if !tt.HasText(tr("gh.browse_title")) || tt.HasText(tr("gh.mirrors_result")) {
		t.Fatalf("repo tab should show only repository search: %s", testerTexts(tt))
	}
	if err := tt.Click(tr("gh.tab_more")); err != nil {
		t.Fatalf("switch to GitHub more tab: %v", err)
	}
	tt.Frame()
	if !tt.HasText(tr("gh.speed_title")) || !tt.HasText(tr("gh.hosts_title")) {
		t.Fatalf("more tab should hold mirror speed and hosts tools: %s", testerTexts(tt))
	}
	// 首屏标签仍可回到链接转换。
	if err := tt.Click(tr("gh.tab_link")); err != nil {
		t.Fatalf("switch back to GitHub link tab: %v", err)
	}
	tt.Frame()
	if !tt.HasText(tr("gh.mirrors_result")) || strings.Contains(testerTexts(tt), tr("gh.browse_title")) {
		t.Fatalf("link tab should restore the default view: %s", testerTexts(tt))
	}
}

// 空 JSON 输入显式运行不应弹出语法错误；只保持安静的空结果。
func TestJSONEmptyRunStaysQuiet(t *testing.T) {
	a := newJSONTestApp()
	a.jsonIn.Set("")
	a.runJSON("validate")
	if a.jsonOp.Peek() != "validate" || a.jsonOut.Peek() != "" || a.jsonErr.Peek() != "" || a.jsonErrCtx.Peek() != nil {
		t.Fatalf("empty JSON run should stay quiet: op=%q out=%q err=%q ctx=%v", a.jsonOp.Peek(), a.jsonOut.Peek(), a.jsonErr.Peek(), a.jsonErrCtx.Peek())
	}
}
