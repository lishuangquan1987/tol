package ui

import (
	"fmt"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	mgo "github.com/egoist/mygo/ui"
	"github.com/lishuangquan1987/mygo-antdesign/v2/ant"

	"github.com/lishuangquan1987/tol/internal/i18n"
	"github.com/lishuangquan1987/tol/internal/tools/unitx"
)

func (a *App) unitPage() {
	c := mgo.Current()
	t := mgo.Untrack(c.Theme)
	lang := a.lang.Peek()
	tr := func(key string, args ...any) string { return i18n.T(lang, key, args...) }
	col := a.pageColumn(t)
	col.Children(func() {
		ant.Title(tr("unit.title"), ant.H3)
		ant.Paragraph(tr("unit.desc"))

		ant.Card(tr("unit.card"), func() {
			fieldStyle := s.Grow(1)
			if a.isMobile() {
				fieldStyle = s.Width(s.Fill)
			}
			mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(3)), s.Wrap(true), s.Align(s.End)).Children(func() {
				mgo.Column().Style(fieldStyle, s.MinWidth(t.Space(22)), s.Gap(t.Space(1))).Children(func() {
					ant.Paragraph(tr("unit.category"), ant.TextStrong())
					mgo.Dynamic(func() {
						cats := unitx.Categories()
						items := make([]ant.SelectItem[int], 0, len(cats))
						for i, cat := range cats {
							items = append(items, ant.SelectItem[int]{Label: tr(cat.NameKey), Value: i})
						}
						ant.SelectOf[int](a.unitCat, items, ant.AriaLabel(tr("unit.category")), ant.OnChange(func() {
							a.unitFrom.Set(0)
							if a.unitOut.Peek() != "" {
								a.runUnit()
							}
						}))
					})
				})
				mgo.Column().Style(fieldStyle, s.MinWidth(t.Space(22)), s.Gap(t.Space(1))).Children(func() {
					ant.Paragraph(tr("unit.from"), ant.TextStrong())
					mgo.Dynamic(func() {
						idx := a.unitCat.Get()
						cats := unitx.Categories()
						if idx < 0 || idx >= len(cats) {
							idx = 0
						}
						units := cats[idx].Units
						items := make([]ant.SelectItem[int], 0, len(units))
						for i, u := range units {
							items = append(items, ant.SelectItem[int]{Label: tr(u.NameKey), Value: i})
						}
						ant.SelectOf[int](a.unitFrom, items, ant.AriaLabel(tr("unit.from")), ant.OnChange(func() {
							if a.unitOut.Peek() != "" {
								a.runUnit()
							}
						}))
					})
				})
				mgo.Column().Style(fieldStyle, s.MinWidth(t.Space(22)), s.Gap(t.Space(1))).Children(func() {
					ant.Paragraph(tr("unit.value"), ant.TextStrong())
					ant.TextInput(a.unitValue, ant.AriaLabel(tr("unit.value")))
				})
			})
			mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Wrap(true), s.Align(s.Center)).Children(func() {
				ant.Button(tr("unit.convert"), ant.Primary(), ant.OnClick(a.runUnit))
				ant.Button(tr("common.fill_sample"), ant.ButtonText(), ant.OnClick(func() {
					a.unitCat.Set(0)
					a.unitFrom.Set(0)
					a.unitValue.Set("100")
				}))
				a.clearButton(a.unitValue, a.unitOut, a.unitErr)
			})
			a.errorAlert(a.unitErr)
			a.resultCard(tr("unit.result"), a.unitOut)
		})
	})
}

func (a *App) runUnit() {
	a.unitErr.Set("")
	a.unitOut.Set("")
	raw := strings.TrimSpace(a.unitValue.Peek())
	if raw == "" {
		return
	}
	v, err := strconv.ParseFloat(raw, 64)
	if err != nil {
		a.unitErr.Set(a.t("err.unit.value", raw))
		return
	}
	catIdx := a.unitCat.Peek()
	fromIdx := a.unitFrom.Peek()
	cats := unitx.Categories()
	if catIdx < 0 || catIdx >= len(cats) {
		a.unitErr.Set(a.t("err.unit.cat"))
		return
	}
	units := cats[catIdx].Units
	if fromIdx < 0 || fromIdx >= len(units) {
		fromIdx = 0
	}
	from := units[fromIdx]
	res, err := unitx.ConvertAll(catIdx, from.ID, v)
	if err != nil {
		a.unitErr.Set(a.errText(err))
		return
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%s %s =\n", unitx.FormatValue(v), a.t(from.NameKey))
	for _, r := range res {
		if r.Unit.ID == from.ID {
			continue
		}
		fmt.Fprintf(&b, "  %s: %s\n", a.t(r.Unit.NameKey), unitx.FormatValue(r.Value))
	}
	a.unitOut.Set(strings.TrimRight(b.String(), "\n"))
	a.pushHistory("unit", raw)
}
