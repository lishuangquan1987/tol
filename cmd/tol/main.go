// Command tol 是 TOL 的入口：桌面端直接运行窗口，Web 端由 mygo build -platform web 编译。
package main

import (
	"log"

	mygo "github.com/egoist/mygo"
	_ "github.com/egoist/mygo/locales/zh-Hans"
	mgo "github.com/egoist/mygo/ui"

	"github.com/lishuangquan1987/tol/ui"
)

// version 由发布流水线通过 -ldflags "-X main.version=..." 注入。
var version = "dev"

func main() {
	log.Printf("TOL %s", version)

	// 原生控件（日期、编辑器等）的文案随 MyGo 的 App Locale；
	// ant 包自身的文案走 ant.Locale（默认已是中文）。
	mygo.App.SetLocale("zh-Hans")

	app := ui.NewApp(version)
	mygo.App.WhenReady(func() {
		mygo.NewWindow(mygo.WindowOptions{
			Title:     "TOL · 程序员日常工具箱 " + version,
			Width:     1200,
			Height:    840,
			MinWidth:  960,
			MinHeight: 640,
			Content:   mgo.View(app.View),
		})
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
