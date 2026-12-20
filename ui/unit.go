package ui

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	mgo "github.com/egoist/mygo/ui"
	"github.com/lishuangquan1987/mygo-antdesign/v2/ant"

	"github.com/lishuangquan1987/tol/internal/i18n"
	"github.com/lishuangquan1987/tol/internal/tools/unitx"
)

const (
	unitAutoDelay    = 160 * time.Millisecond
	unitAutoMaxBytes = 256 << 10
)

type unitRow struct {
	NameKey string
	Value   string
}

func (a *App) unitPage() {
	c := mgo.Current()
	t := mgo.Untrack(c.Theme)
	lang := a.lang.Peek()
	tr := func(key string, args ...any) string { return i18n.T(lang, key, args...) }
	col := a.pageColumn(t)
	col.Children(func() {
		ant.Title(tr("unit.title"), ant.H3)
		ant.Paragraph(tr("unit.desc"))

		ant.Card(tr("unit.card"), func() {
			fieldStyle := s.Grow(1)
			if a.isMobile() {
				fieldStyle = s.Width(s.Fill)
			}
			mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(3)), s.Wrap(true), s.Align(s.End)).Children(func() {
				mgo.Column().Style(fieldStyle, s.MinWidth(t.Space(22)), s.Gap(t.Space(1))).Children(func() {
					ant.Paragraph(tr("unit.category"), ant.TextStrong())
					mgo.Dynamic(func() {
						cats := unitx.Categories()
						items := make([]ant.SelectItem[int], 0, len(cats))
						for i, cat := range cats {
							items = append(items, ant.SelectItem[int]{Label: tr(cat.NameKey), Value: i})
						}
						ant.SelectOf[int](a.unitCat, items, ant.AriaLabel(tr("unit.category")), ant.OnChange(func() {
							a.unitFrom.Set(0)
							a.scheduleUnit()
						}))
					})
				})
				mgo.Column().Style(fieldStyle, s.MinWidth(t.Space(22)), s.Gap(t.Space(1))).Children(func() {
					ant.Paragraph(tr("unit.from"), ant.TextStrong())
					mgo.Dynamic(func() {
						idx := a.unitCat.Get()
						cats := unitx.Categories()
						if idx < 0 || idx >= len(cats) {
							idx = 0
						}
						units := cats[idx].Units
						items := make([]ant.SelectItem[int], 0, len(units))
						for i, u := range units {
							items = append(items, ant.SelectItem[int]{Label: tr(u.NameKey), Value: i})
						}
						ant.SelectOf[int](a.unitFrom, items, ant.AriaLabel(tr("unit.from")), ant.OnChange(a.scheduleUnit))
					})
				})
				mgo.Column().Style(fieldStyle, s.MinWidth(t.Space(22)), s.Gap(t.Space(1))).Children(func() {
					ant.Paragraph(tr("unit.value"), ant.TextStrong())
					ant.TextInput(a.unitValue,
						ant.AriaLabel(tr("unit.value")),
						ant.OnChange(a.scheduleUnit))
				})
			})
			ant.Paragraph(tr("unit.live_hint", unitAutoMaxBytes/1024), ant.TextSecondary())
			mgo.Dynamic(func() {
				if a.unitAutoPaused.Get() {
					ant.Alert(tr("unit.live_paused_title"), ant.AlertType(ant.StatusWarning), ant.AlertDescription(tr("unit.live_paused_desc", unitAutoMaxBytes/1024)))
				}
			})
			a.errorAlert(a.unitErr)
			a.unitResultCard(t, tr)
			mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Wrap(true), s.Align(s.Center)).Children(func() {
				ant.Button(tr("unit.convert"), ant.Primary(), ant.OnClick(a.runUnit))
				ant.Button(tr("common.fill_sample"), ant.ButtonText(), ant.OnClick(func() {
					a.unitCat.Set(0)
					a.unitFrom.Set(0)
					a.unitValue.Set("100")
					a.runUnit()
				}))
				ant.Button(tr("common.clear"), ant.ButtonText(), ant.OnClick(a.clearUnit))
			})
		})
	})
	// 首次打开时默认数值为 100：若尚无结果则自动换算一次（不写历史），
	// 避免出现「有默认值但没有结果」的空窗。
	if strings.TrimSpace(a.unitValue.Peek()) != "" && a.unitOut.Peek() == "" && a.unitErr.Peek() == "" {
		a.scheduleUnit()
	}
}

// unitResultRow 展示一个目标单位：桌面标签定宽同排，手机标签与复制在上、值下一行。
func (a *App) unitResultRow(t *mgo.Theme, tr func(string, ...any) string, nameKey, value string) {
	label := tr(nameKey)
	if a.isMobile() {
		mgo.Column().Style(s.Width(s.Fill), s.Gap(t.Space(1))).Children(func() {
			mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Align(s.Center)).Children(func() {
				ant.Paragraph(label, ant.TextStrong())
				mgo.Box().Style(s.Grow(1))
				a.unitCopyButton(value, label, tr)
			})
			ant.Paragraph(value)
		})
		return
	}
	mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(3)), s.Align(s.Center)).Children(func() {
		mgo.Box().Style(s.Width(t.Space(50)), s.NoShrink(true)).Children(func() {
			ant.Paragraph(label, ant.TextStrong())
		})
		mgo.Box().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
			ant.Paragraph(value)
		})
		a.unitCopyButton(value, label, tr)
	})
}

func (a *App) unitCopyButton(value, label string, tr func(string, ...any) string) {
	ant.Tooltip(tr("common.copy"), func() {
		ant.Button("", ant.ButtonIcon(ant.Copy),
			ant.AriaLabel(tr("unit.copy_field_aria", label)),
			ant.OnClick(func() { a.copyText(value) }))
	})
}

// unitResultCard 把同类别全部目标单位显示为可逐项复制的行，顶部保留原值表达式；
// 「复制全部文本」继续使用旧版多行报告（unitOut）兼容。
func (a *App) unitResultCard(t *mgo.Theme, tr func(string, ...any) string) {
	mgo.Dynamic(func() {
		ptr := a.unitRows.Get()
		if ptr == nil || len(*ptr) == 0 {
			return
		}
		rows := *ptr
		ant.Card(tr("unit.result"), func() {
			if src := a.unitSource.Get(); src != "" {
				ant.Paragraph(src, ant.TextStrong())
			}
			mgo.Column().Style(s.Width(s.Fill), s.Gap(t.Space(3))).Children(func() {
				for _, row := range rows {
					row := row
					a.unitResultRow(t, tr, row.NameKey, row.Value)
				}
			})
			ant.Button(tr("unit.copy_all"), ant.ButtonText(), ant.OnClick(func() { a.copyText(a.unitOut.Peek()) }))
		})
	})
}

// scheduleUnit 在数值 / 类别 / 输入单位变化后 160 ms 自动换算（不写历史）；
// 输入 >256 KiB 清空过期结果并暂停，显式「换算」仍可立即运行。
func (a *App) scheduleUnit() {
	a.unitAutoGen++
	seq := a.unitAutoGen
	if len(a.unitValue.Peek()) > unitAutoMaxBytes {
		a.unitOut.Set("")
		a.unitErr.Set("")
		a.unitRows.Set(nil)
		a.unitSource.Set("")
		a.unitAutoPaused.Set(true)
		return
	}
	a.unitAutoPaused.Set(false)
	time.AfterFunc(unitAutoDelay, func() {
		a.postUI(func() {
			if seq != a.unitAutoGen {
				return
			}
			a.runUnitNow(false)
		})
	})
}

// runUnit 是显式入口：取消待执行自动任务并立即换算，成功时记录历史。
func (a *App) runUnit() {
	a.unitAutoGen++
	a.runUnitNow(true)
}

func (a *App) runUnitNow(record bool) {
	a.unitAutoPaused.Set(false)
	a.unitErr.Set("")
	raw := strings.TrimSpace(a.unitValue.Peek())
	if raw == "" {
		a.unitOut.Set("")
		a.unitRows.Set(nil)
		a.unitSource.Set("")
		return
	}
	v, err := strconv.ParseFloat(raw, 64)
	if err != nil {
		a.unitOut.Set("")
		a.unitRows.Set(nil)
		a.unitSource.Set("")
		a.unitErr.Set(a.t("err.unit.value", raw))
		return
	}
	catIdx := a.unitCat.Peek()
	fromIdx := a.unitFrom.Peek()
	cats := unitx.Categories()
	if catIdx < 0 || catIdx >= len(cats) {
		a.unitOut.Set("")
		a.unitRows.Set(nil)
		a.unitSource.Set("")
		a.unitErr.Set(a.t("err.unit.cat"))
		return
	}
	units := cats[catIdx].Units
	if fromIdx < 0 || fromIdx >= len(units) {
		fromIdx = 0
	}
	from := units[fromIdx]
	res, err := unitx.ConvertAll(catIdx, from.ID, v)
	if err != nil {
		a.unitOut.Set("")
		a.unitRows.Set(nil)
		a.unitSource.Set("")
		a.unitErr.Set(a.errText(err))
		return
	}
	tr := a.t
	head := fmt.Sprintf("%s %s =", unitx.FormatValue(v), tr(from.NameKey))
	rows := make([]unitRow, 0, len(res))
	var b strings.Builder
	fmt.Fprintf(&b, "%s\n", head)
	for _, r := range res {
		if r.Unit.ID == from.ID {
			continue
		}
		val := unitx.FormatValue(r.Value)
		rows = append(rows, unitRow{NameKey: r.Unit.NameKey, Value: val})
		fmt.Fprintf(&b, "  %s: %s\n", tr(r.Unit.NameKey), val)
	}
	a.unitSource.Set(head)
	a.unitRows.Set(&rows)
	a.unitOut.Set(strings.TrimRight(b.String(), "\n"))
	if record {
		a.pushHistory("unit", raw)
	}
}

// clearUnit 取消待执行自动换算并清空数值 / 结果 / 结构化行 / 错误 / 暂停；
// 类别与输入单位保留，便于继续换一个数值。
func (a *App) clearUnit() {
	a.unitAutoGen++
	a.unitValue.Set("")
	a.unitOut.Set("")
	a.unitErr.Set("")
	a.unitRows.Set(nil)
	a.unitSource.Set("")
	a.unitAutoPaused.Set(false)
}

// openWithUnit 接收首页 / 外部数值：重置旧结果并立即按当前类别 / 输入单位换算
// （不写历史）。
func (a *App) openWithUnit(text string) {
	a.unitAutoGen++
	a.unitValue.Set(strings.TrimSpace(text))
	a.unitOut.Set("")
	a.unitErr.Set("")
	a.unitRows.Set(nil)
	a.unitSource.Set("")
	a.unitAutoPaused.Set(false)
	if strings.TrimSpace(text) != "" {
		a.runUnitNow(false)
	}
}
