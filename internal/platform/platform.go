// Package platform 收口桌面端与 Web 端的平台差异：本地键值存储、文件选择与保存、
// 页面 URL 参数等。上层 UI 与工具层只调用这里的统一函数，不直接碰 syscall/js、
// 系统对话框等平台 API。
package platform

import "errors"

// ErrUnsupported 表示当前平台不支持该能力（例如 Web 端的系统文件选择对话框）。
var ErrUnsupported = errors.New("platform: unsupported")

// ErrCaptureBackend 表示没有可用的截屏捕获后端（或处于 Wayland 等受限会话）。
var ErrCaptureBackend = errors.New("platform: no screen capture backend")

// ErrCapturePermission 表示系统拒绝了屏幕录制权限（macOS）。
var ErrCapturePermission = errors.New("platform: screen capture permission denied")

// DisplayTarget 描述要抓取的显示器：位置与尺寸为屏幕坐标（DIP），Scale 为缩放系数。
// 零值表示抓取主屏或整个虚拟桌面（由平台后端决定）。
type DisplayTarget struct {
	Label         string
	X, Y          int
	Width, Height int
	Scale         float64
}

// FileFilter 是文件选择对话框的过滤条件。
type FileFilter struct {
	Name string
	Exts []string
}

// PickFileData 选择本地文件并读出字节。桌面端同步弹系统对话框；Web 端弹出浏览器
// 文件选择器并在选中后异步回调（用户取消时 name 与 data 为空且 err 为 nil）。
// done 在 UI 线程（Web 为事件回调线程）执行。
func PickFileData(title string, filters []FileFilter, done func(name string, data []byte, err error)) {
	pickFileData(title, filters, done)
}

// ReadClipboardImageAsync 读取剪贴板图片（PNG/JPEG 等字节）。没有图片时返回空切片，
// 平台不支持或浏览器拒绝权限时返回 err。done 完成后调用。
func ReadClipboardImageAsync(done func(data []byte, err error)) {
	readClipboardImageAsync(done)
}
