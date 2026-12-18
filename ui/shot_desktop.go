//go:build !js

package ui

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/png"
	"math"
	"path/filepath"
	"strings"

	mygo "github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	mgo "github.com/egoist/mygo/ui"
	"github.com/lishuangquan1987/mygo-antdesign/v2/ant"

	"github.com/lishuangquan1987/tol/internal/platform"
	"github.com/lishuangquan1987/tol/internal/tools/shotx"
)

var shotColors = []string{"#ff3b30", "#ffcc00", "#2f80ed", "#34c759", "#ffffff", "#000000"}

// shotDisplay 是覆盖层所在显示器的屏幕几何（DIP）。
type shotDisplay struct {
	X, Y          int
	Width, Height int
	Scale         float64
}

type shotEditor struct {
	app      *App
	win      *mygo.Window
	img      image.Image
	bm       *mgo.Bitmap
	imgW     int
	imgH     int
	dispW    int
	dispH    int
	scaleX   float64 // 物理像素 / DIP（水平方向，由抓取图像实际尺寸反推）
	scaleY   float64 // 物理像素 / DIP（垂直方向）
	sel      [4]float64
	hasSel   bool
	hoverX   float64
	hoverY   float64
	tool     string
	color    string
	width    float64
	anns     []shotx.Annotation
	redo     []shotx.Annotation
	active   *shotx.Annotation
	dragging int // 0 无 / 1 框选 / 2 标注 / 3 移动选区
	moveFrom [4]float64
	dragX    float64
	dragY    float64
	rev      *mgo.Signal[int]
	status   *mgo.Signal[string]
	text     *mgo.Signal[string]
}

func (a *App) startShot() {
	a.shotErr.Set("")
	a.shotMsg.Set("")
	if a.shotOpen {
		return
	}
	a.shotOpen = true
	// 抓取光标所在显示器；Bounds 为 DIP 屏幕坐标，可含负坐标（多屏虚拟桌面）。
	cursor := mygo.Screen.CursorScreenPoint()
	disp := mygo.Screen.DisplayNearestPoint(cursor)
	sd := shotDisplay{Scale: disp.ScaleFactor}
	if disp.Bounds.Width > 0 && disp.Bounds.Height > 0 {
		sd.X, sd.Y = disp.Bounds.X, disp.Bounds.Y
		sd.Width, sd.Height = disp.Bounds.Width, disp.Bounds.Height
	}
	target := platform.DisplayTarget{
		Label:  disp.Label,
		X:      sd.X,
		Y:      sd.Y,
		Width:  sd.Width,
		Height: sd.Height,
		Scale:  sd.Scale,
	}
	go func() {
		data, err := platform.CaptureScreenAt(target)
		if err != nil {
			mygo.RunOnMain(func() {
				a.shotOpen = false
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
			mygo.RunOnMain(func() {
				a.shotOpen = false
				a.shotErr.Set(a.t("shot.capture_failed", err))
			})
			return
		}
		mygo.RunOnMain(func() { a.openShotWindow(img, sd) })
	}()
}

func (a *App) openShotWindow(img image.Image, sd shotDisplay) {
	imgW, imgH := img.Bounds().Dx(), img.Bounds().Dy()
	if sd.Width <= 0 || sd.Height <= 0 {
		sd.X, sd.Y = 0, 0
		sd.Width, sd.Height = imgW, imgH
	}
	if sd.Scale <= 0 {
		sd.Scale = 1
	}
	// 由实际抓取图像的像素尺寸反推缩放系数，非整数缩放（125% / 150%）也能 1:1 对齐。
	scaleX := float64(imgW) / float64(sd.Width)
	scaleY := float64(imgH) / float64(sd.Height)
	if scaleX <= 0 {
		scaleX = 1
	}
	if scaleY <= 0 {
		scaleY = 1
	}
	ed := &shotEditor{
		app:    a,
		img:    img,
		imgW:   imgW,
		imgH:   imgH,
		dispW:  sd.Width,
		dispH:  sd.Height,
		scaleX: scaleX,
		scaleY: scaleY,
		hoverX: -1,
		hoverY: -1,
		tool:   "rect",
		color:  shotColors[0],
		width:  3,
		rev:    mgo.NewSignal(0),
		status: mgo.NewSignal(""),
		text:   mgo.NewSignal("TOL"),
	}
	ed.bm = mgo.NewBitmap(img)
	pos := mygo.Point{X: sd.X, Y: sd.Y}
	win := mygo.NewWindow(mygo.WindowOptions{
		Title:         "TOL Screenshot",
		Width:         sd.Width,
		Height:        sd.Height,
		Position:      &pos,
		Frameless:     true,
		AlwaysOnTop:   true,
		DisableResize: true,
		DisableMove:   true,
		DisableShadow: true,
		Content:       mgo.View(ed.view),
	})
	ed.win = win
	a.shotOpen = true
	win.Focus()
}

func (ed *shotEditor) redraw() {
	if ed.rev != nil {
		ed.rev.Set(ed.rev.Get() + 1)
	}
}

func (ed *shotEditor) close() {
	if ed.win != nil {
		w := ed.win
		ed.win = nil
		w.Close()
	}
	ed.app.shotOpen = false
}

// toImg 把画布内指针坐标（DIP）换算成源图像像素坐标，并限制在图像范围内。
func (ed *shotEditor) toImg(x, y float32) (float64, float64) {
	ix := float64(x) * ed.scaleX
	iy := float64(y) * ed.scaleY
	ix = clamp64(ix, 0, float64(ed.imgW))
	iy = clamp64(iy, 0, float64(ed.imgH))
	return ix, iy
}

func (ed *shotEditor) selRect() (float64, float64, float64, float64) {
	x1, x2 := minf64(ed.sel[0], ed.sel[2]), maxf64(ed.sel[0], ed.sel[2])
	y1, y2 := minf64(ed.sel[1], ed.sel[3]), maxf64(ed.sel[1], ed.sel[3])
	return x1, y1, x2, y2
}

func (ed *shotEditor) beginSelect(x, y float64) {
	ed.hasSel = false
	ed.dragging = 1
	ed.sel = [4]float64{x, y, x, y}
	ed.redraw()
}

// snapSel 把选区对齐到整数物理像素并规范顺序；过小的选区视为无效。
func (ed *shotEditor) snapSel() {
	x1, y1, x2, y2 := ed.selRect()
	x1 = clamp64(math.Round(x1), 0, float64(ed.imgW))
	x2 = clamp64(math.Round(x2), 0, float64(ed.imgW))
	y1 = clamp64(math.Round(y1), 0, float64(ed.imgH))
	y2 = clamp64(math.Round(y2), 0, float64(ed.imgH))
	if x2 < x1 {
		x1, x2 = x2, x1
	}
	if y2 < y1 {
		y1, y2 = y2, y1
	}
	ed.sel = [4]float64{x1, y1, x2, y2}
	ed.hasSel = (x2-x1) >= 4 && (y2-y1) >= 4
}

// squareEnd 让 (x,y) 相对于 (ax,ay) 构成正方形（Shift 等比）；自动限制在图像范围内保持正方形。
func (ed *shotEditor) squareEnd(ax, ay, x, y float64) (float64, float64) {
	dx, dy := x-ax, y-ay
	d := math.Max(math.Abs(dx), math.Abs(dy))
	sx, sy := 1.0, 1.0
	if dx < 0 || (dx == 0 && dy < 0) {
		sx = -1
	}
	if dy < 0 || (dy == 0 && dx < 0) {
		sy = -1
	}
	maxDx := float64(ed.imgW) - ax
	if sx < 0 {
		maxDx = ax
	}
	maxDy := float64(ed.imgH) - ay
	if sy < 0 {
		maxDy = ay
	}
	d = math.Min(d, math.Min(maxDx, maxDy))
	return ax + d*sx, ay + d*sy
}

// snapAngle45 把箭头方向吸附到 45° 的整数倍。
func snapAngle45(ax, ay, x, y float64) (float64, float64) {
	dx, dy := x-ax, y-ay
	d := math.Hypot(dx, dy)
	step := math.Pi / 4
	ang := math.Round(math.Atan2(dy, dx)/step) * step
	return ax + d*math.Cos(ang), ay + d*math.Sin(ang)
}

func nextNumber(anns []shotx.Annotation) int {
	n := 1
	for _, an := range anns {
		if an.Tool == "number" {
			n++
		}
	}
	return n
}

func (ed *shotEditor) nudge(dx, dy float64) {
	if !ed.hasSel || ed.dragging != 0 {
		return
	}
	x1, y1, x2, y2 := ed.selRect()
	w, h := x2-x1, y2-y1
	maxX := math.Max(0, float64(ed.imgW)-w)
	maxY := math.Max(0, float64(ed.imgH)-h)
	nx := clamp64(x1+dx, 0, maxX)
	ny := clamp64(y1+dy, 0, maxY)
	ed.sel = [4]float64{nx, ny, nx + w, ny + h}
	ed.redraw()
}

func (ed *shotEditor) press(x, y float64, clicks int) {
	if clicks >= 2 && ed.hasSel {
		ed.confirm(false)
		return
	}
	if !ed.hasSel {
		ed.beginSelect(x, y)
		return
	}
	x1, y1, x2, y2 := ed.selRect()
	inside := x >= x1 && x <= x2 && y >= y1 && y <= y2
	if !inside {
		ed.beginSelect(x, y)
		return
	}
	switch ed.tool {
	case "select":
		ed.dragging = 3
		ed.moveFrom = [4]float64{x1, y1, x2, y2}
		ed.dragX, ed.dragY = x, y
	case "number":
		ed.anns = append(ed.anns, shotx.Annotation{
			Tool: "number", X1: x, Y1: y, Number: nextNumber(ed.anns),
			Color: ed.color, Width: ed.width,
		})
		ed.redo = nil
		ed.redraw()
	case "text":
		txt := strings.TrimSpace(ed.text.Peek())
		if txt == "" {
			txt = "TEXT"
		}
		ed.anns = append(ed.anns, shotx.Annotation{
			Tool: "text", X1: x, Y1: y, Text: txt, Color: ed.color, Width: ed.width,
		})
		ed.redo = nil
		ed.redraw()
	default:
		ed.dragging = 2
		ed.active = &shotx.Annotation{
			Tool: ed.tool, X1: x, Y1: y, X2: x, Y2: y,
			Color: ed.color, Width: ed.width,
		}
		if ed.tool == "pen" {
			ed.active.Points = [][2]float64{{x, y}}
		}
		ed.redraw()
	}
}

func (ed *shotEditor) move(x, y float64, shift bool) {
	ed.hoverX, ed.hoverY = x, y
	switch ed.dragging {
	case 0:
		ed.redraw()
	case 1:
		ax, ay := ed.sel[0], ed.sel[1]
		if shift {
			x, y = ed.squareEnd(ax, ay, x, y)
		}
		ed.sel[2], ed.sel[3] = x, y
		ed.redraw()
	case 2:
		if ed.active == nil {
			return
		}
		if shift {
			switch ed.active.Tool {
			case "rect", "ellipse":
				x, y = ed.squareEnd(ed.active.X1, ed.active.Y1, x, y)
			case "arrow":
				x, y = snapAngle45(ed.active.X1, ed.active.Y1, x, y)
				x = clamp64(x, 0, float64(ed.imgW))
				y = clamp64(y, 0, float64(ed.imgH))
			}
		}
		ed.active.X2, ed.active.Y2 = x, y
		if ed.active.Tool == "pen" {
			ed.active.Points = append(ed.active.Points, [2]float64{x, y})
		}
		ed.redraw()
	case 3:
		dx, dy := x-ed.dragX, y-ed.dragY
		x1, y1, x2, y2 := ed.moveFrom[0], ed.moveFrom[1], ed.moveFrom[2], ed.moveFrom[3]
		w, h := x2-x1, y2-y1
		nx := clamp64(x1+dx, 0, math.Max(0, float64(ed.imgW)-w))
		ny := clamp64(y1+dy, 0, math.Max(0, float64(ed.imgH)-h))
		ed.sel = [4]float64{nx, ny, nx + w, ny + h}
		ed.redraw()
	}
}

func (ed *shotEditor) release(x, y float64, shift bool) {
	switch ed.dragging {
	case 1:
		if shift {
			ax, ay := ed.sel[0], ed.sel[1]
			x, y = ed.squareEnd(ax, ay, x, y)
		}
		ed.sel[2], ed.sel[3] = x, y
		ed.dragging = 0
		ed.snapSel()
		ed.redraw()
	case 2:
		ed.dragging = 0
		if ed.active == nil {
			return
		}
		if shift {
			switch ed.active.Tool {
			case "rect", "ellipse":
				x, y = ed.squareEnd(ed.active.X1, ed.active.Y1, x, y)
			case "arrow":
				x, y = snapAngle45(ed.active.X1, ed.active.Y1, x, y)
				x = clamp64(x, 0, float64(ed.imgW))
				y = clamp64(y, 0, float64(ed.imgH))
			}
		}
		ed.active.X2, ed.active.Y2 = x, y
		if ed.active.Tool == "pen" {
			ed.active.Points = append(ed.active.Points, [2]float64{x, y})
		}
		if ed.active.Tool == "pen" {
			if len(ed.active.Points) < 2 {
				ed.active = nil
				ed.redraw()
				return
			}
		} else {
			x1, x2 := minf64(ed.active.X1, ed.active.X2), maxf64(ed.active.X1, ed.active.X2)
			y1, y2 := minf64(ed.active.Y1, ed.active.Y2), maxf64(ed.active.Y1, ed.active.Y2)
			if (x2-x1) < 2 && (y2-y1) < 2 {
				ed.active = nil
				ed.redraw()
				return
			}
		}
		ed.anns = append(ed.anns, *ed.active)
		ed.redo = nil
		ed.active = nil
		ed.redraw()
	case 3:
		ed.dragging = 0
		ed.snapSel()
		ed.redraw()
	}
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
	for _, n := range []struct {
		key    mgo.Key
		dx, dy float64
	}{
		{mgo.KeyLeft, -1, 0},
		{mgo.KeyRight, 1, 0},
		{mgo.KeyUp, 0, -1},
		{mgo.KeyDown, 0, 1},
	} {
		n := n
		mgo.Shortcut(0, n.key, func() { ed.nudge(n.dx, n.dy) })
		mgo.Shortcut(mgo.Shift, n.key, func() { ed.nudge(n.dx*10, n.dy*10) })
	}

	root := mgo.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(s.RGB(18, 18, 18)))
	root.Children(func() {
		// 画布铺满整个覆盖层（图像按 1:1 物理像素显示），工具栏浮在上方。
		canvas := mgo.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(s.RGB(0, 0, 0)))
		canvas.Draw(func(p *mgo.Painter, r mgo.Rect) {
			_ = ed.rev.Peek()
			p.Image(ed.bm, r, mgo.FillBox)
			scale := float32(ed.scaleX)
			if scale <= 0 {
				scale = 1
			}
			pos := func(x, y float64) (float32, float32) {
				return r.X + float32(x)/scale, r.Y + float32(y)/float32(ed.scaleY)
			}
			dark := s.RGBA(0, 0, 0, 0.5)
			if !ed.hasSel {
				p.Fill(r, dark, 0)
			} else {
				x1, y1, x2, y2 := ed.selRect()
				dx1, dy1 := pos(x1, y1)
				dx2, dy2 := pos(x2, y2)
				p.Fill(mgo.Rect{X: r.X, Y: r.Y, W: r.W, H: dy1 - r.Y}, dark, 0)
				p.Fill(mgo.Rect{X: r.X, Y: dy2, W: r.W, H: r.Y + r.H - dy2}, dark, 0)
				p.Fill(mgo.Rect{X: r.X, Y: dy1, W: dx1 - r.X, H: dy2 - dy1}, dark, 0)
				p.Fill(mgo.Rect{X: dx2, Y: dy1, W: r.X + r.W - dx2, H: dy2 - dy1}, dark, 0)
				accent := s.RGB(0, 174, 255)
				p.Border(mgo.Rect{X: dx1, Y: dy1, W: dx2 - dx1, H: dy2 - dy1}, accent, 2, 0)
				// 尺寸提示（物理像素）
				label := fmt.Sprintf("%d × %d", int(math.Round(x2-x1)), int(math.Round(y2-y1)))
				layout := p.ShapeText(label, s.FontSize(13), 0)
				lx := dx1
				ly := dy1 - layout.Height - 10
				if ly < r.Y+4 {
					ly = dy1 + 8
				}
				lx = clampf(lx, r.X+4, r.X+r.W-layout.Width-16)
				p.Fill(mgo.Rect{X: lx - 6, Y: ly - 4, W: layout.Width + 12, H: layout.Height + 8}, s.RGBA(0, 0, 0, 0.78), 4)
				p.Text(layout, lx, ly, s.RGB(255, 255, 255))
			}
			// 十字辅助线：未框选或正在框选时跟随指针
			if (!ed.hasSel || ed.dragging == 1) && ed.hoverX >= 0 {
				hx, hy := pos(ed.hoverX, ed.hoverY)
				guide := s.RGBA(255, 255, 255, 0.55)
				p.Fill(mgo.Rect{X: hx, Y: r.Y, W: 1, H: r.H}, guide, 0)
				p.Fill(mgo.Rect{X: r.X, Y: hy, W: r.W, H: 1}, guide, 0)
			}
			draw := func(an shotx.Annotation) {
				col := shotxColor(an.Color)
				x1, y1 := pos(an.X1, an.Y1)
				x2, y2 := pos(an.X2, an.Y2)
				w := float32(math.Max(1, an.Width*float64(scale)))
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
					ed.drawMosaicCanvas(p, r, an, pos)
				case "number":
					rImg := math.Max(10, an.Width*4)
					radDIP := float32(rImg / ed.scaleX)
					p.Fill(mgo.Rect{X: x1 - radDIP, Y: y1 - radDIP, W: radDIP * 2, H: radDIP * 2}, col, radDIP)
					num := fmt.Sprintf("%d", an.Number)
					sizeDIP := float32(math.Max(10, rImg*1.15) / ed.scaleX)
					layout := p.ShapeText(num, s.FontSize(sizeDIP), 0)
					p.Text(layout, x1-layout.Width/2, y1-layout.Height/2, s.RGB(255, 255, 255))
				case "text":
					sizeDIP := float32(shotx.TextFontSize(an.Width) / ed.scaleX)
					if sizeDIP < 9 {
						sizeDIP = 9
					}
					layout := p.ShapeText(an.Text, s.FontSize(sizeDIP), 0)
					p.Text(layout, x1+1.5, y1+1.5, s.RGBA(0, 0, 0, 0.6))
					p.Text(layout, x1, y1, col)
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
			shift := ev.Mods&mgo.Shift != 0
			switch ev.Kind {
			case mgo.PointerPress:
				if ev.Button != 0 {
					return
				}
				ed.hoverX, ed.hoverY = x, y
				ed.press(x, y, ev.Clicks)
			case mgo.PointerMove:
				ed.move(x, y, shift)
			case mgo.PointerRelease:
				if ev.Button != 0 {
					return
				}
				ed.release(x, y, shift)
			}
		})
		mgo.Effect(func() {
			ed.rev.Get()
			canvas.Repaint()
		})

		// 浮动工具栏（两行，自动换行）
		bar := mgo.Column().Style(
			s.Position(s.Absolute),
			s.Top(t.Space(8)),
			s.Left(t.Space(8)),
			s.Right(t.Space(8)),
			s.Background(s.RGB(28, 28, 30)),
			s.Radius(8),
			s.Padding(t.Space(1), t.Space(2)),
			s.Gap(t.Space(1)),
		)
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
				toolBtn("select", "✥ "+tr("shot.tool.select"))
				toolBtn("rect", "□ "+tr("shot.tool.rect"))
				toolBtn("ellipse", "○ "+tr("shot.tool.ellipse"))
				toolBtn("arrow", "→ "+tr("shot.tool.arrow"))
				toolBtn("pen", "✎ "+tr("shot.tool.pen"))
				toolBtn("mosaic", "▦ "+tr("shot.tool.mosaic"))
				toolBtn("number", "① "+tr("shot.tool.number"))
				toolBtn("text", "A "+tr("shot.tool.text"))
				ant.TextInput(ed.text, ant.AriaLabel(tr("shot.tool.text")), ant.Placeholder(tr("shot.text_placeholder")))
				for _, col := range shotColors {
					col := col
					opts := []ant.ControlOption{ant.OnClick(func() {
						ed.color = col
						ed.redraw()
					})}
					if ed.color == col {
						opts = append(opts, ant.Primary())
					} else {
						opts = append(opts, ant.ButtonText())
					}
					ant.Button("■", opts...)
				}
				widthBtn := func(label string, w float64) {
					opts := []ant.ControlOption{ant.OnClick(func() { ed.width = w; ed.redraw() })}
					if ed.width == w {
						opts = append(opts, ant.Primary())
					} else {
						opts = append(opts, ant.ButtonText())
					}
					ant.Button(label, opts...)
				}
				widthBtn("1", 1)
				widthBtn("3", 3)
				widthBtn("6", 6)
			})
			row2 := mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Align(s.Center), s.Wrap(true))
			row2.Children(func() {
				ant.Button("↶ "+tr("shot.tool.undo"), ant.ButtonText(), ant.OnClick(ed.undo))
				ant.Button("↷ "+tr("shot.tool.redo"), ant.ButtonText(), ant.OnClick(ed.redoLast))
				ant.Button(tr("shot.attach"), ant.ButtonText(), ant.OnClick(ed.attach))
				ant.Button(tr("shot.copy"), ant.ButtonText(), ant.OnClick(func() { ed.confirm(false) }))
				ant.Button(tr("image.save"), ant.ButtonText(), ant.OnClick(func() { ed.confirm(true) }))
				ant.Button("Esc", ant.ButtonText(), ant.OnClick(ed.close))
				mgo.Dynamic(func() {
					if st := ed.status.Get(); st != "" {
						ant.Paragraph(st, ant.TextStrong())
					}
				})
			})
		})
	})
}

func shotxColor(hex string) s.Color {
	c := shotx.ParseColor(hex)
	return s.RGB(c.R, c.G, c.B)
}

// drawMosaicCanvas 在覆盖层上按源图像像素实时绘制马赛克（与导出使用同一块大小）。
func (ed *shotEditor) drawMosaicCanvas(p *mgo.Painter, r mgo.Rect, an shotx.Annotation, pos func(x, y float64) (float32, float32)) {
	x1, y1 := minf64(an.X1, an.X2), minf64(an.Y1, an.Y2)
	x2, y2 := maxf64(an.X1, an.X2), maxf64(an.Y1, an.Y2)
	x1 = clamp64(x1, 0, float64(ed.imgW))
	x2 = clamp64(x2, 0, float64(ed.imgW))
	y1 = clamp64(y1, 0, float64(ed.imgH))
	y2 = clamp64(y2, 0, float64(ed.imgH))
	if x2 <= x1 || y2 <= y1 {
		return
	}
	block := shotx.MosaicBlock(an.Width)
	// 大选区时适当合并块，避免单帧绘制次数过多导致掉帧。
	for {
		cols := int(math.Ceil((x2 - x1) / float64(block)))
		rows := int(math.Ceil((y2 - y1) / float64(block)))
		if cols*rows <= 4000 {
			break
		}
		block *= 2
	}
	for by := y1; by < y2; by += float64(block) {
		ey := math.Min(by+float64(block), y2)
		for bx := x1; bx < x2; bx += float64(block) {
			ex := math.Min(bx+float64(block), x2)
			var sr, sg, sb, n int
			ystep := int(math.Ceil(ey - by))
			if ystep > 4 {
				ystep = int(math.Ceil((ey - by) / 4))
			}
			xstep := int(math.Ceil(ex - bx))
			if xstep > 4 {
				xstep = int(math.Ceil((ex - bx) / 4))
			}
			if xstep < 1 {
				xstep = 1
			}
			if ystep < 1 {
				ystep = 1
			}
			for y := int(by); y < int(ey); y += ystep {
				for x := int(bx); x < int(ex); x += xstep {
					cr, cg, cb, _ := ed.img.At(x, y).RGBA()
					sr += int(cr >> 8)
					sg += int(cg >> 8)
					sb += int(cb >> 8)
					n++
				}
			}
			if n == 0 {
				continue
			}
			col := s.RGB(uint8(sr/n), uint8(sg/n), uint8(sb/n))
			ax, ay := pos(bx, by)
			bx2, by2 := pos(ex, ey)
			p.Fill(mgo.Rect{X: ax, Y: ay, W: bx2 - ax + 0.5, H: by2 - ay + 0.5}, col, 0)
		}
	}
	_ = r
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

func (ed *shotEditor) composePNG() ([]byte, bool) {
	if !ed.hasSel {
		ed.status.Set(ed.app.t("shot.hint"))
		return nil, false
	}
	x1, y1, x2, y2 := ed.selRect()
	crop := shotx.Rect(
		image.Pt(int(math.Round(x1)), int(math.Round(y1))),
		image.Pt(int(math.Round(x2)), int(math.Round(y2))),
	)
	out := shotx.Compose(ed.img, crop, ed.anns)
	var buf bytes.Buffer
	if err := png.Encode(&buf, out); err != nil {
		ed.status.Set(ed.app.t("shot.capture_failed", err))
		return nil, false
	}
	return buf.Bytes(), true
}

func (ed *shotEditor) confirm(save bool) {
	data, ok := ed.composePNG()
	if !ok {
		return
	}
	if save {
		defaultPath := "screenshot.png"
		if dir, ok := platform.StoreGet("shot.saveDir"); ok && dir != "" {
			defaultPath = filepath.Join(dir, defaultPath)
		}
		saved, err := platform.SaveFile(ed.app.t("common.save_result"), defaultPath, data)
		if err != nil {
			ed.status.Set(ed.app.t("shot.capture_failed", err))
			return
		}
		if saved == "" {
			return // 用户取消保存，保持覆盖层
		}
		if dir := filepath.Dir(saved); dir != "" && dir != "." {
			_ = platform.StoreSet("shot.saveDir", dir)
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

// attach 把合成后的截图贴到 TOL 主窗口的图片工具中预览。
func (ed *shotEditor) attach() {
	data, ok := ed.composePNG()
	if !ok {
		return
	}
	ed.close()
	ed.app.setImageBytes(data, "screenshot.png")
	ed.app.navigate("image")
	if ed.app.mainWin != nil {
		ed.app.mainWin.Show()
		ed.app.mainWin.Restore()
		ed.app.mainWin.Focus()
	}
	ed.app.shotMsg.Set(ed.app.t("shot.pinned"))
}

func clamp64(v, lo, hi float64) float64 {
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

func clampf(v, lo, hi float32) float32 {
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
