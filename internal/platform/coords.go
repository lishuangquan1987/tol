//go:build !js

package platform

import (
	"math"
	"runtime"
)

// 截图窗口探测的坐标模型
// ----------------------
// 截图图像只包含目标显示器，图像坐标是"图像内物理像素"（0..imgW-1 / 0..imgH-1）。
// 平台窗口探测 API 却使用各自的全局坐标空间：
//   - Windows: Per-Monitor DPI Aware 虚拟屏幕物理像素（多屏可有负原点、混合 DPI）；
//   - macOS:   全局屏幕点 / DIP（非 Retina 像素；System Events 的 position/size 口径）；
//   - X11:     root window 物理像素（xdotool getwindowatpoint / getwindowgeometry 口径）。
//
// 因此所有探测都必须做两步换算：
//   1) 图像内物理点 → 平台全局探测坐标（加上目标显示器的全局原点，macOS 除以缩放比）；
//   2) 平台返回的全局矩形 → 图像内物理矩形（减去原点 / 乘以缩放比），再夹到图像范围。
// 绝不可以把图像内坐标直接传给 Win32 / xdotool，也不可以把返回的全局坐标直接当选区。
//
// DisplayTarget.X/Y/Width/Height 始终是 MyGo 口径的 DIP 屏幕坐标；Scale 是物理像素 / DIP。

// probeSpace 描述窗口探测 API 使用的全局坐标空间。
type probeSpace int

const (
	probeSpaceGlobalPhysical probeSpace = iota // Windows: 虚拟屏幕物理像素
	probeSpaceGlobalDIP                        // macOS: 全局 DIP（屏幕点）
	probeSpaceRootPhysical                     // X11: root window 物理像素
)

func probeSpaceForGOOS(goos string) probeSpace {
	switch goos {
	case "windows":
		return probeSpaceGlobalPhysical
	case "darwin":
		return probeSpaceGlobalDIP
	default:
		return probeSpaceRootPhysical
	}
}

func probeScale(t DisplayTarget) float64 {
	if t.Scale <= 0 {
		return 1
	}
	return t.Scale
}

// imagePointToProbeFor 把图像内物理像素点换算为探测坐标。
// originX/originY 是目标显示器左上角在探测坐标空间中的位置：
//   - 物理空间（Windows / X11）：全局物理像素原点；
//   - DIP 空间（macOS）：目标显示器 DIP 原点（通常就是 t.X/t.Y，不使用 origin 参数）。
func imagePointToProbeFor(space probeSpace, t DisplayTarget, originX, originY, lx, ly int) (int, int) {
	if space == probeSpaceGlobalDIP {
		sc := probeScale(t)
		return t.X + int(math.Floor(float64(lx)/sc)), t.Y + int(math.Floor(float64(ly)/sc))
	}
	return originX + lx, originY + ly
}

// probeRectToImageFor 把探测 API 返回的全局矩形换算为图像内物理像素矩形，
// 并夹到 [0,imgW]×[0,imgH]。完全落在图像外或夹后为空时返回零值 Rect。
func probeRectToImageFor(space probeSpace, t DisplayTarget, originX, originY int, r Rect, imgW, imgH int) Rect {
	if imgW <= 0 || imgH <= 0 || r.W <= 0 || r.H <= 0 {
		return Rect{}
	}
	var x1, y1, x2, y2 float64
	if space == probeSpaceGlobalDIP {
		sc := probeScale(t)
		x1 = (float64(r.X) - float64(t.X)) * sc
		y1 = (float64(r.Y) - float64(t.Y)) * sc
		x2 = (float64(r.X+r.W) - float64(t.X)) * sc
		y2 = (float64(r.Y+r.H) - float64(t.Y)) * sc
	} else {
		x1 = float64(r.X - originX)
		y1 = float64(r.Y - originY)
		x2 = float64(r.X + r.W - originX)
		y2 = float64(r.Y + r.H - originY)
	}
	ix1, iy1 := int(math.Round(x1)), int(math.Round(y1))
	ix2, iy2 := int(math.Round(x2)), int(math.Round(y2))
	if ix2 < ix1 {
		ix1, ix2 = ix2, ix1
	}
	if iy2 < iy1 {
		iy1, iy2 = iy2, iy1
	}
	ix1 = clampInt(ix1, 0, imgW)
	ix2 = clampInt(ix2, 0, imgW)
	iy1 = clampInt(iy1, 0, imgH)
	iy2 = clampInt(iy2, 0, imgH)
	if ix2 <= ix1 || iy2 <= iy1 {
		return Rect{}
	}
	return Rect{X: ix1, Y: iy1, W: ix2 - ix1, H: iy2 - iy1}
}

func clampInt(v, lo, hi int) int {
	if hi < lo {
		hi = lo
	}
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func imagePointToProbe(t DisplayTarget, lx, ly int) (int, int) {
	ox, oy := probeOrigin(t)
	return imagePointToProbeFor(probeSpaceForGOOS(runtime.GOOS), t, ox, oy, lx, ly)
}

func probeRectToImage(t DisplayTarget, r Rect, imgW, imgH int) Rect {
	ox, oy := probeOrigin(t)
	return probeRectToImageFor(probeSpaceForGOOS(runtime.GOOS), t, ox, oy, r, imgW, imgH)
}

// ProbeControlAtImagePoint 探测目标显示器截图图像内物理像素 (x,y) 处的控件 /
// 窗口，返回的矩形与坐标同在图像内物理像素空间（已夹到图像范围）。
// 平台不支持探测或该点没有窗口时返回 ok=false，由调用方回退整屏 / 不吸附。
func ProbeControlAtImagePoint(t DisplayTarget, imgW, imgH, x, y int) (Rect, string, bool) {
	if imgW <= 0 || imgH <= 0 {
		return Rect{}, "", false
	}
	gx, gy := imagePointToProbe(t, clampInt(x, 0, imgW-1), clampInt(y, 0, imgH-1))
	r, label, ok := ControlRectAtPoint(gx, gy)
	if !ok {
		return Rect{}, "", false
	}
	local := probeRectToImage(t, r, imgW, imgH)
	if local.W <= 0 || local.H <= 0 {
		return Rect{}, "", false
	}
	return local, label, true
}

// ProbeWindowAtImagePoint 与 ProbeControlAtImagePoint 相同，但只做 GDI 窗口级探测
// （不依赖 UIA）。供"按下时探测已失效"的回退路径使用。
func ProbeWindowAtImagePoint(t DisplayTarget, imgW, imgH, x, y int) (Rect, string, bool) {
	if imgW <= 0 || imgH <= 0 {
		return Rect{}, "", false
	}
	gx, gy := imagePointToProbe(t, clampInt(x, 0, imgW-1), clampInt(y, 0, imgH-1))
	r, label, ok := WindowRectAtPoint(gx, gy)
	if !ok {
		return Rect{}, "", false
	}
	local := probeRectToImage(t, r, imgW, imgH)
	if local.W <= 0 || local.H <= 0 {
		return Rect{}, "", false
	}
	return local, label, true
}
