package ui

import (
	s "github.com/egoist/mygo/style"
	mgo "github.com/egoist/mygo/ui"
	"github.com/lishuangquan1987/mygo-antdesign/v2/ant"

	"github.com/lishuangquan1987/tol/internal/i18n"
	"github.com/lishuangquan1987/tol/internal/tools/idgen"
)

func (a *App) idPage() {
	c := mgo.Current()
	t := mgo.Untrack(c.Theme)
	lang := a.lang.Peek()
	tr := func(key string, args ...any) string { return i18n.T(lang, key, args...) }
	col := a.pageColumn(t)
	col.Children(func() {
		ant.Title(tr("id.title"), ant.H3)
		ant.Paragraph(tr("id.desc"))

		ant.Card(tr("id.card"), func() {
			field := func(labelKey string, children func()) {
				mgo.Column().Style(a.fieldStyle(), s.MinWidth(t.Space(22)), s.Gap(t.Space(1))).Children(func() {
					ant.Paragraph(tr(labelKey), ant.TextStrong())
					children()
				})
			}
			kindField := func() {
				mgo.Dynamic(func() {
					items := make([]ant.SelectItem[string], 0, len(idgen.Kinds))
					for _, k := range idgen.Kinds {
						items = append(items, ant.SelectItem[string]{Label: tr(idgen.KindLabelKey(k)), Value: string(k)})
					}
					ant.SelectOf[string](a.idKind, items,
						ant.AriaLabel(tr("id.aria_kind")),
						ant.OnChange(func() {
							if a.idOut.Peek() != "" || a.idErr.Peek() != "" {
								a.runID()
							}
						})).Style(s.Width(s.Fill))
				})
			}
			countField := func() {
				ant.NumberInput(a.idCount,
					ant.NumberRange(idgen.MinCount, idgen.MaxCount),
					ant.NumberStep(1),
					ant.AriaLabel(tr("id.aria_count")),
					ant.OnChange(func() {
						if a.idOut.Peek() != "" || a.idErr.Peek() != "" {
							a.runID()
						}
					})).Style(s.Width(s.Fill))
			}
			lengthField := func() {
				ant.NumberInput(a.idLength,
					ant.NumberRange(idgen.MinNanoLength, idgen.MaxNanoLength),
					ant.NumberStep(1),
					ant.AriaLabel(tr("id.aria_length")),
					ant.OnChange(func() {
						if a.idKind.Peek() == string(idgen.NanoID) && (a.idOut.Peek() != "" || a.idErr.Peek() != "") {
							a.runID()
						}
					})).Style(s.Width(s.Fill))
			}
			if a.isMobile() {
				mgo.Column().Style(s.Width(s.Fill), s.Gap(t.Space(3))).Children(func() {
					field("id.kind", kindField)
					field("id.count", countField)
					field("id.length", lengthField)
					ant.Button(tr("id.generate"), ant.Primary(), ant.OnClick(a.runID))
				})
			} else {
				mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(3)), s.Wrap(true), s.Align(s.End)).Children(func() {
					field("id.kind", kindField)
					field("id.count", countField)
					field("id.length", lengthField)
					ant.Button(tr("id.generate"), ant.Primary(), ant.OnClick(a.runID))
				})
			}
			ant.Paragraph(tr("id.length_hint"), ant.TextSecondary())
		})

		a.errorAlert(a.idErr)
		a.resultCard(tr("id.result_title"), a.idOut)
	})
}

func (a *App) runID() {
	a.idErr.Set("")
	ids, err := idgen.Generate(idgen.Options{
		Kind:   idgen.Kind(a.idKind.Peek()),
		Count:  int(a.idCount.Peek()),
		Length: int(a.idLength.Peek()),
	})
	if err != nil {
		a.idOut.Set("")
		a.idErr.Set(a.errText(err))
		return
	}
	a.idOut.Set(idgen.Format(ids))
}
