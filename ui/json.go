package ui

import (
	"fmt"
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

const sampleSchema = `{
  "type": "object",
  "required": ["id", "name"],
  "properties": {
    "id": {"type": "integer", "minimum": 1},
    "name": {"type": "string", "minLength": 1},
    "tags": {"type": "array", "items": {"type": "string"}},
    "user": {
      "type": "object",
      "required": ["email"],
      "properties": {"email": {"type": "string"}},
      "additionalProperties": false
    }
  }
}`

func (a *App) jsonPage() {
	c := mgo.Current()
	t := mgo.Untrack(c.Theme)
	lang := a.lang.Peek()
	tr := func(key string, args ...any) string { return i18n.T(lang, key, args...) }
	col := a.pageColumn(t)
	col.Children(func() {
		ant.Title(tr("json.title"), ant.H3)
		ant.Paragraph(tr("json.desc"))

		textArea(a.jsonIn,
			ant.Placeholder(tr("json.placeholder")),
			ant.TextAreaRows(10),
			ant.AriaLabel(tr("json.aria")))

		// 输入选项一行：缩进风格 / 键排序 / 非 ASCII 转义，填充示例靠右。
		mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(3)), s.Align(s.Center), s.Wrap(true)).Children(func() {
			mgo.Dynamic(func() {
				ant.Segmented(a.jsonIndent, []string{tr("json.seg2"), tr("json.seg4"), tr("json.segtab")})
				ant.Checkbox(a.jsonSort, tr("json.sort"))
			})
			ant.Checkbox(a.jsonEscapeASCII, tr("json.escape_ascii"))
			mgo.Box().Style(s.Grow(1))
			ant.Button(tr("common.fill_sample"), ant.ButtonText(), ant.OnClick(func() { a.jsonIn.Set(sampleJSON) }))
			a.clearButton(a.jsonIn, a.jsonOut, a.jsonErr)
		})
		// 操作按钮单独一行，按“格式化 / 生成代码 / 流式处理”分组排列。
		mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Align(s.Center), s.Wrap(true)).Children(func() {
			ant.Button(tr("json.format"), ant.Primary(), ant.OnClick(func() { a.runJSON("format") }))
			ant.Button(tr("json.minify"), ant.OnClick(func() { a.runJSON("minify") }))
			ant.Button(tr("json.validate"), ant.OnClick(func() { a.runJSON("validate") }))
			ant.Button(tr("json.gen_go"), ant.OnClick(func() { a.runJSON("go") }))
			ant.Button(tr("json.gen_ts"), ant.OnClick(func() { a.runJSON("ts") }))
			ant.Button(tr("json.stream_format"), ant.OnClick(func() { a.runJSON("stream_format") }))
			ant.Button(tr("json.stream_minify"), ant.OnClick(func() { a.runJSON("stream_minify") }))
			ant.Button(tr("json.ndjson"), ant.OnClick(func() { a.runJSON("ndjson") }))
		})

		a.inlineFieldRow(t, func() {
			ant.TextInput(a.jsonJQ,
				ant.Placeholder(tr("json.jq_placeholder")),
				ant.AriaLabel(tr("json.jq_aria")))
		}, func() {
			ant.Button(tr("json.jq_run"), ant.OnClick(func() { a.runJSON("jq") }))
		})

		ant.Card(tr("json.compare_label"), func() {
			textArea(a.jsonInB,
				ant.Placeholder(tr("json.b_placeholder")),
				ant.TextAreaRows(6),
				ant.AriaLabel(tr("json.b_aria")))
			mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Wrap(true), s.Align(s.Center)).Children(func() {
				ant.Button(tr("json.struct_diff"), ant.OnClick(func() { a.runJSON("struct_diff") }))
				ant.Button(tr("json.schema_check"), ant.OnClick(func() { a.runJSON("schema") }))
				ant.Button(tr("json.schema_sample"), ant.ButtonText(), ant.OnClick(func() { a.jsonInB.Set(sampleSchema) }))
				ant.Button(tr("common.fill_sample"), ant.ButtonText(), ant.OnClick(func() {
					a.jsonIn.Set(sampleJSON)
					a.jsonInB.Set(`{"id":1024,"name":"tol-next","tags":["json","toolbox","cli"],"user":{"email":"dev@example.com","role":"maintainer"},"scores":[90,85]}`)
				}))
			})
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
			case 3:
				title = tr("json.diff_title")
			case 4:
				title = tr("json.schema_title")
			}
			ant.Card(title, func() {
				a.codeBlock(a.clip(out))
				ant.Button(tr("common.copy_result"), ant.ButtonText(), ant.OnClick(func() { a.copyText(a.jsonOut.Peek()) }))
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
	opt := jsonx.Options{Indent: a.jsonIndentStr(), SortKeys: a.jsonSort.Peek(), EscapeNonASCII: a.jsonEscapeASCII.Peek()}
	switch op {
	case "format":
		out, err := jsonx.Format(src, opt)
		if err != nil {
			fail(err)
			return
		}
		a.jsonOut.Set(out)
	case "minify":
		out, err := jsonx.Format(src, jsonx.Options{EscapeNonASCII: a.jsonEscapeASCII.Peek()})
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
		out, err := jsonx.FormatStream(src, opt)
		if err != nil {
			fail(err)
			return
		}
		a.jsonOut.Set(out)
	case "stream_minify":
		out, err := jsonx.FormatStream(src, jsonx.Options{EscapeNonASCII: a.jsonEscapeASCII.Peek()})
		if err != nil {
			fail(err)
			return
		}
		a.jsonOut.Set(out)
	case "struct_diff":
		if strings.TrimSpace(a.jsonInB.Peek()) == "" {
			fail(i18n.E("json.b_empty"))
			return
		}
		changes, err := jsonx.StructDiff(src, a.jsonInB.Peek())
		if err != nil {
			fail(err)
			return
		}
		a.jsonGen.Set(3)
		if len(changes) == 0 {
			a.jsonOut.Set(a.t("json.diff_same"))
			break
		}
		lang := a.lang.Peek()
		var b strings.Builder
		fmt.Fprintf(&b, "%s\n", i18n.T(lang, "json.diff_head", len(changes)))
		for _, c := range changes {
			switch c.Kind {
			case "added":
				b.WriteString(i18n.T(lang, "json.diff_added", c.Path, c.New) + "\n")
			case "removed":
				b.WriteString(i18n.T(lang, "json.diff_removed", c.Path, c.Old) + "\n")
			default:
				b.WriteString(i18n.T(lang, "json.diff_changed", c.Path, c.Old, c.New) + "\n")
			}
		}
		a.jsonOut.Set(strings.TrimRight(b.String(), "\n"))
	case "schema":
		if strings.TrimSpace(a.jsonInB.Peek()) == "" {
			fail(i18n.E("json.b_empty"))
			return
		}
		issues, err := jsonx.ValidateSchema(src, a.jsonInB.Peek())
		if err != nil {
			fail(err)
			return
		}
		a.jsonGen.Set(4)
		if len(issues) == 0 {
			a.jsonOut.Set(a.t("json.schema_ok"))
			break
		}
		lang := a.lang.Peek()
		var b strings.Builder
		fmt.Fprintf(&b, "%s\n", i18n.T(lang, "json.schema_issues", len(issues)))
		for _, is := range issues {
			b.WriteString(is.Localize(lang) + "\n")
		}
		a.jsonOut.Set(strings.TrimRight(b.String(), "\n"))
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
