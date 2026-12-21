//go:build !js && !windows

package platform

import (
	"image"
	"runtime"
)

// CaptureScreenRGBAAt 与 CaptureScreenAt 相同，但直接返回解码后的图像，
// 避免 PNG 编解码往返。非 Windows 平台仍走 PNG 管线。
func CaptureScreenRGBAAt(t DisplayTarget) (*image.RGBA, error) {
	data, err := CaptureScreenAt(t)
	if err != nil {
		return nil, err
	}
	return decodePNGRGBA(data)
}

// WindowRectAtPoint 非 Windows 平台的窗口级探测回退：macOS / Linux 的现有
// 探测本身就是窗口级（没有 Windows UIA 那样的控件级与窗口级之分），直接转发，
// 避免按下后探测失效回退整窗时恒失败退出截图。
func WindowRectAtPoint(x, y int) (Rect, string, bool) {
	switch runtime.GOOS {
	case "darwin":
		return darwinWindowAtPoint(x, y)
	case "linux":
		return linuxWindowAtPoint(x, y)
	}
	return Rect{}, "", false
}

// WarmupUIA 非 Windows 平台无操作。
func WarmupUIA() {}
