package i18n

// catalog_v18 收录 JWT 自动解码 / 验签、暂停提示与分区复制文案。
var extraV18Zh = map[string]string{
	"jwt.live_hint":         "粘贴令牌后自动解码（180 ms 防抖）；点击「验签」后，令牌 / 密钥 / 期望算法变化会自动重新验签（密钥非空时），密钥清空则回退为仅解码；令牌超过 %d KiB 时暂停自动计算，解码 / 验签按钮仍可立即运行。",
	"jwt.live_paused_title": "已暂停自动解码与验签",
	"jwt.live_paused_desc":  "当前令牌超过 %d KiB，为保持界面流畅未自动计算；点击解码或验签按钮仍可立即处理。",
	"jwt.copy_header":       "复制 Header",
	"jwt.copy_payload":      "复制 Payload",
	"jwt.copy_all":          "复制全部文本",
}

var extraV18En = map[string]string{
	"jwt.live_hint":         "Paste a token to decode it automatically (180 ms debounce). After Verify, token / secret / expected-algorithm changes re-verify automatically while the secret is non-empty; clearing the secret falls back to decode-only. Runs pause above %d KiB; Decode / Verify still run immediately.",
	"jwt.live_paused_title": "Automatic decode and verification paused",
	"jwt.live_paused_desc":  "The token exceeds %d KiB. Automatic processing is paused to keep the UI responsive; click Decode or Verify to run now.",
	"jwt.copy_header":       "Copy header",
	"jwt.copy_payload":      "Copy payload",
	"jwt.copy_all":          "Copy all text",
}

func init() {
	for k, v := range extraV18Zh {
		zhHans[k] = v
	}
	for k, v := range extraV18En {
		english[k] = v
	}
}
