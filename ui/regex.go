package ui

import (
	"fmt"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	mgo "github.com/egoist/mygo/ui"
	"github.com/lishuangquan1987/mygo-antdesign/v2/ant"

	"github.com/lishuangquan1987/tol/internal/tools/regexx"
)

const (
	sampleRegexPattern = `(\w+)=(\w+)`
	sampleRegexInput   = "name=tol version=0.1 mode=local"
)

func (a *App) regexPage() {
	c := mgo.Current()
	t := mgo.Untrack(c.Theme)
	col := mgo.Column().Style(s.Width(s.Fill), s.Padding(t.Space(5)), s.Gap(t.Space(4)))
	col.Children(func() {
		ant.Title("正则测试", ant.H3)
		ant.Paragraph("RE2 语法（线性时间，不会有回溯爆炸）；支持捕获组与 $1 替换。注意：RE2 不支持前后瞻 (?<=) 与反向引用。")

		ant.TextInput(a.rePattern,
			ant.Placeholder(`(\w+)=(\w+)`),
			ant.AriaLabel("正则表达式"))

		ant.TextArea(a.reInput,
			ant.Placeholder("测试文本"),
			ant.TextAreaRows(6),
			ant.AriaLabel("测试文本"))

		mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Align(s.Center)).Children(func() {
			mgo.Column().Style(s.Width(s.Fill), s.Grow(1)).Children(func() {
				ant.TextInput(a.reRepl,
					ant.Placeholder(`替换为（可空）；支持 $1、${name}`),
					ant.AriaLabel("替换表达式"))
			})
			ant.Button("匹配", ant.Primary(), ant.OnClick(func() { a.runRegex("find") }))
			ant.Button("替换", ant.OnClick(func() { a.runRegex("replace") }))
			ant.Button("填入示例", ant.ButtonText(), ant.OnClick(func() {
				a.rePattern.Set(sampleRegexPattern)
				a.reInput.Set(sampleRegexInput)
			}))
		})

		mgo.Dynamic(func() {
			if e := a.reErr.Get(); e != "" {
				ant.Alert("出错", ant.AlertType(ant.StatusError), ant.AlertDescription(e))
			}
		})
		resultCard("结果", a.reOut)
	})
}

func (a *App) runRegex(mode string) {
	pattern := a.rePattern.Peek()
	input := a.reInput.Peek()
	a.reErr.Set("")
	switch mode {
	case "find":
		res, err := regexx.Find(pattern, input)
		if err != nil {
			a.reErr.Set(err.Error())
			a.reOut.Set("")
			return
		}
		var b strings.Builder
		fmt.Fprintf(&b, "共 %d 处匹配\n", len(res.Matches))
		if len(res.Matches) == 0 {
			b.WriteString("（没有匹配到任何内容）\n")
		}
		for i, m := range res.Matches {
			fmt.Fprintf(&b, "\n#%d 位置 %d：%s\n", i+1, m.Index, m.Text)
			for j, g := range m.Groups {
				name := g.Name
				if name == "" {
					name = "$" + strconv.Itoa(j+1)
				}
				val := g.Value
				if !g.Set {
					val = "(未参与匹配)"
				}
				fmt.Fprintf(&b, "   %s = %s\n", name, val)
			}
		}
		a.reOut.Set(strings.TrimRight(b.String(), "\n"))
	case "replace":
		out, err := regexx.Replace(pattern, input, a.reRepl.Peek())
		if err != nil {
			a.reErr.Set(err.Error())
			a.reOut.Set("")
			return
		}
		a.reOut.Set(out)
	}
}
