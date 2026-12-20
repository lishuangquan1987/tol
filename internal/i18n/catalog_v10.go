package i18n

// catalog_v10 收录 JSON 工作台实时执行、错误上下文与结果回填的文案。
var extraV10Zh = map[string]string{
	"json.live_hint":         "修改内容、选项或 jq 表达式后自动刷新当前结果；超过 %d KiB 时暂停自动执行，请点按钮继续。",
	"json.live_paused_title": "已暂停自动更新",
	"json.live_paused_desc":  "当前输入超过 %d KiB，为保持界面流畅未自动处理；点击上方操作按钮可运行。",
	"json.use_result":        "应用到输入",
	"json.err_context_at":    "出错位置：第 %d 行，第 %d 列（下方 ^ 指向出错字符）",
}

var extraV10En = map[string]string{
	"json.live_hint":         "Changes to the document, options or jq expression refresh the current result automatically. Automatic runs pause above %d KiB; click an action button to continue.",
	"json.live_paused_title": "Auto-update paused",
	"json.live_paused_desc":  "The input exceeds %d KiB. Automatic processing is paused to keep the UI responsive; click an action button above to run it.",
	"json.use_result":        "Apply to input",
	"json.err_context_at":    "Error at line %d, column %d (^ points at the offending character below)",
}

func init() {
	for k, v := range extraV10Zh {
		zhHans[k] = v
	}
	for k, v := range extraV10En {
		english[k] = v
	}
}
