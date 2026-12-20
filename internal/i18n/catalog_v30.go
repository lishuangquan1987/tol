package i18n

// catalog_v30 收录密码箱主口令最低长度 / 强度、可见复制与显示按钮、删除确认、搜索计数文案。
var extraV30Zh = map[string]string{
	"vault.desc":           "账号密码以 AES-256-GCM 加密保存在本机全局文件，主口令只存在内存中（退出应用即失效）；解锁后可增删改查凭据、复制账号 / 密码 / 网址，删除前需确认。",
	"vault.new_pass_ph":    "设置主口令（至少 8 个字符）",
	"vault.new_pass2_ph":   "再输入一次",
	"vault.master_hint":    "主口令至少 8 个字符；建议混合大小写、数字与符号并妥善保管（丢失无法恢复）。",
	"vault.min_hint":       "至少 %d 个字符（当前 %d 个）",
	"vault.copy_user":      "复制账号",
	"vault.copy_pass":      "复制密码",
	"vault.copy_url":       "复制网址",
	"vault.reveal":         "显示密码",
	"vault.hide":           "隐藏密码",
	"vault.delete":         "删除",
	"vault.delete_confirm": "确认删除「%s」？此操作不可撤销。",
	"vault.delete_yes":     "确认删除",
	"vault.no_match":       "没有匹配「%s」的条目。",
	"vault.clear_search":   "清空筛选",
	"vault.count":          "共 %d 条",
	"vault.count_match":    "匹配 %d / 共 %d 条",
	"vault.f_pass_hint":    "可点右侧按钮生成 20 位强密码；强度条仅作参考。",
	"err.vault.pass_short": "主口令至少需要 %d 个字符（当前 %d 个）",
}

var extraV30En = map[string]string{
	"vault.desc":           "Credentials are stored in one local file encrypted with AES-256-GCM; the master passphrase lives only in memory (gone when the app exits). Unlock to manage entries, copy usernames / passwords / URLs, and confirm before deleting.",
	"vault.new_pass_ph":    "Set the master passphrase (at least 8 characters)",
	"vault.new_pass2_ph":   "Repeat it",
	"vault.master_hint":    "Use at least 8 characters; mix upper/lowercase, digits and symbols, and keep it safe (it cannot be recovered).",
	"vault.min_hint":       "At least %d characters (currently %d)",
	"vault.copy_user":      "Copy username",
	"vault.copy_pass":      "Copy password",
	"vault.copy_url":       "Copy URL",
	"vault.reveal":         "Show password",
	"vault.hide":           "Hide password",
	"vault.delete":         "Delete",
	"vault.delete_confirm": "Delete “%s”? This cannot be undone.",
	"vault.delete_yes":     "Confirm delete",
	"vault.no_match":       "No entries match “%s”.",
	"vault.clear_search":   "Clear filter",
	"vault.count":          "%d items",
	"vault.count_match":    "%d of %d match",
	"vault.f_pass_hint":    "Use the button on the right to generate a 20-character strong password; the strength meter is a guide.",
	"err.vault.pass_short": "Master passphrase must be at least %d characters (currently %d)",
}

func init() {
	for k, v := range extraV30Zh {
		zhHans[k] = v
	}
	for k, v := range extraV30En {
		english[k] = v
	}
}
