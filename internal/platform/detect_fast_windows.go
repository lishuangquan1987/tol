//go:build windows

package platform

// FastWindowProbe 报告窗口级（GDI）探测是否可同步调用而不阻塞 UI 线程。
// Windows 上 WindowRectAtPoint 只做窗口树查询（实测远小于 1ms），可用于
// 每次指针移动的即时窗口高亮；UIA 控件级探测仍在后台停顿后细化。
func FastWindowProbe() bool { return true }
