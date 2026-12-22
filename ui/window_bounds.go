//go:build !js

package ui

import (
	"strconv"
	"strings"
	"time"

	mygo "github.com/egoist/mygo"

	"github.com/lishuangquan1987/tol/internal/platform"
)

// windowBoundsKey 记住窗口位置 / 大小 / 最大化状态（与 DevToys / 系统应用的习惯一致）：
// 启动时恢复；移动 / 缩放后防抖保存；最小化（含隐藏到托盘）时不保存——Windows 上
// 最小化窗口的坐标是 -32000，存下来下次就会开到屏幕外。
const windowBoundsKey = "window.bounds.v1"

// windowMinWidth / windowMinHeight 与 cmd/tol/main.go 的窗口最小尺寸一致。
const (
	windowMinWidth  = 960
	windowMinHeight = 640
)

type windowBounds struct {
	X, Y, W, H int
	Maximized  bool
}

// parseWindowBounds 解析 "x,y,w,h,max"；任一字段非法或尺寸小于最小值时视为无效。
func parseWindowBounds(v string) (windowBounds, bool) {
	parts := strings.Split(strings.TrimSpace(v), ",")
	if len(parts) != 5 {
		return windowBounds{}, false
	}
	var n [4]int
	for i := 0; i < 4; i++ {
		x, err := strconv.Atoi(strings.TrimSpace(parts[i]))
		if err != nil {
			return windowBounds{}, false
		}
		n[i] = x
	}
	if n[2] < windowMinWidth || n[3] < windowMinHeight {
		return windowBounds{}, false
	}
	return windowBounds{X: n[0], Y: n[1], W: n[2], H: n[3], Maximized: strings.TrimSpace(parts[4]) == "1"}, true
}

func encodeWindowBounds(b windowBounds) string {
	m := "0"
	if b.Maximized {
		m = "1"
	}
	return strconv.Itoa(b.X) + "," + strconv.Itoa(b.Y) + "," + strconv.Itoa(b.W) + "," + strconv.Itoa(b.H) + "," + m
}

// boundsTitleVisible 报告窗口左上角附近（标题栏区域）是否落在某个显示器的工作区内：
// 显示器布局变了（拔掉外接屏、改分辨率）时，保存的坐标可能已经指向屏幕外，这时宁可
// 用默认位置也不要把窗口开到看不见的地方。
func boundsTitleVisible(b windowBounds, workArea mygo.Rectangle) bool {
	if workArea.Width <= 0 || workArea.Height <= 0 {
		return true // 拿不到工作区信息时不做判断
	}
	px, py := b.X+60, b.Y+60
	return px >= workArea.X && px < workArea.X+workArea.Width && py >= workArea.Y && py < workArea.Y+workArea.Height
}

// restoreWindowBounds 在窗口创建后恢复上次的窗口状态。
func (a *App) restoreWindowBounds() {
	if a.mainWin == nil {
		return
	}
	v, ok := platform.StoreGet(windowBoundsKey)
	if !ok {
		return
	}
	b, ok := parseWindowBounds(v)
	if !ok {
		return
	}
	disp := mygo.Screen.DisplayNearestPoint(mygo.Point{X: b.X + 60, Y: b.Y + 60})
	if !boundsTitleVisible(b, disp.WorkArea) {
		return
	}
	if b.Maximized {
		a.mainWin.Maximize()
		return
	}
	a.mainWin.SetBounds(mygo.Rectangle{X: b.X, Y: b.Y, Width: b.W, Height: b.H})
}

// trackWindowBounds 在移动 / 缩放后防抖保存窗口状态（300 ms）。
func (a *App) trackWindowBounds() {
	if a.mainWin == nil {
		return
	}
	var timer *time.Timer
	save := func() {
		win := a.mainWin
		if win == nil || win.IsMinimized() {
			return
		}
		r := win.Bounds()
		_ = platform.StoreSet(windowBoundsKey, encodeWindowBounds(windowBounds{X: r.X, Y: r.Y, W: r.Width, H: r.Height, Maximized: win.IsMaximized()}))
	}
	schedule := func() {
		if timer != nil {
			timer.Stop()
		}
		timer = time.AfterFunc(300*time.Millisecond, func() { a.postUI(save) })
	}
	a.mainWin.OnResize(schedule)
	a.mainWin.OnMove(schedule)
}
