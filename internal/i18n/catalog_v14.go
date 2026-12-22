package i18n

// catalog_v14 收录哈希自动计算、大输入暂停与全部摘要复制的文案。
var extraV14Zh = map[string]string{
	"hash.live_paused_title": "已暂停自动计算",
	"hash.live_paused_desc":  "当前输入超过 %d KiB，为保持界面流畅未自动计算；点击「计算摘要」仍可立即处理。",
	"hash.copy_all":          "复制全部摘要",
}

var extraV14En = map[string]string{
	"hash.live_paused_title": "Auto-hash paused",
	"hash.live_paused_desc":  "The input exceeds %d KiB. Automatic hashing is paused to keep the UI responsive; click Compute to run now.",
	"hash.copy_all":          "Copy all digests",
}

func init() {
	for k, v := range extraV14Zh {
		zhHans[k] = v
	}
	for k, v := range extraV14En {
		english[k] = v
	}
}
