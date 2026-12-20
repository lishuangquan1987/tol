package i18n

// catalog_v21 收录命名风格一次输出全部六种、自动重算与复制文案。
var extraV21Zh = map[string]string{
	"naming.desc":              "识别输入里的单词，一次同时给出 snake_case、camelCase、PascalCase、kebab-case、CONSTANT_CASE、dot.case 六种命名风格，逐项可复制。",
	"naming.live_hint":         "输入变化后 160 ms 自动生成六种命名风格（不写历史）；输入超过 %d KiB 时暂停自动转换，点「转换」仍可立即运行。",
	"naming.live_paused_title": "已暂停自动转换",
	"naming.live_paused_desc":  "当前输入超过 %d KiB，为保持界面流畅未自动转换；点「转换」仍可立即处理。",
	"naming.copy_all":          "复制全部文本",
	"naming.copy_field_aria":   "复制%s",
}

var extraV21En = map[string]string{
	"naming.desc":              "Split the input into words and list six naming styles at once — snake_case, camelCase, PascalCase, kebab-case, CONSTANT_CASE and dot.case — each ready to copy.",
	"naming.live_hint":         "Input changes generate all six naming styles automatically after 160 ms (no history entry). Automatic runs pause above %d KiB; Convert still runs immediately.",
	"naming.live_paused_title": "Automatic conversion paused",
	"naming.live_paused_desc":  "The input exceeds %d KiB. Automatic conversion is paused to keep the UI responsive; click Convert to run now.",
	"naming.copy_all":          "Copy all text",
	"naming.copy_field_aria":   "Copy %s",
}

func init() {
	for k, v := range extraV21Zh {
		zhHans[k] = v
	}
	for k, v := range extraV21En {
		english[k] = v
	}
}
