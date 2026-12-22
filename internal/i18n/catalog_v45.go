package i18n

// catalog_v45 收录格式转换页 JSON 语法错误的行列定位文案。
var extraV45Zh = map[string]string{
	"err.convert.json_pos": "JSON 解析失败：第 %d 行第 %d 列，%v",
}

var extraV45En = map[string]string{
	"err.convert.json_pos": "Invalid JSON at line %d, column %d: %v",
}

func init() {
	for k, v := range extraV45Zh {
		zhHans[k] = v
	}
	for k, v := range extraV45En {
		english[k] = v
	}
}
