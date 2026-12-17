//go:build !js

package platform

import (
	mygo "github.com/egoist/mygo"
)

// ReadClipboardImage 读取桌面端剪贴板里的图片（PNG 字节），没有则返回 nil。
func ReadClipboardImage() []byte {
	defer func() { _ = recover() }()
	return mygo.Clipboard.ReadImage()
}
