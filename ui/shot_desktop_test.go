//go:build !js

package ui

import (
	"image"
	"testing"

	mgo "github.com/egoist/mygo/ui"
)

func newTestShotEditor(w, h, dispW, dispH int) *shotEditor {
	return &shotEditor{
		app:    &App{},
		img:    image.NewRGBA(image.Rect(0, 0, w, h)),
		imgW:   w,
		imgH:   h,
		dispW:  dispW,
		dispH:  dispH,
		scaleX: float64(w) / float64(dispW),
		scaleY: float64(h) / float64(dispH),
		tool:   "rect",
		color:  "#ff3b30",
		width:  3,
		rev:    mgo.NewSignal(0),
		status: mgo.NewSignal(""),
		text:   mgo.NewSignal("TOL"),
		hoverX: -1,
		hoverY: -1,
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
	ed.press(x1+5, y1+5, 1)
	if ed.dragging != 3 {
		t.Fatalf("dragging = %d, want 3", ed.dragging)
	}
	ed.move(x1+5-30, y1+5-20, false)
	ed.release(x1+5-30, y1+5-20, false)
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
	// 中文文字标注
	ed.tool = "text"
	ed.text.Set("你好 TOL")
	ed.press(85, 85, 1)
	if ed.anns[len(ed.anns)-1].Text != "你好 TOL" {
		t.Fatalf("text annotation = %q", ed.anns[len(ed.anns)-1].Text)
	}
	// 撤销 / 重做
	n := len(ed.anns)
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
