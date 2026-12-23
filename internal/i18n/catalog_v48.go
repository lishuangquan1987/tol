package i18n

// catalog_v48 收录工作台铺满布局的新文案。
var extraV48Zh = map[string]string{
	"common.result":           "结果",
	"json.empty_hint":         "在左侧粘贴 JSON，结果会自动显示在这里。",
	"text.empty_hint":         "在左侧输入文本并选择一个操作，结果会显示在这里。",
	"text.stats_empty":        "输入文本后这里显示字符 / 行数 / 单词等统计。",
	"regex.code_empty":        "点击上方按钮生成对应语言的代码。",
	"escape.empty_hint":       "在左侧粘贴文本并选择一个操作，结果会自动显示在这里。",
	"diff.empty_hint":         "在上方两侧粘贴或输入文本，对比结果会自动显示在这里。",
	"diff.visual_ignore_note": "勾选「忽略空白 / 大小写」后使用逐行着色表（左右对齐视图不支持忽略选项）。",
	"diff.visual_omitted":     "输入较大，已省略左右对齐视图；下面是可复制的词级标记文本。",
}

var extraV48En = map[string]string{
	"common.result":           "Result",
	"json.empty_hint":         "Paste JSON on the left; the result shows up here automatically.",
	"text.empty_hint":         "Type text on the left and pick an operation; the result shows here.",
	"text.stats_empty":        "Type text to see character, line and word counts here.",
	"regex.code_empty":        "Click a button above to generate code for that language.",
	"escape.empty_hint":       "Paste text on the left and pick an operation; the result shows up here automatically.",
	"diff.empty_hint":         "Paste or type text on both sides above; the comparison shows up here automatically.",
	"diff.visual_ignore_note": "With “ignore whitespace / case” on, the line-by-line table is used (the side-by-side view does not support ignore options).",
	"diff.visual_omitted":     "The input is large, so the side-by-side view is omitted; the marked word-level text below can be copied.",
}

func init() {
	for k, v := range extraV48Zh {
		zhHans[k] = v
	}
	for k, v := range extraV48En {
		english[k] = v
	}
}
