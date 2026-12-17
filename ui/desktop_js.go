//go:build js

package ui

import mygo "github.com/egoist/mygo"

// AttachWindow 在 Web 端无需注册文件拖拽 / 全局快捷键。
func (a *App) AttachWindow(*mygo.Window) {}
