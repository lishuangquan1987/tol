package ui

import (
	s "github.com/egoist/mygo/style"
	mgo "github.com/egoist/mygo/ui"
	"github.com/lishuangquan1987/mygo-antdesign/v2/ant"

	"github.com/lishuangquan1987/tol/internal/i18n"
	"github.com/lishuangquan1987/tol/internal/tools/namingx"
)

var namingStyles = []string{"snake", "camel", "pascal", "kebab", "const", "dot"}

func (a *App) namingPage() {
	c := mgo.Current()
	t := mgo.Untrack(c.Theme)
	lang := a.lang.Peek()
	tr := func(key string, args ...any) string { return i18n.T(lang, key, args...) }
	col := a.pageColumn(t)
	col.Children(func() {
		ant.Title(tr("naming.title"), ant.H3)
		ant.Paragraph(tr("naming.desc"))

		ant.TextInput(a.nameIn,
			ant.Placeholder(tr("naming.placeholder")),
			ant.AriaLabel(tr("naming.aria")))

		mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Wrap(true), s.Align(s.Center)).Children(func() {
			labels := []string{
				tr("naming.style_snake"), tr("naming.style_camel"), tr("naming.style_pascal"),
				tr("naming.style_kebab"), tr("naming.style_const"), tr("naming.style_dot"),
			}
			if a.isMobile() {
				mgo.Box().Style(s.Width(s.Fill)).Children(func() {
					mgo.Dynamic(func() {
						items := make([]ant.SelectItem[int], 0, len(labels))
						for i, lb := range labels {
							items = append(items, ant.SelectItem[int]{Label: lb, Value: i})
						}
						ant.SelectOf[int](a.nameStyle, items, ant.AriaLabel(tr("naming.title")))
					})
				})
			} else {
				mgo.Dynamic(func() {
					ant.Segmented(a.nameStyle, labels)
				})
			}
			ant.Button(tr("naming.convert"), ant.Primary(), ant.OnClick(a.runNaming))
			ant.Button(tr("common.fill_sample"), ant.ButtonText(), ant.OnClick(func() { a.nameIn.Set(tr("naming.sample")) }))
			a.clearButton(a.nameIn, a.nameOut, a.nameErr)
		})

		a.errorAlert(a.nameErr)
		a.resultCard(tr("naming.result_title"), a.nameOut)
	})
}

func (a *App) runNaming() {
	src := a.nameIn.Peek()
	idx := a.nameStyle.Peek()
	if idx < 0 || idx >= len(namingStyles) {
		idx = 0
	}
	out, err := namingx.To(src, namingStyles[idx])
	a.nameErr.Set("")
	if err != nil {
		a.nameErr.Set(a.errText(err))
		a.nameOut.Set("")
		return
	}
	a.nameOut.Set(out)
	a.pushHistory("naming", src)
}
