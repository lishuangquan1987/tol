//go:build !js && !windows

package platform

import (
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"testing"
)

func TestParseXWindowIDs(t *testing.T) {
	out := "101\n 102 \nnot-a-window\n0\n-5\n102\n103\r\n"
	got := parseXWindowIDs(out)
	want := []int{101, 102, 103}
	if len(got) != len(want) {
		t.Fatalf("parseXWindowIDs = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("parseXWindowIDs = %v, want %v", got, want)
		}
	}
	if len(parseXWindowIDs("")) != 0 {
		t.Fatal("empty output should yield no ids")
	}
}

func TestParseXdotoolGeometry(t *testing.T) {
	// xdotool getwindowgeometry --shell 的真实输出形状（含负多屏坐标）。
	out := "WINDOW=12345\nX=-100\nY=250\nWIDTH=800\nHEIGHT=600\nSCREEN=0\n"
	got, ok := parseXdotoolGeometry(out)
	if !ok {
		t.Fatal("valid geometry not parsed")
	}
	want := Rect{X: -100, Y: 250, W: 800, H: 600}
	if got != want {
		t.Fatalf("geometry = %+v, want %+v", got, want)
	}
	for _, bad := range []string{
		"",
		"WINDOW=1\nX=0\nY=0\nWIDTH=0\nHEIGHT=10\n",
		"WINDOW=1\nX=0\nY=0\nWIDTH=10\n",
		"X=abc\nY=0\nWIDTH=10\nHEIGHT=10\n",
	} {
		if _, ok := parseXdotoolGeometry(bad); ok {
			t.Errorf("invalid geometry %q should fail", bad)
		}
	}
}

func TestParseXdotoolPid(t *testing.T) {
	if pid, ok := parseXdotoolPid("12345\n"); !ok || pid != 12345 {
		t.Fatalf("pid = %d, %v; want 12345", pid, ok)
	}
	for _, bad := range []string{"", "abc", "0", "-3", "12\n34"} {
		if _, ok := parseXdotoolPid(bad); ok {
			t.Errorf("pid %q should fail", bad)
		}
	}
}

func TestPickXWindowAtPoint(t *testing.T) {
	wins := []xWindow{
		{id: 1, rect: Rect{X: 0, Y: 0, W: 1000, H: 800}, pid: 100, name: "parent"},
		{id: 2, rect: Rect{X: 100, Y: 100, W: 300, H: 200}, pid: 200, name: "target"},
		{id: 3, rect: Rect{X: 0, Y: 0, W: 1000, H: 800}, pid: 300, name: "sibling-parent"},
		{id: 4, rect: Rect{X: 0, Y: 0, W: 1000, H: 800}, pid: 999, name: "own-overlay"},
		{id: 5, rect: Rect{X: 120, Y: 120, W: 6, H: 6}, pid: 200, name: "tiny-fragment"},
	}
	// 命中 target（排除自身 PID 覆盖层、且面积最小、碎片不算）。
	best, ok := pickXWindowAtPoint(wins, 150, 150, 999)
	if !ok || best.id != 2 || best.name != "target" {
		t.Fatalf("pick(150,150) = %+v, %v; want target id 2", best, ok)
	}
	// 点在嵌套窗口之外但仍在父窗口内：剩余两个同面积父窗口，第一个胜出。
	best, ok = pickXWindowAtPoint(wins, 500, 500, 999)
	if !ok || best.id != 1 {
		t.Fatalf("pick(500,500) = %+v, %v; want first parent id 1", best, ok)
	}
	// 只有自身覆盖层包含该点 → 不选择自己。
	ownOnly := []xWindow{{id: 4, rect: Rect{X: 0, Y: 0, W: 1000, H: 800}, pid: 999, name: "own-overlay"}}
	if _, ok := pickXWindowAtPoint(ownOnly, 500, 500, 999); ok {
		t.Fatal("own-process overlay must be excluded")
	}
	// PID 未知的窗口不能确认非自身，跳过。
	unknownPID := []xWindow{{id: 7, rect: Rect{X: 0, Y: 0, W: 100, H: 100}, pid: 0, name: "unknown"}}
	if _, ok := pickXWindowAtPoint(unknownPID, 10, 10, 999); ok {
		t.Fatal("window with unknown pid should be skipped")
	}
	// 点在所有窗口外。
	if _, ok := pickXWindowAtPoint(wins[:3], 5000, 5000, 999); ok {
		t.Fatal("point outside all windows should not match")
	}
}

// TestLinuxWindowAtPointWithFakeXdotool 在 Linux 上用 PATH 里的假 xdotool 脚本
// 端到端验证真实子命令接线（search / getwindowgeometry / getwindowpid /
// getwindowname），并验证排除自身 PID 覆盖层（脚本用 $PPID 模拟 TOL 进程）。
func TestLinuxWindowAtPointWithFakeXdotool(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("fake xdotool integration test only runs on Linux")
	}
	dir := t.TempDir()
	script := `#!/bin/sh
case "$1" in
search)
  printf '101\n102\n103\n'
  ;;
getwindowgeometry)
  case "$3" in
    101) printf 'WINDOW=101\nX=0\nY=0\nWIDTH=1000\nHEIGHT=800\nSCREEN=0\n' ;;
    102) printf 'WINDOW=102\nX=100\nY=100\nWIDTH=300\nHEIGHT=200\nSCREEN=0\n' ;;
    103) printf 'WINDOW=103\nX=0\nY=0\nWIDTH=1000\nHEIGHT=800\nSCREEN=0\n' ;;
    *) exit 1 ;;
  esac
  ;;
getwindowpid)
  case "$2" in
    101) echo 111 ;;
    102) echo 222 ;;
    103) echo "${FAKE_XDOTOOL_SELF_PID:-0}" ;;
    *) exit 1 ;;
  esac
  ;;
getwindowname)
  case "$2" in
    101) echo parent ;;
    102) echo target ;;
    103) echo overlay ;;
  esac
  ;;
*)
  exit 1
  ;;
esac
`
	xdotoolPath := filepath.Join(dir, "xdotool")
	if err := os.WriteFile(xdotoolPath, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("DISPLAY", ":99")
	t.Setenv("FAKE_XDOTOOL_SELF_PID", strconv.Itoa(os.Getpid()))
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	if !linuxWindowProbeAvailable() {
		t.Fatal("linuxWindowProbeAvailable should be true with DISPLAY and xdotool on PATH")
	}
	// (150,150) 同时落在 parent / target / 自身覆盖层内 → 选最小且非自身的 target。
	rect, name, ok := ControlRectAtPoint(150, 150)
	if !ok {
		t.Fatal("linuxWindowAtPoint failed with fake xdotool")
	}
	want := Rect{X: 100, Y: 100, W: 300, H: 200}
	if rect != want || name != "target" {
		t.Fatalf("probe = %+v %q, want %+v target", rect, name, want)
	}
	// (50,50) 只在 parent 与自身覆盖层内 → 排除自身覆盖层后返回 parent。
	rect, name, ok = ControlRectAtPoint(50, 50)
	if !ok || rect != (Rect{X: 0, Y: 0, W: 1000, H: 800}) || name != "parent" {
		t.Fatalf("probe(50,50) = %+v %q %v, want parent", rect, name, ok)
	}
	// 点在所有窗口外 → false（调用方回退整窗）。
	if _, _, ok := ControlRectAtPoint(5000, 5000); ok {
		t.Fatal("point outside all fake windows should return false")
	}
}

// TestLinuxWindowProbeNoDisplay 无 DISPLAY（Wayland-only 会话）时不得调用
// xdotool，直接返回 false。
func TestLinuxWindowProbeNoDisplay(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("Linux only")
	}
	t.Setenv("DISPLAY", "")
	if linuxWindowProbeAvailable() {
		t.Fatal("DISPLAY empty should mean probe unavailable")
	}
	if _, _, ok := linuxWindowAtPoint(10, 10); ok {
		t.Fatal("linuxWindowAtPoint must return false without DISPLAY")
	}
	// 空白 DISPLAY 同样视为不可用。
	t.Setenv("DISPLAY", "   ")
	if linuxWindowProbeAvailable() {
		t.Fatal("blank DISPLAY should mean probe unavailable")
	}
}
