package ui

import (
	"fmt"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	mgo "github.com/egoist/mygo/ui"
	"github.com/lishuangquan1987/mygo-antdesign/v2/ant"

	"github.com/lishuangquan1987/tol/internal/i18n"
	"github.com/lishuangquan1987/tol/internal/tools/regexx"
)

const (
	sampleRegexPattern = `(\w+)=(\w+)`
	sampleRegexInput   = "name=tol version=0.1 mode=local"
)

func (a *App) regexPage() {
	c := mgo.Current()
	t := mgo.Untrack(c.Theme)
	lang := a.lang.Peek()
	tr := func(key string, args ...any) string { return i18n.T(lang, key, args...) }
	col := a.pageColumn(t)
	col.Children(func() {
		ant.Title(tr("regex.title"), ant.H3)
		ant.Paragraph(tr("regex.desc"))

		ant.TextInput(a.rePattern,
			ant.Placeholder(tr("regex.pattern_placeholder")),
			ant.AriaLabel(tr("regex.pattern_aria")))

		textArea(a.reInput,
			ant.Placeholder(tr("regex.input_placeholder")),
			ant.TextAreaRows(6),
			ant.AriaLabel(tr("regex.input_aria")))

		a.inlineFieldRow(t, func() {
			ant.TextInput(a.reRepl,
				ant.Placeholder(tr("regex.repl_placeholder")),
				ant.AriaLabel(tr("regex.repl_aria")))
		}, func() {
			ant.Button(tr("regex.find"), ant.Primary(), ant.OnClick(func() { a.runRegex("find") }))
			ant.Button(tr("regex.replace"), ant.OnClick(func() { a.runRegex("replace") }))
			ant.Button(tr("common.fill_sample"), ant.ButtonText(), ant.OnClick(func() {
				a.rePattern.Set(sampleRegexPattern)
				a.reInput.Set(sampleRegexInput)
			}))
			ant.Button(tr("common.clear"), ant.ButtonText(), ant.OnClick(func() {
				a.rePattern.Set("")
				a.reInput.Set("")
				a.reRepl.Set("")
				a.reOut.Set("")
				a.reErr.Set("")
				a.reCode.Set("")
				a.lastRegex = ""
			}))
		})

		mgo.Dynamic(func() {
			ant.Checkbox(a.rePCRE, tr("regex.pcre"), ant.OnChange(a.rerunRegex))
			if a.rePCRE.Get() {
				ant.Paragraph(tr("regex.pcre_on_hint"), ant.TextSecondary())
			} else {
				ant.Paragraph(tr("regex.pcre_off_hint"), ant.TextSecondary())
			}
		})

		ant.Card(tr("regex.presets_title"), func() {
			mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Wrap(true)).Children(func() {
				for _, p := range regexx.Presets {
					p := p
					ant.Button(tr("regex.preset."+p.Key), ant.OnClick(func() {
						a.rePattern.Set(p.Pattern)
					}))
				}
			})
		})

		ant.Card(tr("regex.code_title"), func() {
			mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Wrap(true)).Children(func() {
				ant.Button(tr("regex.code_go"), ant.OnClick(func() { a.genRegexCode("go") }))
				ant.Button(tr("regex.code_js"), ant.OnClick(func() { a.genRegexCode("js") }))
				ant.Button(tr("regex.code_python"), ant.OnClick(func() { a.genRegexCode("python") }))
			})
			a.resultCard(tr("regex.code_result"), a.reCode)
		})

		a.errorAlert(a.reErr)
		a.resultCard(tr("regex.result_title"), a.reOut)
	})
}

func (a *App) runRegex(mode string) {
	pattern := a.rePattern.Peek()
	input := a.reInput.Peek()
	a.lastRegex = mode
	a.reErr.Set("")
	pcre := a.rePCRE.Peek()
	switch mode {
	case "find":
		res, err := regexx.FindOpt(pattern, input, pcre)
		if err != nil {
			a.reErr.Set(a.errText(err))
			a.reOut.Set("")
			return
		}
		var b strings.Builder
		fmt.Fprintf(&b, "%s\n", a.t("regex.count", len(res.Matches)))
		if res.Truncated {
			b.WriteString(a.t("regex.truncated", regexx.MaxMatches) + "\n")
		}
		if len(res.Matches) == 0 {
			b.WriteString(a.t("regex.none") + "\n")
		}
		for i, m := range res.Matches {
			fmt.Fprintf(&b, "\n%s\n", a.t("regex.match_head", i+1, m.Index, m.Text))
			for j, g := range m.Groups {
				name := g.Name
				if name == "" {
					name = "$" + strconv.Itoa(j+1)
				}
				val := g.Value
				if !g.Set {
					val = a.t("regex.group_unmatched")
				}
				fmt.Fprintf(&b, "   %s = %s\n", name, val)
			}
		}
		a.reOut.Set(strings.TrimRight(b.String(), "\n"))
	case "replace":
		out, err := regexx.ReplaceOpt(pattern, input, a.reRepl.Peek(), pcre)
		if err != nil {
			a.reErr.Set(a.errText(err))
			a.reOut.Set("")
			return
		}
		a.reOut.Set(out)
	}
	a.pushHistory("regex", input)
}

func (a *App) rerunRegex() {
	if a.lastRegex == "" {
		return
	}
	if a.reOut.Peek() == "" && a.reErr.Peek() == "" {
		return
	}
	a.suppressHis = true
	a.runRegex(a.lastRegex)
	a.suppressHis = false
}

func (a *App) genRegexCode(lang string) {
	a.reErr.Set("")
	code, err := regexx.Code(lang, a.rePattern.Peek(), a.reInput.Peek(), a.reRepl.Peek())
	if err != nil {
		a.reErr.Set(a.errText(err))
		a.reCode.Set("")
		return
	}
	a.reCode.Set(code)
}
