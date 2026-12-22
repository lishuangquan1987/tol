package ui

import (
	s "github.com/egoist/mygo/style"
	mgo "github.com/egoist/mygo/ui"
	"github.com/lishuangquan1987/mygo-antdesign/v2/ant"

	"github.com/lishuangquan1987/tol/internal/i18n"
)

// cronPage 是「Cron 表达式」页：从原时间页拆出。解析逻辑在 time.go（runCron / scheduleCron）。
func (a *App) cronPage() {
	c := mgo.Current()
	t := mgo.Untrack(c.Theme)
	lang := a.lang.Peek()
	tr := func(key string, args ...any) string { return i18n.T(lang, key, args...) }
	col := a.pageColumn(t)
	col.Children(func() {
		ant.Title(tr("tool.cron.name"), ant.H3)
		ant.Paragraph(tr("cron.desc"))
		a.inlineFieldRow(t, func() {
			ant.TextInput(a.cronIn,
				ant.Placeholder(tr("time.cron_placeholder")),
				ant.AriaLabel(tr("time.cron_aria")),
				ant.OnChange(a.scheduleCron)).Style(s.Width(s.Fill))
		}, func() {
			ant.Button(tr("time.cron_btn"), ant.Primary(), ant.OnClick(a.runCron))
			ant.Button(tr("common.fill_sample"), ant.ButtonText(), ant.OnClick(func() {
				a.cronIn.Set("*/15 9-18 * * 1-5")
				a.runCron()
			}))
			ant.Button(tr("common.clear"), ant.ButtonText(), ant.OnClick(a.clearCron))
		})
		a.errorAlert(a.cronErr)
		a.resultCard(tr("time.cron_result"), a.cronOut)
	})
}

// clearCron 清空 cron 表达式与结果并取消待执行的自动解析。
func (a *App) clearCron() {
	a.cronAutoGen++
	a.cronIn.Set("")
	a.cronOut.Set("")
	a.cronErr.Set("")
}
