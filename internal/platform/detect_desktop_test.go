//go:build !js && !windows

package platform

import (
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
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
		"TOL · 程序员日常工具箱 0.5.0",
		"TOL · A daily toolbox for developers 0.4.1",
		"TOL · A daily toolbox for developers dev",
	} {
		if !isOwnXWindowTitle(title) {
			t.Errorf("isOwnXWindowTitle(%q) = false, want true (TOL own window)", title)
		}
	}
	for _, title := range []string{
		"",
		"TOL Editor",
		"TOL Pinboard",
		"Some TOL Screenshot viewer",
		"tOl screenshot",
		"TOL",
		"TOL · 程序员日常工具箱",
		"TOL · 程序员日常工具箱 - Google Chrome",
		"TOL · A daily toolbox for developers - Google Chrome",
		"TOL · A daily toolbox for developers 0.5.0 - Mozilla Firefox",
	} {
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

	// 4) 自身覆盖层缺 _NET_WM_PID（pid=0）：按已知 TOL 标题排除，不能选自身。
	ownTitle := []xWindow{
		{id: 1, rect: Rect{X: 0, Y: 0, W: 100, H: 100}, pid: 100, name: "app"},
		{id: 2, rect: Rect{X: 0, Y: 0, W: 100, H: 100}, pid: 0, name: "TOL Screenshot"},
		{id: 3, rect: Rect{X: 0, Y: 0, W: 100, H: 100}, pid: 0, name: "TOL Pin"},
		{id: 4, rect: Rect{X: 0, Y: 0, W: 100, H: 100}, pid: 0, name: "TOL · 程序员日常工具箱 0.5.0"},
	}
	best, ok = pickXWindowAtPoint(ownTitle, 10, 10, 999, nil)
	if !ok || best.id != 1 {
		t.Fatalf("own overlay without pid (title fallback): pick = %+v, %v; want app id 1", best, ok)
	}
	// 4b) PID 已知且明确非自身：绝不能用标题排除（浏览器打开 TOL 站点 /
	// "TOL Pinboard" 等）。即使标题含 "TOL · ..." 或 "TOL Pin" 前缀也必须可选。
	browser := []xWindow{
		{id: 1, rect: Rect{X: 0, Y: 0, W: 1000, H: 800}, pid: 100, name: "below"},
		{id: 2, rect: Rect{X: 0, Y: 0, W: 800, H: 600}, pid: 12345, name: "TOL · 程序员日常工具箱 - Google Chrome"},
		{id: 3, rect: Rect{X: 0, Y: 0, W: 800, H: 600}, pid: 12345, name: "TOL Pinboard"},
	}
	best, ok = pickXWindowAtPoint(browser, 50, 50, 999, nil)
	if !ok || best.id != 3 || best.name != "TOL Pinboard" {
		t.Fatalf("known non-self pid with TOL-looking title: pick = %+v, %v; want topmost id 3 (not excluded by title)", best, ok)
	}
	// 仅 Chrome 窗口（顶层）时必须选中它，不能被 "TOL · " 前缀误排除。
	best, ok = pickXWindowAtPoint(browser[:2], 50, 50, 999, nil)
	if !ok || best.id != 2 {
		t.Fatalf("browser title 'TOL · ... - Google Chrome' with pid=12345 must be selectable: pick = %+v, %v", best, ok)
	}
	// 自身 PID 即使标题是普通应用名也排除。
	best, ok = pickXWindowAtPoint([]xWindow{
		{id: 1, rect: Rect{X: 0, Y: 0, W: 100, H: 100}, pid: 12345, name: "normal-title"},
		{id: 2, rect: Rect{X: 0, Y: 0, W: 100, H: 100}, pid: 999, name: "TOL Screenshot"},
	}, 10, 10, 999, nil)
	if !ok || best.id != 1 {
		t.Fatalf("self PID must be excluded regardless of title: pick = %+v, %v; want id 1", best, ok)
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
// 端到端验证真实子命令接线（search --maxdepth 1 / getwindowgeometry /
// getwindowpid / getwindowname）、顶层 stacking 选择与缺 PID 兼容：
//   - 100: 后台小窗口（60×60，包含点）
//   - 200: 后台大窗口 app-b（0,0 1000×800），有深层子窗口 201 b-child（100×100）
//   - 101: 后台中等窗口，缺 _NET_WM_PID（getwindowpid 失败）
//   - 102: 目标顶层窗口 target（300×200，位于 100/200/101 之上）
//   - 103: TOL 自身覆盖层（最顶层，缺 _NET_WM_PID，只能靠标题排除）
//
// root 直接子窗口自底向上（maxdepth 1）：100 → 200 → 101 → 102 → 103。
// 真实 xdotool search 还会先独立包含 root 自身（1）：带 --maxdepth 1 时输出
// 1 → 100 → 200 → 101 → 102 → 103；--maxdepth 0 只返回 1。root 必须被识别并
// 排除（否则 (1100,850) 会返回 1920×1080 root 整屏而不是 false）。
// 若未传 --maxdepth 1，假脚本模拟 xdotool search 的 BFS 输出并追加下层子窗口
// 201（排在最后）；反向扫描会误选 201 而不是顶层 target，测试会失败。
func TestLinuxWindowAtPointWithFakeXdotool(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("fake xdotool integration test only runs on Linux")
	}
	script := `#!/bin/sh
if [ -n "$FAKE_XDOTOOL_LOG" ]; then printf '%s\n' "$*" >> "$FAKE_XDOTOOL_LOG"; fi
case "$1" in
search)
  maxdepth=""; ispid=0; prev=""
  for a in "$@"; do
    if [ "$prev" = "--maxdepth" ]; then maxdepth="$a"; fi
    if [ "$a" = "--pid" ]; then ispid=1; fi
    prev="$a"
  done
  if [ "$ispid" = "1" ]; then :; else
    if [ "$maxdepth" = "0" ]; then
      # --maxdepth 0：仅匹配 root 自身。
      printf '1\n'
    elif [ "$maxdepth" = "1" ]; then
      # 真实 xdotool search 会先独立包含 root 自身（1），再是顶层 client 自底向上。
      printf '1\n100\n200\n101\n102\n103\n'
    else
      # 模拟未带 --maxdepth 的 xdotool search：BFS 会把下层子窗口 201 排最后。
      printf '1\n100\n200\n101\n102\n103\n201\n'
    fi
  fi
  ;;
getwindowgeometry)
  case "$3" in
    1) printf 'WINDOW=1\nX=0\nY=0\nWIDTH=1920\nHEIGHT=1080\nSCREEN=0\n' ;;
    100) printf 'WINDOW=100\nX=130\nY=130\nWIDTH=60\nHEIGHT=60\nSCREEN=0\n' ;;
    200) printf 'WINDOW=200\nX=0\nY=0\nWIDTH=1000\nHEIGHT=800\nSCREEN=0\n' ;;
    201) printf 'WINDOW=201\nX=100\nY=100\nWIDTH=100\nHEIGHT=100\nSCREEN=0\n' ;;
    101) printf 'WINDOW=101\nX=300\nY=250\nWIDTH=150\nHEIGHT=100\nSCREEN=0\n' ;;
    102) printf 'WINDOW=102\nX=100\nY=100\nWIDTH=300\nHEIGHT=200\nSCREEN=0\n' ;;
    103) printf 'WINDOW=103\nX=0\nY=0\nWIDTH=1200\nHEIGHT=900\nSCREEN=0\n' ;;
    *) exit 1 ;;
  esac
  ;;
getwindowpid)
  case "$2" in
    1) exit 1 ;;
    100) echo 111 ;;
    200) echo 111 ;;
    201) echo 111 ;;
    101) exit 1 ;;
    102) echo 222 ;;
    103) exit 1 ;;
    *) exit 1 ;;
  esac
  ;;
getwindowname)
  case "$2" in
    1) printf '\n' ;;
    100) echo small-under ;;
    200) echo app-b ;;
    201) echo b-child ;;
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
	logPath := filepath.Join(t.TempDir(), "xdotool.log")
	t.Setenv("FAKE_XDOTOOL_LOG", logPath)
	if !linuxWindowProbeAvailable() {
		t.Fatal("linuxWindowProbeAvailable should be true with DISPLAY + xdotool on X11")
	}
	// (150,150) 落在小后台 100、大后台 200、深层子窗口 201（仅无 maxdepth 时出现）、
	// 目标 102、自身覆盖层 103 内。必须返回 stacking 最顶层的非自身顶层窗口
	// target（300×200），而不是更小的 100 或下层应用的子窗口 201（100×100）。
	rect, name, ok := ControlRectAtPoint(150, 150)
	if !ok {
		t.Fatal("linuxWindowAtPoint failed with fake xdotool")
	}
	want := Rect{X: 100, Y: 100, W: 300, H: 200}
	if rect != want || name != "target" {
		t.Fatalf("probe(150,150) = %+v %q, want +%v %q (topmost client, not smaller background or deep child)", rect, name, want, "target")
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
	// (900,700) 只在后台大窗口 app-b（200）与自身覆盖层 103 内：排除自身后
	// 返回顶层 client app-b 的整窗（不是其子窗口 201）。
	rect, name, ok = ControlRectAtPoint(900, 700)
	wantB := Rect{X: 0, Y: 0, W: 1000, H: 800}
	if !ok || rect != wantB || name != "app-b" {
		t.Fatalf("probe(900,700) = %+v %q %v, want +%v app-b", rect, name, ok, wantB)
	}
	// (1100,850) 落在自身覆盖层 103（1200×900）与 root（1920×1080）内：
	// root 不是应用窗口，必须按 --maxdepth 0 识别并排除；只剩自身覆盖层 → false。
	// 若 root 未排除（且放开 pid==0 候选），这里会错误返回 root 整屏矩形。
	if _, _, ok := ControlRectAtPoint(1100, 850); ok {
		t.Fatal("point covered only by own overlay (+ root) must return false, not root window")
	}
	// 点在所有窗口外 → false。
	if _, _, ok := ControlRectAtPoint(5000, 5000); ok {
		t.Fatal("point outside all fake windows should return false")
	}

	// 断言真实请求了 --maxdepth 1 与 root 识别（--maxdepth 0），并且没有把
	// root（1）或深层子窗口 201 当作顶层候选查询 geometry/pid/name。
	logData, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatalf("fake xdotool log missing: %v", err)
	}
	logText := string(logData)
	if !strings.Contains(logText, "search --onlyvisible --maxdepth 1 --name .*") {
		t.Fatalf("probe did not request root-level search (--maxdepth 1):\n%s", logText)
	}
	rootQueried := false
	for _, line := range strings.Split(strings.TrimSpace(logText), "\n") {
		if line == "search --maxdepth 0 --name .*" {
			rootQueried = true
			continue
		}
		switch line {
		case "getwindowgeometry --shell 1", "getwindowpid 1", "getwindowname 1":
			t.Errorf("root window 1 must be excluded before geometry/pid/name, got call %q", line)
		case "getwindowgeometry --shell 201", "getwindowpid 201", "getwindowname 201":
			t.Errorf("deep descendant window 201 must not be treated as a top-level stacking candidate (call %q)", line)
		}
	}
	if !rootQueried {
		t.Fatalf("probe did not query root window id (search --maxdepth 0 --name .*):\n%s", logText)
	}
}

// TestLinuxWindowAtPointRootOnlyEmptyDesktop 假 xdotool 模拟空桌面：search
// 在任何 maxdepth 下都只返回 root（1，1920×1080，无 _NET_WM_PID、无名字）。
// 必须返回 false（调用方回退整窗），绝不能把可见 root 当作整屏窗口返回；
// 且 root 只被 --maxdepth 0 查询识别，不调用其 geometry/pid/name。
func TestLinuxWindowAtPointRootOnlyEmptyDesktop(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("fake xdotool integration test only runs on Linux")
	}
	script := `#!/bin/sh
if [ -n "$FAKE_XDOTOOL_LOG" ]; then printf '%s\n' "$*" >> "$FAKE_XDOTOOL_LOG"; fi
case "$1" in
search)
  case "$5" in
    --pid) : ;;
    *) printf '1\n' ;;
  esac
  ;;
getwindowgeometry)
  printf 'WINDOW=1\nX=0\nY=0\nWIDTH=1920\nHEIGHT=1080\nSCREEN=0\n'
  ;;
getwindowpid) exit 1 ;;
getwindowname) printf '\n' ;;
*)
  exit 1
  ;;
esac
`
	setupFakeXdotool(t, script)
	logPath := filepath.Join(t.TempDir(), "xdotool.log")
	t.Setenv("FAKE_XDOTOOL_LOG", logPath)
	for _, pt := range [][2]int{{100, 100}, {1100, 850}, {1919, 1079}} {
		if rect, name, ok := linuxWindowAtPoint(pt[0], pt[1]); ok {
			t.Fatalf("empty desktop (root only) at %v returned %+v %q; want false", pt, rect, name)
		}
	}
	logData, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatalf("fake xdotool log missing: %v", err)
	}
	logText := string(logData)
	if !strings.Contains(logText, "search --maxdepth 0 --name .*") {
		t.Fatalf("probe did not query root id with --maxdepth 0:\n%s", logText)
	}
	for _, line := range strings.Split(strings.TrimSpace(logText), "\n") {
		switch line {
		case "getwindowgeometry --shell 1", "getwindowpid 1", "getwindowname 1":
			t.Fatalf("root window must be excluded before geometry/pid/name, got call %q", line)
		}
	}
}

// TestLinuxWindowAtPointKnownNonSelfTitleWithTOLPrefix 验证：PID 已知且非自身
// 的顶层窗口即使标题含 "TOL · ..."（浏览器打开 TOL 站点）也绝不能被标题兜底
// 误排除；缺 PID 的自身覆盖层仍由 "TOL Screenshot" 标题排除。
func TestLinuxWindowAtPointKnownNonSelfTitleWithTOLPrefix(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("fake xdotool integration test only runs on Linux")
	}
	script := `#!/bin/sh
case "$1" in
search)
  maxdepth=""; ispid=0; prev=""
  for a in "$@"; do
    if [ "$prev" = "--maxdepth" ]; then maxdepth="$a"; fi
    if [ "$a" = "--pid" ]; then ispid=1; fi
    prev="$a"
  done
  if [ "$ispid" = "1" ]; then :; else
    if [ "$maxdepth" = "0" ]; then
      printf '1\n'
    else
      printf '1\n400\n401\n'
    fi
  fi
  ;;
getwindowgeometry)
  case "$3" in
    1) printf 'WINDOW=1\nX=0\nY=0\nWIDTH=1920\nHEIGHT=1080\nSCREEN=0\n' ;;
    400) printf 'WINDOW=400\nX=0\nY=0\nWIDTH=800\nHEIGHT=600\nSCREEN=0\n' ;;
    401) printf 'WINDOW=401\nX=0\nY=0\nWIDTH=1200\nHEIGHT=900\nSCREEN=0\n' ;;
    *) exit 1 ;;
  esac
  ;;
getwindowpid)
  case "$2" in
    1) exit 1 ;;
    400) echo 12345 ;;
    401) exit 1 ;;
    *) exit 1 ;;
  esac
  ;;
getwindowname)
  case "$2" in
    1) printf '\n' ;;
    400) echo 'TOL · 程序员日常工具箱 - Google Chrome' ;;
    401) echo 'TOL Screenshot' ;;
  esac
  ;;
*)
  exit 1
  ;;
esac
`
	setupFakeXdotool(t, script)
	rect, name, ok := ControlRectAtPoint(100, 100)
	if !ok {
		t.Fatal("browser window with non-self PID and 'TOL · ...' title was excluded")
	}
	if rect != (Rect{X: 0, Y: 0, W: 800, H: 600}) || name != "TOL · 程序员日常工具箱 - Google Chrome" {
		t.Fatalf("probe = %+v %q, want Chrome browser window (800x600)", rect, name)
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
  maxdepth=""; ispid=0; prev=""
  for a in "$@"; do
    if [ "$prev" = "--maxdepth" ]; then maxdepth="$a"; fi
    if [ "$a" = "--pid" ]; then ispid=1; fi
    prev="$a"
  done
  if [ "$ispid" = "1" ]; then :; elif [ "$maxdepth" = "0" ]; then
    echo 1
  else
    i=2000
    while [ $i -lt 2080 ]; do echo $i; i=$((i+1)); done
  fi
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
