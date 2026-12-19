package ui

import (
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	mgo "github.com/egoist/mygo/ui"
	"github.com/lishuangquan1987/mygo-antdesign/v2/ant"

	"github.com/lishuangquan1987/tol/internal/i18n"
	"github.com/lishuangquan1987/tol/internal/tools/hashx"
)

func (a *App) hashPage() {
	c := mgo.Current()
	t := mgo.Untrack(c.Theme)
	lang := a.lang.Peek()
	tr := func(key string, args ...any) string { return i18n.T(lang, key, args...) }
	col := a.pageColumn(t)
	col.Children(func() {
		ant.Title(tr("hash.title"), ant.H3)
		ant.Paragraph(tr("hash.desc"))

		textArea(a.hashIn,
			ant.Placeholder(tr("hash.placeholder")),
			ant.TextAreaRows(6),
			ant.AriaLabel(tr("hash.aria")))

		mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Wrap(true)).Children(func() {
			ant.Button(tr("hash.calc"), ant.Primary(), ant.OnClick(a.runHash))
			ant.Button(tr("hash.uuid"), ant.OnClick(a.runUUID))
			ant.Button(tr("common.fill_sample"), ant.ButtonText(), ant.OnClick(func() { a.hashIn.Set(tr("hash.sample")) }))
			a.clearButton(a.hashIn, a.hashOut)
		})

		a.resultCard(tr("hash.hash_result"), a.hashOut)
		a.resultCard(tr("hash.uuid_result"), a.uuidOut)

		ant.Card(tr("hash.pw_card"), func() {
			// 长度输入框占满“生成”按钮之外的全部宽度；移动端上下堆叠。
			pwField := func() {
				mgo.Column().Style(a.fieldStyle(), s.MinWidth(t.Space(22)), s.Gap(t.Space(1))).Children(func() {
					ant.Paragraph(tr("hash.length"), ant.TextStrong())
					ant.NumberInput(a.pwLen, ant.NumberRange(4, 128), ant.NumberStep(1), ant.AriaLabel(tr("hash.len_aria"))).Style(s.Width(s.Fill))
				})
			}
			if a.isMobile() {
				mgo.Column().Style(s.Width(s.Fill), s.Gap(t.Space(3))).Children(func() {
					pwField()
					mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Wrap(true), s.Align(s.Center)).Children(func() {
						ant.Button(tr("hash.gen_pw"), ant.Primary(), ant.OnClick(a.runPassword))
					})
				})
			} else {
				mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(3)), s.Align(s.End)).Children(func() {
					pwField()
					ant.Button(tr("hash.gen_pw"), ant.Primary(), ant.OnClick(a.runPassword))
				})
			}
			mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(4)), s.Wrap(true), s.Align(s.Center)).Children(func() {
				ant.Checkbox(a.pwUpper, tr("hash.opt_upper"))
				ant.Checkbox(a.pwLower, tr("hash.opt_lower"))
				ant.Checkbox(a.pwDigit, tr("hash.opt_digit"))
				ant.Checkbox(a.pwSym, tr("hash.opt_sym"))
				ant.Checkbox(a.pwNoAmb, tr("hash.opt_noamb"))
			})

			mgo.Dynamic(func() {
				pw := a.pwOut.Get()
				scoreKey := a.pwScore.Get()
				if e := a.pwErr.Get(); e != "" {
					ant.Paragraph(e, ant.TextSecondary())
					return
				}
				if pw == "" || scoreKey == "" {
					return
				}
				score := tr(scoreKey)
				actions := func() {
					mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Align(s.Center), s.Wrap(true)).Children(func() {
						ant.Tag(tr("hash.strength", score))
						ant.Button(tr("common.copy"), ant.ButtonText(), ant.OnClick(func() { a.copyText(a.pwOut.Peek()) }))
					})
				}
				if a.isMobile() {
					mgo.Column().Style(s.Width(s.Fill), s.Gap(t.Space(2))).Children(func() {
						a.codeBlock(pw)
						actions()
					})
					return
				}
				mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Align(s.Center), s.Wrap(true)).Children(func() {
					a.codeBlock(pw)
					actions()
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
	a.pushHistory("hash", text)
}

func (a *App) runUUID() {
	u, err := hashx.UUIDv4()
	if err != nil {
		a.uuidOut.Set(a.t("hash.gen_failed", a.errText(err)))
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
		a.pwErrRaw = err
		a.pwOut.Set("")
		a.pwScore.Set("")
		a.pwErr.Set(a.errText(err))
		return
	}
	a.pwErrRaw = nil
	a.pwErr.Set("")
	a.pwOut.Set(pw)
	_, scoreKey := hashx.Strength(pw)
	a.pwScore.Set(scoreKey)
}

// refreshPasswordTexts 在切换语言后只重译密码强度与错误文案，绝不重新随机生成密码，
// 避免用户已生成 / 复制的密码被悄悄替换。强度只改 scoreKey，密码本身保持不变。
func (a *App) refreshPasswordTexts() {
	if pw := a.pwOut.Peek(); pw != "" {
		if _, scoreKey := hashx.Strength(pw); scoreKey != "" {
			a.pwScore.Set(scoreKey)
		}
	}
	if a.pwErrRaw != nil {
		a.pwErr.Set(a.errText(a.pwErrRaw))
	}
}
