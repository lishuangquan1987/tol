//go:build !js

package ui

import (
	"context"
	"errors"
	"image"
	"io"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	mgo "github.com/egoist/mygo/ui"

	"github.com/lishuangquan1987/tol/internal/tools/ocrx"
)

func testTextDoc() ocrx.Document {
	l := ocrx.Line{Text: "abcdef", Rect: ocrx.Rect{X0: 0, Y0: 0, X1: 1, Y1: 0.1}}
	l2 := ocrx.Line{Text: "第二行", Rect: ocrx.Rect{X0: 0, Y0: 0.2, X1: 1, Y1: 0.3}}
	return ocrx.Document{Lines: []ocrx.Line{l, l2}}
}

func TestShotPinTextSelectionAndCopy(t *testing.T) {
	var copied string
	prevCopy := ocrCopyTextFn
	ocrCopyTextFn = func(s string) error { copied = s; return nil }
	t.Cleanup(func() { ocrCopyTextFn = prevCopy })

	p := &shotPin{
		w: 100, h: 100,
		uiRev:     mgo.NewSignal(0),
		cursorSig: mgo.NewSignal(s.CursorMove),
		textMode:  true,
		textState: pinTextReady,
		doc:       testTextDoc(),
	}
	p.onPointer(mgo.PointerEvent{Kind: mgo.PointerPress, Button: 0, Clicks: 1, X: 10, Y: 5})
	p.onPointer(mgo.PointerEvent{Kind: mgo.PointerMove, Button: 0, X: 85, Y: 5})
	p.onPointer(mgo.PointerEvent{Kind: mgo.PointerRelease, Button: 0, X: 85, Y: 5})
	if got := p.selectionText(); got != "bcde" {
		t.Fatalf("drag selection = %q, want bcde", got)
	}
	p.copySelection()
	if copied != "bcde" {
		t.Fatalf("clipboard got %q", copied)
	}
	if p.noticeKey != "shot.text_copied" {
		t.Fatalf("noticeKey = %q", p.noticeKey)
	}

	// 双击选中整行，而不是关闭钉图。
	p.onPointer(mgo.PointerEvent{Kind: mgo.PointerPress, Button: 0, Clicks: 2, X: 99, Y: 5})
	if got := p.selectionText(); got != "abcdef" {
		t.Fatalf("double-click selection = %q", got)
	}
	if !p.textMode || p.closed {
		t.Fatal("double-click in text mode must not close pin")
	}

	// Ctrl+A 全选 / 复制全部。
	p.selectAllText()
	if got := p.selectionText(); got != "abcdef\n第二行" {
		t.Fatalf("select all = %q", got)
	}
	p.copyAllText()
	if copied != "abcdef\n第二行" || p.noticeKey != "shot.text_copied_all" {
		t.Fatalf("copy all clipboard=%q notice=%q", copied, p.noticeKey)
	}

	// 拖选到第二行 -> 跨行选区。
	p.onPointer(mgo.PointerEvent{Kind: mgo.PointerPress, Button: 0, Clicks: 1, X: 10, Y: 5})
	p.onPointer(mgo.PointerEvent{Kind: mgo.PointerMove, Button: 0, X: 50, Y: 25})
	p.onPointer(mgo.PointerEvent{Kind: mgo.PointerRelease, Button: 0, X: 50, Y: 25})
	if got := p.selectionText(); got == "" {
		t.Fatal("cross-line selection is empty")
	}

	// 文字模式右键 / Esc 先退出选字，不关闭浮窗。
	p.onPointer(mgo.PointerEvent{Kind: mgo.PointerPress, Button: 1, X: 20, Y: 6})
	if p.textMode || p.closed {
		t.Fatalf("right click should exit text mode only: textMode=%v closed=%v", p.textMode, p.closed)
	}

	// 回到普通模式，双击是关闭（没有窗口时 forget 也标记 closed）。
	p.onPointer(mgo.PointerEvent{Kind: mgo.PointerPress, Button: 0, Clicks: 2, X: 99, Y: 99})
	if !p.closed {
		t.Fatal("double-click in normal mode should close")
	}
}

func pinTestApp() *App {
	a := &App{ocr: newOCRController()}
	c := a.ocrCtl()
	c.checked = true
	c.engine = TesseractProbeView{Found: true, Path: "tess", Version: "5.5.6"}
	c.modelDir = "models"
	c.missing = nil
	return a
}

func newTestPinForOCR(a *App) *shotPin {
	return &shotPin{
		app:       a,
		img:       image.NewRGBA(image.Rect(0, 0, 20, 10)),
		w:         100,
		h:         100,
		uiRev:     mgo.NewSignal(0),
		cursorSig: mgo.NewSignal(s.CursorMove),
		textMode:  true,
		textState: pinTextIdle,
	}
}

func stubPinOCR(t *testing.T, run func(ctx context.Context, exe, dir string, png []byte) ([]byte, error), parse func(io.Reader) (ocrx.Document, error)) {
	t.Helper()
	prevPost := postUIHook
	postUIHook = func(fn func()) { fn() }
	prevPre, prevRun, prevParse := ocrPreprocessFn, ocrRunTesseractFn, ocrParseTSVFn
	ocrPreprocessFn = func(b []byte) ([]byte, error) { return b, nil }
	ocrRunTesseractFn = run
	ocrParseTSVFn = parse
	t.Cleanup(func() {
		postUIHook = prevPost
		ocrPreprocessFn, ocrRunTesseractFn, ocrParseTSVFn = prevPre, prevRun, prevParse
	})
}

func TestShotPinOCRFlowAndGates(t *testing.T) {
	a := pinTestApp()
	stubPinOCR(t, func(context.Context, string, string, []byte) ([]byte, error) { return []byte("tsv"), nil }, func(io.Reader) (ocrx.Document, error) {
		return testTextDoc(), nil
	})
	p := newTestPinForOCR(a)
	c := a.ocrCtl()

	// 缺模型时 tryStartOCR 不启动、状态保持 idle。
	c.missing = []string{"chi_sim.traineddata", "eng.traineddata"}
	p.tryStartOCR()
	if p.textState != pinTextIdle {
		t.Fatalf("should not OCR without models: state=%d", p.textState)
	}
	c.missing = nil

	p.tryStartOCR()
	waitOCR(t, func() bool { return p.textState == pinTextReady }, "pin OCR did not become ready")
	if got := ocrx.FullText(p.doc); got != "abcdef\n第二行" {
		t.Fatalf("parsed doc = %q", got)
	}
	if p.hasSel || p.selecting {
		t.Fatal("stale selection after OCR")
	}
	// 再次 try 不应重复启动（缓存）。
	gen := p.ocrGen
	p.tryStartOCR()
	if p.ocrGen != gen {
		t.Fatal("ready pin restarted OCR")
	}
}

func TestShotPinOCREmptyAndFailureThenRetry(t *testing.T) {
	a := pinTestApp()
	empty := true
	stubPinOCR(t, func(context.Context, string, string, []byte) ([]byte, error) { return []byte("tsv"), nil }, func(io.Reader) (ocrx.Document, error) {
		if empty {
			return ocrx.Document{}, nil
		}
		return testTextDoc(), nil
	})
	p := newTestPinForOCR(a)
	p.tryStartOCR()
	waitOCR(t, func() bool { return p.textState == pinTextEmpty }, "empty OCR state not reached")

	empty = false
	p.retryTextOCR()
	waitOCR(t, func() bool { return p.textState == pinTextReady }, "retry from empty did not become ready")

	// 失败路径：新 pin + 错误。
	p2 := newTestPinForOCR(a)
	prevRun := ocrRunTesseractFn
	ocrRunTesseractFn = func(context.Context, string, string, []byte) ([]byte, error) { return nil, platformErrForTest() }
	p2.tryStartOCR()
	waitOCR(t, func() bool { return p2.textState == pinTextFailed }, "failed OCR state not reached")
	if p2.ocrErr == nil {
		t.Fatal("failed pin should keep raw error")
	}
	ocrRunTesseractFn = prevRun
	p2.retryTextOCR()
	waitOCR(t, func() bool { return p2.textState == pinTextReady }, "retry after failure did not succeed")
}

func TestShotPinOCRCloseDropsLateResult(t *testing.T) {
	a := pinTestApp()
	started := make(chan struct{})
	stubPinOCR(t, func(ctx context.Context, _ string, _ string, _ []byte) ([]byte, error) {
		close(started)
		<-ctx.Done()
		return nil, ctx.Err()
	}, func(io.Reader) (ocrx.Document, error) { return testTextDoc(), nil })
	p := newTestPinForOCR(a)
	p.tryStartOCR()
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("fake OCR did not start")
	}
	p.forget()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if p.closed && p.ocrCancel == nil {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("closed pin state: closed=%v cancelNil=%v state=%d err=%v", p.closed, p.ocrCancel == nil, p.textState, p.ocrErr)
}

// platformErrForTest 返回一个普通 OCR 识别失败错误（不用平台包变量，避免测试依赖实现细节）。
func platformErrForTest() error { return errors.New("fake tesseract failure") }
