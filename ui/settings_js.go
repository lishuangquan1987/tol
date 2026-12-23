//go:build js

package ui

import mgo "github.com/egoist/mygo/ui"

// settingsBody 在 Web 端不渲染设置项（页面已提示仅桌面端可用）。
func (a *App) settingsBody(*mgo.Theme, func(string, ...any) string) {}

// refreshDesktopUI 在 Web 端没有桌面专属文案需要刷新。
func (a *App) refreshDesktopUI() {}

// ensureAutostartRegistered 在 Web 端没有开机启动登记可修复。
func (a *App) ensureAutostartRegistered() {}
