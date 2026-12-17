//go:build !js

package platform

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

// CaptureScreen 抓取当前主屏（Windows 为整个虚拟桌面）并返回 PNG 字节。
// 只在这一层调用系统命令 / 工具，失败时返回带可操作提示的错误。
func CaptureScreen() ([]byte, error) {
	switch runtime.GOOS {
	case "darwin":
		return captureDarwin()
	case "windows":
		return captureWindows()
	default:
		return captureLinux()
	}
}

func captureFile(run func(out string) error) ([]byte, error) {
	f, err := os.CreateTemp("", "tol-shot-*.png")
	if err != nil {
		return nil, err
	}
	path := f.Name()
	_ = f.Close()
	defer func() { _ = os.Remove(path) }()
	if err := run(path); err != nil {
		return nil, err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if len(data) == 0 {
		return nil, fmt.Errorf("capture produced an empty image")
	}
	return data, nil
}

func captureDarwin() ([]byte, error) {
	bin := "/usr/sbin/screencapture"
	if _, err := os.Stat(bin); err != nil {
		bin = "screencapture"
	}
	if _, err := exec.LookPath(bin); err != nil {
		if _, err2 := os.Stat(bin); err2 != nil {
			return nil, fmt.Errorf("%w: screencapture not found", ErrCaptureBackend)
		}
	}
	return captureFile(func(out string) error {
		cmd := exec.Command(bin, "-x", "-t", "png", out)
		b, err := cmd.CombinedOutput()
		if err != nil {
			return fmt.Errorf("screencapture failed (check Screen Recording permission in System Settings): %v: %s", err, strings.TrimSpace(string(b)))
		}
		return nil
	})
}

func captureWindows() ([]byte, error) {
	ps := `Add-Type -AssemblyName System.Windows.Forms,System.Drawing
$b = [System.Windows.Forms.SystemInformation]::VirtualScreen
$bmp = New-Object System.Drawing.Bitmap $b.Width, $b.Height
$g = [System.Drawing.Graphics]::FromImage($bmp)
$g.CopyFromScreen($b.Left, $b.Top, 0, 0, $bmp.Size)
$bmp.Save('OUTFILE', [System.Drawing.Imaging.ImageFormat]::Png)
$g.Dispose(); $bmp.Dispose()`
	return captureFile(func(out string) error {
		script := strings.ReplaceAll(ps, "OUTFILE", strings.ReplaceAll(filepath.ToSlash(out), "'", "''"))
		cmd := exec.Command("powershell", "-NoProfile", "-NonInteractive", "-Command", script)
		b, err := cmd.CombinedOutput()
		if err != nil {
			return fmt.Errorf("PowerShell capture failed: %v: %s", err, strings.TrimSpace(string(b)))
		}
		return nil
	})
}

func captureLinux() ([]byte, error) {
	wayland := strings.EqualFold(os.Getenv("XDG_SESSION_TYPE"), "wayland") || os.Getenv("WAYLAND_DISPLAY") != ""
	type backend struct {
		name string
		args func(out string) []string
	}
	var candidates []backend
	if wayland {
		candidates = append(candidates, backend{"grim", func(out string) []string { return []string{"-t", "png", out} }})
	}
	candidates = append(candidates,
		backend{"import", func(out string) []string { return []string{"-window", "root", "png:" + out} }},
		backend{"gnome-screenshot", func(out string) []string { return []string{"-f", out} }},
		backend{"scrot", func(out string) []string { return []string{out} }},
		backend{"grim", func(out string) []string { return []string{"-t", "png", out} }},
	)
	var lastErr error
	for _, c := range candidates {
		bin, err := exec.LookPath(c.name)
		if err != nil {
			continue
		}
		data, err := captureFile(func(out string) error {
			cmd := exec.Command(bin, c.args(out)...)
			env := os.Environ()
			if c.name == "grim" && os.Getenv("WAYLAND_DISPLAY") == "" {
				env = append(env, "WAYLAND_DISPLAY=wayland-0")
			}
			cmd.Env = env
			b, err := cmd.CombinedOutput()
			if err != nil {
				return fmt.Errorf("%s failed: %v: %s", c.name, err, strings.TrimSpace(string(b)))
			}
			return nil
		})
		if err == nil {
			return data, nil
		}
		lastErr = err
	}
	if lastErr != nil {
		return nil, fmt.Errorf("%w: %v", ErrCaptureBackend, lastErr)
	}
	return nil, ErrCaptureBackend
}
