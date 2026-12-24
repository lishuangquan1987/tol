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
		hintParagraph(tr("hash.crack_desc"), ant.TextSecondary())

		textArea(a.crackIn, 2, tr("hash.crack_ph"), tr("hash.crack_aria"), a.onCrackInputChanged)
		mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(4)), s.Wrap(true), s.Align(s.Center)).Children(func() {
			ant.Checkbox(a.crackDict, tr("hash.crack_dict"))
			ant.Checkbox(a.crackDigits, tr("hash.crack_digits"))
			ant.Checkbox(a.crackLower, tr("hash.crack_lower"))
			ant.Checkbox(a.crackAlnum, tr("hash.crack_alnum"))
		})
		mgo.Dynamic(func() {
			running := a.crackRunning.Get()
			primary := func() {
				ant.Button(tr("hash.crack_local_run"), ant.Primary(), ant.Disabled(running), ant.OnClick(a.runCrack))
				if platform.IsDesktop() {
					ant.Button(tr("hash.crack_online_run"), ant.Disabled(running), ant.OnClick(a.runCrackOnline))
				}
			}
			secondary := func() {
				ant.Button(tr("common.fill_sample"), ant.ButtonText(), ant.Disabled(running), ant.OnClick(a.fillCrackSample))
				ant.Button(tr("common.clear"), ant.ButtonText(), ant.OnClick(a.clearCrack))
			}
			if a.isMobile() {
				// 主操作一行、示例 / 清空作为一组右对齐放在第二行，英文不再把 Clear
				// 单独甩到下一行行首。
				mgo.Column().Style(s.Width(s.Fill), s.Gap(t.Space(2))).Children(func() {
					mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Wrap(true), s.Align(s.Center)).Children(primary)
					mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Wrap(true), s.Justify(s.End), s.Align(s.Center)).Children(secondary)
				})
				return
			}
			mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Wrap(true), s.Align(s.Center)).Children(func() {
				primary()
				secondary()
			})
		})
		if !platform.IsDesktop() {
			hintParagraph(tr("hash.crack_online_desktop_only"), ant.TextSecondary())
		}
		mgo.Dynamic(func() {
			if a.crackRunning.Get() {
				aborting := a.crackAbortingSignal().Get()
				tip := tr("hash.crack_running")
				if aborting {
					tip = tr("hash.crack_aborting")
				}
				mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Align(s.Center), s.Wrap(true)).Children(func() {
					liveSpinner(ant.SpinnerTip(tip))
					if !aborting {
						ant.Button(tr("hash.crack_cancel"), ant.ButtonText(), ant.OnClick(a.cancelCrack))
					}
				})
				return
			}
			if e := a.crackErr.Get(); e != "" {
				a.errorAlert(a.crackErr)
				return
			}
			if out := a.crackOut.Get(); out != "" {
				mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Align(s.Center), s.Wrap(true)).Children(func() {
					a.codeBlock(out)
					a.copyFieldButton(ant.OnClick(func() { a.copyText(a.crackOut.Peek()) }))
				})
			}
		})
	})
}

// crackSampleMD5 是 "123456" 的 MD5：内置字典能直接命中，用来演示反查流程。
const crackSampleMD5 = "e10adc3949ba59abbe56e057f20f883e"

// fillCrackSample 填入示例哈希并立即本地反查。
func (a *App) fillCrackSample() {
	a.crackIn.Set(crackSampleMD5)
	a.runCrack()
}
