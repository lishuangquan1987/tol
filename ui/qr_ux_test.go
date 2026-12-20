package ui

import (
	"encoding/base64"
	"strings"
	"testing"
	"time"

	"github.com/lishuangquan1987/tol/internal/i18n"
)

func newQRTestApp() *App {
	a := NewApp("ux-test")
	a.lang.Set(i18n.ZhHans)
	a.suppressHis = false
	return a
}

func waitQR(t *testing.T, done <-chan struct{}, cond func() bool) {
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
	t.Fatal("QR condition not reached within 3s")
}

func TestQRAutoStyledPreviewHistoryPauseAndErrors(t *testing.T) {
	oldHook := postUIHook
	done := make(chan struct{}, 32)
	postUIHook = func(fn func()) {
		fn()
		done <- struct{}{}
	}
	defer func() { postUIHook = oldHook }()

	a := newQRTestApp()
	hist := len(a.history)
	a.qrIn.Set("https://example.com/qr?x=1")
	a.scheduleQR()
	waitQR(t, done, func() bool { return a.qrOut.Peek() != "" && len(a.qrPNG) > 0 })
	out0 := a.qrOut.Peek()
	png0 := string(a.qrPNG)
	if a.qrErr.Peek() != "" || a.qrPNGErr.Peek() != "" || a.qrPNGFor != "https://example.com/qr?x=1" || a.qrAutoPaused.Peek() || len(a.history) != hist {
		t.Fatalf("QR auto initial: err=%q pngErr=%q for=%q hist=%d", a.qrErr.Peek(), a.qrPNGErr.Peek(), a.qrPNGFor, len(a.history))
	}
	if !strings.HasPrefix(out0, "<svg") || !strings.Contains(out0, `fill="#000000"`) || !strings.Contains(out0, `fill="#ffffff"`) {
		t.Fatalf("QR SVG colors unexpected: %q", out0[:minInt(len(out0), 180)])
	}

	// 纠错级别变化：自动重生成、SVG / PNG 均变化，不写历史。
	a.qrLevel.Set(3)
	a.scheduleQR()
	waitQR(t, done, func() bool {
		return a.qrOut.Peek() != "" && a.qrOut.Peek() != out0 && len(a.qrPNG) > 0 && string(a.qrPNG) != png0
	})
	if a.qrLevelName() != "H" || string(a.qrPNG) == png0 || a.qrErr.Peek() != "" || len(a.history) != hist {
		t.Fatalf("QR level auto: level=%q err=%q hist=%d", a.qrLevelName(), a.qrErr.Peek(), len(a.history))
	}
	outH := a.qrOut.Peek()

	// 前景 / 背景色变化：自动重生成，SVG 使用规范化颜色。
	a.qrDark.Set("#112233")
	a.qrLight.Set("#fafafa")
	a.scheduleQR()
	waitQR(t, done, func() bool {
		return strings.Contains(a.qrOut.Peek(), "#112233") && strings.Contains(a.qrOut.Peek(), "#fafafa")
	})
	if a.qrOut.Peek() == outH || a.qrErr.Peek() != "" || len(a.history) != hist {
		t.Fatalf("QR color auto: err=%q hist=%d", a.qrErr.Peek(), len(a.history))
	}
	outColor := a.qrOut.Peek()

	// 非法颜色：本地化报错并清空 SVG / PNG；恢复合法颜色后自动恢复。
	a.qrDark.Set("not-a-color")
	a.scheduleQR()
	waitQR(t, done, func() bool { return a.qrErr.Peek() != "" })
	if a.qrOut.Peek() != "" || a.qrPNG != nil || a.qrPNGFor != "" || !strings.Contains(a.qrErr.Peek(), "颜色格式无效") || len(a.history) != hist {
		t.Fatalf("QR bad color: err=%q out-len=%d png=%d for=%q", a.qrErr.Peek(), len(a.qrOut.Peek()), len(a.qrPNG), a.qrPNGFor)
	}
	a.qrDark.Set("#112233")
	a.scheduleQR()
	waitQR(t, done, func() bool { return a.qrErr.Peek() == "" && a.qrOut.Peek() != "" && len(a.qrPNG) > 0 })

	// 显式生成写一次历史；后续自动刷新不追加。
	a.runQR()
	if len(a.history) != hist+1 || a.qrOut.Peek() != outColor {
		t.Fatalf("QR explicit: hist=%d changed=%v", len(a.history), a.qrOut.Peek() != outColor)
	}
	a.qrIn.Set("https://example.com/second")
	a.scheduleQR()
	waitQR(t, done, func() bool { return a.qrPNGFor == "https://example.com/second" && a.qrOut.Peek() != "" })
	if len(a.history) != hist+1 {
		t.Fatalf("QR auto after explicit wrote history: %d", len(a.history))
	}

	// >256 KiB 暂停并清旧结果；缩小后自动恢复。
	a.qrIn.Set(strings.Repeat("x", qrAutoMaxBytes+1))
	a.scheduleQR()
	if !a.qrAutoPaused.Peek() || a.qrOut.Peek() != "" || a.qrErr.Peek() != "" || a.qrPNG != nil || a.qrPNGFor != "" || len(a.history) != hist+1 {
		t.Fatalf("QR pause: paused=%v out=%d png=%d err=%q", a.qrAutoPaused.Peek(), len(a.qrOut.Peek()), len(a.qrPNG), a.qrErr.Peek())
	}
	a.qrIn.Set("https://example.com/short")
	a.scheduleQR()
	waitQR(t, done, func() bool {
		return a.qrOut.Peek() != "" && !a.qrAutoPaused.Peek() && a.qrPNGFor == "https://example.com/short"
	})
	if a.qrErr.Peek() != "" || len(a.history) != hist+1 {
		t.Fatalf("QR resume: err=%q hist=%d", a.qrErr.Peek(), len(a.history))
	}

	// 空输入自动清结果且不报错。
	a.qrIn.Set("")
	a.scheduleQR()
	waitQR(t, done, func() bool { return a.qrOut.Peek() == "" && a.qrErr.Peek() == "" && a.qrPNG == nil })

	// 清空取消待执行自动任务并复位输入 / 结果 / 错误 / 暂停。
	a.qrIn.Set("https://example.com/pending")
	a.scheduleQR()
	a.clearQR()
	time.Sleep(260 * time.Millisecond)
	if a.qrIn.Peek() != "" || a.qrOut.Peek() != "" || a.qrErr.Peek() != "" || a.qrPNG != nil || a.qrPNGFor != "" || a.qrAutoPaused.Peek() || a.qrSave.Peek() != "" {
		t.Fatalf("clearQR leaked state: in=%q out=%d png=%d for=%q paused=%v", a.qrIn.Peek(), len(a.qrOut.Peek()), len(a.qrPNG), a.qrPNGFor, a.qrAutoPaused.Peek())
	}
}

func TestQRTemplateDecodeAutoAndReuse(t *testing.T) {
	oldHook := postUIHook
	done := make(chan struct{}, 32)
	postUIHook = func(fn func()) {
		fn()
		done <- struct{}{}
	}
	defer func() { postUIHook = oldHook }()

	a := newQRTestApp()
	hist := len(a.history)
	// WiFi 模板：选择类型 + 填字段后自动填入内容并生成，不写历史。
	a.qrTplName.Set("wifi")
	a.qrSSID.Set("MyWiFi")
	a.scheduleQRTemplate()
	waitQR(t, done, func() bool { return strings.Contains(a.qrIn.Peek(), "S:MyWiFi;") && a.qrOut.Peek() != "" })
	if a.qrErr.Peek() != "" || len(a.history) != hist || !strings.HasPrefix(a.qrIn.Peek(), "WIFI:T:WPA;S:MyWiFi;") {
		t.Fatalf("WiFi auto template: in=%q err=%q hist=%d", a.qrIn.Peek(), a.qrErr.Peek(), len(a.history))
	}
	a.qrPass.Set("p@ss;word")
	a.scheduleQRTemplate()
	waitQR(t, done, func() bool { return strings.Contains(a.qrIn.Peek(), "P:p@ss") && a.qrOut.Peek() != "" })
	if !strings.Contains(a.qrIn.Peek(), `\;`) || len(a.history) != hist {
		t.Fatalf("WiFi password template: in=%q hist=%d", a.qrIn.Peek(), len(a.history))
	}
	a.qrHidden.Set(true)
	a.scheduleQRTemplate()
	waitQR(t, done, func() bool { return strings.Contains(a.qrIn.Peek(), "H:true;") })
	if a.qrErr.Peek() != "" || len(a.history) != hist {
		t.Fatalf("WiFi hidden template: err=%q hist=%d", a.qrErr.Peek(), len(a.history))
	}

	// 切到 Geo 但必填字段为空：跳过自动、不报错、不覆盖旧内容。
	a.qrTplName.Set("geo")
	a.scheduleQRTemplate()
	time.Sleep(260 * time.Millisecond)
	if a.qrErr.Peek() != "" || !strings.HasPrefix(a.qrIn.Peek(), "WIFI:") || len(a.history) != hist {
		t.Fatalf("empty geo template should be skipped: in=%q err=%q hist=%d", a.qrIn.Peek(), a.qrErr.Peek(), len(a.history))
	}
	a.qrLat.Set("39.9")
	a.qrLng.Set("116.4")
	a.scheduleQRTemplate()
	waitQR(t, done, func() bool {
		return a.qrIn.Peek() == "geo:39.9,116.4?q=39.9,116.4" && a.qrOut.Peek() != "" && a.qrPNGFor == "geo:39.9,116.4?q=39.9,116.4"
	})
	if a.qrErr.Peek() != "" || len(a.history) != hist {
		t.Fatalf("geo auto template: in=%q err=%q hist=%d", a.qrIn.Peek(), a.qrErr.Peek(), len(a.history))
	}
	geoContent := a.qrIn.Peek()

	// 显式「填入二维码内容」写一次历史。
	a.applyQRTemplate()
	if len(a.history) != hist+1 || a.qrIn.Peek() != geoContent || a.qrOut.Peek() == "" {
		t.Fatalf("explicit template apply: in=%q hist=%d->%d", a.qrIn.Peek(), hist, len(a.history))
	}

	// 反向解码自动识别：回填当前二维码 PNG 的 Base64，不写历史。
	b64 := base64.StdEncoding.EncodeToString(a.qrPNG)
	a.qrDecB64.Set(b64)
	a.scheduleQRDecode()
	waitQR(t, done, func() bool { return a.qrDecOut.Peek() != "" })
	if a.qrDecOut.Peek() != geoContent || a.qrDecErr.Peek() != "" || a.qrDecAutoPaused.Peek() || len(a.history) != hist+1 {
		t.Fatalf("auto decode: out=%q err=%q hist=%d want=%q", a.qrDecOut.Peek(), a.qrDecErr.Peek(), len(a.history), geoContent)
	}
	// 显式解码按钮写历史；自动刷新不追加。
	a.decodeQRFromText()
	if len(a.history) != hist+2 || a.qrDecOut.Peek() != geoContent {
		t.Fatalf("explicit decode: hist=%d->%d out=%q", hist+1, len(a.history), a.qrDecOut.Peek())
	}

	// 非法 Base64 报错清结果；恢复合法输入自动恢复且不写历史。
	a.qrDecB64.Set("!!!not-base64!!!")
	a.scheduleQRDecode()
	waitQR(t, done, func() bool { return a.qrDecErr.Peek() != "" })
	if a.qrDecOut.Peek() != "" || !strings.Contains(a.qrDecErr.Peek(), "无法解析图片") || len(a.history) != hist+2 {
		t.Fatalf("bad decode: err=%q out=%q hist=%d", a.qrDecErr.Peek(), a.qrDecOut.Peek(), len(a.history))
	}
	a.qrDecB64.Set(b64)
	a.scheduleQRDecode()
	waitQR(t, done, func() bool { return a.qrDecErr.Peek() == "" && a.qrDecOut.Peek() == geoContent })
	if len(a.history) != hist+2 {
		t.Fatalf("auto decode recovery wrote history: %d", len(a.history))
	}

	// >256 KiB Base64 暂停；缩小后自动恢复。
	a.qrDecB64.Set(strings.Repeat("A", qrDecAutoMaxBytes+1))
	a.scheduleQRDecode()
	if !a.qrDecAutoPaused.Peek() || a.qrDecOut.Peek() != "" || a.qrDecErr.Peek() != "" || len(a.history) != hist+2 {
		t.Fatalf("decode pause: paused=%v out=%d err=%q", a.qrDecAutoPaused.Peek(), len(a.qrDecOut.Peek()), a.qrDecErr.Peek())
	}
	a.qrDecB64.Set(b64)
	a.scheduleQRDecode()
	waitQR(t, done, func() bool { return a.qrDecOut.Peek() == geoContent && !a.qrDecAutoPaused.Peek() })

	// 用于生成二维码：回填主输入并立即生成 SVG / PNG，不写历史。
	a.qrIn.Set("temporary other content")
	a.useQRDecodedAsInput()
	if a.qrIn.Peek() != geoContent || a.qrOut.Peek() == "" || len(a.qrPNG) == 0 || a.qrPNGFor != geoContent || a.qrErr.Peek() != "" || len(a.history) != hist+2 {
		t.Fatalf("decode reuse: in=%q out=%d png=%d err=%q hist=%d", a.qrIn.Peek(), len(a.qrOut.Peek()), len(a.qrPNG), a.qrErr.Peek(), len(a.history))
	}

	// 解码区清空取消待执行任务并复位。
	a.qrDecB64.Set(b64)
	a.scheduleQRDecode()
	a.clearQRDecode()
	time.Sleep(260 * time.Millisecond)
	if a.qrDecB64.Peek() != "" || a.qrDecOut.Peek() != "" || a.qrDecErr.Peek() != "" || a.qrDecAutoPaused.Peek() {
		t.Fatalf("clearQRDecode leaked state: b64=%d out=%q err=%q", len(a.qrDecB64.Peek()), a.qrDecOut.Peek(), a.qrDecErr.Peek())
	}
}
