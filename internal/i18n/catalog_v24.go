package i18n

// catalog_v24 收录颜色 CMYK / 对比度、自动解析、暂停与逐项复制文案。
var extraV24Zh = map[string]string{
	"color.desc":              "解析并转换颜色：支持 #RGB、#RRGGBB、rgb(r,g,b)、hsl(h,s%,l%)、hsv(h,s%,v%) 与 cmyk(c%,m%,y%,k%)，实时预览色块，输出 HEX / RGB / HSL / HSV / CMYK，并附带 WCAG 文本对比度参考。",
	"color.live_hint":         "颜色值变化后 140 ms 自动换算（不写历史）；输入超过 %d KiB 时暂停自动换算，点「转换」仍可立即运行。",
	"color.live_paused_title": "已暂停自动换算",
	"color.live_paused_desc":  "当前输入超过 %d KiB，为保持界面流畅未自动换算；点「转换」仍可立即处理。",
	"color.cmyk":              "CMYK",
	"color.copy_all":          "复制全部文本",
	"color.copy_field_aria":   "复制%s",
	"color.contrast_title":    "文本对比度（WCAG）",
	"color.contrast_white":    "白色背景（#FFFFFF）",
	"color.contrast_black":    "黑色背景（#000000）",
	"color.contrast_hint":     "按 WCAG 2.x 的 sRGB 相对亮度公式计算：普通文字 ≥ 4.5:1 为 AA、≥ 7:1 为 AAA；大字（约 18pt 以上或 14pt 粗体）≥ 3:1 为 AA。仅比较颜色本身，不计算透明度、抗锯齿或字体细节。",
	"color.wcag_aaa":          "AAA · 普通文字",
	"color.wcag_aa":           "AA · 普通文字",
	"color.wcag_aa_large":     "AA · 仅大字",
	"color.wcag_fail":         "未达文本标准",
	"err.color.parse":         "无法识别的颜色：%q（支持 #RGB、#RRGGBB、rgb(...)、hsl(...)、hsv(...)、cmyk(...)）",
}

var extraV24En = map[string]string{
	"color.desc":              "Parse and convert colors: accepts #RGB, #RRGGBB, rgb(r,g,b), hsl(h,s%,l%), hsv(h,s%,v%) and cmyk(c%,m%,y%,k%); live swatch, HEX / RGB / HSL / HSV / CMYK values, plus WCAG text-contrast guidance.",
	"color.live_hint":         "Color changes convert automatically after 140 ms (no history entry). Automatic runs pause above %d KiB; Convert still runs immediately.",
	"color.live_paused_title": "Automatic conversion paused",
	"color.live_paused_desc":  "The input exceeds %d KiB. Automatic conversion is paused to keep the UI responsive; click Convert to run now.",
	"color.cmyk":              "CMYK",
	"color.copy_all":          "Copy all text",
	"color.copy_field_aria":   "Copy %s",
	"color.contrast_title":    "Text contrast (WCAG)",
	"color.contrast_white":    "On white (#FFFFFF)",
	"color.contrast_black":    "On black (#000000)",
	"color.contrast_hint":     "Computed with the WCAG 2.x sRGB relative-luminance formula: normal text needs ≥ 4.5:1 for AA and ≥ 7:1 for AAA; large text (about 18pt+ or 14pt bold) needs ≥ 3:1 for AA. Only the colors themselves are evaluated — alpha, antialiasing and font details are not considered.",
	"color.wcag_aaa":          "AAA · normal text",
	"color.wcag_aa":           "AA · normal text",
	"color.wcag_aa_large":     "AA · large text only",
	"color.wcag_fail":         "Below text threshold",
	"err.color.parse":         "Unrecognized color: %q (use #RGB, #RRGGBB, rgb(...), hsl(...), hsv(...), cmyk(...))",
}

func init() {
	for k, v := range extraV24Zh {
		zhHans[k] = v
	}
	for k, v := range extraV24En {
		english[k] = v
	}
}
