//go:build js && wasm

package ui

import (
	mgo "github.com/egoist/mygo/ui"
	"github.com/lishuangquan1987/mygo-antdesign/v2/ant"

	"github.com/lishuangquan1987/tol/internal/i18n"
)

// netscanPageView 在 Web 端只展示桌面专属说明：存活扫描要跑系统 ping、端口扫描
// 要建立 TCP 连接，浏览器都没有这些能力。
func (a *App) netscanPageView() {
	c := mgo.Current()
	t := mgo.Untrack(c.Theme)
	lang := a.lang.Peek()
	tr := func(key string, args ...any) string { return i18n.T(lang, key, args...) }
	col := a.pageColumn(t)
	col.Children(func() {
		ant.Title(tr("netscan.title"), ant.H3)
		ant.Paragraph(tr("netscan.desc"))
		ant.Alert(tr("common.desktop_only"), ant.AlertType(ant.StatusWarning), ant.AlertDescription(tr("netscan.web_degrade")))
	})
}

// Web 端占位：共享代码（refreshOutputs / runPrimary）会引用这些入口，页面本身
// 只渲染桌面专属说明，不会真正扫描。
func (a *App) refreshNetscanOutputs() {}

func (a *App) startNetscanSweep() {}

func (a *App) cancelNetscanSweep() {}

func (a *App) startNetscanPorts() {}

func (a *App) cancelNetscanPorts() {}
