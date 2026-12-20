package i18n

// catalog_v35 收录设置页快捷键状态、恢复默认设置、MD5 key 清除 / 保存提示与 Web 端可用设置。
var extraV35Zh = map[string]string{
	"settings.hotkey_status_active":  "已生效，可在后台或隐藏到托盘时使用",
	"settings.hotkey_status_unbound": "未绑定，点击上方录制器设置",
	"settings.hotkey_status_failed":  "注册失败，请查看上方错误并换一个组合",
	"settings.reset_card":            "恢复默认设置",
	"settings.reset_desc":            "将截图 / 唤醒快捷键、关闭窗口 / 最小化到托盘、截图时隐藏主窗口恢复为默认值（三项托盘 / 截图行为默认开启）。不会清除 MD5 API key 与历史记录。",
	"settings.reset_all":             "一键恢复默认设置",
	"settings.reset_done":            "已恢复默认快捷键与托盘 / 截图行为设置。",
	"settings.md5_clear":             "清除 key",
	"settings.md5_saved":             "key 已保存在本机偏好，仅本设备使用。",
	"settings.md5_empty":             "未填写 key：在线查询只使用免 key 渠道。",
	"settings.web_card":              "Web 端可用设置",
	"settings.web_page_desc":         "浏览器端可切换主题、语言、密度并管理处理历史；全局快捷键与系统托盘仅在桌面端可用。",
	"settings.web_desc":              "浏览器端没有系统托盘与全局快捷键；主题、语言、密度仍可立即切换并记住偏好，处理历史可在首页搜索、删除或清空（保存在本浏览器本地）。",
	"settings.web_history":           "去首页管理历史",
}

var extraV35En = map[string]string{
	"settings.hotkey_status_active":  "Active — works in the background or while hidden in the tray",
	"settings.hotkey_status_unbound": "Not bound — use the recorder above to set one",
	"settings.hotkey_status_failed":  "Registration failed — see the error above and try another combination",
	"settings.reset_card":            "Restore default settings",
	"settings.reset_desc":            "Resets the capture / show shortcuts, close-to-tray, minimize-to-tray and hide-TOL-while-capturing options to their defaults (the three tray / capture options default to on). MD5 API key and history are kept.",
	"settings.reset_all":             "Restore defaults now",
	"settings.reset_done":            "Default shortcuts and tray / capture behavior restored.",
	"settings.md5_clear":             "Clear key",
	"settings.md5_saved":             "Key saved in local preferences; used only on this device.",
	"settings.md5_empty":             "No key set: online lookup uses only the keyless provider.",
	"settings.web_card":              "Settings available on the web",
	"settings.web_page_desc":         "Switch theme, language and density and manage processing history in the browser; global shortcuts and the system tray are available in the desktop app only.",
	"settings.web_desc":              "The browser build has no system tray or global shortcuts. Theme, language and density can still be switched immediately and are remembered; processing history can be searched, deleted or cleared on the home page (stored locally in this browser).",
	"settings.web_history":           "Manage history on Home",
}

func init() {
	for k, v := range extraV35Zh {
		zhHans[k] = v
	}
	for k, v := range extraV35En {
		english[k] = v
	}
}
