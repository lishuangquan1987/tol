package ui

import (
	s "github.com/egoist/mygo/style"
	mgo "github.com/egoist/mygo/ui"
	"github.com/lishuangquan1987/mygo-antdesign/v2/ant"

	"github.com/lishuangquan1987/tol/internal/i18n"
	"github.com/lishuangquan1987/tol/internal/tools/diffx"
)

const (
	sampleDiffA = "line 1\nline 2\nline 3\nline 4"
	sampleDiffB = "line 1\nline 2 changed\nline 3\nline 4\nline 5"
)

func (a *App) diffPage() {
	c := mgo.Current()
	t := mgo.Untrack(c.Theme)
	lang := a.lang.Peek()
	tr := func(key string, args ...any) string { return i18n.T(lang, key, args...) }
	col := a.pageColumn(t)
	col.Children(func() {
		ant.Title(tr("diff.title"), ant.H3)
		ant.Paragraph(tr("diff.desc"))

		rows := 12
		if a.isMobile() {
			rows = 8
		}
		pane := func(labelKey, phKey, ariaKey string, sig *mgo.Signal[string]) {
			mgo.Column().Style(s.Width(s.Fill), s.Grow(1), s.MinWidth(0), s.Gap(t.Space(2))).Children(func() {
				ant.Paragraph(tr(labelKey), ant.TextStrong())
				textArea(sig, ant.Placeholder(tr(phKey)), ant.TextAreaRows(rows), ant.AriaLabel(tr(ariaKey)))
			})
		}
		if a.isMobile() {
			mgo.Column().Style(s.Width(s.Fill), s.Gap(t.Space(3))).Children(func() {
				pane("diff.left_label", "diff.left_ph", "diff.left_aria", a.diffA)
				pane("diff.right_label", "diff.right_ph", "diff.right_aria", a.diffB)
			})
		} else {
			row := mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(3)))
			row.Children(func() {
				pane("diff.left_label", "diff.left_ph", "diff.left_aria", a.diffA)
				pane("diff.right_label", "diff.right_ph", "diff.right_aria", a.diffB)
			})
		}

		// 桌面端选项与操作合为一条工具栏（左侧选项、右侧按钮），移动端上下两行。
		if a.isMobile() {
			mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(3)), s.Wrap(true), s.Align(s.Center)).Children(func() {
				ant.Checkbox(a.diffIgnoreSpace, tr("diff.ignore_space"), ant.OnChange(a.rerunDiff))
				ant.Checkbox(a.diffIgnoreCase, tr("diff.ignore_case"), ant.OnChange(a.rerunDiff))
			})
			mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Wrap(true)).Children(func() {
				ant.Button(tr("diff.run"), ant.Primary(), ant.OnClick(a.runDiff))
				ant.Button(tr("common.fill_sample"), ant.ButtonText(), ant.OnClick(func() {
					a.diffA.Set(sampleDiffA)
					a.diffB.Set(sampleDiffB)
				}))
				a.clearButton(a.diffA, a.diffB, a.diffOut, a.diffUni, a.diffSum, a.diffWord, a.diffNote)
			})
		} else {
			mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(3)), s.Align(s.Center), s.Wrap(true)).Children(func() {
				ant.Checkbox(a.diffIgnoreSpace, tr("diff.ignore_space"), ant.OnChange(a.rerunDiff))
				ant.Checkbox(a.diffIgnoreCase, tr("diff.ignore_case"), ant.OnChange(a.rerunDiff))
				mgo.Box().Style(s.Grow(1))
				ant.Button(tr("common.fill_sample"), ant.ButtonText(), ant.OnClick(func() {
					a.diffA.Set(sampleDiffA)
					a.diffB.Set(sampleDiffB)
				}))
				a.clearButton(a.diffA, a.diffB, a.diffOut, a.diffUni, a.diffSum, a.diffWord, a.diffNote)
				ant.Button(tr("diff.run"), ant.Primary(), ant.OnClick(a.runDiff))
			})
		}

		mgo.Dynamic(func() {
			if st := a.diffSum.Get(); st != "" {
				ant.Paragraph(st, ant.TextStrong())
			}
		})
		a.errorAlert(a.diffNote)

		a.resultCard(tr("diff.word_title"), a.diffWord)
		a.resultCard(tr("diff.lines_title"), a.diffOut)
		a.resultCard(tr("diff.unified_title"), a.diffUni)
	})
}

func (a *App) rerunDiff() {
	if a.diffSum.Peek() != "" || a.diffOut.Peek() != "" {
		a.suppressHis = true
		a.runDiff()
		a.suppressHis = false
	}
}

func (a *App) runDiff() {
	left := a.diffA.Peek()
	right := a.diffB.Peek()
	opt := diffx.Options{
		IgnoreSpace: a.diffIgnoreSpace.Peek(),
		IgnoreCase:  a.diffIgnoreCase.Peek(),
	}
	lines, limited := diffx.LinesGuardOpt(left, right, opt, diffx.DefaultLimit())
	if limited {
		a.diffNote.Set(a.t("diff.guard_note"))
	} else {
		a.diffNote.Set("")
	}
	st := diffx.Count(lines)
	a.diffSum.Set(a.t("diff.sum", st.Added, st.Removed, st.Same))
	if len(left)+len(right) > 200*1024 {
		a.diffWord.Set(a.t("diff.word_too_large"))
	} else {
		a.diffWord.Set(diffx.RenderInline(diffx.Words(left, right, opt)))
	}
	if len(lines) > 20000 {
		a.diffOut.Set(a.t("diff.too_many"))
		a.diffUni.Set("")
		return
	}
	a.diffOut.Set(diffx.Render(lines))
	a.diffUni.Set(diffx.UnifiedOpt(left, right, "a.txt", "b.txt", opt))
	a.pushHistory("diff", left)
}
