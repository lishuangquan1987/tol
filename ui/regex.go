package ui

import (
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	mgo "github.com/egoist/mygo/ui"
	"github.com/lishuangquan1987/mygo-antdesign/v2/ant"

	"github.com/lishuangquan1987/tol/internal/i18n"
	"github.com/lishuangquan1987/tol/internal/tools/regexx"
)

const (
	sampleRegexPattern = `(\w+)=(\w+)`
	sampleRegexInput   = "name=tol version=0.1 mode=local"

	// 高亮预览与表格仅渲染有限的匹配 / 字符：完整结果仍可一键复制，
	// 避免 x* 这类模式命中 10,000 次或数 MB 输入时一次创建过多文本节点。
	regexPreviewMaxMatches = 500
	regexPreviewMaxBytes   = 16 << 10
	regexValuePreviewRunes = 180

	regexAutoDelay = 160 * time.Millisecond
	regexCodeFont  = "Consolas, 'Courier New', monospace"
	regexZeroMark  = "∅"
)

// regexViewState 是一次正则执行的结构化结果。Find 模式保存全部匹配用于高亮、
// 逐条导航与捕获组表格；Replace 模式额外保存替换后的完整输出。指针信号每次
// 替换为新值，避免界面读取已被后续执行修改的切片。
type regexViewState struct {
	Mode      string
	Matches   []regexx.Match
	Truncated bool
	Input     string
	Output    string
}

// regexCodeSnapshot 是生成代码时的输入 / 选项快照。生成代码依赖 pattern、input、
// replacement 与 i/m/s；任一变化后旧代码即失效，避免继续展示与当前输入不一致的
// 代码（PCRE 开关不影响生成结果，但为简单起见也纳入比较）。语言不参与比较。
type regexCodeSnapshot struct {
	pattern string
	input   string
	repl    string
	opt     regexx.Options
}

func (a *App) regexPage() {
	t := mgoUntrackTheme()
	lang := a.lang.Peek()
	tr := func(key string, args ...any) string { return i18n.T(lang, key, args...) }
	col := a.fillPageColumn(t)
	col.Children(func() {
		a.fillHeader(t, tr("regex.title"), tr("regex.desc"))

		regexLabels := []string{tr("regex.result_title"), tr("regex.code_title"), tr("regex.presets_title")}
		if a.isMobile() {
			// 手机窄屏：短标签，三个 tab 才不会被截断。
			regexLabels = []string{tr("regex.result_title"), tr("regex.code_short"), tr("regex.presets_short")}
		}
		// 统一骨架：模式 / 标志 / 替换与操作 / 错误提示都在上方整行工具区；下方左测试文本、
		// 右结果三个 tab 顶底对齐，各自在框内滚动。
		a.workbench(t, func() {
			mainTextInput(a.rePattern, tr("regex.pattern_placeholder"), tr("regex.pattern_aria"), a.scheduleRegex)

			// 标志一行（小一号）：i / m / s / PCRE；PCRE 的说明只在勾选时显示。
			mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(3)), s.Align(s.Center), s.Wrap(true)).Children(func() {
				ant.Checkbox(a.reIgnoreCase, tr("regex.flag_ignore_case"), ant.Size(ant.Small), ant.OnChange(a.scheduleRegex))
				ant.Checkbox(a.reMultiline, tr("regex.flag_multiline"), ant.Size(ant.Small), ant.OnChange(a.scheduleRegex))
				ant.Checkbox(a.reDotAll, tr("regex.flag_dotall"), ant.Size(ant.Small), ant.OnChange(a.scheduleRegex))
				mgo.Dynamic(func() {
					ant.Checkbox(a.rePCRE, tr("regex.pcre"), ant.Size(ant.Small), ant.OnChange(a.scheduleRegex))
				})
			})
			mgo.Dynamic(func() {
				if a.rePCRE.Get() {
					hintParagraph(tr("regex.pcre_on_hint"), ant.TextSecondary())
				}
			})

			a.inlineFieldRow(t, func() {
				ant.TextInput(a.reRepl, ant.Size(ant.Small), ant.Placeholder(tr("regex.repl_placeholder")), ant.AriaLabel(tr("regex.repl_aria")), ant.OnChange(a.scheduleRegex))
			}, func() {
				ant.Button(tr("regex.find"), ant.Size(ant.Small), ant.Primary(), ant.OnClick(func() { a.runRegex("find") }))
				ant.Button(tr("regex.replace"), ant.Size(ant.Small), ant.OnClick(func() { a.runRegex("replace") }))
				a.smallText(tr("common.fill_sample"), func() {
					a.rePattern.Set(sampleRegexPattern)
					a.reInput.Set(sampleRegexInput)
					a.runRegex("find")
				})
				a.smallText(tr("common.clear"), a.clearRegex)
			})
			a.errorAlert(a.reErr)
		}, func() {
			a.paneTitle(tr("workbench.test_text"))
		}, func() {
			a.resultTabBar("regex", regexLabels)
			// 生成代码 tab 的语言按钮放在右栏头（与结果标题 / 动作同一行），下面只留代码面板，
			// 这样切换 tab 时右框顶边仍与左侧测试文本编辑器对齐。
			mgo.Dynamic(func() {
				if a.tabState("regex").Get() != 1 {
					return
				}
				mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Wrap(true), s.Align(s.Center)).Children(func() {
					ant.Button(tr("regex.code_go"), ant.Size(ant.Small), ant.OnClick(func() { a.genRegexCode("go") }))
					ant.Button(tr("regex.code_js"), ant.Size(ant.Small), ant.OnClick(func() { a.genRegexCode("js") }))
					ant.Button(tr("regex.code_python"), ant.Size(ant.Small), ant.OnClick(func() { a.genRegexCode("python") }))
				})
			})
		}, func() {
			a.editorInput(a.reInput, tr("regex.input_placeholder"), tr("regex.input_aria"), a.scheduleRegex)
		}, func() {
			a.resultTabBody("regex", regexLabels,
				func() {
					mgo.Dynamic(func() {
						st := a.reView.Get()
						if st == nil || st.Mode == "" {
							if a.reErr.Get() == "" {
								a.emptyHint(tr("regex.empty_hint"))
							}
							return
						}
						a.resultPanel(func() {
							mgo.ScrollView().Style(s.Width(s.Fill), s.Grow(1), s.Shrink(1), s.MinHeight(0)).Children(func() {
								a.regexFeedback(t, tr)
							})
						})
					})
				},
				func() {
					mgo.Dynamic(func() {
						code := a.reCode.Get()
						if strings.TrimSpace(code) == "" {
							a.emptyHint(tr("regex.code_empty"))
							return
						}
						a.codeViewer("regex_code", a.clip(code))
					})
				},
				func() {
					a.resultPanel(func() {
						mgo.ScrollView().Style(s.Width(s.Fill), s.Grow(1), s.Shrink(1), s.MinHeight(0)).Children(func() {
							hintParagraph(tr("regex.presets_hint"), ant.TextSecondary())
							mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Wrap(true)).Children(func() {
								for _, p := range regexx.Presets {
									p := p
									ant.Button(tr("regex.preset."+p.Key), ant.OnClick(func() {
										a.rePattern.Set(p.Pattern)
										a.reInput.Set(p.Sample)
										a.runRegex("find")
									}))
								}
							})
						})
					})
				},
			)
		})
	})
}

// regexOptions 把界面上的引擎与 i / m / s 开关交给纯函数工具层。
func (a *App) regexOptions() regexx.Options {
	return regexx.Options{
		PCRE:       a.rePCRE.Peek(),
		IgnoreCase: a.reIgnoreCase.Peek(),
		Multiline:  a.reMultiline.Peek(),
		DotAll:     a.reDotAll.Peek(),
	}
}

// scheduleRegex 在参数变化后延迟重算，连续输入只执行最后一次；PCRE 的最坏
// 一次执行仍受工具层 2 秒超时约束。输入为空时立即清掉旧结果与错误，避免
// 残留与当前输入不一致的匹配。自动执行不写历史，显式点按钮才记录。
func (a *App) scheduleRegex() {
	a.regexAutoGen++
	gen := a.regexAutoGen
	// 输入 / 选项一变就立即让生成的代码失效（不等 160 ms 防抖），避免旧代码
	// 在新输入旁继续可见 / 可复制。
	a.invalidateStaleRegexCode()
	// 只跳过真正为空的表达式；单个空格也是合法正则，不能按 TrimSpace 误清。
	if a.rePattern.Peek() == "" {
		a.reErr.Set("")
		a.reOut.Set("")
		a.reCode.Set("")
		a.reCodeSnap = regexCodeSnapshot{}
		a.reView.Set(&regexViewState{})
		a.rePick.Set(0)
		return
	}
	a.deferAuto(regexAutoDelay, gen, &a.regexAutoGen, func() {
		mode := a.lastRegex
		if mode == "" {
			mode = "find"
		}
		oldSuppress := a.suppressHis
		a.suppressHis = true
		a.runRegexNow(mode)
		a.suppressHis = oldSuppress
	})
}

// runRegex 执行当前页主操作并取消尚未触发的自动重算。
func (a *App) runRegex(mode string) {
	a.regexAutoGen++
	a.runRegexNow(mode)
}

// runRegexNow 是显式执行与自动重算共用的执行路径；是否写历史由调用方通过
// suppressHis 决定。
func (a *App) runRegexNow(mode string) {
	if mode != "replace" {
		mode = "find"
	}
	a.lastRegex = mode
	// 防御性失效：即使输入通过非控件路径变化、没走 scheduleRegex，重算时也不会
	// 让旧代码与新结果并存。快照仍匹配时（同一输入再次点「匹配」）保留代码。
	a.invalidateStaleRegexCode()
	a.reErr.Set("")
	pattern := a.rePattern.Peek()
	input := a.reInput.Peek()
	opt := a.regexOptions()
	switch mode {
	case "find":
		res, err := regexx.FindWithOptions(pattern, input, opt)
		if err != nil {
			a.failRegex(err)
			return
		}
		a.reOut.Set(regexAllMatchesText(res.Matches))
		a.reView.Set(&regexViewState{
			Mode:      "find",
			Matches:   res.Matches,
			Truncated: res.Truncated,
			Input:     input,
		})
	case "replace":
		res, err := regexx.FindWithOptions(pattern, input, opt)
		if err != nil {
			a.failRegex(err)
			return
		}
		out, err := regexx.ReplaceWithOptions(pattern, input, a.reRepl.Peek(), opt)
		if err != nil {
			a.failRegex(err)
			return
		}
		a.reOut.Set(out)
		a.reView.Set(&regexViewState{
			Mode:      "replace",
			Matches:   res.Matches,
			Truncated: res.Truncated,
			Input:     input,
			Output:    out,
		})
	}
	a.rePick.Set(0)
	a.pushHistory("regex", input)
}

func (a *App) failRegex(err error) {
	a.reErr.Set(a.errText(err))
	a.reOut.Set("")
	a.reView.Set(&regexViewState{})
	a.rePick.Set(0)
}

// clearRegex 清空输入、结果与最后一次操作；保留引擎 / 标志偏好，便于继续使用。
func (a *App) clearRegex() {
	a.regexAutoGen++
	a.rePattern.Set("")
	a.reInput.Set("")
	a.reRepl.Set("")
	a.reOut.Set("")
	a.reErr.Set("")
	a.reCode.Set("")
	a.reCodeSnap = regexCodeSnapshot{}
	a.reView.Set(&regexViewState{})
	a.rePick.Set(0)
	a.lastRegex = ""
}

// regexCodeCurrentSnapshot 返回当前与代码生成相关的输入 / 选项快照。
func (a *App) regexCodeCurrentSnapshot() regexCodeSnapshot {
	return regexCodeSnapshot{
		pattern: a.rePattern.Peek(),
		input:   a.reInput.Peek(),
		repl:    a.reRepl.Peek(),
		opt:     a.regexOptions(),
	}
}

// invalidateStaleRegexCode 在当前输入 / 选项与生成代码时的快照不一致时清掉旧代码。
func (a *App) invalidateStaleRegexCode() {
	if a.reCode.Peek() == "" {
		return
	}
	if a.reCodeSnap != a.regexCodeCurrentSnapshot() {
		a.reCode.Set("")
		a.reCodeSnap = regexCodeSnapshot{}
	}
}

// regexFeedback 渲染结构化结果：替换输出、匹配高亮、逐条导航和捕获组表格。
func (a *App) regexFeedback(t *mgo.Theme, tr func(string, ...any) string) {
	mgo.Dynamic(func() {
		st := a.reView.Get()
		pick := a.rePick.Get()
		if st == nil || st.Mode == "" {
			a.section("", func() {
				hintParagraph(tr("regex.empty_hint"), ant.TextSecondary())
			})
			return
		}
		if st.Mode == "replace" {
			a.regexReplaceResult(t, tr, st)
		}
		a.regexMatchesCard(t, tr, st, pick, st.Mode == "replace")
	})
}

func (a *App) regexReplaceResult(t *mgo.Theme, tr func(string, ...any) string, st *regexViewState) {
	a.section(tr("regex.replace_result_title"), func() {
		if st.Output == "" {
			hintParagraph(tr("regex.replace_empty"), ant.TextSecondary())
		} else {
			a.codeBlock(a.clip(st.Output))
		}
		if st.Output == "" {
			return
		}
		a.linkButton(tr("common.copy_result"), func() {
			a.copyText(st.Output)
		})
	})
}

func (a *App) regexMatchesCard(t *mgo.Theme, tr func(string, ...any) string, st *regexViewState, pick int, showTitle bool) {
	title := ""
	if showTitle {
		// 替换模式下上面已有「替换结果」，这里的匹配明细需用不同标题区分；find 模式的
		// tab 本身已叫「结果」，不在正文重复。
		title = tr("regex.matches_title")
	}
	a.section(title, func() {
		if len(st.Matches) == 0 {
			ant.Tag(tr("regex.count", 0))
			hintParagraph(tr("regex.none"), ant.TextSecondary())
			return
		}

		shown := len(st.Matches)
		if shown > regexPreviewMaxMatches {
			shown = regexPreviewMaxMatches
		}
		if pick < 0 || pick >= shown {
			pick = 0
		}
		m := st.Matches[pick]

		ant.Tag(tr("regex.count", len(st.Matches)))
		if st.Truncated {
			ant.Paragraph(tr("regex.truncated", regexx.MaxMatches), ant.TextWarning())
		}
		if shown < len(st.Matches) {
			hintParagraph(tr("regex.preview_limited", shown, len(st.Matches), regexPreviewMaxMatches), ant.TextSecondary())
		}

		if len(st.Input) > regexPreviewMaxBytes {
			hintParagraph(tr("regex.preview_too_large", regexPreviewMaxBytes/1024), ant.TextSecondary())
		} else {
			a.regexHighlight(t, st.Input, st.Matches, pick, shown)
		}
		if regexHasZeroWidth(st.Matches[:shown]) {
			hintParagraph(tr("regex.zero_width_hint"), ant.TextSecondary())
		}

		line, col := regexLineCol(st.Input, m.Index)
		ant.Paragraph(tr("regex.selected_summary", pick+1, shown, line, col), ant.TextStrong())

		mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Wrap(true), s.Align(s.Center)).Children(func() {
			ant.Button(tr("regex.prev"), ant.Size(ant.Small), ant.Disabled(shown <= 1), ant.OnClick(func() {
				a.stepRegex(-1)
			}))
			ant.Button(tr("regex.next"), ant.Size(ant.Small), ant.Disabled(shown <= 1), ant.OnClick(func() {
				a.stepRegex(1)
			}))
			ant.Button(tr("regex.copy_match"), ant.Size(ant.Small), ant.ButtonText(),
				ant.Disabled(m.Text == ""), ant.OnClick(func() { a.copyText(m.Text) }))
			ant.Button(tr("regex.copy_groups"), ant.Size(ant.Small), ant.ButtonText(),
				ant.OnClick(func() { a.copyText(regexGroupsText(m, tr("regex.group_unmatched"))) }))
			ant.Button(tr("regex.copy_all_matches"), ant.Size(ant.Small), ant.ButtonText(),
				ant.Disabled(regexAllMatchesText(st.Matches) == ""), ant.OnClick(func() {
					a.copyText(regexAllMatchesText(st.Matches))
				}))
		})

		ant.Paragraph(tr("regex.groups_title"), ant.TextStrong())
		rows := make([][]string, 0, len(m.Groups)+1)
		rows = append(rows, []string{"$0", regexShorten(regexVisibleValue(m.Text)), tr("regex.line_col_short", line, col)})
		for i, g := range m.Groups {
			name := g.Name
			if name == "" {
				name = "$" + strconv.Itoa(i+1)
			}
			value := g.Value
			pos := tr("regex.no_position")
			if !g.Set {
				value = tr("regex.group_unmatched")
			} else {
				gl, gc := regexLineCol(st.Input, g.Index)
				pos = tr("regex.line_col_short", gl, gc)
				value = regexShorten(regexVisibleValue(value))
			}
			rows = append(rows, []string{name, value, pos})
		}
		ant.Table([]ant.TableColumn{
			{Title: tr("regex.col_group"), ID: "group", Width: t.Space(22)},
			{Title: tr("regex.col_value"), ID: "value"},
			{Title: tr("regex.col_position"), ID: "position", Width: t.Space(24)},
		}, rows, ant.TableBordered(), ant.TableSize(ant.Small))
		if regexHasClippedValue(m) {
			hintParagraph(tr("regex.value_clipped_hint", regexValuePreviewRunes), ant.TextSecondary())
		}
	})
}

// regexHighlight 用主题色把命中位置直接画在测试文本上：全部命中为浅成功色，
// 当前选中的一条为选区色；零宽命中用 ∅ 标出，不会悄悄从高亮里消失。
func (a *App) regexHighlight(t *mgo.Theme, input string, matches []regexx.Match, selected, limit int) {
	segments := regexHighlightSegments(input, matches, selected, limit)
	spans := make([]mgo.Span, 0, len(segments))
	normal := s.Of(s.Background(t.Success.Alpha(0.18)), s.Radius(t.Space(0.75)))
	active := s.Of(s.Background(t.Selection), s.FontWeight(s.Bold), s.Radius(t.Space(0.75)))
	for _, seg := range segments {
		span := mgo.Span{Text: seg.Text}
		if seg.Match >= 0 {
			if seg.Selected {
				span.Style = active
			} else {
				span.Style = normal
			}
		}
		spans = append(spans, span)
	}
	mgo.Spans(spans).Style(
		s.Font(regexCodeFont),
		s.FontSize(t.FontSize),
		s.LineHeight(1.55),
		s.TextColor(t.Text),
		s.Width(s.Fill),
		s.Background(t.Surface),
		s.BorderWidth(1),
		s.BorderColor(t.Border),
		s.Radius(t.Space(1.25)),
		s.Padding(t.Space(2), t.Space(3)),
	).Selectable()
}

// stepRegex 在当前可浏览的匹配间循环切换。最多浏览前 regexPreviewMaxMatches 条，
// 完整的命中总数与复制仍覆盖工具层返回的全部结果。
func (a *App) stepRegex(delta int) {
	st := a.reView.Peek()
	if st == nil || len(st.Matches) == 0 {
		return
	}
	n := len(st.Matches)
	if n > regexPreviewMaxMatches {
		n = regexPreviewMaxMatches
	}
	next := a.rePick.Peek() + delta
	if next < 0 {
		next = n - 1
	}
	if next >= n {
		next = 0
	}
	a.rePick.Set(next)
}

// regexSegment 是高亮预览的一段：Match >= 0 表示命中段，-1 表示普通文本。
type regexSegment struct {
	Text     string
	Match    int
	Selected bool
	Zero     bool
}

// regexHighlightSegments 把输入与匹配切成可渲染的文本段。叠加或越界的匹配
// 会被跳过，保证输出不会重复显示同一段原文；零宽匹配插入一个可见标记。
func regexHighlightSegments(input string, matches []regexx.Match, selected, limit int) []regexSegment {
	if limit <= 0 || limit > len(matches) {
		limit = len(matches)
	}
	if selected < 0 || selected >= limit {
		selected = -1
	}
	out := make([]regexSegment, 0, limit*2+1)
	pos := 0
	for i := 0; i < limit; i++ {
		m := matches[i]
		if m.Index < pos || m.Index > len(input) {
			continue
		}
		end := m.Index + len(m.Text)
		if end < m.Index || end > len(input) {
			end = len(input)
		}
		if m.Index > pos {
			out = append(out, regexSegment{Text: input[pos:m.Index], Match: -1})
		}
		seg := regexSegment{Text: input[m.Index:end], Match: i, Selected: i == selected}
		if end == m.Index {
			seg.Text = regexZeroMark
			seg.Zero = true
		}
		out = append(out, seg)
		pos = end
	}
	if pos < len(input) {
		out = append(out, regexSegment{Text: input[pos:], Match: -1})
	}
	return out
}

// regexLineCol 把字节偏移换算成从 1 开始的行列（列按 rune 计，标签页算一列）。
func regexLineCol(input string, byteIndex int) (line, col int) {
	if byteIndex < 0 {
		byteIndex = 0
	}
	if byteIndex > len(input) {
		byteIndex = len(input)
	}
	line, col = 1, 1
	for i, r := range input {
		if i >= byteIndex {
			break
		}
		if r == '\n' {
			line++
			col = 1
		} else {
			col++
		}
	}
	return line, col
}

// regexAllMatchesText 汇总全部完整匹配（每行一条，含重复项）。全是零宽匹配时
// 返回空串，界面据此禁用无意义的「复制全部匹配」。
func regexAllMatchesText(matches []regexx.Match) string {
	parts := make([]string, 0, len(matches))
	any := false
	for _, m := range matches {
		if m.Text != "" {
			any = true
		}
		parts = append(parts, m.Text)
	}
	if !any {
		return ""
	}
	return strings.Join(parts, "\n")
}

// regexGroupsText 复制当前匹配的完整分组值（不截断）；每组一行，名称和值以
// 制表符分隔，方便贴入表格或继续处理。
func regexGroupsText(m regexx.Match, unmatched string) string {
	var b strings.Builder
	b.WriteString("$0\t")
	b.WriteString(m.Text)
	for i, g := range m.Groups {
		name := g.Name
		if name == "" {
			name = "$" + strconv.Itoa(i+1)
		}
		value := g.Value
		if !g.Set {
			value = unmatched
		}
		b.WriteByte('\n')
		b.WriteString(name)
		b.WriteByte('\t')
		b.WriteString(value)
	}
	return b.String()
}

// regexVisibleValue 把控制字符转成可见形式，避免制表符 / 回车在白底表格里
// 看起来像空格或造成排版异常；普通文本、中文与可见换行保持原样。
func regexVisibleValue(value string) string {
	value = strings.ReplaceAll(value, "\r", `\r`)
	value = strings.ReplaceAll(value, "\t", `\t`)
	return value
}

func regexShorten(value string) string {
	r := []rune(value)
	if len(r) <= regexValuePreviewRunes {
		return value
	}
	return string(r[:regexValuePreviewRunes]) + "…"
}

func regexHasClippedValue(m regexx.Match) bool {
	if len([]rune(m.Text)) > regexValuePreviewRunes {
		return true
	}
	for _, g := range m.Groups {
		if g.Set && len([]rune(g.Value)) > regexValuePreviewRunes {
			return true
		}
	}
	return false
}

func regexHasZeroWidth(matches []regexx.Match) bool {
	for _, m := range matches {
		if m.Text == "" {
			return true
		}
	}
	return false
}

func (a *App) genRegexCode(lang string) {
	a.reErr.Set("")
	snap := a.regexCodeCurrentSnapshot()
	code, err := regexx.CodeWithOptions(lang, snap.pattern, snap.input, snap.repl, snap.opt)
	if err != nil {
		a.reErr.Set(a.errText(err))
		a.reCode.Set("")
		a.reCodeSnap = regexCodeSnapshot{}
		return
	}
	a.reCodeSnap = snap
	a.reCode.Set(code)
}
