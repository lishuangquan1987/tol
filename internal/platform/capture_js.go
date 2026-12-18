//go:build js && wasm

package platform

// CaptureScreen 在浏览器端不可用。
func CaptureScreen() ([]byte, error) { return nil, ErrUnsupported }

// CaptureScreenAt 在浏览器端不可用。
func CaptureScreenAt(DisplayTarget) ([]byte, error) { return nil, ErrUnsupported }
