package i18n

// catalog_fix_tools_a 收录工具层（jsonx / regexx / convertx / escape / hashx / diffx）
// 本轮审查修复新增的文案：JSON 意外结束、jq 资源上限、Schema 递归/步骤预算、
// 数组 additionalItems、CSV 重复表头、XML 无根元素、.env 嵌套对象与空 Hex/Base32。
var extraFixToolsAZh = map[string]string{
	"err.json.unexpected_eof":    "JSON 意外结束（内容不完整）",
	"err.jsonx.jq_timeout":       "jq 执行超时（可能是无限循环或死循环表达式），已中止",
	"err.jsonx.jq_items":         "jq 结果条数超出上限（最多 %d 条），已中止",
	"err.jsonx.jq_bytes":         "jq 输出过大（上限 %.1f MB），已中止",
	"err.schema.ref_cycle":       "JSON Schema 的 $ref 形成循环（%s），已中止校验",
	"err.schema.too_complex":     "JSON Schema 校验步骤超出上限（%d 步），已中止",
	"schema.additional_items":    "%s：不允许的额外数组元素 %s",
	"err.convert.csv_dup_header": "CSV 表头重复：%q",
	"err.convert.xml_no_root":    "XML 缺少根元素",
	"err.convert.env_nested_key": "环境变量 %q 的值不能是嵌套对象",
	"err.escape.hex_empty":       "十六进制输入为空",
	"err.escape.b32_empty":       "Base32 输入为空",
}

var extraFixToolsAEn = map[string]string{
	"err.json.unexpected_eof":    "Unexpected end of JSON input",
	"err.jsonx.jq_timeout":       "jq execution timed out (possible infinite loop); aborted",
	"err.jsonx.jq_items":         "jq result count exceeds the limit (max %d); aborted",
	"err.jsonx.jq_bytes":         "jq output is too large (limit %.1f MB); aborted",
	"err.schema.ref_cycle":       "JSON Schema $ref cycle detected (%s); validation aborted",
	"err.schema.too_complex":     "JSON Schema validation exceeded the step limit (%d steps); aborted",
	"schema.additional_items":    "%s: additional array item not allowed: %s",
	"err.convert.csv_dup_header": "Duplicate CSV header: %q",
	"err.convert.xml_no_root":    "XML has no root element",
	"err.convert.env_nested_key": "Environment variable %q cannot hold a nested object",
	"err.escape.hex_empty":       "Hex input is empty",
	"err.escape.b32_empty":       "Base32 input is empty",
}

func init() {
	for k, v := range extraFixToolsAZh {
		zhHans[k] = v
	}
	for k, v := range extraFixToolsAEn {
		english[k] = v
	}
}
