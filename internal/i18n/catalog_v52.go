package i18n

// catalog_v52 收录自动更新（MyGo updater + GitHub 镜像更新源）的文案（2026-12-24）。
var extraV52Zh = map[string]string{
	"err.updates.manifest":  "所有 GitHub 镜像都没能返回有效的更新清单，请检查网络后重试。",
	"err.updates.download":  "所有 GitHub 镜像都没能下载更新文件，请稍后重试。",
	"err.updates.url":       "更新清单包含不受支持的下载地址（仅允许 HTTPS 的 GitHub 发布地址）。",
	"settings.update_card":  "应用更新",
	"settings.update_desc":  "自动检查 GitHub Releases 新版本。更新清单与安装包走与 GitHub 加速相同的镜像列表，并按实测速度自动选择较快的镜像。",
	"settings.update_check": "检查更新",
	"settings.update_hint":  "启动 10 秒后在后台检查，之后每天检查一次；发现新版本会弹出更新窗口。请使用安装版（开发构建与包管理器安装的版本不自动检查）。",
}

var extraV52En = map[string]string{
	"err.updates.manifest":  "None of the GitHub mirrors returned a valid update manifest. Check your network and try again.",
	"err.updates.download":  "None of the GitHub mirrors could download the update file. Please try again later.",
	"err.updates.url":       "The update manifest contains an unsupported download URL (only HTTPS GitHub release URLs are allowed).",
	"settings.update_card":  "App updates",
	"settings.update_desc":  "Checks GitHub Releases for new versions. Update manifests and downloads use the same GitHub mirrors as the GitHub accelerator, automatically picking the faster mirror by measured speed.",
	"settings.update_check": "Check for updates",
	"settings.update_hint":  "Checks in the background 10 seconds after launch, then once a day; a new version opens the update window. Use an installed build (development builds and package-manager installs do not check automatically).",
}

func init() {
	for k, v := range extraV52Zh {
		zhHans[k] = v
	}
	for k, v := range extraV52En {
		english[k] = v
	}
}
