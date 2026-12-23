//go:build !js

package ui

import (
	"image"
	"image/color"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"testing"
	"time"

	mygo "github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	mgo "github.com/egoist/mygo/ui"

	"github.com/lishuangquan1987/tol/internal/platform"
	"github.com/lishuangquan1987/tol/internal/tools/shotx"
)

func newTestShotEditor(w, h, dispW, dispH int) *shotEditor {
	return &shotEditor{
		app:         &App{},
		img:         image.NewRGBA(image.Rect(0, 0, w, h)),
		imgW:        w,
		imgH:        h,
		dispW:       dispW,
		dispH:       dispH,
		scaleX:      float64(w) / float64(dispW),
		scaleY:      float64(h) / float64(dispH),
		tool:        "rect",
		color:       "#ff3b30",
		width:       3,
		rev:         mgo.NewSignal(0),
		optRev:      mgo.NewSignal(0),
		selRev:      mgo.NewSignal(0),
		status:      mgo.NewSignal(""),
		text:        mgo.NewSignal("TOL"),
		textEditing: mgo.NewSignal(false),
		editRev:     mgo.NewSignal(0),
		cursorSig:   mgo.NewSignal(s.CursorCrosshair),
		hoverSig:    mgo.NewSignal([2]float64{-1, -1}),
		hoverX:      -1,
		hoverY:      -1,
		target: platform.DisplayTarget{
			X: 0, Y: 0, Width: dispW, Height: dispH,
			Scale: float64(w) / float64(dispW),
		},
	}
}

func TestShotScaleMapping(t *testing.T) {
	// 125% / 150% 非整数缩放下指针 -> 物理像素 1:1 对齐
	ed := newTestShotEditor(2400, 1500, 1920, 1000)
	x, y := ed.toImg(640, 400)
	if x != 800 || y != 600 {
		t.Fatalf("toImg = (%v,%v), want (800,600)", x, y)
	}
	x, y = ed.toImg(5000, -10)
	if x != 2400 || y != 0 {
		t.Fatalf("clamp = (%v,%v), want (2400,0)", x, y)
	}
}

func TestShotSelectionInteractions(t *testing.T) {
	ed := newTestShotEditor(200, 160, 200, 160)
	// 框选 + 整数像素对齐
	ed.press(10.4, 12.6, 1)
	ed.move(60.2, 50.1, false)
	ed.release(60.2, 50.1, false)
	if !ed.hasSel {
		t.Fatal("selection should be active")
	}
	x1, y1, x2, y2 := ed.selRect()
	if x1 != 10 || y1 != 13 || x2 != 60 || y2 != 50 {
		t.Fatalf("snapped sel = %v,%v,%v,%v", x1, y1, x2, y2)
	}
	// 方向键微调
	ed.nudge(1, 0)
	ed.nudge(0, 1)
	x1, y1, x2, y2 = ed.selRect()
	if x1 != 11 || y1 != 14 || x2 != 61 || y2 != 51 {
		t.Fatalf("nudged sel = %v,%v,%v,%v", x1, y1, x2, y2)
	}
	// 边界限制
	for i := 0; i < 500; i++ {
		ed.nudge(10, 10)
	}
	x1, y1, x2, y2 = ed.selRect()
	if x2 != 200 || y2 != 160 || x2-x1 != 50 || y2-y1 != 37 {
		t.Fatalf("clamped sel = %v,%v,%v,%v", x1, y1, x2, y2)
	}
	// 切到移动工具，在选区内拖动整体平移
	ed.tool = "select"
	ed.press(x1+15, y1+15, 1) // 远离边缘命中带（8px）
	if ed.dragging != 3 {
		t.Fatalf("dragging = %d, want 3", ed.dragging)
	}
	ed.move(x1+15-30, y1+15-20, false)
	ed.release(x1+15-30, y1+15-20, false)
	nx1, ny1, nx2, ny2 := ed.selRect()
	if nx2-nx1 != 50 || ny2-ny1 != 37 || nx1 != 120 || ny1 != 103 {
		t.Fatalf("moved sel = %v,%v,%v,%v", nx1, ny1, nx2, ny2)
	}
	// 移出选区外点击开始重新框选
	ed.press(0, 0, 1)
	if ed.hasSel || ed.dragging != 1 {
		t.Fatal("press outside should start new selection")
	}
	ed.release(0, 0, false)
	if ed.hasSel {
		t.Fatal("tiny selection should be discarded")
	}
}

func TestShotShiftSquareAndAnnotations(t *testing.T) {
	ed := newTestShotEditor(300, 200, 300, 200)
	// Shift 等比：框选成正方形
	ed.press(20, 20, 1)
	ed.move(100, 40, true)
	ed.release(100, 40, true)
	x1, y1, x2, y2 := ed.selRect()
	if x2-x1 != y2-y1 || x1 != 20 || y1 != 20 {
		t.Fatalf("shift square = %v,%v,%v,%v", x1, y1, x2, y2)
	}
	// 选区内画箭头，Shift 吸附 45°
	ed.tool = "arrow"
	ed.press(60, 60, 1)
	ed.move(140, 70, false)
	ed.release(140, 70, false)
	if len(ed.anns) != 1 || ed.anns[0].Tool != "arrow" {
		t.Fatalf("anns = %+v", ed.anns)
	}
	// 序号递增
	ed.tool = "number"
	ed.press(80, 80, 1)
	ed.press(90, 90, 1)
	if len(ed.anns) != 3 || ed.anns[1].Number != 1 || ed.anns[2].Number != 2 {
		t.Fatalf("numbers = %+v", ed.anns[1:])
	}
	// 中文文字标注：画布点击弹出就地输入框，确认后落到点击处（微信式）
	ed.tool = "text"
	ed.press(85, 85, 1)
	if !ed.textEditing.Get() {
		t.Fatal("text tool press should open the inline editor")
	}
	ed.text.Set("你好 TOL")
	ed.commitText()
	if ed.textEditing.Get() {
		t.Fatal("commitText should close the inline editor")
	}
	last := ed.anns[len(ed.anns)-1]
	if last.Text != "你好 TOL" || last.X1 != 85 || last.Y1 != 85 {
		t.Fatalf("text annotation = %+v", last)
	}
	// 空文本确认只关闭输入框，不产生标注
	n := len(ed.anns)
	ed.press(90, 90, 1)
	ed.commitText()
	if len(ed.anns) != n {
		t.Fatal("empty text commit should not add an annotation")
	}
	// Esc 取消就地输入（不退出截图）
	ed.press(95, 95, 1)
	ed.cancelText()
	if ed.textEditing.Get() {
		t.Fatal("cancelText should close the inline editor")
	}
	// 撤销 / 重做
	n = len(ed.anns)
	ed.undo()
	if len(ed.anns) != n-1 {
		t.Fatal("undo failed")
	}
	ed.redoLast()
	if len(ed.anns) != n {
		t.Fatal("redo failed")
	}
}

func TestShotResizeSelection(t *testing.T) {
	ed := newTestShotEditor(300, 200, 300, 200)
	ed.press(50, 50, 1)
	ed.move(150, 120, false)
	ed.release(150, 120, false)
	if !ed.hasSel {
		t.Fatal("selection should be active")
	}
	// 拖动右下角放大
	ed.press(150, 120, 1)
	if ed.dragging != 4 || ed.resizeMode != "se" {
		t.Fatalf("dragging=%d mode=%q, want resize se", ed.dragging, ed.resizeMode)
	}
	ed.move(200, 160, false)
	ed.release(200, 160, false)
	x1, y1, x2, y2 := ed.selRect()
	if x1 != 50 || y1 != 50 || x2 != 200 || y2 != 160 {
		t.Fatalf("resized sel = %v,%v,%v,%v", x1, y1, x2, y2)
	}
	// 拖动左边缘缩小
	ed.press(50, 100, 1)
	if ed.dragging != 4 || ed.resizeMode != "w" {
		t.Fatalf("dragging=%d mode=%q, want resize w", ed.dragging, ed.resizeMode)
	}
	ed.move(80, 100, false)
	ed.release(80, 100, false)
	x1, y1, x2, y2 = ed.selRect()
	if x1 != 80 || x2 != 200 || y1 != 50 || y2 != 160 {
		t.Fatalf("edge resized sel = %v,%v,%v,%v", x1, y1, x2, y2)
	}
	// 缩得过小恢复原选区而不是丢失
	ed.press(200, 100, 1)
	ed.move(80, 100, false)
	ed.release(80, 100, false)
	if !ed.hasSel {
		t.Fatal("selection should not disappear after collapsing")
	}
	x1, _, x2, _ = ed.selRect()
	if x2-x1 < 4 {
		t.Fatalf("collapsed selection kept: %v..%v", x1, x2)
	}
}

func TestShotBarLayout(t *testing.T) {
	// 选区水平居中且在上部：工具栏贴在选区下方，水平居中于选区
	x, y := shotBarLayout(300, 100, 700, 200, 1, 1, 1000, 800, 560, 84, 8)
	if x != 220 || y != 208 {
		t.Fatalf("below bar = (%v,%v), want (220,208)", x, y)
	}
	// 选区靠左：工具栏夹在屏幕左边距内
	x, y = shotBarLayout(10, 100, 110, 200, 1, 1, 1000, 800, 560, 84, 8)
	if x != 8 || y != 208 {
		t.Fatalf("left clamped bar = (%v,%v), want (8,208)", x, y)
	}
	// 选区靠近底部：放到选区上方
	_, y = shotBarLayout(100, 700, 300, 780, 1, 1, 1000, 800, 560, 84, 8)
	if y != 608 {
		t.Fatalf("above bar y = %v, want 608", y)
	}
	// 选区铺满屏幕：上下都放不下，贴到屏幕底部
	_, y = shotBarLayout(0, 0, 1000, 800, 1, 1, 1000, 800, 560, 84, 8)
	if y != 708 {
		t.Fatalf("docked bar y = %v, want 708", y)
	}
	// 2 倍缩放：按 DIP 换算选区位置
	x, y = shotBarLayout(400, 200, 1000, 400, 2, 2, 1000, 800, 560, 84, 8)
	if y != 208 { // 选区底部 200 DIP + 8
		t.Fatalf("hidpi bar y = %v, want 208 (x=%v)", y, x)
	}
}

// 2026-12-23 实机反馈：全屏截图时工具栏贴到整屏底部会被 Windows 任务栏遮住。
// 截图抓取 / 覆盖层改用显示器工作区：全屏选区 = 工作区整块，工具栏底边停在任务栏上沿之上。
func TestShotDisplayUsesWorkAreaAboveTaskbar(t *testing.T) {
	disp := mygo.Display{
		Label:       `\\.\DISPLAY1`,
		Bounds:      mygo.Rectangle{X: 0, Y: 0, Width: 1920, Height: 1080},
		WorkArea:    mygo.Rectangle{X: 0, Y: 0, Width: 1920, Height: 1032}, // 底部 48 DIP 任务栏
		ScaleFactor: 1.5,
	}
	sd := shotDisplayFor(disp)
	if !sd.WorkArea || sd.X != 0 || sd.Y != 0 || sd.Width != 1920 || sd.Height != 1032 || sd.Scale != 1.5 {
		t.Fatalf("shotDisplayFor = %+v, want work area 1920x1032 above the taskbar", sd)
	}
	scale := sd.Scale
	_, y := shotBarLayout(0, 0, float64(sd.Width)*scale, float64(sd.Height)*scale, scale, scale,
		sd.Width, sd.Height, shotBarWidth, shotBarHeight, 8)
	taskbarTop := float64(disp.WorkArea.Y + disp.WorkArea.Height)
	if y < 0 || y+shotBarHeight > taskbarTop {
		t.Fatalf("fullscreen toolbar at y=%.0f..%.0f overlaps taskbar from %.0f DIP", y, y+shotBarHeight, taskbarTop)
	}
	if y+shotBarHeight > float64(sd.Height) {
		t.Fatalf("fullscreen toolbar bottom %.0f exceeds work area height %d", y+shotBarHeight, sd.Height)
	}
	// 工作区无效（零尺寸）时退回整块显示器，不产生零大小覆盖层。
	noWork := shotDisplayFor(mygo.Display{Bounds: disp.Bounds, ScaleFactor: 1})
	if noWork.WorkArea || noWork.Width != 1920 || noWork.Height != 1080 {
		t.Fatalf("zero work area should fall back to display bounds: %+v", noWork)
	}
}

func TestShotMagnifierAndColor(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 4, 4))
	img.SetRGBA(1, 2, color.RGBA{0x33, 0x66, 0x99, 0xff})
	ed := newTestShotEditor(4, 4, 4, 4)
	ed.img = img
	r, g, b := shotPixel(img, 1, 2)
	if r != 0x33 || g != 0x66 || b != 0x99 {
		t.Fatalf("shotPixel = %02x%02x%02x", r, g, b)
	}
	// 越界取边缘像素
	r, g, b = shotPixel(img, 99, -5)
	if r != 0 || g != 0 || b != 0 {
		t.Fatalf("out of range pixel = %02x%02x%02x, want edge (0,0,0)", r, g, b)
	}
	// 放大镜默认在指针右下方
	x, y := shotMagnifierPos(100, 100, 120, 170, 1000, 800)
	if x != 118 || y != 118 {
		t.Fatalf("magnifier pos = (%v,%v), want (118,118)", x, y)
	}
	// 靠近右下角自动翻到左上
	x, y = shotMagnifierPos(970, 760, 120, 170, 1000, 800)
	if x != 832 || y != 572 {
		t.Fatalf("flipped magnifier pos = (%v,%v), want (832,572)", x, y)
	}
}

func TestShotNumberingAfterUndo(t *testing.T) {
	anns := []shotx.Annotation{
		{Tool: "number", Number: 1},
		{Tool: "number", Number: 3},
	}
	if n := nextNumber(anns); n != 4 {
		t.Fatalf("nextNumber = %d, want 4", n)
	}
}

func TestShotFreshClickCloses(t *testing.T) {
	ed := newTestShotEditor(200, 160, 200, 160)
	ed.app = &App{}
	ed.app.shotOpen = true
	// 没有任何选区时单击（未拖动）直接退出截图
	ed.press(20, 20, 1)
	ed.release(20, 20, false)
	if ed.app.shotOpen {
		t.Fatal("single click without drag on a fresh overlay should close the screenshot")
	}
	if ed.hasSel {
		t.Fatal("no selection should remain")
	}
}

func TestShotPinDisplaySize(t *testing.T) {
	// 2 倍视网膜屏：像素尺寸减半为 DIP
	w, h := pinDisplaySize(400, 300, 2, 1920, 1080)
	if w != 200 || h != 150 {
		t.Fatalf("pin size = %dx%d, want 200x150", w, h)
	}
	// 超大图等比限制在桌面范围内
	w, h = pinDisplaySize(4000, 2000, 1, 1000, 800)
	if w != 1000 || h != 500 {
		t.Fatalf("clamped pin size = %dx%d, want 1000x500", w, h)
	}
}

func TestShotTextEditorReclickCommitsDraft(t *testing.T) {
	ed := newTestShotEditor(300, 200, 300, 200)
	// 先框选一块区域，光标落在选区内才能用文字工具
	ed.press(10, 10, 1)
	ed.move(240, 160, false)
	ed.release(240, 160, false)
	ed.tool = "text"
	ed.press(40, 40, 1)
	if !ed.textEditing.Get() {
		t.Fatal("first click should open inline editor")
	}
	ed.text.Set("第一处")
	rev := ed.editRev.Get()
	// 已打开时在另一处再点：先落字，再在新位置继续输入
	ed.press(120, 90, 1)
	if !ed.textEditing.Get() {
		t.Fatal("second click should keep editor open at new position")
	}
	if ed.editRev.Get() == rev {
		t.Fatal("re-click should bump editRev so the editor moves")
	}
	if len(ed.anns) != 1 || ed.anns[0].Text != "第一处" || ed.anns[0].X1 != 40 || ed.anns[0].Y1 != 40 {
		t.Fatalf("draft should commit at first position, anns = %+v", ed.anns)
	}
	if ed.text.Get() != "" {
		t.Fatalf("draft should clear after auto commit, got %q", ed.text.Get())
	}
	// 新位置落字对齐到整数像素
	ed.text.Set(" 第二处 ")
	ed.commitText()
	last := ed.anns[len(ed.anns)-1]
	if last.Text != "第二处" || last.X1 != 120 || last.Y1 != 90 {
		t.Fatalf("second annotation = %+v", last)
	}
}

func TestShotTextDraftCommittedOnToolSwitch(t *testing.T) {
	ed := newTestShotEditor(300, 200, 300, 200)
	ed.press(10, 10, 1)
	ed.move(240, 160, false)
	ed.release(240, 160, false)
	ed.tool = "text"
	ed.press(40, 40, 1)
	ed.text.Set("草稿")
	ed.setTool("rect")
	if ed.textEditing.Get() {
		t.Fatal("switching tool should close inline editor")
	}
	if len(ed.anns) != 1 || ed.anns[0].Text != "草稿" {
		t.Fatalf("draft should commit on tool switch, anns = %+v", ed.anns)
	}
}

func TestShotTextEditorPositionClamped(t *testing.T) {
	// 屏幕内位置保持不变
	x, y := shotTextEditorPos(100, 80, 1600, 900, 300, 48, 8)
	if x != 100 || y != 80 {
		t.Fatalf("inside pos = (%v,%v), want (100,80)", x, y)
	}
	// 点击右下角时向左 / 上让出输入框范围，避免被屏幕裁掉
	x, y = shotTextEditorPos(1580, 890, 1600, 900, 300, 48, 8)
	if x != 1292 || y != 844 {
		t.Fatalf("clamped pos = (%v,%v), want (1292,844)", x, y)
	}
	// 屏幕比输入框还窄时至少保证左边距
	x, y = shotTextEditorPos(10, 10, 200, 40, 300, 48, 8)
	if x != 8 || y != 8 {
		t.Fatalf("tiny display pos = (%v,%v), want (8,8)", x, y)
	}
}

func TestShotRedoKeepsTextDraft(t *testing.T) {
	ed := newTestShotEditor(300, 200, 300, 200)
	ed.press(10, 10, 1)
	ed.move(240, 160, false)
	ed.release(240, 160, false)
	// 画一个矩形再撤销，准备重做栈
	ed.tool = "rect"
	ed.press(40, 40, 1)
	ed.move(100, 90, false)
	ed.release(100, 90, false)
	if len(ed.anns) != 1 {
		t.Fatalf("rect should be added, anns=%d", len(ed.anns))
	}
	ed.undo()
	if len(ed.anns) != 0 || len(ed.redo) != 1 {
		t.Fatalf("after undo anns=%d redo=%d", len(ed.anns), len(ed.redo))
	}
	// 打开文字输入框并输入草稿
	ed.tool = "text"
	ed.press(140, 70, 1)
	ed.text.Set("进行中")
	// 重做：恢复矩形，但保留正在输入的文字草稿与输入框
	ed.redoLast()
	if len(ed.anns) != 1 || ed.anns[0].Tool != "rect" {
		t.Fatalf("redo should restore rect, anns=%+v", ed.anns)
	}
	if !ed.textEditing.Get() || ed.text.Get() != "进行中" {
		t.Fatalf("redo should keep draft editing, editing=%v text=%q", ed.textEditing.Get(), ed.text.Get())
	}
	if len(ed.redo) != 0 {
		t.Fatalf("redo stack should be consumed, got %d", len(ed.redo))
	}
	// 草稿提交后落在原位置，重做栈清零；矩形仍保留
	ed.commitText()
	if len(ed.anns) != 2 || ed.anns[1].Tool != "text" || ed.anns[1].Text != "进行中" || ed.anns[1].X1 != 140 || ed.anns[1].Y1 != 70 {
		t.Fatalf("after commit anns=%+v", ed.anns)
	}
	if len(ed.redo) != 0 {
		t.Fatalf("commit should clear redo, got %d", len(ed.redo))
	}
}

func TestShotResizeCursor(t *testing.T) {
	if got := resizeCursor("nw"); got != s.CursorResizeNWSE {
		t.Fatalf("resizeCursor(nw) = %v, want NWSE", got)
	}
	if got := resizeCursor("se"); got != s.CursorResizeNWSE {
		t.Fatalf("resizeCursor(se) = %v, want NWSE", got)
	}
	if got := resizeCursor("ne"); got != s.CursorResizeNESW {
		t.Fatalf("resizeCursor(ne) = %v, want NESW", got)
	}
	if got := resizeCursor("sw"); got != s.CursorResizeNESW {
		t.Fatalf("resizeCursor(sw) = %v, want NESW", got)
	}
	if got := resizeCursor("n"); got != s.CursorResizeNS {
		t.Fatalf("resizeCursor(n) = %v, want NS", got)
	}
	if got := resizeCursor("e"); got != s.CursorResizeEW {
		t.Fatalf("resizeCursor(e) = %v, want EW", got)
	}
	// 悬停位置 → 光标形状：角点缩放 / 选区内移动 / 选区外十字
	ed := newTestShotEditor(300, 200, 300, 200)
	ed.press(50, 50, 1)
	ed.move(150, 120, false)
	ed.release(150, 120, false)
	ed.cursorSig = mgo.NewSignal(s.CursorCrosshair)
	ed.tool = "select"        // 微信式：未选标注工具时选区内拖动 = 平移
	ed.updateCursor(150, 120) // 选区右下角点
	if got := ed.cursorSig.Get(); got != s.CursorResizeNWSE {
		t.Fatalf("cursor at se corner = %v, want NWSE", got)
	}
	ed.updateCursor(100, 80) // 选区内部
	if got := ed.cursorSig.Get(); got != s.CursorMove {
		t.Fatalf("cursor inside sel = %v, want Move", got)
	}
	ed.updateCursor(10, 10) // 选区外
	if got := ed.cursorSig.Get(); got != s.CursorCrosshair {
		t.Fatalf("cursor outside sel = %v, want Crosshair", got)
	}
}

func TestShotDragAnnotation(t *testing.T) {
	ed := newTestShotEditor(300, 200, 300, 200)
	ed.press(10, 10, 1)
	ed.move(240, 160, false)
	ed.release(240, 160, false)
	// 框选内画一个矩形标注
	ed.tool = "rect"
	ed.press(60, 60, 1)
	ed.move(120, 100, false)
	ed.release(120, 100, false)
	if len(ed.anns) != 1 {
		t.Fatalf("rect ann missing, anns=%d", len(ed.anns))
	}
	// 平移工具下按住标注拖动：位置整体偏移 (+40, +30)
	ed.tool = "select"
	ed.press(90, 80, 1) // 命中矩形标注内部
	if ed.dragging != 5 {
		t.Fatalf("dragging = %d, want 5 (annotation drag)", ed.dragging)
	}
	ed.move(130, 110, false)
	ed.release(130, 110, false)
	an := ed.anns[0]
	if an.X1 != 100 || an.Y1 != 90 || an.X2 != 160 || an.Y2 != 130 {
		t.Fatalf("dragged ann = %v,%v,%v,%v", an.X1, an.Y1, an.X2, an.Y2)
	}
	// 文字标注同样可拖动
	ed.tool = "text"
	ed.press(200, 150, 1)
	ed.text.Set("文字")
	ed.commitText()
	if len(ed.anns) != 2 {
		t.Fatalf("text ann missing, anns=%d", len(ed.anns))
	}
	ed.tool = "select" // 拖动需在平移工具下
	if idx := ed.annotationAt(210, 160); idx != 1 {
		t.Fatalf("annotationAt(210,160) = %d, want 1", idx)
	}
	ed.press(210, 160, 1) // 命中文字包围盒
	if ed.dragging != 5 {
		t.Fatalf("text drag: dragging = %d, want 5", ed.dragging)
	}
	ed.move(240, 180, false)
	ed.release(240, 180, false)
	txt := ed.anns[1]
	if txt.X1 != 230 || txt.Y1 != 170 {
		t.Fatalf("dragged text = %v,%v", txt.X1, txt.Y1)
	}
	// 拖动后撤销可回退整个拖动？拖动不进撤销栈（微信行为：拖动是直接操作）——验证标注仍在
	if len(ed.anns) != 2 {
		t.Fatalf("anns should remain, anns=%d", len(ed.anns))
	}
}

// requireLiveWindowProbe 在缺少真实窗口探测条件的 CI 环境跳过 live 探测测试：
//   - Windows：始终强制运行（GDI 不依赖外部工具）；
//   - Linux：需要 X11 DISPLAY 非空 + PATH 里有 xdotool；
//   - macOS：需要 osascript，且实际探测不到窗口（如未授予辅助功能权限）时跳过；
//   - 其他平台：跳过。
//
// 预检本身调用平台探测；Windows 不做预检以免掩盖真实回归。
func requireLiveWindowProbe(t *testing.T, x, y int) {
	t.Helper()
	switch runtime.GOOS {
	case "windows":
		return
	case "linux":
		if strings.TrimSpace(os.Getenv("DISPLAY")) == "" {
			t.Skip("live window probe requires DISPLAY on Linux (Wayland / headless session skipped)")
		}
		if _, err := exec.LookPath("xdotool"); err != nil {
			t.Skip("live window probe requires xdotool on Linux")
		}
	case "darwin":
		if _, err := exec.LookPath("osascript"); err != nil {
			t.Skip("live window probe requires osascript on macOS")
		}
	default:
		t.Skipf("live window probe not supported on %s", runtime.GOOS)
	}
	if _, _, ok := platform.ControlRectAtPoint(x, y); !ok {
		t.Skipf("live window probe unavailable in this environment (no accessible window at %d,%d)", x, y)
	}
}

func TestShotDetectFollowsMouse(t *testing.T) {
	requireLiveWindowProbe(t, 660, 400)
	// 测试进程无 mygo 主循环：把 postUI 换成同步直执行，让异步探测链路
	// 的主线程侧信号更新可以在单测里落地（生产路径不受影响）。
	postUIHook = func(fn func()) { fn() }
	t.Cleanup(func() { postUIHook = nil })

	ed := newTestShotEditor(1920, 1080, 1920, 1080)
	ed.detectRev = mgo.NewSignal(0)
	ed.hasSel = false
	// 模拟覆盖层打开时的初始探测（异步预热路径）
	ed.detectWindowAt(660, 400)
	// 异步探测 + postUI 回调需要时间；轮询等待结果（上限 2s）
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		time.Sleep(50 * time.Millisecond)
		if ed.detectRect.W > 0 {
			break
		}
		// 预热路径完成后继续驱动（模拟鼠标移动）
		ed.detectWindowAt(660, 400)
	}
	if ed.detectRect.W <= 0 {
		if runtime.GOOS != "windows" {
			t.Skipf("live window probe returned no window in this environment: busy=%v pending=%v", ed.detectBusy, ed.detectPending)
		}
		t.Fatalf("detectRect never populated: busy=%v pending=%v", ed.detectBusy, ed.detectPending)
	}
	t.Logf("detectRect = %+v title=%q", ed.detectRect, ed.detectTitle)
}
func TestShotDetectDirectCall(t *testing.T) {
	requireLiveWindowProbe(t, 660, 400)
	// 直接同步调用平台探测（不经异步链），验证平台层在测试进程内可用
	rect, label, ok := platform.ControlRectAtPoint(660, 400)
	if !ok {
		if runtime.GOOS != "windows" {
			t.Skip("live window probe unavailable in this environment")
		}
		t.Fatal("platform.ControlRectAtPoint failed in test process")
	}
	t.Logf("direct: %dx%d@(%d,%d) %q", rect.W, rect.H, rect.X, rect.Y, label)
}

func TestShotDetectSelectionSafeFallback(t *testing.T) {
	ed := newTestShotEditor(200, 160, 200, 160)
	ed.detectRev = mgo.NewSignal(0)
	// 有效探测矩形（图像内物理像素）→ 原样选中
	ed.detectRect = platform.Rect{X: 10, Y: 10, W: 50, H: 40}
	ed.selectDetectedWindow()
	if !ed.hasSel {
		t.Fatal("valid detected rect should produce a selection")
	}
	if x1, y1, x2, y2 := ed.selRect(); x1 != 10 || y1 != 10 || x2 != 60 || y2 != 50 {
		t.Fatalf("valid detected selection = %v,%v,%v,%v", x1, y1, x2, y2)
	}
	// 完全在图像外的探测矩形（坐标空间错位 / 窗口移出当前屏）：夹取为空时
	// 必须回退整屏选区，不能保留空选区（hasSel=true 但宽高 0）。
	ed.hasSel = false
	ed.detectRect = platform.Rect{X: 500, Y: 500, W: 100, H: 60}
	ed.selectDetectedWindow()
	if !ed.hasSel {
		t.Fatal("out-of-image detected rect should fall back to whole-screen selection")
	}
	if x1, y1, x2, y2 := ed.selRect(); x1 != 0 || y1 != 0 || x2 != 200 || y2 != 160 {
		t.Fatalf("whole-screen fallback selection = %v,%v,%v,%v, want 0,0,200,160", x1, y1, x2, y2)
	}
	// 夹取后只剩 <4px 的碎片同样回退整屏。
	ed.hasSel = false
	ed.detectRect = platform.Rect{X: -500, Y: -500, W: 502, H: 502}
	ed.selectDetectedWindow()
	if !ed.hasSel {
		t.Fatal("tiny clamped detected rect should fall back to whole-screen selection")
	}
	if x1, y1, x2, y2 := ed.selRect(); x1 != 0 || y1 != 0 || x2 != 200 || y2 != 160 {
		t.Fatalf("tiny-clamp fallback selection = %v,%v,%v,%v, want whole screen", x1, y1, x2, y2)
	}
	// 图像本身不足 4px（异常后端）：不能伪造选区。
	tiny := newTestShotEditor(2, 2, 2, 2)
	tiny.detectRev = mgo.NewSignal(0)
	tiny.detectRect = platform.Rect{X: 0, Y: 0, W: 2, H: 2}
	tiny.selectDetectedWindow()
	if tiny.hasSel {
		t.Fatal("image smaller than minimum selection must not report hasSel")
	}
}
