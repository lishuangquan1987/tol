# 开机启动（可配置）实现计划

> **面向 AI 代理的工作者：** 必需子技能：使用 superpowers:subagent-driven-development（推荐）或 superpowers:executing-plans 逐任务实现此计划。步骤使用复选框（`- [ ]`）语法来跟踪进度。

**目标：** 在桌面设置页增加可配置的开机启动开关，使用各平台原生用户级登录项，默认关闭，启动后正常显示主窗口。

**架构：** `internal/platform` 负责路径/登录项生成（公共纯函数）与平台写入（Windows HKCU Run 注册表、macOS LaunchAgent plist、Linux XDG autostart 文件）；`ui` 保存偏好 `autostart.enabled`、在设置页切换并即时写入、启动时幂等同步、失败时回滚开关并显示可重译错误；Web 端不提供入口。

**技术栈：** Go 1.27.5；`golang.org/x/sys/windows/registry`（已在 `go.mod` 间接依赖中，纯 Go）；MyGo v1 信号；无新增第三方库。

**规格：** `docs/superpowers/specs/2026-12-22-autostart-design.md`。

---

### 任务 1：平台公共生成函数与原子写入

**文件：**
- 创建：`internal/platform/autostart.go`
- 测试：`internal/platform/autostart_test.go`

- [x] **步骤 1：编写失败的测试**

`internal/platform/autostart_test.go`（`//go:build !js`）：

```go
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
		// Windows 文件过滤驱动对覆盖已有文件的改名约慢 20 秒（实测），
		// Windows 后端不走此文件路径；在 POSIX CI / WSL 验证覆盖写入。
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
```

- [x] **步骤 2：运行测试确认失败**

运行：`go test -count=1 ./internal/platform -run 'TestAutostartBuilders|TestWriteAutostartFileAtomic'`
预期：FAIL，报未定义 `windowsAutostartCommand` 等符号。

- [x] **步骤 3：实现公共函数**

`internal/platform/autostart.go`（`//go:build !js`）：

```go
package platform

import (
	"encoding/xml"
	"os"
	"path"
	"path/filepath"
	"strings"
)

const (
	autostartValueName  = "TOL"
	autostartDarwinLabel = "com.tol.app"
)

var autostartExecutable = os.Executable

func windowsAutostartCommand(exe string) string { return `"` + strings.ReplaceAll(exe, `"`, `""`) + `"` }

func linuxAutostartPath(configDir string) string { return path.Join(configDir, "autostart", "tol.desktop") }

func darwinAutostartPath(home string) string {
	return path.Join(home, "Library", "LaunchAgents", autostartDarwinLabel+".plist")
}

func desktopEntryExec(exe string) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range exe {
		switch r {
		case '"', '`', '$', '\\':
			b.WriteByte('\\')
			b.WriteRune(r)
		case '%':
			b.WriteString("%%")
		default:
			b.WriteRune(r)
		}
	}
	b.WriteByte('"')
	return b.String()
}

func linuxAutostartEntry(exe string) string {
	return "[Desktop Entry]\nType=Application\nName=TOL\nExec=" + desktopEntryExec(exe) +
		"\nTerminal=false\nX-GNOME-Autostart-enabled=true\n"
}

func darwinAutostartProgramArgs(exe string) []string {
	lower := strings.ToLower(exe)
	if i := strings.Index(lower, ".app/contents/macos/"); i >= 0 {
		return []string{"/usr/bin/open", "-a", exe[:i+4]}
	}
	return []string{exe}
}

func darwinAutostartPlist(args []string) string {
	var b strings.Builder
	b.WriteString("<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n")
	b.WriteString("<!DOCTYPE plist PUBLIC \"-//Apple//DTD PLIST 1.0//EN\" \"http://www.apple.com/DTDs/PropertyList-1.0.dtd\">\n")
	b.WriteString("<plist version=\"1.0\">\n<dict>\n")
	b.WriteString("  <key>Label</key><string>" + autostartDarwinLabel + "</string>\n")
	b.WriteString("  <key>ProgramArguments</key>\n  <array>\n")
	for _, a := range args {
		b.WriteString("    <string>")
		_ = xml.EscapeText(&b, []byte(a))
		b.WriteString("</string>\n")
	}
	b.WriteString("  </array>\n  <key>RunAtLoad</key><true/>\n  <key>KeepAlive</key><false/>\n")
	b.WriteString("</dict>\n</plist>\n")
	return b.String()
}

func writeAutostartFileAtomic(dest string, data []byte) error {
	dir := filepath.Dir(dest)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".tol-autostart-*.tmp")
	if err != nil {
		return err
	}
	tmp := f.Name()
	renamed := false
	defer func() {
		if !renamed {
			_ = os.Remove(tmp)
		}
	}()
	if err := f.Chmod(0o600); err != nil {
		_ = f.Close()
		return err
	}
	if _, err := f.Write(data); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmp, dest); err != nil {
		return err
	}
	renamed = true
	if d, err := os.Open(dir); err == nil {
		_ = d.Sync()
		_ = d.Close()
	}
	return nil
}
```

- [x] **步骤 4：运行测试确认通过**

运行：`go test -count=1 ./internal/platform -run 'TestAutostartBuilders|TestWriteAutostartFileAtomic'`
预期：PASS。

- [x] **步骤 5：Commit**

```bash
git add internal/platform/autostart.go internal/platform/autostart_test.go
git commit -m "feat: 添加开机启动登录项生成与原子写入"
```

---

### 任务 2：三平台登录项后端与 Windows 原生测试

**文件：**
- 创建：`internal/platform/autostart_windows.go`、`internal/platform/autostart_darwin.go`、`internal/platform/autostart_linux.go`、`internal/platform/autostart_js.go`
- 测试：`internal/platform/autostart_windows_test.go`
- 修改：`go.mod`（把现有 `golang.org/x/sys v0.50.0` 从 indirect 块移到直接依赖块，不新增模块）

- [x] **步骤 1：编写失败的 Windows 注册表测试**

`internal/platform/autostart_windows_test.go`（`//go:build windows`）：

```go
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
```

- [x] **步骤 2：运行测试确认失败**

运行：`go test -count=1 ./internal/platform -run TestAutostartWindowsRunValue`
预期：FAIL，报未定义 `SetAutostart` / `autostartRegistryRoot`。

- [x] **步骤 3：实现平台后端**

`internal/platform/autostart_windows.go`（`//go:build windows`）：

```go
package platform

import (
	"errors"
	"golang.org/x/sys/windows/registry"
)

var (
	autostartRegistryRoot = registry.CURRENT_USER
	autostartRegistryPath = `Software\Microsoft\Windows\CurrentVersion\Run`
)

// SetAutostart 在 HKCU Run 写入 / 删除 TOL 登录项；只动当前用户、无需管理员权限。
func SetAutostart(enabled bool) error {
	exe, err := autostartExecutable()
	if err != nil {
		return err
	}
	if enabled {
		k, _, err := registry.CreateKey(autostartRegistryRoot, autostartRegistryPath, registry.QUERY_VALUE|registry.SET_VALUE)
		if err != nil {
			return err
		}
		defer k.Close()
		return k.SetStringValue(autostartValueName, windowsAutostartCommand(exe))
	}
	k, err := registry.OpenKey(autostartRegistryRoot, autostartRegistryPath, registry.QUERY_VALUE|registry.SET_VALUE)
	if errors.Is(err, registry.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer k.Close()
	if err := k.DeleteValue(autostartValueName); err != nil && !errors.Is(err, registry.ErrNotExist) {
		return err
	}
	return nil
}
```

`internal/platform/autostart_linux.go`（`//go:build linux`）：

```go
package platform

import (
	"errors"
	"os"
)

// SetAutostart 写 / 删除 $XDG_CONFIG_HOME/autostart/tol.desktop。
func SetAutostart(enabled bool) error {
	dir, err := os.UserConfigDir()
	if err != nil {
		return err
	}
	dest := linuxAutostartPath(dir)
	if !enabled {
		if err := os.Remove(dest); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		return nil
	}
	exe, err := autostartExecutable()
	if err != nil {
		return err
	}
	return writeAutostartFileAtomic(dest, []byte(linuxAutostartEntry(exe)))
}
```

`internal/platform/autostart_darwin.go`（`//go:build darwin`）：

```go
package platform

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

var autostartLaunchctl = func(args ...string) error {
	out, err := exec.Command("launchctl", args...).CombinedOutput()
	if err != nil {
		return fmt.Errorf("launchctl %s: %s: %w", strings.Join(args, " "), strings.TrimSpace(string(out)), err)
	}
	return nil
}

// SetAutostart 写当前用户 LaunchAgent；启用不立即 bootstrap，避免重复启动窗口。
func SetAutostart(enabled bool) error {
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	dest := darwinAutostartPath(home)
	if !enabled {
		if _, err := os.Stat(dest); err == nil {
			_ = autostartLaunchctl("bootout", fmt.Sprintf("gui/%d", os.Getuid()), dest)
		}
		if err := os.Remove(dest); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		return nil
	}
	exe, err := autostartExecutable()
	if err != nil {
		return err
	}
	plist := darwinAutostartPlist(darwinAutostartProgramArgs(exe))
	return writeAutostartFileAtomic(dest, []byte(plist))
}
```

`internal/platform/autostart_js.go`（`//go:build js && wasm`）：

```go
package platform

// SetAutostart 在 Web 端不可用。
func SetAutostart(bool) error { return ErrUnsupported }
```

`go.mod`：把 `golang.org/x/sys v0.50.0 // indirect` 从 indirect require 块移到第一个 require 块（无 `// indirect`）。

- [x] **步骤 4：运行测试确认通过**

运行：`go test -count=1 ./internal/platform -run 'TestAutostartBuilders|TestWriteAutostartFileAtomic|TestAutostartWindowsRunValue'`
预期：PASS；测试结束后临时 HKCU 键已删除（测试 cleanup）。

- [x] **步骤 5：Commit**

```bash
git add go.mod internal/platform/autostart_windows.go internal/platform/autostart_darwin.go internal/platform/autostart_linux.go internal/platform/autostart_js.go internal/platform/autostart_windows_test.go
git commit -m "feat: 实现 Windows、macOS、Linux 原生开机启动后端"
```

---

### 任务 3：设置页开关、启动同步、重置与 UI 回归

**文件：**
- 修改：`ui/app.go`、`ui/settings_desktop.go`、`ui/settings_desktop_test.go` 或 `ui/settings_ux_test.go`
- 创建：`ui/autostart_settings_test.go`、`internal/i18n/catalog_autostart.go`

- [x] **步骤 1：编写失败的 UI 测试**

`ui/autostart_settings_test.go`（`//go:build !js`）：

```go
package ui

import (
	"errors"
	"strings"
	"testing"

	"github.com/lishuangquan1987/tol/internal/i18n"
	"github.com/lishuangquan1987/tol/internal/platform"
)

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
	fail = errors.New("denied")
	a.resetAllSettings()
	if a.settingsResetDone.Peek() || !a.autostart.Peek() || a.autostartErr.Peek() == "" {
		t.Fatalf("reset failure should not report success: done=%v enabled=%v err=%q", a.settingsResetDone.Peek(), a.autostart.Peek(), a.autostartErr.Peek())
	}
}
```

（测试中的 `mygo` 需要按现有 import 风格补上 `mygo "github.com/egoist/mygo"`；`setupTempHomeAppData` 复用现有 UI 测试 helper。）

- [x] **步骤 2：运行测试确认失败**

运行：`go test -count=1 ./ui -run 'TestAutostart|TestResetAllSettingsDisablesAutostart'`
预期：FAIL，报未定义 `setAutostart` / `autostart` / `applyAutostart` 等符号。

- [x] **步骤 3：实现 UI 状态与逻辑**

在 `ui/app.go` 的桌面设置字段区（`trayErrRaw` 附近）新增：

```go
autostart       *mgo.Signal[bool]
autostartErr    *mgo.Signal[string]
autostartErrRaw error
```

在 `NewApp` 读取偏好（`shotHideMainInit` 之后）：

```go
autostartInit := false
if v, ok := platform.StoreGet("autostart.enabled"); ok {
	autostartInit = v == "true"
}
```

在 `NewApp` 初始化信号（`trayErr` / `settingsResetDone` 附近）：

```go
autostart:    mgo.NewSignal(autostartInit),
autostartErr: mgo.NewSignal(""),
```

在 `ui/settings_desktop.go` 顶部（`registerGlobalHotkey` 变量旁）新增：

```go
// setAutostart 可在单测中替换，避免修改真实系统登录项。
var setAutostart = platform.SetAutostart
```

在 `initDesktop` 中 `a.loadHotkeySettings()` 后调用 `a.syncAutostartOnStartup()`。

新增以下方法：

```go
func (a *App) setAutostartError(err error) {
	a.autostartErrRaw = err
	if err == nil {
		a.autostartErr.Set("")
		return
	}
	a.autostartErr.Set(a.errText(err))
}

// syncAutostartOnStartup 在启动时按已保存偏好幂等写入登录项，修复程序移动后的路径。
func (a *App) syncAutostartOnStartup() {
	if !a.autostart.Peek() {
		a.setAutostartError(nil)
		return
	}
	if err := a.applyAutostart(true); err != nil {
		a.autostart.Set(false)
		_ = platform.StoreSet("autostart.enabled", "false")
	}
}

// applyAutostart 写入 / 删除系统登录项并持久化；失败时回滚开关与错误。
func (a *App) applyAutostart(enabled bool) error {
	if err := setAutostart(enabled); err != nil {
		a.setAutostartError(i18n.E("settings.autostart_failed", err))
		a.autostart.Set(!enabled)
		return err
	}
	if err := platform.StoreSet("autostart.enabled", boolText(enabled)); err != nil {
		_ = setAutostart(!enabled)
		a.setAutostartError(i18n.E("settings.autostart_failed", err))
		a.autostart.Set(!enabled)
		return err
	}
	a.setAutostartError(nil)
	a.autostart.Set(enabled)
	return nil
}
```

在 `refreshDesktopUI` 的错误刷新处增加：

```go
if a.autostartErrRaw != nil {
	a.autostartErr.Set(a.errText(a.autostartErrRaw))
}
```

在 `settingsBody` 的托盘卡片之后、重置卡片之前插入新卡片：

```go
ant.Card(tr("settings.autostart_card"), func() {
	mgo.Column().Style(s.Width(s.Fill), s.Gap(t.Space(2))).Children(func() {
		ant.Checkbox(a.autostart, tr("settings.autostart_enable"), ant.OnChange(func() {
			a.applyAutostart(a.autostart.Peek())
		}))
		ant.Paragraph(tr("settings.autostart_hint"), ant.TextSecondary())
		a.errorAlert(a.autostartErr)
	})
})
```

在 `resetAllSettings` 中（在保存 / 设置托盘偏好之后、最终成功判断之前）：

```go
if a.autostart.Peek() {
	_ = a.applyAutostart(false)
}
```

最终成功条件改为同时要求 `a.autostartErr.Peek() == ""`：

```go
if a.shotKeyErr.Peek() == "" && a.wakeKeyErr.Peek() == "" && a.autostartErr.Peek() == "" {
	a.settingsResetDone.Set(true)
}
```

注意：`resetAllSettings` 只在原本开启时调用禁用，避免默认关闭的现有 UI 测试触碰真实注册表；失败时 `applyAutostart` 会把开关恢复为 true 并设置错误，因此不会显示“恢复完成”。

- [x] **步骤 4：新增中英文案**

`internal/i18n/catalog_autostart.go`：

```go
package i18n

func init() {
	zhHans["settings.autostart_card"] = "开机启动"
	english["settings.autostart_card"] = "Startup"
	zhHans["settings.autostart_enable"] = "登录系统后自动启动 TOL"
	english["settings.autostart_enable"] = "Start TOL automatically after you sign in"
	zhHans["settings.autostart_hint"] = "默认关闭。开启后登录系统时会正常打开主窗口，无需管理员权限。"
	english["settings.autostart_hint"] = "Off by default. When enabled, TOL opens its main window after you sign in; no administrator rights are required."
	zhHans["settings.autostart_failed"] = "无法更新开机启动设置：%v"
	english["settings.autostart_failed"] = "Could not update the startup setting: %v"
}
```

- [x] **步骤 5：运行测试确认通过**

运行：`go test -count=1 ./ui -run 'TestAutostart|TestResetAllSettingsDisablesAutostart|TestSettingsHotkeyStatusResetAndMD5Persistence' && go test -count=1 ./internal/i18n`
预期：PASS（若 `TestSettingsHotkeyStatusResetAndMD5Persistence` 因新 reset 逻辑失败，按步骤 3 的“只在开启时禁用”语义修复，不要弱化测试）。

- [x] **步骤 6：Commit**

```bash
git add ui/app.go ui/settings_desktop.go ui/autostart_settings_test.go internal/i18n/catalog_autostart.go
git commit -m "feat(settings): 增加可配置开机启动开关"
```

---

### 任务 4：文档同步、全量复核与交付

**文件：**
- 修改：`docs/02-product.md`、`docs/03-architecture.md`、`docs/04-feature-specs.md`、`docs/05-roadmap.md`、`README.md`、`AGENTS.md`
- 记录：设计规格 `docs/superpowers/specs/2026-12-22-autostart-design.md` 已存在

- [x] **步骤 1：更新文档**

- `docs/04-feature-specs.md` 新增 `§4.53 开机启动（可配置）`：记录 Windows HKCU Run / macOS LaunchAgent / Linux XDG 路径、设置页开关、启动同步、重置、错误回滚、测试与平台未实机边界。
- `docs/02-product.md` 功能地图的设置行补充「开机启动（桌面端可配置）」；末尾状态表加 Round 8 行。
- `docs/03-architecture.md` 平台能力差异补一行/段落：开机启动为桌面专属，Web 降级；`internal/platform` 负责写系统登录项。
- `docs/05-roadmap.md` 追加 Round 8 已完成项（Windows 注册表、macOS plist、Linux .desktop、UI 开关与回滚、测试）。
- `README.md`、`AGENTS.md` 状态段追加 Round 8 摘要。
- 如规格中的最终实现有细微差异（例如 `Name=...` 字段、UI 文案），同步改正规格并说明。

- [x] **步骤 2：最终复查**

运行：`git diff --stat`、`git diff --check`、`gofmt -l .`
同时逐行查看 `git diff`：确认无调试输出、无测试临时文件、无对真实 `HKCU\...\Run` 的测试写入、无 admin 需求、模板未误改无关文件。

- [x] **步骤 3：全量验证**

运行：

```bash
go test -count=1 ./...
go vet ./...
mygo vet .
```

预期全部通过。再运行六端交叉编译（使用 `$env:TEMP` 输出避免仓库产物）：

```powershell
$targets = @(@('linux','amd64'),@('linux','arm64'),@('windows','amd64'),@('darwin','amd64'),@('darwin','arm64'),@('js','wasm'))
foreach($t in $targets){
  $env:GOOS=$t[0]; $env:GOARCH=$t[1]; $ext=if($t[0] -eq 'windows'){'.exe'}elseif($t[0] -eq 'js'){'.wasm'}else{''}
  $out=Join-Path $env:TEMP ("tol-autostart-{0}-{1}{2}" -f $t[0],$t[1],$ext)
  go build -o $out ./cmd/tol
  if($LASTEXITCODE -ne 0){ exit $LASTEXITCODE }
  "ok $($t[0])/$($t[1])"
}
Remove-Item Env:GOOS,Env:GOARCH -ErrorAction SilentlyContinue
```

Web 构建：

```bash
mygo build -platform web -o dist ./cmd/tol
go run ./tools/pages -dir cmd/tol/dist/web -version autostart
```

若可在 WSL 运行 linux/amd64 platform 测试，额外验证 Linux XDG 路径 / 文件后端；否则明确记录“Linux/macOS 仅生成函数与交叉编译验证，未实机重启登录”。

- [x] **步骤 4：提交并推送实现**

```bash
git add docs README.md AGENTS.md
git commit -m "docs: 记录可配置开机启动功能与验证"
git push origin main
```

推送失败按 AGENTS 重试一次；仍失败则只报告本地提交，不声称已推送。清理 `$env:TEMP` 中本轮交叉编译 / 探针产物，确认 `git status` 干净。
