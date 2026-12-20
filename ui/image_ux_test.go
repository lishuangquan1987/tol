package ui

import (
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/lishuangquan1987/tol/internal/i18n"
	"github.com/lishuangquan1987/tol/internal/tools/imgx"
)

func newImageTestApp() *App {
	a := NewApp("ux-test")
	a.lang.Set(i18n.ZhHans)
	// 历史计数从 0 开始，不受同进程里先前测试写入的临时历史影响。
	a.history = nil
	a.historyRev.Set(a.historyRev.Peek() + 1)
	a.suppressHis = false
	return a
}

func waitImage(t *testing.T, done <-chan struct{}, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(4 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		select {
		case <-done:
		case <-time.After(15 * time.Millisecond):
		}
	}
	t.Fatal("image condition not reached within 4s")
}

func TestImageAutoMetaValidationPauseAndHistory(t *testing.T) {
	oldHook := postUIHook
	done := make(chan struct{}, 48)
	postUIHook = func(fn func()) {
		fn()
		done <- struct{}{}
	}
	defer func() { postUIHook = oldHook }()

	a := newImageTestApp()
	hist := len(a.history)
	a.setImageBytes(imgx.Sample(), "sample.png")
	waitImage(t, done, func() bool {
		return len(a.imgResult) > 0 && a.imgResW > 0 && a.imgResInfo.Peek() != ""
	})
	if a.imgErr.Peek() != "" || a.imgAutoPaused.Peek() || a.imgResFav || len(a.history) != hist {
		t.Fatalf("image auto initial: err=%q paused=%v fav=%v hist=%d->%d", a.imgErr.Peek(), a.imgAutoPaused.Peek(), a.imgResFav, hist, len(a.history))
	}
	if !strings.HasPrefix(a.imgInfo.Peek(), "原图：PNG · ") || !strings.Contains(a.imgInfo.Peek(), imageSizeText(a.imgOrigBytes)) {
		t.Fatalf("original info = %q", a.imgInfo.Peek())
	}
	resInfo := a.imgResInfo.Peek()
	if !strings.Contains(resInfo, "PNG · ") || !strings.Contains(resInfo, "×") || !(strings.Contains(resInfo, "较原图节省") || strings.Contains(resInfo, "较原图增大") || strings.Contains(resInfo, "与原图大小相同")) {
		t.Fatalf("result meta = %q", resInfo)
	}
	if a.imgResW != a.imgOrigW || a.imgResH != a.imgOrigH {
		t.Fatalf("default result should keep dimensions: %dx%d vs %dx%d", a.imgResW, a.imgResH, a.imgOrigW, a.imgOrigH)
	}

	// 输出 JPEG + 质量 50：自动重生成，扩展名 / 元信息切换，不写历史。
	a.imgFmt.Set(2)
	a.imgQuality.Set("50")
	a.scheduleImage()
	waitImage(t, done, func() bool {
		return a.imgResFmt == "JPEG" && len(a.imgResult) > 0 && a.imgResW > 0 && strings.Contains(a.imgResInfo.Peek(), "JPEG · ")
	})
	if a.imgResName != "output.jpg" || a.imgErr.Peek() != "" || len(a.history) != hist {
		t.Fatalf("image JPEG auto: name=%q err=%q hist=%d", a.imgResName, a.imgErr.Peek(), len(a.history))
	}

	// 最大宽度：等比缩到目标宽，元信息与实际尺寸一致。
	targetW := a.imgOrigW / 2
	if targetW < 20 {
		targetW = 20
	}
	a.imgMaxW.Set(strconv.Itoa(targetW))
	a.scheduleImage()
	waitImage(t, done, func() bool { return a.imgResW == targetW && strings.Contains(a.imgResInfo.Peek(), "×") })
	if a.imgResH >= a.imgOrigH || a.imgErr.Peek() != "" || len(a.history) != hist {
		t.Fatalf("image maxW auto: %dx%d err=%q hist=%d", a.imgResW, a.imgResH, a.imgErr.Peek(), len(a.history))
	}

	// 非法最大宽高：本地化错误并清旧结果 / 元信息；修正后自动恢复。
	for _, tc := range []struct {
		sig  interface{ Set(string) }
		val  string
		want string
	}{
		{a.imgMaxW, "-1", "最大宽度需为不小于 0 的整数（0 表示不限）"},
		{a.imgMaxH, "abc", "最大高度需为不小于 0 的整数（0 表示不限）"},
	} {
		tc.sig.Set(tc.val)
		a.scheduleImage()
		waitImage(t, done, func() bool { return strings.Contains(a.imgErr.Peek(), tc.want) })
		if !strings.Contains(a.imgErr.Peek(), tc.want) || len(a.imgResult) != 0 || a.imgResInfo.Peek() != "" || len(a.history) != hist {
			t.Fatalf("bad dimension %q: err=%q res=%d info=%q hist=%d", tc.val, a.imgErr.Peek(), len(a.imgResult), a.imgResInfo.Peek(), len(a.history))
		}
		if tc.sig == a.imgMaxW {
			a.imgMaxW.Set("0")
		} else {
			a.imgMaxH.Set("0")
		}
	}
	a.scheduleImage()
	waitImage(t, done, func() bool { return a.imgErr.Peek() == "" && len(a.imgResult) > 0 && a.imgResW > 0 })
	if len(a.history) != hist {
		t.Fatalf("dimension recovery wrote history: %d", len(a.history))
	}

	// JPEG 质量非法：报错并清结果；PNG 输出忽略质量值；切回 JPEG 时同一非法值生效。
	a.imgQuality.Set("0")
	a.scheduleImage()
	waitImage(t, done, func() bool { return a.imgErr.Peek() != "" })
	if !strings.Contains(a.imgErr.Peek(), "JPEG 质量需为 1–100 的整数") || len(a.imgResult) != 0 || a.imgResInfo.Peek() != "" || len(a.history) != hist {
		t.Fatalf("bad quality: err=%q res=%d info=%q", a.imgErr.Peek(), len(a.imgResult), a.imgResInfo.Peek())
	}
	a.imgQuality.Set("82")
	a.scheduleImage()
	waitImage(t, done, func() bool { return a.imgErr.Peek() == "" && len(a.imgResult) > 0 })
	a.imgFmt.Set(1)
	a.imgQuality.Set("abc")
	a.scheduleImage()
	waitImage(t, done, func() bool { return a.imgErr.Peek() == "" && a.imgResFmt == "PNG" && len(a.imgResult) > 0 })
	if len(a.history) != hist {
		t.Fatalf("PNG with invalid quality wrote history: %d", len(a.history))
	}
	a.imgFmt.Set(2)
	a.scheduleImage()
	waitImage(t, done, func() bool { return strings.Contains(a.imgErr.Peek(), "JPEG 质量需为 1–100 的整数") })
	if len(a.imgResult) != 0 || a.imgResInfo.Peek() != "" {
		t.Fatalf("JPEG invalid quality should clear result")
	}
	a.imgQuality.Set("82")
	a.scheduleImage()
	waitImage(t, done, func() bool { return a.imgErr.Peek() == "" && a.imgResFmt == "JPEG" && len(a.imgResult) > 0 })

	// 显式处理写一次历史；后续自动刷新不追加。
	a.imgFmt.Set(0)
	a.imgQuality.Set("82")
	a.imgMaxW.Set("0")
	a.imgMaxH.Set("0")
	a.runImage("process")
	explicitRev := a.imgRev.Peek()
	if len(a.history) != hist+1 || len(a.imgResult) == 0 || a.imgErr.Peek() != "" {
		t.Fatalf("explicit process: hist=%d->%d err=%q", hist, len(a.history), a.imgErr.Peek())
	}
	a.imgFmt.Set(1)
	a.scheduleImage()
	waitImage(t, done, func() bool { return a.imgRev.Peek() > explicitRev && len(a.imgResult) > 0 && a.imgResFmt == "PNG" })
	if len(a.history) != hist+1 {
		t.Fatalf("image auto after explicit wrote history: %d", len(a.history))
	}

	// favicon：显式生成 ICO + 历史；之后参数自动刷新回到普通处理结果、不追加历史。
	a.runImage("favicon")
	if len(a.history) != hist+2 || !a.imgResFav || a.imgResFmt != "ICO" || a.imgResName != "favicon.ico" || len(a.imgResult) == 0 || !strings.HasPrefix(a.imgResInfo.Peek(), "ICO · ") || strings.Contains(a.imgResInfo.Peek(), "×") {
		t.Fatalf("favicon: hist=%d->%d fav=%v fmt=%q name=%q info=%q", hist+1, len(a.history), a.imgResFav, a.imgResFmt, a.imgResName, a.imgResInfo.Peek())
	}
	a.imgFmt.Set(1)
	a.scheduleImage()
	waitImage(t, done, func() bool {
		return !a.imgResFav && a.imgResFmt == "PNG" && len(a.imgResult) > 0 && strings.Contains(a.imgResInfo.Peek(), "×")
	})
	if len(a.history) != hist+2 {
		t.Fatalf("auto after favicon wrote history: %d", len(a.history))
	}

	// >8 MiB 暂停自动处理并清旧结果；换回示例后自动恢复。
	a.imgBytes = make([]byte, imageAutoMaxBytes+1)
	a.imgOrigW, a.imgOrigH = 100, 100
	a.scheduleImage()
	if !a.imgAutoPaused.Peek() || len(a.imgResult) != 0 || a.imgResInfo.Peek() != "" || a.imgErr.Peek() != "" || len(a.history) != hist+2 {
		t.Fatalf("byte pause: paused=%v res=%d info=%q err=%q", a.imgAutoPaused.Peek(), len(a.imgResult), a.imgResInfo.Peek(), a.imgErr.Peek())
	}
	a.setImageBytes(imgx.Sample(), "sample.png")
	waitImage(t, done, func() bool { return !a.imgAutoPaused.Peek() && len(a.imgResult) > 0 && a.imgResW > 0 })
	// >1600 万像素暂停；再换回示例恢复。
	a.imgBytes = imgx.Sample()
	a.imgOrigW, a.imgOrigH = 6000, 4000
	a.scheduleImage()
	if !a.imgAutoPaused.Peek() || len(a.imgResult) != 0 || a.imgResInfo.Peek() != "" || len(a.history) != hist+2 {
		t.Fatalf("pixel pause: paused=%v res=%d info=%q", a.imgAutoPaused.Peek(), len(a.imgResult), a.imgResInfo.Peek())
	}
	a.setImageBytes(imgx.Sample(), "sample.png")
	waitImage(t, done, func() bool { return !a.imgAutoPaused.Peek() && len(a.imgResult) > 0 && a.imgResW > 0 })

	// 移除图片：取消待执行自动任务并复位全部状态（保留输出选项）。
	a.scheduleImage()
	a.clearImage()
	time.Sleep(320 * time.Millisecond)
	if a.imgBytes != nil || a.imgName != "" || a.imgResult != nil || a.imgInfo.Peek() != "" || a.imgResInfo.Peek() != "" || a.imgErr.Peek() != "" || a.imgAutoPaused.Peek() || a.imgOrigBytes != 0 || a.imgResW != 0 {
		t.Fatalf("clearImage leaked state: bytes=%d name=%q res=%d info=%q resInfo=%q err=%q", len(a.imgBytes), a.imgName, len(a.imgResult), a.imgInfo.Peek(), a.imgResInfo.Peek(), a.imgErr.Peek())
	}
	if len(a.history) != hist+2 {
		t.Fatalf("clearImage changed history: %d", len(a.history))
	}

	// 示例按钮走同一 setImageBytes → 自动处理路径，不写历史。
	a.loadImageSample()
	waitImage(t, done, func() bool { return len(a.imgResult) > 0 && a.imgResW > 0 })
	if len(a.history) != hist+2 || a.imgName != "sample.png" || a.imgErr.Peek() != "" {
		t.Fatalf("loadImageSample: hist=%d err=%q name=%q", len(a.history), a.imgErr.Peek(), a.imgName)
	}
}

func TestImageSizeText(t *testing.T) {
	cases := map[int]string{
		0:          "0 B",
		1023:       "1023 B",
		1024:       "1.0 KB",
		1536:       "1.5 KB",
		1048576:    "1.0 MB",
		5 << 20:    "5.0 MB",
		1073741824: "1.0 GB",
	}
	for n, want := range cases {
		if got := imageSizeText(n); got != want {
			t.Errorf("imageSizeText(%d) = %q, want %q", n, got, want)
		}
	}
}
