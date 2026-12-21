//go:build !js

package platform

import (
	"os"
	"path/filepath"

	mygo "github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/preferences"

	"github.com/lishuangquan1987/tol/internal/i18n"
)

// IsDesktop 报告当前是否为桌面端构建。
func IsDesktop() bool { return true }

// ReadFile 读取用户选择的本地文件（单文件上限 MaxReadFileBytes）。
func ReadFile(path string) ([]byte, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, i18n.E("err.platform.read_failed_detail", err)
	}
	if info.IsDir() {
		return nil, i18n.E("err.platform.not_a_file")
	}
	if info.Size() > MaxReadFileBytes {
		return nil, i18n.E("err.platform.file_too_large", MaxReadFileBytes>>20)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, i18n.E("err.platform.read_failed_detail", err)
	}
	return data, nil
}

// WriteClipboardImage 把 PNG 图片写入系统剪贴板。
func WriteClipboardImage(data []byte) error {
	defer func() { _ = recover() }()
	return mygo.Clipboard.WriteImage(data)
}

// WriteClipboardText 把纯文本写入系统剪贴板。
func WriteClipboardText(text string) error {
	defer func() { _ = recover() }()
	mygo.Clipboard.WriteText(text)
	return nil
}

// StoreGet 读取桌面端偏好文件里的字符串值。
func StoreGet(key string) (string, bool) {
	var v string
	if !preferences.Get("store."+key, &v) {
		return "", false
	}
	return v, true
}

// StoreSet 写入桌面端偏好文件（用户数据目录下的 preferences.json）。
func StoreSet(key, value string) error {
	return preferences.Set("store."+key, value)
}

// StoreDelete 删除桌面端偏好文件里的值。
func StoreDelete(key string) {
	_ = preferences.Delete("store." + key)
}

// URLParam 在桌面端没有页面 URL 参数。
func URLParam(string) string { return "" }

// SetURLParam 在桌面端没有页面地址，空操作。
func SetURLParam(string, string) {}

// PageURL 在桌面端没有页面地址。
func PageURL() string { return "" }

// PickFile 打开系统文件选择对话框；用户取消时返回空字符串。
func PickFile(title string, filters []FileFilter) (string, error) {
	opts := mygo.OpenDialogOptions{Title: title}
	for _, f := range filters {
		opts.Filters = append(opts.Filters, mygo.FileFilter{Name: f.Name, Extensions: f.Exts})
	}
	paths, err := mygo.Dialog.Open(opts)
	if err != nil {
		return "", err
	}
	if len(paths) == 0 {
		return "", nil
	}
	return paths[0], nil
}

// SaveFile 弹出系统保存对话框并写入文件；用户取消时返回空字符串。
func SaveFile(title, defaultName string, data []byte) (string, error) {
	return SaveFileFor(title, defaultName, data, nil)
}

// SaveFileFor 与 SaveFile 相同，但可指定父窗口（parent 为 *mygo.Window），
// 让模态保存对话框挂在置顶覆盖层之上而不是被它遮挡。
func SaveFileFor(title, defaultName string, data []byte, parent any) (string, error) {
	opts := mygo.SaveDialogOptions{Title: title, DefaultPath: defaultName}
	if w, ok := parent.(*mygo.Window); ok && w != nil {
		opts.Parent = w
	}
	path, err := mygo.Dialog.Save(opts)
	if err != nil {
		return "", err
	}
	if path == "" {
		return "", nil
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		return "", err
	}
	return path, nil
}

// ViewportWidth 在桌面端没有“视口宽度”概念，返回 0（由窗口内容尺寸决定布局）。
func ViewportWidth() int { return 0 }

func pickFileData(title string, filters []FileFilter, done func(name string, data []byte, err error)) {
	path, err := PickFile(title, filters)
	if err != nil {
		done("", nil, err)
		return
	}
	if path == "" {
		done("", nil, nil)
		return
	}
	data, err := ReadFile(path)
	if err != nil {
		done(filepath.Base(path), nil, err)
		return
	}
	done(filepath.Base(path), data, nil)
}

func readClipboardImageAsync(done func(data []byte, err error)) {
	done(ReadClipboardImage(), nil)
}
