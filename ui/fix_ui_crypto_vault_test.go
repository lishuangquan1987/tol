package ui

import (
	"strings"
	"testing"

	"github.com/lishuangquan1987/tol/internal/i18n"
	"github.com/lishuangquan1987/tol/internal/tools/cryptox"
)

// TestCryptoLanguageRefreshReLocalizesDerivedErrorsAndHMACLabels 覆盖：
//   - HMAC 拼接输出（含 HEX： / Base64： 标签）在切换语言后按当前语言重建，
//     摘要值不变；
//   - HMAC 错误（无效算法）与 AES 错误（缺口令 / 解密失败）保留原始 error，
//     refreshOutputs 按新语言重译。
func TestCryptoLanguageRefreshReLocalizesDerivedErrorsAndHMACLabels(t *testing.T) {
	a := NewApp("ux-test")
	a.lang.Set(i18n.ZhHans)
	a.history = nil
	a.suppressHis = true

	// 1) HMAC 成功：中文标签 + 稳定摘要。
	a.cryptoHmacKey.Set("Jefe")
	a.cryptoHmacMsg.Set("what do ya want for nothing?")
	a.runHMAC()
	zhOut := a.cryptoHmacOut.Peek()
	hexDigest, b64Digest := a.cryptoHmacHex.Peek(), a.cryptoHmacB64.Peek()
	if hexDigest == "" || b64Digest == "" || !strings.Contains(zhOut, "HEX：") || !strings.Contains(zhOut, "Base64：") {
		t.Fatalf("HMAC zh setup: out=%q hex=%q b64=%q", zhOut, hexDigest, b64Digest)
	}

	// 2) HMAC 错误：临时把算法表缩成不支持的名字，触发 err.cryptox.algo。
	origAlgos := cryptox.HMACAlgos
	cryptox.HMACAlgos = []string{"no-such-algo"}
	a.runHMAC()
	cryptox.HMACAlgos = origAlgos
	zhHmacErr := a.cryptoHmacErr.Peek()
	if zhHmacErr == "" || a.cryptoHmacErrRaw == nil || a.cryptoHmacHex.Peek() != "" || a.cryptoHmacOut.Peek() != "" {
		t.Fatalf("HMAC invalid algo: err=%q raw=%v hex=%q out=%q", zhHmacErr, a.cryptoHmacErrRaw, a.cryptoHmacHex.Peek(), a.cryptoHmacOut.Peek())
	}

	// 3) AES 缺口令：原始错误保留。
	a.cryptoPass.Set("")
	a.cryptoAesIn.Set("hello")
	a.runAES("encrypt")
	zhAesErr := a.cryptoAesErr.Peek()
	if zhAesErr == "" || a.cryptoAesErrRaw == nil || a.cryptoAesOut.Peek() != "" {
		t.Fatalf("AES missing pass: err=%q raw=%v out=%q", zhAesErr, a.cryptoAesErrRaw, a.cryptoAesOut.Peek())
	}

	// 切英文：refreshOutputs 重译两处 AES 错误与 HMAC 错误。
	a.lang.Set(i18n.En)
	a.refreshOutputs()
	enHmacErr := a.cryptoHmacErr.Peek()
	if enHmacErr == zhHmacErr || enHmacErr != a.errText(a.cryptoHmacErrRaw) || !strings.Contains(enHmacErr, "Unsupported HMAC algorithm") {
		t.Fatalf("HMAC error not re-localized: zh=%q en=%q raw=%v", zhHmacErr, enHmacErr, a.cryptoHmacErrRaw)
	}
	enAesErr := a.cryptoAesErr.Peek()
	if enAesErr == zhAesErr || enAesErr != a.errText(a.cryptoAesErrRaw) || !strings.Contains(enAesErr, "Enter a passphrase") {
		t.Fatalf("AES error not re-localized: zh=%q en=%q raw=%v", zhAesErr, enAesErr, a.cryptoAesErrRaw)
	}

	// 英文下重新生成 HMAC：拼接标签用英文；切回中文后由 refreshOutputs 重建中文标签。
	a.cryptoHmacAlgo.Set(0)
	a.runHMAC()
	enOut := a.cryptoHmacOut.Peek()
	if !strings.Contains(enOut, "HEX: ") || !strings.Contains(enOut, "Base64: ") || strings.Contains(enOut, "HEX：") {
		t.Fatalf("HMAC en output labels = %q", enOut)
	}
	if a.cryptoHmacHex.Peek() != hexDigest || a.cryptoHmacB64.Peek() != b64Digest {
		t.Fatalf("HMAC digest changed across language: hex=%q b64=%q", a.cryptoHmacHex.Peek(), a.cryptoHmacB64.Peek())
	}
	a.lang.Set(i18n.ZhHans)
	a.refreshOutputs()
	zhOut2 := a.cryptoHmacOut.Peek()
	if !strings.Contains(zhOut2, "HEX：") || !strings.Contains(zhOut2, "Base64：") || strings.Contains(zhOut2, "HEX: ") {
		t.Fatalf("HMAC zh output after roundtrip = %q", zhOut2)
	}
	if a.cryptoHmacHex.Peek() != hexDigest || a.cryptoHmacB64.Peek() != b64Digest {
		t.Fatalf("HMAC digest changed on zh roundtrip: hex=%q b64=%q", a.cryptoHmacHex.Peek(), a.cryptoHmacB64.Peek())
	}

	// 4) AES 解密失败错误同样可重译。
	a.cryptoPass.Set("pw")
	a.cryptoAesIn.Set("!!!not-base64!!!")
	a.runAES("decrypt")
	zhAesDec := a.cryptoAesErr.Peek()
	zhRaw := a.cryptoAesErrRaw
	if zhAesDec == "" || zhRaw == nil {
		t.Fatalf("AES decrypt failure setup: err=%q raw=%v", zhAesDec, zhRaw)
	}
	a.lang.Set(i18n.En)
	a.refreshOutputs()
	enAesDec := a.cryptoAesErr.Peek()
	if enAesDec == zhAesDec || enAesDec != a.errText(zhRaw) || !strings.Contains(enAesDec, "Decryption failed") {
		t.Fatalf("AES decrypt error not re-localized: zh=%q en=%q raw=%v", zhAesDec, enAesDec, zhRaw)
	}
	// 成功解密会清掉原始错误；之后切语言不应复活旧错误。
	a.cryptoPass.Set("pw")
	a.cryptoAesIn.Set("hello")
	a.runAES("encrypt")
	cipher := a.cryptoAesOut.Peek()
	a.cryptoAesIn.Set(cipher)
	a.runAES("decrypt")
	if a.cryptoAesOut.Peek() != "hello" || a.cryptoAesErrRaw != nil || a.cryptoAesErr.Peek() != "" {
		t.Fatalf("AES decrypt recover: out=%q raw=%v err=%q", a.cryptoAesOut.Peek(), a.cryptoAesErrRaw, a.cryptoAesErr.Peek())
	}
	a.lang.Set(i18n.ZhHans)
	a.refreshOutputs()
	if a.cryptoAesErr.Peek() != "" || a.cryptoAesErrRaw != nil {
		t.Fatalf("stale AES error resurrected after success: err=%q raw=%v", a.cryptoAesErr.Peek(), a.cryptoAesErrRaw)
	}
}

// TestVaultFormErrorRefreshReLocalizes 覆盖 vaultFormErrR 被 refreshOutputs 消费：
// 保存条目校验失败后切换语言，表单错误按新语言重译并在切回后恢复。
func TestVaultFormErrorRefreshReLocalizes(t *testing.T) {
	setupTempVaultConfig(t)
	v := NewApp("ux-test")
	v.lang.Set(i18n.ZhHans)
	v.vaultNewPass.Set("MasterPass1!")
	v.vaultNewPass2.Set("MasterPass1!")
	v.vaultCreate()
	if !v.vaultUnlocked || v.vaultErr.Peek() != "" {
		t.Fatalf("vault create setup failed: unlocked=%v err=%q", v.vaultUnlocked, v.vaultErr.Peek())
	}

	v.vaultOpenForm("")
	v.vaultFTitle.Set("")
	v.vaultFUser.Set("me@example.com")
	v.vaultFPass.Set("EntryPass1!")
	v.vaultSaveEntry()
	zhErr := v.vaultFormErr.Peek()
	if zhErr == "" || v.vaultFormErrR == nil || len(v.vaultEntries) != 0 {
		t.Fatalf("vault form validation setup: err=%q raw=%v entries=%d", zhErr, v.vaultFormErrR, len(v.vaultEntries))
	}
	if !strings.Contains(zhErr, "名称不能为空") {
		t.Fatalf("vault form zh error = %q", zhErr)
	}

	v.lang.Set(i18n.En)
	v.refreshOutputs()
	enErr := v.vaultFormErr.Peek()
	if enErr == zhErr || enErr != v.errText(v.vaultFormErrR) || !strings.Contains(enErr, "Title is required") || strings.Contains(enErr, "名称不能为空") {
		t.Fatalf("vault form error not re-localized: zh=%q en=%q raw=%v", zhErr, enErr, v.vaultFormErrR)
	}

	v.lang.Set(i18n.ZhHans)
	v.refreshOutputs()
	if got := v.vaultFormErr.Peek(); got != zhErr {
		t.Fatalf("vault form error after zh roundtrip = %q, want %q", got, zhErr)
	}

	// 关闭表单清掉 raw 错误；之后再切语言不应复活。
	v.vaultCloseForm()
	v.lang.Set(i18n.En)
	v.refreshOutputs()
	if v.vaultFormErr.Peek() != "" || v.vaultFormErrR != nil {
		t.Fatalf("closed vault form error resurrected after refresh: err=%q raw=%v", v.vaultFormErr.Peek(), v.vaultFormErrR)
	}
}
