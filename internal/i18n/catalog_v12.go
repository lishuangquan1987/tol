package i18n

// catalog_v12 收录文本对比自动比较、交换与逐行着色预览的文案。
var extraV12Zh = map[string]string{
	"diff.live_hint":         "修改两侧文本或选项后自动比较（220 ms 防抖）；两侧合计超过 %d KiB 暂停自动比较，点「对比」可立即运行。",
	"diff.live_paused_title": "已暂停自动对比",
	"diff.live_paused_desc":  "两侧文本合计超过 %d KiB，为保持界面流畅未自动比较；点击「对比」可立即运行。",
	"diff.swap":              "交换左右",
	"diff.visual_title":      "逐行着色对比",
	"diff.visual_hint":       "左为原文本、右为新文本；删除行浅红、新增行浅绿，行内深色块标出改动片段，行号为各自文本中的行号。",
	"diff.visual_left":       "原文本（左）",
	"diff.visual_right":      "新文本（右）",
	"diff.visual_omitted":    "差异行较多或文本较大，已省略着色逐行预览；下方逐行 / unified 文本结果仍完整可复制。",
	"diff.word_limited":      "词级差异计算超时，已省略标记文本；行级 / unified 结果仍可复制。",
}

var extraV12En = map[string]string{
	"diff.live_hint":         "Text or option changes compare automatically (220 ms debounce). Automatic runs pause above %d KiB combined; click Compare to run immediately.",
	"diff.live_paused_title": "Auto-compare paused",
	"diff.live_paused_desc":  "The two sides exceed %d KiB combined. Automatic comparison is paused to keep the UI responsive; click Compare to run now.",
	"diff.swap":              "Swap sides",
	"diff.visual_title":      "Line-by-line highlights",
	"diff.visual_hint":       "Original on the left, modified on the right. Removals are red, additions green, stronger blocks mark inline edits, and line numbers follow each source.",
	"diff.visual_left":       "Original (left)",
	"diff.visual_right":      "Modified (right)",
	"diff.visual_omitted":    "The diff is too large for the coloured line preview; the plain line and unified results below remain complete and copyable.",
	"diff.word_limited":      "Word-level diff timed out, so the marked text was omitted; the line and unified results below remain copyable.",
}

func init() {
	for k, v := range extraV12Zh {
		zhHans[k] = v
	}
	for k, v := range extraV12En {
		english[k] = v
	}
}
