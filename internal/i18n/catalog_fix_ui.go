package i18n

// catalog_fix_ui 收录 UI 审查修复新增的文案：GitHub 附件保存对话框标题与
// 下载进行中的可见提示。
var extraFixUIZh = map[string]string{
	"gh.save_attachment": "保存附件",
	"gh.dl_busy":         "已有附件正在下载，请等待完成后再试",
}

var extraFixUIEn = map[string]string{
	"gh.save_attachment": "Save attachment",
	"gh.dl_busy":         "An attachment download is already in progress — wait for it to finish.",
}

func init() {
	for k, v := range extraFixUIZh {
		zhHans[k] = v
	}
	for k, v := range extraFixUIEn {
		english[k] = v
	}
}
