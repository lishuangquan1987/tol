//go:build !js && !windows

package platform

import (
	"context"
	"fmt"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// macOS / Linux 的窗口吸附：走系统命令行工具（与 capture_other.go 的
// 外部命令模式一致，无 cgo）。
//
// macOS：osascript 查询 "System Events" 的窗口位置 / 大小（需要"辅助功能"
// 权限；未授权时 osascript 报错，静默回退整窗）。
// Linux X11：xdotool getwindowatpoint 直接返回点下的窗口几何（需要安装
// xdotool）；Wayland 无全局坐标，回退整窗。
//
// 两者都按"命中点找窗口矩形"实现，吸附层级为窗口级（macOS 的 AX 树面板级
// 需要更深的 osascript 脚本，首版窗口级已可用）。

// probeTimeout 是窗口探测外部命令的超时。
const probeTimeout = 800 * time.Millisecond

// runProbe 以超时上下文执行探测命令，返回 stdout。
func runProbe(bin string, args []string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), probeTimeout)
	defer cancel()
	out, err := exec.CommandContext(ctx, bin, args...).Output()
	if ctx.Err() == context.DeadlineExceeded {
		return "", fmt.Errorf("%w: %s", ErrCaptureTimeout, bin)
	}
	return string(out), err
}

// ControlRectAtPoint 非 Windows 平台的窗口吸附入口。
func ControlRectAtPoint(x, y int) (Rect, string, bool) {
	switch runtime.GOOS {
	case "darwin":
		return darwinWindowAtPoint(x, y)
	case "linux":
		return linuxWindowAtPoint(x, y)
	}
	return WindowRectAtPoint(x, y)
}

// darwinWindowAtPoint 用 osascript 枚举可见应用窗口，找包含 (x, y) 的最小矩形。
// 输出每行：x|y|w|h|title（可见进程的窗口）。坐标为屏幕点（point），
// 与 TOL 的 DIP 一致（1x 逻辑像素）。
func darwinWindowAtPoint(x, y int) (Rect, string, bool) {
	script := `
tell application "System Events"
	set out to ""
	repeat with p in (every process whose visible is true)
		try
			repeat with w in (every window of p)
				set {px, py} to position of w
				set {sx, sy} to size of w
				set out to out & (px as text) & "|" & (py as text) & "|" & (sx as text) & "|" & (sy as text) & "|" & (name of p) & linefeed
			end repeat
		end try
	end repeat
	return out
end tell`
	out, err := runProbe("osascript", []string{"-e", script})
	if err != nil {
		return Rect{}, "", false
	}
	return pickWindowAtPoint(out, x, y)
}

// linuxWindowAtPoint 用 xdotool 查询点下窗口的几何与名称（X11；Wayland 不可用）。
func linuxWindowAtPoint(x, y int) (Rect, string, bool) {
	if runtime.GOOS != "linux" {
		return Rect{}, "", false
	}
	out, err := runProbe("xdotool", []string{"getwindowatpoint", strconv.Itoa(x), strconv.Itoa(y)})
	if err != nil {
		return Rect{}, "", false
	}
	hwnd := strings.TrimSpace(out)
	if hwnd == "" {
		return Rect{}, "", false
	}
	geo, err := runProbe("xdotool", []string{"getwindowgeometry", "--shell", hwnd})
	if err != nil {
		return Rect{}, "", false
	}
	var wx, wy, ww, wh int
	for _, line := range strings.Split(geo, "\n") {
		kv := strings.SplitN(strings.TrimSpace(line), "=", 2)
		if len(kv) != 2 {
			continue
		}
		v, _ := strconv.Atoi(kv[1])
		switch kv[0] {
		case "X":
			wx = v
		case "Y":
			wy = v
		case "WIDTH":
			ww = v
		case "HEIGHT":
			wh = v
		}
	}
	if ww <= 0 || wh <= 0 {
		return Rect{}, "", false
	}
	name, _ := runProbe("xdotool", []string{"getwindowname", hwnd})
	return Rect{X: wx, Y: wy, W: ww, H: wh}, strings.TrimSpace(name), true
}

// pickWindowAtPoint 解析 "x|y|w|h|title" 行，找包含点、面积最小的窗口。
func pickWindowAtPoint(out string, x, y int) (Rect, string, bool) {
	best := Rect{}
	bestTitle := ""
	bestArea := 0
	for _, line := range strings.Split(out, "\n") {
		parts := strings.Split(strings.TrimSpace(line), "|")
		if len(parts) < 5 {
			continue
		}
		wx, err1 := strconv.Atoi(parts[0])
		wy, err2 := strconv.Atoi(parts[1])
		ww, err3 := strconv.Atoi(parts[2])
		wh, err4 := strconv.Atoi(parts[3])
		if err1 != nil || err2 != nil || err3 != nil || err4 != nil {
			continue
		}
		if ww <= 0 || wh <= 0 || x < wx || x >= wx+ww || y < wy || y >= wy+wh {
			continue
		}
		a := ww * wh
		if bestArea == 0 || a < bestArea {
			best = Rect{X: wx, Y: wy, W: ww, H: wh}
			bestTitle = parts[4]
			bestArea = a
		}
	}
	if bestArea == 0 {
		return Rect{}, "", false
	}
	return best, bestTitle, true
}
