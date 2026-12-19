//go:build !js && !windows

package platform

// SetCursorShape 非 Windows 平台暂不支持程序化光标切换（无操作）。
func SetCursorShape(string) {}
