package ui

import (
	"encoding/base64"
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	mgo "github.com/egoist/mygo/ui"
	"github.com/lishuangquan1987/mygo-antdesign/v2/ant"

	"github.com/lishuangquan1987/tol/internal/i18n"
	"github.com/lishuangquan1987/tol/internal/platform"
	"github.com/lishuangquan1987/tol/internal/tools/qrx"
)

var qrTplKinds = []string{"text", "url", "wifi", "vcard", "sms", "geo", "email", "tel"}
var qrTplLabelKeys = []string{"qr.tpl.text", "qr.tpl.url", "qr.tpl.wifi", "qr.tpl.vcard", "qr.tpl.sms", "qr.tpl.geo", "qr.tpl.email", "qr.tpl.tel"}

func (a *App) qrPage() {
	c := mgo.Current()
	t := mgo.Untrack(c.Theme)
	lang := a.lang.Peek()
	tr := func(key string, args ...any) string { return i18n.T(lang, key, args...) }
	col := a.pageColumn(t)
	col.Children(func() {
		ant.Title(tr("qr.title"), ant.H3)
		ant.Paragraph(tr("qr.desc"))

		textArea(a.qrIn,
			ant.Placeholder(tr("qr.placeholder")),
			ant.TextAreaRows(3),
			ant.AriaLabel(tr("qr.aria")))

		ant.Paragraph(tr("qr.batch_hint"), ant.TextSecondary())

		mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(3)), s.Wrap(true), s.Align(s.Center)).Children(func() {
			ant.Paragraph(tr("qr.level"), ant.TextStrong())
			mgo.Dynamic(func() {
				ant.Segmented(a.qrLevel, qrx.Levels)
			})
		})
		colorField := func(labelKey string, sig *mgo.Signal[string], fallback string) {
			mgo.Column().Style(a.fieldStyle(), s.MinWidth(t.Space(24)), s.Gap(t.Space(1))).Children(func() {
				ant.Paragraph(tr(labelKey), ant.TextStrong())
				mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(1)), s.Align(s.Center)).Children(func() {
					mgo.Dynamic(func() {
						v := strings.TrimSpace(sig.Get())
						if v == "" {
							v = fallback
						}
						c := s.Palette.Border
						border := s.Palette.BorderStrong
						if cc, err := s.ParseHex(v); err == nil {
							c = cc
						} else {
							border = s.Palette.Danger
						}
						mgo.Box().Style(s.Width(t.Space(5)), s.Height(t.Space(5)), s.Background(c), s.BorderWidth(1), s.BorderColor(border), s.Radius(4))
					})
					mgo.Column().Style(s.Width(s.Fill), s.Grow(1)).Children(func() {
						ant.TextInput(sig, ant.AriaLabel(tr(labelKey)), ant.Placeholder(fallback))
					})
				})
			})
		}
		mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(3)), s.Wrap(true), s.Align(s.End)).Children(func() {
			colorField("qr.dark", a.qrDark, "#000000")
			colorField("qr.light", a.qrLight, "#ffffff")
		})
		mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Wrap(true), s.Align(s.Center)).Children(func() {
			ant.Button(tr("common.fill_sample"), ant.ButtonText(), ant.OnClick(func() { a.qrIn.Set(tr("qr.sample")) }))
			ant.Button(tr("qr.generate"), ant.Primary(), ant.OnClick(a.runQR))
			ant.Button(tr("qr.batch_zip"), ant.OnClick(a.runQRBatch))
			ant.Button(tr("common.clear"), ant.ButtonText(), ant.OnClick(func() {
				a.qrIn.Set("")
				a.qrOut.Set("")
				a.qrErr.Set("")
				a.qrPNGErr.Set("")
				a.qrPNG = nil
				a.qrPNGFor = ""
				a.qrPNGSig.Set(a.qrPNGSig.Peek() + 1)
			}))
		})

		a.errorAlert(a.qrErr)

		previewCard := func() {
			mgo.Dynamic(func() {
				text := a.qrIn.Get()
				_ = a.qrPNGSig.Get()
				ant.Card(tr("qr.preview_title"), func() {
					if strings.TrimSpace(text) == "" {
						ant.Paragraph(tr("qr.empty"), ant.TextSecondary())
						return
					}
					if len(a.qrPNG) > 0 && a.qrPNGFor == strings.TrimSpace(text) {
						if bm, err := mgo.DecodeBitmap(a.qrPNG); err == nil {
							ant.Image(bm, ant.ImageWidth(56), ant.ImagePreview(true))
							return
						}
					}
					ant.QRCode(text, ant.QRCodeSizeDIP(200))
				})
			})
		}
		logoCard := func() {
			ant.Card(tr("qr.logo_title"), func() {
				mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Wrap(true)).Children(func() {
					ant.Button(tr("qr.logo_pick"), ant.OnClick(a.pickQRLogoFile))
					ant.Button(tr("qr.logo_clip"), ant.OnClick(a.pickQRLogoClip))
					ant.Button(tr("qr.logo_clear"), ant.ButtonText(), ant.OnClick(func() {
						a.qrLogo = nil
						a.qrPNG = nil
						a.qrPNGFor = ""
						a.qrPNGErr.Set("")
						a.qrPNGSig.Set(a.qrPNGSig.Peek() + 1)
					}))
					ant.Button(tr("qr.save_png"), ant.OnClick(a.saveQRPNG))
				})
				mgo.Dynamic(func() {
					if name := a.qrSave.Get(); name != "" {
						ant.Alert(tr("common.brand"), ant.AlertType(ant.StatusSuccess), ant.AlertDescription(tr("common.save_done", name)))
					}
				})
				mgo.Dynamic(func() {
					_ = a.qrPNGSig.Get()
					if len(a.qrLogo) > 0 {
						ant.Paragraph(tr("qr.logo_loaded", len(a.qrLogo)), ant.TextSecondary())
					}
					if e := a.qrPNGErr.Get(); e != "" {
						ant.Paragraph(e, ant.TextSecondary())
					}
				})
			})
		}
		if a.isMobile() {
			mgo.Column().Style(s.Width(s.Fill), s.Gap(t.Space(3))).Children(func() {
				previewCard()
				logoCard()
			})
		} else {
			mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(3)), s.Wrap(true)).Children(func() {
				mgo.Column().Style(s.Width(s.Fill), s.Grow(1)).Children(previewCard)
				mgo.Column().Style(s.Width(s.Fill), s.Grow(1)).Children(logoCard)
			})
		}

		a.resultCard(tr("qr.svg_title"), a.qrOut)

		// 模板生成
		ant.Card(tr("qr.template_title"), func() {
			kindSelect := func() {
				mgo.Dynamic(func() {
					items := make([]ant.SelectItem[string], 0, len(qrTplKinds))
					for i, k := range qrTplKinds {
						items = append(items, ant.SelectItem[string]{Label: tr(qrTplLabelKeys[i]), Value: k})
					}
					ant.SelectOf[string](a.qrTplName, items, ant.AriaLabel(tr("qr.template_kind"))).Style(s.Width(s.Fill))
				})
			}
			if a.isMobile() {
				mgo.Column().Style(s.Width(s.Fill), s.Gap(t.Space(2))).Children(func() {
					ant.Paragraph(tr("qr.template_kind"), ant.TextStrong())
					kindSelect()
					ant.Button(tr("qr.template_apply"), ant.Primary(), ant.OnClick(a.applyQRTemplate))
				})
			} else {
				mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Align(s.End)).Children(func() {
					mgo.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(t.Space(1))).Children(func() {
						ant.Paragraph(tr("qr.template_kind"), ant.TextStrong())
						kindSelect()
					})
					ant.Button(tr("qr.template_apply"), ant.Primary(), ant.OnClick(a.applyQRTemplate))
				})
			}
			mgo.DynamicOn(a.qrTplName.Get, func(kind string) {
				a.qrTemplateFields(kind, tr, t)
			})
		})

		// 反向解码
		ant.Card(tr("qr.decode_title"), func() {
			ant.Paragraph(tr("qr.decode_desc"), ant.TextSecondary())
			textArea(a.qrDecB64,
				ant.Placeholder(tr("qr.decode_placeholder")),
				ant.TextAreaRows(3),
				ant.AriaLabel(tr("qr.decode_placeholder")))
			mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Wrap(true), s.Align(s.Center)).Children(func() {
				ant.Button(tr("qr.decode_btn"), ant.Primary(), ant.OnClick(a.decodeQRFromText))
				ant.Button(tr("qr.decode_pick"), ant.OnClick(a.decodeQRFromFile))
				ant.Button(tr("qr.decode_clip"), ant.OnClick(a.decodeQRFromClip))
			})
			a.errorAlert(a.qrDecErr)
			a.resultCard(tr("qr.decode_result"), a.qrDecOut)
		})
	})
}

func (a *App) qrLevelName() string {
	if idx := a.qrLevel.Peek(); idx >= 0 && idx < len(qrx.Levels) {
		return qrx.Levels[idx]
	}
	return "M"
}

// normalizeQRColor 校验并规范化颜色为 #rrggbb；空输入返回 fallback。
func normalizeQRColor(v, fallback string) (string, bool) {
	v = strings.TrimSpace(v)
	if v == "" {
		return fallback, true
	}
	c, err := s.ParseHex(v)
	if err != nil {
		return "", false
	}
	return fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B), true
}

func (a *App) runQR() {
	content := a.qrIn.Peek()
	level := a.qrLevelName()
	a.qrErr.Set("")
	a.qrPNGErr.Set("")
	a.qrSave.Set("")
	dark, ok := normalizeQRColor(a.qrDark.Peek(), "#000000")
	if !ok {
		a.qrErr.Set(a.t("err.qr.color", a.qrDark.Peek()))
		a.qrOut.Set("")
		a.qrPNG = nil
		a.qrPNGFor = ""
		a.qrPNGSig.Set(a.qrPNGSig.Peek() + 1)
		return
	}
	light, ok := normalizeQRColor(a.qrLight.Peek(), "#ffffff")
	if !ok {
		a.qrErr.Set(a.t("err.qr.color", a.qrLight.Peek()))
		a.qrOut.Set("")
		a.qrPNG = nil
		a.qrPNGFor = ""
		a.qrPNGSig.Set(a.qrPNGSig.Peek() + 1)
		return
	}
	svg, err := qrx.SVGColor(strings.TrimSpace(content), level, dark, light)
	if err != nil {
		a.qrErr.Set(a.errText(err))
		a.qrOut.Set("")
		a.qrPNG = nil
		a.qrPNGFor = ""
		a.qrPNGSig.Set(a.qrPNGSig.Peek() + 1)
		return
	}
	a.qrOut.Set(svg)
	pngData, err := qrx.EncodePNGStyled(strings.TrimSpace(content), level, 480, a.qrLogo, dark, light)
	if err != nil {
		a.qrPNG = nil
		a.qrPNGFor = ""
		a.qrPNGErr.Set(a.errText(err))
	} else {
		a.qrPNG = pngData
		a.qrPNGFor = strings.TrimSpace(content)
	}
	a.qrPNGSig.Set(a.qrPNGSig.Peek() + 1)
	a.pushHistory("qr", content)
}

func (a *App) runQRBatch() {
	a.qrSave.Set("")
	lines := strings.Split(a.qrIn.Peek(), "\n")
	data, err := qrx.BatchZIP(lines, a.qrLevelName(), 480, a.qrLogo)
	if err != nil {
		a.qrErr.Set(a.errText(err))
		return
	}
	a.qrErr.Set("")
	saved, err := platform.SaveFile(a.t("qr.batch_zip"), "qr-batch.zip", data)
	if err != nil {
		a.qrErr.Set(a.errText(err))
		return
	}
	if saved != "" {
		a.qrSave.Set(saved)
	}
}

func (a *App) pickQRLogoFile() {
	platform.PickFileData(a.t("qr.logo_pick"), []platform.FileFilter{{Name: "Images", Exts: []string{"png", "jpg", "jpeg", "gif"}}}, func(name string, data []byte, err error) {
		if err != nil {
			a.qrErr.Set(a.errText(err))
			return
		}
		if len(data) == 0 {
			return
		}
		a.qrLogo = data
		a.runQR()
	})
}

func (a *App) pickQRLogoClip() {
	platform.ReadClipboardImageAsync(func(data []byte, err error) {
		if err != nil {
			a.qrErr.Set(a.errText(err))
			return
		}
		if len(data) == 0 {
			a.qrErr.Set(a.t("qr.logo_empty"))
			return
		}
		a.qrLogo = data
		a.runQR()
	})
}

func (a *App) saveQRPNG() {
	if a.qrIn.Peek() == "" {
		a.qrErr.Set(a.t("err.qr.empty"))
		return
	}
	if len(a.qrPNG) == 0 {
		a.runQR()
	}
	if len(a.qrPNG) == 0 {
		return
	}
	a.qrErr.Set("")
	a.qrSave.Set("")
	saved, err := platform.SaveFile(a.t("qr.save_png"), "qr.png", a.qrPNG)
	if err != nil {
		a.qrErr.Set(a.errText(err))
		return
	}
	if saved != "" {
		a.qrSave.Set(saved)
	}
}

func (a *App) applyQRTemplate() {
	idx := -1
	for i, k := range qrTplKinds {
		if k == a.qrTplName.Peek() {
			idx = i
		}
	}
	kind := "text"
	if idx >= 0 {
		kind = qrTplKinds[idx]
	}
	f := qrx.TemplateFields{
		SSID: a.qrSSID.Peek(), Password: a.qrPass.Peek(), Auth: a.qrAuth.Peek(), Hidden: a.qrHidden.Peek(),
		Name: a.qrName.Peek(), Org: a.qrOrg.Peek(), Title: a.qrTitle.Peek(), Phone: a.qrPhone.Peek(),
		Email: a.qrEmail.Peek(), Address: a.qrAddr.Peek(), URL: a.qrURL.Peek(), Note: a.qrNote.Peek(),
		Number: a.qrNumber.Peek(), Message: a.qrMsg.Peek(), Lat: a.qrLat.Peek(), Lng: a.qrLng.Peek(),
	}
	content, err := qrx.Template(kind, f)
	if err != nil {
		a.qrErr.Set(a.errText(err))
		return
	}
	a.qrErr.Set("")
	a.qrIn.Set(content)
	a.runQR()
}

func (a *App) qrTemplateFields(kind string, tr func(string, ...any) string, t *mgo.Theme) {
	textField := func(label string, sig *mgo.Signal[string]) {
		mgo.Column().Style(a.fieldStyle(), s.MinWidth(t.Space(18)), s.Gap(t.Space(1))).Children(func() {
			ant.Paragraph(label, ant.TextStrong())
			ant.TextInput(sig, ant.AriaLabel(label))
		})
	}
	row := func(fn func()) {
		mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(3)), s.Wrap(true)).Children(fn)
	}
	switch kind {
	case "url":
		row(func() { textField(tr("qr.f.url"), a.qrURL) })
	case "wifi":
		row(func() {
			textField(tr("qr.f.ssid"), a.qrSSID)
			textField(tr("qr.f.password"), a.qrPass)
			textField(tr("qr.f.auth"), a.qrAuth)
			mgo.Column().Style(s.Gap(t.Space(1))).Children(func() {
				ant.Checkbox(a.qrHidden, tr("qr.f.hidden"))
			})
		})
	case "vcard":
		row(func() {
			textField(tr("qr.f.name"), a.qrName)
			textField(tr("qr.f.org"), a.qrOrg)
			textField(tr("qr.f.title"), a.qrTitle)
		})
		row(func() {
			textField(tr("qr.f.phone"), a.qrPhone)
			textField(tr("qr.f.email"), a.qrEmail)
			textField(tr("qr.f.address"), a.qrAddr)
		})
		row(func() { textField(tr("qr.f.url"), a.qrURL) })
		row(func() { textField(tr("qr.f.note"), a.qrNote) })
	case "sms":
		row(func() {
			textField(tr("qr.f.number"), a.qrNumber)
			textField(tr("qr.f.message"), a.qrMsg)
		})
	case "geo":
		row(func() {
			textField(tr("qr.f.lat"), a.qrLat)
			textField(tr("qr.f.lng"), a.qrLng)
		})
	case "email":
		row(func() {
			textField(tr("qr.f.email"), a.qrEmail)
			textField(tr("qr.f.message"), a.qrMsg)
		})
		row(func() { textField(tr("qr.f.note"), a.qrNote) })
	case "tel":
		row(func() { textField(tr("qr.f.phone"), a.qrPhone) })
	default:
		row(func() { textField(tr("qr.f.message"), a.qrMsg) })
	}
}

func (a *App) setQRDecoded(contents []string) {
	if len(contents) == 0 {
		a.qrDecOut.Set("")
		return
	}
	a.qrDecOut.Set(strings.Join(contents, "\n"))
	a.qrDecErr.Set("")
}

func (a *App) decodeQRBytes(data []byte) {
	a.qrDecErr.Set("")
	out, err := qrx.Decode(data)
	if err != nil {
		a.qrDecErr.Set(a.errText(err))
		a.qrDecOut.Set("")
		return
	}
	a.setQRDecoded(out)
	a.pushHistory("qr", out[0])
}

func (a *App) decodeQRFromText() {
	raw := strings.TrimSpace(a.qrDecB64.Peek())
	if raw == "" {
		a.qrDecErr.Set(a.t("err.qr.decode_empty"))
		return
	}
	if i := strings.Index(raw, ","); strings.HasPrefix(raw, "data:") && i >= 0 {
		raw = raw[i+1:]
	}
	raw = strings.Map(func(r rune) rune {
		if r == '\n' || r == '\r' || r == ' ' || r == '\t' {
			return -1
		}
		return r
	}, raw)
	var data []byte
	var err error
	for _, enc := range []*base64.Encoding{base64.StdEncoding, base64.RawStdEncoding, base64.URLEncoding, base64.RawURLEncoding} {
		if data, err = enc.DecodeString(raw); err == nil {
			break
		}
	}
	if err != nil {
		a.qrDecErr.Set(a.t("err.qr.decode_image", err))
		return
	}
	a.decodeQRBytes(data)
}

func (a *App) decodeQRFromFile() {
	platform.PickFileData(a.t("qr.decode_pick"), []platform.FileFilter{{Name: "Images", Exts: []string{"png", "jpg", "jpeg", "gif"}}}, func(name string, data []byte, err error) {
		if err != nil {
			a.qrDecErr.Set(a.errText(err))
			return
		}
		if len(data) == 0 {
			return
		}
		a.decodeQRBytes(data)
	})
}

func (a *App) decodeQRFromClip() {
	platform.ReadClipboardImageAsync(func(data []byte, err error) {
		if err != nil {
			a.qrDecErr.Set(a.errText(err))
			return
		}
		if len(data) == 0 {
			a.qrDecErr.Set(a.t("err.qr.decode_empty"))
			return
		}
		a.decodeQRBytes(data)
	})
}
