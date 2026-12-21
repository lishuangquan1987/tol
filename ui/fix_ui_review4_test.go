package ui

import (
	"strings"
	"testing"

	"github.com/lishuangquan1987/tol/internal/i18n"
	"github.com/lishuangquan1987/tol/internal/tools/recipe"
)

// TestRecipeRunRejectsInvalidStepsUntilFixed 覆盖 Round 4：超长 jq 参数未修正时，
// 只改主输入触发自动运行（约 220ms）或点显式运行，都不能把超长参数 TrimSpace 后当
// 合法表达式执行；必须报 err.recipe.arg_too_long、无结果 / 摘要、不写历史、保留
// 超长 arg 信号与上次有效保存快照。修短表达式后自动 / 显式运行恢复正常。
func TestRecipeRunRejectsInvalidStepsUntilFixed(t *testing.T) {
	setupTempRecipeAppData(t)
	oldHook := postUIHook
	done := make(chan struct{}, 16)
	postUIHook = func(fn func()) {
		fn()
		done <- struct{}{}
	}
	defer func() { postUIHook = oldHook }()

	saveRecipe([]recipe.Step{{Op: "json_jq", Arg: ".a"}, {Op: "text_upper"}})
	a := NewApp("ux-test")
	a.lang.Set(i18n.ZhHans)
	a.suppressHis = false

	// 基线：正常自动运行成功（不写历史），确认步骤本身可运行。
	hist := len(a.history)
	rev := a.recipeRev.Peek()
	a.recipeIn.Set(`{"a":"hello"}`)
	a.scheduleRecipe()
	waitRecipe(t, done, func() bool {
		return a.recipeRev.Peek() > rev && len(a.recipeResults) == 2 && a.recipeSummary.Peek() != ""
	})
	if a.recipeErr.Peek() != "" || a.recipeResults[1].Err != nil || len(a.history) != hist {
		t.Fatalf("baseline recipe run: err=%q last=%+v hist=%d->%d", a.recipeErr.Peek(), a.recipeResults[1], hist, len(a.history))
	}

	// 输入超长 jq 参数（编辑入口报错、不落盘、保留旧快照）。
	tooLong := strings.Repeat("x", recipe.MaxStepArgBytes+1)
	a.recipeSteps[0].arg.Set(tooLong)
	a.recipeStepsEdited()
	if a.recipeErr.Peek() != "err.recipe.arg_too_long" {
		t.Fatalf("oversized jq edit setup: err=%q", a.recipeErr.Peek())
	}

	// 1) 只改主输入 -> 220ms 自动运行：runRecipeNow 校验失败，不运行、不写历史。
	rev = a.recipeRev.Peek()
	a.recipeIn.Set(`{"a":"next"}`)
	a.scheduleRecipe()
	waitRecipe(t, done, func() bool { return a.recipeRev.Peek() > rev })
	if a.recipeErr.Peek() != "err.recipe.arg_too_long" {
		t.Fatalf("auto run with oversized jq did not report arg_too_long: %q", a.recipeErr.Peek())
	}
	if got, want := i18n.T(i18n.ZhHans, a.recipeErr.Peek(), a.recipeErrArgs...), i18n.T(i18n.ZhHans, "err.recipe.arg_too_long", recipe.MaxStepArgBytes); got != want {
		t.Fatalf("auto run invalid error text = %q, want %q", got, want)
	}
	if a.recipeResults != nil || a.recipeSummary.Peek() != "" || len(a.history) != hist {
		t.Fatalf("invalid auto run leaked results/summary/history: res=%d summary=%q hist=%d->%d", len(a.recipeResults), a.recipeSummary.Peek(), hist, len(a.history))
	}
	if a.recipeFailStep != 0 || a.recipeStepTotal != 0 || a.recipeElapsedMs != 0 {
		t.Fatalf("invalid auto run leaked counters: fail=%d total=%d elapsed=%d", a.recipeFailStep, a.recipeStepTotal, a.recipeElapsedMs)
	}
	if a.recipeSteps[0].arg.Peek() != tooLong {
		t.Fatalf("invalid auto run must keep the oversized arg signal for user correction (len=%d)", len(a.recipeSteps[0].arg.Peek()))
	}
	if saved, ok := loadSavedRecipe(); !ok || len(saved) != 2 || saved[0].Arg != ".a" {
		t.Fatalf("invalid auto run changed saved snapshot: %+v ok=%v", saved, ok)
	}

	// 2) 显式 runRecipe(true)：同样不运行、不写历史、保留错误与超长 arg。
	rev = a.recipeRev.Peek()
	a.runRecipe(true)
	if a.recipeRev.Peek() != rev+1 {
		t.Fatalf("explicit invalid run did not refresh rev: %d -> %d", rev, a.recipeRev.Peek())
	}
	if a.recipeErr.Peek() != "err.recipe.arg_too_long" || a.recipeResults != nil || a.recipeSummary.Peek() != "" || len(a.history) != hist {
		t.Fatalf("explicit invalid run leaked state: err=%q res=%d summary=%q hist=%d->%d", a.recipeErr.Peek(), len(a.recipeResults), a.recipeSummary.Peek(), hist, len(a.history))
	}
	if a.recipeFailStep != 0 || a.recipeStepTotal != 0 || a.recipeElapsedMs != 0 || a.recipeSteps[0].arg.Peek() != tooLong {
		t.Fatalf("explicit invalid run counters/arg: fail=%d total=%d elapsed=%d argLen=%d", a.recipeFailStep, a.recipeStepTotal, a.recipeElapsedMs, len(a.recipeSteps[0].arg.Peek()))
	}

	// 3) 修短表达式：编辑清除错误并保存；自动运行恢复成功且不写历史；显式运行成功写一次历史。
	a.recipeSteps[0].arg.Set(`.a`)
	rev = a.recipeRev.Peek()
	a.recipeStepsEdited()
	if a.recipeErr.Peek() != "" {
		t.Fatalf("valid edit did not clear validation error: %q", a.recipeErr.Peek())
	}
	waitRecipe(t, done, func() bool {
		return a.recipeRev.Peek() > rev && len(a.recipeResults) == 2 && a.recipeSummary.Peek() != ""
	})
	if a.recipeErr.Peek() != "" || a.recipeResults[1].Err != nil || len(a.history) != hist {
		t.Fatalf("recovered auto run: err=%q last=%+v hist=%d->%d", a.recipeErr.Peek(), a.recipeResults[1], hist, len(a.history))
	}
	a.runRecipe(true)
	if a.recipeErr.Peek() != "" || len(a.recipeResults) != 2 || a.recipeResults[1].Err != nil || len(a.history) != hist+1 {
		t.Fatalf("recovered explicit run: err=%q res=%d hist=%d->%d", a.recipeErr.Peek(), len(a.recipeResults), hist, len(a.history))
	}
	saveRecipe(defaultRecipeSteps())
}
