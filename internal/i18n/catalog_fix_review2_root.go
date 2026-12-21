package i18n

// catalog_fix_review2_root 收录 Round 2 复审后 root 补充修复的文案。
var extraFixReview2RootZh = map[string]string{
	"cli.diff_no_result": "文本差异超过对比资源上限（行数 / 内存预算），未生成差异结果；请缩小输入后重试",
}

var extraFixReview2RootEn = map[string]string{
	"cli.diff_no_result": "The diff exceeded the comparison resource limit (line / memory budget); no diff result was generated. Reduce the input and try again.",
}

func init() {
	for k, v := range extraFixReview2RootZh {
		zhHans[k] = v
	}
	for k, v := range extraFixReview2RootEn {
		english[k] = v
	}
}
