package ui

import (
	"fmt"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	mgo "github.com/egoist/mygo/ui"
	"github.com/lishuangquan1987/mygo-antdesign/v2/ant"

	"github.com/lishuangquan1987/tol/internal/i18n"
	"github.com/lishuangquan1987/tol/internal/tools/namingx"
)

const (
	namingAutoDelay    = 160 * time.Millisecond
	namingAutoMaxBytes = 256 << 10
)

var namingStyles = []string{"snake", "camel", "pascal", "kebab", "const", "dot"}

type namingResult struct {
	Style string
	Value string
}

func namingStyleLabelKey(style string) string {
	switch style {
	case "snake":
		return "naming.style_snake"
	case "camel":
		return "naming.style_camel"
	case "pascal":
		return "naming.style_pascal"
	case "kebab":
		return "naming.style_kebab"
	case "const":
		return "naming.style_const"
	case "dot":
		return "naming.style_dot"
	}
	return style
}

func (a *App) namingPage() {
	c := mgo.Current()
	t := mgo.Untrack(c.Theme)
	lang := a.lang.Peek()
	tr := func(key string, args ...any) string { return i18n.T(lang, key, args...) }
	col := a.pageColumn(t)
	col.Children(func() {
		ant.Title(tr("naming.title"), ant.H3)
		ant.Paragraph(tr("naming.desc"))

		ant.TextInput(a.nameIn,
			ant.Placeholder(tr("naming.placeholder")),
			ant.AriaLabel(tr("naming.aria")),
			ant.OnChange(a.scheduleNaming))

		ant.Paragraph(tr("naming.live_hint", namingAutoMaxBytes/1024), ant.TextSecondary())
		mgo.Dynamic(func() {
			if a.nameAutoPaused.Get() {
				ant.Alert(tr("naming.live_paused_title"), ant.AlertType(ant.StatusWarning), ant.AlertDescription(tr("naming.live_paused_desc", namingAutoMaxBytes/1024)))
			}
		})

		mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Wrap(true), s.Align(s.Center)).Children(func() {
			ant.Button(tr("naming.convert"), ant.Primary(), ant.OnClick(a.runNaming))
			ant.Button(tr("common.fill_sample"), ant.ButtonText(), ant.OnClick(func() {
				a.nameIn.Set(tr("naming.sample"))
				a.runNaming()
			}))
			ant.Button(tr("common.clear"), ant.ButtonText(), ant.OnClick(a.clearNaming))
		})

		a.errorAlert(a.nameErr)
		a.namingResultCard(t, tr)
	})
}

// namingRow 展示一种命名风格：桌面标签定宽同排，手机标签 + 复制在上、值下一行。
func (a *App) namingRow(t *mgo.Theme, tr func(string, ...any) string, labelKey, value string) {
	label := tr(labelKey)
	if a.isMobile() {
		mgo.Column().Style(s.Width(s.Fill), s.Gap(t.Space(1))).Children(func() {
			mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Align(s.Center)).Children(func() {
				ant.Paragraph(label, ant.TextStrong())
				mgo.Box().Style(s.Grow(1))
				ant.Tooltip(tr("common.copy"), func() {
					ant.Button("", ant.ButtonIcon(ant.Copy),
						ant.AriaLabel(tr("naming.copy_field_aria", label)),
						ant.OnClick(func() { a.copyText(value) }))
				})
			})
			ant.Paragraph(value)
		})
		return
	}
	mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(3)), s.Align(s.Center)).Children(func() {
		mgo.Box().Style(s.Width(t.Space(35)), s.NoShrink(true)).Children(func() {
			ant.Paragraph(label, ant.TextStrong())
		})
		mgo.Box().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
			ant.Paragraph(value)
		})
		ant.Tooltip(tr("common.copy"), func() {
			ant.Button("", ant.ButtonIcon(ant.Copy),
				ant.AriaLabel(tr("naming.copy_field_aria", label)),
				ant.OnClick(func() { a.copyText(value) }))
		})
	})
}

// namingResultCard 一次列出全部六种命名风格，各自可复制；「复制全部文本」复制
// 兼容旧版的多行标签报告（nameOut）。
func (a *App) namingResultCard(t *mgo.Theme, tr func(string, ...any) string) {
	mgo.Dynamic(func() {
		ptr := a.nameResults.Get()
		if ptr == nil || len(*ptr) == 0 {
			return
		}
		results := *ptr
		ant.Card(tr("naming.result_title"), func() {
			mgo.Column().Style(s.Width(s.Fill), s.Gap(t.Space(3))).Children(func() {
				for _, res := range results {
					res := res
					a.namingRow(t, tr, namingStyleLabelKey(res.Style), res.Value)
				}
			})
			ant.Button(tr("naming.copy_all"), ant.ButtonText(), ant.OnClick(func() { a.copyText(a.nameOut.Peek()) }))
		})
	})
}

// scheduleNaming 在输入变化后 160 ms 自动生成全部六种命名风格（不写历史）；
// 输入 >256 KiB 清空过期结果并暂停，显式「转换」仍可立即运行。
func (a *App) scheduleNaming() {
	a.nameAutoGen++
	seq := a.nameAutoGen
	if len(a.nameIn.Peek()) > namingAutoMaxBytes {
		a.nameOut.Set("")
		a.nameErr.Set("")
		a.nameResults.Set(nil)
		a.nameAutoPaused.Set(true)
		return
	}
	a.nameAutoPaused.Set(false)
	time.AfterFunc(namingAutoDelay, func() {
		a.postUI(func() {
			if seq != a.nameAutoGen {
				return
			}
			a.runNamingNow(false)
		})
	})
}

// runNaming 是显式入口：取消待执行自动任务并立即转换，成功时记录历史。
func (a *App) runNaming() {
	a.nameAutoGen++
	a.runNamingNow(true)
}

func (a *App) runNamingNow(record bool) {
	a.nameAutoPaused.Set(false)
	a.nameErr.Set("")
	src := a.nameIn.Peek()
	if strings.TrimSpace(src) == "" {
		a.nameOut.Set("")
		a.nameResults.Set(nil)
		return
	}
	tr := a.t
	results := make([]namingResult, 0, len(namingStyles))
	var b strings.Builder
	for _, style := range namingStyles {
		out, err := namingx.To(src, style)
		if err != nil {
			a.nameErr.Set(a.errText(err))
			a.nameOut.Set("")
			a.nameResults.Set(nil)
			return
		}
		results = append(results, namingResult{Style: style, Value: out})
		fmt.Fprintf(&b, "%s: %s\n", tr(namingStyleLabelKey(style)), out)
	}
	a.nameOut.Set(strings.TrimRight(b.String(), "\n"))
	a.nameResults.Set(&results)
	if record {
		a.pushHistory("naming", src)
	}
}

// clearNaming 取消待执行自动转换并清空输入 / 结果 / 错误 / 暂停。
func (a *App) clearNaming() {
	a.nameAutoGen++
	a.nameIn.Set("")
	a.nameOut.Set("")
	a.nameErr.Set("")
	a.nameResults.Set(nil)
	a.nameAutoPaused.Set(false)
}

// openWithNaming 接收首页 / 外部名称：重置旧结果并立即生成全部风格（不写历史）。
func (a *App) openWithNaming(text string) {
	a.nameAutoGen++
	a.nameIn.Set(text)
	a.nameOut.Set("")
	a.nameErr.Set("")
	a.nameResults.Set(nil)
	a.nameAutoPaused.Set(false)
	if strings.TrimSpace(text) != "" {
		a.runNamingNow(false)
	}
}
