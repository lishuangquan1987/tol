package ui

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	mgo "github.com/egoist/mygo/ui"
	"github.com/lishuangquan1987/mygo-antdesign/v2/ant"

	"github.com/lishuangquan1987/tol/internal/i18n"
	"github.com/lishuangquan1987/tol/internal/platform"
	"github.com/lishuangquan1987/tol/internal/tools/imgx"
)

var imgFormats = []string{"", "png", "jpeg"}

const (
	imageAutoDelay     = 260 * time.Millisecond
	imageAutoMaxBytes  = 8 << 20
	imageAutoMaxPixels = 16_000_000
)

func imageSizeText(n int) string {
	if n < 1024 {
		return fmt.Sprintf("%d B", n)
	}
	units := []string{"KB", "MB", "GB", "TB"}
	v := float64(n) / 1024
	i := 0
	for v >= 1024 && i < len(units)-1 {
		v /= 1024
		i++
	}
	return fmt.Sprintf("%.1f %s", v, units[i])
}

func (a *App) imagePage() {
	c := mgo.Current()
	t := mgo.Untrack(c.Theme)
	lang := a.lang.Peek()
	tr := func(key string, args ...any) string { return i18n.T(lang, key, args...) }
	col := a.pageColumn(t)
	col.Children(func() {
		ant.Title(tr("image.title"), ant.H3)
		ant.Paragraph(tr("image.desc"))

		a.section(tr("image.original"), func() {
			mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Wrap(true), s.Align(s.Center)).Children(func() {
				ant.Button(tr("image.pick"), ant.Primary(), ant.OnClick(a.pickImageFile))
				ant.Button(tr("image.clip"), ant.OnClick(a.pickImageClip))
				ant.Button(tr("common.fill_sample"), ant.ButtonText(), ant.OnClick(a.loadImageSample))
				ant.Button(tr("image.clear"), ant.ButtonText(), ant.OnClick(a.clearImage))
			})
			mgo.Dynamic(func() {
				_ = a.imgRev.Get()
				if a.imgInfo.Peek() != "" {
					ant.Paragraph(a.imgInfo.Get(), ant.TextStrong())
				}
				if len(a.imgBytes) > 0 {
					if bm, err := mgo.DecodeBitmap(a.imgBytes); err == nil {
						ant.Image(bm, ant.ImageWidth(60), ant.ImagePreview(true))
					}
				}
			})
		})

		a.section(tr("image.result_title"), func() {
			fieldStyle := s.Grow(1)
			if a.isMobile() {
				fieldStyle = s.Width(s.Fill)
			}
			mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(3)), s.Wrap(true), s.Align(s.End)).Children(func() {
				mgo.Column().Style(fieldStyle, s.MinWidth(t.Space(20)), s.Gap(t.Space(1))).Children(func() {
					ant.Paragraph(tr("image.format"), ant.TextStrong())
					mgo.Dynamic(func() {
						ant.Segmented(a.imgFmt, []string{tr("image.keep"), "PNG", "JPEG"}, ant.OnChange(a.scheduleImage))
					})
				})
				mgo.Column().Style(fieldStyle, s.MinWidth(t.Space(20)), s.Gap(t.Space(1))).Children(func() {
					ant.Paragraph(tr("image.quality"), ant.TextStrong())
					ant.TextInput(a.imgQuality, ant.AriaLabel(tr("image.quality")), ant.OnChange(a.scheduleImage))
				})
				mgo.Column().Style(fieldStyle, s.MinWidth(t.Space(20)), s.Gap(t.Space(1))).Children(func() {
					ant.Paragraph(tr("image.maxw"), ant.TextStrong())
					ant.TextInput(a.imgMaxW, ant.AriaLabel(tr("image.maxw")), ant.OnChange(a.scheduleImage))
				})
				mgo.Column().Style(fieldStyle, s.MinWidth(t.Space(20)), s.Gap(t.Space(1))).Children(func() {
					ant.Paragraph(tr("image.maxh"), ant.TextStrong())
					ant.TextInput(a.imgMaxH, ant.AriaLabel(tr("image.maxh")), ant.OnChange(a.scheduleImage))
				})
			})
			hintParagraph(tr("image.quality_hint"), ant.TextSecondary())
			mgo.Dynamic(func() {
				if a.imgAutoPaused.Get() {
					liveAlert(tr("image.live_paused_title"), ant.AlertType(ant.StatusWarning), ant.AlertDescription(tr("image.live_paused_desc")))
				}
			})
			mgo.Dynamic(func() {
				_ = a.imgRev.Get()
				loaded := len(a.imgBytes) > 0
				if !loaded {
					hintParagraph(tr("image.empty_hint"), ant.TextSecondary())
				}
				mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Wrap(true), s.Align(s.Center)).Children(func() {
					ant.Button(tr("image.process"), ant.Primary(), ant.Disabled(!loaded), ant.OnClick(func() { a.runImage("process") }))
					ant.Button(tr("image.favicon"), ant.Disabled(!loaded), ant.OnClick(func() { a.runImage("favicon") }))
					ant.Button(tr("image.save"), ant.Disabled(len(a.imgResult) == 0), ant.OnClick(a.saveImageResult))
				})
			})
			a.errorAlert(a.imgErr)
			mgo.Dynamic(func() {
				if name := a.imgMsg.Get(); name != "" {
					liveAlert(tr("common.brand"), ant.AlertType(ant.StatusSuccess), ant.AlertDescription(tr("common.save_done", name)))
				}
			})
			mgo.Dynamic(func() {
				_ = a.imgRev.Get()
				if len(a.imgResult) == 0 {
					return
				}
				if info := a.imgResInfo.Get(); info != "" {
					ant.Paragraph(info, ant.TextStrong())
				}
				ant.Paragraph(tr("image.preview"), ant.TextStrong())
				if bm, err := mgo.DecodeBitmap(a.imgResult); err == nil {
					ant.Image(bm, ant.ImageWidth(60), ant.ImagePreview(true))
				}
			})
		})
	})
}

func (a *App) pickImageFile() {
	platform.PickFileData(a.t("image.pick"), []platform.FileFilter{{Name: "Images", Exts: []string{"png", "jpg", "jpeg", "gif", "ico"}}}, func(name string, data []byte, err error) {
		if err != nil {
			a.setImageErr(err)
			return
		}
		if len(data) == 0 {
			return
		}
		a.setImageBytes(data, name)
	})
}

func (a *App) pickImageClip() {
	platform.ReadClipboardImageAsync(func(data []byte, err error) {
		if err != nil {
			a.setImageErr(err)
			return
		}
		if len(data) == 0 {
			a.setImageErr(i18n.E("image.empty"))
			return
		}
		a.setImageBytes(data, "clipboard.png")
	})
}

func (a *App) loadImageSample() {
	a.setImageBytes(imgx.Sample(), "sample.png")
}

func (a *App) setImageBytes(data []byte, name string) {
	a.imgAutoGen++
	a.setImageErr(nil)
	a.imgMsg.Set("")
	a.imgAutoPaused.Set(false)
	a.imgResult = nil
	a.imgResName = ""
	a.imgOrigFmt, a.imgOrigW, a.imgOrigH, a.imgOrigBytes = "", 0, 0, 0
	a.imgResFmt, a.imgResFav, a.imgResW, a.imgResH = "", false, 0, 0
	a.imgRev.Set(a.imgRev.Peek() + 1)
	info, err := imgx.Info(data)
	if err != nil {
		a.imgBytes = nil
		a.imgName = ""
		a.refreshImageInfo()
		a.setImageErr(err)
		return
	}
	a.imgBytes = data
	a.imgName = name
	a.imgOrigFmt = info.Format
	a.imgOrigW, a.imgOrigH, a.imgOrigBytes = info.Width, info.Height, info.Bytes
	a.refreshImageInfo()
	a.imgRev.Set(a.imgRev.Peek() + 1)
	a.scheduleImage()
}

func (a *App) refreshImageInfo() {
	if a.imgOrigBytes > 0 {
		a.imgInfo.Set(a.t("image.info", strings.ToUpper(a.imgOrigFmt), a.imgOrigW, a.imgOrigH, imageSizeText(a.imgOrigBytes)))
	} else {
		a.imgInfo.Set("")
	}
	if len(a.imgResult) > 0 {
		format := a.imgResFmt
		if a.imgResFav {
			format = "ICO"
		}
		if format == "" {
			format = "PNG"
		}
		sizeNow := len(a.imgResult)
		if a.imgResW > 0 && a.imgResH > 0 && a.imgOrigBytes > 0 {
			diff := a.imgOrigBytes - sizeNow
			pct := int(math.Round(math.Abs(float64(diff)) / float64(a.imgOrigBytes) * 100))
			if pct == 0 && diff != 0 {
				pct = 1
			}
			switch {
			case diff > 0:
				a.imgResInfo.Set(a.t("image.result_saved", strings.ToUpper(format), a.imgResW, a.imgResH, imageSizeText(sizeNow), pct))
			case diff < 0:
				a.imgResInfo.Set(a.t("image.result_larger", strings.ToUpper(format), a.imgResW, a.imgResH, imageSizeText(sizeNow), pct))
			default:
				a.imgResInfo.Set(a.t("image.result_same", strings.ToUpper(format), a.imgResW, a.imgResH, imageSizeText(sizeNow)))
			}
		} else {
			a.imgResInfo.Set(a.t("image.result", strings.ToUpper(format), imageSizeText(sizeNow)))
		}
	} else {
		a.imgResInfo.Set("")
	}
}

// runImage 是显式入口：取消待执行自动任务并立即执行，成功时写一次历史。
func (a *App) runImage(op string) {
	a.imgAutoGen++
	a.imgAutoPaused.Set(false)
	a.runImageNow(op, true)
}

// scheduleImage 在载入图片或参数变化后 260 ms 自动处理（不写历史）；原图超过
// 8 MiB 或 1600 万像素时清空过期结果并暂停，显式按钮仍可运行。窗口上下文用
// MyGo 引擎计时器，单测回退 postUI + timer。
func (a *App) scheduleImage() {
	a.imgAutoGen++
	seq := a.imgAutoGen
	if len(a.imgBytes) == 0 {
		return
	}
	if len(a.imgBytes) > imageAutoMaxBytes || a.imgOrigW*a.imgOrigH > imageAutoMaxPixels {
		a.imgErr.Set("")
		a.imgErrRaw = nil
		a.imgMsg.Set("")
		a.imgResult = nil
		a.imgResName = ""
		a.imgResFmt, a.imgResFav, a.imgResW, a.imgResH = "", false, 0, 0
		a.refreshImageInfo()
		a.imgAutoPaused.Set(true)
		a.imgRev.Set(a.imgRev.Peek() + 1)
		return
	}
	a.imgAutoPaused.Set(false)
	run := func() {
		if seq != a.imgAutoGen || len(a.imgBytes) == 0 {
			return
		}
		a.runImageNow("process", false)
	}
	if ctx := currentUIContext(); ctx != nil {
		ctx.After(imageAutoDelay, run)
		return
	}
	time.AfterFunc(imageAutoDelay, func() { a.postUI(run) })
}

// clearImage 取消待执行自动处理并清空原图 / 结果 / 错误 / 保存提示 / 暂停；
// 保留当前输出选项，便于继续载入下一张图。
func (a *App) clearImage() {
	a.imgAutoGen++
	a.imgBytes = nil
	a.imgName = ""
	a.imgResult = nil
	a.imgResName = ""
	a.imgOrigFmt, a.imgOrigW, a.imgOrigH, a.imgOrigBytes = "", 0, 0, 0
	a.imgResFmt, a.imgResFav, a.imgResW, a.imgResH = "", false, 0, 0
	a.imgInfo.Set("")
	a.imgResInfo.Set("")
	a.setImageErr(nil)
	a.imgMsg.Set("")
	a.imgAutoPaused.Set(false)
	a.imgRev.Set(a.imgRev.Peek() + 1)
}

func (a *App) setImageErr(err error) {
	a.imgErrRaw = err
	if err == nil {
		a.imgErr.Set("")
		return
	}
	a.imgErr.Set(a.errText(err))
}

func (a *App) imageFail(err error) {
	a.setImageErr(err)
	a.imgMsg.Set("")
	a.imgResult = nil
	a.imgResName = ""
	a.imgResFmt, a.imgResFav, a.imgResW, a.imgResH = "", false, 0, 0
	a.refreshImageInfo()
	a.imgRev.Set(a.imgRev.Peek() + 1)
}

func (a *App) runImageNow(op string, record bool) {
	a.setImageErr(nil)
	a.imgMsg.Set("")
	if len(a.imgBytes) == 0 {
		a.imageFail(i18n.E("image.empty"))
		return
	}
	idx := a.imgFmt.Peek()
	if idx < 0 || idx >= len(imgFormats) {
		idx = 0
	}
	format := imgFormats[idx]
	opt := imgx.Options{Format: format, Quality: 82}
	// 校验最大宽高：空串或 0 表示不限；负数 / 非整数给出本地化错误并清旧结果。
	if raw := strings.TrimSpace(a.imgMaxW.Peek()); raw != "" {
		w, err := strconv.Atoi(raw)
		if err != nil || w < 0 {
			a.imageFail(i18n.E("err.image.maxw"))
			return
		}
		opt.MaxWidth = w
	}
	if raw := strings.TrimSpace(a.imgMaxH.Peek()); raw != "" {
		h, err := strconv.Atoi(raw)
		if err != nil || h < 0 {
			a.imageFail(i18n.E("err.image.maxh"))
			return
		}
		opt.MaxHeight = h
	}
	// Favicon 忽略输出格式 / 质量与最大宽高（但上面的非法最大宽高仍会报错）。
	if op == "favicon" {
		out, err := imgx.Favicon(a.imgBytes)
		if err != nil {
			a.imageFail(err)
			return
		}
		a.imgResult = out
		a.imgResName = "favicon.ico"
		a.imgResFmt = "ICO"
		a.imgResFav = true
		a.imgResW, a.imgResH = 0, 0
		a.refreshImageInfo()
		a.imgRev.Set(a.imgRev.Peek() + 1)
		if record {
			a.pushHistory("image", a.imgName)
		}
		return
	}
	effective := format
	if effective == "" {
		if strings.EqualFold(a.imgOrigFmt, "jpeg") || strings.EqualFold(a.imgOrigFmt, "jpg") {
			effective = "jpeg"
		} else {
			effective = "png"
		}
	}
	if raw := strings.TrimSpace(a.imgQuality.Peek()); effective == "jpeg" {
		q, err := strconv.Atoi(raw)
		if err != nil || q < 1 || q > 100 {
			a.imageFail(i18n.E("err.image.quality"))
			return
		}
		opt.Quality = q
	}
	out, err := imgx.Resize(a.imgBytes, opt)
	if err != nil {
		a.imageFail(err)
		return
	}
	a.imgResult = out
	info, infoErr := imgx.Info(out)
	format, ext := imageResultMeta(info, infoErr, opt.Format, a.imgName)
	a.imgResName = "output" + ext
	a.imgResFmt = format
	a.imgResFav = false
	a.imgResW, a.imgResH = 0, 0
	if infoErr == nil {
		a.imgResW, a.imgResH = info.Width, info.Height
	}
	a.refreshImageInfo()
	a.imgRev.Set(a.imgRev.Peek() + 1)
	if record {
		a.pushHistory("image", a.imgName)
	}
}

// imageResultMeta 按实际编码结果决定展示格式与文件名扩展名（GIF 等保持原格式
// 输入实际输出 PNG 时，文件名必须是 .png；仅 info 读取失败时退回选项 / 源文件名推断）。
func imageResultMeta(info imgx.ImageInfo, infoErr error, optFormat, srcName string) (format, ext string) {
	format, ext = "PNG", ".png"
	if infoErr == nil {
		format = strings.ToUpper(info.Format)
		switch strings.ToLower(info.Format) {
		case "jpeg", "jpg":
			ext = ".jpg"
		case "png":
			ext = ".png"
		default:
			if info.Format != "" {
				ext = "." + strings.ToLower(info.Format)
			}
		}
		return format, ext
	}
	lowerName := strings.ToLower(srcName)
	if optFormat == "jpeg" || (optFormat == "" && (strings.HasSuffix(lowerName, ".jpg") || strings.HasSuffix(lowerName, ".jpeg"))) {
		return "JPEG", ".jpg"
	}
	return format, ext
}

func (a *App) saveImageResult() {
	if len(a.imgResult) == 0 {
		return
	}
	a.setImageErr(nil)
	a.imgMsg.Set("")
	name := a.imgResName
	if name == "" {
		name = "output.png"
	}
	saved, err := platform.SaveFile(a.t("common.save_result"), name, a.imgResult)
	if err != nil {
		a.setImageErr(err)
		return
	}
	if saved != "" {
		a.imgMsg.Set(saved)
	}
}
