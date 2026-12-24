package ui

import (
	"context"
	"strings"
	"testing"
	"time"

	mygo "github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	mgo "github.com/egoist/mygo/ui"

	"github.com/lishuangquan1987/tol/internal/i18n"
	"github.com/lishuangquan1987/tol/internal/platform"
	"github.com/lishuangquan1987/tol/internal/tools/certx"
	"github.com/lishuangquan1987/tol/internal/tools/hashx"
	"github.com/lishuangquan1987/tol/internal/tools/vaultx"
)

func auditTr(lang i18n.Lang) func(string, ...any) string {
	return func(key string, args ...any) string { return i18n.T(lang, key, args...) }
}

func auditAdvance(tt *mgo.Tester) {
	for i := 0; i < 6; i++ {
		tt.Advance(100 * time.Millisecond)
		tt.Frame()
	}
}

// 英文手机的长结果标题单独占一行，动作在下方成组右对齐；不能把标题挤到
// 操作按钮后面或把两个操作拆成两行（第二轮复核发现的 resultHeader 回归）。
func TestResultHeaderKeepsTitleAboveActionsOnMobile(t *testing.T) {
	setupTempHomeAppData(t)
	a := NewApp("ux-test")
	a.lang.Set(i18n.En)
	a.suppressHis = true
	tr := auditTr(i18n.En)
	a.selected.Set("convert")
	tt := mgo.NewTester(a.View, 390, 844)
	defer tt.Close()
	tt.Frame()
	if err := tt.Click(tr("common.fill_sample")); err != nil {
		t.Fatalf("fill sample: %v", err)
	}
	auditAdvance(tt)
	titleRect, ok := tt.Find(tr("common.result_op", tr("convert.to_yaml")))
	if !ok {
		t.Fatalf("result title not found: %s", testerTexts(tt))
	}
	copyRect, ok := tt.Find(tr("common.copy_result"))
	if !ok {
		t.Fatalf("copy result not found: %s", testerTexts(tt))
	}
	applyRect, ok := tt.Find(tr("convert.apply_input"))
	if !ok {
		t.Fatalf("apply input not found: %s", testerTexts(tt))
	}
	if copyRect.Y < titleRect.Y+titleRect.H-1 {
		t.Fatalf("actions rendered above the title: title=%+v copy=%+v", titleRect, copyRect)
	}
	if diff := copyRect.Y - applyRect.Y; diff > 4 || diff < -4 {
		t.Fatalf("result actions should share one row: copy=%+v apply=%+v", copyRect, applyRect)
	}
	for _, r := range []mgo.Rect{titleRect, copyRect, applyRect} {
		if r.X < 0 || r.X+r.W > 390.5 {
			t.Fatalf("result header overflows 390 viewport: %+v", r)
		}
	}
}

// 960 DIP 窄桌面仍走双栏布局，但结果栏比手机内容区还窄；结果标题与动作也必须保持
// 标题在上、按钮成组在下（第一轮只修 mobile 分支时这里仍会把标题挤到按钮后面）。
func TestResultHeaderStaysOrderedAtNarrowDesktop(t *testing.T) {
	setupTempHomeAppData(t)
	a := NewApp("ux-test")
	a.lang.Set(i18n.En)
	a.suppressHis = true
	tr := auditTr(i18n.En)
	a.selected.Set("convert")
	tt := mgo.NewTester(a.View, 960, 800)
	defer tt.Close()
	tt.Frame()
	if a.isMobile() {
		t.Fatal("960 DIP should remain the desktop two-pane layout")
	}
	if err := tt.Click(tr("common.fill_sample")); err != nil {
		t.Fatalf("fill sample: %v", err)
	}
	auditAdvance(tt)
	titleRect, ok := tt.Find(tr("common.result_op", tr("convert.to_yaml")))
	if !ok {
		t.Fatalf("result title not found: %s", testerTexts(tt))
	}
	copyRect, ok := tt.Find(tr("common.copy_result"))
	if !ok {
		t.Fatalf("copy result not found: %s", testerTexts(tt))
	}
	applyRect, ok := tt.Find(tr("convert.apply_input"))
	if !ok {
		t.Fatalf("apply input not found: %s", testerTexts(tt))
	}
	if copyRect.Y < titleRect.Y+titleRect.H-1 {
		t.Fatalf("narrow desktop actions rendered above the title: title=%+v copy=%+v", titleRect, copyRect)
	}
	if diff := copyRect.Y - applyRect.Y; diff > 4 || diff < -4 {
		t.Fatalf("narrow desktop result actions should share one row: copy=%+v apply=%+v", copyRect, applyRect)
	}
	for _, r := range []mgo.Rect{titleRect, copyRect, applyRect} {
		if r.X < 480 || r.X+r.W > 960.5 {
			t.Fatalf("narrow desktop result header should stay inside the right pane: %+v", r)
		}
	}
}

// 九处工作台左右栏的栏名必须顶端对齐。resultHeader 在窄桌面占两行时，若栏头
// 仍用 Align(End)，「输入文本」会被压到动作行（比「解析结果」低一行），且填入
// 示例后才下移；这里覆盖 cert 在 1440 / 960 下的填充态，并在填入示例前后核对
// 左栏标题位置不变、填充后与右栏结果标题同顶。
func TestWorkbenchLeftTitleTopAlignedWithResultHeader(t *testing.T) {
	setupTempHomeAppData(t)
	tr := auditTr(i18n.En)
	for _, width := range []int{1440, 960} {
		a := NewApp("ux-test")
		a.lang.Set(i18n.En)
		a.suppressHis = true
		a.selected.Set("cert")
		tt := mgo.NewTester(a.View, float32(width), 900)
		tt.Frame()
		before, ok := tt.Find(tr("workbench.input"))
		if !ok {
			tt.Close()
			t.Fatalf("width %d: left pane title not found: %s", width, testerTexts(tt))
		}
		// 用动作层直接填入示例，避免无头 Linux 缺字体时「Load sample」按钮中点
		// 无法命中的环境问题；本用例断言的是栏头几何，不是按钮点击。
		a.certIn.Set(certx.Sample())
		a.runCert(false)
		tt.Frame()
		auditAdvance(tt)
		left, ok := tt.Find(tr("workbench.input"))
		if !ok {
			tt.Close()
			t.Fatalf("width %d: left pane title missing after fill: %s", width, testerTexts(tt))
		}
		result, ok := tt.Find(tr("cert.result_title"))
		if !ok {
			tt.Close()
			t.Fatalf("width %d: cert result title not found: %s", width, testerTexts(tt))
		}
		if dy := left.Y - before.Y; dy > 1.5 || dy < -1.5 {
			tt.Close()
			t.Fatalf("width %d: left pane title moved %.1f DIP after result appeared (before=%+v after=%+v)", width, dy, before, left)
		}
		if dy := left.Y - result.Y; dy > 2 || dy < -2 {
			tt.Close()
			t.Fatalf("width %d: input and result titles are not top aligned: input=%+v result=%+v", width, left, result)
		}
		tt.Close()
	}
}

// 英文手机 diff 工具条应保持两行（选项行 + 动作行），而不是让右侧每个按钮各占一行。
func TestMobileDiffToolbarGroupsActions(t *testing.T) {
	setupTempHomeAppData(t)
	a := NewApp("ux-test")
	a.lang.Set(i18n.En)
	a.suppressHis = true
	tr := auditTr(i18n.En)
	a.selected.Set("diff")
	tt := mgo.NewTester(a.View, 390, 844)
	defer tt.Close()
	tt.Frame()
	if err := tt.Click(tr("common.fill_sample")); err != nil {
		t.Fatalf("fill sample: %v", err)
	}
	auditAdvance(tt)
	swapRect, ok := tt.Find(tr("diff.swap"))
	if !ok {
		t.Fatalf("swap action not found: %s", testerTexts(tt))
	}
	compareRect, ok := tt.Find(tr("diff.run"))
	if !ok {
		t.Fatalf("compare action not found: %s", testerTexts(tt))
	}
	if diff := swapRect.Y - compareRect.Y; diff > 4 || diff < -4 {
		t.Fatalf("diff actions should share one row: swap=%+v compare=%+v", swapRect, compareRect)
	}
	for _, label := range []string{tr("diff.swap"), tr("common.fill_sample"), tr("common.clear"), tr("diff.run")} {
		r, ok := tt.Find(label)
		if !ok {
			t.Fatalf("diff toolbar action %q not found", label)
		}
		if r.X < 0 || r.X+r.W > 390.5 {
			t.Fatalf("diff toolbar action %q overflows viewport: %+v", label, r)
		}
	}
}

// 英文单位标签在常规与 compact 密度下都不得折行（Space(28) 曾让长单位名两行）。
func TestUnitLabelsStaySingleLineInEnglish(t *testing.T) {
	setupTempHomeAppData(t)
	tr := auditTr(i18n.En)
	for _, compact := range []bool{false, true} {
		a := NewApp("ux-test")
		a.lang.Set(i18n.En)
		a.suppressHis = true
		a.compact.Set(compact)
		a.selected.Set("unit")
		tt := mgo.NewTester(a.View, 1440, 900)
		tt.Frame()
		if err := tt.Click(tr("common.fill_sample")); err != nil {
			tt.Close()
			t.Fatalf("fill unit sample (compact=%v): %v", compact, err)
		}
		auditAdvance(tt)
		tt.Frame()
		for _, key := range []string{"unit.len.cm", "unit.len.mm", "unit.len.nmi"} {
			r, ok := tt.Find(tr(key))
			if !ok {
				tt.Close()
				t.Fatalf("unit label %q not found (compact=%v)", tr(key), compact)
			}
			if r.H > 26 {
				tt.Close()
				t.Fatalf("unit label %q wraps to multiple lines (compact=%v): %+v", tr(key), compact, r)
			}
		}
		tt.Close()
	}
}

// QR 预览改为原生位图后，标题与图之间只应有 section 的紧凑间距，且 PNG 缺失时
// “保存 PNG”单独置灰，不再与 SVG 共用一个可用态。
func TestQRPreviewGapAndSaveStates(t *testing.T) {
	setupTempHomeAppData(t)
	a := NewApp("ux-test")
	a.lang.Set(i18n.ZhHans)
	a.suppressHis = true
	tr := auditTr(i18n.ZhHans)
	a.selected.Set("qr")
	a.qrIn.Set("https://lishuangquan1987.github.io/tol/")
	a.runQRNow(false)
	tt := mgo.NewTester(a.View, 1440, 900)
	defer tt.Close()
	tt.Frame()
	titleRect, ok := tt.Find(tr("qr.preview_title"))
	if !ok {
		t.Fatalf("preview title not found: %s", testerTexts(tt))
	}
	img, ok := tt.AccessByRole(mgo.RoleImage, tr("qr.preview_title"))
	if !ok {
		t.Fatalf("preview image missing accessible name: %s", testerTexts(tt))
	}
	if gap := img.Bounds.Y - (titleRect.Y + titleRect.H); gap < -1 || gap > 16 {
		t.Fatalf("preview image has too much space under its title: gap=%.1f title=%+v image=%+v", gap, titleRect, img.Bounds)
	}
	if img.Bounds.H > 226 || img.Bounds.W > 226 {
		t.Fatalf("preview image should be a compact 224 DIP square, got %+v", img.Bounds)
	}

	a.qrPNG = nil
	a.qrPNGFor = ""
	a.qrPNGSig.Set(a.qrPNGSig.Peek() + 1)
	tt.Frame()
	png, ok := tt.AccessByRole(mgo.RoleButton, tr("qr.save_png"))
	if !ok || !png.Disabled {
		t.Fatalf("save PNG should be disabled when PNG data is missing: ok=%v %+v", ok, png)
	}
	svg, ok := tt.AccessByRole(mgo.RoleButton, tr("qr.save_svg"))
	if !ok || svg.Disabled {
		t.Fatalf("save SVG should stay enabled when SVG output exists: ok=%v %+v", ok, svg)
	}
}

// URL 参数表的 key / value 在 390 宽页面中各自占整行，不能再并排挤到约 150 DIP。
func TestURLParamsInputsFullWidthOnMobile(t *testing.T) {
	setupTempHomeAppData(t)
	a := NewApp("ux-test")
	a.lang.Set(i18n.ZhHans)
	a.suppressHis = true
	tr := auditTr(i18n.ZhHans)
	a.selected.Set("urlparams")
	tt := mgo.NewTester(a.View, 390, 844)
	defer tt.Close()
	tt.Frame()
	if err := tt.Click(tr("common.fill_sample")); err != nil {
		t.Fatalf("fill URL params sample: %v", err)
	}
	auditAdvance(tt)
	for _, name := range []string{tr("escape.query_key"), tr("escape.query_val")} {
		count := 0
		for _, in := range tt.AccessAll() {
			if in.Name != name {
				continue
			}
			count++
			if in.Bounds.W < 280 {
				t.Fatalf("query field %q too narrow on mobile: %+v", name, in.Bounds)
			}
			if in.Bounds.X < 0 || in.Bounds.X+in.Bounds.W > 390.5 {
				t.Fatalf("query field %q overflows mobile viewport: %+v", name, in.Bounds)
			}
		}
		if count == 0 {
			t.Fatalf("query field %q not found in access tree", name)
		}
	}
}

// 错误用 RoleAlert，运行中 / 完成状态用 RoleStatus（MyGo 的 live region 播报来源）。
func TestErrorAlertAndAsyncStatusExposeLiveRoles(t *testing.T) {
	setupTempHomeAppData(t)
	a := NewApp("ux-test")
	a.lang.Set(i18n.ZhHans)
	a.suppressHis = true
	tr := auditTr(i18n.ZhHans)
	a.selected.Set("json")
	a.jsonErr.Set("boom")
	tt := mgo.NewTester(a.View, 1200, 900)
	hasAlert := false
	tt.Frame()
	for _, in := range tt.AccessAll() {
		if in.Role == mgo.RoleAlert {
			hasAlert = true
			break
		}
	}
	if !hasAlert {
		t.Fatalf("errorAlert has no RoleAlert live region: %s", testerTexts(tt))
	}
	tt.Close()

	b := NewApp("ux-test")
	b.lang.Set(i18n.ZhHans)
	b.suppressHis = true
	b.selected.Set("netscan")
	b.netscan.sweepStatus = "done"
	b.netscan.portStatus = "done"
	tt2 := mgo.NewTester(b.View, 1200, 900)
	defer tt2.Close()
	tt2.Frame()
	statusSeen := false
	for _, in := range tt2.AccessAll() {
		if in.Role == mgo.RoleStatus {
			statusSeen = true
			break
		}
	}
	if !statusSeen || !tt2.HasText(tr("netscan.alive.done")) {
		t.Fatalf("netscan done status missing RoleStatus / text: role=%v text=%s", statusSeen, testerTexts(tt2))
	}
}

// GitHub 测速、hosts 拉取、OCR 下载进度与钉图文字识别不是 Alert / Spinner，而是
// 直接绘制段落；它们的状态与失败原因同样必须是 live region。
func TestParagraphAsyncStatusExposesLiveRoles(t *testing.T) {
	setupTempHomeAppData(t)
	hasRoleText := func(tt *mgo.Tester, role mgo.AccessRole, part string) bool {
		for _, in := range tt.AccessAll() {
			if in.Role == role && strings.Contains(in.Name, part) {
				return true
			}
		}
		return false
	}

	a := NewApp("ux-test")
	a.lang.Set(i18n.En)
	a.suppressHis = true
	a.selected.Set("github")
	a.ghSpeedRunning.Set(true)
	tt := mgo.NewTester(a.View, 1440, 900)
	tt.Frame()
	if err := tt.Click(i18n.T(i18n.En, "gh.tab_more")); err != nil {
		t.Fatalf("open GitHub more tab: %v", err)
	}
	tt.Frame()
	msg := i18n.T(i18n.En, "gh.speed_running")
	if !hasRoleText(tt, mgo.RoleStatus, msg) {
		t.Fatalf("GitHub speed progress paragraph lacks RoleStatus %q: %s", msg, testerTexts(tt))
	}
	a.ghSpeedRunning.Set(false)
	a.ghSpeedErr.Set("speed network failed")
	tt.Frame()
	if !hasRoleText(tt, mgo.RoleAlert, "speed network failed") {
		t.Fatalf("GitHub speed error paragraph lacks RoleAlert: %s", testerTexts(tt))
	}
	tt.Close()

	// OCR 设置卡本身只在 Windows 桌面开放；Linux / Web 构建没有该卡片，跳过 OCR 状态段。
	if platform.OCRSupported() {
		b := NewApp("ux-test")
		b.lang.Set(i18n.En)
		b.suppressHis = true
		b.selected.Set("settings")
		tt2 := mgo.NewTester(b.View, 1440, 1000)
		defer tt2.Close()
		tt2.Frame()
		c := b.ocrCtl()
		c.jobKind = ocrJobInstallerDownload
		c.jobPercent = 42
		c.rev.Set(c.rev.Peek() + 1)
		tt2.Frame()
		progress := i18n.T(i18n.En, "ocr.progress", 42, ocrSpeedText(c.jobBPS))
		if !hasRoleText(tt2, mgo.RoleStatus, progress) {
			t.Fatalf("OCR progress paragraph lacks RoleStatus %q: %s", progress, testerTexts(tt2))
		}
	}
}

// 取消反查后仍保持 running / aborting，直到在途回调到家；期间不能显示成可点击但
// 又被 crackBusy 静默吞掉的状态。回调后清除吸收 stale 结果。
func TestCancelCrackKeepsBusyStateUntilCallback(t *testing.T) {
	oldHook := postUIHook
	oldLocal := crackLocalAPI
	defer func() {
		postUIHook = oldHook
		crackLocalAPI = oldLocal
	}()
	queue := make(chan func(), 4)
	postUIHook = func(fn func()) { queue <- fn }
	started := make(chan struct{}, 1)
	canceled := make(chan struct{}, 1)
	crackLocalAPI = func(ctx context.Context, raw string, modes []hashx.CrackMode) (string, hashx.CrackStatus, error) {
		started <- struct{}{}
		<-ctx.Done()
		canceled <- struct{}{}
		return "", hashx.CrackBudget, nil
	}
	a := newCrackTestApp(i18n.ZhHans)
	a.crackIn.Set(testMD5Password)
	a.runCrack()
	waitCrackStart(t, started)
	a.cancelCrack()
	if !a.crackRunning.Peek() || !a.crackBusy || !a.crackAbortingSignal().Peek() {
		t.Fatalf("after cancel: busy=%v running=%v aborting=%v", a.crackBusy, a.crackRunning.Peek(), a.crackAbortingSignal().Peek())
	}
	select {
	case <-canceled:
	case <-time.After(2 * time.Second):
		t.Fatal("cancelCrack did not cancel local context")
	}
	// 仍在途：再点一次开始不能进入新查询。
	a.runCrack()
	cb := waitCrackCallback(t, queue)
	cb()
	if a.crackBusy || a.crackRunning.Peek() || a.crackAbortingSignal().Peek() || a.crackOut.Peek() != "" {
		t.Fatalf("stale callback should clear running/aborting without result: busy=%v running=%v aborting=%v out=%q",
			a.crackBusy, a.crackRunning.Peek(), a.crackAbortingSignal().Peek(), a.crackOut.Peek())
	}
}

// 无本地密码箱时从 TOL 备份首屏恢复：错口令留在卡片，正确口令直接解锁并持久化；
// 同时覆盖导入卡片与新增表单的互斥关系。
func TestVaultRestoreFromBackupWithoutVault(t *testing.T) {
	setupTempVaultConfig(t)
	tr := auditTr(i18n.ZhHans)
	backup, err := vaultx.Encode("backup-pass", []vaultx.Entry{{
		Title: "GitHub", Username: "alice", Password: "s3cret", URL: "https://github.com/",
	}})
	if err != nil {
		t.Fatalf("encode backup: %v", err)
	}
	if platform.VaultExists() {
		t.Fatal("test path unexpectedly has a vault before restore")
	}
	a := NewApp("ux-test")
	a.lang.Set(i18n.ZhHans)
	a.suppressHis = true
	a.selected.Set("vault")
	tt := mgo.NewTester(a.View, 1440, 1500)
	defer tt.Close()
	tt.Frame()
	if !tt.HasText(tr("vault.restore")) {
		t.Fatalf("create screen should offer backup restore: %s", testerTexts(tt))
	}
	if err := tt.Click(tr("vault.restore")); err != nil {
		t.Fatalf("click restore: %v", err)
	}
	tt.Frame()
	if !a.vaultImportOpen.Peek() || !tt.HasText(tr("vault.restore_card")) {
		t.Fatalf("restore card should open: open=%v %s", a.vaultImportOpen.Peek(), testerTexts(tt))
	}
	a.vaultImportData = backup
	a.vaultImportName = "tol-vault-test.enc"
	a.vaultImportPass.Set("wrong-pass")
	a.vaultUiRev.Set(a.vaultUiRev.Peek() + 1)
	tt.Frame()
	if err := tt.Click(tr("vault.import_do_aria")); err != nil {
		t.Fatalf("click import wrong pass: %v", err)
	}
	tt.Frame()
	if a.vaultUnlocked || platform.VaultExists() || a.vaultImportErrRaw == nil {
		t.Fatalf("wrong pass must not create/unlock: unlocked=%v exists=%v err=%v", a.vaultUnlocked, platform.VaultExists(), a.vaultImportErrRaw)
	}
	a.vaultImportPass.Set("backup-pass")
	tt.Frame()
	if err := tt.Click(tr("vault.import_do_aria")); err != nil {
		t.Fatalf("click import right pass: %v", err)
	}
	tt.Frame()
	if !a.vaultUnlocked || a.vaultPass != "backup-pass" || a.vaultPassIn.Peek() != "" || len(a.vaultEntries) != 1 {
		t.Fatalf("restore did not unlock: unlocked=%v pass=%q entries=%d err=%v", a.vaultUnlocked, a.vaultPass, len(a.vaultEntries), a.vaultImportErrRaw)
	}
	entries, err := platform.VaultLoad("backup-pass")
	if err != nil || len(entries) != 1 || entries[0].Username != "alice" || entries[0].Password != "s3cret" {
		t.Fatalf("restored vault file = %#v err=%v", entries, err)
	}
	if !tt.HasText(tr("vault.import_summary", 1, 0, 0)) {
		t.Fatalf("restore summary missing: %s", testerTexts(tt))
	}
	a.vaultLock()
	tt.Frame()
	a.vaultPassIn.Set("backup-pass")
	a.vaultUnlock()
	tt.Frame()
	if !a.vaultUnlocked || len(a.vaultEntries) != 1 {
		t.Fatalf("unlock after restart-like relock failed: unlocked=%v n=%d err=%q", a.vaultUnlocked, len(a.vaultEntries), a.vaultErr.Peek())
	}
	a.vaultToggleImport()
	if !a.vaultImportOpen.Peek() {
		t.Fatal("vaultToggleImport should open import")
	}
	a.vaultOpenForm("")
	tt.Frame()
	if a.vaultImportOpen.Peek() || !a.vaultFormOpen.Peek() || !tt.HasText(tr("vault.add")) {
		t.Fatalf("opening add form must close import card: import=%v form=%v", a.vaultImportOpen.Peek(), a.vaultFormOpen.Peek())
	}
	a.vaultCloseForm()
	a.vaultOpenForm("")
	a.vaultToggleImport()
	tt.Frame()
	if !a.vaultImportOpen.Peek() || a.vaultFormOpen.Peek() {
		t.Fatalf("opening import must close add form: import=%v form=%v", a.vaultImportOpen.Peek(), a.vaultFormOpen.Peek())
	}
}

// 开始快捷键录制后，状态行必须通过 signal 立即变成“录制中”，不能仍声称旧快捷键生效。
func TestHotkeyRecordingStatusRefreshesOnSignal(t *testing.T) {
	setupTempHomeAppData(t)
	oldReg, oldUnreg := registerGlobalHotkey, unregisterGlobalHotkey
	registerGlobalHotkey = func(string, mygo.GlobalShortcutOptions, func()) error { return nil }
	unregisterGlobalHotkey = func(string) {}
	defer func() {
		registerGlobalHotkey, unregisterGlobalHotkey = oldReg, oldUnreg
	}()
	a := NewApp("ux-test")
	a.lang.Set(i18n.ZhHans)
	a.suppressHis = true
	tr := auditTr(i18n.ZhHans)
	shot, _ := mgo.ParseKeyShortcut(defaultShotHotkey)
	a.shotKeySig.Set(shot)
	a.shotKeyErr.Set("")
	a.selected.Set("settings")
	tt := mgo.NewTester(a.View, 1440, 1400)
	defer tt.Close()
	tt.Frame()
	if !tt.HasText(tr("settings.hotkey_status_active")) {
		t.Fatalf("baseline hotkey status should be active: %s", testerTexts(tt))
	}
	a.onHotkeyRecordingSlot("shot", true)
	tt.Frame()
	if !tt.HasText(tr("settings.hotkey_status_recording")) {
		t.Fatalf("recording status did not refresh after signal: %s", testerTexts(tt))
	}
	a.onHotkeyRecordingSlot("shot", false)
	tt.Frame()
	if tt.HasText(tr("settings.hotkey_status_recording")) || !tt.HasText(tr("settings.hotkey_status_active")) {
		t.Fatalf("status did not return to active after recording: %s", testerTexts(tt))
	}
	if strings.TrimSpace(a.shotKeySig.Peek().Accelerator()) == "" {
		t.Fatal("shot shortcut should remain bound after recording")
	}
}

// 手机端选择 / 执行“查找与替换”后，顶部操作下拉必须显示同一操作，且面板可再次
// 点“查找与替换”收起（此前 textOp==replace 强制展开且下拉仍是上一个操作）。
func TestTextReplaceModeSyncsMobileSelectorAndPanel(t *testing.T) {
	setupTempHomeAppData(t)
	a := NewApp("ux-test")
	a.lang.Set(i18n.ZhHans)
	a.suppressHis = true
	tr := auditTr(i18n.ZhHans)
	a.selected.Set("text")
	tt := mgo.NewTester(a.View, 390, 844)
	defer tt.Close()
	tt.Frame()
	a.textIn.Set("one two")
	a.textFind.Set("one")
	a.textRepl.Set("1")
	a.applyReplace()
	tt.Frame()
	if a.textOp.Peek() != "replace" || a.textOpAll.Peek() != "replace" || a.textMode.Peek() != textModeMore || a.textMore.Peek() != "replace" {
		t.Fatalf("replace mode out of sync: op=%q all=%q mode=%d more=%q", a.textOp.Peek(), a.textOpAll.Peek(), a.textMode.Peek(), a.textMore.Peek())
	}
	if !a.textReplaceExpanded().Peek() || !tt.HasExactText(tr("text.find")) {
		t.Fatalf("replace action should keep the replace panel open: expanded=%v %s", a.textReplaceExpanded().Peek(), testerTexts(tt))
	}
	if _, ok := tt.AccessByRole(mgo.RoleButton, tr("text.replace_title")); !ok {
		t.Fatalf("replace panel toggle should remain a visible button: %s", testerTexts(tt))
	}
	a.textReplaceExpanded().Set(false)
	tt.Frame()
	if tt.HasExactText(tr("text.find")) {
		t.Fatalf("replace panel should collapse via its toggle: %s", testerTexts(tt))
	}
}

// 单行超长结果（SVG 等）也必须触发折叠限高：新的 codeBlockOverflow 不能只看行数。
func TestCodeBlockLongSingleLineClamped(t *testing.T) {
	a := NewApp("ux-test")
	a.lang.Set(i18n.ZhHans)
	a.dark.Set(false)
	a.suppressHis = true
	tr := auditTr(i18n.ZhHans)
	text := mgo.NewSignal("<svg>" + strings.Repeat("x", 3000) + "</svg>")
	tt := mgo.NewTester(func() {
		mgo.Column().Style(s.Width(s.Fill), s.Padding(tSpace(4))).Children(func() {
			mgo.Dynamic(func() { a.codeBlock(text.Get()) })
		})
	}, 800, 600)
	defer tt.Close()
	tt.Frame()
	region, ok := tt.Find(tr("common.result_region"))
	if !ok {
		t.Fatalf("long single line should be clamped into a scroll region: %s", testerTexts(tt))
	}
	if region.H > 10*26 {
		t.Fatalf("long single line should collapse to about 6 lines, got %.1f DIP", region.H)
	}
	if !tt.HasText(tr("common.expand_all")) {
		t.Fatalf("long single line should offer expand all: %s", testerTexts(tt))
	}
}
