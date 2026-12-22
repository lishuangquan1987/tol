//go:build !js

package platform

import (
	"encoding/xml"
	"os"
	"path"
	"path/filepath"
	"strings"
)

const (
	autostartValueName   = "TOL"
	autostartDarwinLabel = "com.tol.app"
)

// autostartExecutable 是当前程序路径；单测可替换，平台后端统一通过它取值。
var autostartExecutable = os.Executable

// AutostartRegistered 返回系统里当前登记的 TOL 登录项（Windows 为 Run 值命令行，
// macOS / Linux 为登录项文件路径）与是否存在，供设置页回显「已登记：…」并在登记到
// 临时目录（go run）时提示。
func AutostartRegistered() (string, bool) { return autostartRegistered() }

// AutostartBlocked 报告系统「启动应用」是否已把 TOL 登录项禁用（仅 Windows 有此状态）；
// 此时注册表 Run 值仍在但系统不会启动，设置页要指引用户去系统设置里开启。
func AutostartBlocked() bool { return autostartBlocked() }

// windowsAutostartCommand 生成 HKCU Run 值中的命令行。Windows 路径不允许包含
// 双引号，用双引号包住可执行文件路径即可正确启动含空格 / 中文的路径。
func windowsAutostartCommand(exe string) string {
	return `"` + strings.ReplaceAll(exe, `"`, `""`) + `"`
}

func linuxAutostartPath(configDir string) string {
	return path.Join(configDir, "autostart", "tol.desktop")
}

func darwinAutostartPath(home string) string {
	return path.Join(home, "Library", "LaunchAgents", autostartDarwinLabel+".plist")
}

// desktopEntryExec 按 Desktop Entry Specification 的 Exec 字段规则引用路径：
// 保留字符需用双引号包住，引号内转义 `"` / “ ` “ / `$` / `\`，字面 `%` 写为 `%%`。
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

// darwinAutostartProgramArgs 对 .app bundle 使用 `open -a <bundle>` 正常启动应用
// （保留 Dock / 菜单 / 激活行为），裸可执行文件则直接作为 ProgramArguments。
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

// writeAutostartFileAtomic 写入当前用户登录项文件：同目录临时文件 + fsync +
// 改名替换，权限 0600；任何一步失败都清理临时文件，避免留下半截文件。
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
