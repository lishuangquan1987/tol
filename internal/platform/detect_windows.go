//go:build windows

package platform

import (
	"syscall"
	"unsafe"
)

var (
	procGetWindowThreadPID = user32.NewProc("GetWindowThreadProcessId")
	procWindowFromPoint    = user32.NewProc("WindowFromPoint")
	procGetAncestor        = user32.NewProc("GetAncestor")
	procGetWindowRect      = user32.NewProc("GetWindowRect")
	procIsWindowVisible    = user32.NewProc("IsWindowVisible")
	procGetWindowLongW     = user32.NewProc("GetWindowLongW")
	procChildWindowFromPt  = user32.NewProc("ChildWindowFromPoint")
	procGetTopWindow       = user32.NewProc("GetTopWindow")
	procGetWindow          = user32.NewProc("GetWindow")
	procGetWindowTextW     = user32.NewProc("GetWindowTextW")
)

const (
	gaRoot           = 2
	gwChild          = 5
	wsExLayered      = 0x00080000
	wsExTransparent  = 0x00000020
	wsChild          = 0x40000000
	maxDetectHops    = 8
	maxTitleChars    = 256
	minDetectWinSide = 8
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

// Rect 是屏幕物理像素矩形（与窗口探测 / 裁剪共用）。
type Rect struct {
	X, Y, W, H int
}

// windowFromPoint 调用 WindowFromPoint。POINT 参数按值传递（8 字节打包进一个
// uintptr 槽位，小端 X 在低 32 位）；传指针会得到 hwnd=0（ABI 不匹配）。
func windowFromPoint(pt winPoint) uintptr {
	packed := uintptr(uint32(pt.X)) | uintptr(uint32(pt.Y))<<32
	hwnd, _, _ := procWindowFromPoint.Call(packed)
	return hwnd
}

// windowUnderSkipping 在 hwnd 是自己窗口时找它下面 z 序更低的其他窗口，
// 模拟 WindowFromPoint 穿过本进程窗口的行为：用 WindowFromPoint 不行（永远命中
// 自己），改为沿 WindowFromPoint 语义枚举 z 序窗口找第一个包含 pt 且非本进程的
// 可见窗口。
func windowUnderSkipping(hwnd uintptr, pt *winPoint) uintptr {
	procGetWindowGW_HWNDNEXT := user32.NewProc("GetWindow")
	// GW_HWNDNEXT = 2
	for h, _, _ := procGetWindowGW_HWNDNEXT.Call(hwnd, 2); h != 0; h, _, _ = procGetWindowGW_HWNDNEXT.Call(h, 2) {
		if r, _, _ := procIsWindowVisible.Call(h); r == 0 {
			continue
		}
		if isOwnWindow(h) {
			continue
		}
		var wr winRect
		if r, _, _ := procGetWindowRect.Call(h, uintptr(unsafe.Pointer(&wr))); r == 0 {
			continue
		}
		if pt.X >= wr.Left && pt.X < wr.Right && pt.Y >= wr.Top && pt.Y < wr.Bottom {
			return h
		}
	}
	return 0
}

// WindowRectAtPoint 返回屏幕物理坐标点 (x, y) 下应用窗口的矩形与标题。
// 微信截图式探测：先取光标下的 HWND，沿 WS_EX_LAYERED|WS_EX_TRANSPARENT 穿透层
// 向下钻（跳过悬浮挂件），到顶级应用窗口；再在根窗口子树里找包含该点、面积最小
// 的可见子窗口，命中主窗口内的面板 / 栏目等子区域。
// 点在桌面上时返回 false，由调用方回退整屏。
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
	// 根窗口内的最深可见子窗口：面积更小才算命中，避免选到与根窗口等大的容器。
	best, bestArea := hwnd, windowArea(hwnd)
	if child, _, _ := procChildWindowFromPt.Call(hwnd, uintptr(unsafe.Pointer(&pt))); child != 0 && child != hwnd {
		if r, area, ok := deepestChild(child, &pt, windowArea(child)); ok && area < bestArea {
			best, bestArea = r, area
		}
	}
	var wr winRect
	if r, _, _ := procGetWindowRect.Call(best, uintptr(unsafe.Pointer(&wr))); r == 0 {
		return Rect{}, "", false
	}
	// WS_CHILD 窗口的 GetWindowRect 也是屏幕坐标（其父链映射由系统完成），
	// 只有手工布局的 Owner-draw 情况例外；实测主流应用均为屏幕坐标，直接使用。
	rect := Rect{X: int(wr.Left), Y: int(wr.Top), W: int(wr.Right - wr.Left), H: int(wr.Bottom - wr.Top)}
	if rect.W < minDetectWinSide || rect.H < minDetectWinSide {
		return Rect{}, "", false
	}
	return rect, windowTitle(best), true
}

// deepestChild 深度优先找包含 pt 的面积最小可见子窗口。
func deepestChild(hwnd uintptr, pt *winPoint, area int) (uintptr, int, bool) {
	if area <= 0 {
		return 0, 0, false
	}
	for child, _, _ := procGetTopWindow.Call(hwnd); child != 0; child, _, _ = procGetWindow.Call(child, gwChild) {
		if r, _, _ := procIsWindowVisible.Call(child); r == 0 {
			continue
		}
		var wr winRect
		if r, _, _ := procGetWindowRect.Call(child, uintptr(unsafe.Pointer(&wr))); r == 0 {
			continue
		}
		if pt.X < wr.Left || pt.X >= wr.Right || pt.Y < wr.Top || pt.Y >= wr.Bottom {
			continue
		}
		a := int(wr.Right-wr.Left) * int(wr.Bottom-wr.Top)
		if a <= 0 || a >= area {
			continue
		}
		if deeper, da, ok := deepestChild(child, pt, a); ok {
			return deeper, da, true
		}
		return child, a, true
	}
	return 0, 0, false
}

func windowArea(hwnd uintptr) int {
	var wr winRect
	if r, _, _ := procGetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&wr))); r == 0 {
		return 0
	}
	return int(wr.Right-wr.Left) * int(wr.Bottom-wr.Top)
}

func windowTitle(hwnd uintptr) string {
	buf := make([]uint16, maxTitleChars)
	n, _, _ := procGetWindowTextW.Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	if n == 0 {
		return ""
	}
	return syscall.UTF16ToString(buf[:n])
}
