package i18n

// catalog_v16 收录格式转换自动重算、方向分组、暂停与回填输入文案。
var extraV16Zh = map[string]string{
	"convert.live_paused_title": "已暂停自动转换",
	"convert.live_paused_desc":  "当前输入超过 %d KiB，为保持界面流畅未自动转换；点击方向按钮仍可立即处理。",
	"convert.group_to_other":    "JSON → 其它格式",
	"convert.group_from_other":  "其它格式 → JSON",
	"convert.apply_input":       "应用到输入",
}

var extraV16En = map[string]string{
	"convert.live_paused_title": "Automatic conversion paused",
	"convert.live_paused_desc":  "The input exceeds %d KiB. Automatic conversion is paused to keep the UI responsive; click a direction button to run now.",
	"convert.group_to_other":    "JSON → other formats",
	"convert.group_from_other":  "Other formats → JSON",
	"convert.apply_input":       "Use as input",
}

func init() {
	for k, v := range extraV16Zh {
		zhHans[k] = v
	}
	for k, v := range extraV16En {
		english[k] = v
	}
}
