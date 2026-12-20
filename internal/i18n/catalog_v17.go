package i18n

// catalog_v17 收录文本处理自动重算、暂停提示与统计卡片标签文案。
var extraV17Zh = map[string]string{
	"text.live_hint":         "修改文本、查找词、替换词或忽略大小写选项后，自动按上次操作重算（180 ms 防抖）；输入超过 %d KiB 时暂停自动重算，点操作按钮仍可立即运行。",
	"text.live_paused_title": "已暂停自动重算",
	"text.live_paused_desc":  "当前输入超过 %d KiB，为保持界面流畅未自动重算；点击操作或替换按钮仍可立即处理。",
	"text.stat_chars":        "字符",
	"text.stat_no_space":     "不含空白",
	"text.stat_bytes":        "字节",
	"text.stat_lines":        "行",
	"text.stat_nonempty":     "非空行",
	"text.stat_words":        "单词",
	"text.stat_cjk":          "汉字",
	"text.stat_reading":      "预计阅读",
	"text.stat_read_unit":    "秒",
}

var extraV17En = map[string]string{
	"text.live_hint":         "Changing the text, find term, replacement or ignore-case option reruns the last operation automatically (180 ms debounce). Automatic reruns pause above %d KiB; operation buttons still run immediately.",
	"text.live_paused_title": "Automatic re-run paused",
	"text.live_paused_desc":  "The input exceeds %d KiB. Automatic re-runs are paused to keep the UI responsive; operation or replace buttons still run now.",
	"text.stat_chars":        "Characters",
	"text.stat_no_space":     "No spaces",
	"text.stat_bytes":        "Bytes",
	"text.stat_lines":        "Lines",
	"text.stat_nonempty":     "Non-empty lines",
	"text.stat_words":        "Words",
	"text.stat_cjk":          "CJK characters",
	"text.stat_reading":      "Reading time",
	"text.stat_read_unit":    "s",
}

func init() {
	for k, v := range extraV17Zh {
		zhHans[k] = v
	}
	for k, v := range extraV17En {
		english[k] = v
	}
}
