//go:build !js

package ui

import (
	"errors"
	"strings"
	"testing"

	mygo "github.com/egoist/mygo"
	mgo "github.com/egoist/mygo/ui"

	"github.com/lishuangquan1987/tol/internal/i18n"
	"github.com/lishuangquan1987/tol/internal/platform"
)

func TestSettingsPageShowsAutostartCheckbox(t *testing.T) {
	setupTempHomeAppData(t)
	a := NewApp("ux-test")
	a.lang.Set(i18n.ZhHans)
	tt := mgo.NewTester(a.View, 1440, 1000)
	defer tt.Close()
	a.selected.Set("settings")
	tt.Frame()
	texts := strings.Join(tt.Texts(), " | ")
	if !strings.Contains(texts, "开机启动") || !strings.Contains(texts, "登录系统后自动启动 TOL") {
		t.Fatalf("settings page missing autostart option: %s", texts)
	}
}

func TestSettingsAutostartCheckboxClick(t *testing.T) {
	setupTempHomeAppData(t)
	oldSet := setAutostart
	defer func() { setAutostart = oldSet }()
	var calls []bool
	setAutostart = func(enabled bool) error {
		calls = append(calls, enabled)
		return nil
	}
	a := NewApp("ux-test")
	a.lang.Set(i18n.ZhHans)
	// 设置页顶部多了「外观」卡片后开机启动卡片落到 1000 高度之下；Tester 的点击要求元素可达，
	// 用更高的视口让真实用户滚动后能点到的项在测试里也可点。
	tt := mgo.NewTester(a.View, 1440, 2000)
	defer tt.Close()
	a.selected.Set("settings")
	tt.Frame()
	if err := tt.Click("登录系统后自动启动 TOL"); err != nil {
		t.Fatalf("click autostart checkbox: %v", err)
	}
	tt.Frame()
	if len(calls) != 1 || !calls[0] || !a.autostart.Peek() {
		t.Fatalf("autostart checkbox enable: calls=%v enabled=%v err=%q", calls, a.autostart.Peek(), a.autostartErr.Peek())
	}
	if err := tt.Click("登录系统后自动启动 TOL"); err != nil {
		t.Fatalf("second click autostart checkbox: %v", err)
	}
	tt.Frame()
	if len(calls) != 2 || calls[1] || a.autostart.Peek() {
		t.Fatalf("autostart checkbox disable: calls=%v enabled=%v err=%q", calls, a.autostart.Peek(), a.autostartErr.Peek())
	}
}

// 登记到临时构建目录（go run 产物 / 系统 Temp）时设置页要提示开机启动会无效。
func TestAutostartLooksTemporary(t *testing.T) {
	for _, c := range []struct {
		cmd  string
		want bool
	}{
		{`"C:\Users\me\AppData\Local\Temp\go-build123\b001\exe\tol.exe"`, true},
		{`"C:\Users\me\AppData\Local\Temp\tol.exe"`, true},
		{`/tmp/go-build/b001/exe/tol`, true},
		{`"E:\Project2026\tol\dist\desktop\windows-amd64\TOL.exe"`, false},
		{`/home/me/.local/bin/tol`, false},
	} {
		if got := autostartLooksTemporary(c.cmd); got != c.want {
			t.Errorf("autostartLooksTemporary(%q) = %v, want %v", c.cmd, got, c.want)
		}
	}
}

func TestAutostartTogglePersistsAndRevertsOnFailure(t *testing.T) {
	setupTempHomeAppData(t)
	oldSet := setAutostart
	defer func() { setAutostart = oldSet }()
	var calls []bool
	fail := false
	setAutostart = func(enabled bool) error {
		calls = append(calls, enabled)
		if fail {
			return errors.New("registry denied")
		}
		return nil
	}
	a := NewApp("ux-test")
	a.lang.Set(i18n.ZhHans)
	if a.autostart.Peek() || a.autostartErr.Peek() != "" {
		t.Fatalf("default state: enabled=%v err=%q", a.autostart.Peek(), a.autostartErr.Peek())
	}
	a.autostart.Set(true)
	a.applyAutostart(true)
	if len(calls) != 1 || !calls[0] || !a.autostart.Peek() || a.autostartErr.Peek() != "" {
		t.Fatalf("enable: calls=%v enabled=%v err=%q", calls, a.autostart.Peek(), a.autostartErr.Peek())
	}
	if v, _ := platform.StoreGet("autostart.enabled"); v != "true" {
		t.Fatalf("stored autostart.enabled = %q, want true", v)
	}

	fail = true
	a.autostart.Set(false)
	a.applyAutostart(false)
	if len(calls) != 2 || calls[1] || !a.autostart.Peek() || a.autostartErrRaw == nil || !strings.Contains(a.autostartErr.Peek(), "无法更新开机启动设置") {
		t.Fatalf("failed disable: calls=%v enabled=%v err=%q", calls, a.autostart.Peek(), a.autostartErr.Peek())
	}
	if v, _ := platform.StoreGet("autostart.enabled"); v != "true" {
		t.Fatalf("failed disable must keep stored true, got %q", v)
	}
	a.lang.Set(i18n.En)
	a.refreshDesktopUI()
	if !strings.Contains(a.autostartErr.Peek(), "Could not update") {
		t.Fatalf("autostart error was not retranslated: %q", a.autostartErr.Peek())
	}

	fail = false
	a.autostart.Set(false)
	a.applyAutostart(false)
	if len(calls) != 3 || calls[2] || a.autostart.Peek() || a.autostartErr.Peek() != "" || a.autostartErrRaw != nil {
		t.Fatalf("successful disable: calls=%v enabled=%v err=%q", calls, a.autostart.Peek(), a.autostartErr.Peek())
	}
	if v, _ := platform.StoreGet("autostart.enabled"); v != "false" {
		t.Fatalf("stored autostart.enabled = %q, want false", v)
	}
}

func TestAutostartStartupSyncRepairsAndResetsOnFailure(t *testing.T) {
	setupTempHomeAppData(t)
	oldSet := setAutostart
	defer func() { setAutostart = oldSet }()
	var calls []bool
	var fail error
	setAutostart = func(enabled bool) error {
		calls = append(calls, enabled)
		return fail
	}
	if err := platform.StoreSet("autostart.enabled", "true"); err != nil {
		t.Fatal(err)
	}
	a := NewApp("ux-test")
	a.lang.Set(i18n.ZhHans)
	if !a.autostart.Peek() {
		t.Fatal("saved enabled preference not loaded")
	}
	a.syncAutostartOnStartup()
	if len(calls) != 1 || !calls[0] || !a.autostart.Peek() || a.autostartErr.Peek() != "" {
		t.Fatalf("startup sync: calls=%v enabled=%v err=%q", calls, a.autostart.Peek(), a.autostartErr.Peek())
	}

	// 模拟偏好仍为 true 但这次写入失败：关掉开关、写回 false 并保留可重译错误。
	fail = errors.New("permission denied")
	a.autostart.Set(true)
	a.syncAutostartOnStartup()
	if len(calls) != 2 || a.autostart.Peek() || a.autostartErrRaw == nil {
		t.Fatalf("failed startup sync: calls=%v enabled=%v err=%q", calls, a.autostart.Peek(), a.autostartErr.Peek())
	}
	if v, _ := platform.StoreGet("autostart.enabled"); v != "false" {
		t.Fatalf("failed startup sync left stored true: %q", v)
	}
}

func TestResetAllSettingsDisablesAutostartAndHonorsFailure(t *testing.T) {
	setupTempHomeAppData(t)
	oldSet, oldReg, oldUnreg := setAutostart, registerGlobalHotkey, unregisterGlobalHotkey
	defer func() { setAutostart, registerGlobalHotkey, unregisterGlobalHotkey = oldSet, oldReg, oldUnreg }()
	registerGlobalHotkey = func(string, mygo.GlobalShortcutOptions, func()) error { return nil }
	unregisterGlobalHotkey = func(string) {}
	var calls []bool
	var fail error
	setAutostart = func(enabled bool) error {
		calls = append(calls, enabled)
		return fail
	}
	a := NewApp("ux-test")
	a.lang.Set(i18n.ZhHans)
	a.autostart.Set(true)
	if err := platform.StoreSet("autostart.enabled", "true"); err != nil {
		t.Fatal(err)
	}
	a.resetAllSettings()
	if len(calls) != 1 || calls[0] || a.autostart.Peek() || !a.settingsResetDone.Peek() {
		t.Fatalf("reset autostart: calls=%v enabled=%v done=%v err=%q", calls, a.autostart.Peek(), a.settingsResetDone.Peek(), a.autostartErr.Peek())
	}
	a.autostart.Set(true)
	_ = platform.StoreSet("autostart.enabled", "true")
	fail = errors.New("denied")
	a.resetAllSettings()
	if a.settingsResetDone.Peek() || !a.autostart.Peek() || a.autostartErr.Peek() == "" {
		t.Fatalf("reset failure should not report success: done=%v enabled=%v err=%q", a.settingsResetDone.Peek(), a.autostart.Peek(), a.autostartErr.Peek())
	}
	if v, _ := platform.StoreGet("autostart.enabled"); v != "true" {
		t.Fatalf("failed reset should keep stored true, got %q", v)
	}
}
