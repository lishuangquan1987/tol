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

// textModeMore 是操作分段「更多」段的下标：0 去空行 / 1 去重 / 2 转大写 / 3 更多。
const textModeMore = 3

// textPrimary 是分段里的 3 个常用行操作；textMoreOps 收进「更多」下拉；
// textAllOps 是手机端全量下拉的顺序（按原 行 / 清理 / 大小写 三组排列）。
var (
	textPrimary = []string{"strip_blank", "dedupe", "upper"}
	textMoreOps = []string{"dedupe_ci", "sort_asc", "sort_desc", "sort_len", "reverse_lines",
		"trim", "trim_lines", "collapse_spaces", "strip_bom", "full_to_half", "half_to_full",
		"lower", "title", "reverse_text", "crlf_to_lf", "lf_to_crlf", "replace"}
	textAllOps = append(append([]string{}, textPrimary...), textMoreOps...)
)

// textOpLabelKey 返回操作的文案 key（所有操作的 key 都是 text.op_<op>；拆开拼接避免
// i18n 的 key 扫描把前缀当成一个未定义的完整 key）。
func textOpLabelKey(op string) string {
	if op == "replace" {
		return "text.replace_title"
	}
	return "text." + "op_" + op
}

func textSelectItems(tr func(string, ...any) string, ops []string) []ant.SelectItem[string] {
	items := make([]ant.SelectItem[string], 0, len(ops))
	for _, op := range ops {
		items = append(items, ant.SelectItem[string]{Label: tr(textOpLabelKey(op)), Value: op})
	}
	return items
}

// textCurrentOp 返回当前布局下操作选择器指向的操作。
func (a *App) textCurrentOp() string {
	if a.isMobile() {
		return a.textOpAll.Peek()
	}
	switch a.textMode.Peek() {
	case 1, 2:
		return textPrimary[a.textMode.Peek()]
	case textModeMore:
		return a.textMore.Peek()
	default:
		return textPrimary[0]
	}
}

// syncTextMode 让操作选择器反映刚执行的操作（选段 / 下拉 / 首页带入）。
func (a *App) syncTextMode(op string) {
	for i, p := range textPrimary {
		if p == op {
			a.textMode.Set(i)
			a.textOpAll.Set(op)
			return
		}
	}
	for _, m := range textMoreOps {
		if m == op {
			a.textMore.Set(op)
			a.textMode.Set(textModeMore)
			a.textOpAll.Set(op)
			return
		}
	}
}

func (a *App) textPage() {
	t := mgoUntrackTheme()
	lang := a.lang.Peek()
	tr := func(key string, args ...any) string { return i18n.T(lang, key, args...) }
	col := a.fillPageColumn(t)
	col.Children(func() {
		a.fillHeader(t, tr("text.title"), tr("text.desc"))

		tabLabels := []string{tr("common.result"), tr("text.stats_title")}
		// 统一骨架：操作行、查找替换（整行宽度，不再挤在左栏）与提示都在上方整行工具区；
		// 下方左输入框、右结果 / 统计两个 tab 顶底对齐，各在框内滚动。
		a.workbench(t, func() {
			modePicker := func() {
				if a.isMobile() {
					ant.SelectOf(a.textOpAll, textSelectItems(tr, textAllOps), ant.AriaLabel(tr("text.mode_aria")), ant.OnChange(func() { a.applyText(a.textOpAll.Peek()) })).
						Style(s.Width(s.Fill))
					return
				}
				ant.Segmented(a.textMode, []string{tr(textOpLabelKey(textPrimary[0])), tr(textOpLabelKey(textPrimary[1])), tr(textOpLabelKey(textPrimary[2])), tr("common.more")},
					ant.Size(ant.Small), ant.AriaLabel(tr("text.mode_aria")), ant.OnChange(func() { a.applyText(a.textCurrentOp()) }))
				mgo.Dynamic(func() {
					if a.textMode.Get() != textModeMore {
						return
					}
					ant.SelectOf(a.textMore, textSelectItems(tr, textMoreOps), ant.Size(ant.Small), ant.AriaLabel(tr("common.more_aria")), ant.OnChange(func() { a.applyText(a.textMore.Peek()) }))
				})
			}
			// 一行工具条：「分段（3 个常用操作 + 更多）… 示例 清空 运行」，控件小一号。
			a.fillToolbar(modePicker, func() {
				if a.isMobile() {
					// 面板展开用显式信号：选择「查找与替换」后也可以再次点它收起，
					// 不再被 textOp == replace 强制锁死展开。
					a.smallText(tr("text.replace_title"), func() {
						a.textReplaceExpanded().Set(!a.textReplaceExpanded().Peek())
					})
				}
				a.smallText(tr("common.fill_sample"), a.fillTextSample)
				a.smallText(tr("common.clear"), a.clearText)
				ant.Button(tr("common.run"), ant.Size(ant.Small), ant.Primary(), ant.OnClick(func() { a.applyText(a.textCurrentOp()) }))
			})
			replaceSection := func() {
				a.section(tr("text.replace_title"), func() {
					mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(3)), s.Wrap(true), s.Align(s.End)).Children(func() {
						field := func(labelKey, phKey, ariaKey string, sig *mgo.Signal[string]) {
							mgo.Column().Style(a.fieldStyle(), s.MinWidth(t.Space(20)), s.Gap(t.Space(1))).Children(func() {
								ant.Paragraph(tr(labelKey), ant.TextStrong())
								ant.TextInput(sig, ant.Placeholder(tr(phKey)), ant.AriaLabel(tr(ariaKey)), ant.OnChange(a.scheduleText))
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
			}
			if a.isMobile() {
				mgo.Dynamic(func() {
					if a.textReplaceExpanded().Get() {
						replaceSection()
					}
				})
			} else {
				replaceSection()
			}
			mgo.Dynamic(func() {
				if a.textAutoPaused.Get() {
					liveAlert(tr("text.live_paused_title"), ant.AlertType(ant.StatusWarning), ant.AlertDescription(tr("text.live_paused_desc", textAutoMaxBytes/1024)))
				}
			})
		}, func() {
			a.paneTitle(tr("workbench.input"))
		}, func() {
			a.resultTabBar("text", tabLabels)
			// 结果 tab 有输出时，右栏头显示点明当前操作的标题与动作（标题与分段选择器互相
			// 印证，查找替换单独命名）。
			mgo.Dynamic(func() {
				if a.tabState("text").Get() != 0 {
					return
				}
				out := a.textOut.Get()
				_ = a.textMode.Get()
				_ = a.textMore.Get()
				if strings.TrimSpace(out) == "" {
					return
				}
				title := tr("text.result_title")
				switch op := a.textOp.Get(); op {
				case "replace":
					title = tr("common.result_op", tr("text.replace_title"))
				case "":
				default:
					title = tr("common.result_op", tr(textOpLabelKey(op)))
				}
				a.resultHeader(title, "", func() {
					a.linkButton(tr("common.copy_result"), func() { a.copyText(a.textOut.Peek()) })
					a.linkButton(tr("text.apply_input"), a.applyTextResult)
				})
			})
		}, func() {
			a.editorInput(a.textIn, tr("text.placeholder"), tr("text.aria"), a.scheduleText)
		}, func() {
			// 结果与统计两个 tab：结果是当前操作的输出（只读带行号视图），统计是实时文本统计小卡。
			a.resultTabBody("text", tabLabels,
				func() {
					mgo.Dynamic(func() {
						out := a.textOut.Get()
						_ = a.textMode.Get()
						_ = a.textMore.Get()
						if strings.TrimSpace(out) == "" {
							if !a.textAutoPaused.Get() {
								a.emptyHint(tr("text.empty_hint"))
							}
							return
						}
						a.codeViewer("text_out", a.clip(out))
					})
				},
				func() {
					mgo.Dynamic(func() {
						if a.textIn.Get() == "" {
							a.emptyHint(tr("text.stats_empty"))
							return
						}
						a.resultPanel(func() {
							mgo.ScrollView().Style(s.Width(s.Fill), s.Grow(1), s.Shrink(1), s.MinHeight(0)).Children(func() {
								a.textStatsTiles(tr)
							})
						})
					})
				},
			)
		})
	})
}

// textStatsTiles 渲染实时文本统计：字符 / 不含空白 / 字节 / 行 / 非空行 / 单词 / 汉字 / 预计阅读时间。
func (a *App) textStatsTiles(tr func(string, ...any) string) {
	t := mgoUntrackTheme()
	mgo.Dynamic(func() {
		v := a.textIn.Get()
		if v == "" {
			hintParagraph(tr("text.stats_empty"), ant.TextSecondary())
			return
		}
		st := textx.StatsOf(v)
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
	if op == "replace" {
		a.applyReplace()
		return
	}
	a.textAutoGen++
	a.textOp.Set(op)
	a.syncTextMode(op)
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
	a.syncTextMode("replace")
	a.textReplaceExpanded().Set(true)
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
	a.textMode.Set(0)
	a.textOpAll.Set(textPrimary[0])
	a.textReplaceExpanded().Set(false)
	a.textAutoPaused.Set(false)
}

// textReplaceExpanded 暴露手机端「查找与替换」面板的展开状态。测试会手工构造
// 仅带必要信号的 App，此时字段为零值；第一次访问按默认折叠补建。
func (a *App) textReplaceExpanded() *mgo.Signal[bool] {
	if a.textReplaceOpen == nil {
		a.textReplaceOpen = mgo.NewSignal(false)
	}
	return a.textReplaceOpen
}

func (a *App) fillTextSample() {
	a.textIn.Set(a.t("text.sample"))
	// 全新进入页面时没有“上次操作”：先按当前选择器执行默认操作并出结果，
	// 而不是只填入示例后仍停在空态。已有操作时仍沿用上次操作自动重算。
	if a.textOp.Peek() == "" {
		a.applyText(a.textCurrentOp())
		return
	}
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
