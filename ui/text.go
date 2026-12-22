package ui

import (
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	mgo "github.com/egoist/mygo/ui"
	"github.com/lishuangquan1987/mygo-antdesign/v2/ant"

	"github.com/lishuangquan1987/tol/internal/i18n"
	"github.com/lishuangquan1987/tol/internal/tools/textx"
)

const (
	textAutoDelay    = 180 * time.Millisecond
	textAutoMaxBytes = 256 << 10
)

type textAction struct {
	LabelKey string
	Op       string
}

type textActionGroup struct {
	TitleKey string
	Ops      []textAction
}

var textActionGroups = []textActionGroup{
	{
		TitleKey: "text.lines_title",
		Ops: []textAction{
			{"text.op_strip_blank", "strip_blank"},
			{"text.op_dedupe", "dedupe"},
			{"text.op_dedupe_ci", "dedupe_ci"},
			{"text.op_sort_asc", "sort_asc"},
			{"text.op_sort_desc", "sort_desc"},
			{"text.op_sort_len", "sort_len"},
			{"text.op_reverse_lines", "reverse_lines"},
		},
	},
	{
		TitleKey: "text.clean_title",
		Ops: []textAction{
			{"text.op_trim", "trim"},
			{"text.op_trim_lines", "trim_lines"},
			{"text.op_collapse_spaces", "collapse_spaces"},
			{"text.op_strip_bom", "strip_bom"},
			{"text.op_full_to_half", "full_to_half"},
			{"text.op_half_to_full", "half_to_full"},
		},
	},
	{
		TitleKey: "text.case_title",
		Ops: []textAction{
			{"text.op_upper", "upper"},
			{"text.op_lower", "lower"},
			{"text.op_title", "title"},
			{"text.op_reverse_text", "reverse_text"},
			{"text.op_crlf_to_lf", "crlf_to_lf"},
			{"text.op_lf_to_crlf", "lf_to_crlf"},
		},
	},
}

func (a *App) textPage() {
	c := mgo.Current()
	t := mgo.Untrack(c.Theme)
	lang := a.lang.Peek()
	tr := func(key string, args ...any) string { return i18n.T(lang, key, args...) }
	col := a.pageColumn(t)
	col.Children(func() {
		ant.Title(tr("text.title"), ant.H3)
		ant.Paragraph(tr("text.desc"))

		// 宽窗左输入 + 操作 / 查找替换、右统计 + 结果；窄窗 / 手机上下堆叠。
		// 右栏内容在左栏构建时定义（两栏是兄弟闭包），先左后右构建保证它已被赋值。
		var statsAndResult func()
		a.toolPanes(t, func() {
			textArea(a.textIn,
				8,
				ant.Placeholder(tr("text.placeholder")),
				ant.AriaLabel(tr("text.aria")),
				ant.OnChange(a.scheduleText))

			mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Wrap(true), s.Align(s.Center)).Children(func() {
				ant.Button(tr("common.fill_sample"), ant.ButtonText(), ant.OnClick(a.fillTextSample))
				ant.Button(tr("common.clear"), ant.ButtonText(), ant.OnClick(a.clearText))
			})

			statsAndResult = func() {
				mgo.Dynamic(func() {
					if a.textAutoPaused.Get() {
						ant.Alert(tr("text.live_paused_title"), ant.AlertType(ant.StatusWarning), ant.AlertDescription(tr("text.live_paused_desc", textAutoMaxBytes/1024)))
					}
				})

				// 实时文本统计：字符 / 不含空白 / 字节 / 行 / 非空行 / 单词 / 汉字 / 预计阅读时间。
				mgo.Dynamic(func() {
					v := a.textIn.Get()
					if v == "" {
						return
					}
					st := textx.StatsOf(v)
					a.section(tr("text.stats_title"), func() {
						metrics := []struct {
							LabelKey string
							Value    int
							Suffix   string
						}{
							{"text.stat_chars", st.Runes, ""},
							{"text.stat_no_space", st.RunesNoSpace, ""},
							{"text.stat_bytes", st.Bytes, ""},
							{"text.stat_lines", st.Lines, ""},
							{"text.stat_nonempty", st.NonEmptyLines, ""},
							{"text.stat_words", st.Words, ""},
							{"text.stat_cjk", st.CJK, ""},
							{"text.stat_reading", st.ReadingSeconds, tr("text.stat_read_unit")},
						}
						cols := 4
						if a.isMobile() {
							cols = 2
						}
						for start := 0; start < len(metrics); start += cols {
							end := start + cols
							if end > len(metrics) {
								end = len(metrics)
							}
							chunk := metrics[start:end]
							mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Align(s.Stretch)).Children(func() {
								for _, m := range chunk {
									m := m
									mgo.Column().Style(s.Grow(1), s.MinWidth(0), s.Padding(t.Space(3)), s.Background(t.SurfacePressed), s.Radius(t.Space(1.2)), s.BorderWidth(1), s.BorderColor(t.Border)).Children(func() {
										value := strconv.Itoa(m.Value)
										ant.Statistic(tr(m.LabelKey), 0,
											ant.StatisticFormatter(func(float64) string { return value }),
											ant.StatisticSuffix(m.Suffix))
									})
								}
							})
						}
					})
				})

				// 结果卡紧跟统计并位于操作卡片之前：点击任一行操作后不用滚到页面底部找结果。
				mgo.Dynamic(func() {
					out := a.textOut.Get()
					if strings.TrimSpace(out) == "" {
						return
					}
					a.section(tr("text.result_title"), func() {
						a.codeBlock(a.clip(out))
						mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Wrap(true), s.Align(s.Center)).Children(func() {
							ant.Button(tr("common.copy_result"), ant.ButtonText(), ant.OnClick(func() { a.copyText(a.textOut.Peek()) }))
							ant.Button(tr("text.apply_input"), ant.ButtonText(), ant.OnClick(a.applyTextResult))
						})
					})
				})
			}

			for _, group := range textActionGroups {
				group := group
				a.section(tr(group.TitleKey), func() {
					mgo.Dynamic(func() {
						active := a.textOp.Get()
						mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Wrap(true), s.Align(s.Center)).Children(func() {
							for _, act := range group.Ops {
								act := act
								if active == act.Op {
									ant.Button(tr(act.LabelKey), ant.Primary(), ant.OnClick(func() { a.applyText(act.Op) }))
								} else {
									ant.Button(tr(act.LabelKey), ant.OnClick(func() { a.applyText(act.Op) }))
								}
							}
						})
					})
				})
			}

			a.section(tr("text.replace_title"), func() {
				mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(3)), s.Wrap(true), s.Align(s.End)).Children(func() {
					field := func(labelKey, phKey, ariaKey string, sig *mgo.Signal[string]) {
						mgo.Column().Style(a.fieldStyle(), s.MinWidth(t.Space(20)), s.Gap(t.Space(1))).Children(func() {
							ant.Paragraph(tr(labelKey), ant.TextStrong())
							ant.TextInput(sig,
								ant.Placeholder(tr(phKey)),
								ant.AriaLabel(tr(ariaKey)),
								ant.OnChange(a.scheduleText))
						})
					}
					field("text.find", "text.find_ph", "text.find_aria", a.textFind)
					field("text.repl", "text.repl_ph", "text.repl_aria", a.textRepl)
					mgo.Column().Style(s.Gap(t.Space(1))).Children(func() {
						ant.Checkbox(a.textIgnoreCase, tr("text.ignore_case"), ant.OnChange(a.scheduleText))
						mgo.Dynamic(func() {
							if a.textOp.Get() == "replace" {
								ant.Button(tr("text.replace_btn"), ant.Primary(), ant.OnClick(a.applyReplace))
							} else {
								ant.Button(tr("text.replace_btn"), ant.OnClick(a.applyReplace))
							}
						})
					})
				})
			})
		}, func() { statsAndResult() })
	})
}

// scheduleText 在文本 / 查找词 / 替换词 / 忽略大小写变化后自动按上次操作重算
// （180 ms 防抖，不写历史）。无上次操作时不自动默认；>256 KiB 清结果并暂停。
func (a *App) scheduleText() {
	a.textAutoGen++
	seq := a.textAutoGen
	if len(a.textIn.Peek()) > textAutoMaxBytes {
		a.textOut.Set("")
		a.textAutoPaused.Set(true)
		return
	}
	a.textAutoPaused.Set(false)
	a.deferAuto(textAutoDelay, seq, &a.textAutoGen, func() {
		op := a.textOp.Peek()
		if op == "" {
			return
		}
		if strings.TrimSpace(a.textIn.Peek()) == "" {
			a.textOut.Set("")
			return
		}
		oldSuppress := a.suppressHis
		a.suppressHis = true
		if op == "replace" {
			a.applyReplaceNow()
		} else {
			a.applyTextNow(op)
		}
		a.suppressHis = oldSuppress
	})
}

func (a *App) applyText(op string) {
	a.textAutoGen++
	a.textOp.Set(op)
	a.textAutoPaused.Set(false)
	a.applyTextNow(op)
}

func (a *App) applyTextNow(op string) {
	src := a.textIn.Peek()
	if strings.TrimSpace(src) == "" {
		a.textOut.Set("")
		return
	}
	a.textOut.Set(textx.Apply(src, op))
	a.pushHistory("text", src)
}

func (a *App) applyReplace() {
	a.textAutoGen++
	a.textOp.Set("replace")
	a.textAutoPaused.Set(false)
	a.applyReplaceNow()
}

func (a *App) applyReplaceNow() {
	src := a.textIn.Peek()
	find := a.textFind.Peek()
	if src == "" || find == "" {
		a.textOut.Set("")
		return
	}
	a.textOut.Set(textx.ReplaceAll(src, find, a.textRepl.Peek(), a.textIgnoreCase.Peek()))
	a.pushHistory("text", src)
}

func (a *App) clearText() {
	a.textAutoGen++
	a.textIn.Set("")
	a.textOut.Set("")
	a.textFind.Set("")
	a.textRepl.Set("")
	a.textIgnoreCase.Set(false)
	a.textOp.Set("")
	a.textAutoPaused.Set(false)
}

func (a *App) fillTextSample() {
	a.textIn.Set(a.t("text.sample"))
	a.scheduleText()
}

// applyTextResult 把结果回填为输入并清空结果 / 当前操作，避免对回填内容悄悄重复
// 应用同一变换（例如去重）；用户可再次选择操作。
func (a *App) applyTextResult() {
	out := a.textOut.Peek()
	if out == "" {
		return
	}
	a.textAutoGen++
	a.textIn.Set(out)
	a.textOut.Set("")
	a.textOp.Set("")
	a.textAutoPaused.Set(false)
}

// openWithText 接收首页 / 外部文本：清空旧结果与旧操作，避免把上一次操作套到新文本。
func (a *App) openWithText(text string) {
	a.textAutoGen++
	a.textIn.Set(text)
	a.textOut.Set("")
	a.textOp.Set("")
	a.textAutoPaused.Set(false)
}
