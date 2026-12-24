package ui

import (
	s "github.com/egoist/mygo/style"
	mgo "github.com/egoist/mygo/ui"
	"github.com/lishuangquan1987/mygo-antdesign/v2/ant"

	"github.com/lishuangquan1987/tol/internal/i18n"
)

// dateCalcPage 是「日期计算」页：从原时间页拆出。计算逻辑在 time.go（runDate / scheduleDate）。
func (a *App) dateCalcPage() {
	c := mgo.Current()
	t := mgo.Untrack(c.Theme)
	lang := a.lang.Peek()
	tr := func(key string, args ...any) string { return i18n.T(lang, key, args...) }
	col := a.pageColumn(t)
	col.Children(func() {
		ant.Title(tr("tool.datecalc.name"), ant.H3)
		ant.Paragraph(tr("datecalc.desc"))
		fieldStyle := s.Grow(1)
		if a.isMobile() {
			fieldStyle = s.Width(s.Fill)
		}
		field := func(labelKey string, sig *mgo.Signal[string], ph string, primary bool) {
			mgo.Column().Style(fieldStyle, s.MinWidth(t.Space(22)), s.Gap(t.Space(1))).Children(func() {
				ant.Paragraph(tr(labelKey), ant.TextStrong())
				if primary {
					mainTextInput(sig, ph, tr(labelKey), a.scheduleDate)
				} else {
					ant.TextInput(sig, ant.Placeholder(ph), ant.AriaLabel(tr(labelKey)), ant.OnChange(a.scheduleDate))
				}
			})
		}
		mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(3)), s.Wrap(true), s.Align(s.End)).Children(func() {
			field("time.date_start", a.dateA, "2024-01-01", true)
			field("time.date_end", a.dateB, "2024-12-31", false)
			field("time.date_offset", a.dateOffset, "30", false)
		})
		mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Wrap(true), s.Align(s.Center)).Children(func() {
			ant.Button(tr("time.date_btn"), ant.Primary(), ant.OnClick(a.runDate))
			ant.Button(tr("common.fill_sample"), ant.ButtonText(), ant.OnClick(func() {
				a.dateA.Set("2024-01-01")
				a.dateB.Set("2024-12-31")
				a.dateOffset.Set("30")
				a.runDate()
			}))
			ant.Button(tr("common.clear"), ant.ButtonText(), ant.OnClick(a.clearDateCalc))
		})
		a.errorAlert(a.dateErr)
		a.resultCard(tr("time.date_result"), a.dateOut)
	})
}

// clearDateCalc 清空日期字段与结果并取消待执行的自动计算。
func (a *App) clearDateCalc() {
	a.dateAutoGen++
	a.dateA.Set("")
	a.dateB.Set("")
	a.dateOffset.Set("")
	a.dateOut.Set("")
	a.dateErr.Set("")
}
