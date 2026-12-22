package i18n

func init() {
	zhHans["settings.autostart_card"] = "开机启动"
	english["settings.autostart_card"] = "Startup"
	zhHans["settings.autostart_enable"] = "登录系统后自动启动 TOL"
	english["settings.autostart_enable"] = "Start TOL automatically after you sign in"
	zhHans["settings.autostart_hint"] = "默认关闭。开启后登录系统时会正常打开主窗口，无需管理员权限。"
	english["settings.autostart_hint"] = "Off by default. When enabled, TOL opens its main window after you sign in; no administrator rights are required."
	zhHans["settings.autostart_failed"] = "无法更新开机启动设置：%v"
	english["settings.autostart_failed"] = "Could not update the startup setting: %v"
}
