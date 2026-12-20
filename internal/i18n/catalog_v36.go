package i18n

// catalog_v36 收录桌面截图入口的状态、三步说明与快捷键速查文案；原生覆盖层行为不变。
var extraV36Zh = map[string]string{
	"shot.status_ready":        "快捷键已生效，可在任意应用中使用",
	"shot.status_none":         "尚未设置全局快捷键；仍可点「立即截图」或到设置中开启",
	"shot.status_failed":       "快捷键注册失败，请查看下方错误或到设置中更换",
	"shot.steps_title":         "三步完成截图",
	"shot.step_select_title":   "框选区域",
	"shot.step_select_desc":    "点击「立即截图」或按全局快捷键冻结屏幕；未框选时悬停可吸附应用窗口，移动显示放大镜与颜色值，按 C 复制颜色；拖动框选，方向键微调（Shift 加速），Shift 拖动等比，Enter / 双击确认。",
	"shot.step_annotate_title": "标注与打码",
	"shot.step_annotate_desc":  "工具栏紧贴选区下方：椭圆、矩形、箭头、画笔、马赛克、文字、序号，6 种颜色与三档线宽；Ctrl/Cmd+Z 撤销，Ctrl/Cmd+Shift+Z 或 Ctrl/Cmd+Y 重做；拖动选区四边 / 四角可缩放，切「移动」工具可拖动选区。",
	"shot.step_finish_title":   "完成输出",
	"shot.step_finish_desc":    "复制到剪贴板（Ctrl/Cmd+C 或 Enter / 双击）、保存 PNG（Ctrl/Cmd+S）、贴到 TOL 图片工具，或钉在桌面最上层；Esc / 右键随时取消。",
	"shot.keys_title":          "快捷键速查",
	"shot.key_enter_keys":      "Enter / 双击",
	"shot.key_enter_desc":      "确认并复制到剪贴板",
	"shot.key_copy_keys":       "Ctrl/Cmd+C",
	"shot.key_copy_desc":       "复制 PNG 并退出",
	"shot.key_save_keys":       "Ctrl/Cmd+S",
	"shot.key_save_desc":       "保存 PNG 文件",
	"shot.key_undo_keys":       "Ctrl/Cmd+Z",
	"shot.key_undo_desc":       "撤销上一步标注",
	"shot.key_redo_keys":       "Ctrl/Cmd+Shift+Z / Ctrl/Cmd+Y",
	"shot.key_redo_desc":       "重做上一步撤销",
	"shot.key_color_keys":      "C",
	"shot.key_color_desc":      "复制悬停位置的颜色值",
	"shot.key_nudge_keys":      "方向键 / Shift+方向键",
	"shot.key_nudge_desc":      "1 px / 10 px 微调选区",
	"shot.key_cancel_keys":     "Esc / 右键",
	"shot.key_cancel_desc":     "取消截图并退出",
}

var extraV36En = map[string]string{
	"shot.status_ready":        "Shortcut is active and works in any app",
	"shot.status_none":         "No global shortcut yet; use Capture now or set one in Settings",
	"shot.status_failed":       "Shortcut registration failed — see the error below or choose another in Settings",
	"shot.steps_title":         "Three steps to a shot",
	"shot.step_select_title":   "Select a region",
	"shot.step_select_desc":    "Click Capture now or press the global shortcut to freeze the screen. Before selecting, hover to snap an app window, move to see the magnifier and colors, and press C to copy a color. Drag to select; nudge with arrow keys (Shift = faster), Shift keeps a square while dragging, Enter / double click confirms.",
	"shot.step_annotate_title": "Annotate & redact",
	"shot.step_annotate_desc":  "The toolbar docks below the selection: ellipse, rect, arrow, pen, mosaic, text and number, with 6 colors and three line widths. Ctrl/Cmd+Z undoes; Ctrl/Cmd+Shift+Z or Ctrl/Cmd+Y redoes; drag edges / corners to resize, or switch to Move to drag the selection.",
	"shot.step_finish_title":   "Finish & output",
	"shot.step_finish_desc":    "Copy to clipboard (Ctrl/Cmd+C or Enter / double-click), Save PNG (Ctrl/Cmd+S), send to TOL's image tool, or pin on top of the desktop; Esc / right-click cancels at any time.",
	"shot.keys_title":          "Shortcut cheatsheet",
	"shot.key_enter_keys":      "Enter / double-click",
	"shot.key_enter_desc":      "Confirm and copy to clipboard",
	"shot.key_copy_keys":       "Ctrl/Cmd+C",
	"shot.key_copy_desc":       "Copy PNG and exit",
	"shot.key_save_keys":       "Ctrl/Cmd+S",
	"shot.key_save_desc":       "Save PNG file",
	"shot.key_undo_keys":       "Ctrl/Cmd+Z",
	"shot.key_undo_desc":       "Undo last annotation",
	"shot.key_redo_keys":       "Ctrl/Cmd+Shift+Z / Ctrl/Cmd+Y",
	"shot.key_redo_desc":       "Redo undone annotation",
	"shot.key_color_keys":      "C",
	"shot.key_color_desc":      "Copy the color under the pointer",
	"shot.key_nudge_keys":      "Arrow keys / Shift+arrow keys",
	"shot.key_nudge_desc":      "Nudge selection by 1 px / 10 px",
	"shot.key_cancel_keys":     "Esc / right-click",
	"shot.key_cancel_desc":     "Cancel and exit",
}

func init() {
	for k, v := range extraV36Zh {
		zhHans[k] = v
	}
	for k, v := range extraV36En {
		english[k] = v
	}
}
