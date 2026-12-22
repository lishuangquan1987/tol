package i18n

// catalog_v39 收录做减法第二轮的文案：结果区「展开全部 / 收起」、可滚动结果区域标签、
// 设置页「外观」密度卡片与版本号。
var extraV39Zh = map[string]string{
	"common.expand_all":        "展开全部",
	"common.collapse":          "收起",
	"common.result_region":     "结果（可滚动）",
	"settings.appearance_card": "外观",
	"settings.density_label":   "界面密度",
	"settings.version":         "TOL 版本 %s",
}

var extraV39En = map[string]string{
	"common.expand_all":        "Expand all",
	"common.collapse":          "Collapse",
	"common.result_region":     "Result (scrollable)",
	"settings.appearance_card": "Appearance",
	"settings.density_label":   "Density",
	"settings.version":         "TOL version %s",
}

func init() {
	for k, v := range extraV39Zh {
		zhHans[k] = v
	}
	for k, v := range extraV39En {
		english[k] = v
	}
}
