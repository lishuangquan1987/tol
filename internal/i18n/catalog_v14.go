package i18n

// catalog_v14 收录哈希自动计算、大输入暂停与全部摘要复制的文案。
var extraV14Zh = map[string]string{
	"hash.live_hint":         "修改输入后自动计算全部摘要（220 ms 防抖）；输入超过 %d KiB 时暂停自动计算，点「计算摘要」仍可立即运行。",
	"hash.live_paused_title": "已暂停自动计算",
	"hash.live_paused_desc":  "当前输入超过 %d KiB，为保持界面流畅未自动计算；点击「计算摘要」仍可立即处理。",
	"hash.copy_all":          "复制全部摘要",
}

var extraV14En = map[string]string{
	"hash.live_hint":         "All digests update automatically 220 ms after input changes. Automatic runs pause above %d KiB; the Compute button still runs immediately.",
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
