package i18n

// catalog_v43 收录格式转换 / 文本处理「分段 + 更多」模式行的无障碍标签。
var extraV43Zh = map[string]string{
	"convert.mode_aria": "转换方向",
	"text.mode_aria":    "文本操作",
}

var extraV43En = map[string]string{
	"convert.mode_aria": "Conversion direction",
	"text.mode_aria":    "Text operation",
}

func init() {
	for k, v := range extraV43Zh {
		zhHans[k] = v
	}
	for k, v := range extraV43En {
		english[k] = v
	}
}
