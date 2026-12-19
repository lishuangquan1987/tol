package ui

import (
	"strings"

	s "github.com/egoist/mygo/style"
	mgo "github.com/egoist/mygo/ui"
	"github.com/lishuangquan1987/mygo-antdesign/v2/ant"

	"github.com/lishuangquan1987/tol/internal/i18n"
	"github.com/lishuangquan1987/tol/internal/tools/textx"
)

func (a *App) textPage() {
	c := mgo.Current()
	t := mgo.Untrack(c.Theme)
	lang := a.lang.Peek()
	tr := func(key string, args ...any) string { return i18n.T(lang, key, args...) }
	col := a.pageColumn(t)
	col.Children(func() {
		ant.Title(tr("text.title"), ant.H3)
		ant.Paragraph(tr("text.desc"))

		textArea(a.textIn,
			ant.Placeholder(tr("text.placeholder")),
			ant.TextAreaRows(8),
			ant.AriaLabel(tr("text.aria")))

		mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Wrap(true), s.Align(s.Center)).Children(func() {
			ant.Button(tr("common.fill_sample"), ant.ButtonText(), ant.OnClick(func() { a.textIn.Set(tr("text.sample")) }))
			ant.Button(tr("common.clear"), ant.ButtonText(), ant.OnClick(func() {
				a.textIn.Set("")
				a.textOut.Set("")
				a.textFind.Set("")
				a.textRepl.Set("")
				a.textIgnoreCase.Set(false)
			}))
		})

		// 实时文本统计：字符 / 不含空白 / 字节 / 行 / 单词 / 汉字 / 预计阅读时间。
		mgo.Dynamic(func() {
			v := a.textIn.Get()
			if v == "" {
				return
			}
			st := textx.StatsOf(v)
			ant.Card(tr("text.stats_title"), func() {
				ant.Paragraph(tr("text.stats_summary",
					st.Runes, st.RunesNoSpace, st.Bytes, st.Lines,
					st.NonEmptyLines, st.Words, st.CJK, st.ReadingSeconds), ant.TextStrong())
			})
		})

		opBtn := func(key, op string) {
			opID := op
			ant.Button(tr(key), ant.OnClick(func() { a.applyText(opID) }))
		}
		card := func(titleKey string, buttons func()) {
			ant.Card(tr(titleKey), func() {
				mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Wrap(true), s.Align(s.Center)).Children(buttons)
			})
		}

		card("text.lines_title", func() {
			opBtn("text.op_strip_blank", "strip_blank")
			opBtn("text.op_dedupe", "dedupe")
			opBtn("text.op_dedupe_ci", "dedupe_ci")
			opBtn("text.op_sort_asc", "sort_asc")
			opBtn("text.op_sort_desc", "sort_desc")
			opBtn("text.op_sort_len", "sort_len")
			opBtn("text.op_reverse_lines", "reverse_lines")
		})
		card("text.clean_title", func() {
			opBtn("text.op_trim", "trim")
			opBtn("text.op_trim_lines", "trim_lines")
			opBtn("text.op_collapse_spaces", "collapse_spaces")
			opBtn("text.op_strip_bom", "strip_bom")
			opBtn("text.op_full_to_half", "full_to_half")
			opBtn("text.op_half_to_full", "half_to_full")
		})
		card("text.case_title", func() {
			opBtn("text.op_upper", "upper")
			opBtn("text.op_lower", "lower")
			opBtn("text.op_title", "title")
			opBtn("text.op_reverse_text", "reverse_text")
			opBtn("text.op_crlf_to_lf", "crlf_to_lf")
			opBtn("text.op_lf_to_crlf", "lf_to_crlf")
		})

		ant.Card(tr("text.replace_title"), func() {
			mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(3)), s.Wrap(true), s.Align(s.End)).Children(func() {
				field := func(labelKey, phKey, ariaKey string, sig *mgo.Signal[string]) {
					mgo.Column().Style(a.fieldStyle(), s.MinWidth(t.Space(20)), s.Gap(t.Space(1))).Children(func() {
						ant.Paragraph(tr(labelKey), ant.TextStrong())
						ant.TextInput(sig,
							ant.Placeholder(tr(phKey)),
							ant.AriaLabel(tr(ariaKey)))
					})
				}
				field("text.find", "text.find_ph", "text.find_aria", a.textFind)
				field("text.repl", "text.repl_ph", "text.repl_aria", a.textRepl)
				mgo.Column().Style(s.Gap(t.Space(1))).Children(func() {
					ant.Checkbox(a.textIgnoreCase, tr("text.ignore_case"))
					ant.Button(tr("text.replace_btn"), ant.OnClick(a.applyReplace))
				})
			})
		})

		mgo.Dynamic(func() {
			out := a.textOut.Get()
			if strings.TrimSpace(out) == "" {
				return
			}
			ant.Card(tr("text.result_title"), func() {
				a.codeBlock(a.clip(out))
				mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Wrap(true), s.Align(s.Center)).Children(func() {
					ant.Button(tr("common.copy_result"), ant.ButtonText(), ant.OnClick(func() { a.copyText(a.textOut.Peek()) }))
					ant.Button(tr("text.apply_input"), ant.ButtonText(), ant.OnClick(func() {
						out := a.textOut.Peek()
						a.textIn.Set(out)
						a.textOut.Set("")
					}))
				})
			})
		})
	})
}

func (a *App) applyText(op string) {
	src := a.textIn.Peek()
	if src == "" {
		a.textOut.Set("")
		return
	}
	a.textOut.Set(textx.Apply(src, op))
	a.pushHistory("text", src)
}

func (a *App) applyReplace() {
	src := a.textIn.Peek()
	find := a.textFind.Peek()
	if src == "" || find == "" {
		a.textOut.Set("")
		return
	}
	a.textOut.Set(textx.ReplaceAll(src, find, a.textRepl.Peek(), a.textIgnoreCase.Peek()))
	a.pushHistory("text", src)
}
