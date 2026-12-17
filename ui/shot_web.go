//go:build js

package ui

// startShot 在 Web 端不可用：页面已禁用入口并提示。
func (a *App) startShot() {
	a.shotErr.Set(a.t("shot.web_only"))
}
