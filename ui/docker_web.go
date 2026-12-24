//go:build js && wasm

package ui

import (
	mgo "github.com/egoist/mygo/ui"
	"github.com/lishuangquan1987/mygo-antdesign/v2/ant"

	"github.com/lishuangquan1987/tol/internal/i18n"
)

// Docker 页的全部能力依赖本机 Docker / WSL 进程，Web 端只展示桌面专属说明。
func (a *App) dockerPageView() {
	c := mgo.Current()
	t := mgo.Untrack(c.Theme)
	lang := a.lang.Peek()
	tr := func(key string, args ...any) string { return i18n.T(lang, key, args...) }
	col := a.pageColumn(t)
	col.Children(func() {
		ant.Title(tr("docker.title"), ant.H3)
		ant.Paragraph(tr("docker.desc"))
		ant.Alert(tr("common.desktop_only"), ant.AlertType(ant.StatusWarning), ant.AlertDescription(tr("docker.web_degrade")))
	})
}

// Web 端占位：共享代码（app.go 刷新 / 快捷键）会引用这两个入口，页面本身
// 只渲染桌面专属说明，不会真正执行网络或命令。
func (a *App) runDockerSearch() {}

func (a *App) refreshDockerOutputs() {}
