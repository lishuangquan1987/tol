//go:build !js

package ui

import (
	"testing"

	mygo "github.com/egoist/mygo"
)

// 窗口状态的存取与「标题栏是否还看得见」的判断。
func TestWindowBoundsParseEncodeAndVisibility(t *testing.T) {
	b := windowBounds{X: 10, Y: 20, W: 1200, H: 840, Maximized: true}
	back, ok := parseWindowBounds(encodeWindowBounds(b))
	if !ok || back != b {
		t.Fatalf("round trip = %+v ok=%v", back, ok)
	}
	for _, bad := range []string{"", "1,2,3", "a,0,1200,840,0", "0,0,800,600,0", "0,0,1200,840"} {
		if _, ok := parseWindowBounds(bad); ok {
			t.Errorf("%q should be invalid", bad)
		}
	}
	// 标题栏落在外接屏原来的位置、现在那块屏已拔掉：放弃恢复。
	off := windowBounds{X: 2500, Y: 100, W: 1200, H: 840}
	if boundsTitleVisible(off, mygo.Rectangle{X: 0, Y: 0, Width: 1920, Height: 1040}) {
		t.Fatal("window off every display must not be restored")
	}
	on := windowBounds{X: 1800, Y: 900, W: 1200, H: 840}
	if !boundsTitleVisible(on, mygo.Rectangle{X: 0, Y: 0, Width: 1920, Height: 1040}) {
		t.Fatal("window with its title bar on screen should be restored even if it hangs over the edge")
	}
	// 拿不到工作区信息时不误判。
	if !boundsTitleVisible(off, mygo.Rectangle{}) {
		t.Fatal("unknown work area must not block restoring")
	}
}
