//go:build windows

package platform

import (
	"fmt"
	"math"
	"sync"
	"syscall"
	"unsafe"
)

// winDisplay 是 Win32 物理像素显示器布局与 MyGo DIP 坐标之间的映射项。
// DIP 口径与 github.com/egoist/mygo internal/windows/dipSpace 完全一致：
// 以所有显示器中最小 DPI 为基准，DIP 原点 = 物理原点 × 96 / minDPI，
// 尺寸 = 物理尺寸 × 96 / 自身 DPI。这样 ui/shot_desktop.go 从
// mygo.Screen.DisplayNearestPoint 拿到的 Bounds 才能与这里的显示器一一对应。
type winDisplay struct {
	handle uintptr
	pixel  winRect
	work   winRect // 物理像素可用工作区（rcWork，不含任务栏 / appbar）
	dipX   int
	dipY   int
	dipW   int
	dipH   int
	// 工作区的 DIP 矩形，换算口径与 MyGo 的 dipSpace.displayDIPs 一致：
	// 原点 = 显示器 DIP 原点 + 区内偏移按自身 DPI 换算；尺寸按自身 DPI 换算。
	workDipX int
	workDipY int
	workDipW int
	workDipH int
	dpi      int
	scale    float64
}

var (
	shcore                  = syscall.NewLazyDLL("shcore.dll")
	procGetDpiForMonitor    = shcore.NewProc("GetDpiForMonitor")
	procGetDpiForSystem     = user32.NewProc("GetDpiForSystem")
	procEnumDisplayMonitors = user32.NewProc("EnumDisplayMonitors")

	displayEnumMu       sync.Mutex
	displayEnumSink     func(uintptr)
	displayEnumCallback = syscall.NewCallback(func(mon, _, _, _ uintptr) uintptr {
		if displayEnumSink != nil {
			displayEnumSink(mon)
		}
		return 1
	})
)

// winFloorDiv 是向下取整除法（b > 0），与 MyGo dipSpace 的舍入行为一致。
func winFloorDiv(a, b int) int {
	q := a / b
	if a%b != 0 && a < 0 {
		q--
	}
	return q
}

// winScaled 计算 v×num/den 并四舍五入（半数进位，负数同样处理），
// 与 MyGo dipSpace.scaled 一致。
func winScaled(v, num, den int) int {
	return winFloorDiv(2*v*num+den, 2*den)
}

// systemDPIWin 返回系统 DPI，作为显示器 DPI 查询失败时的回退。
func systemDPIWin() int {
	if procGetDpiForSystem.Find() == nil {
		if d, _, _ := procGetDpiForSystem.Call(); d != 0 {
			return int(d)
		}
	}
	return 96
}

// monitorDPIWin 查询 HMONITOR 的有效 DPI，失败回退系统 DPI。
func monitorDPIWin(mon uintptr) int {
	if mon != 0 && procGetDpiForMonitor.Find() == nil {
		var dx, dy uint32
		if r, _, _ := procGetDpiForMonitor.Call(mon, 0, uintptr(unsafe.Pointer(&dx)), uintptr(unsafe.Pointer(&dy))); r == 0 && dx != 0 {
			return int(dx)
		}
	}
	return systemDPIWin()
}

// listWindowsDisplays 枚举当前所有显示器并换算 MyGo 口径的 DIP 矩形。
// 枚举过程用互斥锁串行化，避免并发探测 / 捕获互相覆盖回调 sink。
func listWindowsDisplays() []winDisplay {
	var handles []uintptr
	displayEnumMu.Lock()
	displayEnumSink = func(h uintptr) { handles = append(handles, h) }
	procEnumDisplayMonitors.Call(0, 0, displayEnumCallback, 0)
	displayEnumSink = nil
	displayEnumMu.Unlock()

	var raw []winDisplay
	for _, h := range handles {
		var mi monitorInfoEx
		mi.Size = uint32(unsafe.Sizeof(mi))
		if r, _, _ := procGetMonitorInfoW.Call(h, uintptr(unsafe.Pointer(&mi))); r == 0 {
			continue
		}
		if mi.Monitor.Right <= mi.Monitor.Left || mi.Monitor.Bottom <= mi.Monitor.Top {
			continue
		}
		dpi := monitorDPIWin(h)
		if dpi <= 0 {
			dpi = systemDPIWin()
		}
		work := mi.Work
		if work.Right <= work.Left || work.Bottom <= work.Top {
			work = mi.Monitor
		}
		raw = append(raw, winDisplay{handle: h, pixel: mi.Monitor, work: work, dpi: dpi, scale: float64(dpi) / 96})
	}
	minDPI := systemDPIWin()
	for i := range raw {
		if i == 0 || raw[i].dpi < minDPI {
			minDPI = raw[i].dpi
		}
	}
	for i := range raw {
		d := &raw[i]
		pxW := int(d.pixel.Right - d.pixel.Left)
		pxH := int(d.pixel.Bottom - d.pixel.Top)
		d.dipX = winScaled(int(d.pixel.Left), 96, minDPI)
		d.dipY = winScaled(int(d.pixel.Top), 96, minDPI)
		d.dipW = winScaled(pxW, 96, d.dpi)
		d.dipH = winScaled(pxH, 96, d.dpi)
		d.workDipX = d.dipX + winScaled(int(d.work.Left)-int(d.pixel.Left), 96, d.dpi)
		d.workDipY = d.dipY + winScaled(int(d.work.Top)-int(d.pixel.Top), 96, d.dpi)
		d.workDipW = winScaled(int(d.work.Right-d.work.Left), 96, d.dpi)
		d.workDipH = winScaled(int(d.work.Bottom-d.work.Top), 96, d.dpi)
	}
	return raw
}

// cursorMonitorRect 返回当前光标所在显示器的物理矩形（零值 DisplayTarget 的
// 兼容路径，等价于旧版 CaptureScreen 的"光标所在显示器"）。
func cursorMonitorRect() (winRect, error) {
	var pt winPoint
	if r, _, err := procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt))); r == 0 {
		return winRect{}, fmt.Errorf("GetCursorPos failed: %v", err)
	}
	rc := winRect{Left: pt.X, Top: pt.Y, Right: pt.X + 1, Bottom: pt.Y + 1}
	hmon, _, err := procMonitorFromRect.Call(uintptr(unsafe.Pointer(&rc)), monitorDefaultToNearest)
	if hmon == 0 {
		return winRect{}, fmt.Errorf("MonitorFromRect failed: %v", err)
	}
	var mi monitorInfoEx
	mi.Size = uint32(unsafe.Sizeof(mi))
	if r, _, err := procGetMonitorInfoW.Call(hmon, uintptr(unsafe.Pointer(&mi))); r == 0 {
		return winRect{}, fmt.Errorf("GetMonitorInfoW failed: %v", err)
	}
	return mi.Monitor, nil
}

func intAbs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

// resolveDisplayTarget 把 DIP 显示器描述解析成 Win32 物理像素矩形。
// 非空目标优先匹配枚举到的显示器（精确 DIP 相等 → 允许 ≤8 的舍入差 →
// 目标中心落在某显示器 DIP 矩形内），绝不按光标重新选择显示器；只有目标
// 与任何真实显示器都对不上时才把 DIP 矩形按自身 Scale 映射为物理矩形。
// 零值目标保留旧语义：光标所在显示器。
func resolveDisplayTarget(t DisplayTarget) (winRect, error) {
	if t.Width <= 0 || t.Height <= 0 {
		return cursorMonitorRect()
	}
	ds := listWindowsDisplays()
	type choice struct {
		rect       winRect
		x, y, w, h int
	}
	cands := make([]choice, 0, len(ds))
	for _, d := range ds {
		if t.WorkArea {
			cands = append(cands, choice{d.work, d.workDipX, d.workDipY, d.workDipW, d.workDipH})
		} else {
			cands = append(cands, choice{d.pixel, d.dipX, d.dipY, d.dipW, d.dipH})
		}
	}
	for _, c := range cands {
		if c.x == t.X && c.y == t.Y && c.w == t.Width && c.h == t.Height {
			return c.rect, nil
		}
	}
	best := -1
	bestScore := math.MaxInt
	for i, c := range cands {
		score := intAbs(c.x-t.X) + intAbs(c.y-t.Y) + intAbs(c.w-t.Width) + intAbs(c.h-t.Height)
		if score < bestScore {
			best, bestScore = i, score
		}
	}
	if best >= 0 && bestScore <= 8 {
		return cands[best].rect, nil
	}
	cx, cy := t.X+t.Width/2, t.Y+t.Height/2
	for _, c := range cands {
		if cx >= c.x && cx < c.x+c.w && cy >= c.y && cy < c.y+c.h {
			return c.rect, nil
		}
	}
	sc := t.Scale
	if sc <= 0 {
		sc = 1
	}
	left := int(math.Round(float64(t.X) * sc))
	top := int(math.Round(float64(t.Y) * sc))
	w := int(math.Round(float64(t.Width) * sc))
	h := int(math.Round(float64(t.Height) * sc))
	if w < 1 {
		w = 1
	}
	if h < 1 {
		h = 1
	}
	return winRect{Left: int32(left), Top: int32(top), Right: int32(left + w), Bottom: int32(top + h)}, nil
}

// displayPixelOrigin 返回目标显示器左上角在 Win32 全局物理像素空间的坐标，
// 供截图窗口探测的坐标换算使用（Windows 探测 API 接收全局物理像素）。
func displayPixelOrigin(t DisplayTarget) (int, int) {
	if r, err := resolveDisplayTarget(t); err == nil {
		return int(r.Left), int(r.Top)
	}
	sc := t.Scale
	if sc <= 0 {
		sc = 1
	}
	return int(math.Round(float64(t.X) * sc)), int(math.Round(float64(t.Y) * sc))
}
