package ui

import (
	"strings"
	"testing"
	"time"

	"github.com/lishuangquan1987/tol/internal/i18n"
)

// TestQRTemplateFailureClearsStaleMainResultAndSurvivesRefresh 覆盖：
//   - 「填入二维码内容」失败（WiFi SSID 为空）时清掉旧主 SVG / PNG，不让旧结果与
//     新错误并存；
//   - refreshOutputs 切语言只重译错误、不重跑主生成，错误不会消失、旧结果不会回来；
//   - 挂起的主内容自动生成被取消，不会稍后清掉错误。
func TestQRTemplateFailureClearsStaleMainResultAndSurvivesRefresh(t *testing.T) {
	oldHook := postUIHook
	postUIHook = func(fn func()) { fn() }
	defer func() { postUIHook = oldHook }()

	a := newQRTestApp()
	a.qrIn.Set("https://example.com/old")
	a.runQRNow(false)
	if a.qrOut.Peek() == "" || len(a.qrPNG) == 0 || a.qrPNGFor != "https://example.com/old" {
		t.Fatalf("QR seed failed: svg=%d png=%d for=%q", len(a.qrOut.Peek()), len(a.qrPNG), a.qrPNGFor)
	}

	a.qrTplName.Set("wifi")
	a.qrSSID.Set("")
	a.applyQRTemplate()
	zhErr := a.qrErr.Peek()
	if zhErr != i18n.T(i18n.ZhHans, "err.qr.empty") || a.qrErrRaw == nil {
		t.Fatalf("template failure setup: err=%q raw=%v", zhErr, a.qrErrRaw)
	}
	if a.qrOut.Peek() != "" || a.qrPNG != nil || a.qrPNGFor != "" {
		t.Fatalf("stale main QR result kept alongside template error: svg=%d png=%d for=%q", len(a.qrOut.Peek()), len(a.qrPNG), a.qrPNGFor)
	}

	// 切英文：错误重译；旧主结果不能因重跑主生成而回来，错误也不能被清掉。
	a.lang.Set(i18n.En)
	a.refreshOutputs()
	enErr := a.qrErr.Peek()
	if enErr != i18n.T(i18n.En, "err.qr.empty") || enErr == zhErr || strings.Contains(enErr, "内容为空") {
		t.Fatalf("template error not re-localized: zh=%q en=%q raw=%v", zhErr, enErr, a.qrErrRaw)
	}
	if a.qrOut.Peek() != "" || a.qrPNG != nil || a.qrPNGFor != "" {
		t.Fatalf("refresh resurrected stale QR output: svg=%d png=%d for=%q", len(a.qrOut.Peek()), len(a.qrPNG), a.qrPNGFor)
	}
	// 切回中文：错误恢复中文，仍不产生旧内容输出。
	a.lang.Set(i18n.ZhHans)
	a.refreshOutputs()
	if a.qrErr.Peek() != zhErr || a.qrOut.Peek() != "" || a.qrPNG != nil {
		t.Fatalf("template error zh roundtrip: err=%q svg=%d png=%d", a.qrErr.Peek(), len(a.qrOut.Peek()), len(a.qrPNG))
	}

	// 主内容刚改、自动生成尚在防抖中：显式模板失败应取消该任务，错误不能被稍后清掉。
	a.qrIn.Set("https://example.com/pending-main")
	a.onQRContentChanged()
	a.applyQRTemplate()
	if a.qrErr.Peek() != zhErr {
		t.Fatalf("pending template failure error = %q, want %q", a.qrErr.Peek(), zhErr)
	}
	time.Sleep(260 * time.Millisecond)
	if a.qrErr.Peek() != zhErr || a.qrOut.Peek() != "" || a.qrPNG != nil {
		t.Fatalf("pending main auto run cleared template error / rebuilt output: err=%q svg=%d png=%d", a.qrErr.Peek(), len(a.qrOut.Peek()), len(a.qrPNG))
	}

	// 补上 SSID 后显式填入成功：错误（含 raw）清空，结果与 PNG 正常生成。
	a.qrSSID.Set("MyWiFi")
	a.applyQRTemplate()
	if a.qrErr.Peek() != "" || a.qrErrRaw != nil {
		t.Fatalf("template success left error: err=%q raw=%v", a.qrErr.Peek(), a.qrErrRaw)
	}
	if !strings.HasPrefix(a.qrIn.Peek(), "WIFI:T:WPA;S:MyWiFi;") || a.qrOut.Peek() == "" || len(a.qrPNG) == 0 || a.qrPNGFor != a.qrIn.Peek() {
		t.Fatalf("template success output: in=%q svg=%d png=%d for=%q", a.qrIn.Peek(), len(a.qrOut.Peek()), len(a.qrPNG), a.qrPNGFor)
	}
}

// TestQRBatchFailureClearsStaleResultAndErrorRefresh 覆盖批量导出失败（条数超限 /
// 非法颜色）：清掉旧主 SVG / PNG，错误保留原始 error，切语言后重译而不是被重跑
// 主生成清掉。
func TestQRBatchFailureClearsStaleResultAndErrorRefresh(t *testing.T) {
	oldHook := postUIHook
	postUIHook = func(fn func()) { fn() }
	defer func() { postUIHook = oldHook }()

	a := newQRTestApp()
	a.qrIn.Set("https://example.com/main")
	a.runQRNow(false)
	if a.qrOut.Peek() == "" || len(a.qrPNG) == 0 {
		t.Fatal("QR batch seed failed")
	}

	// 1) 批次超过上限：错误包含原始参数，旧主结果被清掉。
	lines := strings.Repeat("line\n", 501)
	a.qrIn.Set(lines)
	a.runQRBatch()
	zhLimit := a.qrErr.Peek()
	if zhLimit != i18n.T(i18n.ZhHans, "err.qr.batch_limit", 501) || a.qrErrRaw == nil {
		t.Fatalf("batch limit setup: err=%q raw=%v", zhLimit, a.qrErrRaw)
	}
	if a.qrOut.Peek() != "" || a.qrPNG != nil || a.qrPNGFor != "" {
		t.Fatalf("batch failure kept stale QR result: svg=%d png=%d for=%q", len(a.qrOut.Peek()), len(a.qrPNG), a.qrPNGFor)
	}
	a.lang.Set(i18n.En)
	a.refreshOutputs()
	enLimit := a.qrErr.Peek()
	if enLimit != i18n.T(i18n.En, "err.qr.batch_limit", 501) || enLimit == zhLimit || strings.Contains(enLimit, "批量") {
		t.Fatalf("batch limit error not re-localized: zh=%q en=%q raw=%v", zhLimit, enLimit, a.qrErrRaw)
	}
	if a.qrOut.Peek() != "" || a.qrPNG != nil {
		t.Fatalf("refresh after batch failure regenerated stale result: svg=%d png=%d", len(a.qrOut.Peek()), len(a.qrPNG))
	}

	// 2) 非法颜色触发的批量失败：同样清旧结果并保留可重译的 color 错误（带参数）。
	a.lang.Set(i18n.ZhHans)
	a.qrDark.Set("#000000")
	a.qrIn.Set("https://example.com/main")
	a.runQRNow(false)
	if a.qrOut.Peek() == "" || len(a.qrPNG) == 0 {
		t.Fatal("QR color seed failed")
	}
	a.qrDark.Set("bogus")
	a.runQRBatch()
	zhColor := a.qrErr.Peek()
	if zhColor != i18n.T(i18n.ZhHans, "err.qr.color", "bogus") || a.qrErrRaw == nil {
		t.Fatalf("batch color failure setup: err=%q raw=%v", zhColor, a.qrErrRaw)
	}
	if a.qrOut.Peek() != "" || len(a.qrPNG) != 0 {
		t.Fatalf("batch color failure kept stale result: svg=%d png=%d", len(a.qrOut.Peek()), len(a.qrPNG))
	}
	a.lang.Set(i18n.En)
	a.refreshOutputs()
	enColor := a.qrErr.Peek()
	if enColor != i18n.T(i18n.En, "err.qr.color", "bogus") || enColor == zhColor || strings.Contains(enColor, "颜色") {
		t.Fatalf("batch color error not re-localized: zh=%q en=%q raw=%v", zhColor, enColor, a.qrErrRaw)
	}
	if a.qrOut.Peek() != "" || len(a.qrPNG) != 0 {
		t.Fatalf("refresh after color failure regenerated stale result: svg=%d png=%d", len(a.qrOut.Peek()), len(a.qrPNG))
	}

	// 修正颜色后主生成恢复：错误清除，结果 / PNG 正常。
	a.lang.Set(i18n.ZhHans)
	a.qrDark.Set("#000000")
	a.qrIn.Set("https://example.com/main")
	a.runQRNow(false)
	if a.qrErr.Peek() != "" || a.qrErrRaw != nil || a.qrOut.Peek() == "" || len(a.qrPNG) == 0 || a.qrPNGFor != "https://example.com/main" {
		t.Fatalf("QR recovery after batch errors: err=%q raw=%v svg=%d png=%d for=%q", a.qrErr.Peek(), a.qrErrRaw, len(a.qrOut.Peek()), len(a.qrPNG), a.qrPNGFor)
	}
}

// TestQRTemplateDebounceCanceledByMainInputAndExplicitActions 覆盖 7e：
//   - 模板字段防抖任务尚未到期时输入新主内容：主内容胜出，旧模板任务不能回写覆盖；
//   - openWithQR 与 applyQRTemplate 同样取消挂起的模板自动任务。
func TestQRTemplateDebounceCanceledByMainInputAndExplicitActions(t *testing.T) {
	oldHook := postUIHook
	done := make(chan struct{}, 32)
	postUIHook = func(fn func()) {
		fn()
		done <- struct{}{}
	}
	defer func() { postUIHook = oldHook }()

	a := newQRTestApp()
	a.qrTplName.Set("wifi")
	a.qrSSID.Set("MyWiFi")
	a.scheduleQRTemplate() // 先排队的模板自动填充

	// 模板任务到期前输入新的主内容：主内容应胜出，不能被模板回写覆盖。
	a.qrIn.Set("https://example.com/fresh-main")
	a.onQRContentChanged()
	waitQR(t, done, func() bool {
		return a.qrOut.Peek() != "" && a.qrPNGFor == "https://example.com/fresh-main"
	})
	// 模板任务截止时间早于主任务；若未被取消，它会在这里触发并把输入改成 WIFI:...
	time.Sleep(60 * time.Millisecond)
	if a.qrIn.Peek() != "https://example.com/fresh-main" || a.qrPNGFor != "https://example.com/fresh-main" || strings.HasPrefix(a.qrIn.Peek(), "WIFI:") {
		t.Fatalf("pending template auto-fill overwrote fresh main input: in=%q for=%q", a.qrIn.Peek(), a.qrPNGFor)
	}

	// openWithQR 同样取消挂起的模板自动填充。
	a.qrSSID.Set("OtherWiFi")
	a.scheduleQRTemplate()
	a.openWith("qr", "https://example.com/opened")
	if a.qrIn.Peek() != "https://example.com/opened" || a.qrPNGFor != "https://example.com/opened" || a.qrOut.Peek() == "" {
		t.Fatalf("openWithQR setup: in=%q for=%q svg=%d", a.qrIn.Peek(), a.qrPNGFor, len(a.qrOut.Peek()))
	}
	time.Sleep(60 * time.Millisecond)
	if a.qrIn.Peek() != "https://example.com/opened" || a.qrPNGFor != "https://example.com/opened" || strings.HasPrefix(a.qrIn.Peek(), "WIFI:") {
		t.Fatalf("pending template auto-fill overwrote openWithQR input: in=%q for=%q", a.qrIn.Peek(), a.qrPNGFor)
	}

	// applyQRTemplate 取消已排队的模板任务：随后只改字段信号（不再排新任务）时，
	// 旧任务不能到期回写并覆盖显式填入的内容。
	a.qrTplName.Set("wifi")
	a.qrSSID.Set("FirstNet")
	a.scheduleQRTemplate()
	a.applyQRTemplate()
	applied := a.qrIn.Peek()
	if !strings.HasPrefix(applied, "WIFI:T:WPA;S:FirstNet;") || a.qrOut.Peek() == "" || a.qrPNGFor != applied {
		t.Fatalf("applyQRTemplate setup: in=%q svg=%d for=%q", applied, len(a.qrOut.Peek()), a.qrPNGFor)
	}
	a.qrSSID.Set("SecondNet") // 仅直接改信号，模拟不重新排队的场景
	time.Sleep(260 * time.Millisecond)
	if a.qrIn.Peek() != applied || a.qrPNGFor != applied || a.qrOut.Peek() == "" {
		t.Fatalf("pending template task overwrote explicit apply content: in=%q want=%q for=%q", a.qrIn.Peek(), applied, a.qrPNGFor)
	}
}

// TestQRTemplateAutoSurvivesNonContentOptionChanges 覆盖 Round 2 回归：模板字段输入后
// 200 ms 等待期间修改纠错级别 / 配色（qrLevel / qrDark 的 OnChange → scheduleQR）不能
// 取消模板自动填充；只有主内容输入（onQRContentChanged）才取消，防覆盖保持。
func TestQRTemplateAutoSurvivesNonContentOptionChanges(t *testing.T) {
	oldHook := postUIHook
	done := make(chan struct{}, 32)
	postUIHook = func(fn func()) {
		fn()
		done <- struct{}{}
	}
	defer func() { postUIHook = oldHook }()

	a := newQRTestApp()
	a.qrTplName.Set("wifi")
	a.qrSSID.Set("MyWiFi")
	a.scheduleQRTemplate()

	// 模板任务待执行期间改纠错级别与配色：均走 scheduleQR（与 Segmented / 颜色输入框
	// 的 OnChange 相同入口），不能取消模板自动填充。
	a.qrLevel.Set(3)
	a.scheduleQR()
	a.qrDark.Set("#112233")
	a.scheduleQR()

	waitQR(t, done, func() bool {
		return strings.Contains(a.qrIn.Peek(), "S:MyWiFi;") && a.qrOut.Peek() != "" && a.qrPNGFor == a.qrIn.Peek()
	})
	if a.qrErr.Peek() != "" || a.qrPNGErr.Peek() != "" {
		t.Fatalf("template fill after level/color change: err=%q pngErr=%q", a.qrErr.Peek(), a.qrPNGErr.Peek())
	}
	if !strings.HasPrefix(a.qrIn.Peek(), "WIFI:T:WPA;S:MyWiFi;") {
		t.Fatalf("template auto-fill was canceled by non-content option changes: in=%q", a.qrIn.Peek())
	}
	if !strings.Contains(a.qrOut.Peek(), "#112233") || a.qrLevelName() != "H" {
		t.Fatalf("template output did not use latest level/color: level=%q out=%q", a.qrLevelName(), a.qrOut.Peek())
	}
	// 等过主内容自动任务的截止时间：旧主任务必须已被模板任务接管作废，不能把内容改回。
	time.Sleep(60 * time.Millisecond)
	if !strings.HasPrefix(a.qrIn.Peek(), "WIFI:") || a.qrPNGFor != a.qrIn.Peek() || !strings.Contains(a.qrOut.Peek(), "#112233") {
		t.Fatalf("stale main auto-run overwrote template content: in=%q for=%q", a.qrIn.Peek(), a.qrPNGFor)
	}

	// 对照：主内容输入仍会取消挂起的模板自动填充（防覆盖语义保持）。
	a.qrSSID.Set("NewSSID")
	a.scheduleQRTemplate()
	a.qrIn.Set("https://example.com/typed-main")
	a.onQRContentChanged()
	waitQR(t, done, func() bool {
		return a.qrPNGFor == "https://example.com/typed-main" && a.qrOut.Peek() != ""
	})
	time.Sleep(60 * time.Millisecond)
	if a.qrIn.Peek() != "https://example.com/typed-main" || a.qrPNGFor != "https://example.com/typed-main" {
		t.Fatalf("pending template auto-fill overwrote typed main content: in=%q for=%q", a.qrIn.Peek(), a.qrPNGFor)
	}
}

// TestQRTemplateEmptySkipKeepsUnrelatedError 覆盖：模板必填为空而自动跳过时，不得清掉
// 无关的主二维码配色 / 批量 / 保存错误；错误继续按当前语言重译。
func TestQRTemplateEmptySkipKeepsUnrelatedError(t *testing.T) {
	oldHook := postUIHook
	done := make(chan struct{}, 8)
	postUIHook = func(fn func()) {
		fn()
		done <- struct{}{}
	}
	defer func() { postUIHook = oldHook }()

	a := newQRTestApp()
	a.qrIn.Set("https://example.com/main")
	a.qrDark.Set("bogus")
	a.scheduleQR()
	waitQR(t, done, func() bool { return a.qrErr.Peek() != "" })
	zhErr := a.qrErr.Peek()
	if zhErr != i18n.T(i18n.ZhHans, "err.qr.color", "bogus") || a.qrErrRaw == nil {
		t.Fatalf("color error setup: err=%q raw=%v", zhErr, a.qrErrRaw)
	}

	// WiFi 必填 SSID 为空：模板自动填充跳过，但当前配色错误必须保留。
	a.qrTplName.Set("wifi")
	a.qrSSID.Set("")
	a.scheduleQRTemplate()
	time.Sleep(260 * time.Millisecond)
	if a.qrErr.Peek() != zhErr || a.qrErrRaw == nil {
		t.Fatalf("empty template auto-skip cleared unrelated color error: err=%q want=%q raw=%v", a.qrErr.Peek(), zhErr, a.qrErrRaw)
	}
	if a.qrIn.Peek() != "https://example.com/main" {
		t.Fatalf("empty template auto-skip changed main input: %q", a.qrIn.Peek())
	}

	// 切语言后保留同一错误并重译。
	a.lang.Set(i18n.En)
	a.refreshOutputs()
	wantEn := i18n.T(i18n.En, "err.qr.color", "bogus")
	if a.qrErr.Peek() != wantEn || a.qrErr.Peek() == zhErr {
		t.Fatalf("color error after empty template skip not re-localized: got=%q want=%q", a.qrErr.Peek(), wantEn)
	}
}
