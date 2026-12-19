//go:build !js

package ui

import mygo "github.com/egoist/mygo"

// postUI 把 fn 调度到主线程执行（信号只能在主线程写，见 mygo ui/doc.go）。
// 后台 goroutine 完成后统一通过它更新信号；实现走 Window.Update：主线程
// 执行、批量提交信号、随后触发重绘。窗口未附加时退回 RunOnMain。
func (a *App) postUI(fn func()) {
	if a.mainWin != nil {
		a.mainWin.Update(fn)
		return
	}
	mygo.RunOnMain(fn)
}
