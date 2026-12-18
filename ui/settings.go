package ui

import (
	mgo "github.com/egoist/mygo/ui"
	"github.com/lishuangquan1987/mygo-antdesign/v2/ant"

	"github.com/lishuangquan1987/tol/internal/i18n"
	"github.com/lishuangquan1987/tol/internal/platform"
)

// 桌面端全局快捷键默认值（可在“设置”中修改）。
const (
	defaultShotHotkey = "CmdOrCtrl+Shift+A"
	defaultWakeHotkey = "Alt+Shift+T"
)

// settingsPage 是桌面端设置页：全局快捷键（截图 / 唤醒）与托盘行为。
func (a *App) settingsPage() {
	c := mgo.Current()
	t := mgo.Untrack(c.Theme)
	lang := a.lang.Peek()
	tr := func(key string, args ...any) string { return i18n.T(lang, key, args...) }
	col := a.pageColumn(t)
	col.Children(func() {
		ant.Title(tr("common.settings_nav"), ant.H3)
		ant.Paragraph(tr("settings.desc"))
		if !platform.IsDesktop() {
			ant.Alert(tr("common.desktop_only"), ant.AlertType(ant.StatusWarning), ant.AlertDescription(tr("settings.web_only")))
			ant.Paragraph(tr("common.desktop_hint"), ant.TextSecondary())
			ant.Link(tr("shot.desktop_download"), "https://github.com/lishuangquan1987/tol/releases/latest")
			return
		}
		a.settingsBody(t, tr)
	})
}
