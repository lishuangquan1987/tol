package ui

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/plugins/preferences"
	mgo "github.com/egoist/mygo/ui"

	"github.com/lishuangquan1987/tol/internal/i18n"
	"github.com/lishuangquan1987/tol/internal/tools/barcodex"
	"github.com/lishuangquan1987/tol/internal/tools/diffx"
	"github.com/lishuangquan1987/tol/internal/tools/recipe"
)

// TestBarcodePNGBudgetFailureKeepsSVGAndReLocalizes 覆盖 Round 2：SVG 成功后 PNG
// 因 8MP 预算失败时，保留 SVG / 元信息 / 可重译错误，只清 PNG 缓存；
// 显式生成成功时历史仍只写一次。
func TestBarcodePNGBudgetFailureKeepsSVGAndReLocalizes(t *testing.T) {
	oldHook := postUIHook
	postUIHook = func(fn func()) { fn() }
	defer func() { postUIHook = oldHook }()

	a := newBarcodeTestApp()
	hist := len(a.history)
	content := strings.Repeat("A", barcodex.MaxCode128Bytes)
	const module, height = 8, 240
	// 先确认测试输入确实落在「SVG 成功、PNG 超预算」的组合上。
	if svg, err := barcodex.SVG(content, barcodex.Code128, module, height); err != nil || svg == "" {
		t.Fatalf("test setup SVG: %v", err)
	}
	if _, err := barcodex.PNG(content, barcodex.Code128, module, height); err == nil {
		t.Fatal("test setup expected barcodex.PNG to exceed the 8MP budget")
	}

	a.barcodeIn.Set(content)
	a.barcodeSym.Set(string(barcodex.Code128))
	a.barcodeModule.Set(float64(module))
	a.barcodeHeight.Set(float64(height))
	a.runBarcode() // 显式生成：SVG 成功、PNG 预算失败

	zhErr := a.barcodeErr.Peek()
	if zhErr == "" || a.barcodeErrRaw == nil || !strings.Contains(zhErr, "条码位图过大") {
		t.Fatalf("PNG budget failure error setup: err=%q raw=%v", zhErr, a.barcodeErrRaw)
	}
	svg := a.barcodeOut.Peek()
	if svg == "" || !strings.HasPrefix(svg, "<svg") {
		t.Fatalf("SVG result was cleared by PNG budget failure: svg=%q", svg)
	}
	if meta := a.barcodeMeta.Peek(); meta != "Code 128 · 512 字符 · 模块 8 px · 高 240 px" {
		t.Fatalf("barcode meta after PNG budget failure = %q", meta)
	}
	if a.barcodePNG != nil {
		t.Fatalf("PNG cache should be cleared on budget failure: png=%d", len(a.barcodePNG))
	}
	if len(a.history) != hist {
		t.Fatalf("failed PNG generation should not write history: %d -> %d", hist, len(a.history))
	}

	// 切英文：错误按当前语言重译，SVG / 元信息保留且元信息也切到英文。
	a.lang.Set(i18n.En)
	a.refreshOutputs()
	enErr := a.barcodeErr.Peek()
	if enErr == zhErr || enErr != a.errText(a.barcodeErrRaw) || !strings.Contains(enErr, "Barcode bitmap is too large") {
		t.Fatalf("barcode error not re-localized: zh=%q en=%q raw=%v", zhErr, enErr, a.barcodeErrRaw)
	}
	if a.barcodeOut.Peek() != svg {
		t.Fatalf("SVG changed across language refresh: len %d -> %d", len(svg), len(a.barcodeOut.Peek()))
	}
	if meta := a.barcodeMeta.Peek(); !strings.Contains(meta, "512 chars") || !strings.Contains(meta, "module 8 px") {
		t.Fatalf("barcode meta not re-localized: %q", meta)
	}

	// 切回中文后缩小模块 / 高度：显式生成完全成功，错误清除，历史写入一次。
	a.lang.Set(i18n.ZhHans)
	a.refreshOutputs()
	if a.barcodeErr.Peek() != zhErr || a.barcodeOut.Peek() != svg {
		t.Fatalf("barcode zh roundtrip changed state: err=%q svg=%d", a.barcodeErr.Peek(), len(a.barcodeOut.Peek()))
	}
	a.barcodeModule.Set(2)
	a.barcodeHeight.Set(80)
	a.runBarcode()
	if a.barcodeErr.Peek() != "" || a.barcodeErrRaw != nil {
		t.Fatalf("explicit generation after shrinking: err=%q raw=%v", a.barcodeErr.Peek(), a.barcodeErrRaw)
	}
	if a.barcodeOut.Peek() == "" || len(a.barcodePNG) == 0 {
		t.Fatalf("explicit generation after shrinking: svg=%d png=%d", len(a.barcodeOut.Peek()), len(a.barcodePNG))
	}
	if meta := a.barcodeMeta.Peek(); meta != "Code 128 · 512 字符 · 模块 2 px · 高 80 px" {
		t.Fatalf("barcode meta after shrink = %q", meta)
	}
	if len(a.history) != hist+1 {
		t.Fatalf("explicit successful barcode should write exactly one history entry: %d -> %d", hist, len(a.history))
	}
}

// TestDiffGuardWithoutFallbackShowsNoResultNotice 覆盖 Round 2：LinesGuard 在切分前
// 直接拒绝（limited && len(lines)==0）时，显示明确的「未生成差异」提示并清掉 0/0/0
// 摘要与空结果，而不是声称「结果以整体替换呈现」；有保底行时保持原提示。
func TestDiffGuardWithoutFallbackShowsNoResultNotice(t *testing.T) {
	a := NewApp("ux-test")
	a.lang.Set(i18n.ZhHans)
	a.suppressHis = true

	oldLimit := diffLimit
	defer func() { diffLimit = oldLimit }()

	// 1) 预算在切分前直接拒绝：4 行输入 + MaxLines=3 -> lines 为空、limited=true。
	diffLimit = func() diffx.Limit { return diffx.Limit{MaxLines: 3, Timeout: time.Second} }
	a.diffA.Set("1\n2\n3\n4")
	a.diffB.Set("1\n2\n3\n5")
	a.runDiff()

	zhNote := a.diffNote.Peek()
	wantZh := i18n.T(i18n.ZhHans, "diff.guard_no_result")
	if zhNote != wantZh || zhNote == i18n.T(i18n.ZhHans, "diff.guard_note") {
		t.Fatalf("no-fallback guard note = %q, want %q", zhNote, wantZh)
	}
	if a.diffSum.Peek() != "" || a.diffOut.Peek() != "" || a.diffUni.Peek() != "" || a.diffWord.Peek() != "" {
		t.Fatalf("no-fallback guard must not show 0/0/0 or empty results: sum=%q out=%q uni=%q word=%q",
			a.diffSum.Peek(), a.diffOut.Peek(), a.diffUni.Peek(), a.diffWord.Peek())
	}
	if st := a.diffView.Peek(); st == nil || st.Omitted || len(st.Rows) != 0 {
		t.Fatalf("no-fallback guard should hide the visual preview card (not show stale 'omitted' hint): %+v", st)
	}

	// 切语言：refreshOutputs 在 diffSum 为空时也必须重译 guard 提示。
	a.lang.Set(i18n.En)
	a.refreshOutputs()
	wantEn := i18n.T(i18n.En, "diff.guard_no_result")
	if a.diffNote.Peek() != wantEn || a.diffNote.Peek() == zhNote {
		t.Fatalf("guard no-result note not re-localized: zh=%q en=%q want=%q", zhNote, a.diffNote.Peek(), wantEn)
	}
	if a.diffOut.Peek() != "" || a.diffUni.Peek() != "" {
		t.Fatalf("no-result guard produced output on refresh: out=%q uni=%q", a.diffOut.Peek(), a.diffUni.Peek())
	}

	// 2) 有保底行（超格数 / 超时 -> 整段删除 + 整段新增）：保留原 guard 提示与结果。
	a.lang.Set(i18n.ZhHans)
	diffLimit = func() diffx.Limit { return diffx.Limit{MaxCells: 1, Timeout: time.Second} }
	a.diffA.Set("a0\na1\na2\na3\na4\na5")
	a.diffB.Set("b0\nb1\nb2\nb3\nb4\nb5")
	a.runDiff()
	if got, want := a.diffNote.Peek(), i18n.T(i18n.ZhHans, "diff.guard_note"); got != want {
		t.Fatalf("fallback guard note = %q, want %q", got, want)
	}
	if a.diffOut.Peek() == "" || a.diffSum.Peek() == "" {
		t.Fatalf("fallback guard should keep line diff result: out=%q sum=%q", a.diffOut.Peek(), a.diffSum.Peek())
	}
	if strings.Contains(a.diffSum.Peek(), "新增 0 行 · 删除 0 行 · 未变 0 行") || !strings.Contains(a.diffSum.Peek(), "新增 6 行") || !strings.Contains(a.diffSum.Peek(), "删除 6 行") {
		t.Fatalf("fallback guard summary unexpected: %q", a.diffSum.Peek())
	}
	if st := a.diffView.Peek(); st == nil || !st.Omitted {
		t.Fatalf("fallback guard should omit visual rows but keep text result: %+v", st)
	}
}

// TestConvertSQLDialectLabelAndHint 覆盖 Round 2：SQL 转换按钮明确标注 MySQL 方言，
// 页面上有方言说明，中英文均可见；SQL 方向收在「更多」下拉里，选中后下拉显示方言标签，
// 方言说明只在导出 SQL 的结果标题旁显示（不再常驻占用一行）。
func TestConvertSQLDialectLabelAndHint(t *testing.T) {
	a := NewApp("ux-test")
	a.dark.Set(false)
	a.suppressHis = true
	a.selected.Set("convert")
	a.convMode.Set(convModeMore)
	a.convMore.Set("to_sql")
	a.convIn.Set(`[{"id":1,"name":"a"}]`)
	a.runConvert("to_sql")

	a.lang.Set(i18n.ZhHans)
	tt := mgo.NewTester(a.View, 1440, 1000)
	tt.Frame()
	zhTexts := strings.Join(tt.Texts(), " | ")
	tt.Close()
	for _, want := range []string{
		"JSON → SQL（MySQL）",
		i18n.T(i18n.ZhHans, "convert.sql_dialect_hint"),
	} {
		if !strings.Contains(zhTexts, want) {
			t.Fatalf("convert zh UI missing %q: %s", want, zhTexts)
		}
	}

	a.lang.Set(i18n.En)
	ttEn := mgo.NewTester(a.View, 1440, 1000)
	ttEn.Frame()
	enTexts := strings.Join(ttEn.Texts(), " | ")
	ttEn.Close()
	for _, want := range []string{
		"JSON → SQL (MySQL)",
		i18n.T(i18n.En, "convert.sql_dialect_hint"),
	} {
		if !strings.Contains(enTexts, want) {
			t.Fatalf("convert en UI missing %q: %s", want, enTexts)
		}
	}
}

// TestRecipeClearingAllStepsPersistsEmptyAcrossRestart 覆盖 Round 2 持久化边界：
// 用户把步骤删空后必须持久化为 []；重启保留空流水线（不复活默认步骤）；key 不存在
// 时才注入默认示例。
func TestRecipeClearingAllStepsPersistsEmptyAcrossRestart(t *testing.T) {
	setupTempRecipeAppData(t)
	oldHook := postUIHook
	postUIHook = func(fn func()) { fn() }
	defer func() { postUIHook = oldHook }()

	saveRecipe([]recipe.Step{{Op: "text_upper"}, {Op: "text_lower"}})
	a := NewApp("ux-test")
	a.suppressHis = true
	if got := a.recipeStepsNow(); len(got) != 2 || got[0].Op != "text_upper" || got[1].Op != "text_lower" {
		t.Fatalf("saved recipe setup not loaded: %+v", got)
	}
	a.removeRecipeStep(1)
	a.removeRecipeStep(0)
	if len(a.recipeSteps) != 0 {
		t.Fatalf("removeRecipeStep did not clear all steps: %d", len(a.recipeSteps))
	}
	if saved, ok := loadSavedRecipe(); !ok || len(saved) != 0 {
		t.Fatalf("empty step list not persisted as present-but-empty: saved=%+v ok=%v", saved, ok)
	}
	time.Sleep(280 * time.Millisecond) // 排空 removeRecipeStep 触发的自动运行定时器

	// 重启：已保存的空列表保留为空，不能重新注入默认 3 步。
	b := NewApp("ux-test")
	b.suppressHis = true
	if got := b.recipeStepsNow(); len(got) != 0 {
		t.Fatalf("empty saved recipe resurrected default steps after restart: %+v", got)
	}

	// 对照：key 不存在时仍注入默认示例（不是“空已保存”）。
	if err := preferences.Delete("recipeSteps"); err != nil {
		t.Fatalf("delete recipeSteps preference: %v", err)
	}
	if saved, ok := loadSavedRecipe(); ok || saved != nil {
		t.Fatalf("missing key should report not-found: saved=%+v ok=%v", saved, ok)
	}
	c := NewApp("ux-test")
	c.suppressHis = true
	if got := c.recipeStepsNow(); len(got) != 3 || got[0].Op != "base64_decode" || got[2].Op != "json_format" {
		t.Fatalf("missing saved recipe should fall back to default steps: %+v", got)
	}
	saveRecipe(defaultRecipeSteps())
}

// TestRecipeInvalidEditKeepsSavedSnapshotAndShowsError 覆盖 Round 2：超长 jq 参数在
// 编辑时不写入偏好（保留上次有效快照）、显示具体可重译错误并取消待执行自动任务；
// 修正后自动清除错误并保存新值。
func TestRecipeInvalidEditKeepsSavedSnapshotAndShowsError(t *testing.T) {
	setupTempRecipeAppData(t)
	oldHook := postUIHook
	postUIHook = func(fn func()) { fn() }
	defer func() { postUIHook = oldHook }()

	saveRecipe([]recipe.Step{{Op: "json_jq", Arg: ".a"}})
	a := NewApp("ux-test")
	a.lang.Set(i18n.ZhHans)
	a.dark.Set(false)
	a.suppressHis = true
	if got := a.recipeStepsNow(); len(got) != 1 || got[0].Op != "json_jq" || got[0].Arg != ".a" {
		t.Fatalf("saved recipe setup: %+v", got)
	}

	// 主输入有内容并已排起自动运行：随后无效参数编辑必须取消该任务，错误不能被清掉。
	a.recipeIn.Set(`{"a":1}`)
	a.scheduleRecipe()
	tooLong := strings.Repeat("x", recipe.MaxStepArgBytes+1)
	a.recipeSteps[0].arg.Set(tooLong)
	a.recipeStepsEdited()

	const wantKey = "err.recipe.arg_too_long"
	if a.recipeErr.Peek() != wantKey {
		t.Fatalf("invalid edit error key = %q, want %q", a.recipeErr.Peek(), wantKey)
	}
	if got, want := i18n.T(i18n.ZhHans, a.recipeErr.Peek(), a.recipeErrArgs...), i18n.T(i18n.ZhHans, wantKey, recipe.MaxStepArgBytes); got != want {
		t.Fatalf("invalid edit error text = %q, want %q", got, want)
	}
	// 已保存配方仍是上一次有效快照，不被超长参数破坏。
	if saved, ok := loadSavedRecipe(); !ok || len(saved) != 1 || saved[0].Op != "json_jq" || saved[0].Arg != ".a" {
		t.Fatalf("invalid edit clobbered saved recipe: saved=%+v ok=%v", saved, ok)
	}
	// 等过自动运行期限：被取消的主内容自动任务不能清掉错误，也不能跑出结果。
	time.Sleep(280 * time.Millisecond)
	if a.recipeErr.Peek() != wantKey || len(a.recipeResults) != 0 {
		t.Fatalf("pending auto run erased invalid-edit error or ran invalid recipe: err=%q results=%d", a.recipeErr.Peek(), len(a.recipeResults))
	}

	// 页面按当前语言显示错误文案（切英文后同样展示具体长度上限）。
	a.lang.Set(i18n.En)
	a.selected.Set("recipe")
	tt := mgo.NewTester(a.View, 1440, 1000)
	tt.Frame()
	texts := strings.Join(tt.Texts(), " | ")
	tt.Close()
	if want := i18n.T(i18n.En, wantKey, recipe.MaxStepArgBytes); !strings.Contains(texts, want) {
		t.Fatalf("invalid edit error not shown in en UI: want %q in %s", want, texts)
	}

	// 修正参数：错误清除，新值保存为有效快照。
	a.lang.Set(i18n.ZhHans)
	a.recipeSteps[0].arg.Set(".b")
	a.recipeStepsEdited()
	a.recipeAutoGen++ // 只验证持久化，不需要让自动流水线跑完
	if a.recipeErr.Peek() != "" {
		t.Fatalf("valid edit did not clear validation error: %q", a.recipeErr.Peek())
	}
	if saved, ok := loadSavedRecipe(); !ok || len(saved) != 1 || saved[0].Op != "json_jq" || saved[0].Arg != ".b" {
		t.Fatalf("valid edit after invalid not saved: saved=%+v ok=%v", saved, ok)
	}
	time.Sleep(260 * time.Millisecond) // 排空修正编辑触发的自动运行定时器
	saveRecipe(defaultRecipeSteps())
}
