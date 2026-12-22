package ui

import (
	s "github.com/egoist/mygo/style"
	mgo "github.com/egoist/mygo/ui"
	"github.com/lishuangquan1987/mygo-antdesign/v2/ant"

	"github.com/lishuangquan1987/tol/internal/i18n"
)

// snowflakePage 是「雪花 ID」页：从原时间页拆出。反解 / 生成逻辑在 time.go
// （runSnow / genSnow / scheduleSnow）。
func (a *App) snowflakePage() {
	c := mgo.Current()
	t := mgo.Untrack(c.Theme)
	lang := a.lang.Peek()
	tr := func(key string, args ...any) string { return i18n.T(lang, key, args...) }
	col := a.pageColumn(t)
	col.Children(func() {
		ant.Title(tr("tool.snowflake.name"), ant.H3)
		ant.Paragraph(tr("snowflake.desc"))
		a.inlineFieldRow(t, func() {
			ant.TextInput(a.snowIn,
				ant.Placeholder(tr("time.snow_placeholder")),
				ant.AriaLabel(tr("time.snow_aria")),
				ant.OnChange(a.scheduleSnow)).Style(s.Width(s.Fill))
		}, func() {
			ant.Button(tr("time.snow_btn"), ant.Primary(), ant.OnClick(a.runSnow))
			ant.Button(tr("time.snow_gen"), ant.OnClick(a.genSnow))
			ant.Button(tr("common.clear"), ant.ButtonText(), ant.OnClick(a.clearSnow))
		})
		a.resultCard(tr("time.snow_result_title"), a.snowOut)
	})
}

// clearSnow 清空雪花 ID 输入与结果并取消待执行的自动反解。
func (a *App) clearSnow() {
	a.snowAutoGen++
	a.snowIn.Set("")
	a.snowOut.Set("")
}
