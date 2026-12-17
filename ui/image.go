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
	col := mgo.Column().Style(s.Width(s.Fill), s.Padding(t.Space(5)), s.Gap(t.Space(4)))
	col.Children(func() {
		ant.Title(tr("image.title"), ant.H3)
		ant.Paragraph(tr("image.desc"))

		ant.Card(tr("image.original"), func() {
			mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Wrap(true), s.Align(s.Center)).Children(func() {
				ant.Button(tr("image.pick"), ant.Primary(), ant.Disabled(!platform.IsDesktop()), ant.OnClick(a.pickImageFile))
				ant.Button(tr("image.clip"), ant.Disabled(!platform.IsDesktop()), ant.OnClick(a.pickImageClip))
				if !platform.IsDesktop() {
					ant.Paragraph(tr("common.desktop_only"), ant.TextSecondary())
				}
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
			mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(3)), s.Wrap(true), s.Align(s.End)).Children(func() {
				mgo.Column().Style(s.Gap(t.Space(1))).Children(func() {
					ant.Paragraph(tr("image.format"), ant.TextStrong())
					mgo.Dynamic(func() {
						ant.Segmented(a.imgFmt, []string{tr("image.keep"), "PNG", "JPEG"})
					})
				})
				mgo.Column().Style(s.Width(t.Space(22)), s.Gap(t.Space(1))).Children(func() {
					ant.Paragraph(tr("image.quality"), ant.TextStrong())
					ant.TextInput(a.imgQuality, ant.AriaLabel(tr("image.quality")))
				})
				mgo.Column().Style(s.Width(t.Space(22)), s.Gap(t.Space(1))).Children(func() {
					ant.Paragraph(tr("image.maxw"), ant.TextStrong())
					ant.TextInput(a.imgMaxW, ant.AriaLabel(tr("image.maxw")))
				})
				mgo.Column().Style(s.Width(t.Space(22)), s.Gap(t.Space(1))).Children(func() {
					ant.Paragraph(tr("image.maxh"), ant.TextStrong())
					ant.TextInput(a.imgMaxH, ant.AriaLabel(tr("image.maxh")))
				})
			})
			mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Wrap(true), s.Align(s.Center)).Children(func() {
				ant.Button(tr("image.process"), ant.Primary(), ant.OnClick(func() { a.runImage("process") }))
				ant.Button(tr("image.favicon"), ant.OnClick(func() { a.runImage("favicon") }))
				ant.Button(tr("image.save"), ant.Disabled(len(a.imgResult) == 0), ant.OnClick(a.saveImageResult))
			})
			a.errorAlert(a.imgErr)
			mgo.Dynamic(func() {
				_ = a.imgRev.Get()
				if len(a.imgResult) == 0 {
					return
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
	path, err := platform.PickFile(a.t("image.pick"), []platform.FileFilter{{Name: "Images", Exts: []string{"png", "jpg", "jpeg", "gif", "ico"}}})
	if err != nil {
		a.imgErr.Set(a.errText(err))
		return
	}
	if path == "" {
		return
	}
	data, err := platform.ReadFile(path)
	if err != nil {
		a.imgErr.Set(a.errText(err))
		return
	}
	a.setImageBytes(data, path)
}

func (a *App) pickImageClip() {
	data := platform.ReadClipboardImage()
	if len(data) == 0 {
		a.imgErr.Set(a.t("image.empty"))
		return
	}
	a.setImageBytes(data, "clipboard.png")
}

func (a *App) setImageBytes(data []byte, name string) {
	a.imgErr.Set("")
	a.imgBytes = data
	a.imgName = name
	a.imgResult = nil
	info, err := imgx.Info(data)
	if err != nil {
		a.imgInfo.Set("")
		a.imgErr.Set(a.errText(err))
		a.imgRev.Set(a.imgRev.Peek() + 1)
		return
	}
	a.imgInfo.Set(a.t("image.info", strings.ToUpper(info.Format), info.Width, info.Height, info.Bytes))
	a.imgRev.Set(a.imgRev.Peek() + 1)
}

func (a *App) runImage(op string) {
	a.imgErr.Set("")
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
		a.imgInfo.Set(a.t("image.result", "ICO", len(out)))
		a.imgRev.Set(a.imgRev.Peek() + 1)
		a.pushHistory("image", a.imgName)
		return
	}
	opt := imgx.Options{Format: imgFormats[a.imgFmt.Peek()], Quality: 82}
	if q, err := strconv.Atoi(strings.TrimSpace(a.imgQuality.Peek())); err == nil {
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
	ext := ".png"
	if (opt.Format == "jpeg" || opt.Format == "") && !strings.HasSuffix(strings.ToLower(a.imgName), ".png") {
		ext = ".jpg"
	}
	a.imgResName = "output" + ext
	if info, err := imgx.Info(out); err == nil {
		a.imgInfo.Set(a.t("image.result", strings.ToUpper(info.Format), len(out)))
	} else {
		a.imgInfo.Set(a.t("image.result", "PNG", len(out)))
	}
	a.imgRev.Set(a.imgRev.Peek() + 1)
	a.pushHistory("image", a.imgName)
}

func (a *App) saveImageResult() {
	if len(a.imgResult) == 0 {
		return
	}
	name := a.imgResName
	if name == "" {
		name = "output.png"
	}
	if _, err := platform.SaveFile(a.t("common.save_result"), name, a.imgResult); err != nil {
		a.imgErr.Set(a.errText(err))
	}
}
