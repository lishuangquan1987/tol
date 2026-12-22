//go:build windows

package platform

import (
	"errors"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

var procDwmFlush = syscall.NewLazyDLL("dwmapi.dll").NewProc("DwmFlush")

// SetWindowCloaked 通过 DWM cloaking 让窗口在合成器里立即消失 / 恢复，不播放
// DWM 淡出 / 淡入过渡。截图隐藏主窗口时先用它把窗口移出合成画面，再调用 Hide，
// 避免抓进淡出残影，也无需固定等待一整个过渡动画。
func SetWindowCloaked(hwnd uintptr, cloaked bool) error {
	if hwnd == 0 {
		return errors.New("window handle is zero")
	}
	v := int32(0)
	if cloaked {
		v = 1
	}
	return windows.DwmSetWindowAttribute(
		windows.HWND(hwnd), uint32(windows.DWMWA_CLOAK), unsafe.Pointer(&v), uint32(unsafe.Sizeof(v)),
	)
}

// FlushWindowComposition 等待 DWM 合成一帧，确保 cloaking 对随后抓屏可见。
func FlushWindowComposition() {
	if procDwmFlush.Find() == nil {
		_, _, _ = procDwmFlush.Call()
	}
}
