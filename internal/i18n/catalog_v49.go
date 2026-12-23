package i18n

// catalog_v49 收录 GitHub 加速下载的速度 / 剩余时间与取消文案。
var extraV49Zh = map[string]string{
	"gh.dl_speed_eta": "%s · 剩余约 %d 秒",
	"gh.dl_speed":     "%s",
	"gh.dl_cancel":    "取消下载",
	"gh.dl_canceled":  "已取消下载。",
}

var extraV49En = map[string]string{
	"gh.dl_speed_eta": "%s · about %ds left",
	"gh.dl_speed":     "%s",
	"gh.dl_cancel":    "Cancel download",
	"gh.dl_canceled":  "Download canceled.",
}

func init() {
	for k, v := range extraV49Zh {
		zhHans[k] = v
	}
	for k, v := range extraV49En {
		english[k] = v
	}
}
