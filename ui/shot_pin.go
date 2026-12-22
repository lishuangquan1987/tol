//go:build !js

package ui

import (
	"bytes"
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
)

// 钉在桌面最上层的截图窗口（只在 UI 线程读写，避免被 GC）。
var shotPins []*shotPin

// shotPin 是微信式“钉图”浮窗：显示截图，可拖动、双击 / 右键 / Esc 关闭，
// 顶部提供复制、保存、关闭按钮。
type shotPin struct {
	app  *App
	img  image.Image
	bm   *mgo.Bitmap
	win  *mygo.Window
	w, h int

	dragging                   bool
	startCursorX, startCursorY int
	startWinX, startWinY       int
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
	p := &shotPin{app: a, img: img, w: w, h: h}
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

func (p *shotPin) view() {
	tr := p.app.t
	t := mgo.Untrack(mgo.Current().Theme)
	mgo.Shortcut(0, mgo.KeyEscape, p.close)
	mgo.Shortcut(mgo.Cmd, mgo.KeyC, p.copy)
	mgo.Shortcut(mgo.Cmd, mgo.KeyS, p.save)

	root := mgo.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(s.RGB(18, 18, 18)), s.Cursor(s.CursorMove))
	root.Children(func() {
		canvas := mgo.Box().Style(s.Width(s.Fill), s.Height(s.Fill))
		canvas.Draw(func(p2 *mgo.Painter, r mgo.Rect) {
			p2.Image(p.bm, r, mgo.FillBox)
			p2.Border(r, s.RGBA(255, 255, 255, 0.35), 1, 0)
		})
		canvas.OnPointer(func(ev mgo.PointerEvent) {
			switch ev.Kind {
			case mgo.PointerPress:
				switch ev.Button {
				case 1:
					// 右键关闭钉图，与微信桌面浮窗的退出习惯一致。
					p.close()
					return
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
				if p.dragging && p.win != nil {
					cur := mygo.Screen.CursorScreenPoint()
					p.win.SetPosition(p.startWinX+cur.X-p.startCursorX, p.startWinY+cur.Y-p.startCursorY)
				}
			case mgo.PointerRelease:
				if ev.Button == 0 {
					p.dragging = false
				}
			case mgo.PointerCancel:
				p.dragging = false
			}
		})
		if p.w >= 120 {
			// 右上角悬浮按钮：复制 / 保存 / 关闭（图标 + 悬停提示）。
			mgo.Row().Style(s.Position(s.Absolute), s.Top(6), s.Right(6), s.Gap(t.Space(0.5))).Children(func() {
				ant.Tooltip(tr("shot.copy_tip"), func() {
					ant.Button("", ant.Size(ant.Small), ant.ButtonText(), ant.ButtonIcon(ant.Copy), ant.AriaLabel(tr("shot.copy")), ant.OnClick(p.copy))
				})
				ant.Tooltip(tr("shot.save_tip"), func() {
					ant.Button("", ant.Size(ant.Small), ant.ButtonText(), ant.ButtonIcon(ant.Save), ant.AriaLabel(tr("shot.save")), ant.OnClick(p.save))
				})
				ant.Tooltip(tr("common.close"), func() {
					ant.Button("", ant.Size(ant.Small), ant.ButtonText(), ant.ButtonIcon(ant.Close), ant.AriaLabel(tr("common.close")), ant.OnClick(p.close))
				})
			})
		}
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
	p.win = nil
	p.dragging = false
	for i, o := range shotPins {
		if o == p {
			shotPins = append(shotPins[:i], shotPins[i+1:]...)
			break
		}
	}
	p.img = nil
	p.bm = nil
}
