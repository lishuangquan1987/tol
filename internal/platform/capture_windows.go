//go:build windows

package platform

import (
	"bytes"
	"fmt"
	"image"
	"image/png"
	"syscall"
	"unsafe"
)

var (
	user32 = syscall.NewLazyDLL("user32.dll")
	gdi32  = syscall.NewLazyDLL("gdi32.dll")

	procGetCursorPos       = user32.NewProc("GetCursorPos")
	procMonitorFromRect    = user32.NewProc("MonitorFromRect")
	procGetMonitorInfoW    = user32.NewProc("GetMonitorInfoW")
	procGetDC              = user32.NewProc("GetDC")
	procReleaseDC          = user32.NewProc("ReleaseDC")
	procCreateCompatibleDC = gdi32.NewProc("CreateCompatibleDC")
	procCreateDIBSection   = gdi32.NewProc("CreateDIBSection")
	procSelectObject       = gdi32.NewProc("SelectObject")
	procDeleteObject       = gdi32.NewProc("DeleteObject")
	procDeleteDC           = gdi32.NewProc("DeleteDC")
	procBitBlt             = gdi32.NewProc("BitBlt")
)

type winPoint struct{ X, Y int32 }
type winRect struct{ Left, Top, Right, Bottom int32 }

type monitorInfoEx struct {
	Size       uint32
	Monitor    winRect
	Work       winRect
	Flags      uint32
	DeviceName [32]uint16
}

type bitmapInfoHeader struct {
	Size          uint32
	Width         int32
	Height        int32
	Planes        uint16
	BitCount      uint16
	Compression   uint32
	SizeImage     uint32
	XPelsPerMeter int32
	YPelsPerMeter int32
	ClrUsed       uint32
	ClrImportant  uint32
}

type bitmapInfo struct {
	Header bitmapInfoHeader
	Colors [1]uint32
}

const (
	monitorDefaultToNearest = 2
	srccopy                 = 0x00CC0020
	dibRGBColors            = 0
)

// CaptureScreen 抓取主屏并返回 PNG 字节（Windows 实现为光标所在显示器的物理像素画面）。
func CaptureScreen() ([]byte, error) { return CaptureScreenAt(DisplayTarget{}) }

// CaptureScreenRGBAAt 抓取光标所在显示器并直接返回图像：跳过 PNG 编码 / 解码往返
// （1920×1080 下编解码合计约 60–100ms），微信级毫秒唤起的关键路径。
func CaptureScreenRGBAAt(t DisplayTarget) (*image.RGBA, error) {
	var pt winPoint
	if r, _, err := procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt))); r == 0 {
		return nil, fmt.Errorf("GetCursorPos failed: %v", err)
	}
	rc := winRect{Left: pt.X, Top: pt.Y, Right: pt.X + 1, Bottom: pt.Y + 1}
	hmon, _, err := procMonitorFromRect.Call(uintptr(unsafe.Pointer(&rc)), monitorDefaultToNearest)
	if hmon == 0 {
		return nil, fmt.Errorf("MonitorFromRect failed: %v", err)
	}
	var mi monitorInfoEx
	mi.Size = uint32(unsafe.Sizeof(mi))
	if r, _, err := procGetMonitorInfoW.Call(hmon, uintptr(unsafe.Pointer(&mi))); r == 0 {
		return nil, fmt.Errorf("GetMonitorInfoW failed: %v", err)
	}
	return grabRect(int(mi.Monitor.Left), int(mi.Monitor.Top),
		int(mi.Monitor.Right-mi.Monitor.Left), int(mi.Monitor.Bottom-mi.Monitor.Top))
}

// CaptureScreenAt 抓取光标所在显示器。Windows 下用 GDI BitBlt 直接读屏幕 DC：
// 进程已由 MyGo 设为 Per-Monitor DPI Aware，显示器矩形与位图均为物理像素，
// 无需启动外部进程，也没有 PowerShell 窗口闪烁与启动延迟。
func CaptureScreenAt(t DisplayTarget) ([]byte, error) {
	var pt winPoint
	if r, _, err := procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt))); r == 0 {
		return nil, fmt.Errorf("GetCursorPos failed: %v", err)
	}
	// 用光标所在点构造 1×1 矩形找显示器；避免按值传 POINT 带来的 ABI 问题。
	rc := winRect{Left: pt.X, Top: pt.Y, Right: pt.X + 1, Bottom: pt.Y + 1}
	hmon, _, err := procMonitorFromRect.Call(uintptr(unsafe.Pointer(&rc)), monitorDefaultToNearest)
	if hmon == 0 {
		return nil, fmt.Errorf("MonitorFromRect failed: %v", err)
	}
	var mi monitorInfoEx
	mi.Size = uint32(unsafe.Sizeof(mi))
	if r, _, err := procGetMonitorInfoW.Call(hmon, uintptr(unsafe.Pointer(&mi))); r == 0 {
		return nil, fmt.Errorf("GetMonitorInfoW failed: %v", err)
	}
	left, top := int(mi.Monitor.Left), int(mi.Monitor.Top)
	w, h := int(mi.Monitor.Right-mi.Monitor.Left), int(mi.Monitor.Bottom-mi.Monitor.Top)
	if w <= 0 || h <= 0 {
		return nil, fmt.Errorf("invalid display size %dx%d", w, h)
	}
	img, err := grabRect(left, top, w, h)
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// grabRect 用 GDI 从屏幕 DC 复制 (left, top) 起 w×h 的物理像素区域。
// 经验证：GetDIBits 数据读取阶段在部分环境（驱动 / DC 状态组合）下稳定返回 0，
// 两阶段调用也无法绕过；改用 CreateDIBSection + BitBlt —— GDI 直接把像素写入
// 共享内存的 DIB section，完全不经过 GetDIBits，稳定可靠。
func grabRect(left, top, w, h int) (*image.RGBA, error) {
	hdcScreen, _, err := procGetDC.Call(0)
	if hdcScreen == 0 {
		return nil, fmt.Errorf("GetDC failed: %v", err)
	}
	defer procReleaseDC.Call(0, hdcScreen)

	hdcMem, _, err := procCreateCompatibleDC.Call(hdcScreen)
	if hdcMem == 0 {
		return nil, fmt.Errorf("CreateCompatibleDC failed: %v", err)
	}
	defer procDeleteDC.Call(hdcMem)

	bi := bitmapInfo{}
	bi.Header.Size = uint32(unsafe.Sizeof(bi.Header))
	bi.Header.Width = int32(w)
	bi.Header.Height = -int32(h) // 负值表示 top-down
	bi.Header.Planes = 1
	bi.Header.BitCount = 32
	bi.Header.Compression = 0 // BI_RGB

	// DIB section：GDI 把像素直接写入 bitsPtr 指向的共享内存（BGRA，top-down）。
	var bitsPtr unsafe.Pointer
	hbm, _, err := procCreateDIBSection.Call(
		hdcMem,
		uintptr(unsafe.Pointer(&bi)),
		dibRGBColors,
		uintptr(unsafe.Pointer(&bitsPtr)),
		0, 0,
	)
	if hbm == 0 {
		return nil, fmt.Errorf("CreateDIBSection failed: %v", err)
	}
	defer procDeleteObject.Call(hbm)

	old, _, _ := procSelectObject.Call(hdcMem, hbm)
	if old == 0 {
		return nil, fmt.Errorf("SelectObject failed")
	}

	r, _, err := procBitBlt.Call(
		hdcMem, 0, 0, uintptr(w), uintptr(h),
		hdcScreen, uintptr(int32(left)), uintptr(int32(top)),
		srccopy,
	)
	if r == 0 {
		procSelectObject.Call(hdcMem, old)
		return nil, fmt.Errorf("BitBlt failed: %v", err)
	}
	procSelectObject.Call(hdcMem, old)

	// 直接读 DIB section 内存（BGRA）转 RGBA。bitsPtr 由 CreateDIBSection 返回，
	// 是 GDI 管理的共享内存地址，DIB section 存续期间（defer 删除前）有效。
	bits := unsafe.Slice((*byte)(bitsPtr), w*h*4)
	out := image.NewRGBA(image.Rect(0, 0, w, h))
	for i := 0; i < w*h; i++ {
		b, g, rr := bits[i*4], bits[i*4+1], bits[i*4+2]
		out.Pix[i*4] = rr
		out.Pix[i*4+1] = g
		out.Pix[i*4+2] = b
		out.Pix[i*4+3] = 255
	}
	return out, nil
}
