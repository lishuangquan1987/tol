package ui

import (
	"strings"
	"testing"
	"time"

	mgo "github.com/egoist/mygo/ui"

	"github.com/lishuangquan1987/tol/internal/i18n"
	"github.com/lishuangquan1987/tol/internal/tools/cryptox"
)

func newCryptoTestApp() *App {
	return &App{
		lang:             mgo.NewSignal(i18n.ZhHans),
		cryptoHmacMsg:    mgo.NewSignal(""),
		cryptoHmacKey:    mgo.NewSignal(""),
		cryptoHmacAlgo:   mgo.NewSignal(0),
		cryptoHmacOut:    mgo.NewSignal(""),
		cryptoHmacHex:    mgo.NewSignal(""),
		cryptoHmacB64:    mgo.NewSignal(""),
		cryptoHmacErr:    mgo.NewSignal(""),
		cryptoHmacPaused: mgo.NewSignal(false),
		cryptoPass:       mgo.NewSignal(""),
		cryptoAesIn:      mgo.NewSignal(""),
		cryptoAesOut:     mgo.NewSignal(""),
		cryptoAesErr:     mgo.NewSignal(""),
		cryptoAesMode:    mgo.NewSignal(""),
		cryptoAesPaused:  mgo.NewSignal(false),
		historyRev:       mgo.NewSignal(0),
		suppressHis:      true,
	}
}

func waitCryptoAuto(t *testing.T, done <-chan struct{}) {
	t.Helper()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("scheduled crypto computation did not execute within 2s")
	}
}

func TestHMACAutoPartsDebounceAndPause(t *testing.T) {
	oldHook := postUIHook
	done := make(chan struct{}, 8)
	postUIHook = func(fn func()) {
		fn()
		done <- struct{}{}
	}
	defer func() { postUIHook = oldHook }()

	a := newCryptoTestApp()
	a.suppressHis = false
	a.cryptoHmacKey.Set("Jefe")
	a.cryptoHmacMsg.Set("what do ya want for nothing?")
	a.scheduleHMAC()
	waitCryptoAuto(t, done)
	const rfc4231 = "5bdcc146bf60754e6a042426089575c75a003f089d2739839dec58b964ec3843"
	if a.cryptoHmacHex.Peek() != rfc4231 || a.cryptoHmacB64.Peek() == "" || a.cryptoHmacErr.Peek() != "" {
		t.Fatalf("HMAC RFC 4231 result: hex=%q b64=%q err=%q", a.cryptoHmacHex.Peek(), a.cryptoHmacB64.Peek(), a.cryptoHmacErr.Peek())
	}
	if !strings.Contains(a.cryptoHmacOut.Peek(), rfc4231) || !strings.Contains(a.cryptoHmacOut.Peek(), a.cryptoHmacB64.Peek()) {
		t.Fatalf("combined HMAC output = %q", a.cryptoHmacOut.Peek())
	}
	if len(a.history) != 0 {
		t.Fatalf("automatic HMAC wrote history: %d", len(a.history))
	}

	a.cryptoHmacMsg.Set("what do ya want for nothing? ")
	a.scheduleHMAC()
	waitCryptoAuto(t, done)
	if a.cryptoHmacHex.Peek() == rfc4231 || a.cryptoHmacHex.Peek() == "" || a.cryptoHmacErr.Peek() != "" {
		t.Fatalf("changed message should change digest: %q", a.cryptoHmacHex.Peek())
	}
	if len(a.history) != 0 {
		t.Fatalf("automatic debounced HMAC wrote history: %d", len(a.history))
	}

	// 大消息：自动暂停并清结果；显式重新计算仍可运行。
	a.cryptoHmacMsg.Set(strings.Repeat("a", cryptoAutoMaxBytes+1))
	a.scheduleHMAC()
	if !a.cryptoHmacPaused.Peek() || a.cryptoHmacOut.Peek() != "" || a.cryptoHmacHex.Peek() != "" || a.cryptoHmacB64.Peek() != "" {
		t.Fatalf("large HMAC pause: paused=%v hex=%q", a.cryptoHmacPaused.Peek(), a.cryptoHmacHex.Peek())
	}
	a.runHMAC()
	if a.cryptoHmacPaused.Peek() || a.cryptoHmacHex.Peek() == "" || a.cryptoHmacOut.Peek() == "" || a.cryptoHmacErr.Peek() != "" {
		t.Fatalf("explicit HMAC while paused: paused=%v hex=%q err=%q", a.cryptoHmacPaused.Peek(), a.cryptoHmacHex.Peek(), a.cryptoHmacErr.Peek())
	}
	a.cryptoHmacMsg.Set("small again")
	a.scheduleHMAC()
	waitCryptoAuto(t, done)
	if a.cryptoHmacPaused.Peek() || a.cryptoHmacHex.Peek() == "" {
		t.Fatalf("resume HMAC: paused=%v hex=%q", a.cryptoHmacPaused.Peek(), a.cryptoHmacHex.Peek())
	}

	// 清空取消待执行任务；空密钥不产生结果也不报错。
	a.cryptoHmacMsg.Set("pending")
	a.scheduleHMAC()
	a.clearHMAC()
	waitCryptoAuto(t, done)
	if a.cryptoHmacMsg.Peek() != "" || a.cryptoHmacKey.Peek() != "" || a.cryptoHmacOut.Peek() != "" || a.cryptoHmacHex.Peek() != "" ||
		a.cryptoHmacB64.Peek() != "" || a.cryptoHmacErr.Peek() != "" || a.cryptoHmacPaused.Peek() {
		t.Fatalf("clearHMAC leaked state: msg=%q key=%q hex=%q", a.cryptoHmacMsg.Peek(), a.cryptoHmacKey.Peek(), a.cryptoHmacHex.Peek())
	}
	a.cryptoHmacMsg.Set("abc")
	a.cryptoHmacKey.Set("")
	a.scheduleHMAC()
	waitCryptoAuto(t, done)
	if a.cryptoHmacOut.Peek() != "" || a.cryptoHmacErr.Peek() != "" {
		t.Fatalf("empty HMAC key should stay quiet: out=%q err=%q", a.cryptoHmacOut.Peek(), a.cryptoHmacErr.Peek())
	}
}

func TestAESAutoEncryptDecryptPauseAndApply(t *testing.T) {
	oldHook := postUIHook
	done := make(chan struct{}, 10)
	postUIHook = func(fn func()) {
		fn()
		done <- struct{}{}
	}
	defer func() { postUIHook = oldHook }()

	a := newCryptoTestApp()
	a.suppressHis = false
	a.cryptoPass.Set("pw")
	a.cryptoAesIn.Set("hello")
	a.scheduleAES()
	waitCryptoAuto(t, done)
	if a.cryptoAesOut.Peek() != "" || a.cryptoAesErr.Peek() != "" || a.cryptoAesMode.Peek() != "" {
		t.Fatalf("no-direction AES should stay quiet: out=%q err=%q mode=%q", a.cryptoAesOut.Peek(), a.cryptoAesErr.Peek(), a.cryptoAesMode.Peek())
	}

	a.runAES("encrypt")
	cipher1 := a.cryptoAesOut.Peek()
	if cipher1 == "" || a.cryptoAesErr.Peek() != "" || a.cryptoAesMode.Peek() != "encrypt" {
		t.Fatalf("explicit encrypt: out=%q err=%q mode=%q", cipher1, a.cryptoAesErr.Peek(), a.cryptoAesMode.Peek())
	}
	if plain, err := cryptox.DecryptGCM("pw", cipher1); err != nil || plain != "hello" {
		t.Fatalf("encrypt output round-trip: plain=%q err=%v", plain, err)
	}

	// 明文变化：自动按加密方向重算，新随机 nonce 产生不同密文。
	a.cryptoAesIn.Set("hello2")
	a.scheduleAES()
	waitCryptoAuto(t, done)
	cipher2 := a.cryptoAesOut.Peek()
	if cipher2 == "" || cipher2 == cipher1 || a.cryptoAesMode.Peek() != "encrypt" || a.cryptoAesErr.Peek() != "" {
		t.Fatalf("auto re-encrypt: out=%q same=%v err=%q", cipher2, cipher2 == cipher1, a.cryptoAesErr.Peek())
	}
	if plain, err := cryptox.DecryptGCM("pw", cipher2); err != nil || plain != "hello2" {
		t.Fatalf("auto re-encrypt round-trip: plain=%q err=%v", plain, err)
	}

	// 口令变化：自动用新口令重加密。
	a.cryptoPass.Set("pw2")
	a.scheduleAES()
	waitCryptoAuto(t, done)
	cipher3 := a.cryptoAesOut.Peek()
	if cipher3 == "" || cipher3 == cipher2 || a.cryptoAesErr.Peek() != "" {
		t.Fatalf("auto re-encrypt on pass change: out=%q", cipher3)
	}
	if plain, err := cryptox.DecryptGCM("pw2", cipher3); err != nil || plain != "hello2" {
		t.Fatalf("re-encrypt with new pass: plain=%q err=%v", plain, err)
	}
	if len(a.history) != 0 {
		t.Fatalf("auto AES wrote history: %d", len(a.history))
	}

	// 显式解密成功后，修改错误口令自动解密失败，改回正确口令自动恢复。
	a.cryptoAesIn.Set(cipher3)
	a.runAES("decrypt")
	if a.cryptoAesOut.Peek() != "hello2" || a.cryptoAesErr.Peek() != "" || a.cryptoAesMode.Peek() != "decrypt" {
		t.Fatalf("explicit decrypt: out=%q err=%q mode=%q", a.cryptoAesOut.Peek(), a.cryptoAesErr.Peek(), a.cryptoAesMode.Peek())
	}
	a.cryptoPass.Set("wrong")
	a.scheduleAES()
	waitCryptoAuto(t, done)
	if a.cryptoAesOut.Peek() != "" || a.cryptoAesErr.Peek() == "" || a.cryptoAesMode.Peek() != "decrypt" {
		t.Fatalf("auto decrypt wrong pass: out=%q err=%q mode=%q", a.cryptoAesOut.Peek(), a.cryptoAesErr.Peek(), a.cryptoAesMode.Peek())
	}
	a.cryptoPass.Set("pw2")
	a.scheduleAES()
	waitCryptoAuto(t, done)
	if a.cryptoAesOut.Peek() != "hello2" || a.cryptoAesErr.Peek() != "" {
		t.Fatalf("auto decrypt recover: out=%q err=%q", a.cryptoAesOut.Peek(), a.cryptoAesErr.Peek())
	}

	// 大输入暂停并清结果 / 错误，显式按钮仍运行（无效密文给出解密失败）。
	a.cryptoAesIn.Set(strings.Repeat("A", cryptoAutoMaxBytes+1))
	a.scheduleAES()
	if !a.cryptoAesPaused.Peek() || a.cryptoAesOut.Peek() != "" || a.cryptoAesErr.Peek() != "" || a.cryptoAesMode.Peek() != "decrypt" {
		t.Fatalf("large AES pause: paused=%v out=%q err=%q mode=%q", a.cryptoAesPaused.Peek(), a.cryptoAesOut.Peek(), a.cryptoAesErr.Peek(), a.cryptoAesMode.Peek())
	}
	a.runAES("decrypt")
	if a.cryptoAesPaused.Peek() || a.cryptoAesErr.Peek() == "" || a.cryptoAesOut.Peek() != "" {
		t.Fatalf("explicit decrypt while paused: paused=%v err=%q out=%q", a.cryptoAesPaused.Peek(), a.cryptoAesErr.Peek(), a.cryptoAesOut.Peek())
	}
	a.cryptoAesIn.Set(cipher3)
	a.runAES("decrypt")
	if a.cryptoAesOut.Peek() != "hello2" || a.cryptoAesErr.Peek() != "" {
		t.Fatalf("recover after large input: out=%q err=%q", a.cryptoAesOut.Peek(), a.cryptoAesErr.Peek())
	}

	// 用作输入：回填结果、清空结果 / 当前方向，之后不会自动重复旧方向。
	a.applyAESResult()
	if a.cryptoAesIn.Peek() != "hello2" || a.cryptoAesOut.Peek() != "" || a.cryptoAesErr.Peek() != "" || a.cryptoAesMode.Peek() != "" || a.cryptoAesPaused.Peek() {
		t.Fatalf("apply AES result: in=%q out=%q mode=%q", a.cryptoAesIn.Peek(), a.cryptoAesOut.Peek(), a.cryptoAesMode.Peek())
	}
	a.cryptoAesIn.Set("hello3")
	a.scheduleAES()
	waitCryptoAuto(t, done)
	if a.cryptoAesOut.Peek() != "" {
		t.Fatalf("applied input should not rerun old direction: out=%q", a.cryptoAesOut.Peek())
	}
	a.runAES("encrypt")
	cipher4 := a.cryptoAesOut.Peek()
	if cipher4 == "" {
		t.Fatal("encrypt after apply produced no output")
	}
	a.applyAESResult()
	if a.cryptoAesIn.Peek() != cipher4 || a.cryptoAesMode.Peek() != "" {
		t.Fatalf("apply ciphertext: in=%q mode=%q", a.cryptoAesIn.Peek(), a.cryptoAesMode.Peek())
	}
	a.runAES("decrypt")
	if a.cryptoAesOut.Peek() != "hello3" || a.cryptoAesErr.Peek() != "" {
		t.Fatalf("decrypt applied ciphertext: out=%q err=%q", a.cryptoAesOut.Peek(), a.cryptoAesErr.Peek())
	}

	// 清空取消待执行任务并复位全部 AES 状态。
	a.cryptoAesIn.Set("pending")
	a.cryptoAesMode.Set("encrypt")
	a.scheduleAES()
	a.clearAES()
	waitCryptoAuto(t, done)
	if a.cryptoPass.Peek() != "" || a.cryptoAesIn.Peek() != "" || a.cryptoAesOut.Peek() != "" || a.cryptoAesErr.Peek() != "" ||
		a.cryptoAesMode.Peek() != "" || a.cryptoAesPaused.Peek() {
		t.Fatalf("clearAES leaked state: pass=%q in=%q out=%q mode=%q", a.cryptoPass.Peek(), a.cryptoAesIn.Peek(), a.cryptoAesOut.Peek(), a.cryptoAesMode.Peek())
	}
}

func TestCryptoOpenWithClearsHMACKeyAndResult(t *testing.T) {
	oldHook := postUIHook
	done := make(chan struct{}, 2)
	postUIHook = func(fn func()) {
		fn()
		done <- struct{}{}
	}
	defer func() { postUIHook = oldHook }()

	a := NewApp("ux-test")
	a.cryptoHmacKey.Set("old-key")
	a.cryptoHmacMsg.Set("old-message")
	a.runHMAC()
	if a.cryptoHmacOut.Peek() == "" {
		t.Fatal("HMAC setup failed")
	}
	a.openWith("crypto", "fresh-message")
	if a.selected.Peek() != "crypto" || a.cryptoHmacKey.Peek() != "" || a.cryptoHmacMsg.Peek() != "fresh-message" {
		t.Fatalf("openWith crypto state: selected=%q key=%q msg=%q", a.selected.Peek(), a.cryptoHmacKey.Peek(), a.cryptoHmacMsg.Peek())
	}
	if a.cryptoHmacOut.Peek() != "" || a.cryptoHmacHex.Peek() != "" || a.cryptoHmacB64.Peek() != "" || a.cryptoHmacErr.Peek() != "" || a.cryptoHmacPaused.Peek() {
		t.Fatalf("openWith crypto leaked result: out=%q hex=%q", a.cryptoHmacOut.Peek(), a.cryptoHmacHex.Peek())
	}
	a.cryptoHmacKey.Set("new-key")
	a.scheduleHMAC()
	waitCryptoAuto(t, done)
	if a.cryptoHmacHex.Peek() == "" || a.cryptoHmacOut.Peek() == "" || a.cryptoHmacErr.Peek() != "" {
		t.Fatalf("HMAC after fresh key: hex=%q err=%q", a.cryptoHmacHex.Peek(), a.cryptoHmacErr.Peek())
	}
}
