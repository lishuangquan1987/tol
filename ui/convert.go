package ui

import (
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	mgo "github.com/egoist/mygo/ui"
	"github.com/lishuangquan1987/mygo-antdesign/v2/ant"

	"github.com/lishuangquan1987/tol/internal/i18n"
	"github.com/lishuangquan1987/tol/internal/tools/convertx"
	"github.com/lishuangquan1987/tol/internal/tools/jsonx"
)

const (
	convertAutoDelay    = 220 * time.Millisecond
	convertAutoMaxBytes = 256 << 10
)

func (a *App) convertPage() {
	t := mgoUntrackTheme()
	lang := a.lang.Peek()
	tr := func(key string, args ...any) string { return i18n.T(lang, key, args...) }
	col := a.fillPageColumn(t)
	col.Children(func() {
		a.fillHeader(t, tr("convert.title"), tr("convert.desc"))

		// 统一骨架：方向选择 / 示例 / 清空 / 运行 / 暂停与错误提示在上方整行工具区；
		// 下方左输入框、右结果框顶底对齐。SQL 方言说明只在导出 SQL 时显示在右栏标题旁。
		a.workbench(t, func() {
			// 方向行：3 个常用方向分段 + 「更多」下拉（其余 11 个方向），「运行」靠右；
			// 当前段即当前方向，与输入后自动转换的方向一致。手机端四段放不下，用全量下拉。
			modePicker := func() {
				if a.isMobile() {
					ant.SelectOf(a.convOpAll, convertSelectItems(tr, convertAllOps), ant.AriaLabel(tr("convert.mode_aria")), ant.OnChange(func() { a.runConvert(a.convOpAll.Peek()) })).
						Style(s.Width(s.Fill))
					return
				}
				ant.Segmented(a.convMode, []string{tr(convertOpLabelKey(convertPrimary[0])), tr(convertOpLabelKey(convertPrimary[1])), tr(convertOpLabelKey(convertPrimary[2])), tr("common.more")},
					ant.Size(ant.Small), ant.AriaLabel(tr("convert.mode_aria")), ant.OnChange(func() {
						// 「更多」只展开低频方向，不执行其当前项。
						if a.convMode.Peek() != convModeMore {
							a.runConvert(a.convCurrentOp())
						}
					}))
				mgo.Dynamic(func() {
					if a.convMode.Get() != convModeMore {
						return
					}
					ant.SelectOf(a.convMore, convertSelectItems(tr, convertMoreOps), ant.Size(ant.Small), ant.AriaLabel(tr("common.more_aria")), ant.OnChange(func() { a.runConvert(a.convMore.Peek()) }))
				})
			}
			a.fillToolbar(modePicker, func() {
				a.smallText(tr("common.fill_sample"), func() {
					a.convAutoGen++
					a.convIn.Set(tr("convert.sample"))
					a.runConvert("to_yaml")
				})
				a.smallText(tr("common.clear"), a.clearConvert)
				ant.Button(tr("common.run"), ant.Size(ant.Small), ant.Primary(), ant.OnClick(func() { a.runConvert(a.convCurrentOp()) }))
			})
			mgo.Dynamic(func() {
				if a.convAutoPaused.Get() {
					liveAlert(tr("convert.live_paused_title"), ant.AlertType(ant.StatusWarning), ant.AlertDescription(tr("convert.live_paused_desc", convertAutoMaxBytes/1024)))
				}
			})
			a.errorAlert(a.convErr)
		}, func() {
			a.paneTitle(tr("workbench.input"))
		}, func() {
			// 右栏头：结果为空时只显示「结果」栏名；有结果后换成「结果 · <方向>」与复制 /
			// 用作输入，与左栏「输入」同处一行，下面两个框的顶边对齐。
			mgo.Dynamic(func() {
				out := a.convOut.Get()
				_ = a.convMode.Get()
				_ = a.convMore.Get()
				if strings.TrimSpace(out) == "" {
					ant.Paragraph(tr("common.result"), ant.TextStrong())
					return
				}
				title := tr("convert.result_title")
				note := ""
				if a.lastConvOp != "" {
					title = tr("common.result_op", tr(convertOpLabelKey(a.lastConvOp)))
					if a.lastConvOp == "to_sql" {
						note = tr("convert.sql_dialect_hint")
					}
				}
				a.resultHeader(title, note, func() {
					a.linkButton(tr("common.copy_result"), func() { a.copyText(a.convOut.Peek()) })
					ant.Button(tr("convert.apply_input"), ant.ButtonText(), ant.OnClick(a.applyConvertResult))
				})
			})
		}, func() {
			a.editorInput(a.convIn, tr("convert.placeholder"), tr("convert.aria"), a.scheduleConvert)
		}, func() {
			mgo.Dynamic(func() {
				out := a.convOut.Get()
				if strings.TrimSpace(out) == "" {
					if strings.TrimSpace(a.convIn.Get()) == "" && a.convErr.Get() == "" {
						a.emptyHint(tr("convert.empty_hint"))
					}
					return
				}
				a.codeViewer("convert_out", a.clip(out))
			})
		})
	})
}

// convModeMore 是方向分段「更多」段的下标：0 JSON→YAML / 1 YAML→JSON / 2 CSV→JSON / 3 更多。
const convModeMore = 3

// convertPrimary 是分段里的 3 个常用方向；convertMoreOps 收进「更多」下拉；
// convertAllOps 是手机端全量下拉的顺序。
var (
	convertPrimary = []string{"to_yaml", "from_yaml", "from_csv"}
	convertMoreOps = []string{"to_toml", "to_csv", "to_xml", "from_xml", "to_ini", "from_ini", "to_env", "from_env", "to_sql", "to_query", "from_query"}
	convertAllOps  = append(append([]string{}, convertPrimary...), convertMoreOps...)
)

// convertOpLabelKey 返回方向的文案 key（SQL 的 key 带 _mysql 后缀，其余与 op 同名）。
func convertOpLabelKey(op string) string {
	if op == "to_sql" {
		return "convert.to_sql_mysql"
	}
	return "convert." + op
}

func convertSelectItems(tr func(string, ...any) string, ops []string) []ant.SelectItem[string] {
	items := make([]ant.SelectItem[string], 0, len(ops))
	for _, op := range ops {
		items = append(items, ant.SelectItem[string]{Label: tr(convertOpLabelKey(op)), Value: op})
	}
	return items
}

// convCurrentOp 返回当前布局下方向选择器指向的操作。
func (a *App) convCurrentOp() string {
	if a.isMobile() {
		return a.convOpAll.Peek()
	}
	switch a.convMode.Peek() {
	case 1, 2:
		return convertPrimary[a.convMode.Peek()]
	case convModeMore:
		return a.convMore.Peek()
	default:
		return convertPrimary[0]
	}
}

// syncConvMode 让方向选择器反映刚执行的方向（显式运行 / 自动转换 / 首页带入）。
func (a *App) syncConvMode(op string) {
	for i, p := range convertPrimary {
		if p == op {
			a.convMode.Set(i)
			a.convOpAll.Set(op)
			return
		}
	}
	for _, m := range convertMoreOps {
		if m == op {
			a.convMore.Set(op)
			a.convMode.Set(convModeMore)
			a.convOpAll.Set(op)
			return
		}
	}
}

// convertDefaultOp 只为严格合法的 JSON 自动选择 JSON→YAML；其它输入（含 JSONC
// 注释 / 尾逗号，转换器本身不接受）需用户先点一个方向，避免自动默认导致无谓报错。
func convertDefaultOp(src string) string {
	if jsonx.ValidateStream(strings.TrimSpace(src)) == nil {
		return "to_yaml"
	}
	return ""
}

// scheduleConvert 在输入变化后按上次方向自动转换（无上次方向且是合法 JSON 时默认
// JSON→YAML）。自动执行不写历史；>256 KiB 清空结果并暂停，显式按钮仍可运行。
func (a *App) scheduleConvert() {
	a.convAutoGen++
	seq := a.convAutoGen
	if len(a.convIn.Peek()) > convertAutoMaxBytes {
		a.convOut.Set("")
		a.convErr.Set("")
		a.convAutoPaused.Set(true)
		return
	}
	a.convAutoPaused.Set(false)
	a.deferAuto(convertAutoDelay, seq, &a.convAutoGen, func() {
		src := a.convIn.Peek()
		if strings.TrimSpace(src) == "" {
			a.convOut.Set("")
			a.convErr.Set("")
			return
		}
		op := ""
		if a.convOpChosen && a.lastConvOp != "" {
			op = a.lastConvOp
		} else {
			op = convertDefaultOp(src)
		}
		if op == "" {
			// 之前仅由自动猜测得到的 JSON→YAML 不能锁死方向：输入变成非 JSON 后
			// 清掉旧结果与方向，保持安静，等待用户明确选择。
			a.convOut.Set("")
			a.convErr.Set("")
			a.lastConvOp = ""
			a.convOp.Set("")
			return
		}
		oldSuppress := a.suppressHis
		a.suppressHis = true
		a.runConvertNow(op)
		a.suppressHis = oldSuppress
	})
}

// runConvert 是显式入口：取消尚未触发的自动转换并立即执行。
func (a *App) runConvert(op string) {
	a.convAutoGen++
	a.convOpChosen = true
	a.runConvertNow(op)
}

func (a *App) runConvertNow(op string) {
	a.convAutoPaused.Set(false)
	a.lastConvOp = op
	a.convOp.Set(op)
	a.syncConvMode(op)
	a.convErr.Set("")
	src := a.convIn.Peek()
	if strings.TrimSpace(src) == "" {
		a.convOut.Set("")
		return
	}
	var out string
	var err error
	switch op {
	case "to_yaml":
		out, err = convertx.JSONToYAML(src)
	case "from_yaml":
		out, err = convertx.YAMLToJSON(src)
	case "to_csv":
		out, err = convertx.JSONToCSV(src)
	case "from_csv":
		out, err = convertx.CSVToJSON(src)
	case "to_sql":
		out, err = convertx.JSONToSQL(src)
	case "to_xml":
		out, err = convertx.JSONToXML(src)
	case "from_xml":
		out, err = convertx.XMLToJSON(src)
	case "to_ini":
		out, err = convertx.JSONToINI(src)
	case "from_ini":
		out, err = convertx.INIToJSON(src)
	case "to_env":
		out, err = convertx.JSONToENV(src)
	case "from_env":
		out, err = convertx.ENVToJSON(src)
	case "to_toml":
		out, err = convertx.JSONToTOML(src)
	case "to_query":
		out, err = convertx.JSONToQuery(src)
	case "from_query":
		out, err = convertx.QueryToJSON(src)
	}
	if err != nil {
		a.convErr.Set(a.errText(err))
		a.convOut.Set("")
		return
	}
	a.convOut.Set(out)
	a.pushHistory("convert", src)
}

// clearConvert 取消自动转换、清空输入 / 结果 / 错误并复位当前方向。
func (a *App) clearConvert() {
	a.convAutoGen++
	a.convIn.Set("")
	a.convOut.Set("")
	a.convErr.Set("")
	a.lastConvOp = ""
	a.convOp.Set("")
	a.convOpChosen = false
	a.convAutoPaused.Set(false)
	a.syncConvMode(convertPrimary[0])
}

// applyConvertResult 把当前结果回填为下一次转换的输入，清空上一次方向，便于接续
// 处理（例如 JSON→YAML 后再选 YAML→JSON 校验）。不写历史。
func (a *App) applyConvertResult() {
	out := a.convOut.Peek()
	if out == "" {
		return
	}
	a.convAutoGen++
	a.convIn.Set(out)
	a.convOut.Set("")
	a.convErr.Set("")
	a.lastConvOp = ""
	a.convOp.Set("")
	a.convOpChosen = false
	a.convAutoPaused.Set(false)
	a.syncConvMode(convertPrimary[0])
}

// openWithConvert 接收首页 / 外部文本：清空旧方向与结果，合法 JSON 立即按默认
// JSON→YAML 出结果；其它内容等用户选择方向。
func (a *App) openWithConvert(text string) {
	a.convAutoGen++
	a.convIn.Set(text)
	a.convOut.Set("")
	a.convErr.Set("")
	a.lastConvOp = ""
	a.convOp.Set("")
	a.convOpChosen = false
	a.convAutoPaused.Set(false)
	a.syncConvMode(convertPrimary[0])
	if convertDefaultOp(text) != "" {
		// 首页 / 历史带入的默认方向仍是自动猜测，不算用户明确选择。
		oldSuppress := a.suppressHis
		a.suppressHis = true
		a.runConvertNow("to_yaml")
		a.suppressHis = oldSuppress
	}
}
