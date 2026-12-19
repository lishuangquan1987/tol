//go:build !js && !windows

package platform

import "image"

// CaptureScreenRGBAAt 与 CaptureScreenAt 相同，但直接返回解码后的图像，
// 避免 PNG 编解码往返。非 Windows 平台仍走 PNG 管线。
func CaptureScreenRGBAAt(t DisplayTarget) (*image.RGBA, error) {
	data, err := CaptureScreenAt(t)
	if err != nil {
		return nil, err
	}
	return decodePNGRGBA(data)
}

// WindowRectAtPoint 非 Windows 平台暂无窗口探测（macOS / Linux 后续接入）。
func WindowRectAtPoint(x, y int) (Rect, string, bool) { return Rect{}, "", false }

// WarmupUIA 非 Windows 平台无操作。
func WarmupUIA() {}
