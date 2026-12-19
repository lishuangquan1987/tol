package ui

import (
	"fmt"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	mgo "github.com/egoist/mygo/ui"
	"github.com/lishuangquan1987/mygo-antdesign/v2/ant"

	"github.com/lishuangquan1987/tol/internal/i18n"
	"github.com/lishuangquan1987/tol/internal/tools/colorx"
)

func (a *App) colorPage() {
	c := mgo.Current()
	t := mgo.Untrack(c.Theme)
	lang := a.lang.Peek()
	tr := func(key string, args ...any) string { return i18n.T(lang, key, args...) }
	col := a.pageColumn(t)
	col.Children(func() {
		ant.Title(tr("color.title"), ant.H3)
		ant.Paragraph(tr("color.desc"))

		mgo.Dynamic(func() {
			v := strings.TrimSpace(a.colorIn.Get())
			col := s.Palette.Border
			border := s.Palette.Border
			if c, err := colorx.Parse(v); err == nil {
				col = s.RGB(c.R, c.G, c.B)
				border = s.Palette.BorderStrong
			} else if v != "" {
				border = s.Palette.Danger
			}
			mgo.Box().Style(s.Width(s.Fill), s.Height(t.Space(18)), s.Background(col), s.BorderWidth(1), s.BorderColor(border), s.Radius(8))
		})

		a.inlineFieldRow(t, func() {
			ant.TextInput(a.colorIn,
				ant.Placeholder("#2563eb / rgb(37, 99, 235) / hsl(221, 83%, 53%)"),
				ant.AriaLabel(tr("color.input_aria")),
				ant.OnChange(func() { a.runColor(false) }))
		}, func() {
			ant.Button(tr("color.convert"), ant.Primary(), ant.OnClick(func() { a.runColor(true) }))
			ant.Button(tr("color.random"), ant.OnClick(a.randomColor))
			ant.Button(tr("common.fill_sample"), ant.ButtonText(), ant.OnClick(func() {
				a.colorIn.Set("#2563eb")
				a.runColor(true)
			}))
			a.clearButton(a.colorIn, a.colorOut, a.colorErr)
		})

		a.errorAlert(a.colorErr)
		a.resultCard(tr("color.result"), a.colorOut)
	})
}

func (a *App) runColor(record bool) {
	a.colorErr.Set("")
	raw := strings.TrimSpace(a.colorIn.Peek())
	if raw == "" {
		a.colorOut.Set("")
		return
	}
	c, err := colorx.Parse(raw)
	if err != nil {
		a.colorOut.Set("")
		a.colorErr.Set(a.errText(err))
		return
	}
	lines := []string{
		fmt.Sprintf("%s: %s", a.t("color.hex"), c.Hex()),
		fmt.Sprintf("%s: %s", a.t("color.rgb"), colorx.FormatRGB(c)),
		fmt.Sprintf("%s: %s", a.t("color.hsl"), colorx.FormatHSL(c)),
		fmt.Sprintf("%s: %s", a.t("color.hsv"), colorx.FormatHSV(c)),
	}
	a.colorOut.Set(strings.Join(lines, "\n"))
	if record {
		a.pushHistory("color", c.Hex())
	}
}

func (a *App) randomColor() {
	n := uint32(time.Now().UnixNano())
	n ^= n << 13
	n ^= n >> 17
	n ^= n << 5
	c := colorx.RGB{R: uint8(n >> 16), G: uint8(n >> 8), B: uint8(n)}
	a.colorIn.Set(c.Hex())
	a.runColor(true)
}
