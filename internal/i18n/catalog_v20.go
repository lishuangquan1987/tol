package i18n

// catalog_v20 收录证书自动解析、暂停提示与结构化结果复制文案。
var extraV20Zh = map[string]string{
	"cert.live_hint":         "粘贴或修改 PEM 证书 / 证书链后 200 ms 自动解析（不写历史）；输入超过 %d KiB 时暂停自动解析，点「解析证书」仍可立即运行。",
	"cert.live_paused_title": "已暂停自动解析",
	"cert.live_paused_desc":  "当前输入超过 %d KiB，为保持界面流畅未自动解析；点「解析证书」仍可立即处理。",
	"cert.copy_all":          "复制全部文本",
	"cert.copy_field_aria":   "复制%s",
}

var extraV20En = map[string]string{
	"cert.live_hint":         "Pasted or edited PEM certificates and chains parse automatically after 200 ms (no history entry). Automatic parsing pauses above %d KiB; Parse certificate still runs immediately.",
	"cert.live_paused_title": "Automatic parsing paused",
	"cert.live_paused_desc":  "The input exceeds %d KiB. Automatic parsing is paused to keep the UI responsive; click Parse certificate to run now.",
	"cert.copy_all":          "Copy all text",
	"cert.copy_field_aria":   "Copy %s",
}

func init() {
	for k, v := range extraV20Zh {
		zhHans[k] = v
	}
	for k, v := range extraV20En {
		english[k] = v
	}
}
