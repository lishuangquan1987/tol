package ui

import (
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	mgo "github.com/egoist/mygo/ui"
	"github.com/lishuangquan1987/mygo-antdesign/v2/ant"

	"github.com/lishuangquan1987/tol/internal/i18n"
	"github.com/lishuangquan1987/tol/internal/platform"
	"github.com/lishuangquan1987/tol/internal/tools/qrx"
)

var qrTplKinds = []string{"text", "url", "wifi", "vcard", "sms", "geo", "email", "tel"}
var qrTplLabelKeys = []string{"qr.tpl.text", "qr.tpl.url", "qr.tpl.wifi", "qr.tpl.vcard", "qr.tpl.sms", "qr.tpl.geo", "qr.tpl.email", "qr.tpl.tel"}

// qrPickFile 是二维码“从文件解码”的文件选择入口，测试可替换为桩以覆盖取消路径。
var qrPickFile = platform.PickFileData

const (
	qrAutoDelay       = 200 * time.Millisecond
	qrAutoMaxBytes    = 256 << 10
	qrDecAutoMaxBytes = 256 << 10
)

// 二维码页顶部的模式分段：默认生成；模板与反向解码低频，分别放进第二 / 第三个模式。
const (
	qrModeGenerate = iota
	qrModeTemplate
	qrModeDecode
)

// setQRErr 保存主二维码 / 模板 / 批量 / 保存等动作的原始错误并按当前语言渲染；
// 传 nil 清空错误。错误统一保留可重译的原始值，切语言时只重译，不重跑主生成，
// 因此不会把模板 / 批量 / 保存动作的错误悄悄清掉，也不会留下与错误并存的结果。
func (a *App) setQRErr(err error) {
	a.qrErrRaw = err
	if err == nil {
		a.qrErr.Set("")
		return
	}
	a.qrErr.Set(a.errText(err))
}

// setQRPNGErr 保存 PNG 编码错误并按当前语言渲染。
func (a *App) setQRPNGErr(err error) {
	a.qrPNGErrRaw = err
	if err == nil {
		a.qrPNGErr.Set("")
		return
	}
	a.qrPNGErr.Set(a.errText(err))
}

// clearQRMainOutput 清掉当前主二维码 SVG / PNG（不动输入与错误），用于模板 / 批量
// 验证失败时避免旧结果与新错误并存。
func (a *App) clearQRMainOutput() {
	a.qrOut.Set("")
	a.qrPNG = nil
	a.qrPNGFor = ""
	a.qrPNGSig.Set(a.qrPNGSig.Peek() + 1)
}

// isQREmptyError 报告错误是否为「必填内容为空」：按错误 key 判断，不比较本地化文案。
func isQREmptyError(err error) bool {
	var ie *i18n.Error
	return errors.As(err, &ie) && ie.Key == "err.qr.empty"
}

// failQRAction 处理模板 / 批量等显式动作的失败：取消防抖中的自动任务，清掉旧主
// 结果 / PNG，并保留可重译错误（切语言后不会因重跑主生成而悄悄消失）。
func (a *App) failQRAction(err error) {
	a.qrAutoGen++
	a.qrTplAutoGen++
	a.clearQRMainOutput()
	a.setQRErr(err)
}

func (a *App) qrPage() {
	c := mgo.Current()
	t := mgo.Untrack(c.Theme)
	lang := a.lang.Peek()
	tr := func(key string, args ...any) string { return i18n.T(lang, key, args...) }
	col := a.pageColumn(t)
	col.Children(func() {
		ant.Title(tr("qr.title"), ant.H3)
		ant.Paragraph(tr("qr.desc"))

		mode := a.tabState("qr")
		ant.Segmented(mode,
			[]string{tr("qr.mode_generate"), tr("qr.mode_template"), tr("qr.mode_decode")},
			ant.Size(ant.Small), ant.AriaLabel(tr("qr.mode_aria")))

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
						ant.TextInput(sig, ant.AriaLabel(tr(labelKey)), ant.Placeholder(fallback), ant.OnChange(a.scheduleQR))
					})
				})
			})
		}

		// 预览与保存是主流程的结果出口：放在预览正下方，而非埋在 Logo 卡片里。
		previewAndExport := func() {
			mgo.Dynamic(func() {
				text := a.qrIn.Get()
				paused := a.qrAutoPaused.Get()
				errText := a.qrErr.Get()
				_ = a.qrPNGSig.Get()
				svgReady := a.qrOut.Get() != ""
				if strings.TrimSpace(text) == "" {
					hintParagraph(tr("qr.empty"), ant.TextSecondary())
					return
				}
				if paused {
					hintParagraph(tr("qr.live_paused_title"), ant.TextSecondary())
					return
				}
				if errText != "" {
					hintParagraph(tr("qr.preview_error"), ant.TextSecondary())
					return
				}
				a.section(tr("qr.preview_title"), func() {
					if len(a.qrPNG) > 0 && a.qrPNGFor == strings.TrimSpace(text) {
						if bm, err := mgo.DecodeBitmap(a.qrPNG); err == nil {
							// 用原生 Image 直接显示已渲染位图（含 Logo）。ant.Image 即使关掉
							// 预览也会内建隐藏的 DialogBase，在标题与图之间留下一大块空位。
							mgo.Image(bm).Style(
								s.Width(t.Space(56)), s.Height(t.Space(56)),
								s.AlignSelf(s.Start), s.Radius(t.Radius),
							).Label(tr("qr.preview_title"))
							return
						}
					}
					ant.QRCode(text, ant.QRCodeSizeDIP(200))
				})

				pngReady := len(a.qrPNG) > 0 && a.qrPNGFor == strings.TrimSpace(text)
				mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Wrap(true), s.Align(s.Center)).Children(func() {
					pngOpts := []ant.ControlOption{ant.Disabled(!pngReady), ant.OnClick(a.saveQRPNG)}
					if pngReady {
						pngOpts = append(pngOpts, ant.Primary())
					}
					ant.Button(tr("qr.save_png"), pngOpts...)
					svgOpts := []ant.ControlOption{ant.Disabled(!svgReady), ant.OnClick(a.saveQRSVG)}
					if svgReady && !pngReady {
						svgOpts = append(svgOpts, ant.Primary())
					}
					ant.Button(tr("qr.save_svg"), svgOpts...)
					ant.Button(tr("qr.copy_svg"), ant.ButtonText(), ant.Disabled(!svgReady), ant.OnClick(func() {
						a.copyText(a.qrOut.Peek())
					}))
				})
				mgo.Dynamic(func() {
					_ = a.qrPNGSig.Get()
					if name := a.qrSave.Get(); name != "" {
						liveAlert(tr("common.brand"), ant.AlertType(ant.StatusSuccess), ant.AlertDescription(tr("common.save_done", name)))
					}
					if e := a.qrPNGErr.Get(); e != "" {
						hintParagraph(e, ant.TextSecondary())
					}
				})
			})
		}

		advancedView := func() {
			mgo.Dynamic(func() {
				_ = a.qrPNGSig.Get()
				summary := qrAdvancedSummary(tr, a.qrLevel.Get(), a.qrDark.Get(), a.qrLight.Get(), len(a.qrLogo) > 0)
				a.advancedDisclosure("qr", tr("common.advanced"), summary, func() {
					mgo.Column().Style(s.Width(s.Fill), s.Gap(t.Space(2))).Children(func() {
						mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(3)), s.Wrap(true), s.Align(s.Center)).Children(func() {
							ant.Paragraph(tr("qr.level"), ant.TextStrong())
							ant.Segmented(a.qrLevel, qrx.Levels, ant.OnChange(a.scheduleQR))
						})
						mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(3)), s.Wrap(true), s.Align(s.End)).Children(func() {
							colorField("qr.dark", a.qrDark, "#000000")
							colorField("qr.light", a.qrLight, "#ffffff")
						})
						ant.Paragraph(tr("qr.logo_label"), ant.TextStrong())
						mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Wrap(true)).Children(func() {
							ant.Button(tr("qr.logo_pick"), ant.OnClick(a.pickQRLogoFile))
							ant.Button(tr("qr.logo_clip"), ant.OnClick(a.pickQRLogoClip))
							ant.Button(tr("qr.logo_clear"), ant.ButtonText(), ant.OnClick(func() {
								a.qrLogo = nil
								a.qrPNG = nil
								a.qrPNGFor = ""
								a.setQRPNGErr(nil)
								a.qrAutoGen++
								a.qrPNGSig.Set(a.qrPNGSig.Peek() + 1)
								if strings.TrimSpace(a.qrIn.Peek()) != "" {
									a.runQRNow(false)
								}
							}))
						})
						mgo.Dynamic(func() {
							_ = a.qrPNGSig.Get()
							if len(a.qrLogo) > 0 {
								hintParagraph(tr("qr.logo_loaded", len(a.qrLogo)), ant.TextSecondary())
							}
						})
						mgo.Column().Style(s.Width(s.Fill), s.Gap(t.Space(1))).Children(func() {
							hintParagraph(tr("qr.batch_hint"), ant.TextSecondary())
							ant.Button(tr("qr.batch_zip"), ant.OnClick(a.runQRBatch))
						})
					})
				})
			})
		}

		mgo.Dynamic(func() {
			switch mode.Get() {
			case qrModeTemplate:
				// 模板是「生成」的输入助手：切换模式后再展开表单，完成即回到同屏预览。
				hintParagraph(tr("qr.template_hint"), ant.TextSecondary())
				kindSelect := func() {
					mgo.Dynamic(func() {
						items := make([]ant.SelectItem[string], 0, len(qrTplKinds))
						for i, k := range qrTplKinds {
							items = append(items, ant.SelectItem[string]{Label: tr(qrTplLabelKeys[i]), Value: k})
						}
						ant.SelectOf[string](a.qrTplName, items, ant.AriaLabel(tr("qr.template_kind")), ant.OnChange(a.scheduleQRTemplate)).Style(s.Width(s.Fill))
					})
				}
				if a.isMobile() {
					mgo.Column().Style(s.Width(s.Fill), s.Gap(t.Space(2))).Children(func() {
						ant.Paragraph(tr("qr.template_kind"), ant.TextStrong())
						kindSelect()
						ant.Button(tr("qr.template_apply"), ant.OnClick(a.applyQRTemplate))
					})
				} else {
					mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Align(s.End)).Children(func() {
						mgo.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(t.Space(1))).Children(func() {
							ant.Paragraph(tr("qr.template_kind"), ant.TextStrong())
							kindSelect()
						})
						ant.Button(tr("qr.template_apply"), ant.OnClick(a.applyQRTemplate)).Style(s.AlignSelf(s.End))
					})
				}
				mgo.DynamicOn(a.qrTplName.Get, func(kind string) {
					a.qrTemplateFields(kind, tr, t)
				})
				a.errorAlert(a.qrErr)
				previewAndExport()
			case qrModeDecode:
				hintParagraph(tr("qr.decode_desc", qrDecAutoMaxBytes/1024), ant.TextSecondary())
				textArea(a.qrDecB64, 3, tr("qr.decode_placeholder"), tr("qr.decode_placeholder"), a.scheduleQRDecode)
				mgo.Dynamic(func() {
					if a.qrDecAutoPaused.Get() {
						liveAlert(tr("qr.decode_paused_title"), ant.AlertType(ant.StatusWarning), ant.AlertDescription(tr("qr.decode_paused_desc", qrDecAutoMaxBytes/1024)))
					}
				})
				mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Wrap(true), s.Align(s.Center)).Children(func() {
					ant.Button(tr("qr.decode_btn"), ant.Primary(), ant.OnClick(a.decodeQRFromText))
					ant.Button(tr("qr.decode_pick"), ant.OnClick(a.decodeQRFromFile))
					ant.Button(tr("qr.decode_clip"), ant.OnClick(a.decodeQRFromClip))
					ant.Button(tr("common.clear"), ant.ButtonText(), ant.OnClick(a.clearQRDecode))
				})
				a.errorAlert(a.qrDecErr)
				a.qrDecodeResultCard(t, tr)
			default:
				textArea(a.qrIn, 3, tr("qr.placeholder"), tr("qr.aria"), a.onQRContentChanged)
				mgo.Dynamic(func() {
					if a.qrAutoPaused.Get() {
						liveAlert(tr("qr.live_paused_title"), ant.AlertType(ant.StatusWarning), ant.AlertDescription(tr("qr.live_paused_desc", qrAutoMaxBytes/1024)))
					}
				})
				mgo.Dynamic(func() {
					inputEmpty := strings.TrimSpace(a.qrIn.Get()) == ""
					outReady := a.qrOut.Get() != "" && a.qrErr.Get() == "" && !a.qrAutoPaused.Get()
					mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Wrap(true), s.Align(s.Center)).Children(func() {
						ant.Button(tr("common.fill_sample"), ant.ButtonText(), ant.OnClick(a.fillQRSample))
						ant.Button(tr("common.clear"), ant.ButtonText(), ant.OnClick(a.clearQR))
						mgo.Box().Style(s.Grow(1))
						opts := []ant.ControlOption{ant.Disabled(inputEmpty), ant.OnClick(a.runQR)}
						if !outReady && !inputEmpty {
							opts = append(opts, ant.Primary())
						}
						ant.Button(tr("qr.generate"), opts...)
					})
				})
				advancedView()
				a.errorAlert(a.qrErr)
				previewAndExport()
			}
		})
	})
}

// qrAdvancedSummary 描述折叠状态下当前生效的纠错级别 / 配色 / Logo，展开前后都可预期。
func qrAdvancedSummary(tr func(string, ...any) string, levelIdx int, dark, light string, hasLogo bool) string {
	level := "M"
	if levelIdx >= 0 && levelIdx < len(qrx.Levels) {
		level = qrx.Levels[levelIdx]
	}
	dark = strings.TrimSpace(dark)
	if dark == "" {
		dark = "#000000"
	}
	light = strings.TrimSpace(light)
	if light == "" {
		light = "#ffffff"
	}
	logo := tr("qr.summary_logo_off")
	if hasLogo {
		logo = tr("qr.summary_logo_on")
	}
	return tr("qr.advanced_summary", level, dark, light, logo)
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

// runQR 是显式入口：取消耗时自动任务并立即生成，成功后写一次历史。
func (a *App) runQR() {
	a.qrAutoGen++
	a.qrAutoPaused.Set(false)
	a.runQRNow(true)
}

// runQRNow 生成带颜色 / Logo 的 SVG 与 PNG 并刷新预览；record 仅由显式按钮 /
// 模板立即应用传入，自动刷新不写历史。
func (a *App) runQRNow(record bool) {
	content := a.qrIn.Peek()
	level := a.qrLevelName()
	a.setQRErr(nil)
	a.setQRPNGErr(nil)
	a.qrSave.Set("")
	clearPreview := func() {
		a.qrPNG = nil
		a.qrPNGFor = ""
		a.qrPNGSig.Set(a.qrPNGSig.Peek() + 1)
	}
	if strings.TrimSpace(content) == "" {
		a.qrOut.Set("")
		clearPreview()
		return
	}
	dark, ok := normalizeQRColor(a.qrDark.Peek(), "#000000")
	if !ok {
		a.setQRErr(i18n.E("err.qr.color", a.qrDark.Peek()))
		a.qrOut.Set("")
		clearPreview()
		return
	}
	light, ok := normalizeQRColor(a.qrLight.Peek(), "#ffffff")
	if !ok {
		a.setQRErr(i18n.E("err.qr.color", a.qrLight.Peek()))
		a.qrOut.Set("")
		clearPreview()
		return
	}
	svg, err := qrx.SVGColor(strings.TrimSpace(content), level, dark, light)
	if err != nil {
		a.setQRErr(err)
		a.qrOut.Set("")
		clearPreview()
		return
	}
	a.qrOut.Set(svg)
	pngData, err := qrx.EncodePNGStyled(strings.TrimSpace(content), level, 480, a.qrLogo, dark, light)
	if err != nil {
		a.qrPNG = nil
		a.qrPNGFor = ""
		a.setQRPNGErr(err)
	} else {
		a.qrPNG = pngData
		a.qrPNGFor = strings.TrimSpace(content)
	}
	a.qrPNGSig.Set(a.qrPNGSig.Peek() + 1)
	if record {
		a.pushHistory("qr", content)
	}
}

// onQRContentChanged 在主二维码「内容」被用户输入修改时调用：先作废挂起的模板
// 自动填充（避免模板任务到期回写旧模板内容、覆盖用户刚输入的主内容），再走通用
// 防抖生成。纠错级别 / 配色等非内容选项变化仍直接走 scheduleQR，不取消挂起的模板
// 自动填充——模板字段输入后 200 ms 内改级别 / 配色，模板仍应按时填入。
func (a *App) onQRContentChanged() {
	a.qrTplAutoGen++
	a.scheduleQR()
}

// scheduleQR 在内容 / 纠错级别 / 配色变化后 200 ms 自动生成（不写历史）；>256 KiB
// 清空过期结果并暂停自动生成。窗口上下文用 MyGo 引擎计时器，单测回退 timer。
// 注意：这里不取消挂起的模板自动任务；内容变化时由 onQRContentChanged 负责取消。
func (a *App) scheduleQR() {
	a.qrAutoGen++
	seq := a.qrAutoGen
	if len(a.qrIn.Peek()) > qrAutoMaxBytes {
		a.qrOut.Set("")
		a.setQRErr(nil)
		a.setQRPNGErr(nil)
		a.qrSave.Set("")
		a.qrPNG = nil
		a.qrPNGFor = ""
		a.qrAutoPaused.Set(true)
		a.qrPNGSig.Set(a.qrPNGSig.Peek() + 1)
		return
	}
	a.qrAutoPaused.Set(false)
	// 输入 / 参数已变化：立即让旧 SVG / PNG 失效，避免在 200 ms 防抖窗口内
	// 点保存导出上一个内容的结果；保存入口会在为空时同步重算当前输入。
	a.qrOut.Set("")
	a.setQRErr(nil)
	a.setQRPNGErr(nil)
	a.qrSave.Set("")
	a.qrPNG = nil
	a.qrPNGFor = ""
	a.qrPNGSig.Set(a.qrPNGSig.Peek() + 1)
	run := func() {
		if seq != a.qrAutoGen {
			return
		}
		a.runQRNow(false)
	}
	if ctx := currentUIContext(); ctx != nil {
		ctx.After(qrAutoDelay, run)
		return
	}
	time.AfterFunc(qrAutoDelay, func() { a.postUI(run) })
}

// fillQRSample 填入示例并立即生成预览（不写历史）。
func (a *App) fillQRSample() {
	a.qrAutoGen++
	a.qrTplAutoGen++
	a.qrAutoPaused.Set(false)
	a.qrIn.Set(a.t("qr.sample"))
	a.runQRNow(false)
}

// clearQR 取消待执行自动生成并清空输入 / SVG / PNG / 错误 / 保存提示 / 暂停。
func (a *App) clearQR() {
	a.qrAutoGen++
	a.qrTplAutoGen++
	a.qrIn.Set("")
	a.qrOut.Set("")
	a.setQRErr(nil)
	a.setQRPNGErr(nil)
	a.qrSave.Set("")
	a.qrAutoPaused.Set(false)
	a.qrPNG = nil
	a.qrPNGFor = ""
	a.qrPNGSig.Set(a.qrPNGSig.Peek() + 1)
}

// openWithQR 接收首页 / 历史回填内容：取消旧任务、清掉旧结果并立即按当前
// 配色 / 纠错 / Logo 生成 SVG 与 PNG（不写历史）；空内容保持空状态。
func (a *App) openWithQR(text string) {
	a.qrAutoGen++
	a.qrTplAutoGen++
	a.qrAutoPaused.Set(false)
	a.qrIn.Set(text)
	a.qrOut.Set("")
	a.setQRErr(nil)
	a.setQRPNGErr(nil)
	a.qrSave.Set("")
	a.qrPNG = nil
	a.qrPNGFor = ""
	a.qrPNGSig.Set(a.qrPNGSig.Peek() + 1)
	if strings.TrimSpace(text) != "" {
		a.runQRNow(false)
	}
}

// saveQRSVG 将当前带配色的 SVG 源码保存为 .svg（Web 端触发下载）。
func (a *App) saveQRSVG() {
	if strings.TrimSpace(a.qrIn.Peek()) == "" {
		a.setQRErr(i18n.E("err.qr.empty"))
		return
	}
	if a.qrOut.Peek() == "" {
		a.runQRNow(false)
	}
	if a.qrOut.Peek() == "" {
		return
	}
	a.setQRErr(nil)
	a.qrSave.Set("")
	saved, err := platform.SaveFile(a.t("qr.save_svg"), "tol-qr.svg", []byte(a.qrOut.Peek()))
	if err != nil {
		a.setQRErr(err)
		return
	}
	if saved != "" {
		a.qrSave.Set(saved)
	}
}

func (a *App) runQRBatch() {
	a.qrSave.Set("")
	dark, ok := normalizeQRColor(a.qrDark.Peek(), "#000000")
	if !ok {
		a.failQRAction(i18n.E("err.qr.color", a.qrDark.Peek()))
		return
	}
	light, ok := normalizeQRColor(a.qrLight.Peek(), "#ffffff")
	if !ok {
		a.failQRAction(i18n.E("err.qr.color", a.qrLight.Peek()))
		return
	}
	lines := strings.Split(a.qrIn.Peek(), "\n")
	data, err := qrx.BatchZIPStyled(lines, a.qrLevelName(), 480, a.qrLogo, dark, light)
	if err != nil {
		a.failQRAction(err)
		return
	}
	a.setQRErr(nil)
	saved, err := platform.SaveFile(a.t("qr.batch_zip"), "qr-batch.zip", data)
	if err != nil {
		a.failQRAction(err)
		return
	}
	if saved != "" {
		a.qrSave.Set(saved)
	}
}

func (a *App) pickQRLogoFile() {
	platform.PickFileData(a.t("qr.logo_pick"), []platform.FileFilter{{Name: "Images", Exts: []string{"png", "jpg", "jpeg", "gif"}}}, func(name string, data []byte, err error) {
		if err != nil {
			a.setQRErr(err)
			return
		}
		if len(data) == 0 {
			return
		}
		a.qrLogo = data
		a.qrAutoGen++
		a.qrAutoPaused.Set(false)
		a.runQRNow(false)
	})
}

func (a *App) pickQRLogoClip() {
	platform.ReadClipboardImageAsync(func(data []byte, err error) {
		if err != nil {
			a.setQRErr(err)
			return
		}
		if len(data) == 0 {
			a.setQRErr(i18n.E("qr.logo_empty"))
			return
		}
		a.qrLogo = data
		a.qrAutoGen++
		a.qrAutoPaused.Set(false)
		a.runQRNow(false)
	})
}

func (a *App) saveQRPNG() {
	if a.qrIn.Peek() == "" {
		a.setQRErr(i18n.E("err.qr.empty"))
		return
	}
	if len(a.qrPNG) == 0 {
		a.runQRNow(false)
	}
	if len(a.qrPNG) == 0 {
		return
	}
	a.setQRErr(nil)
	a.qrSave.Set("")
	saved, err := platform.SaveFile(a.t("qr.save_png"), "tol-qr.png", a.qrPNG)
	if err != nil {
		a.setQRErr(err)
		return
	}
	if saved != "" {
		a.qrSave.Set(saved)
	}
}

func (a *App) qrTemplateKind() string {
	for _, k := range qrTplKinds {
		if k == a.qrTplName.Peek() {
			return k
		}
	}
	return "text"
}

func (a *App) qrTemplateData() qrx.TemplateFields {
	return qrx.TemplateFields{
		SSID: a.qrSSID.Peek(), Password: a.qrPass.Peek(), Auth: a.qrAuth.Peek(), Hidden: a.qrHidden.Peek(),
		Name: a.qrName.Peek(), Org: a.qrOrg.Peek(), Title: a.qrTitle.Peek(), Phone: a.qrPhone.Peek(),
		Email: a.qrEmail.Peek(), Address: a.qrAddr.Peek(), URL: a.qrURL.Peek(), Note: a.qrNote.Peek(),
		Number: a.qrNumber.Peek(), Message: a.qrMsg.Peek(), Lat: a.qrLat.Peek(), Lng: a.qrLng.Peek(),
	}
}

// applyQRTemplate 是显式「填入二维码内容」：立即填入并生成，成功写一次历史。
func (a *App) applyQRTemplate() {
	content, err := qrx.Template(a.qrTemplateKind(), a.qrTemplateData())
	if err != nil {
		// 显式填入失败：取消挂起的自动任务并清掉旧主结果 / PNG，避免旧二维码与新错误并存。
		a.failQRAction(err)
		return
	}
	a.qrAutoGen++
	a.qrTplAutoGen++
	a.qrAutoPaused.Set(false)
	a.setQRErr(nil)
	a.qrIn.Set(content)
	a.runQRNow(true)
}

// scheduleQRTemplate 在模板类型 / 字段变化后 200 ms 自动生成并填入二维码内容
// （不写历史）；必填字段为空时跳过，避免把不完整模板误报为错误或覆盖旧内容。
func (a *App) scheduleQRTemplate() {
	a.qrTplAutoGen++
	seq := a.qrTplAutoGen
	run := func() {
		if seq != a.qrTplAutoGen {
			return
		}
		content, err := qrx.Template(a.qrTemplateKind(), a.qrTemplateData())
		if err != nil {
			if isQREmptyError(err) {
				// 必填字段为空：跳过自动填充，不取消主内容自动任务，也**不清**当前错误
				// （可能是无关的配色 / 批量 / 保存错误，不能被空模板静默清掉）。
				return
			}
			// 模板明确失败：取消主内容待执行任务，避免稍后主生成清掉这条错误。
			a.failQRAction(err)
			return
		}
		a.qrAutoPaused.Set(false)
		a.setQRErr(nil)
		// 模板真正生成了内容才接管主二维码的待执行任务；必填为空而跳过时
		// 不能取消用户刚刚输入主内容的自动生成。
		a.qrAutoGen++
		a.qrIn.Set(content)
		a.runQRNow(false)
	}
	if ctx := currentUIContext(); ctx != nil {
		ctx.After(qrAutoDelay, run)
		return
	}
	time.AfterFunc(qrAutoDelay, func() { a.postUI(run) })
}

func (a *App) qrTemplateFields(kind string, tr func(string, ...any) string, t *mgo.Theme) {
	textField := func(label string, sig *mgo.Signal[string]) {
		mgo.Column().Style(a.fieldStyle(), s.MinWidth(t.Space(18)), s.Gap(t.Space(1))).Children(func() {
			ant.Paragraph(label, ant.TextStrong())
			ant.TextInput(sig, ant.AriaLabel(label), ant.OnChange(a.scheduleQRTemplate))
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
				ant.Checkbox(a.qrHidden, tr("qr.f.hidden"), ant.OnChange(a.scheduleQRTemplate))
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
	a.qrDecErrRaw = nil
	a.qrDecErr.Set("")
}

// qrDecodeResultCard 展示解码结果并提供「复制结果」「用于生成二维码」闭环动作。
func (a *App) qrDecodeResultCard(t *mgo.Theme, tr func(string, ...any) string) {
	mgo.Dynamic(func() {
		out := a.qrDecOut.Get()
		if strings.TrimSpace(out) == "" {
			return
		}
		a.section(tr("qr.decode_result"), func() {
			a.codeBlock(a.clip(out))
			mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Wrap(true), s.Align(s.Center)).Children(func() {
				ant.Button(tr("common.copy_result"), ant.ButtonText(), ant.OnClick(func() { a.copyText(a.qrDecOut.Peek()) }))
				ant.Button(tr("qr.decode_reuse"), ant.ButtonText(), ant.OnClick(a.useQRDecodedAsInput))
			})
		})
	})
}

// useQRDecodedAsInput 把解码出的内容回填到「二维码内容」并立即重新生成预览 / SVG
// / PNG（不写历史），形成「扫图 → 改内容 → 再生成」的闭环。
func (a *App) useQRDecodedAsInput() {
	out := a.qrDecOut.Peek()
	if strings.TrimSpace(out) == "" {
		return
	}
	a.qrAutoGen++
	a.qrTplAutoGen++
	a.qrAutoPaused.Set(false)
	a.setQRErr(nil)
	a.qrIn.Set(out)
	a.runQRNow(false)
}

func (a *App) decodeQRBytes(data []byte, record bool) {
	a.qrDecErrRaw = nil
	a.qrDecErr.Set("")
	out, err := qrx.Decode(data)
	if err != nil {
		a.qrDecErrRaw = err
		a.qrDecErr.Set(a.errText(err))
		a.qrDecOut.Set("")
		return
	}
	a.setQRDecoded(out)
	if record {
		a.pushHistory("qr", out[0])
	}
}

// qrDecodeTextData 解析 Base64 / data URI 为图片字节；错误保留为可重译的
// i18n 错误，空输入返回 (nil, nil)。
func (a *App) qrDecodeTextData(rawInput string) ([]byte, error) {
	raw := strings.TrimSpace(rawInput)
	if raw == "" {
		return nil, nil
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
		return nil, i18n.E("err.qr.decode_image", err)
	}
	return data, nil
}

// scheduleQRDecode 在粘贴 Base64 / data URI 后 200 ms 自动解码（不写历史）；
// >256 KiB 清空过期结果并暂停。显式解码 / 文件 / 剪贴板仍立即运行并写历史。
func (a *App) scheduleQRDecode() {
	a.qrDecAutoGen++
	seq := a.qrDecAutoGen
	if len(a.qrDecB64.Peek()) > qrDecAutoMaxBytes {
		a.qrDecOut.Set("")
		a.qrDecErrRaw = nil
		a.qrDecErr.Set("")
		a.qrDecAutoPaused.Set(true)
		return
	}
	a.qrDecAutoPaused.Set(false)
	run := func() {
		if seq != a.qrDecAutoGen {
			return
		}
		raw := strings.TrimSpace(a.qrDecB64.Peek())
		if raw == "" {
			a.qrDecOut.Set("")
			a.qrDecErrRaw = nil
			a.qrDecErr.Set("")
			return
		}
		data, err := a.qrDecodeTextData(raw)
		if err != nil {
			a.qrDecOut.Set("")
			a.qrDecErrRaw = err
			a.qrDecErr.Set(a.errText(err))
			return
		}
		a.decodeQRBytes(data, false)
	}
	if ctx := currentUIContext(); ctx != nil {
		ctx.After(qrAutoDelay, run)
		return
	}
	time.AfterFunc(qrAutoDelay, func() { a.postUI(run) })
}

// clearQRDecode 取消待执行自动解码并清空 Base64 输入 / 结果 / 错误 / 暂停。
func (a *App) clearQRDecode() {
	a.qrDecAutoGen++
	a.qrDecB64.Set("")
	a.qrDecOut.Set("")
	a.qrDecErrRaw = nil
	a.qrDecErr.Set("")
	a.qrDecAutoPaused.Set(false)
}

func (a *App) decodeQRFromText() {
	a.qrDecAutoGen++
	a.qrDecAutoPaused.Set(false)
	a.qrDecErrRaw = nil
	a.qrDecErr.Set("")
	raw := strings.TrimSpace(a.qrDecB64.Peek())
	if raw == "" {
		a.qrDecErrRaw = i18n.E("err.qr.decode_empty")
		a.qrDecErr.Set(a.errText(a.qrDecErrRaw))
		a.qrDecOut.Set("")
		return
	}
	data, err := a.qrDecodeTextData(raw)
	if err != nil {
		a.qrDecOut.Set("")
		a.qrDecErrRaw = err
		a.qrDecErr.Set(a.errText(err))
		return
	}
	a.decodeQRBytes(data, true)
}

func (a *App) decodeQRFromFile() {
	qrPickFile(a.t("qr.decode_pick"), []platform.FileFilter{{Name: "Images", Exts: []string{"png", "jpg", "jpeg", "gif"}}}, func(name string, data []byte, err error) {
		if err != nil {
			a.qrDecAutoGen++
			a.qrDecErrRaw = err
			a.qrDecErr.Set(a.errText(err))
			return
		}
		if len(data) == 0 {
			// 取消选择：不取消正在等待的粘贴自动解码，也不清掉大输入的暂停状态。
			return
		}
		a.qrDecAutoGen++
		a.qrDecAutoPaused.Set(false)
		a.decodeQRBytes(data, true)
	})
}

func (a *App) decodeQRFromClip() {
	a.qrDecAutoGen++
	a.qrDecAutoPaused.Set(false)
	platform.ReadClipboardImageAsync(func(data []byte, err error) {
		if err != nil {
			a.qrDecErrRaw = err
			a.qrDecErr.Set(a.errText(err))
			return
		}
		if len(data) == 0 {
			a.qrDecErrRaw = i18n.E("err.qr.decode_empty")
			a.qrDecErr.Set(a.errText(a.qrDecErrRaw))
			return
		}
		a.decodeQRBytes(data, true)
	})
}
