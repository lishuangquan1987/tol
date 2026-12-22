package i18n

// catalog_v47 收录文本对比「两侧一致」的摘要文案。
var extraV47Zh = map[string]string{
	"diff.identical": "两侧文本完全一致，没有差异。",
}

var extraV47En = map[string]string{
	"diff.identical": "The two sides are identical — no differences.",
}

func init() {
	for k, v := range extraV47Zh {
		zhHans[k] = v
	}
	for k, v := range extraV47En {
		english[k] = v
	}
}
