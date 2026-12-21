package i18n

// catalog_fix_review6 收录 Round 6 全量复审的修复文案。
var extraFixReview6Zh = map[string]string{
	"cli.bad_bool":               "参数 --%s 需要布尔值 true/false，当前为 %q",
	"home.drop_not_text":         "拖入的文件既不是支持的图片，也不是有效的 UTF-8 文本",
	"home.drop_failed":           "文件拖入失败",
	"err.schema.too_deep":        "JSON Schema 嵌套超过 %d 层上限，已中止校验",
	"err.regex.output_too_large": "替换结果超过 %d MiB 上限，已中止",
	"err.regex.replace_matches":  "替换匹配数量超过 %d 上限，已中止",
	"err.jwt.ttl_invalid":        "有效期 TTL 必须是非负整数（秒），当前为 %q",
	"err.unit.out_of_range":      "换算结果超出可表示范围",
	"err.jsonx.jq_encode":        "jq 结果无法编码为 JSON：%v",
}

var extraFixReview6En = map[string]string{
	"cli.bad_bool":               "Option --%s expects true or false, got %q",
	"home.drop_not_text":         "The dropped file is neither a supported image nor valid UTF-8 text",
	"home.drop_failed":           "File drop failed",
	"err.schema.too_deep":        "JSON Schema nesting exceeds the %d-level limit; validation aborted",
	"err.regex.output_too_large": "Replacement output exceeds the %d MiB limit; aborted",
	"err.regex.replace_matches":  "Replacement match count exceeds the %d limit; aborted",
	"err.jwt.ttl_invalid":        "TTL must be a non-negative integer number of seconds; got %q",
	"err.unit.out_of_range":      "The converted value is out of the representable range",
	"err.jsonx.jq_encode":        "The jq result cannot be encoded as JSON: %v",
}

func init() {
	for k, v := range extraFixReview6Zh {
		zhHans[k] = v
	}
	for k, v := range extraFixReview6En {
		english[k] = v
	}
}
