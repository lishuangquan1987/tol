package ui

import (
	s "github.com/egoist/mygo/style"
	mgo "github.com/egoist/mygo/ui"
	"github.com/lishuangquan1987/mygo-antdesign/v2/ant"

	"github.com/lishuangquan1987/tol/internal/i18n"
)

// cidrPage 是「CIDR 计算」页：从原「URL 解析与 CIDR」拆出。解析逻辑在 net.go
// （runCIDR / scheduleCIDR / clearCIDR / cidrInfoCard）。
func (a *App) cidrPage() {
	c := mgo.Current()
	t := mgo.Untrack(c.Theme)
	lang := a.lang.Peek()
	tr := func(key string, args ...any) string { return i18n.T(lang, key, args...) }
	col := a.pageColumn(t)
	col.Children(func() {
		ant.Title(tr("tool.cidr.name"), ant.H3)
		ant.Paragraph(tr("cidr.desc"))
		a.inlineFieldRow(t, func() {
			ant.TextInput(a.cidrIn,
				ant.Placeholder(tr("net.cidr_placeholder")),
				ant.AriaLabel(tr("net.cidr_aria")),
				ant.OnChange(a.scheduleCIDR)).Style(s.Width(s.Fill))
		}, func() {
			ant.Button(tr("net.cidr_run"), ant.Primary(), ant.OnClick(a.runCIDR))
			ant.Button(tr("common.fill_sample"), ant.ButtonText(), ant.OnClick(func() {
				a.cidrIn.Set(tr("net.cidr_sample"))
				a.runCIDR()
			}))
			ant.Button(tr("common.clear"), ant.ButtonText(), ant.OnClick(a.clearCIDR))
		})
		mgo.Dynamic(func() {
			if a.cidrAutoPaused.Get() {
				ant.Alert(tr("net.pause_title"), ant.AlertType(ant.StatusWarning), ant.AlertDescription(tr("net.pause_desc", netAutoMaxBytes/1024)))
			}
		})
		a.errorAlert(a.cidrErr)
		a.cidrInfoCard(t, tr)
	})
}
