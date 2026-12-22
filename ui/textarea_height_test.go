package ui

import (
	"strings"
	"testing"

	mgo "github.com/egoist/mygo/ui"

	"github.com/lishuangquan1987/tol/internal/i18n"
)

// 多行输入框高度按行数固定：粘入远超行数的文本后框不再长高（内容在框内滚动），
// 结果区与复制按钮不会被推到数屏之下。
func TestTextAreaHeightStaysFixedWithLongContent(t *testing.T) {
	a := NewApp("ux-test")
	a.lang.Set(i18n.ZhHans)
	a.dark.Set(false)
	a.selected.Set("json")
	tt := mgo.NewTester(a.View, 1440, 1000)
	defer tt.Close()
	tt.Frame()
	label := i18n.T(i18n.ZhHans, "json.aria")
	empty, ok := tt.Find(label)
	if !ok {
		t.Fatalf("json input not found by aria label %q", label)
	}
	// 桌面端 JSON 输入为 10 行：高度应落在约 10 行的范围内（行高 1.7rem ≈ 24 DIP）。
	if empty.H < 8*20 || empty.H > 11*30 {
		t.Fatalf("empty textarea height %.1f DIP is not about 10 lines", empty.H)
	}
	a.jsonIn.Set(strings.Repeat(`{"k":1},`+"\n", 300))
	tt.Frame()
	full, _ := tt.Find(label)
	if full.H > empty.H+1 {
		t.Fatalf("textarea grew with content: empty %.1f → full %.1f DIP", empty.H, full.H)
	}

	// 首页（8 行）与移动端单栏（6 行）同样固定，且行数不同高度不同。
	a.selected.Set(pageHome)
	tt.Resize(390, 844)
	tt.Frame()
	home, _ := tt.Find(i18n.T(i18n.ZhHans, "home.aria"))
	if home.H <= 0 || home.H >= empty.H {
		t.Fatalf("mobile home textarea height %.1f DIP should be positive and below the desktop 10-line input %.1f", home.H, empty.H)
	}
	a.homeIn.Set(strings.Repeat("line\n", 200))
	tt.Frame()
	homeFull, _ := tt.Find(i18n.T(i18n.ZhHans, "home.aria"))
	if homeFull.H > home.H+1 {
		t.Fatalf("mobile textarea grew with content: %.1f → %.1f DIP", home.H, homeFull.H)
	}
}
