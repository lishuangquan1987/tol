//go:build !js

package ui

import (
	"github.com/egoist/mygo/plugins/preferences"

	"github.com/lishuangquan1987/tol/internal/tools/recipe"
)

// loadSavedRecipe 读取桌面端保存在用户数据目录里的最近一次配方。
func loadSavedRecipe() ([]recipe.Step, bool) {
	var steps []recipe.Step
	if !preferences.Get("recipe.steps", &steps) || len(steps) == 0 {
		return nil, false
	}
	for _, st := range steps {
		if !recipe.IsOp(st.Op) {
			return nil, false
		}
	}
	return steps, true
}

// saveRecipe 把当前配方写入用户数据目录（Web 端为空实现）。
func saveRecipe(steps []recipe.Step) {
	if len(steps) == 0 {
		return
	}
	_ = preferences.Set("recipe.steps", steps)
}
