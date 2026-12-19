package ui

import (
	"strings"

	s "github.com/egoist/mygo/style"
	mgo "github.com/egoist/mygo/ui"
	"github.com/lishuangquan1987/mygo-antdesign/v2/ant"

	"github.com/lishuangquan1987/tol/internal/i18n"
	"github.com/lishuangquan1987/tol/internal/tools/basex"
)

// baseChoices 是输入进制下拉的取值：0 表示自动识别。
var baseChoices = []int{0, 2, 8, 10, 16, 36}

func (a *App) basePage() {
	c := mgo.Current()
	t := mgo.Untrack(c.Theme)
	lang := a.lang.Peek()
	tr := func(key string, args ...any) string { return i18n.T(lang, key, args...) }
	col := a.pageColumn(t)
	col.Children(func() {
		ant.Title(tr("base.title"), ant.H3)
		ant.Paragraph(tr("base.desc"))
		ant.Paragraph(tr("base.hint"), ant.TextSecondary())

		mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(3)), s.Wrap(true), s.Align(s.End)).Children(func() {
			mgo.Column().Style(a.fieldStyle(), s.MinWidth(t.Space(24)), s.Gap(t.Space(1))).Children(func() {
				ant.Paragraph(tr("base.input_label"), ant.TextStrong())
				ant.TextInput(a.baseIn,
					ant.Placeholder(tr("base.placeholder")),
					ant.AriaLabel(tr("base.aria")),
					ant.OnChange(a.runBase))
			})
			selectStyle := s.Width(t.Space(36))
			if a.isMobile() {
				selectStyle = s.Width(s.Fill)
			}
			mgo.Column().Style(selectStyle, s.Gap(t.Space(1))).Children(func() {
				ant.Paragraph(tr("base.from_label"), ant.TextStrong())
				items := make([]ant.SelectItem[int], 0, len(baseChoices))
				for _, b := range baseChoices {
					label := tr("base.auto")
					if b != 0 {
						label = tr("base.from_n", b)
					}
					items = append(items, ant.SelectItem[int]{Label: label, Value: b})
				}
				ant.SelectOf[int](a.baseFrom, items,
					ant.AriaLabel(tr("base.from_label")),
					ant.OnChange(a.runBase)).Style(s.Width(s.Fill))
			})
		})

		mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Wrap(true), s.Align(s.Center)).Children(func() {
			ant.Button(tr("common.fill_sample"), ant.ButtonText(), ant.OnClick(func() {
				a.baseFrom.Set(0)
				a.baseIn.Set(tr("base.sample"))
				a.runBase()
			}))
			a.clearButton(a.baseIn, a.baseOut, a.baseErr)
		})

		a.errorAlert(a.baseErr)
		a.resultCard(tr("base.result_title"), a.baseOut)
	})
}

func (a *App) runBase() {
	a.baseErr.Set("")
	a.baseOut.Set("")
	raw := strings.TrimSpace(a.baseIn.Peek())
	if raw == "" {
		return
	}
	items, err := basex.Convert(raw, a.baseFrom.Peek())
	if err != nil {
		a.baseErr.Set(a.errText(err))
		return
	}
	lines := make([]string, 0, len(items))
	for _, it := range items {
		key := "base.dec"
		switch it.Base {
		case 2:
			key = "base.bin"
		case 8:
			key = "base.oct"
		case 10:
			key = "base.dec"
		case 16:
			key = "base.hex"
		case 36:
			key = "base.b36"
		}
		lines = append(lines, a.t("base.result_line", a.t(key), it.Value))
	}
	a.baseOut.Set(strings.Join(lines, "\n"))
}
