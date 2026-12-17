package ui

import (
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	mgo "github.com/egoist/mygo/ui"
	"github.com/lishuangquan1987/mygo-antdesign/v2/ant"

	"github.com/lishuangquan1987/tol/internal/tools/escape"
)

const sampleEscaped = `"{\"msg\":\"hello\\nworld\",\"url\":\"https:\\/\\/example.com\\/a?b=1\"}"`

func (a *App) escapePage() {
	c := mgo.Current()
	t := mgo.Untrack(c.Theme)
	col := mgo.Column().Style(s.Width(s.Fill), s.Padding(t.Space(5)), s.Gap(t.Space(4)))
	col.Children(func() {
		ant.Title("转义与编解码", ant.H3)
		ant.Paragraph("多层去转义（自动识别转了几层）、JSON 字符串转义、URL 编解码、Base64 编解码、HTML 实体。")

		ant.TextArea(a.escIn,
			ant.Placeholder(`"{\"a\":1}" 或 https%3A%2F%2Fexample.com 或 aGVsbG8=`),
			ant.TextAreaRows(8),
			ant.AriaLabel("输入"))

		mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Wrap(true)).Children(func() {
			ant.Button("去转义（逐层）", ant.Primary(), ant.OnClick(func() { a.runEscape("unescape") }))
			ant.Button("转义为 JSON 字符串", ant.OnClick(func() { a.runEscape("escape") }))
			ant.Button("URL 编码", ant.OnClick(func() { a.runEscape("urlenc") }))
			ant.Button("URL 解码", ant.OnClick(func() { a.runEscape("urldec") }))
			ant.Button("Base64 编码", ant.OnClick(func() { a.runEscape("b64enc") }))
			ant.Button("Base64 解码", ant.OnClick(func() { a.runEscape("b64dec") }))
			ant.Button("HTML 转义", ant.OnClick(func() { a.runEscape("htmlenc") }))
			ant.Button("HTML 反转义", ant.OnClick(func() { a.runEscape("htmldec") }))
			ant.Button("填入示例", ant.ButtonText(), ant.OnClick(func() { a.escIn.Set(sampleEscaped) }))
		})

		mgo.Dynamic(func() {
			if e := a.escErr.Get(); e != "" {
				ant.Alert("出错", ant.AlertType(ant.StatusError), ant.AlertDescription(e))
			}
		})
		resultCard("结果", a.escOut)
	})
}

func (a *App) runEscape(op string) {
	src := a.escIn.Peek()
	a.escErr.Set("")
	var out string
	var err error
	switch op {
	case "unescape":
		layers := escape.UnescapeLayers(src)
		if len(layers) == 0 {
			out = "没有可解除的转义（内容未发生变化）。"
		} else {
			var b strings.Builder
			for i, l := range layers {
				fmt.Fprintf(&b, "── 第 %d 层 ──\n%s\n", i+1, l)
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
	}
	if err != nil {
		a.escErr.Set(err.Error())
		a.escOut.Set("")
		return
	}
	a.escOut.Set(out)
}
