package i18n

// catalog_fix_platform 收录全量审查修复（platform / CLI 组）新增的文案：
// CLI 输入与在线响应体积上限、diff 资源上限告警。
var extraFixPlatformZh = map[string]string{
	"cli.input_too_large":              "输入超过 %d MiB 上限，请缩小输入或拆分文件后再试",
	"cli.diff_limited":                 "文本差异超过对比资源上限，以上输出仅为保底结果（其余部分按整段删除 + 新增显示）",
	"err.hashx.crack_online_too_large": "在线反查响应超过 %d KiB 上限，已中止本次查询",
}

var extraFixPlatformEn = map[string]string{
	"cli.input_too_large":              "Input exceeds the %d MiB limit; narrow the input or split the file and try again",
	"cli.diff_limited":                 "The diff exceeded the comparison resource limit; the output above is a fallback result (the remainder is shown as whole-block deletions and additions)",
	"err.hashx.crack_online_too_large": "Online lookup response exceeds the %d KiB limit; the request was aborted",
}

func init() {
	for k, v := range extraFixPlatformZh {
		zhHans[k] = v
	}
	for k, v := range extraFixPlatformEn {
		english[k] = v
	}
}
