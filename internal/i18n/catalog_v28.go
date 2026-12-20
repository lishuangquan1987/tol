package i18n

// catalog_v28 收录二维码自动生成 / 预览暂停、模板实时填入、保存 SVG 与反向解码自动识别文案。
var extraV28Zh = map[string]string{
	"qr.desc":                "把文本或链接生成二维码：可选纠错级别 L / M / Q / H 与前景 / 背景色，输入或参数变化后 200 ms 自动生成并更新实时预览（自动不写历史）；模板字段变化也会自动填入内容；可复制 SVG 源码、保存 SVG / PNG、批量导出 ZIP，或从图片反向解码。",
	"qr.live_hint":           "内容、纠错级别、前景 / 背景色变化后 200 ms 自动生成并刷新预览（自动不写历史）；输入超过 %d KiB 时暂停自动生成，点「生成 SVG」仍可立即运行。",
	"qr.live_paused_title":   "已暂停自动生成",
	"qr.live_paused_desc":    "当前输入超过 %d KiB，为保持界面流畅已暂停自动生成与预览；点「生成 SVG」仍可立即处理。",
	"qr.preview_error":       "当前参数无法生成预览，请查看上方错误提示。",
	"qr.save_svg":            "保存 SVG",
	"qr.batch_hint":          "在内容框里每行写一个二维码内容，点击批量导出得到 zip 压缩包（沿用当前纠错级别、前景 / 背景色与 Logo；最多 500 条）。",
	"qr.template_hint":       "选择类型并填写字段后 200 ms 自动生成并填入二维码内容（不写历史）；点「填入二维码内容」会立即重填并写历史。必填字段未填时不会自动覆盖当前内容。",
	"qr.decode_desc":         "粘贴图片 Base64 / data URI 后 200 ms 自动解码（自动不写历史）；也可选择图片文件、读取剪贴板图片，或点「解码图片」（写入历史）。输入超过 %d KiB 时暂停自动解码。",
	"qr.decode_paused_title": "已暂停自动解码",
	"qr.decode_paused_desc":  "Base64 输入超过 %d KiB，已暂停自动解码；仍可点「解码图片」手动处理。",
	"qr.decode_reuse":        "用于生成二维码",
}

var extraV28En = map[string]string{
	"qr.desc":                "Generate a QR code from text or a URL: choose error correction L / M / Q / H and foreground / background colors; after 200 ms the QR and live preview regenerate automatically (automatic runs are not saved to history). Template field changes also fill the content automatically. Copy the SVG source, save SVG / PNG, export a batch ZIP, or decode a QR code from an image.",
	"qr.live_hint":           "After 200 ms, content, error correction and foreground / background color changes regenerate the QR and live preview automatically (automatic runs are not saved to history). Automatic runs pause above %d KiB; Generate SVG still runs immediately.",
	"qr.live_paused_title":   "Automatic generation paused",
	"qr.live_paused_desc":    "The input exceeds %d KiB, so automatic generation and preview are paused to keep the UI responsive. Generate SVG still runs immediately.",
	"qr.preview_error":       "The current options cannot render a preview; see the error above.",
	"qr.save_svg":            "Save SVG",
	"qr.batch_hint":          "Put one QR content per line in the input box and export a ZIP archive (it uses the current error correction, foreground / background colors and logo; up to 500 items).",
	"qr.template_hint":       "Choose a type and fill its fields: after 200 ms the content is generated and filled automatically (no history entry). Fill QR content applies immediately and saves history. While required fields are empty, the current content is not overwritten.",
	"qr.decode_desc":         "Paste image Base64 / a data URI and it decodes automatically after 200 ms (automatic runs are not saved to history); or choose an image file, read the clipboard image, or click Decode image (saves history). Automatic decoding pauses above %d KiB.",
	"qr.decode_paused_title": "Automatic decoding paused",
	"qr.decode_paused_desc":  "The Base64 input exceeds %d KiB, so automatic decoding is paused; Decode image still runs immediately.",
	"qr.decode_reuse":        "Use in QR generator",
}

func init() {
	for k, v := range extraV28Zh {
		zhHans[k] = v
	}
	for k, v := range extraV28En {
		english[k] = v
	}
}
