package ui

import (
	s "github.com/egoist/mygo/style"
	mgo "github.com/egoist/mygo/ui"
	"github.com/lishuangquan1987/mygo-antdesign/v2/ant"

	"github.com/lishuangquan1987/tol/internal/i18n"
)

// urlParamsPage 是「URL 参数表」页：从原转义页拆出。解析 / 拼回逻辑在 escape.go
// （parseQuery / parseQueryNow / syncQuery / addQueryRow / deleteQueryRow）。
func (a *App) urlParamsPage() {
	c := mgo.Current()
	t := mgo.Untrack(c.Theme)
	lang := a.lang.Peek()
	tr := func(key string, args ...any) string { return i18n.T(lang, key, args...) }
	col := a.pageColumn(t)
	col.Children(func() {
		ant.Title(tr("tool.urlparams.name"), ant.H3)
		ant.Paragraph(tr("urlparams.desc"))
		a.inlineFieldRow(t, func() {
			mainTextInput(a.escQueryIn, tr("escape.query_placeholder"), tr("escape.query_aria"), a.scheduleQueryParse)
		}, func() {
			ant.Button(tr("escape.query_parse"), ant.Primary(), ant.OnClick(a.parseQuery))
			ant.Button(tr("common.fill_sample"), ant.ButtonText(), ant.OnClick(func() {
				a.queryAutoGen++
				a.escQueryIn.Set("https://example.com/search?q=tol%20toolbox&lang=zh&tags[0]=go&tags[1]=json#top")
				a.parseQueryNow()
			}))
			ant.Button(tr("common.clear"), ant.ButtonText(), ant.OnClick(a.clearURLParams))
		})
		hintParagraph(tr("escape.query_hint"), ant.TextSecondary())
		mgo.Dynamic(func() {
			_ = a.queryRev.Get()
			if len(a.queryRows) == 0 {
				return
			}
			for i := range a.queryRows {
				row := a.queryRows[i]
				keyField := func() {
					mgo.Box().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
						ant.TextInput(row.key, ant.Placeholder(tr("escape.query_key")), ant.AriaLabel(tr("escape.query_key")), ant.OnChange(a.syncQuery))
					})
				}
				valField := func(grow bool) {
					style := []s.Attr{s.Width(s.Fill), s.MinWidth(0)}
					if grow {
						style = append(style, s.Grow(1))
					}
					mgo.Box().Style(style...).Children(func() {
						ant.TextInput(row.val, ant.Placeholder(tr("escape.query_val")), ant.AriaLabel(tr("escape.query_val")), ant.OnChange(a.syncQuery))
					})
				}
				deleteButton := func() {
					ant.Button("", ant.ButtonText(), ant.ButtonIcon(ant.Close), ant.AriaLabel(tr("escape.query_del")), ant.OnClick(func() {
						a.deleteQueryRow(i)
					}))
				}
				if a.isMobile() {
					// 手机端 key / 值各占整行：并排时每个输入框只剩约 150 DIP，
					// 长 URL 参数几乎无法看清和编辑；删除按钮留在 key 行末尾。
					mgo.Column().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Padding(0, 0, t.Space(1))).Children(func() {
						mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Align(s.Center)).Children(func() {
							keyField()
							deleteButton()
						})
						valField(false)
					})
					continue
				}
				mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Align(s.Center)).Children(func() {
					keyField()
					valField(true)
					deleteButton()
				})
			}
			mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Wrap(true)).Children(func() {
				ant.Button(tr("escape.query_add"), ant.OnClick(a.addQueryRow))
			})
		})
		a.resultCard(tr("escape.query_result"), a.queryOut)
	})
}

// clearURLParams 清空 URL / 参数行 / 拼回结果并取消待执行的自动解析。
func (a *App) clearURLParams() {
	a.queryAutoGen++
	a.escQueryIn.Set("")
	a.queryRows = nil
	a.queryBase = ""
	a.queryOut.Set("")
	a.queryRev.Set(a.queryRev.Peek() + 1)
}
