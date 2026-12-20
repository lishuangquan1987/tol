package i18n

// catalog_v22 收录单位换算自动重算、暂停提示、逐项复制与说明文案。
var extraV22Zh = map[string]string{
	"unit.desc":              "常用单位实时换算：长度、重量、温度、数据存储、时间、面积。输入数值后自动给出同类别全部单位结果，逐项可复制；全部本地计算。",
	"unit.live_hint":         "修改数值、类别或输入单位后 160 ms 自动换算（不写历史）；输入超过 %d KiB 时暂停自动换算，点「换算」仍可立即运行。",
	"unit.live_paused_title": "已暂停自动换算",
	"unit.live_paused_desc":  "当前输入超过 %d KiB，为保持界面流畅未自动换算；点「换算」仍可立即处理。",
	"unit.copy_all":          "复制全部文本",
	"unit.copy_field_aria":   "复制%s",
}

var extraV22En = map[string]string{
	"unit.desc":              "Convert everyday units as you type: length, weight, temperature, data size, time and area. Each value automatically lists every unit in its category, with per-row copy; everything runs locally.",
	"unit.live_hint":         "Changing the value, category or input unit converts automatically after 160 ms (no history entry). Automatic runs pause above %d KiB; Convert still runs immediately.",
	"unit.live_paused_title": "Automatic conversion paused",
	"unit.live_paused_desc":  "The input exceeds %d KiB. Automatic conversion is paused to keep the UI responsive; click Convert to run now.",
	"unit.copy_all":          "Copy all text",
	"unit.copy_field_aria":   "Copy %s",
}

func init() {
	for k, v := range extraV22Zh {
		zhHans[k] = v
	}
	for k, v := range extraV22En {
		english[k] = v
	}
}
