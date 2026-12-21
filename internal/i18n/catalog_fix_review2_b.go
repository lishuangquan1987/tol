package i18n

// catalog_fix_review2_b 收录工具层 B 第二轮复审修复新增的文案：
// Recipe 跨步骤累计输出预算、ComposeToRun 多网络与长语法字段校验。
var extraFixReview2BZh = map[string]string{
	"err.recipe.output_budget":   "流水线累计输出超过上限（%d MiB）",
	"err.compose.networks_multi": "服务 %q 连接了多个网络（%s）；docker run 一次只能指定一个 --network",
	"err.compose.field":          "服务 %q 的 %s 配置无效或暂不支持：%v",
}

var extraFixReview2BEn = map[string]string{
	"err.recipe.output_budget":   "Cumulative pipeline output exceeds the %d MiB limit",
	"err.compose.networks_multi": "Service %q joins multiple networks (%s); docker run accepts only one --network",
	"err.compose.field":          "Service %q has an invalid or unsupported %s configuration: %v",
}

func init() {
	for k, v := range extraFixReview2BZh {
		zhHans[k] = v
	}
	for k, v := range extraFixReview2BEn {
		english[k] = v
	}
}
