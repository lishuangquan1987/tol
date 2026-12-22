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

// settingsPage 是设置页：外观密度（桌面 / Web 共用）+ 桌面端全局快捷键（截图 / 唤醒）、
// 托盘、开机启动与版本号；Web 端为外观 + 可切换项说明。
func (a *App) settingsPage() {
	c := mgo.Current()
	t := mgo.Untrack(c.Theme)
	lang := a.lang.Peek()
	tr := func(key string, args ...any) string { return i18n.T(lang, key, args...) }
	col := a.pageColumn(t)
	col.Children(func() {
		ant.Title(tr("common.settings_nav"), ant.H3)
		appearance := func() { a.settingsAppearanceCard(t, tr) }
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
					ant.Button(tr("settings.web_history"), ant.ButtonText(), ant.OnClick(func() { a.navigate(pageHome) }))
				})
			})
			appearance()
			ant.Paragraph(tr("settings.version", a.Version), ant.TextSecondary())
			ant.Paragraph(tr("common.desktop_hint"), ant.TextSecondary())
			ant.Link(tr("shot.desktop_download"), "https://github.com/lishuangquan1987/tol/releases/latest")
			return
		}
		appearance()
		a.settingsBody(t, tr)
		ant.Paragraph(tr("settings.version", a.Version), ant.TextSecondary())
	})
}

// settingsAppearanceCard 渲染「外观」卡片：界面密度（标准 / 紧凑）切换。
// Switch 自行改信号后调用 setCompact 应用并持久化，不再翻转。
func (a *App) settingsAppearanceCard(t *mgo.Theme, tr func(string, ...any) string) {
	ant.Card(tr("settings.appearance_card"), func() {
		mgo.Dynamic(func() {
			compact := a.compact.Get()
			mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(3)), s.Wrap(true), s.Align(s.Center)).Children(func() {
				ant.Paragraph(tr("settings.density_label"), ant.TextStrong())
				ant.Switch(a.compact, ant.AriaLabel(tr("common.density_aria")), ant.OnChange(func() { a.setCompact(a.compact.Peek()) }))
				label := tr("common.density_comfortable")
				if compact {
					label = tr("common.density_compact")
				}
				ant.Paragraph(label, ant.TextSecondary())
			})
		})
	})
}
