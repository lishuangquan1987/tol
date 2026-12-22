//go:build !windows && !js

package platform

// SetWindowCloaked 在非 Windows 平台不提供 DWM cloaking。
func SetWindowCloaked(uintptr, bool) error { return ErrUnsupported }

// FlushWindowComposition 在非 Windows 平台无操作。
func FlushWindowComposition() {}
