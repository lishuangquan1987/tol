//go:build windows

package platform

// probeOrigin 返回目标显示器在 Win32 全局物理像素空间的左上角。
// 混合 DPI 多屏时 DIP 原点并不等于"物理原点 / 自身缩放"（MyGo 以最小 DPI
// 为基准摆放各屏），所以必须从枚举到的显示器布局解析，而不是用 t.X*t.Scale。
func probeOrigin(t DisplayTarget) (int, int) {
	return displayPixelOrigin(t)
}
