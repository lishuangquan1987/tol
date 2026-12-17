//go:build !js

package ui

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/png"
	"math"

	mygo "github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	mgo "github.com/egoist/mygo/ui"
	"github.com/lishuangquan1987/mygo-antdesign/v2/ant"

	"github.com/lishuangquan1987/tol/internal/i18n"
	"github.com/lishuangquan1987/tol/internal/platform"
	"github.com/lishuangquan1987/tol/internal/tools/shotx"
)

const shotToolbarH = 84

var shotColors = []string{"#ff3b30", "#ffcc00", "#2f80ed", "#34c759", "#ffffff", "#000000"}

type shotEditor struct {
	app      *App
	win      *mygo.Window
	img      image.Image
	bm       *mgo.Bitmap
	imgW     int
	imgH     int
	dispW    int
	dispH    int
	sel      [4]float64 // x1,y1,x2,y2（图像像素坐标）
	hasSel   bool
	tool     string
	color    string
	width    float64
	anns     []shotx.Annotation
	redo     []shotx.Annotation
	active   *shotx.Annotation
	dragging int // 0 无 / 1 框选 / 2 标注
	rev      *mgo.Signal[int]
	status   *mgo.Signal[string]
	text     *mgo.Signal[string]
}

func (a *App) startShot() {
	a.shotErr.Set("")
	a.shotMsg.Set("")
	go func() {
		data, err := platform.CaptureScreen()
		if err != nil {
			mygo.RunOnMain(func() {
				if errors.Is(err, platform.ErrCaptureBackend) {
					a.shotErr.Set(a.t("shot.wayland"))
				} else {
					a.shotErr.Set(a.t("shot.capture_failed", err))
				}
			})
			return
		}
		img, err := png.Decode(bytes.NewReader(data))
		if err != nil {
			mygo.RunOnMain(func() { a.shotErr.Set(a.t("shot.capture_failed", err)) })
			return
		}
		mygo.RunOnMain(func() { a.openShotWindow(img) })
	}()
}

func (a *App) openShotWindow(img image.Image) {
	disp := mygo.Screen.PrimaryDisplay()
	w, h := int(disp.Bounds.Width), int(disp.Bounds.Height)
	if w <= 0 || h <= 0 {
		w, h = img.Bounds().Dx(), img.Bounds().Dy()
	}
	ed := &shotEditor{
		app:    a,
		img:    img,
		imgW:   img.Bounds().Dx(),
		imgH:   img.Bounds().Dy(),
		dispW:  w,
		dispH:  h,
		tool:   "rect",
		color:  shotColors[0],
		width:  3,
		rev:    mgo.NewSignal(0),
		status: mgo.NewSignal(""),
		text:   mgo.NewSignal("TOL"),
	}
	ed.bm = mgo.NewBitmap(img)
	win := mygo.NewWindow(mygo.WindowOptions{
		Title:       "TOL Screenshot",
		Width:       w,
		Height:      h,
		Frameless:   true,
		AlwaysOnTop: true,
		FullScreen:  true,
		Content:     mgo.View(ed.view),
	})
	ed.win = win
	win.Focus()
}

func (ed *shotEditor) redraw() { ed.rev.Set(ed.rev.Get() + 1) }

func (ed *shotEditor) close() {
	if ed.win != nil {
		ed.win.Close()
	}
}

func (ed *shotEditor) canvasSize() (float32, float32) {
	cw := float32(ed.dispW)
	ch := float32(ed.dispH - shotToolbarH)
	if ch <= 0 {
		ch = 1
	}
	return cw, ch
}

func (ed *shotEditor) toImg(x, y float32) (float64, float64) {
	cw, ch := ed.canvasSize()
	return float64(x) * float64(ed.imgW) / float64(cw), float64(y) * float64(ed.imgH) / float64(ch)
}

func (ed *shotEditor) view() {
	tr := ed.app.t
	t := mgo.Untrack(mgo.Current().Theme)
	mgo.Shortcut(0, mgo.KeyEscape, ed.close)
	mgo.Shortcut(0, mgo.KeyEnter, func() { ed.confirm(false) })
	mgo.Shortcut(mgo.Cmd, mgo.KeyC, func() { ed.confirm(false) })
	mgo.Shortcut(mgo.Cmd, mgo.KeyS, func() { ed.confirm(true) })
	mgo.Shortcut(mgo.Cmd, mgo.KeyZ, ed.undo)
	mgo.Shortcut(mgo.Cmd|mgo.Shift, mgo.KeyZ, ed.redoLast)

	root := mgo.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(s.RGB(18, 18, 18)))
	root.Children(func() {
		// 工具栏
		bar := mgo.Column().Style(s.Width(s.Fill), s.Height(t.Space(shotToolbarH)), s.Background(s.RGB(28, 28, 30)), s.Padding(t.Space(1), t.Space(2)), s.Gap(t.Space(1)))
		bar.Children(func() {
			row1 := mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(1)), s.Align(s.Center), s.Wrap(true))
			row1.Children(func() {
				toolBtn := func(id, label string) {
					opts := []ant.ControlOption{ant.OnClick(func() {
						ed.tool = id
						ed.redraw()
					})}
					if ed.tool == id {
						opts = append(opts, ant.Primary())
					} else {
						opts = append(opts, ant.ButtonText())
					}
					ant.Button(label, opts...)
				}
				toolBtn("select", tr("recipe.op.text_trim"))
				toolBtn("rect", "□ "+tr("shot.title"))
				toolBtn("ellipse", "○")
				toolBtn("arrow", "→")
				toolBtn("pen", "✎")
				toolBtn("mosaic", "▦")
				toolBtn("number", "①")
				toolBtn("text", "A")
				ant.TextInput(ed.text, ant.AriaLabel("text"), ant.Placeholder("TEXT"))
				for _, col := range shotColors {
					col := col
					ant.Button("■", ant.OnClick(func() {
						ed.color = col
						ed.redraw()
					}))
				}
				ant.Button("1", ant.ButtonText(), ant.OnClick(func() { ed.width = 2; ed.redraw() }))
				ant.Button("3", ant.ButtonText(), ant.OnClick(func() { ed.width = 3; ed.redraw() }))
				ant.Button("6", ant.ButtonText(), ant.OnClick(func() { ed.width = 6; ed.redraw() }))
			})
			row2 := mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Align(s.Center), s.Wrap(true))
			row2.Children(func() {
				ant.Button("↶ "+tr("common.clear"), ant.ButtonText(), ant.OnClick(ed.undo))
				ant.Button("↷", ant.ButtonText(), ant.OnClick(ed.redoLast))
				ant.Button(tr("qr.decode_btn"), ant.ButtonText(), ant.OnClick(func() { ed.confirm(false) }))
				ant.Button(tr("image.save"), ant.ButtonText(), ant.OnClick(func() { ed.confirm(true) }))
				ant.Button("Esc", ant.ButtonText(), ant.OnClick(ed.close))
				mgo.Dynamic(func() {
					if st := ed.status.Get(); st != "" {
						ant.Paragraph(st, ant.TextStrong())
					}
				})
			})
		})

		// 画布
		canvas := mgo.Box().Style(s.Width(s.Fill), s.Grow(1), s.Height(s.Fill), s.Background(s.RGB(0, 0, 0)))
		canvas.Draw(func(p *mgo.Painter, r mgo.Rect) {
			_ = ed.rev.Peek()
			p.Image(ed.bm, r, mgo.FillBox)
			sx := r.W / float32(ed.imgW)
			sy := r.H / float32(ed.imgH)
			pos := func(x, y float64) (float32, float32) {
				return r.X + float32(x)*sx, r.Y + float32(y)*sy
			}
			dark := s.RGBA(0, 0, 0, 0.5)
			if !ed.hasSel {
				p.Fill(r, dark, 0)
			} else {
				x1, y1 := pos(ed.sel[0], ed.sel[1])
				x2, y2 := pos(ed.sel[2], ed.sel[3])
				if x2 < x1 {
					x1, x2 = x2, x1
				}
				if y2 < y1 {
					y1, y2 = y2, y1
				}
				p.Fill(mgo.Rect{X: r.X, Y: r.Y, W: r.W, H: y1 - r.Y}, dark, 0)
				p.Fill(mgo.Rect{X: r.X, Y: y2, W: r.W, H: r.Y + r.H - y2}, dark, 0)
				p.Fill(mgo.Rect{X: r.X, Y: y1, W: x1 - r.X, H: y2 - y1}, dark, 0)
				p.Fill(mgo.Rect{X: x2, Y: y1, W: r.X + r.W - x2, H: y2 - y1}, dark, 0)
				accent := s.RGB(0, 174, 255)
				p.Border(mgo.Rect{X: x1, Y: y1, W: x2 - x1, H: y2 - y1}, accent, 2, 0)
				// 尺寸提示
				label := fmt.Sprintf("%d x %d", int(math.Round((ed.sel[2] - ed.sel[0]))), int(math.Round(ed.sel[3]-ed.sel[1])))
				if ed.sel[2] < ed.sel[0] {
					label = fmt.Sprintf("%d x %d", int(math.Round(ed.sel[0]-ed.sel[2])), int(math.Round(ed.sel[1]-ed.sel[3])))
				}
				_ = label
			}
			draw := func(an shotx.Annotation) {
				col := shotxColor(an.Color)
				x1, y1 := pos(an.X1, an.Y1)
				x2, y2 := pos(an.X2, an.Y2)
				w := float32(math.Max(1, an.Width*float64(sx)))
				switch an.Tool {
				case "rect":
					p.Border(mgo.Rect{X: minf(x1, x2), Y: minf(y1, y2), W: absf(x2 - x1), H: absf(y2 - y1)}, col, w, 0)
				case "ellipse":
					cx, cy := (x1+x2)/2, (y1+y2)/2
					rx, ry := absf(x2-x1)/2, absf(y2-y1)/2
					prevX, prevY := cx+rx, cy
					steps := 48
					for i := 1; i <= steps; i++ {
						a := 2 * math.Pi * float64(i) / float64(steps)
						nx, ny := cx+rx*float32(math.Cos(a)), cy+ry*float32(math.Sin(a))
						strokeSeg(p, prevX, prevY, nx, ny, w, col)
						prevX, prevY = nx, ny
					}
				case "arrow":
					strokeSeg(p, x1, y1, x2, y2, w, col)
					ang := math.Atan2(float64(y2-y1), float64(x2-x1))
					ln := math.Max(12, float64(w)*4)
					for _, d := range []float64{math.Pi / 6, -math.Pi / 6} {
						strokeSeg(p, x2, y2, x2-float32(ln*math.Cos(ang+d)), y2-float32(ln*math.Sin(ang+d)), w, col)
					}
				case "pen":
					for i := 1; i < len(an.Points); i++ {
						ax, ay := pos(an.Points[i-1][0], an.Points[i-1][1])
						bx, by := pos(an.Points[i][0], an.Points[i][1])
						strokeSeg(p, ax, ay, bx, by, w, col)
					}
				case "mosaic":
					p.Border(mgo.Rect{X: minf(x1, x2), Y: minf(y1, y2), W: absf(x2 - x1), H: absf(y2 - y1)}, col, 1, 0)
				case "number":
					rr := float32(math.Max(10, an.Width*4))
					p.Fill(mgo.Rect{X: x1 - rr, Y: y1 - rr, W: rr * 2, H: rr * 2}, col, rr)
				case "text":
					p.Fill(mgo.Rect{X: x1, Y: y1, W: float32(len(an.Text)) * 8 * sx, H: 14 * sy}, col, 0)
				}
			}
			for _, an := range ed.anns {
				draw(an)
			}
			if ed.active != nil {
				draw(*ed.active)
			}
		})
		canvas.OnPointer(func(ev mgo.PointerEvent) {
			x, y := ed.toImg(ev.X, ev.Y)
			switch ev.Kind {
			case mgo.PointerPress:
				if ev.Button != 0 {
					return
				}
				if !ed.hasSel {
					ed.dragging = 1
					ed.sel = [4]float64{x, y, x, y}
					ed.rev.Set(ed.rev.Get() + 1)
					return
				}
				if ev.Clicks >= 2 {
					ed.confirm(false)
					return
				}
				if ed.tool == "select" {
					return
				}
				if ed.tool == "number" {
					ed.anns = append(ed.anns, shotx.Annotation{Tool: "number", X1: x, Y1: y, Number: len(ed.anns) + 1, Color: ed.color, Width: ed.width})
					ed.redo = nil
					ed.rev.Set(ed.rev.Get() + 1)
					return
				}
				if ed.tool == "text" {
					txt := ed.text.Peek()
					if txt == "" {
						txt = "TEXT"
					}
					ed.anns = append(ed.anns, shotx.Annotation{Tool: "text", X1: x, Y1: y, Text: txt, Color: ed.color, Width: 2})
					ed.redo = nil
					ed.rev.Set(ed.rev.Get() + 1)
					return
				}
				ed.dragging = 2
				ed.active = &shotx.Annotation{Tool: ed.tool, X1: x, Y1: y, X2: x, Y2: y, Color: ed.color, Width: ed.width}
				if ed.tool == "pen" {
					ed.active.Points = [][2]float64{{x, y}}
				}
				ed.rev.Set(ed.rev.Get() + 1)
			case mgo.PointerMove:
				switch ed.dragging {
				case 1:
					ed.sel[2], ed.sel[3] = x, y
					ed.rev.Set(ed.rev.Get() + 1)
				case 2:
					if ed.active != nil {
						ed.active.X2, ed.active.Y2 = x, y
						if ed.active.Tool == "pen" {
							ed.active.Points = append(ed.active.Points, [2]float64{x, y})
						}
						ed.rev.Set(ed.rev.Get() + 1)
					}
				}
			case mgo.PointerRelease:
				switch ed.dragging {
				case 1:
					ed.dragging = 0
					ed.sel[2], ed.sel[3] = x, y
					x1, x2 := minf64(ed.sel[0], ed.sel[2]), maxf64(ed.sel[0], ed.sel[2])
					y1, y2 := minf64(ed.sel[1], ed.sel[3]), maxf64(ed.sel[1], ed.sel[3])
					ed.sel = [4]float64{x1, y1, x2, y2}
					if x2-x1 < 4 || y2-y1 < 4 {
						ed.hasSel = false
					} else {
						ed.hasSel = true
					}
					ed.rev.Set(ed.rev.Get() + 1)
				case 2:
					ed.dragging = 0
					if ed.active != nil {
						x1, x2 := minf64(ed.active.X1, ed.active.X2), maxf64(ed.active.X1, ed.active.X2)
						y1, y2 := minf64(ed.active.Y1, ed.active.Y2), maxf64(ed.active.Y1, ed.active.Y2)
						keep := true
						switch ed.active.Tool {
						case "pen":
							keep = len(ed.active.Points) > 1
						case "number":
							keep = true
						default:
							keep = (x2-x1) >= 2 || (y2-y1) >= 2
						}
						if keep {
							ed.anns = append(ed.anns, *ed.active)
							ed.redo = nil
						}
						ed.active = nil
						ed.rev.Set(ed.rev.Get() + 1)
					}
				}
			}
		})
		mgo.Effect(func() {
			ed.rev.Get()
			canvas.Repaint()
		})
	})
}

func shotxColor(hex string) s.Color {
	c := shotx.ParseColor(hex)
	return s.RGB(c.R, c.G, c.B)
}

func strokeSeg(p *mgo.Painter, x1, y1, x2, y2, w float32, c s.Color) {
	dx, dy := x2-x1, y2-y1
	steps := int(math.Max(math.Abs(float64(dx)), math.Abs(float64(dy))))
	if steps < 1 {
		steps = 1
	}
	for i := 0; i <= steps; i++ {
		t := float32(i) / float32(steps)
		p.Fill(mgo.Rect{X: x1 + dx*t - w/2, Y: y1 + dy*t - w/2, W: w, H: w}, c, 0)
	}
}

func (ed *shotEditor) undo() {
	if len(ed.anns) == 0 {
		return
	}
	ed.redo = append(ed.redo, ed.anns[len(ed.anns)-1])
	ed.anns = ed.anns[:len(ed.anns)-1]
	ed.redraw()
}

func (ed *shotEditor) redoLast() {
	if len(ed.redo) == 0 {
		return
	}
	ed.anns = append(ed.anns, ed.redo[len(ed.redo)-1])
	ed.redo = ed.redo[:len(ed.redo)-1]
	ed.redraw()
}

func (ed *shotEditor) confirm(save bool) {
	if !ed.hasSel {
		ed.status.Set(ed.app.t("shot.hint"))
		return
	}
	crop := shotx.Rect(
		image.Pt(int(math.Round(ed.sel[0])), int(math.Round(ed.sel[1]))),
		image.Pt(int(math.Round(ed.sel[2])), int(math.Round(ed.sel[3]))),
	)
	out := shotx.Compose(ed.img, crop, ed.anns)
	var buf bytes.Buffer
	if err := png.Encode(&buf, out); err != nil {
		ed.status.Set(ed.app.t("shot.capture_failed", err))
		return
	}
	data := buf.Bytes()
	if save {
		if _, err := platform.SaveFile(ed.app.t("common.save_result"), "screenshot.png", data); err != nil {
			ed.status.Set(ed.app.t("shot.capture_failed", err))
			return
		}
		ed.app.shotMsg.Set(ed.app.t("shot.saved"))
	} else {
		if err := platform.WriteClipboardImage(data); err != nil {
			ed.status.Set(ed.app.t("shot.capture_failed", err))
			return
		}
		ed.app.shotMsg.Set(ed.app.t("shot.copied"))
	}
	ed.close()
}

var _ = i18n.T

func minf(a, b float32) float32 {
	if a < b {
		return a
	}
	return b
}

func maxf(a, b float32) float32 {
	if a > b {
		return a
	}
	return b
}

func absf(a float32) float32 {
	if a < 0 {
		return -a
	}
	return a
}

func minf64(a, b float64) float64 {
	if a < b {
		return a
	}
	return b
}

func maxf64(a, b float64) float64 {
	if a > b {
		return a
	}
	return b
}
