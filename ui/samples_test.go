package ui

import (
	"strings"
	"testing"
	"time"

	"github.com/lishuangquan1987/tol/internal/i18n"
)

// 首次进入不再是空表单：HMAC / AES / 雪花 ID / MD5 反查的「填入示例」都能立刻出结果，
// 反查示例用内置字典能命中的弱口令。
func TestSampleButtonsProduceResults(t *testing.T) {
	a := NewApp("ux-test")
	a.lang.Set(i18n.ZhHans)
	a.suppressHis = true
	// 反查在后台 goroutine 里跑，结果经 postUI 回主线程；无窗口时让它同步执行。
	oldHook := postUIHook
	postUIHook = func(fn func()) { fn() }
	defer func() { postUIHook = oldHook }()

	a.fillHMACSample()
	if a.cryptoHmacHex.Peek() == "" || a.cryptoHmacB64.Peek() == "" || a.cryptoHmacErr.Peek() != "" {
		t.Fatalf("HMAC sample: hex=%q b64=%q err=%q", a.cryptoHmacHex.Peek(), a.cryptoHmacB64.Peek(), a.cryptoHmacErr.Peek())
	}
	a.fillAESSample()
	if !strings.HasSuffix(a.cryptoAesOut.Peek(), "=") && a.cryptoAesOut.Peek() == "" || a.cryptoAesErr.Peek() != "" {
		t.Fatalf("AES sample should produce Base64 ciphertext: out=%q err=%q", a.cryptoAesOut.Peek(), a.cryptoAesErr.Peek())
	}
	a.fillSnowSample()
	if !strings.Contains(a.snowOut.Peek(), "20") {
		t.Fatalf("snowflake sample should decode to a recent time: %q", a.snowOut.Peek())
	}
	a.fillCrackSample()
	if a.crackIn.Peek() != crackSampleMD5 {
		t.Fatalf("crack sample input = %q", a.crackIn.Peek())
	}
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) && (a.crackRunning.Peek() || a.crackOut.Peek() == "") {
		time.Sleep(30 * time.Millisecond)
	}
	if !strings.Contains(a.crackOut.Peek(), "123456") {
		t.Fatalf("crack sample should recover 123456 from the built-in dictionary: out=%q err=%q", a.crackOut.Peek(), a.crackErr.Peek())
	}
}
