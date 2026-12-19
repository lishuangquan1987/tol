//go:build js && wasm

package ui

// gh_desktop 的 Web 降级桩：Web 构建不做网络代理桥，测速与 hosts 拉取
// 按钮在 UI 层已被 platform.IsDesktop() 分流隐藏，这里只提供占位实现。
func (a *App) runGhSpeed() {}

func (a *App) runGhHosts() {}
