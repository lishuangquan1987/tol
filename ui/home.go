package ui

import (
	"strings"
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	mgo "github.com/egoist/mygo/ui"
	"github.com/lishuangquan1987/mygo-antdesign/v2/ant"

	"github.com/lishuangquan1987/tol/internal/i18n"
	"github.com/lishuangquan1987/tol/internal/registry"
	"github.com/lishuangquan1987/tol/internal/tools/detect"
	"github.com/lishuangquan1987/tol/internal/tools/escape"
	"github.com/lishuangquan1987/tol/internal/tools/hashx"
	"github.com/lishuangquan1987/tol/internal/tools/jsonx"
)

type homeView struct {
	Name string
	Body string
}

func (a *App) homePage() {
	c := mgo.Current()
	t := mgo.Untrack(c.Theme)
	lang := a.lang.Peek()
	tr := func(key string, args ...any) string { return i18n.T(lang, key, args...) }
	col := a.pageColumn(t)
	col.Children(func() {
		ant.Title(tr("home.title"), ant.H3)
		ant.Paragraph(tr("home.desc"))
		ant.Paragraph(tr("home.drop_hint"), ant.TextSecondary())

		textArea(a.homeIn,
			ant.Placeholder(tr("home.placeholder")),
			ant.TextAreaRows(8),
			ant.AriaLabel(tr("home.aria")))

		mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Wrap(true), s.Align(s.Center)).Children(func() {
			ant.Button(tr("common.fill_sample"), ant.ButtonText(), ant.OnClick(func() { a.homeIn.Set(sampleJSON) }))
		})

		mgo.Dynamic(func() {
			text := a.homeIn.Get()
			res := detect.Detect(text)

			ant.Card(tr("home.result_title"), func() {
				row := mgo.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(t.Space(2)), s.Wrap(true))
				row.Children(func() {
					ant.Tag(tr(res.LabelKey))
					ant.Paragraph(tr(res.HintKey), ant.TextSecondary())
				})
				if len(res.Actions) > 0 {
					actRow := mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Wrap(true))
					actRow.Children(func() {
						for _, act := range res.Actions {
							act := act
							ant.Button(tr(act.LabelKey), ant.Primary(), ant.OnClick(func() {
								a.openWith(act.ToolID, a.homeIn.Peek())
							}))
						}
					})
				}
			})

			if strings.TrimSpace(text) == "" {
				return
			}
			ant.Card(tr("home.views_title"), func() {
				for _, v := range a.homeViews(text, lang) {
					v := v
					mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Wrap(true), s.Align(s.Center)).Children(func() {
						ant.Paragraph(v.Name, ant.TextStrong())
						ant.Button(tr("common.copy"), ant.Size(ant.Small), ant.ButtonText(),
							ant.AriaLabel(tr("common.copy")+" "+v.Name),
							ant.OnClick(func() { a.copyText(v.Body) }))
					})
					a.codeBlock(a.clip(v.Body))
				}
			})
		})

		a.historyCard(lang)
	})
}

func (a *App) historyCard(lang i18n.Lang) {
	t := mgo.Untrack(mgo.Current().Theme)
	tr := func(key string, args ...any) string { return i18n.T(lang, key, args...) }
	mgo.Dynamic(func() {
		_ = a.historyRev.Get()
		items := a.history
		ant.Card(tr("home.history_title"), func() {
			if len(items) == 0 {
				ant.Paragraph(tr("home.history_empty"), ant.TextSecondary())
				return
			}
			mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Wrap(true)).Children(func() {
				ant.Button(tr("home.history_clear"), ant.ButtonText(), ant.OnClick(func() {
					a.history = nil
					clearHistory()
					a.historyRev.Set(a.historyRev.Peek() + 1)
				}))
			})
			for _, it := range items {
				it := it
				row := mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Align(s.Center), s.Wrap(true))
				row.Children(func() {
					nameKey := ""
					if e, ok := registry.Get(it.ToolID); ok {
						nameKey = e.NameKey
					}
					label := it.ToolID
					if nameKey != "" {
						label = tr(nameKey)
					}
					ant.Tag(label)
					mgo.Box().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
						ant.Paragraph(it.Preview, ant.TextSecondary())
					})
					text := it.Text
					if text == "" {
						text = it.Preview
					}
					ant.Button(tr("home.history_open"), ant.ButtonText(), ant.OnClick(func() {
						a.openWith(it.ToolID, text)
					}))
				})
			}
		})
	})
}

// homeViews 生成首页「多视角」卡片：同一段文本的统计、转义、编码、哈希结果。
func (a *App) homeViews(text string, lang i18n.Lang) []homeView {
	tr := func(key string, args ...any) string { return i18n.T(lang, key, args...) }
	var out []homeView
	trimmed := strings.TrimSpace(text)
	lines := strings.Count(strings.ReplaceAll(text, "\r\n", "\n"), "\n") + 1
	out = append(out, homeView{
		Name: tr("home.stat_name"),
		Body: tr("home.stat_format", utf8.RuneCountInString(text), len(text), lines),
	})
	if len(text) > 20000 {
		out = append(out, homeView{Name: tr("home.long_name"), Body: tr("home.long_body")})
		return out
	}
	if jsonx.Validate(trimmed) == nil {
		if pretty, err := jsonx.Format(trimmed, jsonx.Options{Indent: "  "}); err == nil {
			out = append(out, homeView{Name: tr("home.view_json"), Body: pretty})
		}
	}
	out = append(out, homeView{Name: tr("home.view_escape"), Body: escape.EscapeJSON(text)})
	if layers := escape.UnescapeLayers(text); len(layers) > 0 {
		out = append(out, homeView{
			Name: tr("home.view_unescape", len(layers)),
			Body: layers[len(layers)-1],
		})
	}
	out = append(out, homeView{Name: tr("home.view_b64"), Body: escape.Base64Encode(text, false)})
	out = append(out, homeView{Name: tr("home.view_url"), Body: escape.URLEncode(text)})
	for _, h := range hashx.Hashes(text) {
		if h.Name == "MD5" || h.Name == "SHA-256" {
			out = append(out, homeView{Name: h.Name, Body: h.Value})
		}
	}
	return out
}
