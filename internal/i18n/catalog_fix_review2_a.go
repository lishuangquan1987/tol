package i18n

// catalog_fix_review2_a 收录工具层 A 第二轮 / 第三轮 / 第四轮复审修复新增的文案：
// Schema 大指数上限、query 数组下标 / 混用错误、MD5 模式长度上限、
// JSONC 未闭合块注释与 INI 键冲突；第三轮补齐 query 下标原始文本与数组槽位总预算；
// 第四轮增加 query 嵌套深度 / 格式化输出字节上限。
var extraFixReview2AZh = map[string]string{
	"err.schema.number_too_large": "Schema 校验中的数字过于复杂（文本长度或指数绝对值超过 %d），已中止",
	"err.convert.query_index":     "query 数组下标 %s 超出上限（最多 %d）",
	"err.convert.query_slots":     "query 数组槽位总数超出上限（最多 %d 个），已中止",
	"err.convert.query_too_large": "query 结果过大：嵌套深度超过 %d 层或格式化输出超过 %.1f MB，已中止",
	"err.convert.query_mixed":     "同一节点不能混用对象键、数组下标与标量值（%s）",
	"err.hashx.crack_max_len":     "反查模式 %q 最多支持 %d 位（请求 %d 位超出上限）",
	"err.json.unclosed_comment":   "块注释未闭合（缺少 */）",
	"err.convert.ini_conflict":    "INI 键冲突：%q 既是标量值又被用作 section",
}

var extraFixReview2AEn = map[string]string{
	"err.schema.number_too_large": "A number in JSON Schema validation is too complex (text length or absolute exponent exceeds %d); aborted",
	"err.convert.query_index":     "Query array index %s exceeds the limit (max %d)",
	"err.convert.query_slots":     "Total query array slots exceed the limit (max %d); aborted",
	"err.convert.query_too_large": "Query result is too large: nesting depth exceeds %d or formatted output exceeds %.1f MB; aborted",
	"err.convert.query_mixed":     "A node cannot mix object keys, array indexes, and scalar values (%s)",
	"err.hashx.crack_max_len":     "Crack mode %q supports at most %d characters (requested %d exceeds the limit)",
	"err.json.unclosed_comment":   "Unterminated block comment (missing */)",
	"err.convert.ini_conflict":    "INI key conflict: %q is both a scalar value and a section",
}

func init() {
	for k, v := range extraFixReview2AZh {
		zhHans[k] = v
	}
	for k, v := range extraFixReview2AEn {
		english[k] = v
	}
}
