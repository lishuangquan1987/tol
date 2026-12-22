package i18n

// catalog_v44 收录「唤醒时识别剪贴板」设置的文案。
var extraV44Zh = map[string]string{
	"settings.wake_paste":      "按唤醒快捷键弹出窗口时自动识别剪贴板内容",
	"settings.wake_paste_hint": "首页输入框为空时，直接读取系统剪贴板并立即识别，不用再粘贴；TOL 自己刚复制的内容（例如密码箱里的密码）不会被自动填入。",
}

var extraV44En = map[string]string{
	"settings.wake_paste":      "Recognize the clipboard when the wake hotkey shows the window",
	"settings.wake_paste_hint": "When the home input is empty, the system clipboard is read and analyzed immediately, so no paste is needed. Text TOL itself just copied (for example a vault password) is never filled in automatically.",
}

func init() {
	for k, v := range extraV44Zh {
		zhHans[k] = v
	}
	for k, v := range extraV44En {
		english[k] = v
	}
}
