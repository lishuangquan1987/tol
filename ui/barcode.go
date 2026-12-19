package ui

import (
	"strings"

	s "github.com/egoist/mygo/style"
	mgo "github.com/egoist/mygo/ui"
	"github.com/lishuangquan1987/mygo-antdesign/v2/ant"

	"github.com/lishuangquan1987/tol/internal/i18n"
	"github.com/lishuangquan1987/tol/internal/platform"
	"github.com/lishuangquan1987/tol/internal/tools/barcodex"
)

func barcodeLabel(sym string) string {
	switch barcodex.Symbology(sym) {
	case barcodex.EAN13:
		return "barcode.sym_ean13"
	default:
		return "barcode.sym_code128"
	}
}

func (a *App) barcodePage() {
	c := mgo.Current()
	t := mgo.Untrack(c.Theme)
	lang := a.lang.Peek()
	tr := func(key string, args ...any) string { return i18n.T(lang, key, args...) }
	col := a.pageColumn(t)
	col.Children(func() {
		ant.Title(tr("barcode.title"), ant.H3)
		ant.Paragraph(tr("barcode.desc"))

		ant.Card(tr("barcode.title"), func() {
			ant.Paragraph(tr("barcode.input_label"), ant.TextStrong())
			ant.TextInput(a.barcodeIn,
				ant.Placeholder(tr("barcode.placeholder")),
				ant.AriaLabel(tr("barcode.aria"))).Style(s.Width(s.Fill))

			field := func(labelKey string, children func()) {
				mgo.Column().Style(a.fieldStyle(), s.MinWidth(t.Space(22)), s.Gap(t.Space(1))).Children(func() {
					ant.Paragraph(tr(labelKey), ant.TextStrong())
					children()
				})
			}
			symField := func() {
				mgo.Dynamic(func() {
					items := make([]ant.SelectItem[string], 0, len(barcodex.Symbologies))
					for _, sym := range barcodex.Symbologies {
						items = append(items, ant.SelectItem[string]{Label: tr(barcodeLabel(string(sym))), Value: string(sym)})
					}
					ant.SelectOf[string](a.barcodeSym, items,
						ant.AriaLabel(tr("barcode.symbology")),
						ant.OnChange(a.refreshBarcode)).Style(s.Width(s.Fill))
				})
			}
			moduleField := func() {
				ant.NumberInput(a.barcodeModule,
					ant.NumberRange(1, 8),
					ant.NumberStep(1),
					ant.AriaLabel(tr("barcode.module")),
					ant.OnChange(a.refreshBarcode)).Style(s.Width(s.Fill))
			}
			heightField := func() {
				ant.NumberInput(a.barcodeHeight,
					ant.NumberRange(24, 240),
					ant.NumberStep(10),
					ant.AriaLabel(tr("barcode.height")),
					ant.OnChange(a.refreshBarcode)).Style(s.Width(s.Fill))
			}
			if a.isMobile() {
				mgo.Column().Style(s.Width(s.Fill), s.Gap(t.Space(3))).Children(func() {
					field("barcode.symbology", symField)
					field("barcode.module", moduleField)
					field("barcode.height", heightField)
				})
			} else {
				mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(3)), s.Wrap(true), s.Align(s.End)).Children(func() {
					field("barcode.symbology", symField)
					field("barcode.module", moduleField)
					field("barcode.height", heightField)
				})
			}

			mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Wrap(true), s.Align(s.Center)).Children(func() {
				ant.Button(tr("barcode.generate"), ant.Primary(), ant.OnClick(a.runBarcode))
				ant.Button(tr("common.fill_sample"), ant.ButtonText(), ant.OnClick(a.fillBarcodeSample))
				ant.Button(tr("common.clear"), ant.ButtonText(), ant.OnClick(func() {
					a.barcodeIn.Set("")
					a.barcodeOut.Set("")
					a.barcodeErr.Set("")
					a.barcodeMsg.Set("")
					a.barcodePNG = nil
					a.barcodePNGSig.Set(a.barcodePNGSig.Peek() + 1)
				}))
				mgo.Dynamic(func() {
					_ = a.barcodePNGSig.Get()
					has := len(a.barcodePNG) > 0
					ant.Button(tr("barcode.save_png"), ant.Disabled(!has), ant.OnClick(a.saveBarcodePNG))
					ant.Button(tr("barcode.save_svg"), ant.Disabled(!has), ant.OnClick(a.saveBarcodeSVG))
				})
			})
			a.errorAlert(a.barcodeErr)
			mgo.Dynamic(func() {
				if saved := a.barcodeMsg.Get(); saved != "" {
					ant.Alert(tr("common.brand"), ant.AlertType(ant.StatusSuccess), ant.AlertDescription(tr("common.save_done", saved)))
				}
			})
		})

		ant.Card(tr("barcode.preview_title"), func() {
			mgo.Dynamic(func() {
				_ = a.barcodePNGSig.Get()
				if len(a.barcodePNG) == 0 {
					ant.Paragraph(tr("barcode.empty"), ant.TextSecondary())
					return
				}
				if bm, err := mgo.DecodeBitmap(a.barcodePNG); err == nil {
					ant.Image(bm, ant.ImageWidth(70), ant.ImagePreview(true))
				}
			})
		})

		a.resultCard(tr("barcode.svg_title"), a.barcodeOut)
	})
}

func (a *App) runBarcode() { a.renderBarcode(true) }

func (a *App) refreshBarcode() {
	if a.barcodeIn.Peek() == "" {
		return
	}
	if a.barcodeOut.Peek() != "" || a.barcodeErr.Peek() != "" {
		a.renderBarcode(false)
	}
}

func (a *App) renderBarcode(record bool) {
	a.barcodeErr.Set("")
	a.barcodeMsg.Set("")
	content := a.barcodeIn.Peek()
	sym := barcodex.Symbology(a.barcodeSym.Peek())
	module := int(a.barcodeModule.Peek())
	height := int(a.barcodeHeight.Peek())
	svg, err := barcodex.SVG(content, sym, module, height)
	if err != nil {
		a.barcodeOut.Set("")
		a.barcodePNG = nil
		a.barcodePNGSig.Set(a.barcodePNGSig.Peek() + 1)
		a.barcodeErr.Set(a.errText(err))
		return
	}
	pngData, err := barcodex.PNG(content, sym, module, height)
	if err != nil {
		a.barcodeOut.Set("")
		a.barcodePNG = nil
		a.barcodePNGSig.Set(a.barcodePNGSig.Peek() + 1)
		a.barcodeErr.Set(a.errText(err))
		return
	}
	a.barcodeOut.Set(svg)
	a.barcodePNG = pngData
	a.barcodePNGSig.Set(a.barcodePNGSig.Peek() + 1)
	if record {
		a.pushHistory("barcode", content)
	}
}

func (a *App) fillBarcodeSample() {
	key := "barcode.sample"
	if barcodex.Symbology(a.barcodeSym.Peek()) == barcodex.EAN13 {
		key = "barcode.sample_ean"
	}
	a.barcodeIn.Set(a.t(key))
	a.renderBarcode(true)
}

func (a *App) saveBarcodePNG() {
	if len(a.barcodePNG) == 0 {
		a.renderBarcode(false)
		if len(a.barcodePNG) == 0 {
			return
		}
	}
	a.barcodeErr.Set("")
	a.barcodeMsg.Set("")
	saved, err := platform.SaveFile(a.t("barcode.save_png"), "tol-barcode.png", a.barcodePNG)
	if err != nil {
		a.barcodeErr.Set(a.errText(err))
		return
	}
	if saved != "" {
		a.barcodeMsg.Set(saved)
	}
}

func (a *App) saveBarcodeSVG() {
	svg := strings.TrimSpace(a.barcodeOut.Peek())
	if svg == "" {
		a.renderBarcode(false)
		svg = strings.TrimSpace(a.barcodeOut.Peek())
		if svg == "" {
			return
		}
	}
	a.barcodeErr.Set("")
	a.barcodeMsg.Set("")
	saved, err := platform.SaveFile(a.t("barcode.save_svg"), "tol-barcode.svg", []byte(svg))
	if err != nil {
		a.barcodeErr.Set(a.errText(err))
		return
	}
	if saved != "" {
		a.barcodeMsg.Set(saved)
	}
}
