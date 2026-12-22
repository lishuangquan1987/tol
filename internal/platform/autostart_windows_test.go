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
