//go:build !js

package main

import (
	mygo "github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/updater"

	"github.com/lishuangquan1987/tol/internal/i18n"
	"github.com/lishuangquan1987/tol/internal/updates"
)

// updateRepo 与 mygo.json 的 updates.github 保持一致（更新源用镜像读取它的
// GitHub Releases 清单）。
const updateRepo = "lishuangquan1987/tol"

// setupUpdater 注册 MyGo 官方更新窗口与 TOL 的镜像更新源。必须在 App.Run
// 之前调用：插件 Setup 会安排启动 10 秒后的后台检查，首次检查就会走这里的
// Source，不直接访问被国内网络屏蔽的 github.com。
//
// 只有用 `mygo build` 且 mygo.json 配置了 updates 的发行版才启用更新（写入
// 公钥与 feed）；`go run`/`go test` 等开发构建由 MyGo 自动判定为不可自我更新。
func setupUpdater() {
	mygo.Updater.SetSource(updates.NewSource(updateRepo, updates.TargetForRuntime(), nil))
	mygo.Use(updater.New(updater.Options{
		// 更新源返回的是 i18n key 错误；让 MyGo 更新窗口按当前界面语言显示
		// 明细，而不是固定中文或裸的传输层报错。
		ErrorDetail: func(err error) string {
			return i18n.FormatError(i18n.Parse(mygo.App.Locale()), err)
		},
	}))
}
