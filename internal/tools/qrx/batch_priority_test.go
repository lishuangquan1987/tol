package qrx

import (
	"fmt"
	"testing"
)

func TestFixBBatchZIPStyledErrorPriority(t *testing.T) {
	// 优先级必须与旧实现一致：批量行校验（空 / 超 500 / 非法 UTF-8）先于颜色校验，
	// 颜色先于 Logo 解码；不能因为颜色非法而抢先报 err.qr.color。

	// 1) 空行 + 非法颜色 → err.qr.empty（旧行为）。
	_, err := BatchZIPStyled([]string{" ", "\t"}, "M", 100, nil, "bad", "#ffffff")
	fixBQRKey(t, err, "err.qr.empty")

	// 2) 501 行 + 非法颜色 → err.qr.batch_limit（旧行为）。
	lines := make([]string, 501)
	for i := range lines {
		lines[i] = fmt.Sprintf("item-%d", i)
	}
	_, err = BatchZIPStyled(lines, "M", 100, nil, "bad", "#ffffff")
	fixBQRKey(t, err, "err.qr.batch_limit")

	// 3) 非法 UTF-8 + 非法颜色 → err.qr.encode（旧行为）。
	_, err = BatchZIPStyled([]string{"ok", "\xff\xfe"}, "M", 100, nil, "bad", "#ffffff")
	fixBQRKey(t, err, "err.qr.encode")

	// 4) 合法非空行 + 非法颜色 → 仍报 err.qr.color（背景色非法同理）。
	_, err = BatchZIPStyled([]string{"ok"}, "M", 100, nil, "bad", "#ffffff")
	fixBQRKey(t, err, "err.qr.color")
	_, err = BatchZIPStyled([]string{"ok"}, "M", 100, nil, "#000000", "bad")
	fixBQRKey(t, err, "err.qr.color")

	// 5) 合法行 + 合法颜色 + 坏 Logo → Logo 错误（颜色校验之后才解码 Logo）。
	_, err = BatchZIPStyled([]string{"ok"}, "M", 100, []byte("not image"), "#000000", "#ffffff")
	fixBQRKey(t, err, "err.qr.logo_decode")

	// 6) 合法输入仍成功；无 Logo 批量同样保持行校验优先级。
	if data, err := BatchZIPStyled([]string{"ok", "two"}, "M", 100, nil, "#000000", "#ffffff"); err != nil || len(data) == 0 {
		t.Fatalf("valid styled batch failed: len=%d err=%v", len(data), err)
	}
	_, err = BatchZIP([]string{" "}, "M", 100, nil)
	fixBQRKey(t, err, "err.qr.empty")
	_, err = BatchZIP(lines, "M", 100, nil)
	fixBQRKey(t, err, "err.qr.batch_limit")
	_, err = BatchZIP([]string{"ok", "\xff\xfe"}, "M", 100, nil)
	fixBQRKey(t, err, "err.qr.encode")
}
