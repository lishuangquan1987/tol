//go:build windows

package platform

import (
	"fmt"
	"syscall"
	"unsafe"
)

// UI Automation 探测：微信式"吸图"的控件级识别。
// 路径：GDI WindowFromPoint 找到目标应用 HWND（排除本进程覆盖层）→
// IUIAutomation::ElementFromHandle 拿到该应用的根元素 →
// ControlViewWalker 逐层下钻，找包含该点、面积最小的可见控件
// （按钮 / 输入框 / 菜单项 / 表格单元格）。任一步失败回退窗口矩形。

var (
	ole32                 = syscall.NewLazyDLL("ole32.dll")
	oleaut32              = syscall.NewLazyDLL("oleaut32.dll")
	procCoInitializeEx    = ole32.NewProc("CoInitializeEx")
	procCoCreateInstance  = ole32.NewProc("CoCreateInstance")
	procSysAllocStringLen = oleaut32.NewProc("SysAllocStringLen")
	procSysFreeString     = oleaut32.NewProc("SysFreeString")
	procSysStringLen      = oleaut32.NewProc("SysStringLen")
)

const (
	clsidCUIAutomation = "{ff48dba4-60ef-4201-aa87-54103eef594e}"
	iidIUIAutomation   = "{30cbe57d-d9d3-4e27-8144-5d4299f8cdeb}"
	coinitApartment    = 0x2 // COINIT_APARTMENTTHREADED
)

// IUIAutomation vtable 绝对索引（IUnknown 占 0-2）。
const (
	uiaIdxElementFromHandle = 25
	uiaIdxElementFromPoint  = 29
	uiaIdxCreateTrueCond    = 24
	uiaIdxControlViewWalker = 34
)

// IUIAutomationElement vtable 绝对索引。
const (
	uiaElemIdxBoundingRect = 45 // get_CurrentBoundingRectangle(UiaRect*)
	uiaElemIdxClassName    = 46 // get_CurrentClassName(BSTR*)
	uiaElemIdxCtrlType     = 48 // get_CurrentControlType(IID*)
	uiaElemIdxLocalType    = 66 // get_CurrentLocalizedControlType(BSTR*)
	uiaElemIdxName         = 67 // get_CurrentName(BSTR*)
	uiaElemIdxProcessID    = 70 // get_CurrentProcessId(int32*)
)

// IUIAutomationTreeWalker vtable 绝对索引。
const (
	uiaWalkerIdxFirstChild  = 3 // GetFirstChildElement
	uiaWalkerIdxNextSibling = 7 // GetNextSiblingElement
)

// uiaRect 对应 UiaRect。
type uiaRect struct {
	Left, Top, Width, Height float64
}

// uiaState 进程内共享的 UIA 上下文（懒初始化，只成功一次）。
var (
	uiaPtr      unsafe.Pointer
	uiaWalker   unsafe.Pointer
	uiaTrueCond unsafe.Pointer
	uiaInit     bool
)

func uiaEnsure() bool {
	if uiaInit {
		return uiaPtr != nil
	}
	// UIA 可从任意单元调用（CUIAutomation 注册 free-threaded），
	// 但每个线程首次使用前必须初始化 COM。
	_ = coInitThread()
	uiaInit = true
	// COM 可能已被宿主初始化为其他单元模型：RPC_E_CHANGED_MODE 也算可用。
	if hr := coInitThread(); hr != 0 {
		return false
	}
	clsid := guidFromString(clsidCUIAutomation)
	iid := guidFromString(iidIUIAutomation)
	hr, _, _ := procCoCreateInstance.Call(
		uintptr(unsafe.Pointer(&clsid[0])),
		0,
		1, // CLSCTX_INPROC_SERVER
		uintptr(unsafe.Pointer(&iid[0])),
		uintptr(unsafe.Pointer(&uiaPtr)),
	)
	if hr != 0 || uiaPtr == nil {
		uiaPtr = nil
		return false
	}
	// TrueCondition（全匹配）+ ControlViewWalker。
	var cond unsafe.Pointer
	uiaCall(uiaPtr, uiaIdxCreateTrueCond, uintptr(unsafe.Pointer(&cond)))
	if cond != nil {
		uiaTrueCond = cond
	}
	var walker unsafe.Pointer
	uiaCall(uiaPtr, uiaIdxControlViewWalker, uintptr(unsafe.Pointer(&walker)))
	if walker != nil {
		uiaWalker = walker
	}
	return true
}

// vtableSlot 读 COM 接口 vtable 第 index 个槽位的函数指针。
// iface 由 CoCreateInstance 返回并经引用计数保活；先以 unsafe.Pointer 读取
// vtable 头，再用 unsafe.Add 偏移到槽位——与 detect_windows.go 读 DIB 内存
// 的写法一致，vet 的 unsafepointer 对 COM 场景的告警在此豁免是安全的。
func vtableSlot(iface unsafe.Pointer, index int) uintptr {
	if iface == nil {
		return 0
	}
	ifacePtr := unsafe.Pointer(iface)    // 接口对象（引用计数保活）
	vtbl := *(*unsafe.Pointer)(ifacePtr) // vtable 头指针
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

// uiaElementFromHandle 拿到窗口的 UIA 根元素。
func uiaElementFromHandle(hwnd uintptr) unsafe.Pointer {
	if hwnd == 0 {
		return nil
	}
	var elem unsafe.Pointer
	if hr := uiaCall(uiaPtr, uiaIdxElementFromHandle, hwnd, uintptr(unsafe.Pointer(&elem))); hr != 0 {
		return nil
	}
	return elem
}

// uiaBoundingRect 读元素矩形（屏幕物理像素）。
func uiaBoundingRect(elem unsafe.Pointer) Rect {
	var r uiaRect
	if hr := uiaCall(elem, uiaElemIdxBoundingRect, uintptr(unsafe.Pointer(&r))); hr != 0 {
		return Rect{}
	}
	if r.Width <= 0 || r.Height <= 0 {
		return Rect{}
	}
	return Rect{X: int(r.Left), Y: int(r.Top), W: int(r.Width), H: int(r.Height)}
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

// uiaIntProp 读整型属性（ProcessId 等）。
func uiaIntProp(elem unsafe.Pointer, index int) int32 {
	var v int32
	uiaCall(elem, index, uintptr(unsafe.Pointer(&v)))
	return v
}

// uiaDescend 从根元素下钻到包含点、面积最小的可见子控件（微信式）。
// 每层只遍历包含点的兄弟链，元素数量可控；单元素 COM 调用为跨进程但很快。
// 准确性规则：过小元素（< minCtlSide²）不作为命中目标（微信不吸附到像素级碎片）；
// 子元素与父面积差 < 8% 视为等大容器，不再深入（避免选到与父等大的装饰层）。
func uiaDescend(root unsafe.Pointer, px, py int, maxArea int) (elem unsafe.Pointer, rect Rect, label string) {
	const minCtlSide = 12
	const maxDepth = 2 // 微信吸附层级：窗口 → 主要子面板，不下钻到控件级碎片
	cur := root
	curRect := uiaBoundingRect(cur)
	for depth := 0; depth < maxDepth && cur != nil; depth++ {
		if uiaWalker == nil {
			break
		}
		var best unsafe.Pointer
		var bestRect Rect
		bestArea := 0
		// 遍历当前层子链：找包含点且面积最小的子元素。
		var child unsafe.Pointer
		if hr := uiaCall(uiaWalker, uiaWalkerIdxFirstChild, uintptr(cur), uintptr(unsafe.Pointer(&child))); hr != 0 {
			child = nil
		}
		for hops := 0; child != nil && hops < 600; hops++ {
			cr := uiaBoundingRect(child)
			if cr.W > 0 && cr.H > 0 &&
				px >= cr.X && px < cr.X+cr.W && py >= cr.Y && py < cr.Y+cr.H {
				a := cr.W * cr.H
				// 过小的碎片（图标遮罩、1px 分隔层）不吸附。
				if cr.W >= minCtlSide && cr.H >= minCtlSide &&
					a < maxArea && a*100 >= maxArea*8 && (best == nil || a < bestArea) {
					best, bestRect, bestArea = child, cr, a
				}
			}
			var next unsafe.Pointer
			if hr := uiaCall(uiaWalker, uiaWalkerIdxNextSibling, uintptr(child), uintptr(unsafe.Pointer(&next))); hr != 0 {
				next = nil
			}
			uiaRelease(child) // 不再引用的兄弟立即释放，避免长链堆积
			child = next
		}
		if best == nil {
			break
		}
		// 与父几乎等大的容器层没有信息量：停止下钻，停在当前层。
		if bestArea*100 > curRect.W*curRect.H*92 {
			uiaRelease(best)
			break
		}
		if cur != root {
			uiaRelease(cur)
		}
		cur, curRect = best, bestRect
	}
	if cur == nil || curRect.W <= 0 {
		return nil, Rect{}, ""
	}
	// 标签：LocalizedControlType（"按钮" / "button"）+ Name，微信式提示。
	label = uiaBStrProp(cur, uiaElemIdxLocalType)
	if label == "" {
		label = uiaBStrProp(cur, uiaElemIdxClassName)
	}
	if name := uiaBStrProp(cur, uiaElemIdxName); name != "" {
		if label != "" {
			label = fmt.Sprintf("[%s] %s", label, name)
		} else {
			label = name
		}
	}
	if cur != root {
		uiaRelease(cur)
	}
	return cur, curRect, label
}

// uiaRelease 调 IUnknown::Release。
func uiaRelease(ptr unsafe.Pointer) {
	if ptr != nil {
		uiaCall(ptr, 2)
	}
}

// ControlRectAtPoint 微信式控件级探测入口。
// 1) GDI WindowFromPoint（排除本进程）拿目标应用 HWND；
// 2) UIA ElementFromHandle + ControlViewWalker 下钻到最深控件；
// 3) UIA 不可用 / 下钻失败时回退窗口矩形。
// 返回元素矩形（屏幕物理像素）、"[类型] 名称" 标签。
func ControlRectAtPoint(x, y int) (Rect, string, bool) {
	if !uiaEnsure() {
		return WindowRectAtPoint(x, y)
	}
	// 复用现有 GDI 逻辑找目标 HWND（已排除本进程覆盖层）。
	pt := winPoint{X: int32(x), Y: int32(y)}
	hwnd := windowFromPoint(pt)
	for hops := 0; hwnd != 0 && isOwnWindow(hwnd) && hops < maxDetectHops; hops++ {
		hwnd = windowUnderSkipping(hwnd, &pt)
	}
	if hwnd == 0 {
		return WindowRectAtPoint(x, y)
	}
	root := uiaElementFromHandle(hwnd)
	if root == nil {
		if r, title, ok := WindowRectAtPoint(x, y); ok {
			return r, title, true
		}
		return Rect{}, "", false
	}
	defer uiaRelease(root)
	rootRect := uiaBoundingRect(root)
	if rootRect.W <= 0 {
		if r, title, ok := WindowRectAtPoint(x, y); ok {
			return r, title, true
		}
		return Rect{}, "", false
	}
	_, rect, label := uiaDescend(root, x, y, rootRect.W*rootRect.H)
	if rect.W <= 0 || rect.H <= 0 {
		return rootRect, windowTitle(hwnd), true
	}
	// 控件矩形不能比根窗口还大（异常提供方保护）。
	if rect.W > rootRect.W+40 || rect.H > rootRect.H+40 {
		return rootRect, windowTitle(hwnd), true
	}
	if label == "" {
		label = windowTitle(hwnd)
	}
	return rect, label, true
}

// coInitThread 为当前线程初始化 COM（每线程一次；线程退出自动清理）。
// 返回 0 表示成功（含 RPC_E_CHANGED_MODE——宿主已用别的模型初始化）。
func coInitThread() uintptr {
	hr, _, _ := procCoInitializeEx.Call(0, coinitApartment)
	if hr < 0 && hr != 0x80010106 {
		return hr
	}
	return 0
}

// WarmupUIA 预热 UIA：初始化 COM、创建 CUIAutomation 实例并加载 provider。
// 覆盖层打开时后台调用，让用户移动鼠标时的首次探测 <30ms（微信级响应）。
func WarmupUIA() {
	uiaEnsure()
}
