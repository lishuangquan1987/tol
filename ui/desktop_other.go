//go:build !js

package ui

import (
	"strings"
	"unicode/utf8"

	mygo "github.com/egoist/mygo"

	"github.com/lishuangquan1987/tol/internal/i18n"
	"github.com/lishuangquan1987/tol/internal/platform"
)

// AttachWindow 注册桌面端专属能力：窗口文件拖拽、托盘、关闭/最小化到托盘与全局快捷键。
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
	a.initDesktop(win)
	a.restoreWindowBounds()
	a.trackWindowBounds()
}

// handleFileDrop 读取拖入的文件：图片切到图片工具，文本填入首页粘贴识别。
func (a *App) handleFileDrop(path string) {
	data, err := platform.ReadFile(path)
	if err != nil {
		a.setDropErr(err)
		a.navigate(pageHome)
		return
	}
	lower := strings.ToLower(path)
	if strings.HasSuffix(lower, ".png") || strings.HasSuffix(lower, ".jpg") || strings.HasSuffix(lower, ".jpeg") || strings.HasSuffix(lower, ".gif") {
		a.setImageBytes(data, path)
		a.navigate("image")
		return
	}
	if !isTextBytes(data) {
		a.setDropErr(i18n.E("home.drop_not_text"))
		a.navigate(pageHome)
		return
	}
	a.setDropErr(nil)
	a.homeIn.Set(string(data))
	a.navigate(pageHome)
	// 拖入文件不会触发 TextInput 的 OnChange；显式调度识别，让结果（或 >256 KiB
	// 的暂停提示）与粘贴文本一致，避免输入已变而结果卡仍停在旧内容 / 空状态。
	a.scheduleHomeAnalysis()
}

// setDropErr 把拖入错误显示在首页（而不是截图页专用的 shotErr，避免首页无
// 反馈、进入截图页又突然复活旧错误）；nil 清除。
func (a *App) setDropErr(err error) {
	a.homeDropErrRaw = err
	if err == nil {
		a.homeDropErr.Set("")
		return
	}
	a.homeDropErr.Set(a.errText(err))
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
