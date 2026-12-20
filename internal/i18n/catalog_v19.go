package i18n

// catalog_v19 收录 HMAC 分区复制、AES 自动重算与暂停提示文案。
var extraV19Zh = map[string]string{
	"crypto.hmac_live_hint":     "算法、密钥或消息变化后 160 ms 自动重算；消息超过 %d KiB 时暂停自动计算，点「重新计算」仍可立即运行。全部计算在本地完成。",
	"crypto.hmac_paused_title":  "已暂停自动计算 HMAC",
	"crypto.hmac_paused_desc":   "当前消息超过 %d KiB，为保持界面流畅未自动计算；点「重新计算」仍可立即处理。",
	"crypto.hmac_run":           "重新计算",
	"crypto.hmac_hex":           "HEX",
	"crypto.hmac_base64":        "Base64",
	"crypto.copy_hex":           "复制 HEX",
	"crypto.copy_base64":        "复制 Base64",
	"crypto.copy_all":           "复制全部文本",
	"crypto.aes_live_hint":      "修改明文 / 密文、口令或生成随机口令后，200 ms 自动按上次的加密 / 解密方向重算；输入超过 %d KiB 时暂停，点按钮仍可立即运行。首次使用请先点「加密」或「解密」；加密每次使用新的随机 nonce，密文会不同。",
	"crypto.aes_paused_title":   "已暂停自动加解密",
	"crypto.aes_paused_desc":    "当前输入超过 %d KiB，为保持界面流畅未自动计算；点「加密」或「解密」仍可立即处理。",
	"crypto.aes_encrypt_result": "加密结果（Base64 密文）",
	"crypto.aes_decrypt_result": "解密结果（明文）",
	"crypto.apply_input":        "用作输入",
}

var extraV19En = map[string]string{
	"crypto.hmac_live_hint":     "Algorithm, key or message changes recompute the HMAC after 160 ms. Automatic computation pauses above %d KiB; Recompute still runs immediately. Everything stays on your device.",
	"crypto.hmac_paused_title":  "Automatic HMAC computation paused",
	"crypto.hmac_paused_desc":   "The message exceeds %d KiB. Automatic computation is paused to keep the UI responsive; click Recompute to run now.",
	"crypto.hmac_run":           "Recompute",
	"crypto.hmac_hex":           "HEX",
	"crypto.hmac_base64":        "Base64",
	"crypto.copy_hex":           "Copy HEX",
	"crypto.copy_base64":        "Copy Base64",
	"crypto.copy_all":           "Copy all text",
	"crypto.aes_live_hint":      "Changing the plaintext / ciphertext, passphrase or generating a random passphrase reruns the last encrypt / decrypt direction after 200 ms. Automatic runs pause above %d KiB; buttons still run immediately. Choose Encrypt or Decrypt first; encryption uses a fresh random nonce, so ciphertext changes each time.",
	"crypto.aes_paused_title":   "Automatic AES runs paused",
	"crypto.aes_paused_desc":    "The input exceeds %d KiB. Automatic processing is paused to keep the UI responsive; click Encrypt or Decrypt to run now.",
	"crypto.aes_encrypt_result": "Encrypted result (Base64 ciphertext)",
	"crypto.aes_decrypt_result": "Decrypted result (plaintext)",
	"crypto.apply_input":        "Use as input",
}

func init() {
	for k, v := range extraV19Zh {
		zhHans[k] = v
	}
	for k, v := range extraV19En {
		english[k] = v
	}
}
