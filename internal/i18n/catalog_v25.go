package i18n

// catalog_v25 收录 ID 生成结构化逐项复制、ULID 小写选项与结果元信息文案。
var extraV25Zh = map[string]string{
	"id.desc":        "批量生成开发常用的唯一标识：UUID v7（时间有序，RFC 9562）、ULID（26 位 Crockford Base32，可按时间排序，可切换小写）、NanoID（可配置长度的 URL 安全随机串）。每次生成使用系统加密随机源。",
	"id.lower_ulid":  "ULID 使用小写",
	"id.meta_time":   "%d 个 %s · 每个 %d 字符 · 时间有序",
	"id.meta_random": "%d 个 %s · 每个 %d 字符",
	"id.copy_all":    "复制全部文本",
	"id.copy_n_aria": "复制第 %d 个 ID",
}

var extraV25En = map[string]string{
	"id.desc":        "Generate common unique identifiers in batches: UUID v7 (time-ordered, RFC 9562), ULID (26-char Crockford Base32, sortable by time, optional lowercase output) and NanoID (URL-safe random string with configurable length). Uses the system cryptographic random source.",
	"id.lower_ulid":  "Lowercase ULID",
	"id.meta_time":   "%d × %s · %d chars each · time-ordered",
	"id.meta_random": "%d × %s · %d chars each",
	"id.copy_all":    "Copy all text",
	"id.copy_n_aria": "Copy ID %d",
}

func init() {
	for k, v := range extraV25Zh {
		zhHans[k] = v
	}
	for k, v := range extraV25En {
		english[k] = v
	}
}
