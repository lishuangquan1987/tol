// Command tol 是 TOL 的入口：桌面端直接运行窗口，Web 端由 mygo build -platform web 编译。
package main

import (
	"log"

	mygo "github.com/egoist/mygo"
	mgo "github.com/egoist/mygo/ui"

	// 引入 MyGo 自带组件与对话框的简体中文翻译（快捷键录制器、系统菜单等）。
	_ "github.com/egoist/mygo/locales/zh-Hans"

	"github.com/lishuangquan1987/tol/internal/i18n"
	"github.com/lishuangquan1987/tol/ui"
)

// version 由发布流水线通过 -ldflags "-X main.version=..." 注入。
var version = "dev"

func main() {
	if tryCLI(version) {
		return
	}
	log.Printf("TOL %s", version)

	// 应用支持的语言（第一个为源语言 / 回退语言）。MyGo 会按系统首选语言
	// 选择显示语言，并持久化用户通过 SetLocale 做的选择（Web 用 localStorage）。
	mygo.App.SetLanguages(string(i18n.ZhHans), string(i18n.En))

	// 桌面端注册 MyGo 更新窗口 + GitHub 镜像更新源（Web 端为空实现）。必须在
	// App.Run 前完成，插件的首次后台检查发生在启动 10 秒后。
	setupUpdater()

	app := ui.NewApp(version)
	mygo.App.WhenReady(func() {
		win := mygo.NewWindow(mygo.WindowOptions{
			Title:     ui.WindowTitle(version),
			Width:     1200,
			Height:    840,
			MinWidth:  960,
			MinHeight: 640,
			Content:   mgo.View(app.View),
		})
		app.AttachWindow(win)
		mygo.App.OnLocaleChanged(func(lang string) {
			win.SetTitle(ui.WindowTitle(version))
			app.ApplyLocale(lang)
		})
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
