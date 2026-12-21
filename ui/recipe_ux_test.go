package ui

import (
	"strings"
	"testing"
	"time"

	mygo "github.com/egoist/mygo"

	"github.com/lishuangquan1987/tol/internal/i18n"
	"github.com/lishuangquan1987/tol/internal/tools/recipe"
)

// setupTempRecipeAppData 把 mygo 用户数据目录指到 t.TempDir，避免测试通过
// saveRecipeNow 改写真实偏好文件；cleanup 恢复默认路径。
func setupTempRecipeAppData(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	mygo.App.SetPath(mygo.PathUserData, dir)
	t.Cleanup(func() { mygo.App.SetPath(mygo.PathUserData, "") })
	return dir
}

func defaultRecipeSteps() []recipe.Step {
	return []recipe.Step{{Op: "base64_decode"}, {Op: "gzip_decompress"}, {Op: "json_format"}}
}

func newRecipeTestApp() *App {
	a := NewApp("ux-test")
	a.lang.Set(i18n.ZhHans)
	a.history = nil
	a.historyRev.Set(a.historyRev.Peek() + 1)
	a.suppressHis = false
	a.resetRecipeSteps(defaultRecipeSteps())
	return a
}

func waitRecipe(t *testing.T, done <-chan struct{}, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(4 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		select {
		case <-done:
		case <-time.After(15 * time.Millisecond):
		}
	}
	t.Fatal("recipe condition not reached within 4s")
}

func TestRecipeAutoExampleSummaryErrorsAndApply(t *testing.T) {
	setupTempRecipeAppData(t)
	oldHook := postUIHook
	done := make(chan struct{}, 48)
	postUIHook = func(fn func()) {
		fn()
		done <- struct{}{}
	}
	defer func() { postUIHook = oldHook }()

	a := newRecipeTestApp()
	hist := len(a.history)
	a.recipeIn.Set(recipe.SampleInput())
	a.scheduleRecipe()
	waitRecipe(t, done, func() bool { return len(a.recipeResults) == 3 && a.recipeSummary.Peek() != "" })
	last := a.recipeResults[len(a.recipeResults)-1]
	if last.Err != nil || !strings.Contains(last.Output, "{") || a.recipeErr.Peek() != "" || a.recipeAutoPaused.Peek() || len(a.history) != hist {
		t.Fatalf("sample auto: err=%v out=%q recipeErr=%q hist=%d->%d", last.Err, last.Output, a.recipeErr.Peek(), hist, len(a.history))
	}
	summary := a.recipeSummary.Peek()
	if !strings.HasPrefix(summary, "3 步全部成功 · 耗时 ") || !strings.HasSuffix(summary, " ms") {
		t.Fatalf("success summary = %q", summary)
	}
	finalOut := last.Output

	// 用作输入：回填最终输出、清结果 / 摘要 / 错误，不自动重跑旧流水线，不写历史。
	a.applyRecipeFinalResult()
	if a.recipeIn.Peek() != finalOut || len(a.recipeResults) != 0 || a.recipeSummary.Peek() != "" || a.recipeErr.Peek() != "" || a.recipeAutoPaused.Peek() || len(a.history) != hist {
		t.Fatalf("apply final: inLen=%d res=%d summary=%q err=%q", len(a.recipeIn.Peek()), len(a.recipeResults), a.recipeSummary.Peek(), a.recipeErr.Peek())
	}

	// 失败停在第 1 步：步骤错误保留、摘要给出第 N / M 步失败与耗时、全局错误为空、不写历史。
	a.recipeIn.Set("!!!!not-base64!!!!")
	a.scheduleRecipe()
	waitRecipe(t, done, func() bool {
		return len(a.recipeResults) > 0 && a.recipeResults[len(a.recipeResults)-1].Err != nil && strings.Contains(a.recipeSummary.Peek(), "步失败")
	})
	summary = a.recipeSummary.Peek()
	if !strings.HasPrefix(summary, "第 1 / 3 步失败 · 耗时 ") || !strings.HasSuffix(summary, " ms") || a.recipeErr.Peek() != "" || len(a.history) != hist || a.recipeAutoPaused.Peek() {
		t.Fatalf("failure summary = %q recipeErr=%q hist=%d", summary, a.recipeErr.Peek(), len(a.history))
	}

	// 修正输入自动恢复成功。
	a.recipeIn.Set(recipe.SampleInput())
	a.scheduleRecipe()
	waitRecipe(t, done, func() bool {
		return len(a.recipeResults) == 3 && a.recipeResults[2].Err == nil && strings.HasPrefix(a.recipeSummary.Peek(), "3 步全部成功")
	})
	if len(a.history) != hist {
		t.Fatalf("auto recovery wrote history: %d", len(a.history))
	}

	// 空输入自动清结果 / 摘要且不报错；显式运行空输入仍报 err.recipe.no_input。
	a.recipeIn.Set("")
	a.scheduleRecipe()
	waitRecipe(t, done, func() bool {
		return len(a.recipeResults) == 0 && a.recipeSummary.Peek() == "" && a.recipeErr.Peek() == ""
	})
	a.runRecipe(true)
	if a.recipeErr.Peek() != "err.recipe.no_input" || len(a.recipeResults) != 0 || a.recipeSummary.Peek() != "" || len(a.history) != hist {
		t.Fatalf("explicit empty: err=%q res=%d hist=%d", a.recipeErr.Peek(), len(a.recipeResults), len(a.history))
	}

	// 无步骤：自动只清结果并报 no_steps；不写历史。
	a.resetRecipeSteps(nil)
	a.recipeIn.Set(recipe.SampleInput())
	a.scheduleRecipe()
	waitRecipe(t, done, func() bool { return a.recipeErr.Peek() == "err.recipe.no_steps" })
	if len(a.recipeResults) != 0 || a.recipeSummary.Peek() != "" || len(a.history) != hist {
		t.Fatalf("no steps: err=%q res=%d summary=%q", a.recipeErr.Peek(), len(a.recipeResults), a.recipeSummary.Peek())
	}
	a.resetRecipeSteps(defaultRecipeSteps())

	// 显式运行写一次历史；后续自动不追加。
	a.recipeIn.Set(recipe.SampleInput())
	a.runRecipe(true)
	if len(a.history) != hist+1 || len(a.recipeResults) != 3 || a.recipeErr.Peek() != "" {
		t.Fatalf("explicit run: hist=%d->%d res=%d err=%q", hist, len(a.history), len(a.recipeResults), a.recipeErr.Peek())
	}
	a.recipeIn.Set(recipe.SampleInput() + "\n")
	if a.recipeIn.Peek() == recipe.SampleInput() {
		t.Fatalf("test input change failed")
	}
	a.scheduleRecipe()
	waitRecipe(t, done, func() bool { return len(a.recipeResults) > 0 && a.recipeSummary.Peek() != "" })
	if len(a.history) != hist+1 {
		t.Fatalf("auto after explicit wrote history: %d", len(a.history))
	}

	// >256 KiB 暂停：清空过期结果 / 摘要 / 错误，保留显式运行能力；缩小后自动恢复。
	a.recipeIn.Set(strings.Repeat("A", recipeAutoMaxBytes+1))
	a.scheduleRecipe()
	if !a.recipeAutoPaused.Peek() || len(a.recipeResults) != 0 || a.recipeSummary.Peek() != "" || a.recipeErr.Peek() != "" || len(a.history) != hist+1 {
		t.Fatalf("recipe pause: paused=%v res=%d summary=%q err=%q", a.recipeAutoPaused.Peek(), len(a.recipeResults), a.recipeSummary.Peek(), a.recipeErr.Peek())
	}
	a.recipeIn.Set(recipe.SampleInput())
	a.scheduleRecipe()
	waitRecipe(t, done, func() bool { return !a.recipeAutoPaused.Peek() && len(a.recipeResults) == 3 })
	if len(a.history) != hist+1 {
		t.Fatalf("recipe resume wrote history: %d", len(a.history))
	}

	// 清空取消待执行任务并复位输入 / 结果 / 错误 / 摘要 / 暂停，保留步骤。
	a.recipeIn.Set(recipe.SampleInput())
	a.scheduleRecipe()
	a.clearRecipe()
	time.Sleep(280 * time.Millisecond)
	if a.recipeIn.Peek() != "" || len(a.recipeResults) != 0 || a.recipeErr.Peek() != "" || a.recipeSummary.Peek() != "" || a.recipeAutoPaused.Peek() || len(a.recipeSteps) != 3 {
		t.Fatalf("clearRecipe leaked state: in=%q res=%d err=%q summary=%q steps=%d", a.recipeIn.Peek(), len(a.recipeResults), a.recipeErr.Peek(), a.recipeSummary.Peek(), len(a.recipeSteps))
	}
	if len(a.history) != hist+1 {
		t.Fatalf("clearRecipe changed history: %d", len(a.history))
	}
}

func TestRecipeStepChangesAndOpenWith(t *testing.T) {
	setupTempRecipeAppData(t)
	oldHook := postUIHook
	done := make(chan struct{}, 48)
	postUIHook = func(fn func()) {
		fn()
		done <- struct{}{}
	}
	defer func() { postUIHook = oldHook }()

	a := newRecipeTestApp()
	hist := len(a.history)
	upperSteps := []recipe.Step{{Op: "text_upper"}, {Op: "base64_encode"}}
	a.resetRecipeSteps(upperSteps)
	a.recipeIn.Set("hello")
	a.scheduleRecipe()
	waitRecipe(t, done, func() bool { return len(a.recipeResults) == 2 && a.recipeResults[1].Err == nil })
	if got := a.recipeResults[1].Output; !strings.HasPrefix(got, "SEVMTE8=") {
		t.Fatalf("upper→base64 = %q", got)
	}
	if a.recipeSummary.Peek() == "" || !strings.HasPrefix(a.recipeSummary.Peek(), "2 步全部成功") {
		t.Fatalf("two-step summary = %q", a.recipeSummary.Peek())
	}

	// 追加步骤：结果立即失效并在防抖后自动重跑，不写历史。
	a.addRecipeStep("text_lower")
	if len(a.recipeResults) != 0 || a.recipeSummary.Peek() != "" {
		t.Fatalf("add step should invalidate stale results")
	}
	waitRecipe(t, done, func() bool {
		return len(a.recipeResults) == 3 && a.recipeResults[2].Err == nil && strings.HasPrefix(a.recipeSummary.Peek(), "3 步全部成功")
	})
	if a.recipeResults[2].Output == "" || len(a.history) != hist {
		t.Fatalf("add step auto: out=%q hist=%d", a.recipeResults[2].Output, len(a.history))
	}

	// 移动步骤：旧结果立即失效，自动重跑成功。
	a.moveRecipeStep(2, -1)
	if len(a.recipeResults) != 0 {
		t.Fatalf("move should invalidate stale results")
	}
	waitRecipe(t, done, func() bool { return len(a.recipeResults) == 3 && a.recipeSummary.Peek() != "" })
	if len(a.history) != hist {
		t.Fatalf("move step wrote history: %d", len(a.history))
	}

	// 删除步骤：失效并自动重跑。
	a.removeRecipeStep(2)
	if len(a.recipeResults) != 0 {
		t.Fatalf("remove should invalidate stale results")
	}
	waitRecipe(t, done, func() bool { return len(a.recipeResults) == 2 && a.recipeSummary.Peek() != "" })
	if len(a.history) != hist {
		t.Fatalf("remove step wrote history: %d", len(a.history))
	}

	// openWith：新 App 已重置步骤后立即自动运行（不写历史）。
	queued := make(chan func(), 2)
	postUIHook = func(fn func()) { queued <- fn }
	b := NewApp("ux-test")
	b.lang.Set(i18n.ZhHans)
	b.suppressHis = false
	b.resetRecipeSteps(defaultRecipeSteps())
	hist2 := len(b.history)
	b.openWith("recipe", "  "+recipe.SampleInput()+"  ")
	if b.selected.Peek() != "recipe" || !strings.Contains(b.recipeIn.Peek(), recipe.SampleInput()) || len(b.recipeResults) != 0 {
		t.Fatalf("openWith recipe initial: selected=%q inLen=%d res=%d", b.selected.Peek(), len(b.recipeIn.Peek()), len(b.recipeResults))
	}
	// 防抖任务由测试显式执行，避免高负载下 220 ms 定时器与断言竞速。
	var runAuto func()
	select {
	case runAuto = <-queued:
	case <-time.After(2 * time.Second):
		t.Fatal("openWith recipe auto task was not scheduled")
	}
	runAuto()
	if len(b.recipeResults) != 3 || b.recipeSummary.Peek() == "" {
		t.Fatalf("openWith recipe auto: res=%d summary=%q", len(b.recipeResults), b.recipeSummary.Peek())
	}
	if len(b.history) != hist2 || b.recipeErr.Peek() != "" {
		t.Fatalf("openWith recipe: hist=%d->%d err=%q", hist2, len(b.history), b.recipeErr.Peek())
	}
	b.openWith("recipe", "")
	if b.recipeIn.Peek() != "" || len(b.recipeResults) != 0 || b.recipeErr.Peek() != "" || b.recipeSummary.Peek() != "" || b.recipeAutoPaused.Peek() {
		t.Fatalf("openWith empty recipe leaked state: in=%q res=%d err=%q summary=%q", b.recipeIn.Peek(), len(b.recipeResults), b.recipeErr.Peek(), b.recipeSummary.Peek())
	}
}
