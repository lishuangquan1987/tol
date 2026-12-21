package ui

import (
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	mgo "github.com/egoist/mygo/ui"
	"github.com/lishuangquan1987/mygo-antdesign/v2/ant"

	"github.com/lishuangquan1987/tol/internal/i18n"
	"github.com/lishuangquan1987/tol/internal/platform"
	"github.com/lishuangquan1987/tol/internal/tools/barcodex"
)

const (
	barcodeAutoDelay    = 180 * time.Millisecond
	barcodeAutoMaxBytes = 256 << 10
)

// barcodeSaveFile 是保存条码文件（SVG / PNG）的入口；默认走 platform.SaveFile，
// 测试可替换为桩以覆盖保存成功 / 取消 / 失败路径。
var barcodeSaveFile = platform.SaveFile

// syncBarcodeErr 按当前语言把当前生效的条码错误渲染到 barcodeErr：保存动作错误优先
// （如保存对话框 / 写文件失败），其次生成期错误（空输入 / SVG / PNG 预算等）；
// 两者皆无则清空。barcodeErrRaw 始终保存当前生效错误的原始值，供切语言重译。
func (a *App) syncBarcodeErr() {
	err := a.barcodeSaveErrRaw
	if err == nil {
		err = a.barcodeGenErrRaw
	}
	a.barcodeErrRaw = err
	if err == nil {
		a.barcodeErr.Set("")
		return
	}
	a.barcodeErr.Set(a.errText(err))
}

// setBarcodeGenErr 记录 / 清除生成期错误。新生成开始、输入变化或清空时，上一次的
// 保存动作错误也一并作废（对应旧结果 / 旧保存尝试）。
func (a *App) setBarcodeGenErr(err error) {
	a.barcodeGenErrRaw = err
	if err == nil {
		a.barcodeSaveErrRaw = nil
	}
	a.syncBarcodeErr()
}

// setBarcodeSaveErr 记录 / 清除保存动作错误，不影响仍成立的生成期错误：例如 PNG
// 超过 8MP 预算时保存 SVG 成功或取消，预算告警（及 raw 错误）必须继续保留。
func (a *App) setBarcodeSaveErr(err error) {
	a.barcodeSaveErrRaw = err
	a.syncBarcodeErr()
}

// refreshBarcodeTexts 在语言切换后只重译条码错误与元信息，不重新生成 SVG / PNG：
// 避免保存对话框等动作错误被重算清掉，也保留 PNG 预算失败时仍有效的 SVG。
func (a *App) refreshBarcodeTexts() {
	if a.barcodeErrRaw != nil {
		a.barcodeErr.Set(a.errText(a.barcodeErrRaw))
	}
	if strings.TrimSpace(a.barcodeOut.Peek()) != "" {
		a.barcodeMeta.Set(a.barcodeMetaText(
			a.barcodeIn.Peek(),
			barcodex.Symbology(a.barcodeSym.Peek()),
			int(a.barcodeModule.Peek()),
			int(a.barcodeHeight.Peek()),
		))
	}
}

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

		ant.Card(tr("barcode.card"), func() {
			ant.Paragraph(tr("barcode.input_label"), ant.TextStrong())
			ant.TextInput(a.barcodeIn,
				ant.Placeholder(tr("barcode.placeholder")),
				ant.AriaLabel(tr("barcode.aria")),
				ant.OnChange(a.scheduleBarcode)).Style(s.Width(s.Fill))
			mgo.Dynamic(func() {
				if barcodex.Symbology(a.barcodeSym.Get()) == barcodex.EAN13 {
					ant.Paragraph(tr("barcode.hint_ean13"), ant.TextSecondary())
				} else {
					ant.Paragraph(tr("barcode.hint_code128"), ant.TextSecondary())
				}
			})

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
						ant.OnChange(a.scheduleBarcode)).Style(s.Width(s.Fill))
				})
			}
			moduleField := func() {
				ant.NumberInput(a.barcodeModule,
					ant.NumberRange(1, 8),
					ant.NumberStep(1),
					ant.AriaLabel(tr("barcode.module")),
					ant.OnChange(a.scheduleBarcode)).Style(s.Width(s.Fill))
			}
			heightField := func() {
				ant.NumberInput(a.barcodeHeight,
					ant.NumberRange(24, 240),
					ant.NumberStep(10),
					ant.AriaLabel(tr("barcode.height")),
					ant.OnChange(a.scheduleBarcode)).Style(s.Width(s.Fill))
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
				ant.Button(tr("common.clear"), ant.ButtonText(), ant.OnClick(a.clearBarcode))
				mgo.Dynamic(func() {
					_ = a.barcodePNGSig.Get()
					svg := strings.TrimSpace(a.barcodeOut.Get())
					hasPNG := len(a.barcodePNG) > 0
					// SVG 不受 PNG 8MP 预算限制：即使位图过大，只要 SVG 已生成仍可保存。
					ant.Button(tr("barcode.save_png"), ant.Disabled(!hasPNG), ant.OnClick(a.saveBarcodePNG))
					ant.Button(tr("barcode.save_svg"), ant.Disabled(svg == ""), ant.OnClick(a.saveBarcodeSVG))
				})
			})
			ant.Paragraph(tr("barcode.live_hint", barcodeAutoMaxBytes/1024), ant.TextSecondary())
			mgo.Dynamic(func() {
				if a.barcodeAutoPaused.Get() {
					ant.Alert(tr("barcode.live_paused_title"), ant.AlertType(ant.StatusWarning), ant.AlertDescription(tr("barcode.live_paused_desc", barcodeAutoMaxBytes/1024)))
				}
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
				_ = a.barcodeAutoPaused.Get()
				errText := a.barcodeErr.Get()
				if len(a.barcodePNG) == 0 {
					switch {
					case a.barcodeAutoPaused.Get():
						ant.Paragraph(tr("barcode.live_paused_title"), ant.TextSecondary())
					case errText != "":
						ant.Paragraph(tr("barcode.preview_error"), ant.TextSecondary())
					default:
						ant.Paragraph(tr("barcode.empty"), ant.TextSecondary())
					}
					return
				}
				if bm, err := mgo.DecodeBitmap(a.barcodePNG); err == nil {
					ant.Image(bm, ant.ImageWidth(70), ant.ImagePreview(true))
				}
			})
		})

		a.barcodeResultCard(t, tr)
	})
}

// barcodeResultCard 显示当前生效参数 / 校验位元信息、SVG 源码与复制结果。
func (a *App) barcodeResultCard(t *mgo.Theme, tr func(string, ...any) string) {
	mgo.Dynamic(func() {
		svg := a.barcodeOut.Get()
		if strings.TrimSpace(svg) == "" {
			return
		}
		ant.Card(tr("barcode.svg_title"), func() {
			if meta := a.barcodeMeta.Get(); meta != "" {
				ant.Paragraph(meta, ant.TextSecondary())
			}
			a.codeBlock(a.clip(svg))
			mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Wrap(true), s.Align(s.Center)).Children(func() {
				ant.Button(tr("common.copy_result"), ant.ButtonText(), ant.OnClick(func() { a.copyText(a.barcodeOut.Peek()) }))
			})
		})
	})
}

func (a *App) barcodeMetaText(content string, sym barcodex.Symbology, module, height int) string {
	m, h := barcodex.NormalizeSize(module, height)
	if sym == barcodex.EAN13 {
		first12 := content
		if len(content) == 13 {
			first12 = content[:12]
		}
		check, err := barcodex.EAN13CheckDigit(first12)
		if err != nil {
			return ""
		}
		return a.t("barcode.meta_ean13", check, m, h)
	}
	return a.t("barcode.meta_code128", len([]rune(content)), m, h)
}

// runBarcode 是显式入口：取消待执行自动任务并立即生成，成功时写一次历史。
func (a *App) runBarcode() {
	a.barcodeAutoGen++
	a.barcodeAutoPaused.Set(false)
	a.renderBarcode(true)
}

// scheduleBarcode 在内容 / 制式 / 模块宽度 / 高度变化后 180 ms 自动生成（不写
// 历史）；>256 KiB 清空过期结果并暂停。窗口上下文用 MyGo 引擎计时器，单测回退。
func (a *App) scheduleBarcode() {
	a.barcodeAutoGen++
	seq := a.barcodeAutoGen
	if len(a.barcodeIn.Peek()) > barcodeAutoMaxBytes {
		a.barcodeOut.Set("")
		a.setBarcodeGenErr(nil)
		a.barcodeMeta.Set("")
		a.barcodeMsg.Set("")
		a.barcodePNG = nil
		a.barcodeAutoPaused.Set(true)
		a.barcodePNGSig.Set(a.barcodePNGSig.Peek() + 1)
		return
	}
	a.barcodeAutoPaused.Set(false)
	// 参数 / 内容已变：先让旧结果失效，避免 180 ms 防抖期间保存导出旧条码。
	// SVG / PNG 保存入口在为空时会同步按当前输入重新生成。
	a.barcodeOut.Set("")
	a.setBarcodeGenErr(nil)
	a.barcodeMsg.Set("")
	a.barcodeMeta.Set("")
	a.barcodePNG = nil
	a.barcodePNGSig.Set(a.barcodePNGSig.Peek() + 1)
	run := func() {
		if seq != a.barcodeAutoGen {
			return
		}
		if strings.TrimSpace(a.barcodeIn.Peek()) == "" {
			a.barcodeOut.Set("")
			a.setBarcodeGenErr(nil)
			a.barcodeMeta.Set("")
			a.barcodeMsg.Set("")
			a.barcodePNG = nil
			a.barcodePNGSig.Set(a.barcodePNGSig.Peek() + 1)
			return
		}
		a.renderBarcode(false)
	}
	if ctx := currentUIContext(); ctx != nil {
		ctx.After(barcodeAutoDelay, run)
		return
	}
	time.AfterFunc(barcodeAutoDelay, func() { a.postUI(run) })
}

func (a *App) renderBarcode(record bool) {
	a.setBarcodeGenErr(nil)
	a.barcodeMsg.Set("")
	content := a.barcodeIn.Peek()
	clear := func() {
		a.barcodeOut.Set("")
		a.barcodeMeta.Set("")
		a.barcodePNG = nil
		a.barcodePNGSig.Set(a.barcodePNGSig.Peek() + 1)
	}
	if strings.TrimSpace(content) == "" {
		clear()
		if record {
			a.setBarcodeGenErr(i18n.E("err.barcode.empty"))
		}
		return
	}
	sym := barcodex.Symbology(a.barcodeSym.Peek())
	module := int(a.barcodeModule.Peek())
	height := int(a.barcodeHeight.Peek())
	svg, err := barcodex.SVG(content, sym, module, height)
	if err != nil {
		clear()
		a.setBarcodeGenErr(err)
		return
	}
	// SVG 成功后计算 PNG；两者都算完再一起发布信号，避免观察者看到「元信息已更新、
	// PNG 尚未写入」的半成品状态。PNG 位图受 8MP 预算限制，失败时只清 PNG 缓存并
	// 保留 SVG，不能把成功的矢量结果一起清掉。
	pngData, err := barcodex.PNG(content, sym, module, height)
	a.barcodeOut.Set(svg)
	a.barcodeMeta.Set(a.barcodeMetaText(content, sym, module, height))
	if err != nil {
		a.barcodePNG = nil
		a.barcodePNGSig.Set(a.barcodePNGSig.Peek() + 1)
		a.setBarcodeGenErr(err)
		return
	}
	a.barcodePNG = pngData
	a.barcodePNGSig.Set(a.barcodePNGSig.Peek() + 1)
	if record {
		a.pushHistory("barcode", content)
	}
}

// clearBarcode 取消待执行自动生成并清空输入 / SVG / PNG / 元信息 / 错误 / 保存提示 / 暂停。
func (a *App) clearBarcode() {
	a.barcodeAutoGen++
	a.barcodeIn.Set("")
	a.barcodeOut.Set("")
	a.setBarcodeGenErr(nil)
	a.barcodeMeta.Set("")
	a.barcodeMsg.Set("")
	a.barcodeAutoPaused.Set(false)
	a.barcodePNG = nil
	a.barcodePNGSig.Set(a.barcodePNGSig.Peek() + 1)
}

// fillBarcodeSample 按当前制式填入对应示例并立即生成预览（不写历史）。
func (a *App) fillBarcodeSample() {
	key := "barcode.sample"
	if barcodex.Symbology(a.barcodeSym.Peek()) == barcodex.EAN13 {
		key = "barcode.sample_ean"
	}
	a.barcodeAutoGen++
	a.barcodeAutoPaused.Set(false)
	a.barcodeIn.Set(a.t(key))
	a.renderBarcode(false)
}

// openWithBarcode 接收首页 / 外部内容：重置旧结果与暂停状态并立即自动生成（不写历史）。
func (a *App) openWithBarcode(text string) {
	a.barcodeAutoGen++
	a.barcodeIn.Set(text)
	a.barcodeOut.Set("")
	a.setBarcodeGenErr(nil)
	a.barcodeMeta.Set("")
	a.barcodeMsg.Set("")
	a.barcodePNG = nil
	a.barcodeAutoPaused.Set(false)
	a.barcodePNGSig.Set(a.barcodePNGSig.Peek() + 1)
	if strings.TrimSpace(text) != "" {
		a.renderBarcode(false)
	}
}

func (a *App) saveBarcodePNG() {
	if len(a.barcodePNG) == 0 {
		a.renderBarcode(false)
		if len(a.barcodePNG) == 0 {
			return
		}
	}
	a.setBarcodeSaveErr(nil)
	a.barcodeMsg.Set("")
	saved, err := barcodeSaveFile(a.t("barcode.save_png"), "tol-barcode.png", a.barcodePNG)
	if err != nil {
		a.setBarcodeSaveErr(err)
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
	a.setBarcodeSaveErr(nil)
	a.barcodeMsg.Set("")
	saved, err := barcodeSaveFile(a.t("barcode.save_svg"), "tol-barcode.svg", []byte(svg))
	if err != nil {
		a.setBarcodeSaveErr(err)
		return
	}
	if saved != "" {
		a.barcodeMsg.Set(saved)
	}
}
