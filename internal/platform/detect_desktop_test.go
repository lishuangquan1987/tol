//go:build !js && !windows

package platform

import (
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"testing"
	"time"
)

// setupFakeXdotool 在 PATH 前面放一个假 xdotool 脚本，并设置确定性的 X11 环境
// （清掉 Wayland 变量，避免测试机自身处于 Wayland 会话时误判）。
func setupFakeXdotool(t *testing.T, script string) {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "xdotool"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("DISPLAY", ":99")
	t.Setenv("WAYLAND_DISPLAY", "")
	t.Setenv("XDG_SESSION_TYPE", "x11")
	// 假脚本用该变量模拟 TOL 自身进程 PID（不依赖 shell 的 $PPID）。
	t.Setenv("FAKE_XDOTOOL_SELF_PID", strconv.Itoa(os.Getpid()))
}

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

func TestIsOwnXWindowTitle(t *testing.T) {
	for _, title := range []string{
		"TOL Screenshot",
		"TOL Pin",
		"TOL · 程序员日常工具箱",
		"TOL · A daily toolbox for developers",
	} {
		if !isOwnXWindowTitle(title) {
			t.Errorf("isOwnXWindowTitle(%q) = false, want true (TOL own window)", title)
		}
	}
	for _, title := range []string{"", "TOL Editor", "Some TOL Screenshot viewer", "tOl screenshot", "TOL"} {
		if isOwnXWindowTitle(title) {
			t.Errorf("isOwnXWindowTitle(%q) = true, want false", title)
		}
	}
}

// TestPickXWindowAtPointStackingOrder 按 xdotool search 的输出顺序（自底向上）
// 验证：选最顶层包含点且非自身的窗口，不按面积；同面积重叠选顶层；自身覆盖层
// 用 PID / 自身窗口 ID / 标题排除；未知 PID 的合法窗口不被丢弃。
func TestPickXWindowAtPointStackingOrder(t *testing.T) {
	// 1) 后台窗口更小（80×80），顶层窗口更大（300×200）并覆盖它：必须选顶层大窗口。
	wins := []xWindow{
		{id: 1, rect: Rect{X: 100, Y: 100, W: 80, H: 80}, pid: 100, name: "small-background"},
		{id: 2, rect: Rect{X: 100, Y: 100, W: 300, H: 200}, pid: 200, name: "large-foreground"},
	}
	best, ok := pickXWindowAtPoint(wins, 120, 120, 999, nil)
	if !ok || best.id != 2 || best.name != "large-foreground" {
		t.Fatalf("small background under large foreground: pick = %+v, %v; want topmost id 2", best, ok)
	}

	// 2) 同面积重叠：列表最后（stacking 顶层）胜出，不是第一个。
	same := []xWindow{
		{id: 10, rect: Rect{X: 0, Y: 0, W: 400, H: 300}, pid: 100, name: "bottom"},
		{id: 11, rect: Rect{X: 0, Y: 0, W: 400, H: 300}, pid: 200, name: "top"},
	}
	best, ok = pickXWindowAtPoint(same, 50, 50, 999, nil)
	if !ok || best.id != 11 || best.name != "top" {
		t.Fatalf("equal-size overlap: pick = %+v, %v; want topmost id 11", best, ok)
	}

	// 3) 自身覆盖层在顶层（PID == self）：跳过它，仍选下方最顶层非自身窗口（不是最小）。
	overlapped := []xWindow{
		{id: 1, rect: Rect{X: 100, Y: 100, W: 80, H: 80}, pid: 100, name: "small-background"},
		{id: 2, rect: Rect{X: 100, Y: 100, W: 300, H: 200}, pid: 200, name: "large-foreground"},
		{id: 3, rect: Rect{X: 0, Y: 0, W: 1000, H: 800}, pid: 999, name: "own-overlay"},
	}
	best, ok = pickXWindowAtPoint(overlapped, 120, 120, 999, nil)
	if !ok || best.id != 2 {
		t.Fatalf("own overlay on top: pick = %+v, %v; want topmost non-self id 2", best, ok)
	}

	// 4) 自身覆盖层缺 _NET_WM_PID（pid=0）：按标题排除，不能选自身。
	ownTitle := []xWindow{
		{id: 1, rect: Rect{X: 0, Y: 0, W: 100, H: 100}, pid: 100, name: "app"},
		{id: 2, rect: Rect{X: 0, Y: 0, W: 100, H: 100}, pid: 0, name: "TOL Screenshot"},
	}
	best, ok = pickXWindowAtPoint(ownTitle, 10, 10, 999, nil)
	if !ok || best.id != 1 {
		t.Fatalf("own overlay without pid (title fallback): pick = %+v, %v; want app id 1", best, ok)
	}

	// 5) 未知 PID 的合法顶层窗口不被丢弃：应选它而不是下层已知 PID 窗口。
	unknownPID := []xWindow{
		{id: 1, rect: Rect{X: 0, Y: 0, W: 100, H: 100}, pid: 100, name: "known-below"},
		{id: 2, rect: Rect{X: 10, Y: 10, W: 50, H: 50}, pid: 0, name: "legit-no-pid"},
	}
	best, ok = pickXWindowAtPoint(unknownPID, 20, 20, 999, nil)
	if !ok || best.id != 2 || best.name != "legit-no-pid" {
		t.Fatalf("unknown pid topmost: pick = %+v, %v; want legit-no-pid id 2", best, ok)
	}

	// 6) 自身窗口 ID 集合排除（PID 未知且标题无法识别时仍能识别自身）。
	if _, ok := pickXWindowAtPoint(
		[]xWindow{{id: 5, rect: Rect{X: 0, Y: 0, W: 100, H: 100}, pid: 0, name: "renamed"}},
		10, 10, 999, map[int]bool{5: true},
	); ok {
		t.Fatal("own window id set must be excluded even with unknown pid/title")
	}

	// 7) 碎片（< minXWindowSide）不命中。
	if _, ok := pickXWindowAtPoint(
		[]xWindow{{id: 7, rect: Rect{X: 10, Y: 10, W: 6, H: 6}, pid: 200, name: "fragment"}},
		12, 12, 999, nil,
	); ok {
		t.Fatal("tiny fragment should not be selected")
	}

	// 8) 点在所有窗口外 → false。
	if _, ok := pickXWindowAtPoint(same, 500, 500, 999, nil); ok {
		t.Fatal("point outside all windows should not match")
	}
}

// TestLinuxWindowAtPointWithFakeXdotool 在 Linux 上用 PATH 里的假 xdotool 脚本
// 端到端验证真实子命令接线（search / getwindowgeometry / getwindowpid /
// getwindowname）与 stacking order 选择：
//   - 100: 后台小窗口（60×60，包含点）
//   - 101: 后台中等窗口，缺 _NET_WM_PID（getwindowpid 失败）
//   - 102: 目标窗口（300×200，位于 100/101 之上）
//   - 103: TOL 自身覆盖层（最顶层，缺 _NET_WM_PID，只能靠标题排除）
//
// search 输出顺序自底向上：100 → 101 → 102 → 103。
func TestLinuxWindowAtPointWithFakeXdotool(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("fake xdotool integration test only runs on Linux")
	}
	script := `#!/bin/sh
case "$1" in
search)
  case "$3" in
    --pid) : ;;
    *) printf '100\n101\n102\n103\n' ;;
  esac
  ;;
getwindowgeometry)
  case "$3" in
    100) printf 'WINDOW=100\nX=130\nY=130\nWIDTH=60\nHEIGHT=60\nSCREEN=0\n' ;;
    101) printf 'WINDOW=101\nX=300\nY=250\nWIDTH=150\nHEIGHT=100\nSCREEN=0\n' ;;
    102) printf 'WINDOW=102\nX=100\nY=100\nWIDTH=300\nHEIGHT=200\nSCREEN=0\n' ;;
    103) printf 'WINDOW=103\nX=0\nY=0\nWIDTH=1000\nHEIGHT=800\nSCREEN=0\n' ;;
    *) exit 1 ;;
  esac
  ;;
getwindowpid)
  case "$2" in
    100) echo 111 ;;
    101) exit 1 ;;
    102) echo 222 ;;
    103) exit 1 ;;
    *) exit 1 ;;
  esac
  ;;
getwindowname)
  case "$2" in
    100) echo small-under ;;
    101) echo no-pid-window ;;
    102) echo target ;;
    103) echo 'TOL Screenshot' ;;
  esac
  ;;
*)
  exit 1
  ;;
esac
`
	setupFakeXdotool(t, script)
	if !linuxWindowProbeAvailable() {
		t.Fatal("linuxWindowProbeAvailable should be true with DISPLAY + xdotool on X11")
	}
	// (150,150) 落在小后台窗口 100、目标 102、自身覆盖层 103 内。
	// 必须返回 stacking 最顶层的非自身窗口 target（300×200），而不是更小的 100。
	rect, name, ok := ControlRectAtPoint(150, 150)
	if !ok {
		t.Fatal("linuxWindowAtPoint failed with fake xdotool")
	}
	want := Rect{X: 100, Y: 100, W: 300, H: 200}
	if rect != want || name != "target" {
		t.Fatalf("probe(150,150) = %+v %q, want +%v %q (topmost, not smaller background)", rect, name, want, "target")
	}
	// (135,135) 同样在 100 与 102/103 内：仍选顶层 target，不选 60×60 后台小窗。
	rect, name, ok = ControlRectAtPoint(135, 135)
	if !ok || rect != want || name != "target" {
		t.Fatalf("probe(135,135) = %+v %q %v, want topmost target", rect, name, ok)
	}
	// (380,300) 在自身覆盖层 103 与缺 PID 的合法窗口 101 内（不在 102 内）：
	// 103 靠标题排除；101 的 getwindowpid 失败但不得丢弃 → 选中 101。
	rect, name, ok = ControlRectAtPoint(380, 300)
	want101 := Rect{X: 300, Y: 250, W: 150, H: 100}
	if !ok || rect != want101 || name != "no-pid-window" {
		t.Fatalf("probe(380,300) = %+v %q %v, want +%v %q (window without _NET_WM_PID)", rect, name, ok, want101, "no-pid-window")
	}
	// (50,50) 只在自身覆盖层 103 内 → 排除自身后 false（调用方回退整窗）。
	if _, _, ok := ControlRectAtPoint(50, 50); ok {
		t.Fatal("point covered only by own overlay must return false")
	}
	// 点在所有窗口外 → false。
	if _, _, ok := ControlRectAtPoint(5000, 5000); ok {
		t.Fatal("point outside all fake windows should return false")
	}
}

// TestLinuxWindowProbeWaylandExcluded 验证 Wayland 会话（包括 XWayland 同时设置
// DISPLAY 的情况）不得启用 xdotool 探测。
func TestLinuxWindowProbeWaylandExcluded(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("Linux only")
	}
	dir := t.TempDir()
	// 只需 PATH 中存在 xdotool；Wayland 判定必须在执行前直接返回 false。
	if err := os.WriteFile(filepath.Join(dir, "xdotool"), []byte("#!/bin/sh\nexit 1\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("DISPLAY", ":0")
	t.Setenv("WAYLAND_DISPLAY", "")
	t.Setenv("XDG_SESSION_TYPE", "x11")
	if !linuxWindowProbeAvailable() {
		t.Fatal("plain X11 + DISPLAY + xdotool should be available")
	}

	// XWayland：DISPLAY 与 WAYLAND_DISPLAY 同时非空 → 仍按 Wayland 禁用。
	t.Setenv("WAYLAND_DISPLAY", "wayland-0")
	if linuxWindowProbeAvailable() {
		t.Fatal("XWayland session (WAYLAND_DISPLAY + DISPLAY) must not enable xdotool probe")
	}
	if _, _, ok := linuxWindowAtPoint(10, 10); ok {
		t.Fatal("linuxWindowAtPoint must return false when WAYLAND_DISPLAY is set")
	}

	// XDG_SESSION_TYPE=wayland（大小写不敏感）即使只有 DISPLAY 也禁用。
	t.Setenv("WAYLAND_DISPLAY", "")
	t.Setenv("XDG_SESSION_TYPE", "wayland")
	if linuxWindowProbeAvailable() {
		t.Fatal("XDG_SESSION_TYPE=wayland must disable probe even with DISPLAY set")
	}
	t.Setenv("XDG_SESSION_TYPE", "Wayland")
	if linuxWindowProbeAvailable() {
		t.Fatal("XDG_SESSION_TYPE=Wayland (case-insensitive) must disable probe")
	}
	// 清掉 Wayland 标记后恢复为 X11 可用。
	t.Setenv("XDG_SESSION_TYPE", "")
	if !linuxWindowProbeAvailable() {
		t.Fatal("X11 should be available again after clearing Wayland markers")
	}
	// Wayland-only：没有 DISPLAY 时同样不可用。
	t.Setenv("DISPLAY", "")
	t.Setenv("WAYLAND_DISPLAY", "wayland-0")
	if linuxWindowProbeAvailable() {
		t.Fatal("Wayland-only session without DISPLAY must be unavailable")
	}
}

// TestLinuxWindowProbeNoDisplay 无 DISPLAY 时不得调用 xdotool，直接返回 false。
func TestLinuxWindowProbeNoDisplay(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("Linux only")
	}
	t.Setenv("WAYLAND_DISPLAY", "")
	t.Setenv("XDG_SESSION_TYPE", "x11")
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

// TestLinuxWindowAtPointTotalBudget 验证整次探测共享总预算：单条命令挂起、或
// 大量窗口逐个慢 geometry 时，都必须在预算附近返回 false，而不是累加每条
// 800ms 的单命令超时 / 遍历全部 256 个窗口。
func TestLinuxWindowAtPointTotalBudget(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("Linux only")
	}
	origBudget := linuxProbeBudget
	t.Cleanup(func() { linuxProbeBudget = origBudget })

	t.Run("hanging search is killed at total deadline", func(t *testing.T) {
		script := `#!/bin/sh
case "$1" in
search) sleep 3 ;;
*) exit 1 ;;
esac
`
		setupFakeXdotool(t, script)
		linuxProbeBudget = 120 * time.Millisecond
		start := time.Now()
		_, _, ok := linuxWindowAtPoint(10, 10)
		elapsed := time.Since(start)
		if ok {
			t.Fatal("hanging xdotool search must yield false")
		}
		if elapsed > 1500*time.Millisecond {
			t.Fatalf("hanging search was not stopped at total budget: elapsed=%v budget=%v", elapsed, linuxProbeBudget)
		}
	})

	t.Run("shared budget across many slow geometry calls", func(t *testing.T) {
		// 80 个窗口，自底向上 2000..2079；只有最底层 2000 包含点，其余都在点外，
		// 每次 getwindowgeometry 睡 30ms。无总预算会扫完 80 个（~2.4s）；有 150ms
		// 总预算应在数条命令后 ctx 到期立即返回 false。
		script := `#!/bin/sh
case "$1" in
search)
  case "$3" in
    --pid) : ;;
    *)
      i=2000
      while [ $i -lt 2080 ]; do echo $i; i=$((i+1)); done
      ;;
  esac
  ;;
getwindowgeometry)
  sleep 0.03
  id="$3"
  if [ "$id" = "2000" ]; then
    printf 'WINDOW=%s\nX=0\nY=0\nWIDTH=1000\nHEIGHT=800\nSCREEN=0\n' "$id"
  else
    printf 'WINDOW=%s\nX=5000\nY=5000\nWIDTH=100\nHEIGHT=100\nSCREEN=0\n' "$id"
  fi
  ;;
getwindowpid) echo 4242 ;;
getwindowname) echo app-$2 ;;
*)
  exit 1
  ;;
esac
`
		setupFakeXdotool(t, script)
		linuxProbeBudget = 150 * time.Millisecond
		start := time.Now()
		_, _, ok := linuxWindowAtPoint(10, 10)
		elapsed := time.Since(start)
		if ok {
			t.Fatal("budget expired before reaching the only matching (bottom) window; want false")
		}
		if elapsed > 1200*time.Millisecond {
			t.Fatalf("shared budget was not enforced across geometry loop: elapsed=%v budget=%v", elapsed, linuxProbeBudget)
		}
	})
}
