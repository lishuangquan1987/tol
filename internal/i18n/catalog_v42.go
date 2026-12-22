package i18n

// catalog_v42 收录设置页「开机启动」回显的文案：已登记的登录项、登记丢失、被系统
// 「启动应用」禁用、程序位于临时目录四种状态。
var extraV42Zh = map[string]string{
	"settings.autostart_registered": "已登记：%s",
	"settings.autostart_missing":    "开关已开，但系统里没有 TOL 的登录项；请关闭开关再重新开启。",
	"settings.autostart_blocked":    "Windows 已在系统「设置 → 应用 → 启动」里禁用了 TOL，注册表里的登录项不会被启动；请到系统设置里重新开启。",
	"settings.autostart_temp_hint":  "当前程序位于临时目录（例如 go run 的构建产物），重启后这个路径就不存在了，开机启动会无效；请用安装包或 mygo build 产物运行 TOL。",
}

var extraV42En = map[string]string{
	"settings.autostart_registered": "Registered: %s",
	"settings.autostart_missing":    "The switch is on but no TOL login item is registered; turn it off and on again.",
	"settings.autostart_blocked":    "Windows has disabled TOL under Settings → Apps → Startup, so the registry entry will not be launched; re-enable it there.",
	"settings.autostart_temp_hint":  "This build runs from a temporary directory (for example a go run artifact); the path will be gone after a restart, so autostart cannot work — run the packaged app or a mygo build instead.",
}

func init() {
	for k, v := range extraV42Zh {
		zhHans[k] = v
	}
	for k, v := range extraV42En {
		english[k] = v
	}
}
