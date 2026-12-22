//go:build !windows && !js

package platform

// FastWindowProbe 在 macOS / Linux 依赖外部命令，不能在指针事件里同步调用。
func FastWindowProbe() bool { return false }
