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
func loadSavedRecipe() ([]recipe.Step, bool) {
	raw, ok := platform.StoreGet(recipeWebKey)
	if !ok || raw == "" {
		return nil, false
	}
	var steps []recipe.Step
	if err := json.Unmarshal([]byte(raw), &steps); err != nil || len(steps) == 0 {
		return nil, false
	}
	for _, st := range steps {
		if !recipe.IsOp(st.Op) {
			return nil, false
		}
	}
	return steps, true
}

// saveRecipe 把配方写入浏览器 localStorage。
func saveRecipe(steps []recipe.Step) {
	if len(steps) == 0 {
		return
	}
	b, err := json.Marshal(steps)
	if err != nil {
		return
	}
	if err := platform.StoreSet(recipeWebKey, string(b)); err != nil && !errors.Is(err, platform.ErrUnsupported) {
		return
	}
}
