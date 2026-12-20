package i18n

// catalog_v11 收录时间转换实时刷新与逐格式复制的文案。
var extraV11Zh = map[string]string{
	"time.live_hint":          "修改输入或选择时区后自动换算（200 ms 防抖）；超过 %d KiB 暂停自动换算，点上方按钮可立即重算。",
	"time.live_paused_title":  "已暂停自动换算",
	"time.live_paused_desc":   "当前输入超过 %d KiB，为保持界面流畅未自动处理；点击「转换全部」或「多时区转换」可立即运行。",
	"time.quick_title":        "逐格式一键复制",
	"time.quick_hint":         "第一行有效时间：%s（%s）；每一项均可单独复制。",
	"time.quick_seconds":      "Unix 秒",
	"time.quick_milliseconds": "Unix 毫秒",
	"time.quick_microseconds": "Unix 微秒",
	"time.quick_nanoseconds":  "Unix 纳秒",
	"time.quick_utc":          "UTC 时间",
	"time.quick_local":        "本地时间",
	"time.quick_iso":          "ISO 8601（UTC）",
	"time.quick_copy_aria":    "复制%s",
}

var extraV11En = map[string]string{
	"time.live_hint":          "Input or time-zone changes refresh automatically (200 ms debounce). Automatic runs pause above %d KiB; click a button above to run immediately.",
	"time.live_paused_title":  "Auto-conversion paused",
	"time.live_paused_desc":   "The input exceeds %d KiB. Automatic processing is paused to keep the UI responsive; click Convert all or Convert zones to run now.",
	"time.quick_title":        "Copy each format",
	"time.quick_hint":         "First valid time: %s (%s). Copy any format in one click.",
	"time.quick_seconds":      "Unix seconds",
	"time.quick_milliseconds": "Unix milliseconds",
	"time.quick_microseconds": "Unix microseconds",
	"time.quick_nanoseconds":  "Unix nanoseconds",
	"time.quick_utc":          "UTC time",
	"time.quick_local":        "Local time",
	"time.quick_iso":          "ISO 8601 (UTC)",
	"time.quick_copy_aria":    "Copy %s",
}

func init() {
	for k, v := range extraV11Zh {
		zhHans[k] = v
	}
	for k, v := range extraV11En {
		english[k] = v
	}
}
