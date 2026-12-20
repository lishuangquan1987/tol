package ui

import (
	"strings"
	"testing"
	"time"

	mgo "github.com/egoist/mygo/ui"

	"github.com/lishuangquan1987/tol/internal/i18n"
	"github.com/lishuangquan1987/tol/internal/tools/hashx"
)

func newHashTestApp() *App {
	return &App{
		lang:           mgo.NewSignal(i18n.ZhHans),
		hashIn:         mgo.NewSignal(""),
		hashOut:        mgo.NewSignal(""),
		hashRev:        mgo.NewSignal(0),
		hashAutoPaused: mgo.NewSignal(false),
		uuidOut:        mgo.NewSignal(""),
		pwLen:          mgo.NewSignal(float64(16)),
		pwUpper:        mgo.NewSignal(true),
		pwLower:        mgo.NewSignal(true),
		pwDigit:        mgo.NewSignal(true),
		pwSym:          mgo.NewSignal(true),
		pwNoAmb:        mgo.NewSignal(false),
		pwOut:          mgo.NewSignal(""),
		pwScore:        mgo.NewSignal(""),
		pwErr:          mgo.NewSignal(""),
		historyRev:     mgo.NewSignal(0),
		suppressHis:    true,
	}
}

func waitHashAuto(t *testing.T, done <-chan struct{}) {
	t.Helper()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("scheduled hash/password run did not complete within 2s")
	}
}

func TestHashAutoRunAndPauseResume(t *testing.T) {
	oldHook := postUIHook
	done := make(chan struct{}, 4)
	postUIHook = func(fn func()) {
		fn()
		done <- struct{}{}
	}
	defer func() { postUIHook = oldHook }()

	a := newHashTestApp()
	a.suppressHis = false
	a.hashIn.Set("hello")
	a.scheduleHash()
	waitHashAuto(t, done)
	if len(a.hashItems) != 5 || !strings.Contains(a.hashOut.Peek(), "5d41402abc4b2a76b9719d911017c592") ||
		!strings.Contains(a.hashOut.Peek(), "2cf24dba5fb0a30e26e83b2ac5b9e29e1b161e5c1fa7425e73043362938b9824") {
		t.Fatalf("auto hash output = %q, items=%d", a.hashOut.Peek(), len(a.hashItems))
	}
	if len(a.history) != 0 {
		t.Fatalf("automatic hash wrote history: %d", len(a.history))
	}

	a.hashIn.Set(strings.Repeat("a", hashAutoMaxBytes+1))
	a.scheduleHash()
	if !a.hashAutoPaused.Peek() || a.hashOut.Peek() != "" || len(a.hashItems) != 0 {
		t.Fatalf("large input pause: paused=%v out=%q items=%d", a.hashAutoPaused.Peek(), a.hashOut.Peek(), len(a.hashItems))
	}
	a.hashIn.Set("a")
	a.scheduleHash()
	waitHashAuto(t, done)
	if a.hashAutoPaused.Peek() || a.hashOut.Peek() == "" {
		t.Fatalf("resume after shrinking: paused=%v out=%q", a.hashAutoPaused.Peek(), a.hashOut.Peek())
	}
	a.hashIn.Set("")
	a.scheduleHash()
	waitHashAuto(t, done)
	if a.hashOut.Peek() != "" || len(a.hashItems) != 0 {
		t.Fatal("empty hash input after debounce should clear result")
	}
}

func TestHashClearCancelsPending(t *testing.T) {
	oldHook := postUIHook
	done := make(chan struct{}, 2)
	postUIHook = func(fn func()) {
		fn()
		done <- struct{}{}
	}
	defer func() { postUIHook = oldHook }()

	a := newHashTestApp()
	a.hashIn.Set("pending")
	a.scheduleHash()
	a.clearHash()
	waitHashAuto(t, done)
	if a.hashIn.Peek() != "" || a.hashOut.Peek() != "" || len(a.hashItems) != 0 || a.hashAutoPaused.Peek() {
		t.Fatalf("clear leaked hash state: in=%q out=%q items=%d paused=%v", a.hashIn.Peek(), a.hashOut.Peek(), len(a.hashItems), a.hashAutoPaused.Peek())
	}
}

func TestPasswordAutoRegeneratesOnOptionChanges(t *testing.T) {
	oldHook := postUIHook
	done := make(chan struct{}, 6)
	postUIHook = func(fn func()) {
		fn()
		done <- struct{}{}
	}
	defer func() { postUIHook = oldHook }()

	a := newHashTestApp()
	a.runPassword()
	first := a.pwOut.Peek()
	if len(first) != 16 || a.pwScore.Peek() == "" || a.pwErr.Peek() != "" {
		t.Fatalf("initial password = %q score=%q err=%q", first, a.pwScore.Peek(), a.pwErr.Peek())
	}
	a.pwLen.Set(32)
	a.schedulePassword()
	waitHashAuto(t, done)
	if len(a.pwOut.Peek()) != 32 || a.pwOut.Peek() == first {
		t.Fatalf("length change auto password = %q (old %q)", a.pwOut.Peek(), first)
	}
	a.pwSym.Set(false)
	a.schedulePassword()
	waitHashAuto(t, done)
	for _, r := range a.pwOut.Peek() {
		if strings.ContainsRune("!@#$%^&*()-_=+[]{};:,.?/", r) {
			t.Fatalf("symbols still generated after opt-out: %q", a.pwOut.Peek())
		}
	}
	// 全部字符集取消：自动显示错误并清空旧密码；重新勾选后自动恢复。
	a.pwUpper.Set(false)
	a.pwLower.Set(false)
	a.pwDigit.Set(false)
	a.schedulePassword()
	waitHashAuto(t, done)
	if a.pwErr.Peek() == "" || a.pwOut.Peek() != "" || a.pwScore.Peek() != "" {
		t.Fatalf("no charset auto state: err=%q out=%q score=%q", a.pwErr.Peek(), a.pwOut.Peek(), a.pwScore.Peek())
	}
	a.pwLower.Set(true)
	a.schedulePassword()
	waitHashAuto(t, done)
	if a.pwErr.Peek() != "" || len(a.pwOut.Peek()) != 32 || a.pwScore.Peek() == "" {
		t.Fatalf("recover after charset selected: err=%q out=%q score=%q", a.pwErr.Peek(), a.pwOut.Peek(), a.pwScore.Peek())
	}
}

func TestEnsurePasswordAndLanguageSwitchDoesNotRegenerate(t *testing.T) {
	oldHook := postUIHook
	done := make(chan struct{}, 2)
	postUIHook = func(fn func()) {
		fn()
		done <- struct{}{}
	}
	defer func() { postUIHook = oldHook }()

	a := newHashTestApp()
	a.ensurePassword()
	first := a.pwOut.Peek()
	if len(first) != 16 || a.pwScore.Peek() == "" {
		t.Fatalf("ensurePassword = %q score=%q", first, a.pwScore.Peek())
	}
	// 修改长度触发自动重生成，但在防抖到期前切换语言：必须取消，不得替换密码。
	a.pwLen.Set(24)
	a.schedulePassword()
	a.lang.Set(i18n.En)
	a.refreshPasswordTexts()
	waitHashAuto(t, done)
	if a.pwOut.Peek() != first {
		t.Fatalf("language switch regenerated password: %q -> %q", first, a.pwOut.Peek())
	}
}

func TestHashManualRunCancelsPendingAuto(t *testing.T) {
	oldHook := postUIHook
	done := make(chan struct{}, 2)
	postUIHook = func(fn func()) {
		fn()
		done <- struct{}{}
	}
	defer func() { postUIHook = oldHook }()

	a := newHashTestApp()
	a.hashIn.Set("pending")
	a.scheduleHash()
	a.hashIn.Set("manual")
	a.runHash()
	manualOut := a.hashOut.Peek()
	if manualOut == "" || len(a.hashItems) != 5 {
		t.Fatalf("manual hash produced no result: %q", manualOut)
	}
	waitHashAuto(t, done) // pending timer still fires but must exit at generation check
	if a.hashOut.Peek() != manualOut || len(a.hashItems) != 5 {
		t.Fatalf("stale pending hash overwrote manual result: %q != %q", a.hashOut.Peek(), manualOut)
	}
}

func TestPasswordStrengthKeyConsistency(t *testing.T) {
	for _, pw := range []string{"abc", "password", "Xk9!mP2@qL7#vR4$", "correcthorsebatterystaple"} {
		level, key := hashx.Strength(pw)
		if level < 0 || level > 4 || key == "" {
			t.Fatalf("Strength(%q) = %d %q", pw, level, key)
		}
	}
}

func TestHashOpenWithComputesDigestAndDefaultPassword(t *testing.T) {
	a := NewApp("ux-test")
	a.openWith("hash", "hello")
	if a.selected.Peek() != "hash" {
		t.Fatalf("openWith selected = %q", a.selected.Peek())
	}
	if a.hashIn.Peek() != "hello" || len(a.hashItems) != 5 || !strings.Contains(a.hashOut.Peek(), "5d41402abc4b2a76b9719d911017c592") {
		t.Fatalf("openWith hash result: in=%q items=%d out=%q", a.hashIn.Peek(), len(a.hashItems), a.hashOut.Peek())
	}
	if pw := a.pwOut.Peek(); len(pw) != 16 || a.pwErr.Peek() != "" {
		t.Fatalf("openWith default password = %q err=%q", pw, a.pwErr.Peek())
	}
}
