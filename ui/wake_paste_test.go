package ui

import (
	"testing"
	"time"

	"github.com/lishuangquan1987/tol/internal/i18n"
	"github.com/lishuangquan1987/tol/internal/tools/detect"
)

// 按唤醒热键：首页为空且剪贴板有文本时自动填入并识别；输入非空、TOL 自己刚复制、
// 开关关闭、剪贴板为空四种情况都不动输入框。
func TestWakeFromHotkeyRecognizesClipboard(t *testing.T) {
	a := NewApp("ux-test")
	a.lang.Set(i18n.ZhHans)
	a.selected.Set(pageHome)
	// 无窗口环境下让防抖回调同步执行（生产走引擎计时器 + 主线程）。
	oldHook := postUIHook
	postUIHook = func(fn func()) { fn() }
	defer func() { postUIHook = oldHook }()
	oldRead := readClipboardText
	defer func() { readClipboardText = oldRead }()
	readClipboardText = func() string { return "1700028800" }

	if !a.wakePaste.Peek() {
		t.Fatal("wake paste should default to on")
	}
	a.wakeFromHotkey()
	if a.homeIn.Peek() != "1700028800" {
		t.Fatalf("wake should fill the clipboard text into the empty home input: %q", a.homeIn.Peek())
	}
	// 180 ms 防抖后自动识别为时间戳。
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) && (!a.homeAnalyzed || a.homeDetect.Kind != detect.KindTimestamp) {
		time.Sleep(20 * time.Millisecond)
	}
	if a.homeDetect.Kind != detect.KindTimestamp {
		t.Fatalf("wake should trigger detection: %+v", a.homeDetect)
	}

	// 已有内容不覆盖。
	a.homeIn.Set("keep me")
	a.wakeFromHotkey()
	if a.homeIn.Peek() != "keep me" {
		t.Fatalf("wake must not overwrite existing input: %q", a.homeIn.Peek())
	}

	// TOL 自己刚复制的内容（如密码箱密码）不自动填入（copyText 会弹需要窗口的提示，
	// 单测直接写它更新的时间戳）。
	a.homeIn.Set("")
	a.lastCopyAt = time.Now()
	a.wakeFromHotkey()
	if a.homeIn.Peek() != "" {
		t.Fatalf("wake must not paste text TOL itself just copied: %q", a.homeIn.Peek())
	}

	// 开关关闭时不读剪贴板。
	a.lastCopyAt = time.Time{}
	a.wakePaste.Set(false)
	a.wakeFromHotkey()
	if a.homeIn.Peek() != "" {
		t.Fatalf("wake must respect the switch: %q", a.homeIn.Peek())
	}

	// 空白剪贴板不填。
	a.wakePaste.Set(true)
	readClipboardText = func() string { return "   \n" }
	a.wakeFromHotkey()
	if a.homeIn.Peek() != "" {
		t.Fatalf("blank clipboard must not be pasted: %q", a.homeIn.Peek())
	}
	// 不在首页时不填。
	a.selected.Set("json")
	readClipboardText = func() string { return "{\"a\":1}" }
	a.wakeFromHotkey()
	if a.homeIn.Peek() != "" || a.jsonIn.Peek() != "" {
		t.Fatalf("wake must only fill the home input: home=%q json=%q", a.homeIn.Peek(), a.jsonIn.Peek())
	}
}
