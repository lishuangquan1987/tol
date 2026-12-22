//go:build !js

package ui

import (
	"testing"
	"time"

	mgo "github.com/egoist/mygo/ui"

	"github.com/lishuangquan1987/tol/internal/platform"
)

func TestShotDetectFastPreviewAndControlRefinement(t *testing.T) {
	oldHook := postUIHook
	uiQueue := make(chan func(), 8)
	postUIHook = func(fn func()) { uiQueue <- fn }
	t.Cleanup(func() { postUIHook = oldHook })
	oldDelay := shotControlDetectDelay
	shotControlDetectDelay = 30 * time.Millisecond
	t.Cleanup(func() { shotControlDetectDelay = oldDelay })

	requests := make(chan shotDetectRequest, 4)
	probe := func(px, py int) (platform.Rect, string, bool) {
		req := shotDetectRequest{px: px, py: py, reply: make(chan shotDetectResult, 1)}
		requests <- req
		res := <-req.reply
		return res.rect, res.title, res.ok
	}
	rootA := platform.Rect{X: 10, Y: 10, W: 100, H: 80}
	rootB := platform.Rect{X: 200, Y: 100, W: 90, H: 70}
	ed := newTestShotEditor(300, 240, 300, 240)
	ed.text.Set("")
	ed.fastProbe = true
	ed.detectRev = mgo.NewSignal(0)
	ed.detectProbe = probe
	ed.detectWarmup = func() {}
	ed.detectWindowProbe = func(px, py int) (platform.Rect, string, bool) {
		if px < 200 {
			return rootA, "A", true
		}
		return rootB, "B", true
	}
	t.Cleanup(ed.cancelControlDetect)
	waitReq := func(what string) shotDetectRequest {
		t.Helper()
		deadline := time.NewTimer(3 * time.Second)
		defer deadline.Stop()
		for {
			select {
			case fn := <-uiQueue:
				fn()
			case req := <-requests:
				return req
			case <-deadline.C:
				t.Fatalf("timed out waiting for %s", what)
				return shotDetectRequest{}
			}
		}
	}
	waitCond := func(what string, cond func() bool) {
		t.Helper()
		deadline := time.NewTimer(3 * time.Second)
		defer deadline.Stop()
		for !cond() {
			select {
			case fn := <-uiQueue:
				fn()
			case <-deadline.C:
				t.Fatalf("timed out waiting for %s", what)
			}
		}
	}

	// 每次移动立即更新 GDI 窗口级预览；计时器只对最后的停顿位置发起 UIA。
	ed.move(50, 50, false)
	ed.move(120, 90, false)
	if ed.detectRect != rootA || ed.detectTitle != "A" || ed.detectAt != [2]int{120, 90} {
		t.Fatalf("immediate preview = %+v %q at %v, want rootA at (120,90)", ed.detectRect, ed.detectTitle, ed.detectAt)
	}
	req1 := waitReq("UIA refine after pause")
	if req1.px != 120 || req1.py != 90 {
		t.Fatalf("debounced UIA probe = (%d,%d), want latest move (120,90)", req1.px, req1.py)
	}

	// 旧 UIA 结果在途时快速移到另一个窗口：即时预览应切到 B，旧结果不能覆盖 B。
	ed.move(220, 150, false)
	if ed.detectRect != rootB || ed.detectTitle != "B" {
		t.Fatalf("fast move preview = %+v %q, want rootB", ed.detectRect, ed.detectTitle)
	}
	req1.reply <- shotDetectResult{rect: platform.Rect{X: 60, Y: 50, W: 20, H: 20}, title: "old-control", ok: true}

	// 新位置停顿后仍会补发 UIA，并把控件级矩形细化到该位置。
	req2 := waitReq("UIA refine for new position")
	if ed.detectRect != rootB || ed.detectTitle != "B" {
		t.Fatalf("stale UIA overwrote newer preview: %+v %q", ed.detectRect, ed.detectTitle)
	}
	if req2.px != 220 || req2.py != 150 {
		t.Fatalf("second UIA probe = (%d,%d), want (220,150)", req2.px, req2.py)
	}
	controlB := platform.Rect{X: 210, Y: 140, W: 50, H: 40}
	req2.reply <- shotDetectResult{rect: controlB, title: "control-B", ok: true}
	waitCond("fresh UIA result on UI thread", func() bool { return ed.detectRect == controlB })
	if ed.detectRect != controlB || ed.detectTitle != "control-B" || ed.detectAt != [2]int{220, 150} {
		t.Fatalf("refined control = %+v %q at %v", ed.detectRect, ed.detectTitle, ed.detectAt)
	}

	// 同一窗口内移动：仍在当前控件内保留控件高亮；移出控件才先退回窗口级预览。
	ed.previewWindowAt(225, 145)
	if ed.detectRect != controlB || ed.detectAt != [2]int{225, 145} {
		t.Fatalf("move inside current control = %+v at %v", ed.detectRect, ed.detectAt)
	}
	ed.previewWindowAt(290, 200)
	if ed.detectRect != rootB || ed.detectTitle != "B" || ed.detectAt != [2]int{290, 200} {
		t.Fatalf("move outside control should fall back to root preview: %+v %q at %v", ed.detectRect, ed.detectTitle, ed.detectAt)
	}
}

func TestShotFastPreviewClickSelectsWithoutWaitingForUIA(t *testing.T) {
	oldDelay := shotControlDetectDelay
	shotControlDetectDelay = time.Hour
	t.Cleanup(func() { shotControlDetectDelay = oldDelay })
	oldHook := postUIHook
	postUIHook = func(func()) {}
	t.Cleanup(func() { postUIHook = oldHook })

	root := platform.Rect{X: 20, Y: 24, W: 120, H: 90}
	probeCalls := 0
	ed := newTestShotEditor(300, 240, 300, 240)
	ed.text.Set("")
	ed.fastProbe = true
	ed.detectRev = mgo.NewSignal(0)
	ed.detectWindowProbe = func(px, py int) (platform.Rect, string, bool) {
		probeCalls++
		return root, "app", true
	}
	t.Cleanup(ed.cancelControlDetect)

	ed.move(80, 70, false)
	if ed.detectRect != root {
		t.Fatalf("preview = %+v, want %+v", ed.detectRect, root)
	}
	ed.press(80, 70, 1)
	ed.release(80, 70, false)
	if !ed.hasSel {
		t.Fatal("click on immediate preview should select the hovered window")
	}
	x1, y1, x2, y2 := ed.selRect()
	if x1 != float64(root.X) || y1 != float64(root.Y) || x2 != float64(root.X+root.W) || y2 != float64(root.Y+root.H) {
		t.Fatalf("selected = %v,%v,%v,%v, want root %+v", x1, y1, x2, y2, root)
	}
	if probeCalls != 1 {
		t.Fatalf("window probe calls = %d, want 1 (preview only; click reuses matching preview)", probeCalls)
	}
}
