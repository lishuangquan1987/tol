package i18n

// catalog_v29 收录条形码自动生成、制式提示、结果元信息与长度上限文案。
var extraV29Zh = map[string]string{
	"barcode.desc":              "输入内容生成一维条码：Code 128 适合编号、链接等可打印 ASCII（最多 512 字符）；EAN-13 适合 12 / 13 位商品码（12 位自动补校验位）。内容或参数变化后 180 ms 自动生成并刷新预览（自动不写历史）；可复制 SVG 源码或保存 PNG / SVG 文件。",
	"barcode.empty":             "输入内容后自动显示条形码预览；也可以点「填入示例」。",
	"barcode.card":              "条码参数",
	"barcode.preview_error":     "当前参数无法生成预览，请查看错误提示。",
	"barcode.live_hint":         "内容、制式、模块宽度或高度变化后 180 ms 自动生成并刷新预览（自动不写历史）；输入超过 %d KiB 时暂停自动生成，点「生成条码」仍可立即运行。",
	"barcode.live_paused_title": "已暂停自动生成",
	"barcode.live_paused_desc":  "当前输入超过 %d KiB，为保持界面流畅已暂停自动生成；点「生成条码」仍可立即处理。",
	"barcode.hint_code128":      "Code 128：支持可打印 ASCII；连续数字串会自动切换到 C 集压缩，中文等 Unicode 字符请改用二维码。",
	"barcode.hint_ean13":        "EAN-13：输入 12 位数字会自动补校验位，或输入 13 位含正确校验位的数字；仅支持数字。",
	"barcode.meta_code128":      "Code 128 · %d 字符 · 模块 %d px · 高 %d px",
	"barcode.meta_ean13":        "EAN-13 · 13 位 · 校验位 %d · 模块 %d px · 高 %d px",
	"err.barcode.too_long":      "内容过长：Code 128 最多支持 %d 个字符（当前 %d 个），请缩短内容或改用二维码",
}

var extraV29En = map[string]string{
	"barcode.desc":              "Encode content as a 1D barcode: Code 128 for IDs, URLs and other printable ASCII (up to 512 characters); EAN-13 for 12/13-digit retail codes (checksum added for 12 digits). After 180 ms, content or option changes regenerate the barcode and preview automatically (automatic runs are not saved to history). Copy SVG source or save PNG / SVG files.",
	"barcode.empty":             "Enter content to preview the barcode automatically, or click Load sample.",
	"barcode.card":              "Barcode options",
	"barcode.preview_error":     "The current options cannot render a preview; see the error above.",
	"barcode.live_hint":         "After 180 ms, content, symbology, module width or height changes regenerate the barcode and preview automatically (automatic runs are not saved to history). Automatic runs pause above %d KiB; Generate barcode still runs immediately.",
	"barcode.live_paused_title": "Automatic generation paused",
	"barcode.live_paused_desc":  "The input exceeds %d KiB, so automatic generation is paused to keep the UI responsive. Generate barcode still runs immediately.",
	"barcode.hint_code128":      "Code 128 supports printable ASCII; runs of digits switch to code set C automatically. Use QR Code for CJK or other Unicode text.",
	"barcode.hint_ean13":        "EAN-13 accepts 12 digits (checksum added automatically) or 13 digits with a valid check digit; digits only.",
	"barcode.meta_code128":      "Code 128 · %d chars · module %d px · height %d px",
	"barcode.meta_ean13":        "EAN-13 · 13 digits · check digit %d · module %d px · height %d px",
	"err.barcode.too_long":      "Content too long: Code 128 supports at most %d characters (got %d); shorten it or use QR Code",
}

func init() {
	for k, v := range extraV29Zh {
		zhHans[k] = v
	}
	for k, v := range extraV29En {
		english[k] = v
	}
}
