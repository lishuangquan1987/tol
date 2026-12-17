package ui

import (
	"fmt"

	s "github.com/egoist/mygo/style"
	mgo "github.com/egoist/mygo/ui"
	"github.com/lishuangquan1987/mygo-antdesign/v2/ant"

	"github.com/lishuangquan1987/tol/internal/tools/diffx"
)

const (
	sampleDiffA = "line 1\nline 2\nline 3\nline 4"
	sampleDiffB = "line 1\nline 2 changed\nline 3\nline 4\nline 5"
)

func (a *App) diffPage() {
	c := mgo.Current()
	t := mgo.Untrack(c.Theme)
	col := mgo.Column().Style(s.Width(s.Fill), s.Padding(t.Space(5)), s.Gap(t.Space(4)))
	col.Children(func() {
		ant.Title("文本对比", ant.H3)
		ant.Paragraph("行级 diff（Myers 算法）+ unified diff 输出。逐字符对比可在结果里看 + / - 行。")

		row := mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(3)))
		row.Children(func() {
			mgo.Column().Style(s.Width(s.Fill), s.Grow(1), s.Gap(t.Space(2))).Children(func() {
				ant.Paragraph("原文 A", ant.TextStrong())
				ant.TextArea(a.diffA, ant.Placeholder("原文"), ant.TextAreaRows(12), ant.AriaLabel("原文 A"))
			})
			mgo.Column().Style(s.Width(s.Fill), s.Grow(1), s.Gap(t.Space(2))).Children(func() {
				ant.Paragraph("修改后 B", ant.TextStrong())
				ant.TextArea(a.diffB, ant.Placeholder("修改后的文本"), ant.TextAreaRows(12), ant.AriaLabel("修改后 B"))
			})
		})

		mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Wrap(true)).Children(func() {
			ant.Button("对比", ant.Primary(), ant.OnClick(a.runDiff))
			ant.Button("填入示例", ant.ButtonText(), ant.OnClick(func() {
				a.diffA.Set(sampleDiffA)
				a.diffB.Set(sampleDiffB)
			}))
		})

		mgo.Dynamic(func() {
			if st := a.diffSum.Get(); st != "" {
				ant.Paragraph(st, ant.TextStrong())
			}
		})

		resultCard("行级差异（+ 新增 / - 删除 / 空格 未变）", a.diffOut)
		resultCard("unified diff", a.diffUni)
	})
}

func (a *App) runDiff() {
	left := a.diffA.Peek()
	right := a.diffB.Peek()
	lines := diffx.Lines(left, right)
	st := diffx.Count(lines)
	a.diffSum.Set(fmt.Sprintf("新增 %d 行 · 删除 %d 行 · 未变 %d 行", st.Added, st.Removed, st.Same))
	if len(lines) > 20000 {
		a.diffOut.Set("差异行数过多（超过 20000 行），已省略行级展示；请缩小对比范围。")
		a.diffUni.Set("")
		return
	}
	a.diffOut.Set(diffx.Render(lines))
	a.diffUni.Set(diffx.Unified(left, right, "a.txt", "b.txt"))
}
