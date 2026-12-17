//go:build js

package ui

import "github.com/lishuangquan1987/tol/internal/tools/recipe"

// loadSavedRecipe 在 Web 端不做本地持久化：配方通过分享串导出 / 导入。
func loadSavedRecipe() ([]recipe.Step, bool) { return nil, false }

// saveRecipe 在 Web 端为空实现。
func saveRecipe([]recipe.Step) {}
