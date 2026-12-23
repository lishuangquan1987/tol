//go:build !js

package ui

import (
	"strings"
	"testing"

	mygo "github.com/egoist/mygo"
	mgo "github.com/egoist/mygo/ui"

	"github.com/lishuangquan1987/tol/internal/i18n"
	"github.com/lishuangquan1987/tol/internal/platform"
)

func TestSettingsHotkeyStatusResetAndMD5Persistence(t *testing.T) {
	setupTempHomeAppData(t)
	oldReg, oldUnreg := registerGlobalHotkey, unregisterGlobalHotkey
	oldSetAutostart := setAutostart
	defer func() {
		registerGlobalHotkey = oldReg
		unregisterGlobalHotkey = oldUnreg
		setAutostart = oldSetAutostart
	}()
	// resetAllSettings 会尝试关闭开机启动：必须用桩，不能改用户真实的系统登录项。
	setAutostart = func(bool) error { return nil }
	regCalls := []string{}
	unregCalls := []string{}
	registerGlobalHotkey = func(acc string, opts mygo.GlobalShortcutOptions, fn func()) error {
		regCalls = append(regCalls, acc)
		return nil
	}
	unregisterGlobalHotkey = func(acc string) { unregCalls = append(unregCalls, acc) }

	a := NewApp("ux-test")
	a.lang.Set(i18n.ZhHans)
	a.loadHotkeySettings()
	a.applyHotkeys()
	shotAcc := a.shotKeySig.Peek().Accelerator()
	wakeAcc := a.wakeKeySig.Peek().Accelerator()
	if shotAcc == "" || wakeAcc == "" || a.appliedShotAcc != shotAcc || a.appliedWakeAcc != wakeAcc || a.shotKeyErr.Peek() != "" || a.wakeKeyErr.Peek() != "" {
		t.Fatalf("defaults registration: shot=%q applied=%q wake=%q applied=%q err=%q/%q", shotAcc, a.appliedShotAcc, wakeAcc, a.appliedWakeAcc, a.shotKeyErr.Peek(), a.wakeKeyErr.Peek())
	}
	if len(regCalls) != 2 || regCalls[0] != shotAcc || regCalls[1] != wakeAcc {
		t.Fatalf("register calls = %v", regCalls)
	}
	tr := func(key string, args ...any) string { return i18n.T(i18n.ZhHans, key, args...) }
	if got := hotkeyStatusText(a.shotKeySig.Peek(), a.shotKeyErr.Peek() != "", tr); got != tr("settings.hotkey_status_active") {
		t.Fatalf("active status = %q", got)
	}
	if got := hotkeyStatusText(mgo.KeyShortcut{}, false, tr); got != tr("settings.hotkey_status_unbound") {
		t.Fatalf("unbound status = %q", got)
	}
	if got := hotkeyStatusText(a.shotKeySig.Peek(), true, tr); got != tr("settings.hotkey_status_failed") {
		t.Fatalf("failed status = %q", got)
	}

	// 注册失败：错误文案 + failed 状态；另一项成功时仍保留其 applied。
	registerGlobalHotkey = func(acc string, opts mygo.GlobalShortcutOptions, fn func()) error {
		regCalls = append(regCalls, acc)
		if acc == shotAcc {
			return errString("hotkey busy")
		}
		return nil
	}
	a.applyHotkeys()
	if !strings.Contains(a.shotKeyErr.Peek(), "全局快捷键注册失败") || a.appliedShotAcc != "" || a.shotKeyFail == "" || a.appliedWakeAcc != wakeAcc || a.wakeKeyErr.Peek() != "" {
		t.Fatalf("failure apply: shotErr=%q applied=%q wakeApplied=%q wakeErr=%q", a.shotKeyErr.Peek(), a.appliedShotAcc, a.appliedWakeAcc, a.wakeKeyErr.Peek())
	}
	if got := hotkeyStatusText(a.shotKeySig.Peek(), a.shotKeyErr.Peek() != "", tr); got != tr("settings.hotkey_status_failed") {
		t.Fatalf("failed status in App = %q", got)
	}

	// 恢复默认注册 + 修改托盘 / 截图行为与快捷键，再一键恢复默认：三项行为回到开启、快捷键回到默认并重新注册。
	registerGlobalHotkey = func(acc string, opts mygo.GlobalShortcutOptions, fn func()) error {
		regCalls = append(regCalls, acc)
		return nil
	}
	a.applyHotkeys()
	a.trayClose.Set(false)
	a.trayMin.Set(false)
	a.shotHideMain.Set(false)
	_ = platform.StoreSet("tray.close", "false")
	_ = platform.StoreSet("tray.min", "false")
	_ = platform.StoreSet("shot.hideMain", "false")
	a.shotKeySig.Set(mgo.KeyShortcut{})
	a.wakeKeySig.Set(mgo.KeyShortcut{})
	a.md5decryptKey.Set("keep-this-key")
	a.settingsResetDone.Set(false)
	a.resetAllSettings()
	if !a.trayClose.Peek() || !a.trayMin.Peek() || !a.shotHideMain.Peek() || !a.settingsResetDone.Peek() {
		t.Fatalf("reset behavior flags: trayClose=%v trayMin=%v hideMain=%v done=%v", a.trayClose.Peek(), a.trayMin.Peek(), a.shotHideMain.Peek(), a.settingsResetDone.Peek())
	}
	if a.shotKeySig.Peek().Accelerator() != shotAcc || a.wakeKeySig.Peek().Accelerator() != wakeAcc || a.appliedShotAcc != shotAcc || a.appliedWakeAcc != wakeAcc || a.shotKeyErr.Peek() != "" || a.wakeKeyErr.Peek() != "" {
		t.Fatalf("reset hotkeys: shot=%q applied=%q wake=%q applied=%q err=%q/%q", a.shotKeySig.Peek().Accelerator(), a.appliedShotAcc, a.wakeKeySig.Peek().Accelerator(), a.appliedWakeAcc, a.shotKeyErr.Peek(), a.wakeKeyErr.Peek())
	}
	for key, want := range map[string]string{"tray.close": "true", "tray.min": "true", "shot.hideMain": "true"} {
		if got, _ := platform.StoreGet(key); got != want {
			t.Errorf("reset pref %s = %q, want %q", key, got, want)
		}
	}
	if a.md5decryptKey.Peek() != "keep-this-key" {
		t.Fatalf("resetAllSettings must keep MD5 key, got %q", a.md5decryptKey.Peek())
	}
	if len(unregCalls) == 0 {
		t.Fatalf("reset did not unregister previously applied hotkeys before reapplying")
	}
}

type errString string

func (e errString) Error() string { return string(e) }
