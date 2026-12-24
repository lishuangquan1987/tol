package ui

import (
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode"

	s "github.com/egoist/mygo/style"
	mgo "github.com/egoist/mygo/ui"
	"github.com/lishuangquan1987/mygo-antdesign/v2/ant"

	"github.com/lishuangquan1987/tol/internal/i18n"
	"github.com/lishuangquan1987/tol/internal/tools/jsonx"
)

const sampleJSON = `{
  "id": 1024,
  "name": "tol",
  "tags": ["json", "toolbox"],
  "user": {"email": "dev@example.com", "active": true},
  "scores": [90, 85, 77]
}`

const sampleSchema = `{
  "type": "object",
  "required": ["id", "name"],
  "properties": {
    "id": {"type": "integer", "minimum": 1},
    "name": {"type": "string", "minLength": 1},
    "tags": {"type": "array", "items": {"type": "string"}},
    "user": {
      "type": "object",
      "required": ["email"],
      "properties": {"email": {"type": "string"}},
      "additionalProperties": false
    }
  }
}`

const (
	jsonAutoDelay    = 220 * time.Millisecond
	jsonAutoMaxBytes = 256 << 10

	// 错误上下文最多展示约 140 个显示列，长行时以出错列为中心截取。
	jsonErrContextSpan = 140
)

// jsonErrorContext 是一次 JSON 语法错误对应的上下文片段。
// Snippet 含出错行与 ^ 指示行，供界面原样展示，不翻译数据。
type jsonErrorContext struct {
	Line    int
	Col     int
	Snippet string
}

func (a *App) jsonPage() {
	t := mgoUntrackTheme()
	lang := a.lang.Peek()
	tr := func(key string, args ...any) string { return i18n.T(lang, key, args...) }
	col := a.fillPageColumn(t)
	col.Children(func() {
		a.fillHeader(t, tr("json.title"), tr("json.desc"))

		// 结果区两个 tab：「结果」是当前操作的输出；「对比 / Schema」是 B 面板输入，
		// 对应操作在左侧「更多」下拉里（次级），这里只放输入与示例，避免同一操作出现两个入口。
		compareLabel := tr("json.compare_label")
		if a.isMobile() {
			compareLabel = tr("json.compare_short") // 手机窄屏：短标签，避免 tab 条溢出
		}
		tabLabels := []string{tr("common.result"), compareLabel}

		// 统一骨架：操作 / 选项 / jq / 提示全部在上方整行工具区；下方左输入框、右结果区
		// 顶底对齐。自动执行已覆盖日常刷新，「运行」是 > 256 KiB 暂停后唯一的显式执行入口，
		// 也是页面唯一的主按钮。
		a.workbench(t, func() {
			a.fillToolbar(func() {
				// 一页只有「当前操作」一个选择器：默认格式化，压缩 / 校验 / jq / 结构导出
				// 全部收进下拉，不再在首屏铺一排同权重按钮。选中即执行。
				items := make([]ant.SelectItem[string], 0, len(jsonAllOps))
				for _, op := range jsonAllOps {
					items = append(items, ant.SelectItem[string]{Label: tr(jsonOpLabelKey(op)), Value: op})
				}
				sel := ant.SelectOf(a.jsonOp, items, ant.Size(ant.Small), ant.AriaLabel(tr("common.op_aria")),
					ant.OnChange(func() { a.runJSON(a.jsonOp.Peek()) }))
				if a.isMobile() {
					sel.Style(s.Width(s.Fill))
				} else {
					sel.Style(s.Width(t.Space(46)))
				}
			}, func() {
				a.smallText(tr("common.fill_sample"), func() {
					a.jsonIn.Set(sampleJSON)
					a.runJSON("format")
				})
				a.smallText(tr("common.clear"), a.clearJSON)
				ant.Button(tr("common.run"), ant.Size(ant.Small), ant.Primary(), ant.OnClick(func() { a.runJSON(a.jsonCurrentOp()) }))
			})

			// jq 是低频操作：只有当前操作选中 jq 时才出现输入框，不再常驻首屏。
			mgo.Dynamic(func() {
				if a.jsonOp.Get() != "jq" {
					return
				}
				ant.TextInput(a.jsonJQ, ant.Size(ant.Small), ant.Placeholder(tr("json.jq_placeholder")),
					ant.AriaLabel(tr("json.jq_aria")), ant.OnChange(a.scheduleJSON)).
					Style(s.Width(s.Fill))
			})

			// 格式化选项按操作生效：不读取这些选项的操作（校验 / jq / 结构导出）不展示它们；
			// 默认格式化的缩进、排序、非 ASCII 转义统一收在一层「高级选项」里。
			mgo.Dynamic(func() {
				op := a.jsonOp.Get()
				if !jsonOpUsesOptions(op) {
					return
				}
				summary := jsonOptionsSummary(tr, op, a.jsonIndent.Peek(), a.jsonSort.Peek(), a.jsonEscapeASCII.Peek())
				a.advancedDisclosure("json", tr("common.advanced"), summary, func() {
					mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Align(s.Center), s.Wrap(true)).Children(func() {
						if jsonOpUsesIndent(op) {
							ant.Segmented(a.jsonIndent, []string{tr("json.seg2"), tr("json.seg4"), tr("json.segtab")},
								ant.Size(ant.Small), ant.AriaLabel(tr("json.indent_aria")), ant.OnChange(a.scheduleJSON))
						}
						if jsonOpUsesSort(op) {
							ant.Checkbox(a.jsonSort, tr("json.sort"), ant.Size(ant.Small), ant.OnChange(a.scheduleJSON))
						}
						if jsonOpUsesEscape(op) {
							ant.Checkbox(a.jsonEscapeASCII, tr("json.escape_ascii"), ant.Size(ant.Small), ant.OnChange(a.scheduleJSON))
						}
					})
				})
			})
			mgo.Dynamic(func() {
				if a.jsonAutoPaused.Get() {
					liveAlert(tr("json.live_paused_title"), ant.AlertType(ant.StatusWarning), ant.AlertDescription(tr("json.live_paused_desc", jsonAutoMaxBytes/1024)))
				}
			})
			a.errorAlert(a.jsonErr)
			a.jsonErrorContext(tr)
		}, func() {
			a.paneTitle(tr("workbench.input"))
		}, func() {
			a.resultTabBar("json", tabLabels)
			// 结果 tab 有输出时，右栏头显示「结果 · <操作>」（流式操作附一句说明）与动作。
			mgo.Dynamic(func() {
				if a.tabState("json").Get() != 0 {
					return
				}
				_ = a.jsonOp.Get()
				out := a.jsonOut.Get()
				if strings.TrimSpace(out) == "" {
					return
				}
				op := a.jsonOp.Get()
				note := ""
				switch op {
				case "stream_format", "stream_minify", "ndjson":
					note = tr("json.stream_note")
				}
				a.resultHeader(tr("common.result_op", tr(jsonOpLabelKey(op))), note, func() {
					a.linkButton(tr("common.copy_result"), func() { a.copyText(a.jsonOut.Peek()) })
					if op == "format" || op == "minify" || op == "stream_format" || op == "stream_minify" {
						a.linkButton(tr("json.use_result"), a.applyJSONResult)
					}
				})
			})
			// 对比 / Schema tab 的示例按钮放在右栏头（与结果标题 / 动作同一行），下面只留 B
			// 输入面板，B 框顶边才能和左侧 A 编辑器对齐。
			mgo.Dynamic(func() {
				if a.tabState("json").Get() != 1 {
					return
				}
				mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Wrap(true), s.Align(s.Center)).Children(func() {
					a.linkButton(tr("json.schema_sample"), func() { a.jsonInB.Set(sampleSchema) })
					a.linkButton(tr("common.fill_sample"), func() {
						a.jsonIn.Set(sampleJSON)
						a.jsonInB.Set(`{"id":1024,"name":"tol-next","tags":["json","toolbox","cli"],"user":{"email":"dev@example.com","role":"maintainer"},"scores":[90,85]}`)
						a.runJSON("struct_diff")
					})
				})
			})
		}, func() {
			a.editorInput(a.jsonIn, tr("json.placeholder"), tr("json.aria"), a.scheduleJSON)
		}, func() {
			a.resultTabBody("json", tabLabels,
				func() {
					mgo.Dynamic(func() {
						out := a.jsonOut.Get()
						// 操作信号一并读取：切换操作但输出恰好相同时，结果仍随操作刷新。
						_ = a.jsonOp.Get()
						if strings.TrimSpace(out) == "" {
							// 有错误或已暂停时上方已有提示，不再叠一块「在左侧粘贴」的空状态。
							if a.jsonErr.Get() == "" && !a.jsonAutoPaused.Get() {
								a.emptyHint(tr("json.empty_hint"))
							}
							return
						}
						a.jsonCodeViewer("json_out", a.clip(out))
					})
				},
				func() {
					a.editorInput(a.jsonInB, tr("json.b_placeholder"), tr("json.b_aria"), a.scheduleJSON)
				},
			)
		})
	})
}

// jsonAllOps 是操作选择器的全部选项（也是结果标题与命令面板的文案来源）。
var jsonAllOps = []string{
	"format", "minify", "validate", "jq", "go", "ts",
	"stream_format", "stream_minify", "ndjson", "struct_diff", "schema",
}

// jsonOpLabelKey 返回操作在界面上的文案 key（下拉项 / 结果标题共用）。
func jsonOpLabelKey(op string) string {
	switch op {
	case "go":
		return "json.go_struct"
	case "ts":
		return "json.ts_interface"
	case "jq":
		return "json.jq_op"
	case "schema":
		return "json.schema_check"
	case "":
		return "json.format"
	default:
		return "json." + op // format / minify / validate / stream_format / stream_minify / ndjson / struct_diff
	}
}

// jsonCurrentOp 返回当前操作（默认格式化）；自动执行与显式运行都跟随它。
func (a *App) jsonCurrentOp() string { return a.jsonOp.Peek() }

// jsonOpUsesIndent / jsonOpUsesSort / jsonOpUsesEscape 判断某个操作是否读取对应选项，
// 让「高级选项」只露真正会改变当前结果的控件。
func jsonOpUsesIndent(op string) bool {
	return op == "format" || op == "stream_format" || op == "ndjson"
}

func jsonOpUsesSort(op string) bool {
	return op == "format" || op == "stream_format"
}

func jsonOpUsesEscape(op string) bool {
	return op == "format" || op == "minify" || op == "stream_format" || op == "stream_minify"
}

func jsonOpUsesOptions(op string) bool {
	return jsonOpUsesIndent(op) || jsonOpUsesSort(op) || jsonOpUsesEscape(op)
}

func jsonIndentLabelKey(idx int) string {
	switch idx {
	case 1:
		return "json.seg4"
	case 2:
		return "json.segtab"
	default:
		return "json.seg2"
	}
}

// jsonOptionsSummary 把折叠状态下实际生效的值写在入口上；没有适用选项时返回空串。
func jsonOptionsSummary(tr func(string, ...any) string, op string, indent int, sort, escape bool) string {
	parts := make([]string, 0, 3)
	if jsonOpUsesIndent(op) {
		parts = append(parts, tr("json.indent_summary", tr(jsonIndentLabelKey(indent))))
	}
	if jsonOpUsesSort(op) {
		key := "json.sort_off"
		if sort {
			key = "json.sort"
		}
		parts = append(parts, tr(key))
	}
	if jsonOpUsesEscape(op) {
		key := "json.escape_off"
		if escape {
			key = "json.escape_ascii"
		}
		parts = append(parts, tr(key))
	}
	return strings.Join(parts, " · ")
}

func (a *App) jsonIndentStr() string {
	switch a.jsonIndent.Peek() {
	case 1:
		return "    "
	case 2:
		return "\t"
	default:
		return "  "
	}
}

// scheduleJSON 在输入、B 面板或格式化选项变化后延迟自动执行当前操作。
// jq 输入走 scheduleJSONJQ，直接切到 jq，不会因为上一项操作是「格式化」而忽略。
func (a *App) scheduleJSON() { a.scheduleJSONWith("") }

func (a *App) scheduleJSONJQ() { a.scheduleJSONWith("jq") }

func (a *App) scheduleJSONWith(forceOp string) {
	a.jsonAutoGen++
	gen := a.jsonAutoGen
	src := a.jsonIn.Peek()
	if strings.TrimSpace(src) == "" {
		a.clearJSONResult()
		return
	}
	op := forceOp
	if op == "" {
		op = a.jsonOp.Peek()
		if op == "" {
			op = "format"
		}
	} else {
		a.jsonOp.Set(op)
	}
	size := len(src)
	if op == "struct_diff" || op == "schema" {
		size += len(a.jsonInB.Peek())
	}
	if size > jsonAutoMaxBytes {
		a.clearJSONResult()
		a.jsonAutoPaused.Set(true)
		return
	}
	a.jsonAutoPaused.Set(false)
	a.deferAuto(jsonAutoDelay, gen, &a.jsonAutoGen, func() {
		oldSuppress := a.suppressHis
		a.suppressHis = true
		a.runJSONNow(op)
		a.suppressHis = oldSuppress
	})
}

// clearJSONResult 清空派生结果与错误，但保留输入 / 选项，供输入变空或超限时使用。
func (a *App) clearJSONResult() {
	a.jsonOut.Set("")
	a.jsonErr.Set("")
	a.jsonErrCtx.Set(nil)
	a.jsonAutoPaused.Set(false)
}

// clearJSON 清空主输入与所有结果并取消尚未触发的自动执行；
// 与既有行为一致，保留缩进 / 排序 / 转义选项和 jq 表达式；当前操作回到默认的「格式化」。
func (a *App) clearJSON() {
	a.jsonAutoGen++
	a.jsonIn.Set("")
	a.jsonOp.Set("format")
	a.jsonAutoPaused.Set(false)
	a.clearJSONResult()
}

// applyJSONResult 把格式化 / 压缩结果回填为输入，便于直接继续编辑；
// 结果已经是当前输入的规范形式，因此不触发新的计算。
func (a *App) applyJSONResult() {
	out := a.jsonOut.Peek()
	if strings.TrimSpace(out) == "" {
		return
	}
	a.jsonAutoGen++
	a.jsonIn.Set(out)
	a.jsonErr.Set("")
	a.jsonErrCtx.Set(nil)
	a.jsonAutoPaused.Set(false)
}

// jsonErrorContext 在错误提示下方展示出错行与 ^ 指示位置。
func (a *App) jsonErrorContext(tr func(string, ...any) string) {
	mgo.Dynamic(func() {
		ctx := a.jsonErrCtx.Get()
		if ctx == nil || ctx.Snippet == "" {
			return
		}
		hintParagraph(tr("json.err_context_at", ctx.Line, ctx.Col), ant.TextSecondary())
		a.codeBlock(ctx.Snippet)
	})
}

// setJSONErrorContext 为 *jsonx.SyntaxError 生成错误上下文。对比 / Schema 同时
// 使用 B 面板时，优先给真正语法有误的那个输入定位，避免把 B 的错误指到 A。
func (a *App) setJSONErrorContext(op, srcA, srcB string, err error) {
	var se *jsonx.SyntaxError
	if !errors.As(err, &se) {
		return
	}
	source := srcA
	if op == "struct_diff" || op == "schema" {
		if jsonx.Validate(srcA) == nil {
			source = srcB
		}
	}
	snippet := jsonErrorExcerpt(source, se.Line, se.Col)
	if snippet == "" {
		return
	}
	a.jsonErrCtx.Set(&jsonErrorContext{Line: se.Line, Col: se.Col, Snippet: snippet})
}

// jsonErrorExcerpt 截取出错行及 ^ 指示行。长行以出错列为中心保留约 140 个
// 显示列；制表符展开为 4 个空格，中文等宽字符按 2 列计入对齐。
func jsonErrorExcerpt(src string, line, col int) string {
	if line < 1 {
		return ""
	}
	lines := strings.Split(strings.ReplaceAll(src, "\r\n", "\n"), "\n")
	if line > len(lines) {
		return ""
	}
	r := []rune(strings.TrimSuffix(lines[line-1], "\r"))
	if col < 1 {
		col = 1
	}
	if col > len(r)+1 {
		col = len(r) + 1
	}
	expanded, pos := jsonExpandTabs(r, col-1)
	start := pos - jsonErrContextSpan/2
	if start < 0 {
		start = 0
	}
	end := start + jsonErrContextSpan
	if end > len(expanded) {
		end = len(expanded)
		start = end - jsonErrContextSpan
		if start < 0 {
			start = 0
		}
	}
	prefix, suffix := "", ""
	if start > 0 {
		prefix = "…"
	}
	if end < len(expanded) {
		suffix = "…"
	}
	shown := make([]rune, 0, end-start+2)
	shown = append(shown, []rune(prefix)...)
	shown = append(shown, expanded[start:end]...)
	shown = append(shown, []rune(suffix)...)
	caret := jsonDisplayWidth([]rune(prefix)) + jsonDisplayWidth(expanded[start:pos])
	return string(shown) + "\n" + strings.Repeat(" ", caret) + "^"
}

// jsonExpandTabs 把制表符展开为 4 个空格，并返回给定字符下标对应的展开后下标。
func jsonExpandTabs(r []rune, pos int) ([]rune, int) {
	if pos < 0 {
		pos = 0
	}
	if pos > len(r) {
		pos = len(r)
	}
	out := make([]rune, 0, len(r)+8)
	expandedPos := -1
	for i, x := range r {
		if i == pos {
			expandedPos = len(out)
		}
		if x == '\t' {
			out = append(out, ' ', ' ', ' ', ' ')
		} else {
			out = append(out, x)
		}
	}
	if expandedPos < 0 {
		expandedPos = len(out)
	}
	return out, expandedPos
}

// jsonDisplayWidth 返回文本在等宽终端 / 代码块中的显示列数（中日韩文字与
// 常见 emoji 占 2 列）。仅用于把 ^ 放到正确列，不参与任何解析逻辑。
func jsonDisplayWidth(r []rune) int {
	width := 0
	for _, ch := range r {
		switch {
		case ch == '\t':
			width += 4
		case ch < 32 || (ch >= 0x7f && ch < 0xa0):
			width++
		case unicode.In(ch, unicode.Han, unicode.Hangul, unicode.Hiragana, unicode.Katakana):
			width += 2
		case ch >= 0x1F300 && ch <= 0x1FAFF:
			width += 2
		case ch >= 0x1100 && (ch <= 0x115F ||
			ch == 0x2329 || ch == 0x232A ||
			(ch >= 0x2E80 && ch <= 0xA4CF && ch != 0x303F) ||
			(ch >= 0xAC00 && ch <= 0xD7A3) ||
			(ch >= 0xF900 && ch <= 0xFAFF) ||
			(ch >= 0xFE10 && ch <= 0xFE19) ||
			(ch >= 0xFE30 && ch <= 0xFE6F) ||
			(ch >= 0xFF00 && ch <= 0xFF60) ||
			(ch >= 0xFFE0 && ch <= 0xFFE6)):
			width += 2
		default:
			width++
		}
	}
	return width
}

func (a *App) runJSON(op string) {
	a.jsonAutoGen++
	a.jsonOp.Set(op)
	if strings.TrimSpace(a.jsonIn.Peek()) == "" {
		a.clearJSONResult()
		return
	}
	a.runJSONNow(op)
}

func (a *App) runJSONNow(op string) {
	src := a.jsonIn.Peek()
	srcB := a.jsonInB.Peek()
	a.jsonOp.Set(op)
	a.jsonErr.Set("")
	a.jsonErrCtx.Set(nil)
	a.jsonAutoPaused.Set(false)
	fail := func(err error) {
		a.jsonErr.Set(a.errText(err))
		a.jsonOut.Set("")
		a.setJSONErrorContext(op, src, srcB, err)
	}
	opt := jsonx.Options{Indent: a.jsonIndentStr(), SortKeys: a.jsonSort.Peek(), EscapeNonASCII: a.jsonEscapeASCII.Peek()}
	switch op {
	case "format":
		out, err := jsonx.Format(src, opt)
		if err != nil {
			fail(err)
			return
		}
		a.jsonOut.Set(out)
	case "minify":
		out, err := jsonx.Format(src, jsonx.Options{EscapeNonASCII: a.jsonEscapeASCII.Peek()})
		if err != nil {
			fail(err)
			return
		}
		a.jsonOut.Set(out)
	case "validate":
		if err := jsonx.Validate(src); err != nil {
			fail(err)
			return
		}
		a.jsonOut.Set(a.t("json.validate_ok"))
	case "jq":
		out, err := jsonx.Query(src, a.jsonJQ.Peek())
		if err != nil {
			fail(err)
			return
		}
		if out == "" {
			out = a.t("json.jq_empty")
		}
		a.jsonOut.Set(out)
	case "go":
		out, err := jsonx.ToGoStruct(src, "Root")
		if err != nil {
			fail(err)
			return
		}
		a.jsonOut.Set(out)
	case "stream_format":
		out, err := jsonx.FormatStream(src, opt)
		if err != nil {
			fail(err)
			return
		}
		a.jsonOut.Set(out)
	case "stream_minify":
		out, err := jsonx.FormatStream(src, jsonx.Options{EscapeNonASCII: a.jsonEscapeASCII.Peek()})
		if err != nil {
			fail(err)
			return
		}
		a.jsonOut.Set(out)
	case "struct_diff":
		if strings.TrimSpace(srcB) == "" {
			fail(i18n.E("json.b_empty"))
			return
		}
		changes, err := jsonx.StructDiff(src, srcB)
		if err != nil {
			fail(err)
			return
		}
		if len(changes) == 0 {
			a.jsonOut.Set(a.t("json.diff_same"))
			break
		}
		lang := a.lang.Peek()
		var b strings.Builder
		fmt.Fprintf(&b, "%s\n", i18n.T(lang, "json.diff_head", len(changes)))
		for _, c := range changes {
			switch c.Kind {
			case "added":
				b.WriteString(i18n.T(lang, "json.diff_added", c.Path, c.New) + "\n")
			case "removed":
				b.WriteString(i18n.T(lang, "json.diff_removed", c.Path, c.Old) + "\n")
			default:
				b.WriteString(i18n.T(lang, "json.diff_changed", c.Path, c.Old, c.New) + "\n")
			}
		}
		a.jsonOut.Set(strings.TrimRight(b.String(), "\n"))
	case "schema":
		if strings.TrimSpace(srcB) == "" {
			fail(i18n.E("json.b_empty"))
			return
		}
		issues, err := jsonx.ValidateSchema(src, srcB)
		if err != nil {
			fail(err)
			return
		}
		if len(issues) == 0 {
			a.jsonOut.Set(a.t("json.schema_ok"))
			break
		}
		lang := a.lang.Peek()
		var b strings.Builder
		fmt.Fprintf(&b, "%s\n", i18n.T(lang, "json.schema_issues", len(issues)))
		for _, is := range issues {
			b.WriteString(is.Localize(lang) + "\n")
		}
		a.jsonOut.Set(strings.TrimRight(b.String(), "\n"))
	case "ndjson":
		out, err := jsonx.FormatNDJSON(src, jsonx.Options{Indent: a.jsonIndentStr()})
		if err != nil {
			fail(err)
			return
		}
		a.jsonOut.Set(out)
	case "ts":
		out, err := jsonx.ToTSInterface(src, "Root")
		if err != nil {
			fail(err)
			return
		}
		a.jsonOut.Set(out)
	}
	a.pushHistory("json", src)
}
