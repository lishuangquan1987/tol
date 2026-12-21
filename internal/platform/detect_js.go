//go:build js && wasm

package platform

import "image"

// CaptureScreenRGBAAt 在浏览器端不可用。
func CaptureScreenRGBAAt(t DisplayTarget) (*image.RGBA, error) {
	data, err := CaptureScreenAt(t)
	if err != nil {
		return nil, err
	}
	return decodePNGRGBA(data)
}

// WindowRectAtPoint 浏览器端不可用。
func WindowRectAtPoint(x, y int) (Rect, string, bool) { return Rect{}, "", false }

// WarmupUIA 浏览器端无操作。
func WarmupUIA() {}

// ProbeControlAtImagePoint 浏览器端不可用。
func ProbeControlAtImagePoint(DisplayTarget, int, int, int, int) (Rect, string, bool) {
	return Rect{}, "", false
}

// ProbeWindowAtImagePoint 浏览器端不可用。
func ProbeWindowAtImagePoint(DisplayTarget, int, int, int, int) (Rect, string, bool) {
	return Rect{}, "", false
}
