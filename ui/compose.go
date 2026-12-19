package ui

import (
	s "github.com/egoist/mygo/style"
	mgo "github.com/egoist/mygo/ui"
	"github.com/lishuangquan1987/mygo-antdesign/v2/ant"

	"github.com/lishuangquan1987/tol/internal/i18n"
	"github.com/lishuangquan1987/tol/internal/tools/composex"
)

func (a *App) composePage() {
	c := mgo.Current()
	t := mgo.Untrack(c.Theme)
	lang := a.lang.Peek()
	tr := func(key string, args ...any) string { return i18n.T(lang, key, args...) }
	col := a.pageColumn(t)
	col.Children(func() {
		ant.Title(tr("compose.title"), ant.H3)
		ant.Paragraph(tr("compose.desc"))

		textArea(a.compIn,
			ant.Placeholder(tr("compose.placeholder")),
			ant.TextAreaRows(12),
			ant.AriaLabel(tr("compose.input_aria")))

		mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Wrap(true), s.Align(s.Center)).Children(func() {
			ant.Button(tr("compose.to_run"), ant.Primary(), ant.OnClick(func() { a.runCompose("to_run") }))
			ant.Button(tr("compose.from_run"), ant.OnClick(func() { a.runCompose("from_run") }))
			ant.Button(tr("common.fill_sample"), ant.ButtonText(), ant.OnClick(func() {
				if a.lastCompOp == "from_run" {
					a.compIn.Set(tr("compose.sample_run"))
				} else {
					a.compIn.Set(tr("compose.sample_compose"))
					a.lastCompOp = "to_run"
				}
			}))
			ant.Button(tr("common.clear"), ant.ButtonText(), ant.OnClick(func() {
				a.compIn.Set("")
				a.compOut.Set("")
				a.compErr.Set("")
				a.lastCompOp = ""
			}))
		})

		a.errorAlert(a.compErr)
		a.resultCard(tr("compose.result_title"), a.compOut)
	})
}

func (a *App) runCompose(op string) {
	a.lastCompOp = op
	a.compErr.Set("")
	src := a.compIn.Peek()
	var out string
	var err error
	switch op {
	case "from_run":
		out, err = composex.RunToCompose(src)
	default:
		out, err = composex.ComposeToRun(src)
	}
	if err != nil {
		a.compErr.Set(a.errText(err))
		a.compOut.Set("")
		return
	}
	a.compOut.Set(out)
	a.pushHistory("compose", src)
}
