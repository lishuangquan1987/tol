package i18n

// catalog_v31 收录图片压缩 / 缩放自动处理、压缩收益元信息、参数校验与大图暂停文案。
var extraV31Zh = map[string]string{
	"image.desc":              "本地处理图片：压缩 JPEG 质量、限制最大宽高、PNG ↔ JPEG 转换，以及生成 16 / 32 / 48 多尺寸 ICO favicon。桌面端与 Web 端都可用；载入图片或参数变化后 260 ms 自动处理（自动不写历史）。",
	"image.info":              "原图：%s · %d×%d · %s",
	"image.result":            "%s · %s",
	"image.result_saved":      "%s · %d×%d · %s · 较原图节省 %d%%",
	"image.result_larger":     "%s · %d×%d · %s · 较原图增大 %d%%",
	"image.result_same":       "%s · %d×%d · %s · 与原图大小相同",
	"image.live_hint":         "载入图片或输出格式 / JPEG 质量 / 最大宽高变化后 260 ms 自动处理并刷新结果（自动不写历史）；原图超过 8 MiB 或 1600 万像素时暂停自动处理，点「压缩 / 缩放」仍可立即运行。",
	"image.live_paused_title": "已暂停自动处理",
	"image.live_paused_desc":  "当前原图超过 8 MiB 或 1600 万像素，为保持界面流畅已暂停自动处理；点「压缩 / 缩放」仍可立即处理。",
	"image.quality_hint":      "JPEG 质量仅输出 JPEG 时生效；PNG / favicon 会忽略此值。",
	"image.clear":             "移除图片",
	"err.image.quality":       "JPEG 质量需为 1–100 的整数",
	"err.image.maxw":          "最大宽度需为不小于 0 的整数（0 表示不限）",
	"err.image.maxh":          "最大高度需为不小于 0 的整数（0 表示不限）",
}

var extraV31En = map[string]string{
	"image.desc":              "Process images locally: JPEG quality compression, max width / height limits, PNG ↔ JPEG conversion, and multi-size ICO favicons (16 / 32 / 48). Works on desktop and Web; after loading an image or changing options it processes automatically after 260 ms (automatic runs are not saved to history).",
	"image.info":              "Original: %s · %d×%d · %s",
	"image.result":            "%s · %s",
	"image.result_saved":      "%s · %d×%d · %s · %d%% smaller than original",
	"image.result_larger":     "%s · %d×%d · %s · %d%% larger than original",
	"image.result_same":       "%s · %d×%d · %s · same size as original",
	"image.live_hint":         "After loading an image or changing output format, JPEG quality, max width or max height, processing runs automatically after 260 ms and refreshes the result (automatic runs are not saved to history). Originals above 8 MiB or 16 megapixels pause automatic processing; Compress / resize still runs immediately.",
	"image.live_paused_title": "Automatic processing paused",
	"image.live_paused_desc":  "The original is above 8 MiB or 16 megapixels, so automatic processing is paused to keep the UI responsive; Compress / resize still runs immediately.",
	"image.quality_hint":      "JPEG quality applies only when the output is JPEG; PNG / favicon ignore this value.",
	"image.clear":             "Remove image",
	"err.image.quality":       "JPEG quality must be an integer from 1 to 100",
	"err.image.maxw":          "Max width must be an integer ≥ 0 (0 means unlimited)",
	"err.image.maxh":          "Max height must be an integer ≥ 0 (0 means unlimited)",
}

func init() {
	for k, v := range extraV31Zh {
		zhHans[k] = v
	}
	for k, v := range extraV31En {
		english[k] = v
	}
}
