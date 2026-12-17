package ui

import (
	"strings"

	s "github.com/egoist/mygo/style"
	mgo "github.com/egoist/mygo/ui"
	"github.com/lishuangquan1987/mygo-antdesign/v2/ant"

	"github.com/lishuangquan1987/tol/internal/i18n"
	"github.com/lishuangquan1987/tol/internal/tools/qrx"
)

func (a *App) qrPage() {
	c := mgo.Current()
	t := mgo.Untrack(c.Theme)
	lang := a.lang.Peek()
	tr := func(key string, args ...any) string { return i18n.T(lang, key, args...) }
	col := mgo.Column().Style(s.Width(s.Fill), s.Padding(t.Space(5)), s.Gap(t.Space(4)))
	col.Children(func() {
		ant.Title(tr("qr.title"), ant.H3)
		ant.Paragraph(tr("qr.desc"))

		ant.TextArea(a.qrIn,
			ant.Placeholder(tr("qr.placeholder")),
			ant.TextAreaRows(3),
			ant.AriaLabel(tr("qr.aria")))

		mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(3)), s.Wrap(true), s.Align(s.Center)).Children(func() {
			ant.Paragraph(tr("qr.level"), ant.TextStrong())
			mgo.Dynamic(func() {
				ant.Segmented(a.qrLevel, qrx.Levels)
			})
			ant.Button(tr("common.fill_sample"), ant.ButtonText(), ant.OnClick(func() { a.qrIn.Set(tr("qr.sample")) }))
			ant.Button(tr("qr.generate"), ant.Primary(), ant.OnClick(a.runQR))
		})

		a.errorAlert(a.qrErr)

		mgo.Dynamic(func() {
			text := a.qrIn.Get()
			ant.Card(tr("qr.preview_title"), func() {
				if strings.TrimSpace(text) == "" {
					ant.Paragraph(tr("qr.empty"), ant.TextSecondary())
					return
				}
				ant.QRCode(text, ant.QRCodeSizeDIP(200))
			})
		})

		a.resultCard(tr("qr.svg_title"), a.qrOut)
	})
}

func (a *App) runQR() {
	content := a.qrIn.Peek()
	level := "M"
	if idx := a.qrLevel.Peek(); idx >= 0 && idx < len(qrx.Levels) {
		level = qrx.Levels[idx]
	}
	svg, err := qrx.SVG(strings.TrimSpace(content), level)
	a.qrErr.Set("")
	if err != nil {
		a.qrErr.Set(a.errText(err))
		a.qrOut.Set("")
		return
	}
	a.qrOut.Set(svg)
	a.pushHistory("qr", content)
}
