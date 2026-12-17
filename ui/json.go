package ui

import (
	"strings"

	s "github.com/egoist/mygo/style"
	mgo "github.com/egoist/mygo/ui"
	"github.com/lishuangquan1987/mygo-antdesign/v2/ant"

	"github.com/lishuangquan1987/tol/internal/i18n"
	"github.com/lishuangquan1987/tol/internal/tools/jsonx"
)

const sampleJSON = `{
  "id": 1024,
  "name": "tol",
  "tags": ["json", "toolbox"],
  "user": {"email": "dev@example.com", "active": true},
  "scores": [90, 85, 77]
}`

func (a *App) jsonPage() {
	c := mgo.Current()
	t := mgo.Untrack(c.Theme)
	lang := a.lang.Peek()
	tr := func(key string, args ...any) string { return i18n.T(lang, key, args...) }
	col := mgo.Column().Style(s.Width(s.Fill), s.Padding(t.Space(5)), s.Gap(t.Space(4)))
	col.Children(func() {
		ant.Title(tr("json.title"), ant.H3)
		ant.Paragraph(tr("json.desc"))

		ant.TextArea(a.jsonIn,
			ant.Placeholder(tr("json.placeholder")),
			ant.TextAreaRows(10),
			ant.AriaLabel(tr("json.aria")))

		mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Align(s.Center), s.Wrap(true)).Children(func() {
			mgo.Dynamic(func() {
				ant.Segmented(a.jsonIndent, []string{tr("json.seg2"), tr("json.seg4"), tr("json.segtab")})
				ant.Checkbox(a.jsonSort, tr("json.sort"))
			})
			ant.Button(tr("json.format"), ant.Primary(), ant.OnClick(func() { a.runJSON("format") }))
			ant.Button(tr("json.minify"), ant.OnClick(func() { a.runJSON("minify") }))
			ant.Button(tr("json.validate"), ant.OnClick(func() { a.runJSON("validate") }))
			ant.Button(tr("json.gen_go"), ant.OnClick(func() { a.runJSON("go") }))
			ant.Button(tr("json.gen_ts"), ant.OnClick(func() { a.runJSON("ts") }))
			ant.Button(tr("json.stream_format"), ant.OnClick(func() { a.runJSON("stream_format") }))
			ant.Button(tr("json.stream_minify"), ant.OnClick(func() { a.runJSON("stream_minify") }))
			ant.Button(tr("json.ndjson"), ant.OnClick(func() { a.runJSON("ndjson") }))
			ant.Button(tr("common.fill_sample"), ant.ButtonText(), ant.OnClick(func() { a.jsonIn.Set(sampleJSON) }))
		})

		mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Align(s.Center)).Children(func() {
			mgo.Column().Style(s.Width(s.Fill), s.Grow(1)).Children(func() {
				ant.TextInput(a.jsonJQ,
					ant.Placeholder(tr("json.jq_placeholder")),
					ant.AriaLabel(tr("json.jq_aria")))
			})
			ant.Button(tr("json.jq_run"), ant.OnClick(func() { a.runJSON("jq") }))
		})

		a.errorAlert(a.jsonErr)

		ant.Paragraph(tr("json.stream_note"), ant.TextSecondary())

		mgo.Dynamic(func() {
			out := a.jsonOut.Get()
			if strings.TrimSpace(out) == "" {
				return
			}
			title := tr("json.result")
			switch a.jsonGen.Get() {
			case 1:
				title = tr("json.go_struct")
			case 2:
				title = tr("json.ts_interface")
			}
			ant.Card(title, func() {
				ant.CodeBlock(a.clip(out))
				ant.Button(tr("common.copy_result"), ant.ButtonText(), ant.OnClick(func() { copyText(a.jsonOut.Peek()) }))
			})
		})
	})
}

func (a *App) jsonIndentStr() string {
	switch a.jsonIndent.Peek() {
	case 1:
		return "    "
	case 2:
		return "\t"
	default:
		return "  "
	}
}

func (a *App) runJSON(op string) {
	src := a.jsonIn.Peek()
	a.lastJSONOp = op
	a.jsonErr.Set("")
	a.jsonGen.Set(0)
	fail := func(err error) {
		a.jsonErr.Set(a.errText(err))
		a.jsonOut.Set("")
	}
	switch op {
	case "format":
		out, err := jsonx.Format(src, jsonx.Options{Indent: a.jsonIndentStr(), SortKeys: a.jsonSort.Peek()})
		if err != nil {
			fail(err)
			return
		}
		a.jsonOut.Set(out)
	case "minify":
		out, err := jsonx.Minify(src)
		if err != nil {
			fail(err)
			return
		}
		a.jsonOut.Set(out)
	case "validate":
		if err := jsonx.Validate(src); err != nil {
			fail(err)
			return
		}
		a.jsonOut.Set(a.t("json.validate_ok"))
	case "jq":
		out, err := jsonx.Query(src, a.jsonJQ.Peek())
		if err != nil {
			fail(err)
			return
		}
		if out == "" {
			out = a.t("json.jq_empty")
		}
		a.jsonOut.Set(out)
	case "go":
		out, err := jsonx.ToGoStruct(src, "Root")
		if err != nil {
			fail(err)
			return
		}
		a.jsonGen.Set(1)
		a.jsonOut.Set(out)
	case "stream_format":
		out, err := jsonx.FormatStream(src, jsonx.Options{Indent: a.jsonIndentStr(), SortKeys: a.jsonSort.Peek()})
		if err != nil {
			fail(err)
			return
		}
		a.jsonOut.Set(out)
	case "stream_minify":
		out, err := jsonx.MinifyStream(src)
		if err != nil {
			fail(err)
			return
		}
		a.jsonOut.Set(out)
	case "ndjson":
		out, err := jsonx.FormatNDJSON(src, jsonx.Options{Indent: a.jsonIndentStr()})
		if err != nil {
			fail(err)
			return
		}
		a.jsonOut.Set(out)
	case "ts":
		out, err := jsonx.ToTSInterface(src, "Root")
		if err != nil {
			fail(err)
			return
		}
		a.jsonGen.Set(2)
		a.jsonOut.Set(out)
	}
	a.pushHistory("json", src)
}
