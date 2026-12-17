package ui

import (
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	mgo "github.com/egoist/mygo/ui"
	"github.com/lishuangquan1987/mygo-antdesign/v2/ant"

	"github.com/lishuangquan1987/tol/internal/tools/hashx"
)

func (a *App) hashPage() {
	c := mgo.Current()
	t := mgo.Untrack(c.Theme)
	col := mgo.Column().Style(s.Width(s.Fill), s.Padding(t.Space(5)), s.Gap(t.Space(4)))
	col.Children(func() {
		ant.Title("哈希与生成", ant.H3)
		ant.Paragraph("常用摘要（MD5 / SHA-1 / SHA-256 / SHA-512 / CRC32）、UUID v4，以及可配置规则的密码生成器。")

		ant.TextArea(a.hashIn,
			ant.Placeholder("输入要计算摘要的文本"),
			ant.TextAreaRows(6),
			ant.AriaLabel("待计算文本"))

		mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Wrap(true)).Children(func() {
			ant.Button("计算哈希", ant.Primary(), ant.OnClick(a.runHash))
			ant.Button("生成 UUID", ant.OnClick(a.runUUID))
			ant.Button("填入示例", ant.ButtonText(), ant.OnClick(func() { a.hashIn.Set("hello tol") }))
		})

		resultCard("哈希结果", a.hashOut)
		resultCard("UUID（v4）", a.uuidOut)

		ant.Card("密码生成器", func() {
			row := mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(3)), s.Align(s.Center), s.Wrap(true))
			row.Children(func() {
				ant.Paragraph("长度")
				mgo.Column().Style(s.Width(t.Space(24))).Children(func() {
					ant.NumberInput(a.pwLen, ant.NumberRange(4, 128), ant.NumberStep(1), ant.AriaLabel("密码长度"))
				})
			})
			opts := mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(3)), s.Wrap(true))
			opts.Children(func() {
				ant.Checkbox(a.pwUpper, "大写 A-Z")
				ant.Checkbox(a.pwLower, "小写 a-z")
				ant.Checkbox(a.pwDigit, "数字 0-9")
				ant.Checkbox(a.pwSym, "符号 !@#$…")
				ant.Checkbox(a.pwNoAmb, "排除易混字符 0O1lI")
			})
			ant.Button("生成密码", ant.Primary(), ant.OnClick(a.runPassword))

			mgo.Dynamic(func() {
				pw := a.pwOut.Get()
				score := a.pwScore.Get()
				if pw == "" {
					return
				}
				mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Align(s.Center), s.Wrap(true)).Children(func() {
					ant.CodeBlock(pw)
					ant.Tag("强度：" + score)
					ant.Button("复制", ant.ButtonText(), ant.OnClick(func() { copyText(a.pwOut.Peek()) }))
				})
			})
		})
	})
}

func (a *App) runHash() {
	text := a.hashIn.Peek()
	if text == "" {
		a.hashOut.Set("")
		return
	}
	var b strings.Builder
	for _, it := range hashx.Hashes(text) {
		fmt.Fprintf(&b, "%-8s %s\n", it.Name, it.Value)
	}
	a.hashOut.Set(strings.TrimRight(b.String(), "\n"))
}

func (a *App) runUUID() {
	u, err := hashx.UUIDv4()
	if err != nil {
		a.uuidOut.Set("生成失败：" + err.Error())
		return
	}
	a.uuidOut.Set(u)
}

func (a *App) runPassword() {
	pw, err := hashx.Password(hashx.PasswordOptions{
		Length:           int(a.pwLen.Peek()),
		Upper:            a.pwUpper.Peek(),
		Lower:            a.pwLower.Peek(),
		Digits:           a.pwDigit.Peek(),
		Symbols:          a.pwSym.Peek(),
		ExcludeAmbiguous: a.pwNoAmb.Peek(),
	})
	if err != nil {
		a.pwOut.Set("")
		a.pwScore.Set("错误：" + err.Error())
		return
	}
	a.pwOut.Set(pw)
	_, label := hashx.Strength(pw)
	a.pwScore.Set(label)
}
