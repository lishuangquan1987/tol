//go:build !js

package ui

import (
	"testing"
	"time"

	mgo "github.com/egoist/mygo/ui"

	"github.com/lishuangquan1987/tol/internal/platform"
)

type shotDetectResult struct {
	rect  platform.Rect
	title string
	ok    bool
}

type shotDetectRequest struct {
	px, py int
	reply  chan shotDetectResult
}

func shotTestWait[T any](t *testing.T, ch <-chan T, what string) T {
	t.Helper()
	select {
	case v := <-ch:
		return v
	case <-time.After(3 * time.Second):
		t.Fatalf("timed out waiting for %s", what)
		var zero T
		return zero
	}
}

// TestShotDetectSchedulerAlwaysSettlesOnLatestPointer 复现真实覆盖层快速移动：
// 探测进行中积累多个位置时必须只补测最后一次；(0,0) 也是有效位置；当前探测
// 返回空白桌面（!ok）时同样要继续补测，不能把 pending 丢掉。
func TestShotDetectSchedulerAlwaysSettlesOnLatestPointer(t *testing.T) {
	oldHook := postUIHook
	uiQueue := make(chan func(), 8)
	postUIHook = func(fn func()) { uiQueue <- fn }
	t.Cleanup(func() { postUIHook = oldHook })

	requests := make(chan shotDetectRequest, 8)
	probe := func(px, py int) (platform.Rect, string, bool) {
		req := shotDetectRequest{px: px, py: py, reply: make(chan shotDetectResult, 1)}
		requests <- req
		res := <-req.reply
		return res.rect, res.title, res.ok
	}
	ed := newTestShotEditor(200, 160, 200, 160)
	ed.text.Set("")
	ed.detectRev = mgo.NewSignal(0)
	ed.detectProbe = probe
	ed.detectWarmup = func() {}

	ed.detectWindowAt(10, 10)
	req1 := shotTestWait(t, requests, "initial probe")
	if req1.px != 10 || req1.py != 10 {
		t.Fatalf("initial probe = (%d,%d), want (10,10)", req1.px, req1.py)
	}
	// 第一次探测未完成时连续移动两次，最后停在全屏左上角 (0,0)。
	ed.detectWindowAt(20, 20)
	ed.detectWindowAt(0, 0)
	req1.reply <- shotDetectResult{rect: platform.Rect{X: 5, Y: 5, W: 80, H: 60}, title: "A", ok: true}
	fn := shotTestWait(t, uiQueue, "first result on UI thread")
	fn()
	if ed.detectRect.W != 80 || ed.detectTitle != "A" {
		t.Fatalf("first result not applied: rect=%+v title=%q", ed.detectRect, ed.detectTitle)
	}
	req2 := shotTestWait(t, requests, "pending (0,0) probe")
	if req2.px != 0 || req2.py != 0 {
		t.Fatalf("pending probe = (%d,%d), want latest (0,0) (sentinel must not drop origin)", req2.px, req2.py)
	}

	// 第二次探测返回空白桌面：旧高亮清掉，同时期间移动到的 (30,30) 仍要补测。
	ed.detectWindowAt(30, 30)
	req2.reply <- shotDetectResult{ok: false}
	fn = shotTestWait(t, uiQueue, "desktop result on UI thread")
	fn()
	if ed.detectRect.W != 0 || ed.detectTitle != "" {
		t.Fatalf("blank desktop did not clear highlight: rect=%+v title=%q", ed.detectRect, ed.detectTitle)
	}
	req3 := shotTestWait(t, requests, "pending after blank desktop")
	if req3.px != 30 || req3.py != 30 {
		t.Fatalf("probe after blank desktop = (%d,%d), want (30,30)", req3.px, req3.py)
	}
	req3.reply <- shotDetectResult{rect: platform.Rect{X: 30, Y: 30, W: 70, H: 50}, title: "B", ok: true}
	fn = shotTestWait(t, uiQueue, "final result on UI thread")
	fn()
	if ed.detectRect.W != 70 || ed.detectRect.X != 30 || ed.detectTitle != "B" {
		t.Fatalf("final result not applied: rect=%+v title=%q", ed.detectRect, ed.detectTitle)
	}
	ed.detectMu.Lock()
	busy, pending := ed.detectBusy, ed.detectHasPending
	ed.detectMu.Unlock()
	if busy || pending {
		t.Fatalf("scheduler did not settle: busy=%v pending=%v", busy, pending)
	}
}

// TestShotDetectDuringWarmupQueuesLatestPointer 复现打开覆盖层时移动鼠标：
// 首次 UIA 预热/探测期间的移动必须保留，预热完成后按最新位置补测，且只预热一次。
func TestShotDetectDuringWarmupQueuesLatestPointer(t *testing.T) {
	oldHook := postUIHook
	uiQueue := make(chan func(), 8)
	postUIHook = func(fn func()) { uiQueue <- fn }
	t.Cleanup(func() { postUIHook = oldHook })

	requests := make(chan shotDetectRequest, 8)
	probe := func(px, py int) (platform.Rect, string, bool) {
		req := shotDetectRequest{px: px, py: py, reply: make(chan shotDetectResult, 1)}
		requests <- req
		res := <-req.reply
		return res.rect, res.title, res.ok
	}
	warmStarted := make(chan struct{}, 1)
	releaseWarm := make(chan struct{})
	var warmCalls int
	ed := newTestShotEditor(200, 160, 200, 160)
	ed.text.Set("")
	ed.detectRev = mgo.NewSignal(0)
	ed.detectProbe = probe
	ed.detectWarmup = func() {
		warmCalls++
		warmStarted <- struct{}{}
		<-releaseWarm
	}
	ed.detectWindowAt(5, 5)
	shotTestWait(t, warmStarted, "UIA warmup start")
	// 用户刚打开覆盖层就把鼠标移到另一个窗口，然后停住不再移动。
	ed.detectWindowAt(60, 60)
	ed.detectWindowAt(70, 70)
	close(releaseWarm)
	req1 := shotTestWait(t, requests, "first probe after warmup")
	if req1.px != 5 || req1.py != 5 {
		t.Fatalf("first probe = (%d,%d), want initial (5,5)", req1.px, req1.py)
	}
	req1.reply <- shotDetectResult{rect: platform.Rect{X: 5, Y: 5, W: 40, H: 40}, title: "old", ok: true}
	fn := shotTestWait(t, uiQueue, "initial result on UI thread")
	fn()
	req2 := shotTestWait(t, requests, "queued probe after warmup")
	if req2.px != 70 || req2.py != 70 {
		t.Fatalf("queued probe = (%d,%d), want latest (70,70)", req2.px, req2.py)
	}
	req2.reply <- shotDetectResult{rect: platform.Rect{X: 70, Y: 70, W: 50, H: 50}, title: "new", ok: true}
	fn = shotTestWait(t, uiQueue, "latest result on UI thread")
	fn()
	if ed.detectRect.X != 70 || ed.detectTitle != "new" {
		t.Fatalf("latest pointer did not replace warmup-time highlight: rect=%+v title=%q", ed.detectRect, ed.detectTitle)
	}
	if warmCalls != 1 {
		t.Fatalf("warmup called %d times, want 1", warmCalls)
	}
}

func TestShotDetectIgnoresResultAfterOverlayClosed(t *testing.T) {
	oldHook := postUIHook
	uiQueue := make(chan func(), 8)
	postUIHook = func(fn func()) { uiQueue <- fn }
	t.Cleanup(func() { postUIHook = oldHook })

	requests := make(chan shotDetectRequest, 4)
	probe := func(px, py int) (platform.Rect, string, bool) {
		req := shotDetectRequest{px: px, py: py, reply: make(chan shotDetectResult, 1)}
		requests <- req
		res := <-req.reply
		return res.rect, res.title, res.ok
	}
	ed := newTestShotEditor(200, 160, 200, 160)
	ed.text.Set("")
	ed.detectRev = mgo.NewSignal(0)
	ed.detectProbe = probe
	ed.detectWarmup = func() {}
	ed.detectWindowAt(10, 10)
	req := shotTestWait(t, requests, "probe before close")
	ed.afterWindowClosed()
	req.reply <- shotDetectResult{rect: platform.Rect{X: 10, Y: 10, W: 40, H: 40}, title: "late", ok: true}
	fn := shotTestWait(t, uiQueue, "late result callback")
	fn()
	if ed.detectRect.W != 0 || ed.detectTitle != "" {
		t.Fatalf("late probe result leaked after overlay close: rect=%+v title=%q", ed.detectRect, ed.detectTitle)
	}
	if ed.detectRev.Peek() != 0 {
		t.Fatalf("late result bumped detectRev=%d after close", ed.detectRev.Peek())
	}
}

// TestShotClickUsesFreshProbeNotStaleHighlight 复现快速移动后立即点击：高亮
// 可能还属于上一个窗口，点击必须按按下点同步重测，而不是选择旧 detectRect。
func TestShotClickUsesFreshProbeNotStaleHighlight(t *testing.T) {
	ed := newTestShotEditor(200, 160, 200, 160)
	ed.text.Set("")
	ed.detectRev = mgo.NewSignal(0)
	ed.detectRect = platform.Rect{X: 120, Y: 100, W: 60, H: 40}
	ed.detectAt = [2]int{10, 10}
	var calls [][2]int
	fresh := platform.Rect{X: 20, Y: 30, W: 40, H: 25}
	ed.detectWindowProbe = func(px, py int) (platform.Rect, string, bool) {
		calls = append(calls, [2]int{px, py})
		return fresh, "fresh", true
	}
	ed.press(50, 40, 1)
	ed.release(50, 40, false)
	if len(calls) != 1 || calls[0] != [2]int{50, 40} {
		t.Fatalf("sync fresh probe calls = %v, want one at press point (50,40)", calls)
	}
	if !ed.hasSel {
		t.Fatal("click after quick move did not select the fresh window")
	}
	x1, y1, x2, y2 := ed.selRect()
	if x1 != 20 || y1 != 30 || x2 != 60 || y2 != 55 {
		t.Fatalf("selected stale rect: sel=%v,%v,%v,%v, want fresh %+v", x1, y1, x2, y2, fresh)
	}
}

func TestShotClickUsesMatchingAsyncHighlight(t *testing.T) {
	ed := newTestShotEditor(200, 160, 200, 160)
	ed.text.Set("")
	ed.detectRev = mgo.NewSignal(0)
	ed.detectRect = platform.Rect{X: 20, Y: 20, W: 40, H: 30}
	ed.detectAt = [2]int{30, 31}
	ed.detectWindowProbe = func(px, py int) (platform.Rect, string, bool) {
		t.Fatalf("matching async highlight for press point should be used without re-probe; got probe (%d,%d)", px, py)
		return platform.Rect{}, "", false
	}
	ed.press(30.4, 31.2, 1)
	ed.release(30.4, 31.2, false)
	if !ed.hasSel {
		t.Fatal("click on current async highlight should select it")
	}
	x1, y1, x2, y2 := ed.selRect()
	if x1 != 20 || y1 != 20 || x2 != 60 || y2 != 50 {
		t.Fatalf("selected rect = %v,%v,%v,%v, want 20,20,60,50", x1, y1, x2, y2)
	}
}

func TestShotClickOnStaleHighlightWithNoWindowUnderPointCloses(t *testing.T) {
	ed := newTestShotEditor(200, 160, 200, 160)
	ed.text.Set("")
	ed.detectRev = mgo.NewSignal(0)
	ed.app = &App{shotOpen: true}
	ed.detectRect = platform.Rect{X: 20, Y: 20, W: 40, H: 30}
	ed.detectAt = [2]int{30, 31}
	ed.detectWindowProbe = func(px, py int) (platform.Rect, string, bool) {
		return platform.Rect{}, "", false // press point is now on empty desktop
	}
	ed.press(70, 80, 1)
	ed.release(70, 80, false)
	if ed.hasSel {
		t.Fatal("stale highlight was selected even though no window exists under the click point")
	}
	if !ed.detectClosed || ed.app.shotOpen {
		t.Fatalf("desktop click with stale highlight should close overlay: detectClosed=%v shotOpen=%v", ed.detectClosed, ed.app.shotOpen)
	}
}
