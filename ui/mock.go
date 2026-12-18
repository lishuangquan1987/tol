package ui

import (
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	mgo "github.com/egoist/mygo/ui"
	"github.com/lishuangquan1987/mygo-antdesign/v2/ant"

	"github.com/lishuangquan1987/tol/internal/i18n"
	"github.com/lishuangquan1987/tol/internal/tools/mockx"
)

var mockFormats = []string{"json", "csv", "sql", "lines"}

func (a *App) mockPage() {
	c := mgo.Current()
	t := mgo.Untrack(c.Theme)
	lang := a.lang.Peek()
	tr := func(key string, args ...any) string { return i18n.T(lang, key, args...) }
	col := a.pageColumn(t)
	col.Children(func() {
		ant.Title(tr("mock.title"), ant.H3)
		ant.Paragraph(tr("mock.desc"))

		ant.Card(tr("mock.title"), func() {
			// 四个字段在桌面端平分整行（输入框各自撑满列宽），移动端上下堆叠。
			field := func(labelKey string, children func()) {
				mgo.Column().Style(a.fieldStyle(), s.MinWidth(t.Space(28)), s.Gap(t.Space(1))).Children(func() {
					ant.Paragraph(tr(labelKey), ant.TextStrong())
					children()
				})
			}
			if a.isMobile() {
				mgo.Column().Style(s.Width(s.Fill), s.Gap(t.Space(3))).Children(func() {
					field("mock.count", func() { ant.TextInput(a.mockCount, ant.AriaLabel(tr("mock.count"))) })
					field("mock.seed", func() { ant.TextInput(a.mockSeed, ant.AriaLabel(tr("mock.seed"))) })
					field("mock.locale", func() {
						mgo.Dynamic(func() { ant.Segmented(a.mockLocale, []string{tr("mock.zh"), tr("mock.en")}) })
					})
					field("mock.format", func() {
						mgo.Dynamic(func() { ant.Segmented(a.mockFormat, []string{"JSON", "CSV", "SQL", "Lines"}) })
					})
				})
			} else {
				mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(3)), s.Wrap(true), s.Align(s.End)).Children(func() {
					field("mock.count", func() { ant.TextInput(a.mockCount, ant.AriaLabel(tr("mock.count"))) })
					field("mock.seed", func() { ant.TextInput(a.mockSeed, ant.AriaLabel(tr("mock.seed"))) })
					field("mock.locale", func() {
						mgo.Dynamic(func() { ant.Segmented(a.mockLocale, []string{tr("mock.zh"), tr("mock.en")}) })
					})
					field("mock.format", func() {
						mgo.Dynamic(func() { ant.Segmented(a.mockFormat, []string{"JSON", "CSV", "SQL", "Lines"}) })
					})
				})
			}
			mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Wrap(true), s.Align(s.Center)).Children(func() {
				ant.Button(tr("mock.run"), ant.Primary(), ant.OnClick(a.runMock))
			})
		})

		a.errorAlert(a.mockErr)
		a.resultCard(tr("mock.result_title"), a.mockOut)
	})
}

func (a *App) runMock() {
	a.mockRan = true
	a.mockErr.Set("")
	opt := mockx.DefaultOptions()
	if n, err := strconv.Atoi(strings.TrimSpace(a.mockCount.Peek())); err == nil {
		opt.Count = n
	}
	if seed, err := strconv.ParseInt(strings.TrimSpace(a.mockSeed.Peek()), 10, 64); err == nil {
		opt.Seed = seed
	}
	if a.mockLocale.Peek() == 1 {
		opt.Locale = "en"
	} else {
		opt.Locale = "zh"
	}
	if idx := a.mockFormat.Peek(); idx >= 0 && idx < len(mockFormats) {
		opt.Format = mockFormats[idx]
	}
	out, err := mockx.Generate(opt)
	if err != nil {
		a.mockErr.Set(a.errText(err))
		a.mockOut.Set("")
		return
	}
	a.mockOut.Set(out)
	a.pushHistory("mock", a.mockCount.Peek()+" "+opt.Locale)
}
