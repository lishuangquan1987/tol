package ui

import (
	mgo "github.com/egoist/mygo/ui"
	"github.com/lishuangquan1987/mygo-antdesign/v2/ant"

	"github.com/lishuangquan1987/tol/internal/i18n"
)

// passwordPage 是「密码生成」页：从原哈希页拆出，长度 / 字符集改动 180 ms 后自动重生成，
// 并显示 4 段强度条与文字强度（生成与自动重生成逻辑仍在 hash.go）。
func (a *App) passwordPage() {
	c := mgo.Current()
	t := mgo.Untrack(c.Theme)
	lang := a.lang.Peek()
	tr := func(key string, args ...any) string { return i18n.T(lang, key, args...) }
	col := a.pageColumn(t)
	col.Children(func() {
		ant.Title(tr("tool.password.name"), ant.H3)
		ant.Paragraph(tr("password.desc"))
		a.passwordBody(t, tr)
	})
}
