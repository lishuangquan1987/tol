package i18n

// catalog_v15 收录 URL / CIDR 自动解析、逐字段复制与暂停提示的文案。
var extraV15Zh = map[string]string{
	"net.live_hint":          "修改 URL 或 CIDR 后自动解析（180 ms 防抖）；输入超过 %d KiB 时暂停自动解析，点解析按钮仍可立即运行。",
	"net.pause_title":        "已暂停自动解析",
	"net.pause_desc":         "当前输入超过 %d KiB，为保持界面流畅未自动解析；点击解析按钮仍可立即处理。",
	"net.copy_all":           "复制全部文本",
	"net.copy_field_aria":    "复制%s",
	"net.query_decoded_hint": "参数值已自动解码：%XX 还原为字符，+ 视为空格。",
	"net.empty_value":        "（空值）",
}

var extraV15En = map[string]string{
	"net.live_hint":          "URLs and CIDRs parse automatically 180 ms after input changes. Automatic parsing pauses above %d KiB; the parse button still runs immediately.",
	"net.pause_title":        "Automatic parsing paused",
	"net.pause_desc":         "The input exceeds %d KiB. Automatic parsing is paused to keep the UI responsive; click Parse to run now.",
	"net.copy_all":           "Copy all text",
	"net.copy_field_aria":    "Copy %s",
	"net.query_decoded_hint": "Parameter values are decoded: %XX is restored and + is shown as a space.",
	"net.empty_value":        "(empty value)",
}

func init() {
	for k, v := range extraV15Zh {
		zhHans[k] = v
	}
	for k, v := range extraV15En {
		english[k] = v
	}
}
