package i18n

// catalog_v09 收录正则工作台实时高亮、逐条浏览与捕获组表格的文案。
var extraV09Zh = map[string]string{
	"regex.flag_ignore_case":     "忽略大小写 (i)",
	"regex.flag_multiline":       "多行锚点 (m)",
	"regex.flag_dotall":          "点号匹配换行 (s)",
	"regex.live_hint":            "改表达式 / 文本 / 选项即自动匹配，Ctrl/Cmd+Enter 可立即重算。",
	"regex.empty_hint":           "输入表达式与测试文本后，这里会实时高亮每一处匹配，并可逐条查看捕获组。",
	"regex.presets_hint":         "点击预设会同时填入示例文本并立即匹配。",
	"regex.replace_result_title": "替换结果",
	"regex.replace_empty":        "替换结果为空。",
	"regex.preview_limited":      "匹配较多，仅前 %d / %d 处可用高亮与表格浏览；全部结果仍可复制（单次上限 %d 条）。",
	"regex.preview_too_large":    "输入超过 %d KiB，已省略整段高亮以防卡顿；仍可逐条查看匹配信息与捕获组。",
	"regex.zero_width_hint":      "∅ 表示零宽匹配（不消耗字符）。",
	"regex.selected_summary":     "当前第 %d / %d 处匹配 · 第 %d 行，第 %d 列",
	"regex.prev":                 "上一处",
	"regex.next":                 "下一处",
	"regex.copy_match":           "复制当前匹配",
	"regex.copy_groups":          "复制捕获组",
	"regex.copy_all_matches":     "复制全部匹配",
	"regex.groups_title":         "捕获组（当前匹配）",
	"regex.col_group":            "分组",
	"regex.col_value":            "内容",
	"regex.col_position":         "位置",
	"regex.line_col_short":       "%d 行 %d 列",
	"regex.no_position":          "—",
	"regex.value_clipped_hint":   "超过 %d 个字符的内容仅截断显示；点「复制捕获组」可复制完整值。",
}

var extraV09En = map[string]string{
	"regex.flag_ignore_case":     "Ignore case (i)",
	"regex.flag_multiline":       "Multiline anchors (m)",
	"regex.flag_dotall":          "Dot matches newline (s)",
	"regex.live_hint":            "Pattern, text and option changes run automatically; Ctrl/Cmd+Enter runs now.",
	"regex.empty_hint":           "Enter a pattern and test text. Matches will be highlighted here in real time, and you can inspect capture groups match by match.",
	"regex.presets_hint":         "Choosing a preset also fills matching sample text and runs it immediately.",
	"regex.replace_result_title": "Replacement result",
	"regex.replace_empty":        "The replacement is empty.",
	"regex.preview_limited":      "Too many matches: only the first %d of %d are browsable in the highlight and table; all results can still be copied (limit %d per run).",
	"regex.preview_too_large":    "Input exceeds %d KiB, so the full-text highlight is omitted to keep the UI responsive; match details and capture groups are still available.",
	"regex.zero_width_hint":      "∅ marks a zero-width match (it consumes no characters).",
	"regex.selected_summary":     "Match %d of %d · line %d, column %d",
	"regex.prev":                 "Previous",
	"regex.next":                 "Next",
	"regex.copy_match":           "Copy current match",
	"regex.copy_groups":          "Copy capture groups",
	"regex.copy_all_matches":     "Copy all matches",
	"regex.groups_title":         "Capture groups (current match)",
	"regex.col_group":            "Group",
	"regex.col_value":            "Value",
	"regex.col_position":         "Position",
	"regex.line_col_short":       "L%d:C%d",
	"regex.no_position":          "—",
	"regex.value_clipped_hint":   "Values longer than %d characters are displayed truncated; use Copy capture groups for the full value.",
}

func init() {
	for k, v := range extraV09Zh {
		zhHans[k] = v
	}
	for k, v := range extraV09En {
		english[k] = v
	}
}
