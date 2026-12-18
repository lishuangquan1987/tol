package ui

import (
	s "github.com/egoist/mygo/style"
	mgo "github.com/egoist/mygo/ui"
	"github.com/lishuangquan1987/mygo-antdesign/v2/ant"

	"github.com/lishuangquan1987/tol/internal/i18n"
	"github.com/lishuangquan1987/tol/internal/platform"
)

func (a *App) shotPage() {
	c := mgo.Current()
	t := mgo.Untrack(c.Theme)
	lang := a.lang.Peek()
	tr := func(key string, args ...any) string { return i18n.T(lang, key, args...) }
	col := a.pageColumn(t)
	col.Children(func() {
		ant.Title(tr("shot.title"), ant.H3)
		ant.Paragraph(tr("shot.desc"))

		if !platform.IsDesktop() {
			ant.Alert(tr("common.desktop_only"), ant.AlertType(ant.StatusWarning), ant.AlertDescription(tr("shot.web_only")))
			ant.Paragraph(tr("common.desktop_hint"), ant.TextSecondary())
			ant.Link(tr("shot.desktop_download"), "https://github.com/lishuangquan1987/tol/releases/latest")
			return
		}

		ant.Card(tr("shot.title"), func() {
			mgo.Dynamic(func() {
				if k := a.shotKeySig.Get(); !k.IsZero() {
					ant.Paragraph(tr("shot.shortcut", k.String()), ant.TextStrong())
					return
				}
				ant.Paragraph(tr("shot.shortcut_none"), ant.TextStrong())
			})
			mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Wrap(true), s.Align(s.Center)).Children(func() {
				ant.Button(tr("shot.start"), ant.Primary(), ant.OnClick(a.startShot))
				ant.Button(tr("shot.hotkey_settings"), ant.OnClick(func() { a.navigate(pageSettings) }))
			})
			ant.Paragraph(tr("shot.hint"), ant.TextSecondary())
		})

		a.errorAlert(a.shotKeyErr)
		a.errorAlert(a.shotErr)
		mgo.Dynamic(func() {
			if msg := a.shotMsg.Get(); msg != "" {
				ant.Alert(tr("common.brand"), ant.AlertType(ant.StatusSuccess), ant.AlertDescription(msg))
			}
		})
	})
}
