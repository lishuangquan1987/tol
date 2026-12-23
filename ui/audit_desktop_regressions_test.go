//go:build !js

package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	mygo "github.com/egoist/mygo"
	mgo "github.com/egoist/mygo/ui"

	"github.com/lishuangquan1987/tol/internal/i18n"
)

func mustShotShortcut(t *testing.T, acc string) mgo.KeyShortcut {
	t.Helper()
	k, err := mgo.ParseKeyShortcut(acc)
	if err != nil || k.IsZero() {
		t.Fatalf("parse shortcut %q: %+v err=%v", acc, k, err)
	}
	return k
}

func TestAuditHomeFileDropSchedulesDetectionAndPause(t *testing.T) {
	setupTempHomeAppData(t)
	oldHook := postUIHook
	postUIHook = func(fn func()) { fn() }
	defer func() { postUIHook = oldHook }()

	a := NewApp("ux-test")
	a.lang.Set(i18n.ZhHans)
	a.selected.Set("json")
	content := `{"hello":"drop"}`
	path := filepath.Join(t.TempDir(), "drop.json")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	a.handleFileDrop(path)
	if a.selected.Peek() != "home" || a.homeIn.Peek() != content {
		t.Fatalf("file drop apply: selected=%q inputLen=%d", a.selected.Peek(), len(a.homeIn.Peek()))
	}
	waitAudit(t, "file drop home detection", func() bool {
		return a.homeAnalyzed && len(a.homeViewList) > 0
	})
	if a.homeAutoPaused.Peek() {
		t.Fatal("small dropped file should not pause home detection")
	}

	large := strings.Repeat("a", homeAutoMaxBytes+1024)
	largePath := filepath.Join(t.TempDir(), "large.txt")
	if err := os.WriteFile(largePath, []byte(large), 0o600); err != nil {
		t.Fatal(err)
	}
	a.handleFileDrop(largePath)
	if a.homeIn.Peek() != large || !a.homeAutoPaused.Peek() || a.homeAnalyzed {
		t.Fatalf("large dropped file should pause analysis: len=%d paused=%v analyzed=%v", len(a.homeIn.Peek()), a.homeAutoPaused.Peek(), a.homeAnalyzed)
	}
}

func TestAuditSettingsResetOnlyReportsSuccessWhenRegistrationWorks(t *testing.T) {
	setupTempHomeAppData(t)
	oldReg, oldUnreg := registerGlobalHotkey, unregisterGlobalHotkey
	oldSetAutostart := setAutostart
	defer func() {
		registerGlobalHotkey = oldReg
		unregisterGlobalHotkey = oldUnreg
		setAutostart = oldSetAutostart
	}()
	unregisterGlobalHotkey = func(acc string) {}
	// resetAllSettings 可能关闭开机启动：桩掉，避免动到用户真实注册表。
	setAutostart = func(bool) error { return nil }
	shotAcc := mustShotShortcut(t, defaultShotHotkey).Accelerator()
	registerGlobalHotkey = func(acc string, opts mygo.GlobalShortcutOptions, fn func()) error {
		if acc == shotAcc {
			return errString("default shortcut busy")
		}
		return nil
	}

	a := NewApp("ux-test")
	a.lang.Set(i18n.ZhHans)
	a.loadHotkeySettings()
	a.resetAllSettings()
	if a.settingsResetDone.Peek() || a.shotKeyErr.Peek() == "" {
		t.Fatalf("reset with failed registration must not show success: done=%v shotErr=%q wakeErr=%q", a.settingsResetDone.Peek(), a.shotKeyErr.Peek(), a.wakeKeyErr.Peek())
	}

	registerGlobalHotkey = func(acc string, opts mygo.GlobalShortcutOptions, fn func()) error { return nil }
	a.resetAllSettings()
	if !a.settingsResetDone.Peek() || a.shotKeyErr.Peek() != "" || a.wakeKeyErr.Peek() != "" {
		t.Fatalf("successful reset should show success: done=%v shotErr=%q wakeErr=%q", a.settingsResetDone.Peek(), a.shotKeyErr.Peek(), a.wakeKeyErr.Peek())
	}

	// 用户随后修改快捷键 / 托盘选项：旧的“已恢复默认”提示必须消失。
	newKey := mustShotShortcut(t, "CmdOrCtrl+Alt+Shift+F12")
	a.onHotkeySignal("shot", newKey)
	if a.settingsResetDone.Peek() {
		t.Fatal("success alert must clear after user changes a hotkey")
	}
	// 恢复默认快捷键写回临时偏好，避免影响同一测试进程中后续设置用例的基线。
	a.resetAllSettings()
	a.settingsResetDone.Set(false)
}

func TestAuditVaultSearchKeepsFocusWhenCancellingDelete(t *testing.T) {
	setupTempVaultConfig(t)
	a := NewApp("ux-test")
	a.lang.Set(i18n.ZhHans)
	a.dark.Set(false)
	tt := mgo.NewTester(a.View, 1440, 1000)
	defer tt.Close()
	a.selected.Set("vault")
	a.vaultNewPass.Set("MasterPass1!")
	a.vaultNewPass2.Set("MasterPass1!")
	a.vaultCreate()
	if !a.vaultUnlocked {
		t.Fatalf("vault create failed: %q", a.vaultErr.Peek())
	}
	a.vaultOpenForm("")
	a.vaultFTitle.Set("GitHub")
	a.vaultFUser.Set("me@example.com")
	a.vaultFPass.Set("EntryPass1!")
	a.vaultSaveEntry()
	if len(a.vaultEntries) != 1 {
		t.Fatalf("vault entry setup failed: %d %q", len(a.vaultEntries), a.vaultErr.Peek())
	}
	id := a.vaultEntries[0].ID
	tt.Frame()
	a.vaultAskDelete(id)
	tt.Frame()
	if !strings.Contains(strings.Join(tt.Texts(), " | "), "确认删除「GitHub」") {
		t.Fatalf("delete confirmation missing: %s", strings.Join(tt.Texts(), " | "))
	}
	if err := tt.Focus("密码箱搜索"); err != nil {
		t.Fatalf("focus vault search: %v", err)
	}
	tt.Type("ab")
	tt.Frame()
	if a.vaultSearch.Peek() != "ab" || !tt.Focused("密码箱搜索") {
		t.Fatalf("search lost focus/caret while cancelling delete: search=%q focused=%v", a.vaultSearch.Peek(), tt.Focused("密码箱搜索"))
	}
	if a.vaultDeleteID != "" || strings.Contains(strings.Join(tt.Texts(), " | "), "确认删除「GitHub」") {
		t.Fatalf("typing in search should cancel pending delete: pending=%q", a.vaultDeleteID)
	}
}
