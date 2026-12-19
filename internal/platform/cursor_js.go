//go:build js && wasm

package platform

// SetCursorShape 浏览器端无操作（光标由 CSS 管理）。
func SetCursorShape(string) {}
