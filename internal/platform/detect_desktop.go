//go:build !js && !windows

package platform

import (
	"context"
	"errors"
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
// Linux X11：xdotool 只枚举 root 的直接子窗口（
// `search --onlyvisible --maxdepth 1 --name ".*"`）；这些顶层 client 窗口按
// XQueryTree 顺序自底向上返回，才代表真实的全局 stacking。从最顶层开始取
// 第一个包含探测点且非自身的顶层窗口（getwindowgeometry / getwindowpid /
// getwindowname）；不按面积比较，也绝不返回下层应用的深层子窗口（xdotool
// search 不加 --maxdepth 时是 BFS，会把深层子窗口排在后面，不可当作 stacking）。
// Wayland 会话（即使 XWayland 提供 DISPLAY）无全局坐标，回退整窗。
//
// 两者都按"命中点找窗口矩形"实现，吸附层级为窗口级（macOS 的 AX 树面板级
// 需要更深的 osascript 脚本，首版窗口级已可用）。

const (
	// probeTimeout 是单次窗口探测外部命令的超时（macOS osascript 与 Linux 探测
	// 内单条 xdotool 命令的上限；Linux 整次探测另有共享总预算 linuxProbeBudget）。
	probeTimeout = 800 * time.Millisecond
	// minXWindowSide 过滤 1px 辅助窗口 / 输入法候选等碎片（窗口级吸附下限）。
	minXWindowSide = 12
	// maxXWindows 限制一次探测最多处理的可见窗口数，避免异常 X 会话下探测过慢。
	maxXWindows = 256
)

// linuxProbeBudget 是一次 Linux 窗口探测的总预算：search、自身窗口查询、
// 所有 getwindowgeometry/getwindowpid/getwindowname 共享同一个 ctx/deadline。
// 包级 var 便于测试调小；生产 900ms，晚于 UI 90ms 节流、早于 UI 2s 补测等待，
// 避免 256 窗口 × 每条 800ms 的最坏情况把单次探测拖到数分钟。
var linuxProbeBudget = 900 * time.Millisecond

// runProbeContext 在给定上下文下执行单条探测命令：ctx 到期 / 取消时终止子进程
// 并返回 ErrCaptureTimeout；WaitDelay 防止被杀进程的子进程继续持有管道而拖慢返回。
func runProbeContext(ctx context.Context, bin string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.WaitDelay = 100 * time.Millisecond
	out, err := cmd.Output()
	if ctx.Err() != nil && (errors.Is(ctx.Err(), context.DeadlineExceeded) || errors.Is(ctx.Err(), context.Canceled)) {
		return string(out), fmt.Errorf("%w: %s", ErrCaptureTimeout, bin)
	}
	return string(out), err
}

// runProbe 以 probeTimeout 作为单条命令预算执行探测（macOS osascript 等）。
func runProbe(bin string, args []string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), probeTimeout)
	defer cancel()
	return runProbeContext(ctx, bin, args...)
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

// linuxWaylandSession 与 capture_other.go 的 Wayland 判定一致：
// WAYLAND_DISPLAY 非空或 XDG_SESSION_TYPE=wayland（大小写不敏感）即视为
// Wayland 会话。即使 XWayland 同时设置了 DISPLAY，xdotool 也只能看到 XWayland
// 的窗口、拿不到 Wayland 原生窗口的完整 stacking，故探测整体禁用并回退整窗。
func linuxWaylandSession() bool {
	if strings.TrimSpace(os.Getenv("WAYLAND_DISPLAY")) != "" {
		return true
	}
	return strings.EqualFold(strings.TrimSpace(os.Getenv("XDG_SESSION_TYPE")), "wayland")
}

// linuxWindowProbeAvailable 报告当前 Linux 会话是否具备窗口探测条件：
// 非 Wayland、X11 DISPLAY 非空，且 PATH 中能找到 xdotool。不执行外部命令。
func linuxWindowProbeAvailable() bool {
	if runtime.GOOS != "linux" || linuxWaylandSession() {
		return false
	}
	if strings.TrimSpace(os.Getenv("DISPLAY")) == "" {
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
// 输出按 X11 stacking 自底向上排序；超过 maxXWindows 时保留末尾（最顶层）
// 的窗口而不是开头，否则顶层窗口会被截掉导致吸附选错下层窗口。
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
		if len(ids) >= maxXWindows {
			delete(seen, ids[0])
			ids = ids[1:]
		}
		ids = append(ids, id)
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

// 自身窗口标题兜底（仅在窗口缺少 _NET_WM_PID、即 pid==0 时使用；已知非自身
// PID 的窗口绝不能用标题排除，否则浏览器标题含 "TOL · ..." 会被误伤）：
//   - 截图覆盖层："TOL Screenshot"（ui/shot_desktop.go）；
//   - 钉图浮窗："TOL Pin"（ui/shot_pin.go）；
//   - 主窗口："TOL · <common.window_title> <version>"（ui.WindowTitle；中英文
//     产品名分别见 common.window_title）。要求标题以该前缀开头且剩余部分只有
//     版本号单个 token（不含空格），因此 "TOL · ... - Google Chrome" /
//     "TOL Pinboard" 等不会命中。若标题文案调整需同步此处。
const (
	ownTitleScreenshot = "TOL Screenshot"
	ownTitlePin        = "TOL Pin"
)

var ownMainTitlePrefixes = []string{
	"TOL · 程序员日常工具箱 ",
	"TOL · A daily toolbox for developers ",
}

func isOwnXWindowTitle(name string) bool {
	name = strings.TrimSpace(name)
	if name == "" {
		return false
	}
	if name == ownTitleScreenshot || name == ownTitlePin {
		return true
	}
	for _, prefix := range ownMainTitlePrefixes {
		if rest, ok := strings.CutPrefix(name, prefix); ok {
			rest = strings.TrimSpace(rest)
			// 主窗口标题后缀仅版本号（如 0.4.1 / 0.5.0-rc.1 / dev）；含空格或
			// 浏览器后缀的标题不是 TOL 主窗口。
			if rest != "" && !strings.ContainsAny(rest, " \t") {
				return true
			}
		}
	}
	return false
}

// isOwnXWindow 判定窗口是否属于 TOL 自身：
//   - pid 已知且等于自身 PID；
//   - 窗口 ID 在 `xdotool search --onlyvisible --maxdepth 1 --pid <self>` 命中的自身 ID 集合中；
//   - 仅当 pid == 0（缺失 _NET_WM_PID / getwindowpid 不支持）且不在 selfIDs 时，
//     才用已知 TOL 窗口标题兜底排除自身覆盖层 / 钉图 / 主窗口。
//
// 已知非自身 PID（>0 且 != selfPID）的窗口绝不因标题被排除：例如浏览器打开
// TOL 站点时标题为 "TOL · 程序员日常工具箱 - Google Chrome"，它不是 TOL 自身窗口。
func isOwnXWindow(w xWindow, selfPID int, selfIDs map[int]bool) bool {
	if selfPID > 0 && w.pid == selfPID {
		return true
	}
	if selfIDs != nil && selfIDs[w.id] {
		return true
	}
	if w.pid > 0 {
		return false // 已知非自身 PID：不使用标题兜底
	}
	return isOwnXWindowTitle(w.name)
}

// pickXWindowAtPoint 在按 stacking order（自底向上）排列的候选中，选包含
// 探测点且非自身的最顶层窗口（最后一个合法候选）。wins 必须是 root 的直接
// 子窗口（顶层 client，来自 search --maxdepth 1；不含 root 本身，root 由
// linuxWindowAtPoint 以 --maxdepth 0 单独识别并在调用前排除）；不能混入下层
// 应用的深层子窗口——stacking 只对顶层窗口成立。不按面积比较：顶层大窗口覆盖
// 后台小窗口时必须选顶层；同尺寸重叠选后者。
//
// 兼容性：xdotool getwindowpid 依赖窗口的 _NET_WM_PID，部分窗口没有该属性。
// 这里不因 pid<=0 丢弃候选，而是用自身窗口 ID 集合 / 标题识别自身；未知 PID
// 的合法窗口按 stacking order 参与选择，避免误选下层或退化为 false。
// 小于 minXWindowSide 的碎片（1px 辅助窗 / 输入法候选）仍跳过。
func pickXWindowAtPoint(wins []xWindow, x, y, selfPID int, selfIDs map[int]bool) (xWindow, bool) {
	var best xWindow
	found := false
	for _, w := range wins {
		if w.rect.W < minXWindowSide || w.rect.H < minXWindowSide {
			continue
		}
		if x < w.rect.X || x >= w.rect.X+w.rect.W || y < w.rect.Y || y >= w.rect.Y+w.rect.H {
			continue
		}
		if isOwnXWindow(w, selfPID, selfIDs) {
			continue
		}
		// 列表自底向上：后出现的候选在 stacking 中更高，直接覆盖前一个。
		best, found = w, true
	}
	if !found {
		return xWindow{}, false
	}
	return best, true
}

// linuxWindowAtPoint 用真实存在的 xdotool 子命令查询点下窗口的几何与名称
// （X11）：整次探测共享 linuxProbeBudget 截止时间，搜索 / 自身 ID 查询 / 每个
// 窗口的 geometry、pid、name 都受同一 ctx 约束，任一步超时立即停止返回 false。
// 按 stacking order 自顶向下惰性扫描：命中第一个非自身、包含点的顶层 client
// 即返回（不比较面积，也不必查询下面的窗口），兼顾正确性与总预算。
// X11 root 窗口（--maxdepth 0 识别）不是应用窗口，早于主循环排除，绝不作为
// 整屏候选返回。
// Wayland / 无 DISPLAY / 未安装 xdotool 时返回 false，由调用方回退。
func linuxWindowAtPoint(x, y int) (Rect, string, bool) {
	if !linuxWindowProbeAvailable() {
		return Rect{}, "", false
	}
	ctx, cancel := context.WithTimeout(context.Background(), linuxProbeBudget)
	defer cancel()
	probe := func(args ...string) (string, error) {
		if ctx.Err() != nil {
			return "", fmt.Errorf("%w: xdotool", ErrCaptureTimeout)
		}
		return runProbeContext(ctx, "xdotool", args...)
	}
	// xdotool 没有 `getwindowatpoint` 子命令（旧实现恒失败）。用 search 枚举
	// 可见窗口；必须带 --maxdepth 1，只取 root 直接子窗口（顶层 client）。
	// 不加 --maxdepth 时 xdotool search 是 BFS，会返回下层应用的深层子窗口并
	// 排在后面，反向扫描会误选下层子窗口而不是真正的顶层应用。
	// 若命名窗口为空再按 class 同样以 --maxdepth 1 枚举一次兜底。
	idsOut, err := probe("search", "--onlyvisible", "--maxdepth", "1", "--name", ".*")
	ids := parseXWindowIDs(idsOut)
	if err != nil || len(ids) == 0 {
		if ctx.Err() != nil {
			return Rect{}, "", false
		}
		classOut, cerr := probe("search", "--onlyvisible", "--maxdepth", "1", "--class", ".*")
		if cerr != nil {
			return Rect{}, "", false
		}
		ids = parseXWindowIDs(classOut)
	}
	if len(ids) == 0 {
		return Rect{}, "", false
	}
	// xdotool search 会先独立检查 root 本身：即使带 --maxdepth 1，输出仍可能把
	// root 放在真实顶层 client 之前（root 可见、无名字可被 ".*" 匹配、无
	// _NET_WM_PID）。root 不是应用窗口，若进入候选，在放开 pid==0 后会被当作
	// 整屏窗口返回——空桌面 / 仅自身覆盖层时本应 false 却返回整屏 root 矩形。
	// 用 --maxdepth 0（仅匹配 root 自身；root 可见，无需 --onlyvisible）取 root
	// ID 并在主循环前排除，不查询其 geometry/pid/name。root 查询失败（非超时）
	// 时保持原逻辑；ctx 到期则按总预算立即返回 false。
	rootIDs := map[int]bool{}
	if rootOut, rerr := probe("search", "--maxdepth", "0", "--name", ".*"); rerr == nil {
		for _, id := range parseXWindowIDs(rootOut) {
			rootIDs[id] = true
		}
	} else if ctx.Err() != nil {
		return Rect{}, "", false
	}
	if len(rootIDs) > 0 {
		filtered := make([]int, 0, len(ids))
		for _, id := range ids {
			if !rootIDs[id] {
				filtered = append(filtered, id)
			}
		}
		ids = filtered
	}
	if len(ids) == 0 {
		// 只有 root（空桌面）或 root 之外的候选都被排除：不返回 root 整屏。
		return Rect{}, "", false
	}
	selfPID := os.Getpid()
	// 自身窗口 ID 集合：部分窗口 getwindowpid 不可用（缺 _NET_WM_PID）时，
	// 用 xdotool search --maxdepth 1 --pid 得到的自身顶层窗口 ID 仍可排除自身覆盖层。
	selfIDs := map[int]bool{}
	if ownOut, oerr := probe("search", "--onlyvisible", "--maxdepth", "1", "--pid", strconv.Itoa(selfPID)); oerr == nil {
		for _, id := range parseXWindowIDs(ownOut) {
			selfIDs[id] = true
		}
	} else if ctx.Err() != nil {
		return Rect{}, "", false
	}
	// 仅处理 root 直接子窗口：XQueryTree 按自底向上返回，反向从最顶层开始，
	// 遇到第一个非自身且包含探测点的顶层窗口立即返回。后台窗口更小也不会越过
	// 顶层窗口；下层应用的深层子窗口不在列表中，不会被误选。
	for i := len(ids) - 1; i >= 0; i-- {
		if ctx.Err() != nil {
			return Rect{}, "", false
		}
		id := ids[i]
		idStr := strconv.Itoa(id)
		geo, gerr := probe("getwindowgeometry", "--shell", idStr)
		if gerr != nil {
			if ctx.Err() != nil {
				return Rect{}, "", false
			}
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
		// 自身窗口 ID 命中：无需再查 PID / 名称。
		if selfIDs[id] {
			continue
		}
		// PID 可选：缺 _NET_WM_PID / getwindowpid 失败时 pid=0，仍保留候选，
		// 之后用标题 / 自身 ID 兜底排除自身，不把合法窗口直接丢弃。
		pid := 0
		if pidOut, perr := probe("getwindowpid", idStr); perr == nil {
			if p, pok := parseXdotoolPid(pidOut); pok {
				pid = p
			}
		} else if ctx.Err() != nil {
			return Rect{}, "", false
		}
		if pid > 0 && pid == selfPID {
			continue
		}
		nameOut, nerr := probe("getwindowname", idStr)
		if nerr != nil {
			if ctx.Err() != nil {
				return Rect{}, "", false
			}
			nameOut = ""
		}
		name := strings.TrimSpace(nameOut)
		// 顶层候选：只可能是自身（标题兜底）或合法目标，命中即返回最顶层窗口。
		if isOwnXWindow(xWindow{id: id, rect: rect, pid: pid, name: name}, selfPID, selfIDs) {
			continue
		}
		return rect, name, true
	}
	return Rect{}, "", false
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
