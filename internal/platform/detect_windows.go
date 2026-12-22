//go:build windows

package platform

import (
	"syscall"
	"unsafe"
)

var (
	procGetWindowThreadPID    = user32.NewProc("GetWindowThreadProcessId")
	procWindowFromPoint       = user32.NewProc("WindowFromPoint")
	procScreenToClient        = user32.NewProc("ScreenToClient")
	procRealChildWindowFromPt = user32.NewProc("RealChildWindowFromPoint")
	procGetAncestor           = user32.NewProc("GetAncestor")
	procGetWindowRect         = user32.NewProc("GetWindowRect")
	procIsWindowVisible       = user32.NewProc("IsWindowVisible")
	procGetWindowLongW        = user32.NewProc("GetWindowLongW")
	procGetTopWindow          = user32.NewProc("GetTopWindow")
	procGetWindow             = user32.NewProc("GetWindow")
	procGetWindowTextW        = user32.NewProc("GetWindowTextW")
	procGetClassNameW         = user32.NewProc("GetClassNameW")
	procGetForegroundWindow   = user32.NewProc("GetForegroundWindow")
	procIsWindowEnabled       = user32.NewProc("IsWindowEnabled")
	procDwmGetWindowAttribute = syscall.NewLazyDLL("dwmapi.dll").NewProc("DwmGetWindowAttribute")
)

const (
	gaRoot           = 2
	gwHwndNext       = 2
	gwChild          = 5
	wsExLayered      = 0x00080000
	wsExTransparent  = 0x00000020
	wsChild          = 0x40000000
	maxDetectHops    = 8
	maxTitleChars    = 256
	minDetectWinSide = 8
	// DWMWA_EXTENDED_FRAME_BOUNDS 返回不含 DWM 不可见缩放边框的可见窗口矩形。
	dwmwaExtendedFrameBounds = 9
	dwmwaCloaked             = 14
)

var currentPID = kernel32CurrentPID()

func kernel32CurrentPID() uint32 {
	k32 := syscall.NewLazyDLL("kernel32.dll")
	procGetCurrentProcessId := k32.NewProc("GetCurrentProcessId")
	pid, _, _ := procGetCurrentProcessId.Call()
	return uint32(pid)
}

// isOwnWindow 报告窗口是否属于本进程：探测时必须排除自己的覆盖层，
// 否则 WindowFromPoint 永远命中全屏覆盖层自身，窗口识别失效。
func isOwnWindow(hwnd uintptr) bool {
	var pid uint32
	procGetWindowThreadPID.Call(hwnd, uintptr(unsafe.Pointer(&pid)))
	return pid != 0 && pid == currentPID
}

// windowFromPoint 调用 WindowFromPoint。POINT 参数按值传递（8 字节打包进一个
// uintptr 槽位，小端 X 在低 32 位）；传指针会得到 hwnd=0（ABI 不匹配）。
func windowFromPoint(pt winPoint) uintptr {
	packed := uintptr(uint32(pt.X)) | uintptr(uint32(pt.Y))<<32
	hwnd, _, _ := procWindowFromPoint.Call(packed)
	return hwnd
}

// foregroundWindowHandle 返回前台窗口 HWND（WarmupUIA 用来触发 provider 加载）。
func foregroundWindowHandle() uintptr {
	hwnd, _, _ := procGetForegroundWindow.Call()
	return hwnd
}

// windowVisibleRect 返回窗口的可见矩形（屏幕物理像素）。
// GetWindowRect 对顶层窗口包含 DWM 不可见的缩放边框（阴影 / 点击热区），
// 优先用 DwmGetWindowAttribute(DWMWA_EXTENDED_FRAME_BOUNDS) 收缩到可见边框；
// DWM 不可用（老系统 / 子窗口）时回退 GetWindowRect。
func windowVisibleRect(hwnd uintptr) Rect {
	if hwnd == 0 {
		return Rect{}
	}
	var wr winRect
	if r, _, _ := procGetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&wr))); r == 0 {
		return Rect{}
	}
	toRect := func(w winRect) Rect {
		width, height := int(w.Right-w.Left), int(w.Bottom-w.Top)
		if width <= 0 || height <= 0 {
			return Rect{}
		}
		return Rect{X: int(w.Left), Y: int(w.Top), W: width, H: height}
	}
	rect := toRect(wr)
	var ext winRect
	if r, _, _ := procDwmGetWindowAttribute.Call(hwnd, dwmwaExtendedFrameBounds,
		uintptr(unsafe.Pointer(&ext)), unsafe.Sizeof(ext)); r == 0 {
		if visible := toRect(ext); visible.W > 0 && visible.H > 0 {
			rect = visible
		}
	}
	return rect
}

// windowUnderSkipping 在 hwnd 是自己窗口时找它下面 z 序更低的其他窗口，
// 模拟 WindowFromPoint 穿过本进程窗口的行为：用 WindowFromPoint 不行（永远命中
// 自己），改为沿 WindowFromPoint 语义枚举 z 序窗口找第一个包含 pt 且非本进程的
// 可见窗口。
func windowUnderSkipping(hwnd uintptr, pt *winPoint) uintptr {
	// WindowFromPoint 返回的是鼠标点下最深的子窗口；TOL 的 MyGo 覆盖层里
	// 实际命中的是 MyGoSurface 子窗口。GetWindow(hwnd, GW_HWNDNEXT) 只遍历
	// 同一父窗口下的兄弟，从子窗口出发永远走不到其他应用的顶层窗口。
	// 必须先从命中窗口爬到顶层根，再按顶层 z 序向下找非自身的可见窗口。
	if root, _, _ := procGetAncestor.Call(hwnd, gaRoot); root != 0 {
		hwnd = root
	}
	for h, _, _ := procGetWindow.Call(hwnd, gwHwndNext); h != 0; h, _, _ = procGetWindow.Call(h, gwHwndNext) {
		if r, _, _ := procIsWindowVisible.Call(h); r == 0 {
			continue
		}
		if r, _, _ := procIsWindowEnabled.Call(h); r == 0 {
			continue // WindowFromPoint 不返回已禁用的窗口（如被模态框禁用的父窗口）
		}
		if windowCloaked(h) || isDesktopShellWindow(h) {
			continue // 不可见的 UWP 虚拟窗口 / 桌面本身不是可截取的应用窗口
		}
		if ex, _, _ := procGetWindowLongW.Call(h, ^uintptr(19)); int32(ex)&(wsExLayered|wsExTransparent) == wsExLayered|wsExTransparent {
			continue // 鼠标穿透挂件由 WindowFromPoint 穿透到下方
		}
		if isOwnWindow(h) {
			continue
		}
		r := windowVisibleRect(h)
		if r.W <= 0 || r.H <= 0 {
			continue
		}
		if pt.X >= int32(r.X) && pt.X < int32(r.X+r.W) && pt.Y >= int32(r.Y) && pt.Y < int32(r.Y+r.H) {
			return h
		}
	}
	return 0
}

// windowCloaked 报告顶层窗口是否被 DWM 隐藏（UWP 后台应用常见：WS_VISIBLE
// 为真、几何覆盖整个屏幕，但用户完全看不到）。WindowFromPoint 不会命中它，
// 手工按 z 序枚举时必须使用相同的可见性口径。
func windowCloaked(hwnd uintptr) bool {
	var cloaked uint32
	if r, _, _ := procDwmGetWindowAttribute.Call(hwnd, dwmwaCloaked,
		uintptr(unsafe.Pointer(&cloaked)), unsafe.Sizeof(cloaked)); r == 0 {
		return cloaked != 0
	}
	return false
}

func windowClassName(hwnd uintptr) string {
	var buf [128]uint16
	n, _, _ := procGetClassNameW.Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	if n == 0 {
		return ""
	}
	return syscall.UTF16ToString(buf[:n])
}

// isDesktopShellWindow 报告窗口是否为桌面外壳（Progman / WorkerW）。在桌面
// 空白处探测时应返回 false，让截图回退为手动框选，而不是高亮整片桌面。
func isDesktopShellWindow(hwnd uintptr) bool {
	if hwnd == 0 {
		return false
	}
	if root, _, _ := procGetAncestor.Call(hwnd, gaRoot); root != 0 {
		hwnd = root
	}
	switch windowClassName(hwnd) {
	case "Progman", "WorkerW":
		return true
	}
	return false
}

// realChildWindowAtPoint 把屏幕点转换到 hwnd 的客户区坐标后调用
// RealChildWindowFromPoint（POINT 按值传递、坐标必须是父窗口客户区坐标）。
// ChildWindowFromPoint 系列 API 不接收屏幕坐标；直接传屏幕坐标会在窗口
// 不在 (0,0) 或 DPI 缩放时命中错误 / 返回 0。
func realChildWindowAtPoint(hwnd uintptr, screenPt winPoint) uintptr {
	cpt := screenPt
	if r, _, _ := procScreenToClient.Call(hwnd, uintptr(unsafe.Pointer(&cpt))); r == 0 {
		return 0
	}
	packed := uintptr(uint32(cpt.X)) | uintptr(uint32(cpt.Y))<<32
	child, _, _ := procRealChildWindowFromPt.Call(hwnd, packed)
	return child
}

// WindowRectAtPoint 返回屏幕物理坐标点 (x, y) 下应用窗口的矩形与标题。
// 微信截图式探测：先取光标下的 HWND，沿 WS_EX_LAYERED|WS_EX_TRANSPARENT 穿透层
// 向下钻（跳过悬浮挂件），到顶级应用窗口；再在根窗口子树里找包含该点、面积最小
// 的可见子窗口，命中主窗口内的面板 / 栏目等子区域。
// 点在桌面上时返回 false，由调用方回退整屏。
// 坐标：x/y 与返回矩形都是全局屏幕物理像素（Per-Monitor DPI Aware）。
func WindowRectAtPoint(x, y int) (Rect, string, bool) {
	pt := winPoint{X: int32(x), Y: int32(y)}
	hwnd := windowFromPoint(pt)
	// 排除本进程窗口（覆盖层 / 主窗口）：WindowFromPoint 在覆盖层打开时
	// 永远命中自己的全屏覆盖层，必须跳过才能探测到下层的应用窗口。
	for hops := 0; hwnd != 0 && isOwnWindow(hwnd) && hops < maxDetectHops; hops++ {
		hwnd = windowUnderSkipping(hwnd, &pt)
	}
	if hwnd == 0 {
		return Rect{}, "", false
	}
	if windowCloaked(hwnd) || isDesktopShellWindow(hwnd) {
		return Rect{}, "", false
	}
	// 穿透透明挂件层（两者都置位才视为穿透），最多跳 maxDetectHops 层。
	for i := 0; i < maxDetectHops; i++ {
		r1, _, _ := procGetWindowLongW.Call(hwnd, ^uintptr(19)) // GWL_EXSTYLE = -20
		ex := int32(r1)
		if ex&(wsExLayered|wsExTransparent) != wsExLayered|wsExTransparent {
			break
		}
		next := windowFromPoint(pt)
		if next == 0 || next == hwnd {
			break
		}
		hwnd = next
	}
	// 顶级应用窗口（微信高亮的是整个应用轮廓）。
	if root, _, _ := procGetAncestor.Call(hwnd, gaRoot); root != 0 {
		hwnd = root
	}
	if isDesktopShellWindow(hwnd) {
		return Rect{}, "", false
	}
	// 根窗口内的最深可见子窗口：面积更小才算命中，避免选到与根窗口等大的容器。
	best := hwnd
	bestRect := windowVisibleRect(best)
	bestArea := bestRect.W * bestRect.H
	if bestArea <= 0 {
		return Rect{}, "", false
	}
	if child := realChildWindowAtPoint(hwnd, pt); child != 0 && child != hwnd {
		if deeper, area, ok := deepestChild(child, &pt, bestArea); ok && area < bestArea {
			best, bestArea = deeper, area
		}
	}
	rect := windowVisibleRect(best)
	if rect.W < minDetectWinSide || rect.H < minDetectWinSide {
		return Rect{}, "", false
	}
	return rect, windowTitle(best), true
}

// deepestChild 深度优先找包含 pt 的面积最小可见子窗口；某个子窗口自身包含
// 探测点且没有更小的可见子窗口时，返回它自身（叶子命中）。调用方传入的
// hwnd 是 RealChildWindowFromPoint 命中的候选子窗口（本身就可能已是按钮 /
// 面板叶子），旧实现只看它的后代、无后代就返回 false，导致回退到根窗口整窗。
// limitArea 是父窗口面积：自身与每个子窗口都必须严格小于父窗口。
// 子窗口枚举必须用 GetWindow(child, GW_HWNDNEXT) 走兄弟链；用 GW_CHILD 会跳到
// 下一层子窗口，导致只能看到第一个子窗口。所有矩形均为可见屏幕物理坐标。
func deepestChild(hwnd uintptr, pt *winPoint, limitArea int) (uintptr, int, bool) {
	if hwnd == 0 || limitArea <= 0 {
		return 0, 0, false
	}
	selfRect := windowVisibleRect(hwnd)
	selfArea := selfRect.W * selfRect.H
	if selfArea <= 0 || selfArea >= limitArea {
		return 0, 0, false
	}
	if pt.X < int32(selfRect.X) || pt.X >= int32(selfRect.X+selfRect.W) ||
		pt.Y < int32(selfRect.Y) || pt.Y >= int32(selfRect.Y+selfRect.H) {
		return 0, 0, false
	}
	for child, _, _ := procGetTopWindow.Call(hwnd); child != 0; child, _, _ = procGetWindow.Call(child, gwHwndNext) {
		if child == hwnd {
			break
		}
		if r, _, _ := procIsWindowVisible.Call(child); r == 0 {
			continue
		}
		cr := windowVisibleRect(child)
		a := cr.W * cr.H
		if cr.W <= 0 || cr.H <= 0 || a <= 0 || a >= selfArea {
			continue
		}
		if pt.X < int32(cr.X) || pt.X >= int32(cr.X+cr.W) || pt.Y < int32(cr.Y) || pt.Y >= int32(cr.Y+cr.H) {
			continue
		}
		if deeper, da, ok := deepestChild(child, pt, selfArea); ok {
			return deeper, da, true
		}
		// 子窗口包含点但递归判定不可用（例如矩形在调用间隙变化）：仍以它自身为准。
		return child, a, true
	}
	// 没有更小的可见子窗口：hwnd 自身就是叶子命中。
	return hwnd, selfArea, true
}

func windowArea(hwnd uintptr) int {
	r := windowVisibleRect(hwnd)
	return r.W * r.H
}

func windowTitle(hwnd uintptr) string {
	buf := make([]uint16, maxTitleChars)
	n, _, _ := procGetWindowTextW.Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	if n == 0 {
		return ""
	}
	return syscall.UTF16ToString(buf[:n])
}
