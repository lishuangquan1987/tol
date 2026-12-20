package i18n

// catalog_v34 收录首页防抖分析 / 暂停、历史搜索 / 单条删除 / 清空确认与时间文案。
var extraV34Zh = map[string]string{
	"home.analyze":               "识别当前输入",
	"home.live_hint":             "输入变化后 180 ms 自动识别并生成多视角（自动不写历史）；超过 256 KiB 时清空过期识别并暂停自动分析，可点「识别当前输入」立即分析一次。文本超过 20,000 字符时只保留统计与提示，编码类重视图请到对应工具页处理。",
	"home.live_paused_title":     "已暂停自动识别",
	"home.live_paused_desc":      "当前输入超过 256 KiB，已清空过期识别结果并暂停自动分析；点「识别当前输入」可立即分析一次，或改用对应工具页。",
	"home.history_search":        "搜索历史（工具名 / 内容）",
	"home.history_search_aria":   "搜索处理历史",
	"home.history_count":         "共 %d 条记录",
	"home.history_filter_count":  "共 %d 条 · 匹配 %d 条",
	"home.history_no_match":      "没有匹配「%s」的记录",
	"home.history_clear_filter":  "清空筛选",
	"home.history_delete":        "删除",
	"home.history_delete_aria":   "删除记录：%s",
	"home.history_clear_confirm": "确认清空全部 %d 条历史？此操作不可撤销。",
	"home.history_confirm_clear": "确认清空",
	"home.history_cancel":        "取消",
	"home.history_at":            "记录于 %s",
}

var extraV34En = map[string]string{
	"home.analyze":               "Analyze current input",
	"home.live_hint":             "180 ms after the input changes, TOL detects it and builds multiple views (automatic runs are not saved to history). Above 256 KiB, stale detection is cleared and automatic analysis pauses; click Analyze current input to run once. Above 20,000 characters only stats and a note are kept — use the dedicated tool page for heavy encoded views.",
	"home.live_paused_title":     "Automatic analysis paused",
	"home.live_paused_desc":      "The input exceeds 256 KiB, so stale detection was cleared and automatic analysis is paused; click Analyze current input to run once, or use the dedicated tool page.",
	"home.history_search":        "Search history (tool / content)",
	"home.history_search_aria":   "Search activity history",
	"home.history_count":         "%d items",
	"home.history_filter_count":  "%d items · %d matched",
	"home.history_no_match":      "No items match \"%s\"",
	"home.history_clear_filter":  "Clear filter",
	"home.history_delete":        "Delete",
	"home.history_delete_aria":   "Delete item: %s",
	"home.history_clear_confirm": "Clear all %d history items? This cannot be undone.",
	"home.history_confirm_clear": "Clear all",
	"home.history_cancel":        "Cancel",
	"home.history_at":            "Recorded %s",
}

func init() {
	for k, v := range extraV34Zh {
		zhHans[k] = v
	}
	for k, v := range extraV34En {
		english[k] = v
	}
}
