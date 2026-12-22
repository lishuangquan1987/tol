package ui

import (
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	mgo "github.com/egoist/mygo/ui"
	"github.com/lishuangquan1987/mygo-antdesign/v2/ant"

	"github.com/lishuangquan1987/tol/internal/i18n"
	"github.com/lishuangquan1987/tol/internal/tools/composex"
)

const (
	composeAutoDelay    = 220 * time.Millisecond
	composeAutoMaxBytes = 256 << 10
)

func (a *App) composePage() {
	c := mgo.Current()
	t := mgo.Untrack(c.Theme)
	lang := a.lang.Peek()
	tr := func(key string, args ...any) string { return i18n.T(lang, key, args...) }
	col := a.pageColumn(t)
	col.Children(func() {
		ant.Title(tr("compose.title"), ant.H3)
		ant.Paragraph(tr("compose.desc"))

		// 宽窗左输入 + 方向、右结果；窄窗 / 手机上下堆叠。
		a.toolPanes(t, func() {
			textArea(a.compIn,
				12,
				ant.Placeholder(tr("compose.placeholder")),
				ant.AriaLabel(tr("compose.input_aria")),
				ant.OnChange(a.scheduleCompose))

			// 方向按钮：当前生效方向用主色高亮；无方向时 Compose → docker run 为默认主按钮。
			mgo.Dynamic(func() {
				active := a.compDir.Get()
				mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Wrap(true), s.Align(s.Center)).Children(func() {
					if active == "to_run" || active == "" {
						ant.Button(tr("compose.to_run"), ant.Primary(), ant.OnClick(func() { a.runCompose("to_run") }))
					} else {
						ant.Button(tr("compose.to_run"), ant.OnClick(func() { a.runCompose("to_run") }))
					}
					if active == "from_run" {
						ant.Button(tr("compose.from_run"), ant.Primary(), ant.OnClick(func() { a.runCompose("from_run") }))
					} else {
						ant.Button(tr("compose.from_run"), ant.OnClick(func() { a.runCompose("from_run") }))
					}
				})
			})

			mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Wrap(true), s.Align(s.Center)).Children(func() {
				ant.Button(tr("common.fill_sample"), ant.ButtonText(), ant.OnClick(func() {
					if a.lastCompOp == "from_run" {
						a.compIn.Set(tr("compose.sample_run"))
						a.runCompose("from_run")
					} else {
						a.compIn.Set(tr("compose.sample_compose"))
						a.runCompose("to_run")
					}
				}))
				ant.Button(tr("common.clear"), ant.ButtonText(), ant.OnClick(a.clearCompose))
			})
		}, func() {
			mgo.Dynamic(func() {
				if a.compAutoPaused.Get() {
					ant.Alert(tr("compose.live_paused_title"), ant.AlertType(ant.StatusWarning), ant.AlertDescription(tr("compose.live_paused_desc", composeAutoMaxBytes/1024)))
				}
			})

			a.errorAlert(a.compErr)
			a.composeResultCard(t, tr)
		})
	})
}

// composeResultCard：标题标明当前结果形态（docker run 命令 / Compose 文件），
// 结果位于方向按钮上方，提供复制结果与「用作输入」。
func (a *App) composeResultCard(t *mgo.Theme, tr func(string, ...any) string) {
	mgo.Dynamic(func() {
		out := a.compOut.Get()
		if strings.TrimSpace(out) == "" {
			return
		}
		titleKey := "compose.result_title"
		switch a.compDir.Get() {
		case "to_run":
			titleKey = "compose.result_run_title"
		case "from_run":
			titleKey = "compose.result_compose_title"
		}
		a.section(tr(titleKey), func() {
			a.codeBlock(a.clip(out))
			mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Wrap(true), s.Align(s.Center)).Children(func() {
				ant.Button(tr("compose.copy_result"), ant.ButtonText(), ant.OnClick(func() { a.copyText(a.compOut.Peek()) }))
				ant.Button(tr("compose.apply_input"), ant.ButtonText(), ant.OnClick(a.applyComposeResult))
			})
		})
	})
}

// resolveComposeOp 优先按输入自动识别方向；无法判断时沿用上次方向，再退回
// Compose → docker run（旧界面默认）。
func (a *App) resolveComposeOp(src string) string {
	if op := composex.DetectDirection(src); op != "" {
		return op
	}
	if a.lastCompOp != "" {
		return a.lastCompOp
	}
	return "to_run"
}

// scheduleCompose 在输入变化后 220 ms 自动识别方向并转换（自动不写历史）；
// >256 KiB 清空过期结果并暂停。在 Web / 桌面窗口里使用 MyGo 引擎计时器
// Context.After（与 OnChange 同在窗口上下文内安全重建动态卡），无窗口单元测试
// 回退 postUI + timer。
func (a *App) scheduleCompose() {
	a.compAutoGen++
	seq := a.compAutoGen
	if len(a.compIn.Peek()) > composeAutoMaxBytes {
		a.compOut.Set("")
		a.compErr.Set("")
		a.compAutoPaused.Set(true)
		return
	}
	a.compAutoPaused.Set(false)
	// 输入已变：立即隐藏旧结果，防止防抖窗口内「用作输入」把上一份输出回填
	// 覆盖刚输入的新内容；自动任务完成后会填入当前结果。
	a.compOut.Set("")
	a.compErr.Set("")
	run := func() {
		if seq != a.compAutoGen {
			return
		}
		src := a.compIn.Peek()
		if strings.TrimSpace(src) == "" {
			a.compOut.Set("")
			a.compErr.Set("")
			a.compDir.Set("")
			a.lastCompOp = ""
			return
		}
		a.runComposeNow(a.resolveComposeOp(src), false)
	}
	if ctx := currentUIContext(); ctx != nil {
		ctx.After(composeAutoDelay, run)
		return
	}
	time.AfterFunc(composeAutoDelay, func() { a.postUI(run) })
}

// runCompose 是显式入口：指定方向立即转换，成功时写一次历史。
func (a *App) runCompose(op string) {
	a.compAutoGen++
	a.lastCompOp = op
	a.runComposeNow(op, true)
}

func (a *App) runComposeNow(op string, record bool) {
	a.compAutoPaused.Set(false)
	a.compErr.Set("")
	src := a.compIn.Peek()
	if strings.TrimSpace(src) == "" {
		a.compOut.Set("")
		a.compErr.Set("")
		a.compDir.Set("")
		if !record {
			a.lastCompOp = ""
		}
		return
	}
	a.lastCompOp = op
	a.compDir.Set(op)
	var out string
	var err error
	switch op {
	case "from_run":
		out, err = composex.RunToCompose(src)
	default:
		out, err = composex.ComposeToRun(src)
	}
	if err != nil {
		a.compOut.Set("")
		a.compErr.Set(a.errText(err))
		return
	}
	a.compOut.Set(out)
	if record {
		a.pushHistory("compose", src)
	}
}

// applyComposeResult 把当前结果回填为输入并清空旧结果 / 方向，避免立即触发自动
// 反向转换；之后用户编辑输入时会重新自动识别方向。
func (a *App) applyComposeResult() {
	out := a.compOut.Peek()
	if strings.TrimSpace(out) == "" {
		return
	}
	a.compAutoGen++
	a.compIn.Set(out)
	a.compOut.Set("")
	a.compErr.Set("")
	a.compDir.Set("")
	a.lastCompOp = ""
	a.compAutoPaused.Set(false)
}

// clearCompose 取消待执行自动转换并清空输入 / 结果 / 错误 / 方向 / 暂停。
func (a *App) clearCompose() {
	a.compAutoGen++
	a.compIn.Set("")
	a.compOut.Set("")
	a.compErr.Set("")
	a.compDir.Set("")
	a.lastCompOp = ""
	a.compAutoPaused.Set(false)
}

// openWithCompose 接收首页 / 外部内容：重置旧结果与方向，立即自动识别并转换
// （不写历史）。
func (a *App) openWithCompose(text string) {
	a.compAutoGen++
	trimmed := strings.TrimSpace(text)
	a.compIn.Set(trimmed)
	a.compOut.Set("")
	a.compErr.Set("")
	a.compDir.Set("")
	a.lastCompOp = ""
	a.compAutoPaused.Set(false)
	if trimmed != "" {
		a.runComposeNow(a.resolveComposeOp(trimmed), false)
	}
}
