package ui

import (
	s "github.com/egoist/mygo/style"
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
		if platform.IsDesktop() {
			ant.Paragraph(tr("settings.desc"))
		} else {
			ant.Paragraph(tr("settings.web_page_desc"))
		}
		if !platform.IsDesktop() {
			ant.Alert(tr("common.desktop_only"), ant.AlertType(ant.StatusWarning), ant.AlertDescription(tr("settings.web_only")))
			ant.Card(tr("settings.web_card"), func() {
				ant.Paragraph(tr("settings.web_desc"), ant.TextSecondary())
				mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Wrap(true), s.Align(s.Center)).Children(func() {
					ant.Button(tr("common.cmd_toggle_theme"), ant.OnClick(a.toggleTheme))
					ant.Button(tr("common.cmd_toggle_language"), ant.OnClick(a.toggleLanguage))
					ant.Button(tr("common.cmd_toggle_density"), ant.OnClick(a.toggleDensity))
					ant.Button(tr("settings.web_history"), ant.ButtonText(), ant.OnClick(func() { a.navigate(pageHome) }))
				})
			})
			ant.Paragraph(tr("common.desktop_hint"), ant.TextSecondary())
			ant.Link(tr("shot.desktop_download"), "https://github.com/lishuangquan1987/tol/releases/latest")
			return
		}
		a.settingsBody(t, tr)
	})
}
