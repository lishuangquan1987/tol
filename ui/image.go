package ui

import (
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	mgo "github.com/egoist/mygo/ui"
	"github.com/lishuangquan1987/mygo-antdesign/v2/ant"

	"github.com/lishuangquan1987/tol/internal/i18n"
	"github.com/lishuangquan1987/tol/internal/platform"
	"github.com/lishuangquan1987/tol/internal/tools/imgx"
)

var imgFormats = []string{"", "png", "jpeg"}

func (a *App) imagePage() {
	c := mgo.Current()
	t := mgo.Untrack(c.Theme)
	lang := a.lang.Peek()
	tr := func(key string, args ...any) string { return i18n.T(lang, key, args...) }
	col := a.pageColumn(t)
	col.Children(func() {
		ant.Title(tr("image.title"), ant.H3)
		ant.Paragraph(tr("image.desc"))

		ant.Card(tr("image.original"), func() {
			mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Wrap(true), s.Align(s.Center)).Children(func() {
				ant.Button(tr("image.pick"), ant.Primary(), ant.OnClick(a.pickImageFile))
				ant.Button(tr("image.clip"), ant.OnClick(a.pickImageClip))
				ant.Button(tr("common.fill_sample"), ant.ButtonText(), ant.OnClick(a.loadImageSample))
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

		ant.Card(tr("image.result_title"), func() {
			fieldStyle := s.Grow(1)
			if a.isMobile() {
				fieldStyle = s.Width(s.Fill)
			}
			mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(3)), s.Wrap(true), s.Align(s.End)).Children(func() {
				mgo.Column().Style(fieldStyle, s.MinWidth(t.Space(20)), s.Gap(t.Space(1))).Children(func() {
					ant.Paragraph(tr("image.format"), ant.TextStrong())
					mgo.Dynamic(func() {
						ant.Segmented(a.imgFmt, []string{tr("image.keep"), "PNG", "JPEG"})
					})
				})
				mgo.Column().Style(fieldStyle, s.MinWidth(t.Space(20)), s.Gap(t.Space(1))).Children(func() {
					ant.Paragraph(tr("image.quality"), ant.TextStrong())
					ant.TextInput(a.imgQuality, ant.AriaLabel(tr("image.quality")))
				})
				mgo.Column().Style(fieldStyle, s.MinWidth(t.Space(20)), s.Gap(t.Space(1))).Children(func() {
					ant.Paragraph(tr("image.maxw"), ant.TextStrong())
					ant.TextInput(a.imgMaxW, ant.AriaLabel(tr("image.maxw")))
				})
				mgo.Column().Style(fieldStyle, s.MinWidth(t.Space(20)), s.Gap(t.Space(1))).Children(func() {
					ant.Paragraph(tr("image.maxh"), ant.TextStrong())
					ant.TextInput(a.imgMaxH, ant.AriaLabel(tr("image.maxh")))
				})
			})
			mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Wrap(true), s.Align(s.Center)).Children(func() {
				ant.Button(tr("image.process"), ant.Primary(), ant.OnClick(func() { a.runImage("process") }))
				ant.Button(tr("image.favicon"), ant.OnClick(func() { a.runImage("favicon") }))
				mgo.Dynamic(func() {
					_ = a.imgRev.Get()
					ant.Button(tr("image.save"), ant.Disabled(len(a.imgResult) == 0), ant.OnClick(a.saveImageResult))
				})
			})
			a.errorAlert(a.imgErr)
			mgo.Dynamic(func() {
				if name := a.imgMsg.Get(); name != "" {
					ant.Alert(tr("common.brand"), ant.AlertType(ant.StatusSuccess), ant.AlertDescription(tr("common.save_done", name)))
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
			a.imgErr.Set(a.errText(err))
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
			a.imgErr.Set(a.errText(err))
			return
		}
		if len(data) == 0 {
			a.imgErr.Set(a.t("image.empty"))
			return
		}
		a.setImageBytes(data, "clipboard.png")
	})
}

func (a *App) loadImageSample() {
	a.setImageBytes(imgx.Sample(), "sample.png")
}

func (a *App) setImageBytes(data []byte, name string) {
	a.imgErr.Set("")
	a.imgMsg.Set("")
	a.imgResult = nil
	a.imgOrigFmt, a.imgOrigW, a.imgOrigH, a.imgOrigBytes = "", 0, 0, 0
	a.imgResFmt, a.imgResFav = "", false
	a.imgRev.Set(a.imgRev.Peek() + 1)
	info, err := imgx.Info(data)
	if err != nil {
		a.imgBytes = nil
		a.imgName = ""
		a.refreshImageInfo()
		a.imgErr.Set(a.errText(err))
		return
	}
	a.imgBytes = data
	a.imgName = name
	a.imgOrigFmt = info.Format
	a.imgOrigW, a.imgOrigH, a.imgOrigBytes = info.Width, info.Height, info.Bytes
	a.refreshImageInfo()
	a.imgRev.Set(a.imgRev.Peek() + 1)
}

func (a *App) refreshImageInfo() {
	if a.imgOrigBytes > 0 {
		a.imgInfo.Set(a.t("image.info", strings.ToUpper(a.imgOrigFmt), a.imgOrigW, a.imgOrigH, a.imgOrigBytes))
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
		a.imgResInfo.Set(a.t("image.result", strings.ToUpper(format), len(a.imgResult)))
	} else {
		a.imgResInfo.Set("")
	}
}

func (a *App) runImage(op string) {
	a.imgErr.Set("")
	a.imgMsg.Set("")
	if len(a.imgBytes) == 0 {
		a.imgErr.Set(a.t("image.empty"))
		return
	}
	if op == "favicon" {
		out, err := imgx.Favicon(a.imgBytes)
		if err != nil {
			a.imgErr.Set(a.errText(err))
			return
		}
		a.imgResult = out
		a.imgResName = "favicon.ico"
		a.imgResFmt = "ICO"
		a.imgResFav = true
		a.refreshImageInfo()
		a.imgRev.Set(a.imgRev.Peek() + 1)
		a.pushHistory("image", a.imgName)
		return
	}
	opt := imgx.Options{Format: imgFormats[a.imgFmt.Peek()], Quality: 82}
	if q, err := strconv.Atoi(strings.TrimSpace(a.imgQuality.Peek())); err == nil {
		if q < 1 {
			q = 1
		}
		if q > 100 {
			q = 100
		}
		opt.Quality = q
	}
	if w, err := strconv.Atoi(strings.TrimSpace(a.imgMaxW.Peek())); err == nil {
		opt.MaxWidth = w
	}
	if h, err := strconv.Atoi(strings.TrimSpace(a.imgMaxH.Peek())); err == nil {
		opt.MaxHeight = h
	}
	out, err := imgx.Resize(a.imgBytes, opt)
	if err != nil {
		a.imgErr.Set(a.errText(err))
		return
	}
	a.imgResult = out
	info, infoErr := imgx.Info(out)
	format, ext := imageResultMeta(info, infoErr, opt.Format, a.imgName)
	a.imgResName = "output" + ext
	a.imgResFmt = format
	a.imgResFav = false
	a.refreshImageInfo()
	a.imgRev.Set(a.imgRev.Peek() + 1)
	a.pushHistory("image", a.imgName)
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
	a.imgErr.Set("")
	a.imgMsg.Set("")
	name := a.imgResName
	if name == "" {
		name = "output.png"
	}
	saved, err := platform.SaveFile(a.t("common.save_result"), name, a.imgResult)
	if err != nil {
		a.imgErr.Set(a.errText(err))
		return
	}
	if saved != "" {
		a.imgMsg.Set(saved)
	}
}
