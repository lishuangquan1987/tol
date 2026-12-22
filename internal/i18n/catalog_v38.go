package i18n

// catalog_v38 收录 Round 10「做减法」的文案：模式选择器 / 运行 / 更多、结果标题、
// 侧栏可折叠分组与顶栏收藏当前工具。
var extraV38Zh = map[string]string{
	"common.run":                "运行",
	"common.more":               "更多…",
	"common.more_aria":          "更多操作",
	"common.op_aria":            "操作",
	"common.result_op":          "结果 · %s",
	"common.nav_group_expand":   "展开 %s",
	"common.nav_group_collapse": "收起 %s",
	"json.jq_op":                "jq 查询",
}

var extraV38En = map[string]string{
	"common.run":                "Run",
	"common.more":               "More…",
	"common.more_aria":          "More operations",
	"common.op_aria":            "Operation",
	"common.result_op":          "Result · %s",
	"common.nav_group_expand":   "Expand %s",
	"common.nav_group_collapse": "Collapse %s",
	"json.jq_op":                "jq query",
}

func init() {
	for k, v := range extraV38Zh {
		zhHans[k] = v
	}
	for k, v := range extraV38En {
		english[k] = v
	}
}
