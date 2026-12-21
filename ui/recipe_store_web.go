//go:build js

package ui

import (
	"encoding/json"
	"errors"

	"github.com/lishuangquan1987/tol/internal/platform"
	"github.com/lishuangquan1987/tol/internal/tools/recipe"
)

const recipeWebKey = "recipeSteps.v1"

// loadSavedRecipe 在 Web 端读写浏览器 localStorage（隐私模式下不可用时静默降级）。
// key 不存在返回 (nil, false)；已保存的空列表返回 ([], true)，让空流水线在刷新后
// 保持为空；非空列表须通过 Validate。
func loadSavedRecipe() ([]recipe.Step, bool) {
	raw, ok := platform.StoreGet(recipeWebKey)
	if !ok || raw == "" {
		return nil, false
	}
	var steps []recipe.Step
	if err := json.Unmarshal([]byte(raw), &steps); err != nil {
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

// saveRecipe 把配方写入浏览器 localStorage。空列表合法；非空列表先经 Validate，
// 无效配方不落盘（保留上一次有效快照）。
func saveRecipe(steps []recipe.Step) {
	if steps == nil {
		steps = []recipe.Step{}
	}
	if len(steps) > 0 {
		if err := recipe.Validate(steps); err != nil {
			return
		}
	}
	b, err := json.Marshal(steps)
	if err != nil {
		return
	}
	if err := platform.StoreSet(recipeWebKey, string(b)); err != nil && !errors.Is(err, platform.ErrUnsupported) {
		return
	}
}
