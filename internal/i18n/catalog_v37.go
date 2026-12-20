package i18n

// catalog_v37 收录全量审查修复的文案：GitHub 满页后空页提示。
var extraV37Zh = map[string]string{
	"gh.page_empty": "已到最后一页：本页没有更多仓库",
}

var extraV37En = map[string]string{
	"gh.page_empty": "End of results — no more repositories on this page",
}

func init() {
	for k, v := range extraV37Zh {
		zhHans[k] = v
	}
	for k, v := range extraV37En {
		english[k] = v
	}
}
