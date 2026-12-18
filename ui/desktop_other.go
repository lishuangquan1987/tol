//go:build !js

package ui

import (
	"strings"
	"unicode/utf8"

	mygo "github.com/egoist/mygo"

	"github.com/lishuangquan1987/tol/internal/platform"
)

// AttachWindow 注册桌面端专属能力：窗口文件拖拽与截图全局快捷键。
func (a *App) AttachWindow(win *mygo.Window) {
	if win == nil {
		return
	}
	a.mainWin = win
	win.OnFileDrop(func(e *mygo.FileDropEvent) {
		if e == nil || len(e.Paths) == 0 {
			return
		}
		a.handleFileDrop(e.Paths[0])
	})
	_ = mygo.GlobalShortcut.RegisterWith(shotHotkey, mygo.GlobalShortcutOptions{
		ID:          "tol-screenshot",
		Description: "TOL screenshot",
	}, a.startShot)
}

// handleFileDrop 读取拖入的文件：图片切到图片工具，文本填入首页粘贴识别。
func (a *App) handleFileDrop(path string) {
	data, err := platform.ReadFile(path)
	if err != nil {
		a.shotErr.Set(a.errText(err))
		return
	}
	lower := strings.ToLower(path)
	if strings.HasSuffix(lower, ".png") || strings.HasSuffix(lower, ".jpg") || strings.HasSuffix(lower, ".jpeg") || strings.HasSuffix(lower, ".gif") {
		a.setImageBytes(data, path)
		a.navigate("image")
		return
	}
	if !isTextBytes(data) {
		a.shotErr.Set(a.t("common.desktop_only"))
		return
	}
	a.homeIn.Set(string(data))
	a.navigate(pageHome)
}

func isTextBytes(data []byte) bool {
	if len(data) > 2<<20 {
		return false
	}
	for _, b := range data {
		if b == 0 {
			return false
		}
	}
	return utf8.Valid(data)
}
