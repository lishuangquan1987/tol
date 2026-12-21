package ui

import (
	"strings"
	"testing"

	mgo "github.com/egoist/mygo/ui"

	"github.com/lishuangquan1987/tol/internal/i18n"
	"github.com/lishuangquan1987/tol/internal/tools/recipe"
)

// TestRecipeStepEditsPersistAcrossRestart 覆盖：在步骤卡里修改 jq 参数（走真实输入
// 控件 OnChange）与操作类型（与控件 OnChange 相同入口）后立即持久化，新建 App
// 能读回编辑后的步骤——不再等到 add/remove/move/template 才保存。
func TestRecipeStepEditsPersistAcrossRestart(t *testing.T) {
	setupTempRecipeAppData(t)
	oldHook := postUIHook
	postUIHook = func(fn func()) { fn() }
	defer func() { postUIHook = oldHook }()

	initial := []recipe.Step{{Op: "json_jq", Arg: ".a"}, {Op: "text_trim"}}
	saveRecipe(initial)

	a := NewApp("ux-test")
	a.lang.Set(i18n.ZhHans)
	a.dark.Set(false)
	a.suppressHis = true
	a.selected.Set("recipe")
	tt := mgo.NewTester(a.View, 1440, 1000)
	tt.Frame()
	if got := a.recipeStepsNow(); len(got) != 2 || got[0].Op != "json_jq" || got[0].Arg != ".a" {
		tt.Close()
		t.Fatalf("initial saved recipe not loaded: %+v", got)
	}

	// 在真实的参数 TextInput 里输入，触发 OnChange → recipeStepsEdited → 立即持久化。
	if err := tt.Focus(i18n.T(i18n.ZhHans, "recipe.arg_aria", 1)); err != nil {
		tt.Close()
		t.Fatalf("focus step 1 arg: %v", err)
	}
	tt.Type("b")
	tt.Frame()
	editedArg := a.recipeSteps[0].arg.Peek()
	a.recipeAutoGen++ // 作废本次编辑触发的待执行自动运行
	tt.Close()
	if editedArg == ".a" || !strings.Contains(editedArg, "b") {
		t.Fatalf("typing in step arg did not update signal: %q", editedArg)
	}

	persisted, ok := loadSavedRecipe()
	if !ok || len(persisted) != 2 || persisted[0].Op != "json_jq" || persisted[0].Arg != editedArg || persisted[1].Op != "text_trim" {
		t.Fatalf("arg edit not persisted immediately: saved=%+v ok=%v wantArg=%q", persisted, ok, editedArg)
	}

	// 操作类型变化（与 SelectOf OnChange 相同入口）同样立即持久化；同时改第 2 步参数。
	a.recipeSteps[1].op.Set("json_jq")
	a.recipeSteps[1].arg.Set(".c")
	a.recipeStepsEdited()
	a.recipeAutoGen++ // 只验证持久化，无需让自动流水线在后台跑完

	// 模拟重启：新 App 从已保存配方读回编辑后的操作与参数。
	b := NewApp("ux-test")
	if got := b.recipeStepsNow(); len(got) != 2 || got[0].Op != "json_jq" || got[0].Arg != editedArg || got[1].Op != "json_jq" || got[1].Arg != ".c" {
		t.Fatalf("edited recipe not read back by new App: %+v", got)
	}

	// 清理成默认配方，避免影响同进程后续测试。
	saveRecipe(defaultRecipeSteps())
}

// TestRecipeShareParamDoesNotClobberSavedRecipe 覆盖：?recipe= 分享链接只把步骤载入
// 内存，不得回写覆盖用户已保存的配方；无参数或无效应回退到已保存配方。
func TestRecipeShareParamDoesNotClobberSavedRecipe(t *testing.T) {
	setupTempRecipeAppData(t)

	saved := []recipe.Step{{Op: "text_upper"}, {Op: "base64_encode"}}
	saveRecipe(saved)

	shared := []recipe.Step{{Op: "text_lower"}, {Op: "hex_encode"}}
	raw := recipe.Encode(shared)
	oldParam := recipeURLParam
	defer func() { recipeURLParam = oldParam }()
	recipeURLParam = func(name string) string {
		if name == "recipe" {
			return raw
		}
		return ""
	}

	a := NewApp("ux-test")
	if got := a.recipeStepsNow(); len(got) != 2 || got[0].Op != "text_lower" || got[1].Op != "hex_encode" {
		t.Fatalf("?recipe= not loaded into memory: %+v", got)
	}
	// 内存中是分享配方，但持久化的用户配方不能被覆盖。
	persisted, ok := loadSavedRecipe()
	if !ok || len(persisted) != 2 || persisted[0].Op != "text_upper" || persisted[1].Op != "base64_encode" {
		t.Fatalf("?recipe= clobbered saved recipe: %+v (ok=%v)", persisted, ok)
	}

	// 去掉分享参数后，新 App 仍加载用户已保存的配方。
	recipeURLParam = func(string) string { return "" }
	b := NewApp("ux-test")
	if got := b.recipeStepsNow(); len(got) != 2 || got[0].Op != "text_upper" || got[1].Op != "base64_encode" {
		t.Fatalf("saved recipe unavailable after share link open: %+v", got)
	}

	// 无效 ?recipe= 回退到已保存配方，也不覆盖。
	recipeURLParam = func(name string) string {
		if name == "recipe" {
			return "not-a-valid-share"
		}
		return ""
	}
	c := NewApp("ux-test")
	if got := c.recipeStepsNow(); len(got) != 2 || got[0].Op != "text_upper" || got[1].Op != "base64_encode" {
		t.Fatalf("invalid ?recipe= should fall back to saved recipe: %+v", got)
	}

	// 通过分享链接打开后，用户的显式编辑仍应保存（不是永久禁用保存）。
	recipeURLParam = func(name string) string {
		if name == "recipe" {
			return raw
		}
		return ""
	}
	d := NewApp("ux-test")
	d.recipeSteps[0].op.Set("text_trim")
	d.recipeStepsEdited()
	persisted, ok = loadSavedRecipe()
	if !ok || len(persisted) != 2 || persisted[0].Op != "text_trim" || persisted[1].Op != "hex_encode" {
		t.Fatalf("explicit edit after share link was not saved: %+v (ok=%v)", persisted, ok)
	}

	saveRecipe(defaultRecipeSteps())
}
