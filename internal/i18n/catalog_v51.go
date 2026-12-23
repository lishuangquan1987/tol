package i18n

// catalog_v51 收录开机启动登记写入后的校验失败文案（2026-12-23）。
var extraV51Zh = map[string]string{
	"err.platform.autostart_unverified": "开机启动登记写入后校验失败：系统里的启动项与预期不一致。",
}

var extraV51En = map[string]string{
	"err.platform.autostart_unverified": "The autostart entry could not be verified after writing: it is missing or differs from what was expected.",
}

func init() {
	for k, v := range extraV51Zh {
		zhHans[k] = v
	}
	for k, v := range extraV51En {
		english[k] = v
	}
}
