package ui

import (
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	mgo "github.com/egoist/mygo/ui"
	"github.com/lishuangquan1987/mygo-antdesign/v2/ant"

	"github.com/lishuangquan1987/tol/internal/i18n"
	"github.com/lishuangquan1987/tol/internal/tools/escape"
)

const sampleEscaped = `"{\"msg\":\"hello\\nworld\",\"url\":\"https:\\/\\/example.com\\/a?b=1\"}"`

func (a *App) escapePage() {
	c := mgo.Current()
	t := mgo.Untrack(c.Theme)
	lang := a.lang.Peek()
	tr := func(key string, args ...any) string { return i18n.T(lang, key, args...) }
	col := mgo.Column().Style(s.Width(s.Fill), s.Padding(t.Space(5)), s.Gap(t.Space(4)))
	col.Children(func() {
		ant.Title(tr("escape.title"), ant.H3)
		ant.Paragraph(tr("escape.desc"))

		ant.TextArea(a.escIn,
			ant.Placeholder(tr("escape.placeholder")),
			ant.TextAreaRows(8),
			ant.AriaLabel(tr("escape.aria")))

		mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Wrap(true)).Children(func() {
			ant.Button(tr("escape.unescape"), ant.Primary(), ant.OnClick(func() { a.runEscape("unescape") }))
			ant.Button(tr("escape.json"), ant.OnClick(func() { a.runEscape("escape") }))
			ant.Button(tr("escape.url_enc"), ant.OnClick(func() { a.runEscape("urlenc") }))
			ant.Button(tr("escape.url_dec"), ant.OnClick(func() { a.runEscape("urldec") }))
			ant.Button(tr("escape.b64_enc"), ant.OnClick(func() { a.runEscape("b64enc") }))
			ant.Button(tr("escape.b64_dec"), ant.OnClick(func() { a.runEscape("b64dec") }))
			ant.Button(tr("escape.html_enc"), ant.OnClick(func() { a.runEscape("htmlenc") }))
			ant.Button(tr("escape.html_dec"), ant.OnClick(func() { a.runEscape("htmldec") }))
			ant.Button(tr("escape.gbk_to_utf8"), ant.OnClick(func() { a.runEscape("gbk2utf8") }))
			ant.Button(tr("escape.utf8_to_gbk"), ant.OnClick(func() { a.runEscape("utf82gbk") }))
			ant.Button(tr("escape.fix_mojibake"), ant.OnClick(func() { a.runEscape("fix") }))
			ant.Button(tr("common.fill_sample"), ant.ButtonText(), ant.OnClick(func() { a.escIn.Set(sampleEscaped) }))
		})

		a.errorAlert(a.escErr)
		a.resultCard(tr("escape.result"), a.escOut)
	})
}

func (a *App) runEscape(op string) {
	src := a.escIn.Peek()
	a.lastEscOp = op
	a.escErr.Set("")
	var out string
	var err error
	switch op {
	case "unescape":
		layers := escape.UnescapeLayers(src)
		if len(layers) == 0 {
			out = a.t("escape.none")
		} else {
			var b strings.Builder
			for i, l := range layers {
				fmt.Fprintf(&b, "%s\n%s\n", a.t("escape.layer", i+1), l)
			}
			out = strings.TrimRight(b.String(), "\n")
		}
	case "escape":
		out = escape.EscapeJSON(src)
	case "urlenc":
		out = escape.URLEncode(src)
	case "urldec":
		out, err = escape.URLDecode(src)
	case "b64enc":
		out = escape.Base64Encode(src, false)
	case "b64dec":
		out, err = escape.Base64Decode(src)
	case "htmlenc":
		out = escape.HTMLEscape(src)
	case "htmldec":
		out = escape.HTMLUnescape(src)
	case "gbk2utf8":
		out, err = escape.GBKToUTF8(src)
	case "utf82gbk":
		out, err = escape.UTF8ToGBK(src)
	case "fix":
		fixed, ok := escape.FixMojibake(src)
		if !ok {
			out = a.t("escape.mojibake_none")
		} else {
			out = fixed
		}
	}
	if err != nil {
		a.escErr.Set(a.errText(err))
		a.escOut.Set("")
		return
	}
	a.escOut.Set(out)
	a.pushHistory("escape", src)
}
