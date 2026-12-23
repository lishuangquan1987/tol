package ui

import (
	"strings"
	"testing"

	mgo "github.com/egoist/mygo/ui"

	"github.com/lishuangquan1987/tol/internal/i18n"
)

// 输入框高度不随内容变化：铺满页的带行号编辑器撑满所在区域，非铺满页的多行输入框按行数固定；
// 粘入远超行数的文本后框不再长高（内容在框内滚动），结果区不会被推到数屏之下。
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
	// 铺满页：编辑器撑满上半区，至少 10 行高。
	if empty.H < 10*20 {
		t.Fatalf("fill-page editor height %.1f DIP is too short", empty.H)
	}
	a.jsonIn.Set(strings.Repeat(`{"k":1},`+"\n", 300))
	tt.Frame()
	full, _ := tt.Find(label)
	if full.H > empty.H+1 {
		t.Fatalf("editor grew with content: empty %.1f → full %.1f DIP", empty.H, full.H)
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
