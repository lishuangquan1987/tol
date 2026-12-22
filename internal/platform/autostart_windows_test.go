//go:build windows

package platform

import (
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	"golang.org/x/sys/windows/registry"
)

func TestAutostartWindowsRunValue(t *testing.T) {
	oldRoot, oldPath, oldExe := autostartRegistryRoot, autostartRegistryPath, autostartExecutable
	defer func() {
		autostartRegistryRoot, autostartRegistryPath, autostartExecutable = oldRoot, oldPath, oldExe
	}()
	exe := `C:\Program Files\TOL\TOL App.exe`
	autostartExecutable = func() (string, error) { return exe, nil }
	keyPath := fmt.Sprintf(`Software\TOLAutostartTest%d%d`, os.Getpid(), time.Now().UnixNano())
	autostartRegistryRoot, autostartRegistryPath = registry.CURRENT_USER, keyPath
	t.Cleanup(func() { _ = registry.DeleteKey(registry.CURRENT_USER, keyPath) })

	if err := SetAutostart(true); err != nil {
		t.Fatalf("enable: %v", err)
	}
	k, err := registry.OpenKey(registry.CURRENT_USER, keyPath, registry.QUERY_VALUE)
	if err != nil {
		t.Fatal(err)
	}
	got, _, err := k.GetStringValue(autostartValueName)
	_ = k.Close()
	if err != nil || got != `"`+exe+`"` {
		t.Fatalf("Run value = %q, %v; want quoted executable", got, err)
	}
	if err := SetAutostart(true); err != nil {
		t.Fatalf("second enable must be idempotent: %v", err)
	}
	if err := SetAutostart(false); err != nil {
		t.Fatalf("disable: %v", err)
	}
	k, err = registry.OpenKey(registry.CURRENT_USER, keyPath, registry.QUERY_VALUE)
	if err == nil {
		_, _, err = k.GetStringValue(autostartValueName)
		_ = k.Close()
	}
	if !errors.Is(err, registry.ErrNotExist) {
		t.Fatalf("Run value still present after disable: %v", err)
	}
	if err := SetAutostart(false); err != nil {
		t.Fatalf("disabling an already absent entry must succeed: %v", err)
	}
}

// 回显用：已登记 / 未登记的 Run 值读取，以及 StartupApproved 的禁用字节判断；全部走临时键，
// 不碰真实 Run / StartupApproved。
func TestAutostartRegisteredAndBlocked(t *testing.T) {
	oldRoot, oldPath, oldExe, oldApproved := autostartRegistryRoot, autostartRegistryPath, autostartExecutable, startupApprovedRunPath
	defer func() {
		autostartRegistryRoot, autostartRegistryPath, autostartExecutable, startupApprovedRunPath = oldRoot, oldPath, oldExe, oldApproved
	}()
	suffix := fmt.Sprintf(`Software\TOLAutostartTest%d%d`, os.Getpid(), time.Now().UnixNano())
	runKey, approvedKey := suffix+`\Run`, suffix+`\Approved`
	autostartRegistryRoot, autostartRegistryPath = registry.CURRENT_USER, runKey
	startupApprovedRunPath = approvedKey
	// Cleanup 用局部变量：defer 会先把全局路径恢复成真实 Run 键，闭包不能引用已恢复的变量。
	t.Cleanup(func() {
		_ = registry.DeleteKey(registry.CURRENT_USER, approvedKey)
		_ = registry.DeleteKey(registry.CURRENT_USER, runKey)
		_ = registry.DeleteKey(registry.CURRENT_USER, suffix)
	})
	autostartExecutable = func() (string, error) { return `C:\Apps\TOL.exe`, nil }

	if cmd, ok := AutostartRegistered(); ok || cmd != "" {
		t.Fatalf("before enabling: registered=%q ok=%v", cmd, ok)
	}
	if AutostartBlocked() {
		t.Fatal("no approval entry must count as not blocked")
	}
	if err := SetAutostart(true); err != nil {
		t.Fatal(err)
	}
	cmd, ok := AutostartRegistered()
	if !ok || cmd != `"C:\Apps\TOL.exe"` {
		t.Fatalf("after enabling: registered=%q ok=%v", cmd, ok)
	}
	k, _, err := registry.CreateKey(registry.CURRENT_USER, approvedKey, registry.SET_VALUE)
	if err != nil {
		t.Fatal(err)
	}
	_ = k.SetBinaryValue(autostartValueName, []byte{2, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0})
	_ = k.Close()
	if AutostartBlocked() {
		t.Fatal("approval byte 02 means enabled")
	}
	k, _, err = registry.CreateKey(registry.CURRENT_USER, approvedKey, registry.SET_VALUE)
	if err != nil {
		t.Fatal(err)
	}
	_ = k.SetBinaryValue(autostartValueName, []byte{3, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0})
	_ = k.Close()
	if !AutostartBlocked() {
		t.Fatal("approval byte 03 means disabled by Startup Apps")
	}
	if err := SetAutostart(false); err != nil {
		t.Fatal(err)
	}
	if _, ok := AutostartRegistered(); ok {
		t.Fatal("after disabling the Run value must be gone")
	}
}
