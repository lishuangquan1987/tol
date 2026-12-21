//go:build !js

package ui

import (
	"github.com/egoist/mygo/plugins/preferences"

	"github.com/lishuangquan1987/tol/internal/tools/recipe"
)

// loadSavedRecipe 读取桌面端保存在用户数据目录里的最近一次配方。
// key 不存在返回 (nil, false)；已保存的空列表（用户删空全部步骤）是合法状态，
// 返回 ([], true)，由 initRecipe 保留空流水线而不是重新注入默认步骤。
// 非空列表须通过 Validate；校验失败视为无有效保存，回退默认。
func loadSavedRecipe() ([]recipe.Step, bool) {
	var steps []recipe.Step
	if !preferences.Get("recipeSteps", &steps) {
		return nil, false
	}
	if len(steps) == 0 {
		return []recipe.Step{}, true
	}
	if err := recipe.Validate(steps); err != nil {
		return nil, false
	}
	return steps, true
}

// saveRecipe 把当前配方写入用户数据目录。空列表合法（用于持久化“删空步骤”）；
// 非空列表先经 recipe.Validate 校验，无效配方不落盘，避免重启后整份配方回退默认。
func saveRecipe(steps []recipe.Step) {
	if steps == nil {
		steps = []recipe.Step{}
	}
	if len(steps) > 0 {
		if err := recipe.Validate(steps); err != nil {
			return
		}
	}
	_ = preferences.Set("recipeSteps", steps)
}
