//go:build !js && !windows

package platform

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"

	"github.com/lishuangquan1987/tol/internal/i18n"
)

// captureTimeout 是外部抓屏命令的超时：后端异常挂起时尽快失败并恢复主窗口。
const captureTimeout = 8 * time.Second

// runCaptureCmd 以超时上下文执行抓屏外部命令，超时返回 ErrCaptureTimeout。
func runCaptureCmd(bin string, args []string, env []string, timeout time.Duration) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, args...)
	if env != nil {
		cmd.Env = env
	}
	cmd.WaitDelay = time.Second
	out, err := cmd.CombinedOutput()
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return out, fmt.Errorf("%w after %s", ErrCaptureTimeout, timeout)
	}
	return out, err
}

// CaptureScreen 抓取主屏（Windows 为整个虚拟桌面）并返回 PNG 字节。
func CaptureScreen() ([]byte, error) { return CaptureScreenAt(DisplayTarget{}) }

// CaptureScreenAt 抓取指定显示器（由 t 描述，坐标单位为 DIP）并返回 PNG 字节；
// t 为零值时抓取主屏 / 整个虚拟桌面。只在这一层调用系统命令 / 工具。
func CaptureScreenAt(t DisplayTarget) ([]byte, error) {
	switch runtime.GOOS {
	case "darwin":
		return captureDarwin(t)
	default:
		return captureLinux(t)
	}
}

// darwinCaptureAllowed 用 CoreGraphics 预检屏幕录制权限；检查本身不可用时不阻断抓屏。
func darwinCaptureAllowed() bool {
	if _, err := os.Stat("/usr/bin/osascript"); err != nil {
		return true
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "/usr/bin/osascript", "-l", "JavaScript", "-e",
		`ObjC.import("CoreGraphics"); $.CGPreflightScreenCaptureAccess() ? "1" : "0"`).Output()
	if err != nil {
		return true
	}
	switch strings.TrimSpace(string(out)) {
	case "0", "false":
		return false
	}
	return true
}

func captureDarwin(t DisplayTarget) ([]byte, error) {
	if !darwinCaptureAllowed() {
		return nil, fmt.Errorf("%w: enable TOL in System Settings > Privacy & Security > Screen Recording", ErrCapturePermission)
	}
	bin := "/usr/sbin/screencapture"
	if _, err := os.Stat(bin); err != nil {
		bin = "screencapture"
	}
	if _, err := exec.LookPath(bin); err != nil {
		if _, err2 := os.Stat(bin); err2 != nil {
			return nil, i18n.E("err.platform.capture_not_found")
		}
	}
	args := []string{"-x", "-t", "png"}
	if t.Width > 0 && t.Height > 0 {
		args = append(args, "-R", fmt.Sprintf("%d,%d,%d,%d", t.X, t.Y, t.Width, t.Height))
	}
	return captureFile(func(out string) error {
		b, err := runCaptureCmd(bin, append(append([]string{}, args...), out), nil, captureTimeout)
		if err != nil {
			if errors.Is(err, ErrCaptureTimeout) {
				return err
			}
			return fmt.Errorf("screencapture failed (check Screen Recording permission in System Settings): %v: %s", err, strings.TrimSpace(string(b)))
		}
		return nil
	})
}

func captureLinux(t DisplayTarget) ([]byte, error) {
	wayland := strings.EqualFold(os.Getenv("XDG_SESSION_TYPE"), "wayland") || os.Getenv("WAYLAND_DISPLAY") != ""
	type backend struct {
		name string
		args func(out string) []string
		// native 表示该后端已按目标显示器的几何参数直接截取区域，无需再裁剪。
		native bool
	}
	var candidates []backend
	if wayland && t.Width > 0 && t.Height > 0 {
		geo := fmt.Sprintf("%d,%d %dx%d", t.X, t.Y, t.Width, t.Height)
		candidates = append(candidates, backend{"grim", func(out string) []string {
			return []string{"-g", geo, "-t", "png", out}
		}, true})
	}
	if wayland {
		candidates = append(candidates, backend{"grim", func(out string) []string { return []string{"-t", "png", out} }, false})
	}
	candidates = append(candidates,
		backend{"import", func(out string) []string { return []string{"-window", "root", "png:" + out} }, false},
		backend{"gnome-screenshot", func(out string) []string { return []string{"-f", out} }, false},
		backend{"scrot", func(out string) []string { return []string{out} }, false},
		backend{"maim", func(out string) []string { return []string{out} }, false},
		backend{"spectacle", func(out string) []string { return []string{"-b", "-n", "-f", "-o", out} }, false},
		backend{"xfce4-screenshooter", func(out string) []string { return []string{"-f", "-s", out} }, false},
		backend{"grim", func(out string) []string { return []string{"-t", "png", out} }, false},
	)
	var lastErr error
	for _, c := range candidates {
		bin, err := exec.LookPath(c.name)
		if err != nil {
			continue
		}
		data, err := captureFile(func(out string) error {
			env := os.Environ()
			if c.name == "grim" && os.Getenv("WAYLAND_DISPLAY") == "" {
				env = append(env, "WAYLAND_DISPLAY=wayland-0")
			}
			b, err := runCaptureCmd(bin, c.args(out), env, captureTimeout)
			if err != nil {
				if errors.Is(err, ErrCaptureTimeout) {
					return err
				}
				return fmt.Errorf("%s failed: %v: %s", c.name, err, strings.TrimSpace(string(b)))
			}
			return nil
		})
		if errors.Is(err, ErrCaptureTimeout) {
			return nil, err
		}
		if err == nil {
			if !c.native && t.Width > 0 && t.Height > 0 {
				if cropped, err2 := cropPNGPhysical(data, t); err2 == nil {
					data = cropped
				}
			}
			return data, nil
		}
		lastErr = err
	}
	if lastErr != nil {
		return nil, fmt.Errorf("%w: %v", ErrCaptureBackend, lastErr)
	}
	return nil, ErrCaptureBackend
}
