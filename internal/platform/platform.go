// Package platform 收口桌面端与 Web 端的平台差异：本地键值存储、文件选择与保存、
// 页面 URL 参数等。上层 UI 与工具层只调用这里的统一函数，不直接碰 syscall/js、
// 系统对话框等平台 API。
package platform

import "errors"

// ErrUnsupported 表示当前平台不支持该能力（例如 Web 端的系统文件选择对话框）。
var ErrUnsupported = errors.New("platform: unsupported")

// ErrCaptureBackend 表示没有可用的截屏捕获后端（或处于 Wayland 等受限会话）。
var ErrCaptureBackend = errors.New("platform: no screen capture backend")

// FileFilter 是文件选择对话框的过滤条件。
type FileFilter struct {
	Name string
	Exts []string
}
