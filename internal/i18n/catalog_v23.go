package i18n

// catalog_v23 收录进制转换结构化结果、任意输入进制、自动重算与复制文案。
var extraV23Zh = map[string]string{
	"base.desc":              "2–36 任意进制大整数精确互转：自动识别 0x / 0b / 0o 前缀与十进制，也可手动指定 2–36 任意输入进制；负数、空格与下划线分隔均可，输入后自动给出五种常用进制结果，逐项可复制。",
	"base.convert":           "转换",
	"base.live_hint":         "数字或输入进制变化后 140 ms 自动换算（不写历史）；输入超过 %d KiB 时暂停自动换算，点「转换」仍可立即运行。",
	"base.live_paused_title": "已暂停自动换算",
	"base.live_paused_desc":  "当前输入超过 %d KiB，为保持界面流畅未自动换算；点「转换」仍可立即处理。",
	"base.copy_all":          "复制全部文本",
	"base.copy_field_aria":   "复制%s",
}

var extraV23En = map[string]string{
	"base.desc":              "Exact big-integer conversion between any bases 2–36: auto-detects 0x / 0b / 0o prefixes and decimal, or pick any input base from 2–36 manually. Negatives, spaces and underscores are accepted; five common bases are produced automatically with per-row copy.",
	"base.convert":           "Convert",
	"base.live_hint":         "Number or input-base changes convert automatically after 140 ms (no history entry). Automatic runs pause above %d KiB; Convert still runs immediately.",
	"base.live_paused_title": "Automatic conversion paused",
	"base.live_paused_desc":  "The input exceeds %d KiB. Automatic conversion is paused to keep the UI responsive; click Convert to run now.",
	"base.copy_all":          "Copy all text",
	"base.copy_field_aria":   "Copy %s",
}

func init() {
	for k, v := range extraV23Zh {
		zhHans[k] = v
	}
	for k, v := range extraV23En {
		english[k] = v
	}
}
