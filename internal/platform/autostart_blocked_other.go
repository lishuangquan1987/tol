//go:build !windows && !js

package platform

// autostartBlocked：macOS / Linux 没有系统级「启动应用」禁用状态，恒为未禁用。
func autostartBlocked() bool { return false }
