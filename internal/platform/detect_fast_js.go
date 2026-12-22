//go:build js && wasm

package platform

// FastWindowProbe 在 Web 端不可用。
func FastWindowProbe() bool { return false }
