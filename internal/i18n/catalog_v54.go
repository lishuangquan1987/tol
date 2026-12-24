package i18n

// catalog_v54 收录 Round 38「主任务优先」收口的文案：统一的「高级选项」入口、
// JSON 结果折叠摘要，以及各页折叠后的短标签。新增 key 与既有 key 成对覆盖中英。
var extraV54Zh = map[string]string{
	"common.advanced":     "高级选项",
	"json.indent_aria":    "缩进方式",
	"json.indent_summary": "缩进 %s",
	"json.sort_off":       "保持键序",
	"json.escape_off":     "非 ASCII 原样",
	"json.b_empty":        "请先在「对比 / Schema」面板输入对比 JSON 或 JSON Schema",
	"qr.mode_generate":    "生成二维码",
	"qr.mode_template":    "模板",
	"qr.mode_decode":      "解码",
	"qr.mode_aria":        "二维码模式",
	"qr.advanced_summary": "纠错 %s · %s / %s · %s",
	"qr.summary_logo_on":  "已加载 Logo",
	"qr.summary_logo_off": "无 Logo",
	"qr.copy_svg":         "复制 SVG",
	"qr.logo_label":       "Logo",
	"qr.generate":         "生成二维码",
	"qr.desc":             "输入文字或链接，实时生成二维码；可保存 PNG / SVG。",
	"time.zone_summary":   "当前时区：%s",
	"time.zone_hint":      "把上方输入的时间同时按 UTC、本地时区与所选时区显示。",
	"gh.tab_link":         "链接转换",
	"gh.tab_repo":         "仓库下载",
	"gh.tab_more":         "更多加速",
	"gh.mode_aria":        "GitHub 功能",
	"gh.web_desktop_note": "仓库下载、镜像测速与 hosts 获取需桌面端。",
}

var extraV54En = map[string]string{
	"common.advanced":     "Advanced options",
	"json.indent_aria":    "Indentation",
	"json.indent_summary": "Indent %s",
	"json.sort_off":       "Keep key order",
	"json.escape_off":     "Leave non-ASCII as is",
	"json.b_empty":        "Enter comparison JSON or JSON Schema in the Compare / Schema panel first",
	"qr.mode_generate":    "Generate",
	"qr.mode_template":    "Template",
	"qr.mode_decode":      "Decode",
	"qr.mode_aria":        "QR mode",
	"qr.advanced_summary": "ECC %s · %s / %s · %s",
	"qr.summary_logo_on":  "Logo loaded",
	"qr.summary_logo_off": "No logo",
	"qr.copy_svg":         "Copy SVG",
	"qr.logo_label":       "Logo",
	"qr.generate":         "Generate QR code",
	"qr.desc":             "Enter text or a link to generate a QR code; save it as PNG or SVG.",
	"time.zone_summary":   "Zone: %s",
	"time.zone_hint":      "Show the times from above in UTC, local time and the selected zone.",
	"gh.tab_link":         "Links",
	"gh.tab_repo":         "Repos",
	"gh.tab_more":         "More",
	"gh.mode_aria":        "GitHub tools",
	"gh.web_desktop_note": "Repo downloads, mirror speed tests and hosts fetching require the desktop app.",
}

func init() {
	for k, v := range extraV54Zh {
		zhHans[k] = v
	}
	for k, v := range extraV54En {
		english[k] = v
	}
}
