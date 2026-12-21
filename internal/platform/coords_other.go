//go:build !js && !windows

package platform

import (
	"math"
	"runtime"
)

// probeOrigin 返回目标显示器在探测坐标空间中的左上角。
//   - macOS：探测脚本使用全局 DIP / 屏幕点，原点就是 DisplayTarget 的 X/Y；
//   - X11：xdotool 使用 root window 物理像素，原点 = DIP 原点 × 缩放比
//     （X11 不支持逐显示器混合缩放时各屏缩放一致）。
func probeOrigin(t DisplayTarget) (int, int) {
	if runtime.GOOS == "darwin" {
		return t.X, t.Y
	}
	sc := probeScale(t)
	return int(math.Round(float64(t.X) * sc)), int(math.Round(float64(t.Y) * sc))
}
