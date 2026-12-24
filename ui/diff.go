package ui

import (
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	mgo "github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"github.com/lishuangquan1987/mygo-antdesign/v2/ant"

	"github.com/lishuangquan1987/tol/internal/i18n"
	"github.com/lishuangquan1987/tol/internal/tools/diffx"
)

const (
	sampleDiffA = "line 1\nline 2\nline 3\nline 4"
	sampleDiffB = "line 1\nline 2 changed\nline 3\nline 4\nline 5"

	diffAutoDelay     = 220 * time.Millisecond
	diffAutoMaxBytes  = 256 << 10
	diffWordMaxBytes  = 200 << 10
	diffVisualMaxRows = 500
	diffCodeFont      = "Consolas, 'Courier New', monospace"
)

// diffLimit 是行级对比的资源上限入口；测试可替换为更紧的预算以覆盖 guard 分支。
var diffLimit = diffx.DefaultLimit

// diffViewState 是并排占色预览的数据快照。Rows 仅在规模可控时生成；
// Omitted 为 true 时提示用户查看或复制下方的文本结果，避免一次创建上万节点。
type diffViewState struct {
	Rows    []diffx.SideRow
	Omitted bool
}

func (a *App) diffPage() {
	t := mgoUntrackTheme()
	lang := a.lang.Peek()
	tr := func(key string, args ...any) string { return i18n.T(lang, key, args...) }
	col := a.fillPageColumn(t)
	col.Children(func() {
		a.fillHeader(t, tr("diff.title"), tr("diff.desc"))

		fillSample := func() {
			a.diffA.Set(sampleDiffA)
			a.diffB.Set(sampleDiffB)
			a.runDiff()
		}

		mgo.Dynamic(func() {
			if a.diffAutoPaused.Get() {
				liveAlert(tr("diff.live_paused_title"), ant.AlertType(ant.StatusWarning), ant.AlertDescription(tr("diff.live_paused_desc", diffAutoMaxBytes/1024)))
			}
		})
		a.errorAlert(a.diffNote)

		// 工具条：左侧选项、右侧按钮（小一号），窄时自动换行。
		a.fillToolbar(func() {
			ant.Checkbox(a.diffIgnoreSpace, tr("diff.ignore_space"), ant.Size(ant.Small), ant.OnChange(a.scheduleDiff))
			ant.Checkbox(a.diffIgnoreCase, tr("diff.ignore_case"), ant.Size(ant.Small), ant.OnChange(a.scheduleDiff))
		}, func() {
			a.smallText(tr("diff.swap"), a.swapDiff)
			a.smallText(tr("common.fill_sample"), fillSample)
			a.smallText(tr("common.clear"), a.clearDiff)
			ant.Button(tr("diff.run"), ant.Size(ant.Small), ant.Primary(), ant.OnClick(a.runDiff))
		})

		// 上半：两个带行号的输入左右各半；下半：结果（tab 收纳多个段落），各自框内滚动。
		inputs := func() {
			a.fillSplit(t,
				func() { a.diffPane(tr("diff.left_label"), tr("diff.left_ph"), tr("diff.left_aria"), a.diffA) },
				func() { a.diffPane(tr("diff.right_label"), tr("diff.right_ph"), tr("diff.right_aria"), a.diffB) },
			)
		}
		results := func() {
			mgo.Dynamic(func() {
				if sum := a.diffSum.Get(); sum != "" {
					ant.Paragraph(sum, ant.TextStrong())
				}
			})
			labels := []string{tr("diff.visual_title"), tr("diff.lines_title"), tr("diff.unified_title")}
			if a.isMobile() {
				// 手机窄屏：短标签，三个 tab 才不会被截断。
				labels = []string{tr("diff.visual_short"), tr("diff.lines_short"), tr("diff.unified_title")}
			}
			a.resultTabs("diff",
				labels,
				func() { a.diffVisualBody(t, tr) },
				func() { a.diffTextResult(t, tr, "diff_lines", a.diffOut) },
				func() { a.diffTextResult(t, tr, "diff_uni", a.diffUni) },
			)
		}
		a.fillSplitVertical(t, inputs, results)
	})
}

// diffPane 是一侧输入：小标题 + 带行号的编辑器（撑满所在区域）。
func (a *App) diffPane(label, ph, aria string, sig *mgo.Signal[string]) {
	mgo.Column().Style(s.Width(s.Fill), s.Grow(1), s.Shrink(1), s.MinHeight(0), s.Gap(tSpace(1))).Children(func() {
		ant.Paragraph(label, ant.TextStrong())
		a.editorInput(sig, ph, aria, a.scheduleDiff)
	})
}

// diffTextResult 是可复制的文本结果（行级 / unified）：复制按钮 + 只读带行号视图。
func (a *App) diffTextResult(t *mgo.Theme, tr func(string, ...any) string, key string, sig *mgo.Signal[string]) {
	mgo.Column().Style(s.Width(s.Fill), s.Grow(1), s.Shrink(1), s.MinHeight(0), s.Gap(tSpace(1))).Children(func() {
		mgo.Dynamic(func() {
			out := sig.Get()
			if strings.TrimSpace(out) == "" {
				a.emptyHint(tr("diff.empty_hint"))
				return
			}
			mgo.Row().Style(s.Width(s.Fill), s.Gap(tSpace(2)), s.Align(s.Center)).Children(func() {
				a.linkButton(a.t("common.copy_result"), func() { a.copyText(out) })
			})
			a.codeViewer(key, a.clip(out))
		})
	})
}

// diffVisualBody 是「着色对比」tab：未勾选忽略选项时用 MyGo 的左右对齐 diff 视图
// （连接线 + 行号，接近 VS Code）；勾选后该组件不支持忽略，退回手工着色表；
// 预览被省略（超大输入）时给出词级标记文本兜底。
func (a *App) diffVisualBody(t *mgo.Theme, tr func(string, ...any) string) {
	mgo.Dynamic(func() {
		if strings.TrimSpace(a.diffA.Get()) == "" && strings.TrimSpace(a.diffB.Get()) == "" {
			a.emptyHint(tr("diff.empty_hint"))
			return
		}
		if a.diffIgnoreSpace.Get() || a.diffIgnoreCase.Get() {
			a.resultPanel(func() {
				hintParagraph(tr("diff.visual_ignore_note"), ant.TextSecondary())
				a.diffVisualCard(t, tr)
			})
			return
		}
		if st := a.diffView.Get(); st != nil && st.Omitted {
			if val := a.diffWord.Get(); strings.TrimSpace(val) != "" {
				hintParagraph(tr("diff.visual_omitted"), ant.TextSecondary())
				a.codeViewer("diff_word", a.clip(val))
				return
			}
		}
		a.resultPanel(func() { a.diffViewEditor() })
	})
}

// diffViewEditor 渲染 MyGo 的左右对齐 diff 视图：两侧文本变化时同步缓冲区，视图自行比较；
// 显示全部行（不折叠未变段落）、软换行、行号与连接线。
func (a *App) diffViewEditor() {
	mgo.Dynamic(func() {
		oldText, newText := a.diffA.Get(), a.diffB.Get()
		layout := editor.DiffSplit
		if a.isMobile() {
			// 手机着色 tab 用统一视图：单列上下标出旧/新行，不让两侧各约 170 DIP
			// 并排硬折行、行号与连接线错位。
			layout = editor.DiffUnified
		}
		if a.diffVS == nil {
			a.diffVS = &editor.DiffState{
				Old:             editor.NewBuffer(oldText),
				New:             editor.NewBuffer(newText),
				Layout:          layout,
				Wrap:            true,
				ExpandUnchanged: true,
				Connectors:      true,
			}
		} else {
			a.diffVS.Layout = layout
		}
		if a.diffVS.Old.String() != oldText {
			a.diffVS.Old.Set(oldText)
		}
		if a.diffVS.New.String() != newText {
			a.diffVS.New.Set(newText)
		}
		editor.DiffView(a.diffVS).Style(s.Grow(1), s.Shrink(1), s.Width(s.Fill), s.MinHeight(0))
	})
}

// scheduleDiff 在两侧输入或选项变化后自动比较。自动执行不写历史；两侧都为空
// 时清空结果，合计超过 256 KiB 时清空过期结果、暂停自动比较并显示提示。
func (a *App) scheduleDiff() {
	left, right := a.diffA.Peek(), a.diffB.Peek()
	if left == "" && right == "" {
		a.diffAutoGen++
		a.clearDiffResult()
		return
	}
	if len(left)+len(right) > diffAutoMaxBytes {
		a.diffAutoGen++
		a.clearDiffResult()
		a.diffAutoPaused.Set(true)
		return
	}
	a.diffAutoPaused.Set(false)
	a.diffAutoGen++
	seq := a.diffAutoGen
	a.deferAuto(diffAutoDelay, seq, &a.diffAutoGen, func() {
		oldSuppress := a.suppressHis
		a.suppressHis = true
		a.runDiffNow()
		a.suppressHis = oldSuppress
	})
}

// clearDiffResult 只清空结果与提示，不动两侧输入和选项。
func (a *App) clearDiffResult() {
	a.diffOut.Set("")
	a.diffUni.Set("")
	a.diffSum.Set("")
	a.diffWord.Set("")
	a.diffNote.Set("")
	a.diffView.Set(&diffViewState{})
	a.diffAutoPaused.Set(false)
}

func (a *App) clearDiff() {
	a.diffAutoGen++
	a.diffA.Set("")
	a.diffB.Set("")
	a.clearDiffResult()
}

func (a *App) swapDiff() {
	left, right := a.diffA.Peek(), a.diffB.Peek()
	a.diffA.Set(right)
	a.diffB.Set(left)
	a.runDiff()
}

// runDiff 是显式或交换等立即执行入口：取消尚未触发的自动比较并清掉暂停状态。
func (a *App) runDiff() {
	a.diffAutoGen++
	a.runDiffNow()
}

func (a *App) runDiffNow() {
	a.diffAutoPaused.Set(false)
	left := a.diffA.Peek()
	right := a.diffB.Peek()
	if left == "" && right == "" {
		a.clearDiffResult()
		return
	}
	opt := diffx.Options{
		IgnoreSpace: a.diffIgnoreSpace.Peek(),
		IgnoreCase:  a.diffIgnoreCase.Peek(),
	}
	lines, limited := diffx.LinesGuardOpt(left, right, opt, diffLimit())
	// 预算在切分前直接拒绝（超行数 / 超字节预算）时 lines 为空：没有保底差异行，
	// 不能沿用“结果以整体替换呈现”的说明并展示 0/0/0 摘要与空结果。
	if limited && len(lines) == 0 {
		a.diffNote.Set(a.t("diff.guard_no_result"))
		a.diffSum.Set("")
		a.diffWord.Set("")
		a.diffOut.Set("")
		a.diffUni.Set("")
		a.diffView.Set(&diffViewState{})
		a.pushHistory("diff", left)
		return
	}
	if limited {
		a.diffNote.Set(a.t("diff.guard_note"))
	} else {
		a.diffNote.Set("")
	}
	st := diffx.Count(lines)
	// 两侧完全一致时直接说明，而不是「新增 0 行 · 删除 0 行」让人怀疑是否运行过。
	if st.Added == 0 && st.Removed == 0 && st.Same > 0 {
		a.diffSum.Set(a.t("diff.identical"))
	} else {
		a.diffSum.Set(a.t("diff.sum", st.Added, st.Removed, st.Same))
	}
	visualOK := !limited && len(lines) <= diffVisualMaxRows && len(left)+len(right) <= diffWordMaxBytes
	// 着色预览本身已经展示词级改动，普通规模下不再额外做整段词级对比；
	// 只有预览被省略（大输入 / 超多行 / 触发行级保护）才生成可复制的标记文本。
	if visualOK {
		a.diffWord.Set("")
	} else if len(left)+len(right) > diffWordMaxBytes {
		a.diffWord.Set(a.t("diff.word_too_large"))
	} else {
		wordLines, wordLimited := diffx.WordsGuard(left, right, opt, diffx.Limit{Timeout: 400 * time.Millisecond})
		if wordLimited {
			a.diffWord.Set(a.t("diff.word_limited"))
		} else {
			a.diffWord.Set(diffx.RenderInline(wordLines))
		}
	}
	if len(lines) > 20000 {
		a.diffOut.Set(a.t("diff.too_many"))
		a.diffUni.Set("")
		a.diffView.Set(&diffViewState{Omitted: true})
		a.pushHistory("diff", left)
		return
	}
	a.diffOut.Set(diffx.Render(lines))
	a.diffUni.Set(diffx.UnifiedFromLines(lines, "a.txt", "b.txt"))
	if !visualOK {
		a.diffView.Set(&diffViewState{Omitted: true})
	} else {
		a.diffView.Set(&diffViewState{Rows: diffx.SideRows(lines)})
	}
	a.pushHistory("diff", left)
}

func diffCellBackground(t *mgo.Theme, kind diffx.Kind, present bool) s.Color {
	if !present {
		return t.SurfacePressed
	}
	switch kind {
	case diffx.Del:
		return t.Danger.Alpha(0.10)
	case diffx.Add:
		return t.Success.Alpha(0.10)
	default:
		return t.Surface
	}
}

func diffGutter(cell diffx.SideCell) string {
	if !cell.Present {
		return ""
	}
	sign := " "
	switch cell.Kind {
	case diffx.Del:
		sign = "−"
	case diffx.Add:
		sign = "+"
	}
	return sign + " " + strconv.Itoa(cell.LineNo)
}

func (a *App) diffCellSpans(t *mgo.Theme, cell diffx.SideCell) []mgo.Span {
	if !cell.Present {
		return []mgo.Span{{Text: " "}}
	}
	if len(cell.Parts) == 0 {
		text := cell.Text
		if text == "" {
			text = " "
		}
		return []mgo.Span{{Text: text}}
	}
	spans := make([]mgo.Span, 0, len(cell.Parts))
	for _, part := range cell.Parts {
		span := mgo.Span{Text: part.Text}
		switch part.Kind {
		case diffx.Del:
			span.Style = s.Of(s.Background(t.Danger.Alpha(0.30)), s.Radius(t.Space(0.5)))
		case diffx.Add:
			span.Style = s.Of(s.Background(t.Success.Alpha(0.32)), s.Radius(t.Space(0.5)))
		}
		spans = append(spans, span)
	}
	if len(spans) == 0 || (len(spans) == 1 && spans[0].Text == "") {
		spans = []mgo.Span{{Text: " "}}
	}
	return spans
}

// diffVisualCell 把一侧的一行画成带行号、背景与行内高亮片段的块；桌面端两列
// 均分整行，移动端它单独占满整行。不存在的对侧用主题弱底色占位。
func (a *App) diffVisualCell(t *mgo.Theme, cell diffx.SideCell) {
	bg := diffCellBackground(t, cell.Kind, cell.Present)
	if !cell.Present {
		mgo.Text(" ").Style(
			s.Width(s.Fill), s.Grow(1), s.MinWidth(0), s.MinHeight(t.Space(6)),
			s.Background(bg), s.Padding(t.Space(1), t.Space(2)),
			s.Font(diffCodeFont), s.FontSize(t.FontSize), s.LineHeight(1.5),
		)
		return
	}
	mgo.Row().Style(
		s.Width(s.Fill), s.Grow(1), s.MinWidth(0), s.Background(bg),
		s.Padding(t.Space(1), t.Space(2)), s.Gap(t.Space(2)), s.Align(s.Start),
	).Children(func() {
		mgo.Text(diffGutter(cell)).Style(
			s.Font(diffCodeFont), s.FontSize(t.FontSize), s.LineHeight(1.5),
			s.TextColor(t.TextMuted), s.Width(t.Space(7)), s.TextAlign(s.End),
		)
		mgo.Spans(a.diffCellSpans(t, cell)).Style(
			s.Grow(1), s.MinWidth(0), s.Font(diffCodeFont), s.FontSize(t.FontSize),
			s.LineHeight(1.5), s.TextColor(t.Text), s.BreakAll(true),
		).Selectable()
	})
}

// diffVisualCard 展示桌面端双栏 / 移动端单列的逐行着色对比。仅消费 diffx.SideRows
// 生成的结构化数据；大小超过阈值时不生成着色节点，改由下方文本结果兜底。
func (a *App) diffVisualCard(t *mgo.Theme, tr func(string, ...any) string) {
	mgo.Dynamic(func() {
		st := a.diffView.Get()
		if st == nil || (!st.Omitted && len(st.Rows) == 0) {
			return
		}
		// tab 名称已经是「着色对比 / Highlights」，内部不再重复同名标题。
		if st.Omitted {
			hintParagraph(tr("diff.visual_omitted"), ant.TextSecondary())
			return
		}
		hintParagraph(tr("diff.visual_hint"), ant.TextSecondary())
		if a.isMobile() {
			// 移动端单列：相同行只出现一次；改动行先红后绿展示，保留原行号。
			mgo.Column().Style(s.Width(s.Fill), s.Gap(t.Space(0.5))).Children(func() {
				for _, row := range st.Rows {
					row := row
					if row.Left.Present && row.Right.Present && row.Left.Kind == diffx.Equal {
						a.diffVisualCell(t, row.Left)
						continue
					}
					if row.Left.Present {
						a.diffVisualCell(t, row.Left)
					}
					if row.Right.Present {
						a.diffVisualCell(t, row.Right)
					}
				}
			})
			return
		}
		mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(1))).Children(func() {
			mgo.Box().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
				hintParagraph(tr("diff.visual_left"), ant.TextSecondary())
			})
			mgo.Box().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
				hintParagraph(tr("diff.visual_right"), ant.TextSecondary())
			})
		})
		mgo.Column().Style(s.Width(s.Fill), s.Gap(t.Space(0.5))).Children(func() {
			for _, row := range st.Rows {
				row := row
				mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(1)), s.Align(s.Stretch)).Children(func() {
					a.diffVisualCell(t, row.Left)
					a.diffVisualCell(t, row.Right)
				})
			}
		})
	})
}
