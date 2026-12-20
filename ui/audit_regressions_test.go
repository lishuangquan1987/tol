package ui

import (
	"strings"
	"testing"
	"time"

	mgo "github.com/egoist/mygo/ui"

	"github.com/lishuangquan1987/tol/internal/i18n"
	"github.com/lishuangquan1987/tol/internal/tools/imgx"
)

func waitAudit(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(4 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("%s not reached within 4s", what)
}

func TestAuditOpenWithRestoresResultsAndDoesNotDuplicateHistory(t *testing.T) {
	a := NewApp("ux-test")
	a.lang.Set(i18n.ZhHans)
	a.history = nil
	a.historyRev.Set(a.historyRev.Peek() + 1)

	a.openWith("time", "1700028800")
	if a.selected.Peek() != "time" || !strings.Contains(a.timeOut.Peek(), "2023-11-15 06:13:20 UTC") || a.timeZoneOut.Peek() != "" {
		t.Fatalf("openWith time: selected=%q out=%q zones=%q", a.selected.Peek(), a.timeOut.Peek(), a.timeZoneOut.Peek())
	}
	if len(a.history) != 0 {
		t.Fatalf("openWith time wrote history: %d", len(a.history))
	}

	// Regex：旧表达式匹配旧输入后，openWith 带入新输入必须立刻按当前表达式重算，
	// 不能保留旧快照或旧错误。
	a.rePattern.Set(`[0-9]+`)
	a.reInput.Set("old123")
	a.runRegex("find")
	hist := len(a.history)
	a.openWith("regex", "new456")
	v := a.reView.Peek()
	if a.selected.Peek() != "regex" || v == nil || v.Input != "new456" || a.reOut.Peek() == "" || strings.Contains(a.reOut.Peek(), "old123") {
		t.Fatalf("openWith regex left stale view: view=%+v out=%q", v, a.reOut.Peek())
	}
	if len(a.history) != hist {
		t.Fatalf("openWith regex wrote history: %d -> %d", hist, len(a.history))
	}

	// Diff：旧 B 不变时带入新 A 应立即重算，旧对比结果必须消失。
	a.diffB.Set("same\nold")
	a.diffA.Set("same\nold")
	a.runDiff()
	hist = len(a.history)
	a.openWith("diff", "same\nfresh")
	dv := a.diffView.Peek()
	if a.selected.Peek() != "diff" || dv == nil || len(dv.Rows) == 0 || a.diffSum.Peek() == "" {
		t.Fatalf("openWith diff did not recompute: view=%+v sum=%q", dv, a.diffSum.Peek())
	}
	var leftCells, rightCells []string
	for _, row := range dv.Rows {
		leftCells = append(leftCells, row.Left.Text)
		rightCells = append(rightCells, row.Right.Text)
	}
	if strings.Join(leftCells, "\n") != "same\nfresh" || strings.Join(rightCells, "\n") != "same\nold" {
		t.Fatalf("openWith diff rendered wrong sides: left=%v right=%v", leftCells, rightCells)
	}
	if len(a.history) != hist {
		t.Fatalf("openWith diff wrote history: %d -> %d", hist, len(a.history))
	}

	// QR：首页 / 历史带入应立即生成带配色 SVG 与 PNG（旧版只填输入，结果为空）。
	hist = len(a.history)
	a.openWith("qr", "https://example.com/history-qr")
	if a.selected.Peek() != "qr" || a.qrOut.Peek() == "" || len(a.qrPNG) == 0 || a.qrPNGFor != "https://example.com/history-qr" {
		t.Fatalf("openWith qr did not render: selected=%q out=%d png=%d for=%q err=%q", a.selected.Peek(), len(a.qrOut.Peek()), len(a.qrPNG), a.qrPNGFor, a.qrErr.Peek())
	}
	if len(a.history) != hist {
		t.Fatalf("openWith auto renders wrote history: %d -> %d", hist, len(a.history))
	}

	// 历史“打开”会重复触发 openWith：即时计算不得再追加一条相同历史。
	a.jsonIn.Set(`{"a":1}`)
	a.runJSON("format")
	hist = len(a.history)
	if hist == 0 {
		t.Fatal("explicit json format should record history")
	}
	a.openWith("json", `{"b":2}`)
	a.openWith("json", `{"b":2}`)
	a.openWith("hash", "hello")
	if len(a.history) != hist {
		t.Fatalf("reopening history duplicated entries: %d -> %d", hist, len(a.history))
	}
	if !strings.Contains(a.jsonOut.Peek(), "\"b\": 2") || a.hashOut.Peek() == "" {
		t.Fatalf("openWith json/hash did not compute: jsonOut=%q hashOut=%q", a.jsonOut.Peek(), a.hashOut.Peek())
	}
}

func TestAuditPrimaryActionFollowsVerifyAndDecryptModes(t *testing.T) {
	j := newJWTTestApp()
	j.selected = mgo.NewSignal("jwt")
	j.jwtIn.Set(i18n.T(i18n.ZhHans, "jwt.sample"))
	j.jwtSecret.Set("secret")
	j.jwtVerifyAlg.Set(jwtAlgIndex("HS256"))
	j.jwtMode.Set("verify")
	j.lastJWT = "verify"
	j.runPrimary()
	if j.jwtMode.Peek() != "verify" {
		t.Fatalf("Ctrl+Enter on JWT verify mode switched to %q", j.jwtMode.Peek())
	}

	c := newCryptoTestApp()
	c.selected = mgo.NewSignal("crypto")
	c.cryptoPass.Set("AuditPass1!AuditPass1!")
	c.cryptoAesIn.Set("secret message")
	c.runAES("encrypt")
	cipher := c.cryptoAesOut.Peek()
	if cipher == "" || cipher == "secret message" {
		t.Fatalf("AES encrypt setup failed: %q err=%q", cipher, c.cryptoAesErr.Peek())
	}
	c.cryptoAesIn.Set(cipher)
	c.cryptoAesMode.Set("decrypt")
	c.runPrimary()
	if c.cryptoAesMode.Peek() != "decrypt" || c.cryptoAesOut.Peek() != "secret message" {
		t.Fatalf("Ctrl+Enter on AES decrypt mode: mode=%q out=%q err=%q", c.cryptoAesMode.Peek(), c.cryptoAesOut.Peek(), c.cryptoAesErr.Peek())
	}
	if !hasPrimaryAction("github") {
		t.Fatal("github has an explicit primary action but is hidden from the command palette")
	}
}

func TestAuditPrimaryActionCoversBaseAndImage(t *testing.T) {
	a := NewApp("ux-test")
	a.lang.Set(i18n.ZhHans)
	a.history = nil
	a.selected = mgo.NewSignal("base")
	a.baseFrom.Set(0)
	a.baseIn.Set("42")
	a.runPrimary()
	if a.baseOut.Peek() == "" || a.baseErr.Peek() != "" || len(a.history) != 1 {
		t.Fatalf("Ctrl+Enter on Base: out=%q err=%q history=%d", a.baseOut.Peek(), a.baseErr.Peek(), len(a.history))
	}
	sample := imgx.Sample()
	a.history = nil
	a.selected = mgo.NewSignal("image")
	a.imgBytes = sample
	a.imgName = "sample.png"
	a.imgOrigFmt, a.imgOrigW, a.imgOrigH, a.imgOrigBytes = "png", 320, 200, len(sample)
	a.imgFmt.Set(0)
	a.runPrimary()
	if len(a.imgResult) == 0 || a.imgErr.Peek() != "" || a.imgResW == 0 || len(a.history) != 1 {
		t.Fatalf("Ctrl+Enter on Image: result=%d err=%q w=%d history=%d", len(a.imgResult), a.imgErr.Peek(), a.imgResW, len(a.history))
	}
}

func TestAuditHomeGenerationDropsStaleTaskAndExplicitRunCancels(t *testing.T) {
	oldAfter := homeAutoAfter
	defer func() { homeAutoAfter = oldAfter }()
	var jobs []func()
	homeAutoAfter = func(a *App, delay time.Duration, run func()) { jobs = append(jobs, run) }

	a := NewApp("ux-test")
	a.lang.Set(i18n.ZhHans)
	a.history = nil
	baseRev := a.homeRev.Peek()
	a.homeIn.Set(`{"old":1}`)
	a.scheduleHomeAnalysis()
	a.homeIn.Set(`{"new":2}`)
	a.scheduleHomeAnalysis()
	if len(jobs) != 2 {
		t.Fatalf("scheduled home jobs = %d, want 2", len(jobs))
	}
	// 旧任务即使被触发也必须因 generation 不符而直接丢弃：当前输入的结果尚未生成。
	jobs[0]()
	if a.homeRev.Peek() != baseRev || len(a.homeViewList) != 0 {
		t.Fatalf("stale home job ran: rev %d -> %d views=%d", baseRev, a.homeRev.Peek(), len(a.homeViewList))
	}
	jobs[1]()
	if !a.homeAnalyzed || len(a.homeViewList) == 0 || a.homeRev.Peek() == baseRev {
		t.Fatalf("current home job did not run: analyzed=%v views=%d rev=%d", a.homeAnalyzed, len(a.homeViewList), a.homeRev.Peek())
	}
	// 显式「识别当前输入」应立即分析并取消尚未触发的定时任务。
	revAfterCurrent := a.homeRev.Peek()
	a.homeIn.Set(`{"third":3}`)
	a.scheduleHomeAnalysis()
	if len(jobs) != 3 {
		t.Fatalf("scheduled explicit-cancel job = %d, want 3", len(jobs))
	}
	a.runHomeAnalysis()
	revAfterExplicit := a.homeRev.Peek()
	if revAfterExplicit != revAfterCurrent+1 || !a.homeAnalyzed || len(a.homeViewList) == 0 {
		t.Fatalf("explicit home analysis: rev %d -> %d analyzed=%v views=%d", revAfterCurrent, revAfterExplicit, a.homeAnalyzed, len(a.homeViewList))
	}
	jobs[2]()
	if a.homeRev.Peek() != revAfterExplicit {
		t.Fatalf("pending auto job was not cancelled by explicit run: rev %d -> %d", revAfterExplicit, a.homeRev.Peek())
	}
}

func TestAuditLanguageRefreshLocalizesDerivedErrorsAndBaseOutput(t *testing.T) {
	a := NewApp("ux-test")
	a.lang.Set(i18n.ZhHans)
	a.history = nil

	// Base：复制全部文本 / 错误由旧语言生成，切语言后必须重译。
	a.baseFrom.Set(0)
	a.baseIn.Set("0xFF")
	a.runBase()
	zhBase := a.baseOut.Peek()
	if !strings.Contains(zhBase, "二进制") {
		t.Fatalf("base setup output = %q", zhBase)
	}
	a.baseErr.Set("")
	// QR decode 的 Base64 错误。
	a.qrDecB64.Set("!!!not-base64!!!")
	a.decodeQRFromText()
	zhQR := a.qrDecErr.Peek()
	if zhQR == "" {
		t.Fatal("invalid base64 should set qrDecErr")
	}
	// Image 的校验错误。
	imgSample := imgx.Sample()
	a.imgBytes = imgSample
	a.imgName = "sample.png"
	a.imgOrigFmt, a.imgOrigW, a.imgOrigH, a.imgOrigBytes = "png", 320, 200, len(imgSample)
	a.imgMaxW.Set("-1")
	a.runImage("process")
	zhImg := a.imgErr.Peek()
	if zhImg == "" || a.imgResult != nil {
		t.Fatalf("image invalid max width setup: err=%q result=%d", zhImg, len(a.imgResult))
	}
	// Vault 的主口令长度错误。
	setupTempVaultConfig(t)
	v := NewApp("ux-test")
	v.lang.Set(i18n.ZhHans)
	v.vaultNewPass.Set("abc")
	v.vaultNewPass2.Set("abc")
	v.vaultCreate()
	zhVault := v.vaultErr.Peek()
	if zhVault == "" {
		t.Fatal("short vault master password should set vaultErr")
	}

	a.lang.Set(i18n.En)
	a.refreshOutputs()
	enBase := a.baseOut.Peek()
	if enBase == zhBase || !strings.Contains(enBase, "Binary") || strings.Contains(enBase, "二进制") {
		t.Fatalf("base output not re-localized: zh=%q en=%q", zhBase, enBase)
	}
	enQR := a.qrDecErr.Peek()
	if enQR == zhQR || enQR != a.errText(a.qrDecErrRaw) {
		t.Fatalf("qr decode error not re-localized: zh=%q en=%q raw=%v", zhQR, enQR, a.qrDecErrRaw)
	}
	enImg := a.imgErr.Peek()
	if enImg == zhImg || enImg != a.errText(a.imgErrRaw) || strings.Contains(enImg, "最大宽度") {
		t.Fatalf("image error not re-localized: zh=%q en=%q raw=%v", zhImg, enImg, a.imgErrRaw)
	}
	v.lang.Set(i18n.En)
	v.refreshOutputs()
	enVault := v.vaultErr.Peek()
	if enVault == zhVault || enVault != v.errText(v.vaultErrRaw) || strings.Contains(enVault, "主口令") {
		t.Fatalf("vault error not re-localized: zh=%q en=%q raw=%v", zhVault, enVault, v.vaultErrRaw)
	}
}

func TestAuditImageBlankQualityAndFaviconValidation(t *testing.T) {
	a := newImageTestApp()
	sample := imgx.Sample()
	a.imgBytes = sample
	a.imgName = "sample.png"
	a.imgOrigFmt, a.imgOrigW, a.imgOrigH, a.imgOrigBytes = "png", 320, 200, len(sample)
	a.imgFmt.Set(2) // JPEG
	a.imgQuality.Set("")
	a.imgMaxW.Set("0")
	a.imgMaxH.Set("0")
	a.runImage("process")
	if a.imgErr.Peek() == "" || a.imgErrRaw == nil || a.imgResult != nil || !strings.Contains(a.imgErr.Peek(), "JPEG") {
		t.Fatalf("blank JPEG quality must be a validation error, not silent fallback: err=%q raw=%v result=%d", a.imgErr.Peek(), a.imgErrRaw, len(a.imgResult))
	}

	a.imgQuality.Set("82")
	a.imgMaxW.Set("-1")
	a.runImage("favicon")
	if a.imgErr.Peek() == "" || a.imgResult != nil || a.imgErr.Peek() != i18n.T(i18n.ZhHans, "err.image.maxw") {
		t.Fatalf("favicon must not bypass invalid max width: err=%q result=%d", a.imgErr.Peek(), len(a.imgResult))
	}
}

func TestAuditConvertStrictJSONAndAutoGuessNotLocked(t *testing.T) {
	oldHook := postUIHook
	done := make(chan struct{}, 8)
	postUIHook = func(fn func()) {
		fn()
		done <- struct{}{}
	}
	defer func() { postUIHook = oldHook }()

	a := newConvertTestApp()
	// JSONC 的尾逗号 / 注释不被转换器接受，不能自动猜成 JSON→YAML 再报错。
	a.convIn.Set(`{"a":1,}`)
	a.scheduleConvert()
	waitConvertAuto(t, done)
	if a.convOut.Peek() != "" || a.convErr.Peek() != "" || a.lastConvOp != "" || a.convOp.Peek() != "" {
		t.Fatalf("JSONC without chosen direction should stay quiet: out=%q err=%q last=%q op=%q", a.convOut.Peek(), a.convErr.Peek(), a.lastConvOp, a.convOp.Peek())
	}
	// 合法 JSON 自动默认 JSON→YAML。
	a.convIn.Set(`{"a":1}`)
	a.scheduleConvert()
	waitConvertAuto(t, done)
	if a.convErr.Peek() != "" || !strings.Contains(a.convOut.Peek(), "a: 1") || a.lastConvOp != "to_yaml" {
		t.Fatalf("valid JSON auto default: out=%q err=%q last=%q", a.convOut.Peek(), a.convErr.Peek(), a.lastConvOp)
	}
	// 自动猜测不能锁死方向：换成 YAML 后不应沿用 to_yaml 报错。
	a.convIn.Set("name: tol\nitems:\n  - a\n")
	a.scheduleConvert()
	waitConvertAuto(t, done)
	if a.convOut.Peek() != "" || a.convErr.Peek() != "" || a.lastConvOp != "" || a.convOp.Peek() != "" {
		t.Fatalf("auto-guessed direction poisoned next input: out=%q err=%q last=%q op=%q", a.convOut.Peek(), a.convErr.Peek(), a.lastConvOp, a.convOp.Peek())
	}
	// 用户明确选择 from_yaml 后才记住并自动重算。
	a.suppressHis = false
	a.runConvert("from_yaml")
	a.convIn.Set("name: tol2\n")
	a.scheduleConvert()
	waitConvertAuto(t, done)
	if a.convErr.Peek() != "" || !strings.Contains(a.convOut.Peek(), "tol2") || a.convOp.Peek() != "from_yaml" {
		t.Fatalf("explicit direction should be remembered: out=%q err=%q op=%q", a.convOut.Peek(), a.convErr.Peek(), a.convOp.Peek())
	}
}

func TestAuditTimeZonesSurvivePauseAndResume(t *testing.T) {
	oldHook := postUIHook
	postUIHook = func(fn func()) { fn() }
	defer func() { postUIHook = oldHook }()

	a := newTimeTestApp()
	a.timeIn.Set("1700028800")
	a.runTimeZones()
	if !a.timeZonesOn.Peek() || !strings.Contains(a.timeZoneOut.Peek(), "UTC") {
		t.Fatalf("zone setup failed: on=%v out=%q", a.timeZonesOn.Peek(), a.timeZoneOut.Peek())
	}
	a.timeIn.Set(strings.Repeat("1", timeAutoMaxBytes+1))
	a.scheduleTime()
	if !a.timeAutoPaused.Peek() || a.timeZoneOut.Peek() != "" || !a.timeZonesOn.Peek() {
		t.Fatalf("large input pause: paused=%v zones=%q on=%v", a.timeAutoPaused.Peek(), a.timeZoneOut.Peek(), a.timeZonesOn.Peek())
	}
	a.timeIn.Set("1700028800000")
	a.scheduleTime()
	waitAudit(t, "time zone resume after shrinking", func() bool {
		return a.timeOut.Peek() != "" && strings.Contains(a.timeZoneOut.Peek(), "UTC")
	})
	if a.timeAutoPaused.Peek() || !strings.Contains(a.timeOut.Peek(), "毫秒") {
		t.Fatalf("resume state: paused=%v out=%q zones=%q", a.timeAutoPaused.Peek(), a.timeOut.Peek(), a.timeZoneOut.Peek())
	}
}
