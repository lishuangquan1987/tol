//go:build !js && !windows

package platform

import (
	"context"
	"fmt"
	"os"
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
// Linux X11：xdotool 枚举可见窗口（search --onlyvisible --name ".*"），逐个
// getwindowgeometry / getwindowpid / getwindowname，排除自身进程覆盖层后按
// 包含点、面积最小选窗口；Wayland 无全局坐标 / 无 DISPLAY 时回退整窗。
//
// 两者都按"命中点找窗口矩形"实现，吸附层级为窗口级（macOS 的 AX 树面板级
// 需要更深的 osascript 脚本，首版窗口级已可用）。

const (
	// probeTimeout 是单次窗口探测外部命令的超时。
	probeTimeout = 800 * time.Millisecond
	// minXWindowSide 过滤 1px 辅助窗口 / 输入法候选等碎片（窗口级吸附下限）。
	minXWindowSide = 12
	// maxXWindows 限制一次探测最多处理的可见窗口数，避免异常 X 会话下探测过慢。
	maxXWindows = 256
)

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

// linuxWindowProbeAvailable 报告当前 Linux 会话是否具备窗口探测条件：
// X11 必须有非空 DISPLAY（Wayland 仅 WAYLAND_DISPLAY 时 xdotool 拿不到全局
// 坐标），且 PATH 中能找到 xdotool。不执行外部命令，供测试 / 快速判断使用。
func linuxWindowProbeAvailable() bool {
	if runtime.GOOS != "linux" || strings.TrimSpace(os.Getenv("DISPLAY")) == "" {
		return false
	}
	_, err := exec.LookPath("xdotool")
	return err == nil
}

// xWindow 是 xdotool 探测到的一个可见 X 窗口。
type xWindow struct {
	id   int
	rect Rect
	pid  int
	name string
}

// parseXWindowIDs 解析 `xdotool search ...` 的输出（每行一个十进制窗口 ID）。
func parseXWindowIDs(out string) []int {
	var ids []int
	seen := map[int]bool{}
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		id, err := strconv.Atoi(line)
		if err != nil || id <= 0 || seen[id] {
			continue
		}
		seen[id] = true
		ids = append(ids, id)
		if len(ids) >= maxXWindows {
			break
		}
	}
	return ids
}

// parseXdotoolGeometry 解析 `xdotool getwindowgeometry --shell <id>` 输出：
// WINDOW=.. X=.. Y=.. WIDTH=.. HEIGHT=.. SCREEN=..（X/Y 为 root 物理像素）。
func parseXdotoolGeometry(out string) (Rect, bool) {
	var x, y, w, h int
	haveX, haveY, haveW, haveH := false, false, false, false
	for _, line := range strings.Split(out, "\n") {
		kv := strings.SplitN(strings.TrimSpace(line), "=", 2)
		if len(kv) != 2 {
			continue
		}
		val, err := strconv.Atoi(strings.TrimSpace(kv[1]))
		if err != nil {
			continue
		}
		switch strings.TrimSpace(kv[0]) {
		case "X":
			x, haveX = val, true
		case "Y":
			y, haveY = val, true
		case "WIDTH":
			w, haveW = val, true
		case "HEIGHT":
			h, haveH = val, true
		}
	}
	if !haveX || !haveY || !haveW || !haveH || w <= 0 || h <= 0 {
		return Rect{}, false
	}
	return Rect{X: x, Y: y, W: w, H: h}, true
}

func parseXdotoolPid(out string) (int, bool) {
	pid, err := strconv.Atoi(strings.TrimSpace(out))
	if err != nil || pid <= 0 {
		return 0, false
	}
	return pid, true
}

// pickXWindowAtPoint 从探测结果中选包含点、面积最小的窗口；排除自身进程
// （TOL 的截图覆盖层）、PID 未知的窗口和小于 minXWindowSide 的碎片。
func pickXWindowAtPoint(wins []xWindow, x, y, selfPID int) (xWindow, bool) {
	var best xWindow
	bestArea := 0
	for _, w := range wins {
		if w.pid <= 0 || w.pid == selfPID {
			continue
		}
		if w.rect.W < minXWindowSide || w.rect.H < minXWindowSide {
			continue
		}
		if x < w.rect.X || x >= w.rect.X+w.rect.W || y < w.rect.Y || y >= w.rect.Y+w.rect.H {
			continue
		}
		a := w.rect.W * w.rect.H
		if bestArea == 0 || a < bestArea {
			best, bestArea = w, a
		}
	}
	if bestArea == 0 {
		return xWindow{}, false
	}
	return best, true
}

// linuxWindowAtPoint 用真实存在的 xdotool 子命令查询点下窗口的几何与名称
// （X11）。Wayland / 无 DISPLAY / 未安装 xdotool 时返回 false，由调用方回退。
func linuxWindowAtPoint(x, y int) (Rect, string, bool) {
	if !linuxWindowProbeAvailable() {
		return Rect{}, "", false
	}
	// xdotool 没有 `getwindowatpoint` 子命令（旧实现恒失败）。用 search 枚举
	// --onlyvisible 的命名窗口；若命名窗口为空再按 class 枚举一次兜底。
	idsOut, err := runProbe("xdotool", []string{"search", "--onlyvisible", "--name", ".*"})
	ids := parseXWindowIDs(idsOut)
	if err != nil || len(ids) == 0 {
		classOut, cerr := runProbe("xdotool", []string{"search", "--onlyvisible", "--class", ".*"})
		if cerr != nil {
			return Rect{}, "", false
		}
		ids = parseXWindowIDs(classOut)
	}
	if len(ids) == 0 {
		return Rect{}, "", false
	}
	selfPID := os.Getpid()
	var candidates []xWindow
	for _, id := range ids {
		idStr := strconv.Itoa(id)
		geo, gerr := runProbe("xdotool", []string{"getwindowgeometry", "--shell", idStr})
		if gerr != nil {
			continue
		}
		rect, ok := parseXdotoolGeometry(geo)
		if !ok || rect.W < minXWindowSide || rect.H < minXWindowSide {
			continue
		}
		// 只有包含探测点的窗口才继续查 PID / 名称，减少 xdotool 进程数。
		if x < rect.X || x >= rect.X+rect.W || y < rect.Y || y >= rect.Y+rect.H {
			continue
		}
		pidOut, perr := runProbe("xdotool", []string{"getwindowpid", idStr})
		if perr != nil {
			continue
		}
		pid, pok := parseXdotoolPid(pidOut)
		if !pok {
			continue
		}
		nameOut, nerr := runProbe("xdotool", []string{"getwindowname", idStr})
		if nerr != nil {
			nameOut = ""
		}
		candidates = append(candidates, xWindow{
			id: id, rect: rect, pid: pid, name: strings.TrimSpace(nameOut),
		})
	}
	best, ok := pickXWindowAtPoint(candidates, x, y, selfPID)
	if !ok {
		return Rect{}, "", false
	}
	return best.rect, best.name, true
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
