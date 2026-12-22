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

type convertAction struct {
	LabelKey string
	Op       string
}

type convertGroup struct {
	TitleKey string
	Ops      []convertAction
}

// convertGroups 按方向把 14 个转换按钮分为两排，降低「点错方向」的概率。
var convertGroups = []convertGroup{
	{
		TitleKey: "convert.group_to_other",
		Ops: []convertAction{
			{"convert.to_yaml", "to_yaml"},
			{"convert.to_csv", "to_csv"},
			{"convert.to_xml", "to_xml"},
			{"convert.to_ini", "to_ini"},
			{"convert.to_env", "to_env"},
			{"convert.to_toml", "to_toml"},
			{"convert.to_sql_mysql", "to_sql"},
			{"convert.to_query", "to_query"},
		},
	},
	{
		TitleKey: "convert.group_from_other",
		Ops: []convertAction{
			{"convert.from_yaml", "from_yaml"},
			{"convert.from_csv", "from_csv"},
			{"convert.from_xml", "from_xml"},
			{"convert.from_ini", "from_ini"},
			{"convert.from_env", "from_env"},
			{"convert.from_query", "from_query"},
		},
	},
}

func (a *App) convertPage() {
	c := mgo.Current()
	t := mgo.Untrack(c.Theme)
	lang := a.lang.Peek()
	tr := func(key string, args ...any) string { return i18n.T(lang, key, args...) }
	col := a.pageColumn(t)
	col.Children(func() {
		ant.Title(tr("convert.title"), ant.H3)
		ant.Paragraph(tr("convert.desc"))
		ant.Paragraph(tr("convert.sql_dialect_hint"), ant.TextSecondary())

		// 宽窗左输入 + 方向、右结果；窄窗 / 手机上下堆叠。
		a.toolPanes(t, func() {
			textArea(a.convIn,
				9,
				ant.Placeholder(tr("convert.placeholder")),
				ant.AriaLabel(tr("convert.aria")),
				ant.OnChange(a.scheduleConvert))

			for _, group := range convertGroups {
				group := group
				mgo.Dynamic(func() {
					active := a.convOp.Get()
					ant.Paragraph(tr(group.TitleKey), ant.TextStrong())
					mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Wrap(true), s.Align(s.Center)).Children(func() {
						for _, act := range group.Ops {
							act := act
							primary := active == act.Op || (active == "" && act.Op == "to_yaml")
							if primary {
								ant.Button(tr(act.LabelKey), ant.Primary(), ant.OnClick(func() { a.runConvert(act.Op) }))
							} else {
								ant.Button(tr(act.LabelKey), ant.OnClick(func() { a.runConvert(act.Op) }))
							}
						}
					})
				})
			}

			mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Wrap(true), s.Align(s.Center)).Children(func() {
				ant.Button(tr("common.fill_sample"), ant.ButtonText(), ant.OnClick(func() {
					a.convAutoGen++
					a.convIn.Set(tr("convert.sample"))
					a.runConvert("to_yaml")
				}))
				ant.Button(tr("common.clear"), ant.ButtonText(), ant.OnClick(a.clearConvert))
			})
		}, func() {
			mgo.Dynamic(func() {
				if a.convAutoPaused.Get() {
					ant.Alert(tr("convert.live_paused_title"), ant.AlertType(ant.StatusWarning), ant.AlertDescription(tr("convert.live_paused_desc", convertAutoMaxBytes/1024)))
				}
			})
			a.errorAlert(a.convErr)
			a.convertResultCard(t, tr)
		})
	})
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
	if convertDefaultOp(text) != "" {
		// 首页 / 历史带入的默认方向仍是自动猜测，不算用户明确选择。
		oldSuppress := a.suppressHis
		a.suppressHis = true
		a.runConvertNow("to_yaml")
		a.suppressHis = oldSuppress
	}
}

// convertResultCard 是结果卡：在原有复制之外提供「应用到输入」，结果区上移到
// 方向按钮之前，移动端不必先滚过两排按钮才能看到输出。
func (a *App) convertResultCard(t *mgo.Theme, tr func(string, ...any) string) {
	mgo.Dynamic(func() {
		out := a.convOut.Get()
		if strings.TrimSpace(out) == "" {
			return
		}
		a.section(tr("convert.result_title"), func() {
			a.codeBlock(a.clip(out))
			mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Wrap(true), s.Align(s.Center)).Children(func() {
				ant.Button(tr("common.copy_result"), ant.ButtonText(), ant.OnClick(func() { a.copyText(a.convOut.Peek()) }))
				ant.Button(tr("convert.apply_input"), ant.ButtonText(), ant.OnClick(a.applyConvertResult))
			})
		})
	})
}
