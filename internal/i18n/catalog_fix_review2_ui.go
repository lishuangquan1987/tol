package i18n

// catalog_fix_review2_ui 收录 Round 2 独立复审 UI 修复新增的文案：
// GitHub API 总响应上限、diff 无保底结果的过大提示、转换页 SQL 方言标注与提示。
var extraFixReview2UIZh = map[string]string{
	"err.ghx.api_too_large":    "GitHub API 响应过大（超过 %d MiB 上限）",
	"diff.guard_no_result":     "输入过大，未生成差异预览与差异结果；请缩小输入范围后重试。",
	"convert.to_sql_mysql":     "JSON → SQL（MySQL）",
	"convert.sql_dialect_hint": "SQL 导出使用 MySQL 方言（字符串按 MySQL 规则用反斜杠转义）；SQLite / PostgreSQL 等方言请按需调整。",
}

var extraFixReview2UIEn = map[string]string{
	"err.ghx.api_too_large":    "GitHub API response is too large (exceeds the %d MiB limit)",
	"diff.guard_no_result":     "Input is too large: no diff preview or diff result was generated. Reduce the input and try again.",
	"convert.to_sql_mysql":     "JSON → SQL (MySQL)",
	"convert.sql_dialect_hint": "SQL export uses the MySQL dialect (strings are backslash-escaped per MySQL rules); adjust as needed for SQLite / PostgreSQL.",
}

func init() {
	for k, v := range extraFixReview2UIZh {
		zhHans[k] = v
	}
	for k, v := range extraFixReview2UIEn {
		english[k] = v
	}
}
