package ui

import (
	"strings"
	"testing"
	"time"

	mgo "github.com/egoist/mygo/ui"

	"github.com/lishuangquan1987/tol/internal/i18n"
	"github.com/lishuangquan1987/tol/internal/tools/barcodex"
	"github.com/lishuangquan1987/tol/internal/tools/recipe"
)

// TestRecipeHiddenArgClearedWhenSwitchingToNoArgOp 覆盖 Round 3 Important：
// json_jq 超长参数（4097B）报 arg_too_long 后，把该步切到无参操作（base64_encode）：
// 隐藏的旧 Arg 被清空，校验通过并保存；重启回读可运行；再切回 jq 时旧超长值不复活。
func TestRecipeHiddenArgClearedWhenSwitchingToNoArgOp(t *testing.T) {
	setupTempRecipeAppData(t)
	oldHook := postUIHook
	postUIHook = func(fn func()) { fn() }
	defer func() { postUIHook = oldHook }()

	saveRecipe([]recipe.Step{{Op: "json_jq", Arg: ".a"}, {Op: "text_upper"}})
	a := NewApp("ux-test")
	a.lang.Set(i18n.ZhHans)
	a.suppressHis = true

	tooLong := strings.Repeat("x", recipe.MaxStepArgBytes+1)
	a.recipeSteps[0].arg.Set(tooLong)
	a.recipeStepsEdited()
	if a.recipeErr.Peek() != "err.recipe.arg_too_long" {
		t.Fatalf("oversized jq arg setup: err=%q", a.recipeErr.Peek())
	}
	if saved, ok := loadSavedRecipe(); !ok || len(saved) != 2 || saved[0].Op != "json_jq" || saved[0].Arg != ".a" {
		t.Fatalf("invalid edit should keep last valid snapshot: %+v ok=%v", saved, ok)
	}

	// 把该步切到无参操作（与 SelectOf OnChange 相同入口）：隐藏的旧超长 Arg 必须清空。
	a.recipeSteps[0].op.Set("base64_encode")
	a.recipeStepsEdited()
	a.recipeAutoGen++ // 仅验证持久化，后续显式运行
	if a.recipeErr.Peek() != "" {
		t.Fatalf("switch to no-arg op kept validation error: %q", a.recipeErr.Peek())
	}
	if got := a.recipeSteps[0].arg.Peek(); got != "" {
		t.Fatalf("hidden arg signal not cleared on op switch: len=%d", len(got))
	}
	saved, ok := loadSavedRecipe()
	if !ok || len(saved) != 2 || saved[0].Op != "base64_encode" || saved[0].Arg != "" || saved[1].Op != "text_upper" {
		t.Fatalf("recipe after switching to no-arg op not persisted: %+v ok=%v", saved, ok)
	}
	time.Sleep(260 * time.Millisecond) // 排空已取消的自动运行定时器

	// 重启：读回 base64_encode + Arg 为空，并可正常运行（hello -> aGVsbG8= -> AGVSBG8=）。
	b := NewApp("ux-test")
	b.lang.Set(i18n.ZhHans)
	b.suppressHis = true
	if got := b.recipeStepsNow(); len(got) != 2 || got[0].Op != "base64_encode" || got[0].Arg != "" || got[1].Op != "text_upper" {
		t.Fatalf("restart did not read back no-arg recipe: %+v", got)
	}
	b.recipeIn.Set("hello")
	b.runRecipe(false)
	if len(b.recipeResults) != 2 {
		t.Fatalf("restarted recipe did not run two steps: %+v", b.recipeResults)
	}
	last := b.recipeResults[len(b.recipeResults)-1]
	if last.Err != nil || last.Output != "AGVSBG8=" {
		t.Fatalf("restarted recipe run result: err=%v out=%q", last.Err, last.Output)
	}

	// 切回需要参数的 json_jq：旧的超长值不会复活；空参数有效且可保存。
	b.recipeSteps[0].op.Set("json_jq")
	b.recipeStepsEdited()
	b.recipeAutoGen++
	if got := b.recipeSteps[0].arg.Peek(); got != "" {
		t.Fatalf("old oversized arg revived when switching back to jq: len=%d", len(got))
	}
	if b.recipeErr.Peek() != "" {
		t.Fatalf("switch back to jq with empty arg should be valid: %q", b.recipeErr.Peek())
	}
	saved, ok = loadSavedRecipe()
	if !ok || len(saved) != 2 || saved[0].Op != "json_jq" || saved[0].Arg != "" || saved[1].Op != "text_upper" {
		t.Fatalf("switch back to jq not persisted: %+v ok=%v", saved, ok)
	}

	// recipeStepsNow 自身也丢弃无参操作携带的隐藏 Arg（即使信号被直接改写）。
	b.recipeSteps[0].arg.Set(tooLong)
	b.recipeSteps[0].op.Set("text_upper")
	if got := b.recipeStepsNow()[0]; got.Op != "text_upper" || got.Arg != "" {
		t.Fatalf("recipeStepsNow leaked hidden arg for no-arg op: %+v", got)
	}
	time.Sleep(260 * time.Millisecond) // 排空切回 jq 时排起的自动运行定时器
	saveRecipe(defaultRecipeSteps())
}

// TestRecipeStructureEditsInInvalidState 覆盖 Round 3：存在无效 jq 参数时，move / add
// 等结构编辑仍更新界面与内存顺序（recipeRev 递增），但保留 arg_too_long 错误提示、
// 不静默落盘无效列表；删除无效步骤后错误清除并保存剩余有效步骤。
func TestRecipeStructureEditsInInvalidState(t *testing.T) {
	setupTempRecipeAppData(t)
	oldHook := postUIHook
	postUIHook = func(fn func()) { fn() }
	defer func() { postUIHook = oldHook }()

	saveRecipe([]recipe.Step{{Op: "json_jq", Arg: ".a"}, {Op: "json_jq", Arg: ".b"}, {Op: "text_trim"}})
	a := NewApp("ux-test")
	a.lang.Set(i18n.ZhHans)
	a.dark.Set(false)
	a.suppressHis = true

	tooLong := strings.Repeat("y", recipe.MaxStepArgBytes+1)
	a.recipeSteps[1].arg.Set(tooLong)
	a.recipeStepsEdited()
	if a.recipeErr.Peek() != "err.recipe.arg_too_long" {
		t.Fatalf("invalid jq setup: err=%q", a.recipeErr.Peek())
	}

	// 1) move 在无效态：结构移动（rev 递增、顺序变化），但保留错误、不落盘无效内容。
	rev := a.recipeRev.Peek()
	a.moveRecipeStep(0, 1)
	if a.recipeRev.Peek() <= rev {
		t.Fatalf("move did not bump recipeRev: %d -> %d", rev, a.recipeRev.Peek())
	}
	got := a.recipeStepsNow()
	if len(got) != 3 || got[0].Op != "json_jq" || got[0].Arg != tooLong || got[1].Arg != ".a" || got[2].Op != "text_trim" {
		t.Fatalf("move in invalid state did not reorder: %+v", got)
	}
	if a.recipeErr.Peek() != "err.recipe.arg_too_long" {
		t.Fatalf("move in invalid state silently cleared error: %q", a.recipeErr.Peek())
	}
	if saved, ok := loadSavedRecipe(); !ok || len(saved) != 3 || saved[0].Arg != ".a" || saved[1].Arg != ".b" || saved[2].Op != "text_trim" {
		t.Fatalf("move in invalid state changed saved snapshot: %+v ok=%v", saved, ok)
	}

	// 2) add 在无效态：新步骤进入内存并立即在 UI 可见，错误保留，无效列表不落盘。
	rev = a.recipeRev.Peek()
	a.addRecipeStep("text_upper")
	if a.recipeRev.Peek() <= rev || len(a.recipeSteps) != 4 {
		t.Fatalf("add in invalid state did not update steps/rev: rev=%d->%d steps=%d", rev, a.recipeRev.Peek(), len(a.recipeSteps))
	}
	if a.recipeErr.Peek() != "err.recipe.arg_too_long" {
		t.Fatalf("add in invalid state silently cleared error: %q", a.recipeErr.Peek())
	}
	if saved, ok := loadSavedRecipe(); !ok || len(saved) != 3 || saved[0].Arg != ".a" || saved[2].Op != "text_trim" {
		t.Fatalf("add in invalid state persisted invalid list: %+v ok=%v", saved, ok)
	}
	a.selected.Set("recipe")
	tt := mgo.NewTester(a.View, 1440, 1000)
	tt.Frame()
	texts := strings.Join(tt.Texts(), " | ")
	tt.Close()
	if !strings.Contains(texts, i18n.T(i18n.ZhHans, "recipe.step_n", 4)) ||
		!strings.Contains(texts, i18n.T(i18n.ZhHans, "err.recipe.arg_too_long", recipe.MaxStepArgBytes)) {
		t.Fatalf("invalid-state UI missing step 4 card or arg_too_long alert: %s", texts)
	}

	// 3) remove 掉无效步骤：剩余步骤有效 -> 错误清除、保存剩余列表并恢复自动运行。
	a.removeRecipeStep(0)
	if a.recipeErr.Peek() != "" {
		t.Fatalf("remove invalid step kept error: %q", a.recipeErr.Peek())
	}
	got = a.recipeStepsNow()
	if len(got) != 3 || got[0].Op != "json_jq" || got[0].Arg != ".a" || got[1].Op != "text_trim" || got[2].Op != "text_upper" {
		t.Fatalf("steps after removing invalid jq: %+v", got)
	}
	saved, ok := loadSavedRecipe()
	if !ok || len(saved) != 3 || saved[0].Op != "json_jq" || saved[0].Arg != ".a" || saved[1].Op != "text_trim" || saved[2].Op != "text_upper" {
		t.Fatalf("valid list after removing invalid step not persisted: %+v ok=%v", saved, ok)
	}
	a.recipeAutoGen++ // 取消恢复保存后派起的自动运行定时器
	time.Sleep(260 * time.Millisecond)
	saveRecipe(defaultRecipeSteps())
}

// TestBarcodeSaveSVGPreservesPNGBudgetError 覆盖 Round 3 Minor：PNG 超 8MP 预算后点
// 「保存 SVG」，无论取消还是成功保存，都不能清掉仍成立的 PNG 预算错误（raw 可重译）；
// 只清保存动作消息；预览保持 preview_error 而不是回落到 barcode.empty。
func TestBarcodeSaveSVGPreservesPNGBudgetError(t *testing.T) {
	oldHook := postUIHook
	postUIHook = func(fn func()) { fn() }
	defer func() { postUIHook = oldHook }()
	oldSave := barcodeSaveFile
	defer func() { barcodeSaveFile = oldSave }()

	a := newBarcodeTestApp()
	content := strings.Repeat("A", barcodex.MaxCode128Bytes)
	a.barcodeIn.Set(content)
	a.barcodeSym.Set(string(barcodex.Code128))
	a.barcodeModule.Set(8)
	a.barcodeHeight.Set(240)
	a.runBarcode() // SVG 成功、PNG 超预算

	baseErr := a.barcodeErr.Peek()
	baseRaw := a.barcodeErrRaw
	svg := a.barcodeOut.Peek()
	if baseErr == "" || baseRaw == nil || !strings.Contains(baseErr, "条码位图过大") || svg == "" || len(a.barcodePNG) != 0 {
		t.Fatalf("PNG budget failure setup: err=%q raw=%v svg=%d png=%d", baseErr, baseRaw, len(svg), len(a.barcodePNG))
	}

	// 1) 取消保存（对话框返回空路径、无错误）：错误 / raw / SVG 全部保留。
	calls := 0
	barcodeSaveFile = func(title, name string, data []byte) (string, error) {
		calls++
		return "", nil
	}
	a.saveBarcodeSVG()
	if calls != 1 {
		t.Fatalf("cancel save calls = %d", calls)
	}
	if a.barcodeErr.Peek() != baseErr || a.barcodeErrRaw != baseRaw || a.barcodeMsg.Peek() != "" {
		t.Fatalf("save SVG cancel cleared PNG budget error: err=%q raw=%v msg=%q", a.barcodeErr.Peek(), a.barcodeErrRaw, a.barcodeMsg.Peek())
	}
	if a.barcodeOut.Peek() != svg || len(a.barcodePNG) != 0 {
		t.Fatalf("save SVG cancel changed result: svg=%d png=%d", len(a.barcodeOut.Peek()), len(a.barcodePNG))
	}

	// 2) 保存成功：写保存成功消息；仍保留 PNG 预算错误与 raw。
	barcodeSaveFile = func(title, name string, data []byte) (string, error) {
		calls++
		return "/tmp/tol-barcode.svg", nil
	}
	a.saveBarcodeSVG()
	if calls != 2 || a.barcodeMsg.Peek() != "/tmp/tol-barcode.svg" {
		t.Fatalf("save SVG success: calls=%d msg=%q", calls, a.barcodeMsg.Peek())
	}
	if a.barcodeErr.Peek() != baseErr || a.barcodeErrRaw != baseRaw {
		t.Fatalf("save SVG success cleared PNG budget error: err=%q want=%q raw=%v", a.barcodeErr.Peek(), baseErr, a.barcodeErrRaw)
	}
	if a.barcodeOut.Peek() != svg || len(a.barcodePNG) != 0 {
		t.Fatalf("save SVG success changed result: svg=%d png=%d", len(a.barcodeOut.Peek()), len(a.barcodePNG))
	}

	// 3) 预览卡仍显示 preview_error（不落到 barcode.empty）；切英文后预算错误仍可重译。
	a.selected.Set("barcode")
	a.dark.Set(false)
	tt := mgo.NewTester(a.View, 1440, 1000)
	tt.Frame()
	texts := strings.Join(tt.Texts(), " | ")
	tt.Close()
	if !strings.Contains(texts, i18n.T(i18n.ZhHans, "barcode.preview_error")) {
		t.Fatalf("barcode preview should show preview_error while PNG budget error remains: %s", texts)
	}
	if strings.Contains(texts, i18n.T(i18n.ZhHans, "barcode.empty")) {
		t.Fatalf("barcode preview fell back to barcode.empty after saving SVG: %s", texts)
	}
	a.lang.Set(i18n.En)
	a.refreshOutputs()
	enErr := a.barcodeErr.Peek()
	if enErr == baseErr || enErr != a.errText(baseRaw) || !strings.Contains(enErr, "Barcode bitmap is too large") {
		t.Fatalf("PNG budget error not re-localized after save SVG: zh=%q en=%q raw=%v", baseErr, enErr, a.barcodeErrRaw)
	}
	if a.barcodeOut.Peek() != svg || a.barcodeMsg.Peek() != "/tmp/tol-barcode.svg" {
		t.Fatalf("en refresh changed barcode result/msg: svg=%d msg=%q", len(a.barcodeOut.Peek()), a.barcodeMsg.Peek())
	}
}
