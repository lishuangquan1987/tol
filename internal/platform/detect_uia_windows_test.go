//go:build windows

package platform

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"
	"unsafe"
)

// 该测试会创建一个带原生 BUTTON 子控件的置顶窗口，验证 UIA 的控件级
// 识别（标签 + 矩形）真正来自控件而不是窗口回退。UIA 不可用 / 窗口被遮挡 /
// 无交互桌面时 Skip，不把环境限制当成回归失败。

var (
	procRegisterClassExW = user32.NewProc("RegisterClassExW")
	procUnregisterClassW = user32.NewProc("UnregisterClassW")
	procCreateWindowExW  = user32.NewProc("CreateWindowExW")
	procDefWindowProcW   = user32.NewProc("DefWindowProcW")
	procShowWindow       = user32.NewProc("ShowWindow")
	procUpdateWindow     = user32.NewProc("UpdateWindow")
	procGetMessageW      = user32.NewProc("GetMessageW")
	procTranslateMessage = user32.NewProc("TranslateMessage")
	procDispatchMessageW = user32.NewProc("DispatchMessageW")
	procPostMessageW     = user32.NewProc("PostMessageW")
	procSetWindowPos     = user32.NewProc("SetWindowPos")
	procSetForegroundWnd = user32.NewProc("SetForegroundWindow")
	procGetSystemMetrics = user32.NewProc("GetSystemMetrics")
	procGetModuleHandleW = syscall.NewLazyDLL("kernel32.dll").NewProc("GetModuleHandleW")

	testWndProc = syscall.NewCallback(func(hwnd, msg, wparam, lparam uintptr) uintptr {
		r, _, _ := procDefWindowProcW.Call(hwnd, msg, wparam, lparam)
		return r
	})
	uiaProbeSeq atomic.Int64
)

type testWndClassEx struct {
	Size       uint32
	Style      uint32
	WndProc    uintptr
	ClsExtra   int32
	WndExtra   int32
	Instance   uintptr
	Icon       uintptr
	Cursor     uintptr
	Background uintptr
	MenuName   *uint16
	ClassName  *uint16
	IconSm     uintptr
}

type testMsg struct {
	HWnd    uintptr
	Message uint32
	WParam  uintptr
	LParam  uintptr
	Time    uint32
	Pt      winPoint
	Private uint32
}

type uiaProbeWindow struct {
	hwnd       uintptr
	button     uintptr
	pid        int
	windowRect Rect
	buttonRect Rect
	err        error
}

const (
	swShow          = 5
	wsOverlapped    = 0x00CF0000
	wsVisible       = 0x10000000
	wsChildTest     = 0x40000000
	wsExTopmostTest = 0x00000008
	swpNoSize       = 0x0001
	swpNoMove       = 0x0002
	swpShowWindow   = 0x0040
	wmClose         = 0x0010
	hwndTopmost     = ^uintptr(0)
)

// startUIAProbeWindow 在当前进程创建一个带 BUTTON 的置顶窗口并启动消息循环。
func startUIAProbeWindow() (*uiaProbeWindow, func(), error) {
	ready := make(chan *uiaProbeWindow, 1)
	done := make(chan struct{})
	go func() {
		defer close(done)
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()

		info := &uiaProbeWindow{}
		fail := func(err error) {
			info.err = err
			ready <- info
		}
		inst, _, _ := procGetModuleHandleW.Call(0)
		className := "TolUIAProbeTest" + strconv.Itoa(os.Getpid()) + "_" + strconv.FormatInt(uiaProbeSeq.Add(1), 10)
		classPtr, err := syscall.UTF16PtrFromString(className)
		if err != nil {
			fail(err)
			return
		}
		titlePtr, _ := syscall.UTF16PtrFromString("TOL UIA Probe Window")
		buttonClassPtr, _ := syscall.UTF16PtrFromString("BUTTON")
		buttonTextPtr, _ := syscall.UTF16PtrFromString("TOL UIA Probe")
		wc := testWndClassEx{
			Size:       uint32(unsafe.Sizeof(testWndClassEx{})),
			Style:      0x0002 | 0x0001, // CS_HREDRAW | CS_VREDRAW
			WndProc:    testWndProc,
			Instance:   inst,
			Cursor:     loadCursor(idcArrow),
			Background: 6, // COLOR_WINDOW + 1
			ClassName:  classPtr,
		}
		if atom, _, callErr := procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc))); atom == 0 {
			fail(fmt.Errorf("RegisterClassExW failed: %v", callErr))
			return
		}
		defer procUnregisterClassW.Call(uintptr(unsafe.Pointer(classPtr)), inst)

		sw, _, _ := procGetSystemMetrics.Call(0)
		sh, _, _ := procGetSystemMetrics.Call(1)
		w, h := 480, 300
		x := int32((int(sw) - w) / 2)
		y := int32((int(sh) - h) / 2)
		if x < 20 {
			x = 20
		}
		if y < 20 {
			y = 20
		}
		hwnd, _, callErr := procCreateWindowExW.Call(
			wsExTopmostTest,
			uintptr(unsafe.Pointer(classPtr)),
			uintptr(unsafe.Pointer(titlePtr)),
			wsOverlapped|wsVisible,
			uintptr(x), uintptr(y), uintptr(w), uintptr(h),
			0, 0, inst, 0,
		)
		if hwnd == 0 {
			fail(fmt.Errorf("CreateWindowExW failed: %v", callErr))
			return
		}
		info.hwnd = hwnd
		button, _, _ := procCreateWindowExW.Call(
			0,
			uintptr(unsafe.Pointer(buttonClassPtr)),
			uintptr(unsafe.Pointer(buttonTextPtr)),
			wsChildTest|wsVisible,
			40, 40, 240, 60,
			hwnd, 0, inst, 0,
		)
		if button == 0 {
			procPostMessageW.Call(hwnd, wmClose, 0, 0)
			fail(fmt.Errorf("CreateWindowExW(BUTTON) failed"))
			return
		}
		info.button = button
		procShowWindow.Call(hwnd, swShow)
		procUpdateWindow.Call(hwnd)
		procSetWindowPos.Call(hwnd, hwndTopmost, 0, 0, 0, 0, swpNoSize|swpNoMove|swpShowWindow)
		procSetForegroundWnd.Call(hwnd)
		var wr, br winRect
		procGetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&wr)))
		procGetWindowRect.Call(button, uintptr(unsafe.Pointer(&br)))
		info.windowRect = Rect{X: int(wr.Left), Y: int(wr.Top), W: int(wr.Right - wr.Left), H: int(wr.Bottom - wr.Top)}
		info.buttonRect = Rect{X: int(br.Left), Y: int(br.Top), W: int(br.Right - br.Left), H: int(br.Bottom - br.Top)}
		ready <- info

		var msg testMsg
		for {
			r, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
			if int32(r) <= 0 {
				break
			}
			procTranslateMessage.Call(uintptr(unsafe.Pointer(&msg)))
			procDispatchMessageW.Call(uintptr(unsafe.Pointer(&msg)))
		}
	}()

	var info *uiaProbeWindow
	select {
	case info = <-ready:
	case <-time.After(5 * time.Second):
		return nil, nil, fmt.Errorf("timed out creating native probe window")
	}
	if info == nil || info.err != nil || info.hwnd == 0 {
		err := fmt.Errorf("cannot create native probe window (headless session?): %v", info.err)
		return nil, nil, err
	}
	cleanup := func() {
		procPostMessageW.Call(info.hwnd, wmClose, 0, 0)
		select {
		case <-done:
		case <-time.After(2 * time.Second):
		}
	}
	return info, cleanup, nil
}

type uiaProbeInfoFile struct {
	HWnd       uintptr
	Button     uintptr
	PID        int
	WindowRect Rect
	ButtonRect Rect
}

// TestUIAProbeHelperProcess 不是普通测试：它由父测试以子进程方式启动，在另一个
// 进程里创建带原生 BUTTON 的窗口（模拟真实目标应用；同进程窗口会被探测逻辑
// 当作自身覆盖层跳过）。普通 go test 运行时直接 Skip。
func TestUIAProbeHelperProcess(t *testing.T) {
	if os.Getenv("TOL_UIA_PROBE_HELPER") != "1" {
		t.Skip("helper process only")
	}
	info, _, err := startUIAProbeWindow()
	if err != nil {
		fmt.Fprintln(os.Stderr, "uia probe helper:", err)
		os.Exit(3)
	}
	if os.Getenv("TOL_UIA_PROBE_CLOAK") == "1" {
		var cloak int32 = 1
		if hr, _, _ := procReviewSetDwmAttr.Call(info.hwnd, 13, uintptr(unsafe.Pointer(&cloak)), unsafe.Sizeof(cloak)); hr != 0 {
			fmt.Fprintf(os.Stderr, "uia probe helper cloak: hr=%x\n", hr)
			os.Exit(6)
		}
	}
	data, err := json.Marshal(uiaProbeInfoFile{
		HWnd: info.hwnd, Button: info.button,
		PID:        os.Getpid(),
		WindowRect: info.windowRect, ButtonRect: info.buttonRect,
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, "uia probe helper marshal:", err)
		os.Exit(4)
	}
	path := os.Getenv("TOL_UIA_PROBE_INFO")
	if path == "" {
		os.Exit(5)
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		fmt.Fprintln(os.Stderr, "uia probe helper write:", err)
		os.Exit(4)
	}
	if err := os.Rename(tmp, path); err != nil {
		fmt.Fprintln(os.Stderr, "uia probe helper rename:", err)
		os.Exit(4)
	}
	// 窗口消息循环在后台 goroutine；这里永久阻塞，等父进程结束本进程。
	for {
		time.Sleep(time.Hour)
	}
}

// allowVisibleProbeWindows 是这些原生 UI 测试的同意闸门：它们会创建置顶、
// 居中、可见并抢焦点的探针窗口（TOL UIA Probe Window 等）。普通
// `go test ./...` 不应在用户桌面上闪现窗口，因此默认 Skip，只有显式设置
// TOL_ALLOW_VISIBLE_PROBE_TESTS=1 并单独 -run 对应测试时才运行。
// 参见 AGENTS.md「测试时不得弹出 UIA Probe 窗口」。
func allowVisibleProbeWindows(t *testing.T) {
	t.Helper()
	if os.Getenv("TOL_ALLOW_VISIBLE_PROBE_TESTS") != "1" {
		t.Skip("skips tests that create visible UIA probe windows; set TOL_ALLOW_VISIBLE_PROBE_TESTS=1 to opt in")
	}
}

// launchExternalUIAProbeWindow 启动辅助进程，拿到另一个进程拥有的带按钮窗口。
func launchExternalUIAProbeWindow(t *testing.T, extraEnv ...string) (*uiaProbeWindow, func()) {
	t.Helper()
	infoPath := filepath.Join(t.TempDir(), "probe.json")
	cmd := exec.Command(os.Args[0], "-test.run=^TestUIAProbeHelperProcess$", "-test.timeout=120s")
	cmd.Env = append(os.Environ(), "TOL_UIA_PROBE_HELPER=1", "TOL_UIA_PROBE_INFO="+infoPath)
	cmd.Env = append(cmd.Env, extraEnv...)
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	if err := cmd.Start(); err != nil {
		t.Skipf("cannot start UIA probe helper process: %v", err)
	}
	deadline := time.Now().Add(10 * time.Second)
	var want uiaProbeInfoFile
	for {
		data, err := os.ReadFile(infoPath)
		if err == nil && len(data) > 0 {
			if jerr := json.Unmarshal(data, &want); jerr == nil && want.HWnd != 0 {
				break
			}
		}
		if time.Now().After(deadline) {
			_ = cmd.Process.Kill()
			_, _ = cmd.Process.Wait()
			t.Skipf("UIA probe helper did not create a window in time: %s", strings.TrimSpace(out.String()))
		}
		time.Sleep(50 * time.Millisecond)
	}
	var once sync.Once
	cleanup := func() {
		once.Do(func() {
			_ = cmd.Process.Kill()
			_, _ = cmd.Process.Wait()
		})
	}
	// 即使调用方在 defer 之前发生 Fatal/Skip，也保证不遗留辅助进程 / 窗口。
	t.Cleanup(cleanup)
	info := &uiaProbeWindow{
		hwnd: want.HWnd, button: want.Button,
		pid:        want.PID,
		windowRect: want.WindowRect, buttonRect: want.ButtonRect,
	}
	return info, cleanup
}

// uiaSubtreeHasName 在最多 depth 层内查找 UIA 名称等于 want 的元素（用于
// 区分“环境里 UIA provider 根本没暴露按钮”与“我们的下钻算法漏选”）。
func uiaSubtreeHasName(root unsafe.Pointer, want string, depth int) bool {
	if root == nil || depth <= 0 || uiaWalker == nil {
		return false
	}
	var child unsafe.Pointer
	if hr := uiaCall(uiaWalker, uiaWalkerIdxFirstChild, uintptr(root), uintptr(unsafe.Pointer(&child))); hr != 0 {
		return false
	}
	for hops := 0; child != nil && hops < 64; hops++ {
		found := uiaBStrProp(child, uiaElemIdxName) == want ||
			(depth > 1 && uiaSubtreeHasName(child, want, depth-1))
		var next unsafe.Pointer
		hr := uiaCall(uiaWalker, uiaWalkerIdxNextSibling, uintptr(child), uintptr(unsafe.Pointer(&next)))
		uiaRelease(child)
		if found {
			return true
		}
		if hr != 0 {
			break
		}
		child = next
	}
	return false
}

func absInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

func TestUIAWindowsControlLevelDetection(t *testing.T) {
	allowVisibleProbeWindows(t)
	if !uiaEnsure() {
		t.Skip("UI Automation unavailable in this session (CUIAutomation creation failed)")
	}
	info, cleanup := launchExternalUIAProbeWindow(t)
	defer cleanup()
	// 给窗口管理器 / DWM 一点时间完成显示与命中性更新。
	time.Sleep(250 * time.Millisecond)

	cx := info.buttonRect.X + info.buttonRect.W/2
	cy := info.buttonRect.Y + info.buttonRect.H/2
	// 确认探针窗口确实位于该点最上层（否则 Skip，不误报）。
	pt := winPoint{X: int32(cx), Y: int32(cy)}
	wm := windowFromPoint(pt)
	top, _, _ := procGetAncestor.Call(wm, gaRoot)
	if wm == 0 || top != info.hwnd {
		t.Skipf("probe window not topmost at (%d,%d): WindowFromPoint=%x root=%x want=%x", cx, cy, wm, top, info.hwnd)
	}

	// 1) 直接从顶层窗口根的 UIA 树用 ControlViewWalker 下钻：必须命中 BUTTON 子控件，
	//    而不是停在窗口根（否则只是窗口回退，不能证明控件级识别工作）。
	var descentRect Rect
	var descentLabel string
	descentFound := false
	rootFound := false
	providerHasButton := false
	comOK := uiaWithCOM(func() {
		root := uiaElementFromHandle(info.hwnd)
		if root == nil {
			return
		}
		rootFound = true
		defer uiaRelease(root)
		// 先确认此环境的 UIA provider 是否暴露了按钮，供环境限制时 Skip 判断。
		providerHasButton = uiaSubtreeHasName(root, "TOL UIA Probe", 3)
		child, rect, label := uiaDescend(root, cx, cy)
		if child == nil {
			return
		}
		defer uiaRelease(child)
		descentRect, descentLabel = rect, label
		descentFound = true
	})
	if !comOK {
		t.Skip("COM could not be initialized on the test thread")
	}
	if !rootFound {
		t.Skip("UIA root element unavailable for the probe window in this environment")
	}
	if !descentFound {
		if !providerHasButton {
			// 无交互桌面 / UIA provider 未暴露子控件（例如 CI runner 会话限制）：
			// 这是环境限制，不能当作回归失败；保留真实控件可见时的强断言。
			t.Skipf("UIA provider does not expose the probe button in this environment; windowRect=%+v", info.windowRect)
		}
		t.Fatalf("uiaDescend from top-level root found no child control at button center (%d,%d); windowRect=%+v", cx, cy, info.windowRect)
	}
	if absInt(descentRect.X-info.buttonRect.X) > 2 || absInt(descentRect.Y-info.buttonRect.Y) > 2 ||
		absInt(descentRect.W-info.buttonRect.W) > 2 || absInt(descentRect.H-info.buttonRect.H) > 2 {
		t.Errorf("uiaDescend rect = %+v, want button rect %+v", descentRect, info.buttonRect)
	}
	if !strings.Contains(descentLabel, "TOL UIA Probe") {
		t.Errorf("uiaDescend label = %q, want it to contain button name %q", descentLabel, "TOL UIA Probe")
	}

	// 2) 公共入口：必须返回控件级矩形与标签（含名称），且不能等于父窗口整窗矩形。
	rect, label, ok := ControlRectAtPoint(cx, cy)
	if !ok {
		if _, _, gdiOK := WindowRectAtPoint(cx, cy); gdiOK {
			t.Fatal("ControlRectAtPoint returned no result at probe button even though the GDI fallback succeeds")
		}
		t.Skip("probe button is not accessible in this environment (neither UIA nor GDI)")
	}
	if rect.W == info.windowRect.W && rect.H == info.windowRect.H {
		t.Fatalf("ControlRectAtPoint fell back to the whole window rect %+v instead of the button %+v", rect, info.buttonRect)
	}
	if absInt(rect.X-info.buttonRect.X) > 2 || absInt(rect.Y-info.buttonRect.Y) > 2 ||
		absInt(rect.W-info.buttonRect.W) > 2 || absInt(rect.H-info.buttonRect.H) > 2 {
		t.Errorf("ControlRectAtPoint rect = %+v, want button rect %+v", rect, info.buttonRect)
	}
	if !strings.Contains(label, "TOL UIA Probe") {
		t.Errorf("ControlRectAtPoint label = %q, want it to contain button name %q", label, "TOL UIA Probe")
	}
	t.Logf("UIA control rect=%+v label=%q (window rect=%+v)", rect, label, info.windowRect)
}

// TestUIAIndexesAreCorrect 在真实 CUIAutomation 上核对关键 vtable 槽位：
// IID 错误时 CoCreateInstance 直接失败；索引错位时属性读取会得到错误 HRESULT
// 或与 Win32 窗口矩形不一致的边界。仅在 UIA 可用的会话执行。
func TestUIAIndexesAreCorrect(t *testing.T) {
	allowVisibleProbeWindows(t)
	if !uiaEnsure() {
		t.Skip("UI Automation unavailable in this session")
	}
	info, cleanup := launchExternalUIAProbeWindow(t)
	defer cleanup()
	time.Sleep(200 * time.Millisecond)
	var rootRect Rect
	var name, class, local string
	var pid int32
	var ok bool
	comOK := uiaWithCOM(func() {
		root := uiaElementFromHandle(info.hwnd)
		if root == nil {
			return
		}
		defer uiaRelease(root)
		rootRect = uiaBoundingRect(root)
		name = uiaBStrProp(root, uiaElemIdxName)
		class = uiaBStrProp(root, uiaElemIdxClassName)
		local = uiaBStrProp(root, uiaElemIdxLocalType)
		pid = uiaIntProp(root, uiaElemIdxProcessID)
		ok = true
	})
	if !comOK || !ok {
		t.Skip("UIA root element unavailable")
	}
	if rootRect.W <= 0 || rootRect.H <= 0 {
		t.Fatalf("root BoundingRectangle (index %d) is empty: %+v", uiaElemIdxBoundingRect, rootRect)
	}
	if absInt(rootRect.X-info.windowRect.X) > 8 || absInt(rootRect.Y-info.windowRect.Y) > 8 ||
		absInt(rootRect.W-info.windowRect.W) > 16 || absInt(rootRect.H-info.windowRect.H) > 16 {
		t.Errorf("UIA root rect = %+v, Win32 window rect = %+v", rootRect, info.windowRect)
	}
	if name != "TOL UIA Probe Window" {
		t.Errorf("CurrentName(index %d) = %q, want window title", uiaElemIdxName, name)
	}
	if pid != int32(info.pid) || info.pid == 0 {
		t.Errorf("CurrentProcessId(index %d) = %d, want helper pid %d", uiaElemIdxProcessID, pid, info.pid)
	}
	if local == "" {
		t.Errorf("CurrentLocalizedControlType(index %d) is empty", uiaElemIdxLocalType)
	}
	t.Logf("UIA root rect=%+v name=%q class=%q local=%q pid=%d", rootRect, name, class, local, pid)
}

// TestWindowRectAtPointFallbackOnProbeWindow 覆盖纯 GDI 窗口回退路径：
// 点在父窗口内但不在按钮上 → WindowFromPoint 命中父窗口，RealChildWindowFromPoint
// 必须用客户区坐标命中（旧实现传屏幕坐标会返回 0 / 错误子窗口），最终返回
// 不含 DWM 不可见边框的可见窗口矩形与标题。
func TestWindowRectAtPointFallbackOnProbeWindow(t *testing.T) {
	allowVisibleProbeWindows(t)
	info, cleanup := launchExternalUIAProbeWindow(t)
	defer cleanup()
	time.Sleep(250 * time.Millisecond)
	// 按钮左侧的父窗口空白处（按钮在客户区 40,40 起 240x60）。
	x := info.buttonRect.X - 15
	y := info.buttonRect.Y + info.buttonRect.H/2
	pt := winPoint{X: int32(x), Y: int32(y)}
	wm := windowFromPoint(pt)
	top, _, _ := procGetAncestor.Call(wm, gaRoot)
	if wm == 0 || top != info.hwnd {
		t.Skipf("probe window not topmost at (%d,%d): WindowFromPoint=%x root=%x want=%x", x, y, wm, top, info.hwnd)
	}
	rect, title, ok := WindowRectAtPoint(x, y)
	if !ok {
		t.Fatal("WindowRectAtPoint returned false for a point inside the probe window")
	}
	want := windowVisibleRect(info.hwnd)
	if rect != want {
		t.Fatalf("WindowRectAtPoint(%d,%d) = %+v, want visible window rect %+v (GetWindowRect=%+v)", x, y, rect, want, info.windowRect)
	}
	if title != "TOL UIA Probe Window" {
		t.Fatalf("title = %q, want probe window title", title)
	}
	// 回退路径不应把整个窗口矩形误当成按钮（坐标错位时常见）。
	if rect == info.buttonRect {
		t.Fatal("fallback window rect unexpectedly equals the button rect")
	}

	// 点击原生的 leaf BUTTON 中心：GDI 回退（WindowFromPoint → GetAncestor 根 →
	// RealChildWindowFromPoint 命中 BUTTON → deepestChild 应返回叶子自身）必须
	// 返回按钮矩形与按钮标题，而不是父窗口整窗（旧实现 deepestChild 无后代即
	// 返回 false，best 保持根窗口）。
	bx := info.buttonRect.X + info.buttonRect.W/2
	by := info.buttonRect.Y + info.buttonRect.H/2
	bpt := winPoint{X: int32(bx), Y: int32(by)}
	bwm := windowFromPoint(bpt)
	btop, _, _ := procGetAncestor.Call(bwm, gaRoot)
	if bwm == 0 || btop != info.hwnd {
		t.Skipf("probe button not topmost at (%d,%d): WindowFromPoint=%x root=%x want=%x", bx, by, bwm, btop, info.hwnd)
	}
	brect, btitle, bok := WindowRectAtPoint(bx, by)
	if !bok {
		t.Fatal("WindowRectAtPoint returned false at probe button center")
	}
	if brect.W == info.windowRect.W && brect.H == info.windowRect.H {
		t.Fatalf("WindowRectAtPoint at button center fell back to the parent window rect %+v instead of button %+v", brect, info.buttonRect)
	}
	if absInt(brect.X-info.buttonRect.X) > 2 || absInt(brect.Y-info.buttonRect.Y) > 2 ||
		absInt(brect.W-info.buttonRect.W) > 2 || absInt(brect.H-info.buttonRect.H) > 2 {
		t.Errorf("WindowRectAtPoint at button center = %+v, want button rect %+v", brect, info.buttonRect)
	}
	if btitle != "TOL UIA Probe" {
		t.Errorf("WindowRectAtPoint at button center title = %q, want %q", btitle, "TOL UIA Probe")
	}
}
