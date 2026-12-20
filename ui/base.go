package ui

import (
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	mgo "github.com/egoist/mygo/ui"
	"github.com/lishuangquan1987/mygo-antdesign/v2/ant"

	"github.com/lishuangquan1987/tol/internal/i18n"
	"github.com/lishuangquan1987/tol/internal/tools/basex"
)

const (
	baseAutoDelay    = 140 * time.Millisecond
	baseAutoMaxBytes = 256 << 10
)

// baseChoices 是输入进制下拉的取值：0 表示自动识别，之后是全部 2–36 进制
// （basex 后端一直支持任意 2–36，此前 UI 只能选 5 个预设）。
var baseChoices = func() []int {
	choices := make([]int, 0, 36)
	choices = append(choices, 0)
	for b := 2; b <= 36; b++ {
		choices = append(choices, b)
	}
	return choices
}()

type baseRow struct {
	NameKey string
	Value   string
}

func baseLabelKey(base int) string {
	switch base {
	case 2:
		return "base.bin"
	case 8:
		return "base.oct"
	case 10:
		return "base.dec"
	case 16:
		return "base.hex"
	case 36:
		return "base.b36"
	}
	return "base.dec"
}

func (a *App) basePage() {
	c := mgo.Current()
	t := mgo.Untrack(c.Theme)
	lang := a.lang.Peek()
	tr := func(key string, args ...any) string { return i18n.T(lang, key, args...) }
	col := a.pageColumn(t)
	col.Children(func() {
		ant.Title(tr("base.title"), ant.H3)
		ant.Paragraph(tr("base.desc"))

		mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(3)), s.Wrap(true), s.Align(s.End)).Children(func() {
			mgo.Column().Style(a.fieldStyle(), s.MinWidth(t.Space(24)), s.Gap(t.Space(1))).Children(func() {
				ant.Paragraph(tr("base.input_label"), ant.TextStrong())
				ant.TextInput(a.baseIn,
					ant.Placeholder(tr("base.placeholder")),
					ant.AriaLabel(tr("base.aria")),
					ant.OnChange(a.scheduleBase))
			})
			selectStyle := s.Width(t.Space(36))
			if a.isMobile() {
				selectStyle = s.Width(s.Fill)
			}
			mgo.Column().Style(selectStyle, s.Gap(t.Space(1))).Children(func() {
				ant.Paragraph(tr("base.from_label"), ant.TextStrong())
				items := make([]ant.SelectItem[int], 0, len(baseChoices))
				for _, b := range baseChoices {
					label := tr("base.auto")
					if b != 0 {
						label = tr("base.from_n", b)
					}
					items = append(items, ant.SelectItem[int]{Label: label, Value: b})
				}
				ant.SelectOf[int](a.baseFrom, items,
					ant.AriaLabel(tr("base.from_label")),
					ant.OnChange(a.scheduleBase)).Style(s.Width(s.Fill))
			})
		})

		ant.Paragraph(tr("base.hint"), ant.TextSecondary())
		ant.Paragraph(tr("base.live_hint", baseAutoMaxBytes/1024), ant.TextSecondary())
		mgo.Dynamic(func() {
			if a.baseAutoPaused.Get() {
				ant.Alert(tr("base.live_paused_title"), ant.AlertType(ant.StatusWarning), ant.AlertDescription(tr("base.live_paused_desc", baseAutoMaxBytes/1024)))
			}
		})

		a.errorAlert(a.baseErr)
		a.baseResultCard(t, tr)

		mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Wrap(true), s.Align(s.Center)).Children(func() {
			ant.Button(tr("base.convert"), ant.Primary(), ant.OnClick(a.runBase))
			ant.Button(tr("common.fill_sample"), ant.ButtonText(), ant.OnClick(func() {
				a.baseFrom.Set(0)
				a.baseIn.Set(tr("base.sample"))
				a.runBase()
			}))
			ant.Button(tr("common.clear"), ant.ButtonText(), ant.OnClick(a.clearBase))
		})
	})
}

// baseResultRow：桌面标签定宽同排，手机标签 + 复制在上、值下一行。
func (a *App) baseResultRow(t *mgo.Theme, tr func(string, ...any) string, nameKey, value string) {
	label := tr(nameKey)
	if a.isMobile() {
		mgo.Column().Style(s.Width(s.Fill), s.Gap(t.Space(1))).Children(func() {
			mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Align(s.Center)).Children(func() {
				ant.Paragraph(label, ant.TextStrong())
				mgo.Box().Style(s.Grow(1))
				a.baseCopyButton(value, label, tr)
			})
			ant.Paragraph(value)
		})
		return
	}
	mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(3)), s.Align(s.Center)).Children(func() {
		mgo.Box().Style(s.Width(t.Space(28)), s.NoShrink(true)).Children(func() {
			ant.Paragraph(label, ant.TextStrong())
		})
		mgo.Box().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
			ant.Paragraph(value)
		})
		a.baseCopyButton(value, label, tr)
	})
}

func (a *App) baseCopyButton(value, label string, tr func(string, ...any) string) {
	ant.Tooltip(tr("common.copy"), func() {
		ant.Button("", ant.ButtonIcon(ant.Copy),
			ant.AriaLabel(tr("base.copy_field_aria", label)),
			ant.OnClick(func() { a.copyText(value) }))
	})
}

// baseResultCard 把五种常用进制结果展示为可逐项复制的行；底部「复制全部文本」
// 继续使用旧版多行报告（baseOut）兼容。
func (a *App) baseResultCard(t *mgo.Theme, tr func(string, ...any) string) {
	mgo.Dynamic(func() {
		ptr := a.baseRows.Get()
		if ptr == nil || len(*ptr) == 0 {
			return
		}
		rows := *ptr
		ant.Card(tr("base.result_title"), func() {
			mgo.Column().Style(s.Width(s.Fill), s.Gap(t.Space(3))).Children(func() {
				for _, row := range rows {
					row := row
					a.baseResultRow(t, tr, row.NameKey, row.Value)
				}
			})
			ant.Button(tr("base.copy_all"), ant.ButtonText(), ant.OnClick(func() { a.copyText(a.baseOut.Peek()) }))
		})
	})
}

// scheduleBase 在数字或输入进制变化后 140 ms 自动换算并生成结构化行（不写历史）；
// 输入 >256 KiB 清空过期结果并暂停，显式「转换」仍可立即运行。
func (a *App) scheduleBase() {
	a.baseAutoGen++
	seq := a.baseAutoGen
	if len(a.baseIn.Peek()) > baseAutoMaxBytes {
		a.baseOut.Set("")
		a.baseErr.Set("")
		a.baseRows.Set(nil)
		a.baseAutoPaused.Set(true)
		return
	}
	a.baseAutoPaused.Set(false)
	time.AfterFunc(baseAutoDelay, func() {
		a.postUI(func() {
			if seq != a.baseAutoGen {
				return
			}
			a.runBaseNow(false)
		})
	})
}

// runBase 是显式入口：取消待执行自动任务并立即换算，成功时记录历史。
func (a *App) runBase() {
	a.baseAutoGen++
	a.runBaseNow(true)
}

func (a *App) runBaseNow(record bool) {
	a.baseAutoPaused.Set(false)
	a.baseErr.Set("")
	raw := strings.TrimSpace(a.baseIn.Peek())
	if raw == "" {
		a.baseOut.Set("")
		a.baseRows.Set(nil)
		return
	}
	items, err := basex.Convert(raw, a.baseFrom.Peek())
	if err != nil {
		a.baseOut.Set("")
		a.baseRows.Set(nil)
		a.baseErr.Set(a.errText(err))
		return
	}
	rows := make([]baseRow, 0, len(items))
	lines := make([]string, 0, len(items))
	for _, it := range items {
		key := baseLabelKey(it.Base)
		rows = append(rows, baseRow{NameKey: key, Value: it.Value})
		lines = append(lines, a.t("base.result_line", a.t(key), it.Value))
	}
	a.baseRows.Set(&rows)
	a.baseOut.Set(strings.Join(lines, "\n"))
	if record {
		a.pushHistory("base", raw)
	}
}

// clearBase 取消待执行自动换算并清空数字 / 结果 / 结构化行 / 错误 / 暂停；
// 输入进制保留，便于继续输入同类数字。
func (a *App) clearBase() {
	a.baseAutoGen++
	a.baseIn.Set("")
	a.baseOut.Set("")
	a.baseErr.Set("")
	a.baseRows.Set(nil)
	a.baseAutoPaused.Set(false)
}

// openWithBase 接收首页 / 外部数字：复位输入进制为自动识别，重置旧结果并立即
// 换算（不写历史）。
func (a *App) openWithBase(text string) {
	a.baseAutoGen++
	a.baseFrom.Set(0)
	a.baseIn.Set(strings.TrimSpace(text))
	a.baseOut.Set("")
	a.baseErr.Set("")
	a.baseRows.Set(nil)
	a.baseAutoPaused.Set(false)
	if strings.TrimSpace(text) != "" {
		a.runBaseNow(false)
	}
}
