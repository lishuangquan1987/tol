//go:build !js

package ui

import "github.com/egoist/mygo/plugins/updater"

// checkUpdatesFn 可被测试替换，避免在没有注册 updater 插件的单测进程中调用它。
var checkUpdatesFn = updater.CheckForUpdates

// checkForUpdates 打开 MyGo 更新窗口并立即检查更新（设置页「检查更新」按钮）。
// 检查 / 下载由 updater 插件完成，网络请求走 cmd/tol 注册的镜像更新源。
func (a *App) checkForUpdates() {
	checkUpdatesFn()
}
