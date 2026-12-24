//go:build !js

package ui

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/png"
	"math"
	"path/filepath"
	"time"

	mygo "github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	mgo "github.com/egoist/mygo/ui"
	"github.com/lishuangquan1987/mygo-antdesign/v2/ant"

	"github.com/lishuangquan1987/tol/internal/platform"
	"github.com/lishuangquan1987/tol/internal/tools/ocrx"
)

// 钉在桌面最上层的截图窗口（只在 UI 线程读写，避免被 GC）。
var shotPins []*shotPin

// 钉图文字层状态（选字模式内）。
const (
	pinTextIdle = iota
	pinTextLoading
	pinTextReady
	pinTextEmpty
	pinTextFailed
)

// shotPin 是微信式“钉图”浮窗：显示截图，可拖动、双击 / 右键 / Esc 关闭，
// 顶部提供复制、保存、关闭按钮；Windows 桌面还提供「选字」OCR 文字层。
type shotPin struct {
	app  *App
	img  image.Image
	bm   *mgo.Bitmap
	win  *mygo.Window
	w, h int

	dragging                   bool
	startCursorX, startCursorY int
	startWinX, startWinY       int

	// 文字层（OCR）状态。
	textMode  bool
	textState int
	doc       ocrx.Document
	sel       ocrx.Selection
	hasSel    bool
	selecting bool
	ocrGen    uint64
	ocrCancel context.CancelFunc
	ocrErr    error
	closed    bool

	noticeKey string
	noticeGen uint64

	uiRev     *mgo.Signal[int]
	cursorSig *mgo.Signal[s.CursorShape]
}

// pinDisplaySize 把截图像素尺寸按显示器缩放换算为 DIP，并等比限制在桌面可用范围内。
func pinDisplaySize(pxW, pxH int, scale float64, maxW, maxH int) (int, int) {
	if scale <= 0 {
		scale = 1
	}
	w := int(math.Round(float64(pxW) / scale))
	h := int(math.Round(float64(pxH) / scale))
	if w < 1 {
		w = 1
	}
	if h < 1 {
		h = 1
	}
	if maxW > 0 && maxH > 0 && (w > maxW || h > maxH) {
		r := math.Min(float64(maxW)/float64(w), float64(maxH)/float64(h))
		w = int(math.Round(float64(w) * r))
		h = int(math.Round(float64(h) * r))
		if w < 1 {
			w = 1
		}
		if h < 1 {
			h = 1
		}
	}
	return w, h
}

func clampInt(v, lo, hi int) int {
	if hi < lo {
		hi = lo
	}
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func clamp01f(v float64) float64 {
	if v < 0 || v != v {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

// openShotPin 打开一个置顶无边框的钉图窗口，位置尽量对齐原截图所在区域。
func (a *App) openShotPin(img image.Image, scale float64, wantX, wantY int) {
	if img == nil || img.Bounds().Empty() {
		return
	}
	cursor := mygo.Screen.CursorScreenPoint()
	disp := mygo.Screen.DisplayNearestPoint(mygo.Point{X: wantX, Y: wantY})
	if disp.Bounds.Width <= 0 || disp.Bounds.Height <= 0 {
		disp = mygo.Screen.DisplayNearestPoint(cursor)
	}
	maxW, maxH := disp.Bounds.Width*9/10, disp.Bounds.Height*9/10
	w, h := pinDisplaySize(img.Bounds().Dx(), img.Bounds().Dy(), scale, maxW, maxH)
	x, y := wantX, wantY
	if disp.Bounds.Width > 0 && disp.Bounds.Height > 0 {
		x = clampInt(x, disp.Bounds.X, disp.Bounds.X+disp.Bounds.Width-w)
		y = clampInt(y, disp.Bounds.Y, disp.Bounds.Y+disp.Bounds.Height-h)
	}
	p := &shotPin{
		app:       a,
		img:       img,
		w:         w,
		h:         h,
		uiRev:     mgo.NewSignal(0),
		cursorSig: mgo.NewSignal(s.CursorMove),
	}
	p.bm = mgo.NewBitmap(img)
	pos := mygo.Point{X: x, Y: y}
	win := mygo.NewWindow(mygo.WindowOptions{
		Title:           "TOL Pin",
		Width:           w,
		Height:          h,
		Position:        &pos,
		Frameless:       true,
		AlwaysOnTop:     true,
		SkipTaskbar:     true,
		DisableResize:   true,
		BackgroundColor: "#101010",
		Content:         mgo.View(p.view),
	})
	p.win = win
	// OS 级关闭同样从全局列表移除并释放对大图 / 窗口的引用，避免热键反复
	// 钉图后漂浮对象长期占用内存。
	win.OnClosed(func() { p.forget() })
	shotPins = append(shotPins, p)
}

func (p *shotPin) bump() {
	if p == nil || p.uiRev == nil {
		return
	}
	p.uiRev.Set(p.uiRev.Get() + 1)
}

// toggleTextMode 进入 / 退出钉图文字层。
func (p *shotPin) toggleTextMode() {
	if p.textMode {
		p.exitTextMode()
		return
	}
	p.textMode = true
	p.selecting = false
	p.hasSel = false
	if p.textState == pinTextFailed || p.textState == pinTextEmpty {
		p.textState = pinTextIdle
		p.ocrErr = nil
	}
	if p.cursorSig != nil {
		p.cursorSig.Set(s.CursorText)
	}
	if p.app != nil {
		// 首次 / 定期刷新状态；之后由 afterOCRStatusChange 在结果回主线程后触发 tryStartOCR。
		p.app.ensureOCRStatus(false)
	}
	p.tryStartOCR()
	p.bump()
}

func (p *shotPin) exitTextMode() {
	if !p.textMode {
		return
	}
	p.textMode = false
	p.selecting = false
	p.hasSel = false
	if p.ocrCancel != nil {
		p.ocrCancel()
		p.ocrCancel = nil
	}
	p.ocrGen++
	if p.textState == pinTextLoading {
		p.textState = pinTextIdle
	}
	if p.cursorSig != nil {
		p.cursorSig.Set(s.CursorMove)
	}
	p.noticeKey = ""
	p.noticeGen++
	p.bump()
}

func (p *shotPin) canSelect() bool {
	return p.textMode && p.textState == pinTextReady && len(p.doc.Lines) > 0
}

// tryStartOCR 仅在文字模式、就绪、状态为空闲时启动一次识别；进入选字后若缺
// 引擎 / 模型，等用户点安装 / 下载并刷新状态后由 afterOCRStatusChange 再次调用。
func (p *shotPin) tryStartOCR() {
	if p == nil || p.app == nil || p.closed || !p.textMode || p.textState != pinTextIdle {
		return
	}
	c := p.app.ocrCtl()
	if c.jobKind != ocrJobNone || !c.checked || !c.engine.Found || c.statusErr != nil || len(c.missing) > 0 {
		return
	}
	p.startOCR()
}

func (p *shotPin) startOCR() {
	a := p.app
	c := a.ocrCtl()
	exe, dir, img := c.engine.Path, c.modelDir, p.img
	p.ocrGen++
	gen := p.ocrGen
	ctx, cancel := context.WithCancel(context.Background())
	p.ocrCancel = cancel
	p.textState = pinTextLoading
	p.ocrErr = nil
	p.hasSel = false
	p.selecting = false
	p.bump()
	go func() {
		// 全局单槽：同一时间只跑一个 Tesseract，避免多张钉图同时识别占满 CPU。
		select {
		case c.gate <- struct{}{}:
		case <-ctx.Done():
			cancel()
			return
		}
		defer func() { <-c.gate }()
		var doc ocrx.Document
		var err error
		if ctx.Err() != nil {
			err = ctx.Err()
		} else {
			var buf bytes.Buffer
			if e := png.Encode(&buf, img); e != nil {
				err = e
			} else {
				processed := buf.Bytes()
				if ocrPreprocessFn != nil {
					processed, err = ocrPreprocessFn(processed)
				}
				if err == nil {
					var tsv []byte
					tsv, err = ocrRunTesseractFn(ctx, exe, dir, processed)
					if err == nil {
						doc, err = ocrParseTSVFn(bytes.NewReader(tsv))
					}
				}
			}
		}
		cancel()
		a.postUI(func() {
			if p.closed || p.ocrGen != gen {
				return
			}
			p.ocrCancel = nil
			if err != nil {
				if errors.Is(err, context.Canceled) {
					p.textState = pinTextIdle
				} else {
					p.textState = pinTextFailed
					p.ocrErr = err
				}
				p.bump()
				return
			}
			p.doc = doc
			p.hasSel = false
			p.selecting = false
			if doc.Empty() {
				p.textState = pinTextEmpty
			} else {
				p.textState = pinTextReady
			}
			p.bump()
		})
	}()
}

func (p *shotPin) retryTextOCR() {
	if p.textState == pinTextLoading {
		return
	}
	p.textState = pinTextIdle
	p.ocrErr = nil
	p.doc = ocrx.Document{}
	p.tryStartOCR()
	p.bump()
}

// afterOCRStatusChange 在 App 级 OCR 状态 / 准备任务变化后由 UI 线程调用。
func (p *shotPin) afterOCRStatusChange() {
	if p == nil || p.closed {
		return
	}
	if p.textMode {
		p.tryStartOCR()
	}
	p.bump()
}

func (a *App) afterOCRStatusChange() {
	for _, p := range shotPins {
		p.afterOCRStatusChange()
	}
}

// normPoint 把窗口内像素坐标映射成图片归一化坐标（钉图等比缩放到 w×h）。
func (p *shotPin) normPoint(x, y float32) (float64, float64) {
	if p.w <= 0 || p.h <= 0 {
		return 0, 0
	}
	return clamp01f(float64(x) / float64(p.w)), clamp01f(float64(y) / float64(p.h))
}

func (p *shotPin) beginTextSelect(x, y float64, clicks int) {
	li, ok := ocrx.LineAt(p.doc, x, y)
	if !ok {
		p.hasSel = false
		p.selecting = false
		p.bump()
		return
	}
	if clicks >= 2 {
		if sel, ok := ocrx.SelectLine(p.doc, li); ok {
			p.sel = sel
			p.hasSel = true
		}
		p.selecting = false
		p.bump()
		return
	}
	off := ocrx.CharIndexAt(p.doc.Lines[li], x)
	pos := ocrx.Position{Line: li, Offset: off}
	p.sel = ocrx.Selection{Anchor: pos, Focus: pos}
	p.hasSel = true
	p.selecting = true
	p.bump()
}

func (p *shotPin) dragTextSelect(x, y float64) {
	if len(p.doc.Lines) == 0 {
		return
	}
	li, ok := ocrx.LineAt(p.doc, x, y)
	if !ok {
		li, ok = ocrx.NearestLine(p.doc, y)
	}
	if !ok || li < 0 || li >= len(p.doc.Lines) {
		return
	}
	r := p.doc.Lines[li].Rect
	if x < r.X0 {
		x = r.X0
	}
	if x > r.X1 {
		x = r.X1
	}
	p.sel.Focus = ocrx.Position{Line: li, Offset: ocrx.CharIndexAt(p.doc.Lines[li], x)}
	p.bump()
}

func (p *shotPin) selectionText() string {
	if !p.canSelect() || !p.hasSel {
		return ""
	}
	return ocrx.SelectedText(p.doc, p.sel)
}

func (p *shotPin) selectAllText() {
	if !p.canSelect() {
		return
	}
	p.sel = ocrx.All(p.doc)
	p.hasSel = true
	p.selecting = false
	p.bump()
}

func (p *shotPin) flashNotice(key string) {
	p.noticeKey = key
	p.noticeGen++
	gen := p.noticeGen
	p.bump()
	if p.app == nil {
		return
	}
	time.AfterFunc(1500*time.Millisecond, func() {
		p.app.postUI(func() {
			if p.closed || p.noticeGen != gen || p.noticeKey != key {
				return
			}
			p.noticeKey = ""
			p.bump()
		})
	})
}

func (p *shotPin) copySelection() {
	txt := p.selectionText()
	if txt == "" {
		return
	}
	if err := ocrCopyTextFn(txt); err != nil {
		p.flashNotice("shot.text_copy_failed")
		return
	}
	p.flashNotice("shot.text_copied")
}

func (p *shotPin) copyAllText() {
	if !p.canSelect() {
		return
	}
	txt := ocrx.FullText(p.doc)
	if txt == "" {
		return
	}
	if err := ocrCopyTextFn(txt); err != nil {
		p.flashNotice("shot.text_copy_failed")
		return
	}
	p.flashNotice("shot.text_copied_all")
}

func (p *shotPin) openSettings() {
	if p.app == nil {
		return
	}
	p.app.navigate(pageSettings)
	p.app.showMainWindow()
}

func (p *shotPin) onPointer(ev mgo.PointerEvent) {
	switch ev.Kind {
	case mgo.PointerPress:
		if p.textMode {
			switch ev.Button {
			case 1:
				// 文字模式下右键先退出选字（不关闭钉图）。
				p.exitTextMode()
			case 0:
				if p.canSelect() {
					x, y := p.normPoint(ev.X, ev.Y)
					p.beginTextSelect(x, y, ev.Clicks)
				}
			}
			return
		}
		switch ev.Button {
		case 1:
			// 右键关闭钉图，与微信桌面浮窗的退出习惯一致。
			p.close()
		case 0:
			if ev.Clicks >= 2 {
				p.close()
				return
			}
			if p.win == nil {
				return
			}
			p.dragging = true
			cur := mygo.Screen.CursorScreenPoint()
			p.startCursorX, p.startCursorY = cur.X, cur.Y
			p.startWinX, p.startWinY = p.win.Position()
		}
	case mgo.PointerMove:
		if p.textMode {
			if p.selecting && p.canSelect() {
				x, y := p.normPoint(ev.X, ev.Y)
				p.dragTextSelect(x, y)
			}
			return
		}
		if p.dragging && p.win != nil {
			cur := mygo.Screen.CursorScreenPoint()
			p.win.SetPosition(p.startWinX+cur.X-p.startCursorX, p.startWinY+cur.Y-p.startCursorY)
		}
	case mgo.PointerRelease:
		if p.textMode {
			if ev.Button == 0 {
				p.selecting = false
			}
			return
		}
		if ev.Button == 0 {
			p.dragging = false
		}
	case mgo.PointerCancel:
		if p.textMode {
			p.selecting = false
			return
		}
		p.dragging = false
	}
}

func (p *shotPin) view() {
	tr := p.app.t
	t := mgo.Untrack(mgo.Current().Theme)
	c := p.app.ocrCtl()
	mgo.Shortcut(0, mgo.KeyEscape, func() {
		if p.textMode {
			p.exitTextMode()
			return
		}
		p.close()
	})
	mgo.Shortcut(mgo.Cmd, mgo.KeyC, func() {
		if p.textMode {
			p.copySelection()
			return
		}
		p.copy()
	})
	mgo.Shortcut(mgo.Cmd, mgo.KeyA, func() {
		if p.canSelect() {
			p.selectAllText()
		}
	})
	mgo.Shortcut(mgo.Cmd, mgo.KeyS, p.save)

	root := mgo.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(s.RGB(18, 18, 18)), s.Cursor(p.cursorSig))
	root.Children(func() {
		canvas := mgo.Box().Style(s.Width(s.Fill), s.Height(s.Fill))
		canvas.Draw(func(painter *mgo.Painter, r mgo.Rect) {
			_ = p.uiRev.Peek()
			_ = c.rev.Peek()
			painter.Image(p.bm, r, mgo.FillBox)
			if p.canSelect() && p.hasSel {
				for _, q := range ocrx.SelectionRects(p.doc, p.sel) {
					if q.Empty() {
						continue
					}
					rr := mgo.Rect{
						X: r.X + float32(q.X0)*r.W,
						Y: r.Y + float32(q.Y0)*r.H,
						W: float32(q.Width()) * r.W,
						H: float32(q.Height()) * r.H,
					}
					painter.Fill(rr, t.Accent.Alpha(0.38), 0)
				}
			}
			painter.Border(r, s.RGBA(255, 255, 255, 0.35), 1, 0)
		})
		canvas.OnPointer(p.onPointer)
		{
			// 右上角悬浮按钮：选字（Windows）/ 复制 / 保存 / 关闭。极窄钉图放不下
			// 四个按钮时按宽度降级（去掉选字 / 保存，仍保留复制与关闭），不能再整组隐藏
			// 让鼠标用户找不到任何操作入口。
			full := p.w >= 120
			inset := t.Space(1.5)
			if !full {
				inset = t.Space(1)
			}
			mgo.Row().Style(s.Position(s.Absolute), s.Top(inset), s.Right(inset), s.Gap(t.Space(0.5))).Children(func() {
				if platform.OCRSupported() && full {
					ant.Tooltip(tr("shot.select_text"), func() {
						ant.Button("", ant.Size(ant.Small), ant.ButtonText(), ant.ButtonIcon(ant.Edit),
							ant.AriaLabel(tr("shot.select_text")), ant.OnClick(p.toggleTextMode))
					})
				}
				if full || p.w >= 58 {
					ant.Tooltip(tr("shot.copy_tip"), func() {
						ant.Button("", ant.Size(ant.Small), ant.ButtonText(), ant.ButtonIcon(ant.Copy), ant.AriaLabel(tr("shot.copy")), ant.OnClick(p.copy))
					})
				}
				if full || p.w >= 84 {
					ant.Tooltip(tr("shot.save_tip"), func() {
						ant.Button("", ant.Size(ant.Small), ant.ButtonText(), ant.ButtonIcon(ant.Save), ant.AriaLabel(tr("shot.save")), ant.OnClick(p.save))
					})
				}
				ant.Tooltip(tr("common.close"), func() {
					ant.Button("", ant.Size(ant.Small), ant.ButtonText(), ant.ButtonIcon(ant.Close), ant.AriaLabel(tr("common.close")), ant.OnClick(p.close))
				})
			})
		}
		if platform.OCRSupported() {
			p.overlay(tr, t, c)
		}
	})
}

// overlay 在钉图底部绘制文字模式的提示 / 进度 / 复制操作与缺失前置条件时的准备卡。
func (p *shotPin) overlay(tr func(string, ...any) string, t *mgo.Theme, c *ocrController) {
	mgo.Dynamic(func() {
		_ = p.uiRev.Get()
		_ = c.rev.Get()
		if p.closed || (!p.textMode && p.noticeKey == "") {
			return
		}
		mgo.Column().Style(
			s.Position(s.Absolute), s.Left(8), s.Right(8), s.Bottom(8),
			s.Gap(t.Space(1)), s.Align(s.Center), s.Padding(t.Space(2)),
			s.Background(t.Surface.Alpha(0.95)), s.Radius(t.Radius),
			s.BorderWidth(1), s.BorderColor(t.Border),
		).Children(func() {
			if !p.textMode {
				if p.noticeKey != "" {
					liveHintParagraph(tr(p.noticeKey), ant.TextSecondary())
				}
				return
			}
			if p.textState == pinTextReady {
				p.readyOverlay(tr, t)
				return
			}
			if p.textState == pinTextLoading {
				liveHintParagraph(tr("shot.text_loading"), ant.TextSecondary())
				return
			}
			if p.textState == pinTextEmpty || p.textState == pinTextFailed {
				msg := tr("shot.text_empty")
				if p.textState == pinTextFailed {
					msg = tr("shot.text_failed") + " · " + ocrErrText(tr, p.ocrErr)
				}
				if p.textState == pinTextFailed {
					liveHintErrorParagraph(msg)
				} else {
					liveStatusParagraph(msg)
				}
				mgo.Row().Style(s.Gap(t.Space(1)), s.Wrap(true), s.Align(s.Center)).Children(func() {
					ant.Button(tr("ocr.retry"), ant.Size(ant.Small), ant.OnClick(p.retryTextOCR))
					ant.Button(tr("shot.exit_text_mode"), ant.Size(ant.Small), ant.ButtonText(), ant.OnClick(p.exitTextMode))
				})
				return
			}
			p.setupOverlay(tr, t, c)
		})
	})
}

func (p *shotPin) readyOverlay(tr func(string, ...any) string, t *mgo.Theme) {
	msg := ""
	if p.noticeKey != "" {
		msg = tr(p.noticeKey)
	} else if !p.hasSel {
		msg = tr("shot.text_select_hint")
	}
	if msg != "" {
		liveHintParagraph(msg, ant.TextSecondary())
	}
	mgo.Row().Style(s.Gap(t.Space(1)), s.Wrap(true), s.Align(s.Center)).Children(func() {
		ant.Button(tr("shot.copy_selected"), ant.Size(ant.Small), ant.Disabled(p.selectionText() == ""), ant.OnClick(p.copySelection))
		ant.Button(tr("shot.copy_all"), ant.Size(ant.Small), ant.ButtonText(), ant.OnClick(p.copyAllText))
		ant.Button(tr("shot.exit_text_mode"), ant.Size(ant.Small), ant.ButtonText(), ant.OnClick(p.exitTextMode))
	})
}

func (p *shotPin) setupOverlay(tr func(string, ...any) string, t *mgo.Theme, c *ocrController) {
	if c.jobKind != ocrJobNone {
		switch c.jobKind {
		case ocrJobInstallerDownload:
			liveStatusParagraph(tr("ocr.downloading_installer"))
			liveHintParagraph(tr("ocr.progress", c.jobPercent, ocrSpeedText(c.jobBPS)), ant.TextSecondary())
		case ocrJobInstalling:
			liveStatusParagraph(tr("ocr.installing"))
		case ocrJobModelsDownload:
			liveStatusParagraph(tr("ocr.downloading_models"))
			liveHintParagraph(tr("ocr.progress", c.jobPercent, ocrSpeedText(c.jobBPS)), ant.TextSecondary())
		}
		if c.jobKind == ocrJobInstallerDownload || c.jobKind == ocrJobModelsDownload {
			ant.Button(tr("ocr.cancel"), ant.Size(ant.Small), ant.ButtonText(), ant.OnClick(p.app.cancelOCRJob))
		}
		return
	}
	if c.jobErr != nil {
		liveHintErrorParagraph(ocrErrText(tr, c.jobErr), ant.TextSecondary())
	}
	// 前置条件还没就绪。
	if !c.checked {
		liveHintParagraph(tr("ocr.checking"), ant.TextSecondary())
		return
	}
	if c.engine.Found && c.statusErr == nil && len(c.missing) == 0 {
		// 状态已就绪，tryStartOCR 即将启动 / 已在启动。
		liveHintParagraph(tr("shot.text_loading"), ant.TextSecondary())
		return
	}
	if p.w < 280 {
		liveHintParagraph(ocrEngineStatusText(tr, c), ant.TextSecondary())
		if c.engine.Found && len(c.missing) > 0 {
			liveHintParagraph(ocrModelStatusText(tr, c), ant.TextSecondary())
		}
		ant.Button(tr("shot.text_setup_compact"), ant.Size(ant.Small), ant.OnClick(p.openSettings))
		return
	}
	hintParagraph(tr("shot.text_setup_title"), ant.TextSecondary())
	if !c.engine.Found {
		liveHintParagraph(ocrEngineStatusText(tr, c), ant.TextSecondary())
	}
	if c.engine.Found && c.statusErr == nil && len(c.missing) > 0 {
		liveHintParagraph(ocrModelStatusText(tr, c), ant.TextSecondary())
	}
	mgo.Row().Style(s.Gap(t.Space(1)), s.Wrap(true), s.Align(s.Center)).Children(func() {
		if !c.engine.Found {
			stillRunning := errors.Is(c.jobErr, platform.ErrOCRInstallerStillRunning)
			ant.Button(tr("ocr.install"), ant.Size(ant.Small), ant.Primary(), ant.Disabled(stillRunning), ant.OnClick(p.app.startOCRInstall))
		} else if c.statusErr == nil && len(c.missing) > 0 {
			ant.Button(tr("ocr.download_models"), ant.Size(ant.Small), ant.Primary(), ant.OnClick(p.app.startOCRModelDownload))
		} else if c.statusErr != nil {
			liveHintErrorParagraph(tr("ocr.model_dir_failed"), ant.TextSecondary())
		}
		ant.Button(tr("ocr.redetect"), ant.Size(ant.Small), ant.ButtonText(), ant.OnClick(p.app.redetectOCR))
		ant.Button(tr("shot.text_setup_compact"), ant.Size(ant.Small), ant.ButtonText(), ant.OnClick(p.openSettings))
	})
}

func (p *shotPin) png() ([]byte, error) {
	var buf bytes.Buffer
	if err := png.Encode(&buf, p.img); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func (p *shotPin) copy() {
	data, err := p.png()
	if err != nil {
		return
	}
	if err := platform.WriteClipboardImage(data); err != nil {
		return
	}
	if p.app != nil {
		p.app.setShotMsg("shot.copied")
	}
}

func (p *shotPin) save() {
	data, err := p.png()
	if err != nil || p.app == nil {
		return
	}
	name := "screenshot-" + time.Now().Format("20060102-150405") + ".png"
	defaultPath := name
	if dir, ok := platform.StoreGet("shot.saveDir"); ok && dir != "" {
		defaultPath = filepath.Join(dir, name)
	}
	var parent any
	if p.win != nil {
		parent = p.win
	}
	saved, err := platform.SaveFileFor(p.app.t("common.save_result"), defaultPath, data, parent)
	if err != nil || saved == "" {
		return
	}
	if dir := filepath.Dir(saved); dir != "" && dir != "." {
		_ = platform.StoreSet("shot.saveDir", dir)
	}
	p.app.setShotMsg("shot.saved")
}

func (p *shotPin) close() {
	if p.win != nil {
		w := p.win
		p.win = nil
		w.Close()
	}
	p.forget()
}

// forget 幂等移除钉图并清空引用（正常关闭与系统关闭共用）。
func (p *shotPin) forget() {
	if p.ocrCancel != nil {
		p.ocrCancel()
		p.ocrCancel = nil
	}
	p.closed = true
	p.ocrGen++
	p.win = nil
	p.dragging = false
	p.selecting = false
	for i, o := range shotPins {
		if o == p {
			shotPins = append(shotPins[:i], shotPins[i+1:]...)
			break
		}
	}
	p.img = nil
	p.bm = nil
	p.doc = ocrx.Document{}
	p.noticeKey = ""
}
