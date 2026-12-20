package ui

import (
	"strings"
	"testing"
	"time"

	"github.com/lishuangquan1987/tol/internal/i18n"
	"github.com/lishuangquan1987/tol/internal/tools/barcodex"
)

func newBarcodeTestApp() *App {
	a := NewApp("ux-test")
	a.lang.Set(i18n.ZhHans)
	a.suppressHis = false
	return a
}

func waitBarcode(t *testing.T, done <-chan struct{}, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		select {
		case <-done:
		case <-time.After(15 * time.Millisecond):
		}
	}
	t.Fatal("barcode condition not reached within 3s")
}

func TestBarcodeAutoMetaErrorsHistoryPause(t *testing.T) {
	oldHook := postUIHook
	done := make(chan struct{}, 48)
	postUIHook = func(fn func()) {
		fn()
		done <- struct{}{}
	}
	defer func() { postUIHook = oldHook }()

	a := newBarcodeTestApp()
	hist := len(a.history)
	a.barcodeIn.Set("TOL-2026-001")
	a.scheduleBarcode()
	waitBarcode(t, done, func() bool {
		return a.barcodeOut.Peek() != "" && len(a.barcodePNG) > 0 && a.barcodeMeta.Peek() != ""
	})
	if a.barcodeMeta.Peek() != "Code 128 · 12 字符 · 模块 2 px · 高 80 px" || a.barcodeErr.Peek() != "" || len(a.history) != hist {
		t.Fatalf("initial barcode auto: meta=%q err=%q hist=%d->%d", a.barcodeMeta.Peek(), a.barcodeErr.Peek(), hist, len(a.history))
	}
	out0 := a.barcodeOut.Peek()
	png0 := string(a.barcodePNG)

	// 模块宽度 / 高度变化：自动重生成，元信息反映实际生效参数，不写历史。
	a.barcodeModule.Set(3)
	a.barcodeHeight.Set(100)
	a.scheduleBarcode()
	waitBarcode(t, done, func() bool {
		return a.barcodeMeta.Peek() == "Code 128 · 12 字符 · 模块 3 px · 高 100 px" && a.barcodeOut.Peek() != out0 && len(a.barcodePNG) > 0 && string(a.barcodePNG) != png0
	})
	if a.barcodeErr.Peek() != "" || len(a.history) != hist {
		t.Fatalf("barcode size auto: err=%q hist=%d", a.barcodeErr.Peek(), len(a.history))
	}

	// 切到 EAN-13：原 Code 128 内容立即报错并清旧结果，不写历史。
	a.barcodeSym.Set(string(barcodex.EAN13))
	a.scheduleBarcode()
	waitBarcode(t, done, func() bool { return a.barcodeErr.Peek() != "" })
	if a.barcodeOut.Peek() != "" || a.barcodeMeta.Peek() != "" || a.barcodePNG != nil || !strings.Contains(a.barcodeErr.Peek(), "EAN-13 需要 12 位") || len(a.history) != hist {
		t.Fatalf("EAN mismatched content: err=%q out=%d meta=%q png=%d hist=%d", a.barcodeErr.Peek(), len(a.barcodeOut.Peek()), a.barcodeMeta.Peek(), len(a.barcodePNG), len(a.history))
	}

	// 12 位自动补校验位 7（590123412345 → 5901234123457），元信息显示校验位。
	a.barcodeIn.Set("590123412345")
	a.scheduleBarcode()
	waitBarcode(t, done, func() bool {
		return a.barcodeErr.Peek() == "" && strings.Contains(a.barcodeMeta.Peek(), "EAN-13 · 13 位 · 校验位 7")
	})
	if a.barcodeMeta.Peek() != "EAN-13 · 13 位 · 校验位 7 · 模块 3 px · 高 100 px" || a.barcodeOut.Peek() == "" || len(a.barcodePNG) == 0 || len(a.history) != hist {
		t.Fatalf("EAN auto checksum: meta=%q err=%q hist=%d", a.barcodeMeta.Peek(), a.barcodeErr.Peek(), len(a.history))
	}

	// 13 位错误校验位：提示正确值并清结果；改对后自动恢复。
	a.barcodeIn.Set("5901234123458")
	a.scheduleBarcode()
	waitBarcode(t, done, func() bool { return a.barcodeErr.Peek() != "" })
	if !strings.Contains(a.barcodeErr.Peek(), "最后一位应为 7") || a.barcodeOut.Peek() != "" || a.barcodeMeta.Peek() != "" || a.barcodePNG != nil || len(a.history) != hist {
		t.Fatalf("EAN bad checksum: err=%q out=%d meta=%q", a.barcodeErr.Peek(), len(a.barcodeOut.Peek()), a.barcodeMeta.Peek())
	}
	a.barcodeIn.Set("5901234123457")
	a.scheduleBarcode()
	waitBarcode(t, done, func() bool {
		return a.barcodeErr.Peek() == "" && strings.Contains(a.barcodeMeta.Peek(), "校验位 7") && a.barcodeOut.Peek() != ""
	})
	if len(a.history) != hist {
		t.Fatalf("EAN recovery wrote history: %d", len(a.history))
	}

	// 切回 Code 128：13 位数字仍可编码；随后中文 / 超长内容报错并清结果。
	a.barcodeSym.Set(string(barcodex.Code128))
	a.scheduleBarcode()
	waitBarcode(t, done, func() bool {
		return a.barcodeErr.Peek() == "" && a.barcodeMeta.Peek() == "Code 128 · 13 字符 · 模块 3 px · 高 100 px"
	})
	a.barcodeIn.Set("中文")
	a.scheduleBarcode()
	waitBarcode(t, done, func() bool { return a.barcodeErr.Peek() != "" })
	if !strings.Contains(a.barcodeErr.Peek(), "仅支持可打印 ASCII") || a.barcodeOut.Peek() != "" || a.barcodeMeta.Peek() != "" || a.barcodePNG != nil || len(a.history) != hist {
		t.Fatalf("Code128 unicode: err=%q out=%d meta=%q", a.barcodeErr.Peek(), len(a.barcodeOut.Peek()), a.barcodeMeta.Peek())
	}
	a.barcodeIn.Set(strings.Repeat("A", barcodex.MaxCode128Bytes+1))
	a.scheduleBarcode()
	waitBarcode(t, done, func() bool { return strings.Contains(a.barcodeErr.Peek(), "最多支持 512") })
	if a.barcodeOut.Peek() != "" || a.barcodeMeta.Peek() != "" || a.barcodePNG != nil || len(a.history) != hist {
		t.Fatalf("Code128 too long: err=%q out=%d meta=%q", a.barcodeErr.Peek(), len(a.barcodeOut.Peek()), a.barcodeMeta.Peek())
	}

	// 显式生成写一次历史；后续自动刷新不追加。
	a.barcodeIn.Set("TOL-2026-001")
	a.runBarcode()
	explicitOut := a.barcodeOut.Peek()
	if len(a.history) != hist+1 || a.barcodeErr.Peek() != "" || a.barcodeMeta.Peek() != "Code 128 · 12 字符 · 模块 3 px · 高 100 px" || explicitOut == "" {
		t.Fatalf("explicit barcode: hist=%d->%d err=%q meta=%q", hist, len(a.history), a.barcodeErr.Peek(), a.barcodeMeta.Peek())
	}
	a.barcodeIn.Set("TOL-2026-002")
	a.scheduleBarcode()
	waitBarcode(t, done, func() bool {
		return a.barcodeOut.Peek() != "" && a.barcodeOut.Peek() != explicitOut && a.barcodeMeta.Peek() == "Code 128 · 12 字符 · 模块 3 px · 高 100 px"
	})
	if len(a.history) != hist+1 {
		t.Fatalf("barcode auto after explicit wrote history: %d", len(a.history))
	}

	// >256 KiB 暂停并清旧结果；缩小后自动恢复。
	a.barcodeIn.Set(strings.Repeat("A", barcodeAutoMaxBytes+1))
	a.scheduleBarcode()
	if !a.barcodeAutoPaused.Peek() || a.barcodeOut.Peek() != "" || a.barcodeErr.Peek() != "" || a.barcodeMeta.Peek() != "" || a.barcodePNG != nil || len(a.history) != hist+1 {
		t.Fatalf("barcode pause: paused=%v out=%d err=%q meta=%q", a.barcodeAutoPaused.Peek(), len(a.barcodeOut.Peek()), a.barcodeErr.Peek(), a.barcodeMeta.Peek())
	}
	a.barcodeIn.Set("TOL-2026-003")
	a.scheduleBarcode()
	waitBarcode(t, done, func() bool {
		return a.barcodeOut.Peek() != "" && !a.barcodeAutoPaused.Peek() && a.barcodeMeta.Peek() != ""
	})
	if a.barcodeErr.Peek() != "" || len(a.history) != hist+1 {
		t.Fatalf("barcode resume: err=%q hist=%d", a.barcodeErr.Peek(), len(a.history))
	}

	// 空输入自动清结果且不报错；显式生成空输入仍报错。
	a.barcodeIn.Set("")
	a.scheduleBarcode()
	waitBarcode(t, done, func() bool {
		return a.barcodeOut.Peek() == "" && a.barcodeErr.Peek() == "" && a.barcodeMeta.Peek() == "" && a.barcodePNG == nil
	})
	a.runBarcode()
	if !strings.Contains(a.barcodeErr.Peek(), "请输入要生成条形码的内容") || a.barcodeOut.Peek() != "" || len(a.history) != hist+1 {
		t.Fatalf("explicit empty barcode: err=%q out=%d hist=%d", a.barcodeErr.Peek(), len(a.barcodeOut.Peek()), len(a.history))
	}

	// 清空取消待执行自动任务并复位全部状态。
	a.barcodeIn.Set("TOL-2026-009")
	a.scheduleBarcode()
	a.clearBarcode()
	time.Sleep(260 * time.Millisecond)
	if a.barcodeIn.Peek() != "" || a.barcodeOut.Peek() != "" || a.barcodeErr.Peek() != "" || a.barcodeMeta.Peek() != "" || a.barcodeMsg.Peek() != "" || a.barcodePNG != nil || a.barcodeAutoPaused.Peek() {
		t.Fatalf("clearBarcode leaked state: in=%q out=%d err=%q meta=%q paused=%v", a.barcodeIn.Peek(), len(a.barcodeOut.Peek()), a.barcodeErr.Peek(), a.barcodeMeta.Peek(), a.barcodeAutoPaused.Peek())
	}
}

func TestBarcodeSampleOpenWith(t *testing.T) {
	oldHook := postUIHook
	postUIHook = func(fn func()) { fn() }
	defer func() { postUIHook = oldHook }()

	a := newBarcodeTestApp()
	hist := len(a.history)
	a.barcodeSym.Set(string(barcodex.EAN13))
	a.fillBarcodeSample()
	if a.barcodeIn.Peek() != i18n.T(i18n.ZhHans, "barcode.sample_ean") || a.barcodeOut.Peek() == "" || a.barcodeMeta.Peek() != "EAN-13 · 13 位 · 校验位 7 · 模块 2 px · 高 80 px" || a.barcodeErr.Peek() != "" || len(a.history) != hist {
		t.Fatalf("EAN sample: in=%q meta=%q err=%q hist=%d->%d", a.barcodeIn.Peek(), a.barcodeMeta.Peek(), a.barcodeErr.Peek(), hist, len(a.history))
	}
	a.barcodeSym.Set(string(barcodex.Code128))
	a.fillBarcodeSample()
	if a.barcodeIn.Peek() != i18n.T(i18n.ZhHans, "barcode.sample") || a.barcodeMeta.Peek() != "Code 128 · 12 字符 · 模块 2 px · 高 80 px" || a.barcodeErr.Peek() != "" || len(a.history) != hist {
		t.Fatalf("Code128 sample: in=%q meta=%q err=%q hist=%d", a.barcodeIn.Peek(), a.barcodeMeta.Peek(), a.barcodeErr.Peek(), len(a.history))
	}
	a.runBarcode()
	if len(a.history) != hist+1 {
		t.Fatalf("explicit after samples: hist=%d->%d", hist, len(a.history))
	}

	b := NewApp("ux-test")
	b.lang.Set(i18n.ZhHans)
	b.suppressHis = false
	hist2 := len(b.history)
	b.openWith("barcode", "TOL-OPEN-1")
	if b.selected.Peek() != "barcode" || b.barcodeIn.Peek() != "TOL-OPEN-1" || b.barcodeOut.Peek() == "" || b.barcodeErr.Peek() != "" || b.barcodeMeta.Peek() != "Code 128 · 10 字符 · 模块 2 px · 高 80 px" || len(b.history) != hist2 {
		t.Fatalf("openWith barcode valid: selected=%q in=%q meta=%q err=%q hist=%d->%d", b.selected.Peek(), b.barcodeIn.Peek(), b.barcodeMeta.Peek(), b.barcodeErr.Peek(), hist2, len(b.history))
	}
	b.openWith("barcode", "中文")
	if b.barcodeIn.Peek() != "中文" || b.barcodeErr.Peek() == "" || b.barcodeOut.Peek() != "" || b.barcodeMeta.Peek() != "" || b.barcodePNG != nil || len(b.history) != hist2 {
		t.Fatalf("openWith barcode unicode: in=%q err=%q out=%d meta=%q", b.barcodeIn.Peek(), b.barcodeErr.Peek(), len(b.barcodeOut.Peek()), b.barcodeMeta.Peek())
	}
	b.openWith("barcode", strings.Repeat("A", barcodex.MaxCode128Bytes+1))
	if !strings.Contains(b.barcodeErr.Peek(), "最多支持 512") || b.barcodeOut.Peek() != "" || len(b.history) != hist2 {
		t.Fatalf("openWith barcode too long: err=%q out=%d hist=%d", b.barcodeErr.Peek(), len(b.barcodeOut.Peek()), len(b.history))
	}
	b.openWith("barcode", "")
	if b.barcodeIn.Peek() != "" || b.barcodeErr.Peek() != "" || b.barcodeOut.Peek() != "" || b.barcodeMeta.Peek() != "" || b.barcodePNG != nil {
		t.Fatalf("openWith barcode empty: in=%q err=%q out=%d", b.barcodeIn.Peek(), b.barcodeErr.Peek(), len(b.barcodeOut.Peek()))
	}
}
