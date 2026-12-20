package i18n

// catalog_v13 收录转义与编解码页的自动重跑、智能识别建议与暂停提示文案。
var extraV13Zh = map[string]string{
	"escape.live_hint":         "修改输入或切换选项后自动重跑上次操作（180 ms 防抖），智能识别建议同步更新；输入超过 %d KiB 时暂停自动重算，点上方操作按钮仍可立即运行。",
	"escape.live_paused_title": "已暂停自动重算",
	"escape.live_paused_desc":  "当前输入超过 %d KiB，为保持界面流畅未自动重算；点击任意操作按钮仍可立即处理。",
	"escape.smart_title":       "智能识别",
	"escape.smart_hint":        "根据输入形态推测可能的解码结果：点「采用」在结果区查看完整内容，或直接复制。这里只是建议，不会改动你的输入。",
	"escape.smart_adopt":       "采用",
	"escape.smart_adopt_aria":  "采用%s",
	"escape.smart_copy_aria":   "复制%s的结果",
	"escape.smart_empty":       "（空结果）",
}

var extraV13En = map[string]string{
	"escape.live_hint":         "Input or option changes rerun the last operation automatically (180 ms debounce), and smart suggestions update too. Automatic reruns pause above %d KiB; operation buttons still run immediately.",
	"escape.live_paused_title": "Automatic rerun paused",
	"escape.live_paused_desc":  "The input exceeds %d KiB. Automatic reruns are paused to keep the UI responsive; any operation button still processes it immediately.",
	"escape.smart_title":       "Smart detection",
	"escape.smart_hint":        "Possible decodings inferred from this input. Choose Use to see the full result below, or copy it directly. These are suggestions only and never modify your input.",
	"escape.smart_adopt":       "Use",
	"escape.smart_adopt_aria":  "Use %s",
	"escape.smart_copy_aria":   "Copy %s result",
	"escape.smart_empty":       "(empty result)",
}

func init() {
	for k, v := range extraV13Zh {
		zhHans[k] = v
	}
	for k, v := range extraV13En {
		english[k] = v
	}
}
