//go:build !js

package ui

import (
	"strings"
	"testing"

	mgo "github.com/egoist/mygo/ui"

	"github.com/lishuangquan1987/tol/internal/i18n"
)

// TestShotToolbarShowsLabeledPrimaryActions 锁定工具栏改版后的信息层级：
// 复制 / 保存为显式文字按钮（不再是难辨认的小图标），并采用新版宽度。
func TestShotToolbarShowsLabeledPrimaryActions(t *testing.T) {
	setupTempHomeAppData(t)
	a := NewApp("ux-test")
	a.lang.Set(i18n.ZhHans)
	ed := newTestShotEditor(1920, 1080, 1920, 1080)
	ed.app = a
	ed.bm = mgo.NewBitmap(ed.img)
	ed.text.Set("")
	ed.detectRev = mgo.NewSignal(0)
	ed.hasSel = true
	ed.sel = [4]float64{300, 240, 1200, 800}
	ed.refreshBar()
	if ed.barW != shotBarWidth {
		t.Fatalf("toolbar width = %v, want %d", ed.barW, shotBarWidth)
	}
	tt := mgo.NewTester(ed.view, 1920, 1080)
	defer tt.Close()
	tt.Frame()
	texts := strings.Join(tt.Texts(), " | ")
	if !strings.Contains(texts, "复制") || !strings.Contains(texts, "保存") {
		t.Fatalf("toolbar primary action labels missing: %s", texts)
	}
}
