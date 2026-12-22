//go:build !js

package platform

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestAutostartBuilders(t *testing.T) {
	if got := windowsAutostartCommand(`C:\Program Files\TOL\tol.exe`); got != `"C:\Program Files\TOL\tol.exe"` {
		t.Fatalf("windowsAutostartCommand = %q", got)
	}
	if got := linuxAutostartPath("/cfg"); got != "/cfg/autostart/tol.desktop" {
		t.Fatalf("linuxAutostartPath = %q", got)
	}
	if got := darwinAutostartPath("/home/u"); got != "/home/u/Library/LaunchAgents/com.tol.app.plist" {
		t.Fatalf("darwinAutostartPath = %q", got)
	}
	exe := `/opt/TOL App/tol$x%y`
	if got := desktopEntryExec(exe); got != `"/opt/TOL App/tol\$x%%y"` {
		t.Fatalf("desktopEntryExec = %q", got)
	}
	entry := linuxAutostartEntry(exe)
	if !strings.Contains(entry, `Exec="/opt/TOL App/tol\$x%%y"`) || !strings.Contains(entry, "Type=Application") || !strings.Contains(entry, "X-GNOME-Autostart-enabled=true") {
		t.Fatalf("linuxAutostartEntry = %q", entry)
	}
	if got := darwinAutostartProgramArgs("/Applications/TOL.app/Contents/MacOS/tol"); strings.Join(got, "|") != "/usr/bin/open|-a|/Applications/TOL.app" {
		t.Fatalf("app bundle args = %v", got)
	}
	if got := darwinAutostartProgramArgs("/usr/local/bin/tol"); strings.Join(got, "|") != "/usr/local/bin/tol" {
		t.Fatalf("plain binary args = %v", got)
	}
	plist := darwinAutostartPlist([]string{"/usr/bin/open", "-a", "/Applications/TOL & Tools.app"})
	if !strings.Contains(plist, "<string>/Applications/TOL &amp; Tools.app</string>") || !strings.Contains(plist, "<key>RunAtLoad</key><true/>") {
		t.Fatalf("plist = %q", plist)
	}
}

func TestWriteAutostartFileAtomic(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "autostart", "tol.desktop")
	if err := writeAutostartFileAtomic(path, []byte("one")); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil || string(data) != "one" {
		t.Fatalf("atomic file = %q, %v", data, err)
	}
	if runtime.GOOS != "windows" {
		// Windows 的文件过滤驱动会让「覆盖已有文件」的改名延迟约 20 秒（本机实测），
		// 而 Windows 后端不用此文件写入路径；在 POSIX CI / WSL 上验证覆盖写入。
		if err := writeAutostartFileAtomic(path, []byte("two")); err != nil {
			t.Fatal(err)
		}
		if data, err = os.ReadFile(path); err != nil || string(data) != "two" {
			t.Fatalf("atomic overwrite = %q, %v", data, err)
		}
	}
	entries, _ := os.ReadDir(filepath.Dir(path))
	for _, e := range entries {
		if strings.Contains(e.Name(), ".tmp") {
			t.Fatalf("temp file leaked: %q", e.Name())
		}
	}
	blocker := filepath.Join(dir, "blocker")
	if err := os.WriteFile(blocker, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := writeAutostartFileAtomic(filepath.Join(blocker, "tol.desktop"), []byte("x")); err == nil {
		t.Fatal("writing under a regular file must fail")
	}
}
