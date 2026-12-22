package ui

import (
	s "github.com/egoist/mygo/style"
	mgo "github.com/egoist/mygo/ui"
	"github.com/lishuangquan1987/mygo-antdesign/v2/ant"

	"github.com/lishuangquan1987/tol/internal/i18n"
	"github.com/lishuangquan1987/tol/internal/platform"
)

// md5CrackPage 是「MD5 反查」页：从原哈希页拆出。本地字典 / 有限枚举与桌面端在线渠道的
// 逻辑仍在 hash.go（runCrack / runCrackOnline / onCrackInputChanged）。
func (a *App) md5CrackPage() {
	c := mgo.Current()
	t := mgo.Untrack(c.Theme)
	lang := a.lang.Peek()
	tr := func(key string, args ...any) string { return i18n.T(lang, key, args...) }
	col := a.pageColumn(t)
	col.Children(func() {
		ant.Title(tr("tool.md5crack.name"), ant.H3)
		ant.Paragraph(tr("md5crack.desc"))
		ant.Paragraph(tr("hash.crack_desc"), ant.TextSecondary())

		textArea(a.crackIn,
			2,
			ant.Placeholder(tr("hash.crack_ph")),
			ant.AriaLabel(tr("hash.crack_aria")),
			ant.OnChange(a.onCrackInputChanged))
		mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(4)), s.Wrap(true), s.Align(s.Center)).Children(func() {
			ant.Checkbox(a.crackDict, tr("hash.crack_dict"))
			ant.Checkbox(a.crackDigits, tr("hash.crack_digits"))
			ant.Checkbox(a.crackLower, tr("hash.crack_lower"))
			ant.Checkbox(a.crackAlnum, tr("hash.crack_alnum"))
		})
		mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Wrap(true)).Children(func() {
			ant.Button(tr("hash.crack_local_run"), ant.Primary(), ant.OnClick(a.runCrack))
			if platform.IsDesktop() {
				ant.Button(tr("hash.crack_online_run"), ant.OnClick(a.runCrackOnline))
			}
			ant.Button(tr("common.clear"), ant.ButtonText(), ant.OnClick(a.clearCrack))
		})
		if !platform.IsDesktop() {
			ant.Paragraph(tr("hash.crack_online_desktop_only"), ant.TextSecondary())
		}
		mgo.Dynamic(func() {
			if a.crackRunning.Get() {
				ant.Paragraph(tr("hash.crack_running"), ant.TextSecondary())
				return
			}
			if e := a.crackErr.Get(); e != "" {
				ant.Paragraph(e, ant.TextSecondary())
				return
			}
			if out := a.crackOut.Get(); out != "" {
				mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Align(s.Center), s.Wrap(true)).Children(func() {
					a.codeBlock(out)
					ant.Button(tr("common.copy"), ant.ButtonText(), ant.OnClick(func() { a.copyText(a.crackOut.Peek()) }))
				})
			}
		})
	})
}
