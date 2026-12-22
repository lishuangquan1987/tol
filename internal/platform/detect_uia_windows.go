//go:build windows

package platform

import (
	"fmt"
	"runtime"
	"sync"
	"syscall"
	"unsafe"
)

// UI Automation 探测：微信式"吸图"的控件级识别。
// 路径：GDI WindowFromPoint 找到目标应用 HWND（排除本进程覆盖层）→
// IUIAutomation::ElementFromHandle 拿到该应用的根元素 →
// ControlViewWalker 逐层下钻，找包含该点、面积最小的可见控件
// （按钮 / 输入框 / 菜单项 / 表格单元格）。任一步失败回退窗口矩形。
//
// vtable 索引由 Windows 类型库 / UIAutomationClient.h 核对：
// IUIAutomation IID {30cbe57d-d9d0-452a-ab13-7ac5ac4825ee}，
// get_CurrentBoundingRectangle 返回 Win32 RECT（不是 UiaRect 的 double）。
// 原生测试见 detect_uia_windows_test.go。

var (
	ole32                = syscall.NewLazyDLL("ole32.dll")
	oleaut32             = syscall.NewLazyDLL("oleaut32.dll")
	procCoInitializeEx   = ole32.NewProc("CoInitializeEx")
	procCoUninitialize   = ole32.NewProc("CoUninitialize")
	procCoCreateInstance = ole32.NewProc("CoCreateInstance")
	procSysFreeString    = oleaut32.NewProc("SysFreeString")
	procSysStringLen     = oleaut32.NewProc("SysStringLen")
)

const (
	clsidCUIAutomation  = "{ff48dba4-60ef-4201-aa87-54103eef594e}"
	iidIUIAutomation    = "{30cbe57d-d9d0-452a-ab13-7ac5ac4825ee}"
	coinitMultithreaded = 0x0
	rpcEChangedMode     = 0x80010106
	sFalseResult        = 1

	maxUIADepth    = 32
	maxUIASiblings = 1000
	minUICtlSide   = 12
)

// IUIAutomation vtable 绝对索引（IUnknown 占 0-2）。
const (
	uiaIdxElementFromHandle = 6  // ElementFromHandle(HWND, IUIAutomationElement**)
	uiaIdxElementFromPoint  = 7  // ElementFromPoint(POINT, IUIAutomationElement**)，保留备查
	uiaIdxControlViewWalker = 14 // get_ControlViewWalker(IUIAutomationTreeWalker**)
	uiaIdxCreateTrueCond    = 21 // CreateTrueCondition(IUIAutomationCondition**)，保留备查
)

// IUIAutomationElement vtable 绝对索引。
const (
	uiaElemIdxProcessID    = 20 // get_CurrentProcessId(int32*)
	uiaElemIdxCtrlType     = 21 // get_CurrentControlType(CONTROLTYPEID*)
	uiaElemIdxLocalType    = 22 // get_CurrentLocalizedControlType(BSTR*)
	uiaElemIdxName         = 23 // get_CurrentName(BSTR*)
	uiaElemIdxClassName    = 30 // get_CurrentClassName(BSTR*)
	uiaElemIdxBoundingRect = 43 // get_CurrentBoundingRectangle(RECT*)
)

// IUIAutomationTreeWalker vtable 绝对索引。
const (
	uiaWalkerIdxFirstChild  = 4 // GetFirstChildElement(IUIAutomationElement*, IUIAutomationElement**)
	uiaWalkerIdxNextSibling = 6 // GetNextSiblingElement(IUIAutomationElement*, IUIAutomationElement**)
)

// uiaState 进程内共享的 UIA 单例（懒初始化，只成功一次）。
// CUIAutomation 是 free-threaded 的，可以在别的已初始化 COM 的线程上调用；
// 但它的创建线程所在 COM 单元必须在进程生命周期内保持存活（实测：创建后
// 立即 CoUninitialize 会让后续跨线程调用访问已释放的 vtable 而崩溃）。
// 因此由 uiaEnsure 启动一个 LockOSThread 的专用 goroutine 完成创建并永久
// 阻塞保活；每个实际调用线程仍各自 CoInitializeEx / CoUninitialize。
var (
	uiaOnce   sync.Once
	uiaPtr    unsafe.Pointer // IUIAutomation，进程生命周期内不释放
	uiaWalker unsafe.Pointer // IUIAutomationTreeWalker，进程生命周期内不释放
)

// uiaEnsure 创建进程唯一 IUIAutomation 与 ControlViewWalker。
// sync.Once 保证并发调用只创建一次；创建失败意味着当前会话 UIA 不可用，
// 后续统一回退 GDI 窗口探测。
func uiaEnsure() bool {
	uiaOnce.Do(func() {
		ready := make(chan struct{})
		go func() {
			// 专用 COM 线程：必须永远保持 CoInitializeEx 的引用，不 CoUninitialize。
			// 若当前 goroutine 恰好落在宿主已初始化为其它模型的线程上，重试几次
			// 换到干净线程（新建的 goroutine 通常一次成功）。
			for attempt := 0; attempt < 4; attempt++ {
				runtime.LockOSThread()
				initialized, ok := coInitThread()
				if !ok {
					runtime.UnlockOSThread()
					close(ready)
					return
				}
				if !initialized { // RPC_E_CHANGED_MODE：换线程重试
					runtime.UnlockOSThread()
					runtime.Gosched()
					continue
				}
				clsid := guidFromString(clsidCUIAutomation)
				iid := guidFromString(iidIUIAutomation)
				var ptr unsafe.Pointer
				hr, _, _ := procCoCreateInstance.Call(
					uintptr(unsafe.Pointer(&clsid[0])),
					0,
					1, // CLSCTX_INPROC_SERVER
					uintptr(unsafe.Pointer(&iid[0])),
					uintptr(unsafe.Pointer(&ptr)),
				)
				if hr != 0 || ptr == nil {
					procCoUninitialize.Call()
					runtime.UnlockOSThread()
					close(ready)
					return
				}
				var walker unsafe.Pointer
				if hr := uiaCall(ptr, uiaIdxControlViewWalker, uintptr(unsafe.Pointer(&walker))); hr != 0 || walker == nil {
					uiaRelease(ptr)
					procCoUninitialize.Call()
					runtime.UnlockOSThread()
					close(ready)
					return
				}
				uiaPtr, uiaWalker = ptr, walker
				close(ready)
				// 阻塞保活该 OS 线程及其 MTA 单元，直到进程退出。
				select {}
			}
			close(ready)
		}()
		<-ready
	})
	return uiaPtr != nil && uiaWalker != nil
}

// uiaWithCOM 在已锁定到当前 OS 线程且 COM 已初始化的环境中执行 fn。
// 每次成功调用 CoInitializeEx（S_OK / S_FALSE）都配对一个 CoUninitialize，
// 不依赖线程池线程之前的初始化状态，也不会反复递增引用计数不释放。
func uiaWithCOM(fn func()) bool {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	initialized, ok := coInitThread()
	if !ok {
		return false
	}
	if initialized {
		defer procCoUninitialize.Call()
	}
	fn()
	return true
}

// coInitThread 为当前线程初始化 COM（MTA）。
// 返回 (是否由本次调用成功初始化, 是否可用)。S_OK / S_FALSE 都需要配对 CoUninitialize；
// RPC_E_CHANGED_MODE 表示宿主已用其它单元模型初始化过本线程（未增加计数），
// UIA 客户端接口是 free-threaded 的，可以直接使用但不需要/不能 CoUninitialize。
func coInitThread() (initialized bool, ok bool) {
	hr, _, _ := procCoInitializeEx.Call(0, coinitMultithreaded)
	switch hr {
	case 0, sFalseResult:
		return true, true
	case rpcEChangedMode:
		return false, true
	default:
		return false, false
	}
}

// vtableSlot 读 COM 接口 vtable 第 index 个槽位的函数指针。
// iface 由 CoCreateInstance / UIA 方法返回并经引用计数保活；先以 unsafe.Pointer
// 读取 vtable 头，再用 unsafe.Add 偏移到槽位——与 detect_windows.go 读 DIB 内存
// 的写法一致，vet 的 unsafepointer 对 COM 场景的告警在此豁免是安全的。
func vtableSlot(iface unsafe.Pointer, index int) uintptr {
	if iface == nil {
		return 0
	}
	ifacePtr := unsafe.Pointer(iface)
	vtbl := *(*unsafe.Pointer)(ifacePtr)
	if vtbl == nil {
		return 0
	}
	return *(*uintptr)(unsafe.Add(vtbl, uintptr(index)*8))
}

// uiaCall 通过 vtable 索引调用接口方法，返回 HRESULT。
func uiaCall(iface unsafe.Pointer, index int, args ...uintptr) uintptr {
	if iface == nil {
		return 1
	}
	fn := vtableSlot(iface, index)
	if fn == 0 {
		return 1
	}
	hr, _, _ := syscall.SyscallN(fn, append([]uintptr{uintptr(iface)}, args...)...)
	return hr
}

// guidFromString 解析 "{...}" GUID 字符串为 16 字节二进制（GUID 内存布局）。
func guidFromString(s string) [16]byte {
	var raw [16]byte
	nibble := func(c byte) byte {
		switch {
		case c >= '0' && c <= '9':
			return c - '0'
		case c >= 'a' && c <= 'f':
			return c - 'a' + 10
		case c >= 'A' && c <= 'F':
			return c - 'A' + 10
		}
		return 0
	}
	bi := 0
	for i := 0; i < len(s) && bi < 32; i++ {
		c := s[i]
		if c == '{' || c == '}' || c == '-' {
			continue
		}
		if bi%2 == 0 {
			raw[bi/2] = nibble(c) << 4
		} else {
			raw[bi/2] |= nibble(c)
		}
		bi++
	}
	var g [16]byte
	copy(g[0:4], []byte{raw[3], raw[2], raw[1], raw[0]}) // Data1 LE
	copy(g[4:6], []byte{raw[5], raw[4]})                 // Data2 LE
	copy(g[6:8], []byte{raw[7], raw[6]})                 // Data3 LE
	copy(g[8:16], raw[8:16])                             // Data4 原序
	return g
}

// uiaElementFromHandle 拿到窗口的 UIA 根元素（调用方拥有，需 Release）。
func uiaElementFromHandle(hwnd uintptr) unsafe.Pointer {
	if hwnd == 0 || uiaPtr == nil {
		return nil
	}
	var elem unsafe.Pointer
	if hr := uiaCall(uiaPtr, uiaIdxElementFromHandle, hwnd, uintptr(unsafe.Pointer(&elem))); hr != 0 {
		return nil
	}
	return elem
}

// uiaBoundingRect 读元素矩形（屏幕物理像素，Win32 RECT）。
func uiaBoundingRect(elem unsafe.Pointer) Rect {
	var wr winRect
	if hr := uiaCall(elem, uiaElemIdxBoundingRect, uintptr(unsafe.Pointer(&wr))); hr != 0 {
		return Rect{}
	}
	w, h := int(wr.Right-wr.Left), int(wr.Bottom-wr.Top)
	if w <= 0 || h <= 0 {
		return Rect{}
	}
	return Rect{X: int(wr.Left), Y: int(wr.Top), W: w, H: h}
}

// uiaBStrProp 读 BSTR 字符串属性（Name / ClassName / LocalizedControlType）。
func uiaBStrProp(elem unsafe.Pointer, index int) string {
	var bstr unsafe.Pointer
	if hr := uiaCall(elem, index, uintptr(unsafe.Pointer(&bstr))); hr != 0 || bstr == nil {
		return ""
	}
	defer procSysFreeString.Call(uintptr(bstr))
	n, _, _ := procSysStringLen.Call(uintptr(bstr))
	if n == 0 {
		return ""
	}
	bstrPtr := unsafe.Pointer(bstr) // SysAllocString 分配的 BSTR，Release 前有效
	return syscall.UTF16ToString(unsafe.Slice((*uint16)(bstrPtr), n))
}

// uiaIntProp 读整型属性（ProcessId / ControlType 等）。
func uiaIntProp(elem unsafe.Pointer, index int) int32 {
	var v int32
	uiaCall(elem, index, uintptr(unsafe.Pointer(&v)))
	return v
}

// uiaLabel 生成"[本地化控件类型] 名称"标签，控件类型缺失时退回类名。
func uiaLabel(elem unsafe.Pointer) string {
	label := uiaBStrProp(elem, uiaElemIdxLocalType)
	if label == "" {
		label = uiaBStrProp(elem, uiaElemIdxClassName)
	}
	if name := uiaBStrProp(elem, uiaElemIdxName); name != "" {
		if label != "" {
			label = fmt.Sprintf("[%s] %s", label, name)
		} else {
			label = name
		}
	}
	return label
}

// uiaDescend 从 root 下钻到包含点、面积最小的可见子控件。
// 所有权：root 由调用方借用（不释放）；返回的 owned 元素归调用方所有，
// 调用方必须 uiaRelease；没有更合适的子控件时返回 nil（不再返回 root）。
// 每层只遍历包含点的兄弟链；替换候选、跳过/结束遍历时立即释放不再使用的引用。
// 准确性规则：过小元素（< minCtlSide²）或比当前节点更大的窗口（阴影/浮层）不作为目标；
// 允许穿过与父等大的容器层（浏览器 UI 树常见 10+ 层），由深度上限兜底。
func uiaDescend(root unsafe.Pointer, px, py int) (owned unsafe.Pointer, rect Rect, label string) {
	if root == nil || uiaWalker == nil {
		return nil, Rect{}, ""
	}
	cur := root
	curRect := uiaBoundingRect(cur)
	curArea := curRect.W * curRect.H
	if curArea <= 0 {
		return nil, Rect{}, ""
	}
	ownedCur := false
	for depth := 0; depth < maxUIADepth && cur != nil; depth++ {
		var best unsafe.Pointer
		var bestRect Rect
		bestArea := 0
		var child unsafe.Pointer
		if hr := uiaCall(uiaWalker, uiaWalkerIdxFirstChild, uintptr(cur), uintptr(unsafe.Pointer(&child))); hr != 0 {
			child = nil
		}
		for hops := 0; child != nil && hops < maxUIASiblings; hops++ {
			cr := uiaBoundingRect(child)
			a := cr.W * cr.H
			if cr.W >= minUICtlSide && cr.H >= minUICtlSide && a < curArea &&
				px >= cr.X && px < cr.X+cr.W && py >= cr.Y && py < cr.Y+cr.H &&
				(best == nil || a < bestArea) {
				if best != nil {
					uiaRelease(best)
				}
				best, bestRect, bestArea = child, cr, a
			}
			var next unsafe.Pointer
			if hr := uiaCall(uiaWalker, uiaWalkerIdxNextSibling, uintptr(child), uintptr(unsafe.Pointer(&next))); hr != 0 {
				next = nil
			}
			if child != best {
				uiaRelease(child)
			}
			child = next
		}
		if child != nil && child != best {
			uiaRelease(child) // 达到兄弟上限后尚未评估的兄弟也要释放
		}
		if best == nil {
			break
		}
		if ownedCur {
			uiaRelease(cur)
		}
		cur, curRect, curArea, ownedCur = best, bestRect, bestArea, true
	}
	if !ownedCur || cur == nil || curRect.W <= 0 {
		if ownedCur {
			uiaRelease(cur)
		}
		return nil, Rect{}, ""
	}
	return cur, curRect, uiaLabel(cur)
}

// uiaRelease 调 IUnknown::Release。
func uiaRelease(ptr unsafe.Pointer) {
	if ptr != nil {
		uiaCall(ptr, 2)
	}
}

// controlRectAtPointCOM 在已初始化 COM 的线程上执行 UIA 探测。
func controlRectAtPointCOM(x, y int) (Rect, string, bool) {
	pt := winPoint{X: int32(x), Y: int32(y)}
	hwnd := windowFromPoint(pt)
	for hops := 0; hwnd != 0 && isOwnWindow(hwnd) && hops < maxDetectHops; hops++ {
		hwnd = windowUnderSkipping(hwnd, &pt)
	}
	if hwnd == 0 {
		return Rect{}, "", false
	}
	if windowCloaked(hwnd) || isDesktopShellWindow(hwnd) {
		return Rect{}, "", false
	}
	root := uiaElementFromHandle(hwnd)
	if root == nil {
		return Rect{}, "", false
	}
	defer uiaRelease(root)
	rootRect := uiaBoundingRect(root)
	if rootRect.W <= 0 || rootRect.H <= 0 {
		if vr := windowVisibleRect(hwnd); vr.W > 0 && vr.H > 0 {
			return vr, windowTitle(hwnd), true
		}
		return Rect{}, "", false
	}
	child, rect, label := uiaDescend(root, x, y)
	if child != nil {
		defer uiaRelease(child)
	}
	if child == nil || rect.W <= 0 || rect.H <= 0 || rect.W > rootRect.W+40 || rect.H > rootRect.H+40 {
		// 没有可用的控件级命中（或异常提供方返回了比根窗口还大的矩形）：
		// 回退到可见窗口矩形（DWM 扩展边框），而不是包含不可见缩放边框的 GetWindowRect。
		if vr := windowVisibleRect(hwnd); vr.W >= minDetectWinSide && vr.H >= minDetectWinSide {
			return vr, windowTitle(hwnd), true
		}
		return rootRect, windowTitle(hwnd), true
	}
	if label == "" {
		label = windowTitle(hwnd)
	}
	return rect, label, true
}

// ControlRectAtPoint 微信式控件级探测入口。
// 1) GDI WindowFromPoint（排除本进程）拿目标应用 HWND；
// 2) UIA ElementFromHandle + ControlViewWalker 下钻到最深控件；
// 3) UIA 不可用 / 下钻失败时回退 GDI 窗口矩形。
// 返回元素矩形（屏幕物理像素）、"[类型] 名称" 标签。
func ControlRectAtPoint(x, y int) (Rect, string, bool) {
	if !uiaEnsure() {
		return WindowRectAtPoint(x, y)
	}
	var rect Rect
	var label string
	var ok bool
	comOK := uiaWithCOM(func() { rect, label, ok = controlRectAtPointCOM(x, y) })
	if !comOK || !ok {
		return WindowRectAtPoint(x, y)
	}
	return rect, label, true
}

// WarmupUIA 预热 UIA：初始化 COM、创建 CUIAutomation 实例并加载 provider。
// 覆盖层打开时后台调用，让用户移动鼠标时的首次探测 <30ms（微信级响应）。
func WarmupUIA() {
	if uiaEnsure() {
		_ = uiaWithCOM(func() {
			// 实际调用一次属性读取，促使 UIA core 加载 provider 缓存。
			if hwnd := foregroundWindowHandle(); hwnd != 0 {
				if root := uiaElementFromHandle(hwnd); root != nil {
					_ = uiaBoundingRect(root)
					uiaRelease(root)
				}
			}
		})
	}
}
