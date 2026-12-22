package i18n

// catalog_v46 收录首页输入框下方的唤醒热键提示。
var extraV46Zh = map[string]string{
	"home.wake_hint": "在任何应用里按 %s 唤出 TOL，剪贴板里的内容会自动识别；不想自动读取可在设置里关闭。",
}

var extraV46En = map[string]string{
	"home.wake_hint": "Press %s in any app to bring TOL up — your clipboard is recognized automatically (turn this off in Settings if you prefer).",
}

func init() {
	for k, v := range extraV46Zh {
		zhHans[k] = v
	}
	for k, v := range extraV46En {
		english[k] = v
	}
}
