package ui

import (
	"strings"

	s "github.com/egoist/mygo/style"
	mgo "github.com/egoist/mygo/ui"
	"github.com/lishuangquan1987/mygo-antdesign/v2/ant"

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
	col := mgo.Column().Style(s.Width(s.Fill), s.Padding(t.Space(5)), s.Gap(t.Space(4)))
	col.Children(func() {
		ant.Title("JSON 工作台", ant.H3)
		ant.Paragraph("格式化、压缩、校验（报错带行列）、jq 查询，按样例生成 Go 结构体 / TypeScript 接口。支持 JSONC（注释与尾逗号）。")

		ant.TextArea(a.jsonIn,
			ant.Placeholder(`{"hello": "world"}`),
			ant.TextAreaRows(10),
			ant.AriaLabel("JSON 输入"))

		mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Align(s.Center), s.Wrap(true)).Children(func() {
			mgo.Dynamic(func() {
				ant.Segmented(a.jsonIndent, []string{"2 空格", "4 空格", "Tab"})
				ant.Checkbox(a.jsonSort, "按键名排序")
			})
			ant.Button("格式化", ant.Primary(), ant.OnClick(func() { a.runJSON("format") }))
			ant.Button("压缩", ant.OnClick(func() { a.runJSON("minify") }))
			ant.Button("校验", ant.OnClick(func() { a.runJSON("validate") }))
			ant.Button("生成 Go 结构体", ant.OnClick(func() { a.runJSON("go") }))
			ant.Button("生成 TS 接口", ant.OnClick(func() { a.runJSON("ts") }))
			ant.Button("填入示例", ant.ButtonText(), ant.OnClick(func() { a.jsonIn.Set(sampleJSON) }))
		})

		mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Align(s.Center)).Children(func() {
			mgo.Column().Style(s.Width(s.Fill), s.Grow(1)).Children(func() {
				ant.TextInput(a.jsonJQ,
					ant.Placeholder(`jq 表达式，例如：.tags[] 或 .user.email`),
					ant.AriaLabel("jq 表达式"))
			})
			ant.Button("执行 jq", ant.OnClick(func() { a.runJSON("jq") }))
		})

		mgo.Dynamic(func() {
			if e := a.jsonErr.Get(); e != "" {
				ant.Alert("出错", ant.AlertType(ant.StatusError), ant.AlertDescription(e))
			}
			out := a.jsonOut.Get()
			if strings.TrimSpace(out) == "" {
				return
			}
			title := "结果"
			switch a.jsonGen.Get() {
			case 1:
				title = "Go 结构体"
			case 2:
				title = "TypeScript 接口"
			}
			ant.Card(title, func() {
				ant.CodeBlock(clip(out))
				ant.Button("复制结果", ant.ButtonText(), ant.OnClick(func() { copyText(a.jsonOut.Peek()) }))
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
	a.jsonErr.Set("")
	a.jsonGen.Set(0)
	fail := func(err error) {
		a.jsonErr.Set(err.Error())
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
		a.jsonOut.Set("校验通过：JSON 语法合法。")
	case "jq":
		out, err := jsonx.Query(src, a.jsonJQ.Peek())
		if err != nil {
			fail(err)
			return
		}
		if out == "" {
			out = "（jq 没有返回结果）"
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
	case "ts":
		out, err := jsonx.ToTSInterface(src, "Root")
		if err != nil {
			fail(err)
			return
		}
		a.jsonGen.Set(2)
		a.jsonOut.Set(out)
	}
}
