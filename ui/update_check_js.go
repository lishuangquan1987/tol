//go:build js && wasm

package ui

// checkForUpdates 在 Web 端没有自我更新入口；设置页的更新卡片只在桌面端
// settingsBody 中渲染，此桩仅保证跨平台编译。
func (a *App) checkForUpdates() {}
