package i18n

// catalog_v41 收录密码箱「导入 / 加密备份」的文案：导入卡片（来源 ToggleGroup、备份主口令、
// 选择文件、导入 / 取消）、汇总提示、备份提示与两条导入错误。
var extraV41Zh = map[string]string{
	"vault.import":               "导入",
	"vault.export":               "备份",
	"vault.import_card":          "导入密码",
	"vault.import_source":        "来源",
	"vault.import_src.tol":       "TOL 备份",
	"vault.import_src.chrome":    "Chrome / Edge",
	"vault.import_src.firefox":   "Firefox",
	"vault.import_src.bitwarden": "Bitwarden",
	"vault.import_src.keepass":   "KeePass",
	"vault.import_src.other":     "其他",
	"vault.import_pass":          "备份主口令",
	"vault.import_pass_ph":       "导出这份备份时输入的主口令",
	"vault.import_pass_hint":     "这是备份文件自己的主口令，可以和当前密码箱不同；合并后仍以当前主口令保存。",
	"vault.import_pick":          "选择文件…",
	"vault.import_pick_title":    "导入密码文件",
	"vault.import_picked":        "已选择：%s",
	"vault.import_do":            "导入",
	"vault.import_do_aria":       "导入所选文件",
	"vault.import_hint":          "只迁移 标题 / 账号 / 密码 / 网址 / 备注；两步验证密钥与自定义字段不会导入。「其他」适用于 1Password / LastPass / Dashlane / Proton Pass / Apple 密码。",
	"vault.import_summary":       "导入 %d 条，跳过 %d 条重复，%d 项未导入（非账号或无法识别）",
	"vault.import_otp_warn":      "%d 条带两步验证密钥（未导入，TOL 不支持）",
	"vault.import_overflow":      "已达条目上限 %d，其余 %d 条未导入",
	"vault.export_title":         "备份密码箱",
	"vault.export_done":          "已备份 %d 条到 %s",
	"vault.empty_import_hint":    "从其他密码软件迁移？点「导入」。",
	"err.vault.import_format":    "无法识别的导入文件：需要密码列，或 Bitwarden 明文导出",
	"err.vault.import_empty":     "文件里没有可导入的账号",
}

var extraV41En = map[string]string{
	"vault.import":               "Import",
	"vault.export":               "Back up",
	"vault.import_card":          "Import passwords",
	"vault.import_source":        "Source",
	"vault.import_src.tol":       "TOL backup",
	"vault.import_src.chrome":    "Chrome / Edge",
	"vault.import_src.firefox":   "Firefox",
	"vault.import_src.bitwarden": "Bitwarden",
	"vault.import_src.keepass":   "KeePass",
	"vault.import_src.other":     "Other",
	"vault.import_pass":          "Backup passphrase",
	"vault.import_pass_ph":       "The passphrase used when this backup was exported",
	"vault.import_pass_hint":     "This is the backup file's own passphrase, which may differ from the current vault; after merging everything is saved under the current passphrase.",
	"vault.import_pick":          "Choose file…",
	"vault.import_pick_title":    "Import password file",
	"vault.import_picked":        "Selected: %s",
	"vault.import_do":            "Import",
	"vault.import_do_aria":       "Import the selected file",
	"vault.import_hint":          "Only title / username / password / URL / notes are migrated; authenticator keys and custom fields are not. \"Other\" covers 1Password, LastPass, Dashlane, Proton Pass and Apple Passwords.",
	"vault.import_summary":       "Imported %d, skipped %d duplicates, %d items not imported (not logins or unrecognized)",
	"vault.import_otp_warn":      "%d entries carry an authenticator key (not imported; unsupported in TOL)",
	"vault.import_overflow":      "Entry limit %d reached; %d more were not imported",
	"vault.export_title":         "Back up vault",
	"vault.export_done":          "Backed up %d entries to %s",
	"vault.empty_import_hint":    "Migrating from another password manager? Click Import.",
	"err.vault.import_format":    "Unrecognized import file: a password column or a plain Bitwarden export is required",
	"err.vault.import_empty":     "No importable credentials in the file",
}

func init() {
	for k, v := range extraV41Zh {
		zhHans[k] = v
	}
	for k, v := range extraV41En {
		english[k] = v
	}
}
