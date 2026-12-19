//go:build windows

package platform

import "syscall"

var (
	user32Cursor = syscall.NewLazyDLL("user32.dll")
	procLoadCursorW   = user32Cursor.NewProc("LoadCursorW")
	procSetCursor     = user32Cursor.NewProc("SetCursor")
)

// IDC_* 光标资源常量。
const (
	idcArrow    = 32512
	idcCross    = 32515
	idcSizeAll  = 32516
	idcSizeNESW = 32542
	idcSizeNS   = 32545
	idcSizeNWSE = 32642
	idcSizeWE   = 32646
)

var cursorCache = map[int]uintptr{}

func loadCursor(id int) uintptr {
	if c, ok := cursorCache[id]; ok {
		return c
	}
	h, _, _ := procLoadCursorW.Call(0, uintptr(id))
	cursorCache[id] = h
	return h
}

// SetCursorShape 立即设置窗口内光标形状（微信式边缘缩放 / 移动 / 十字）。
// shape: "cross" / "move" / "nwse" / "nesw" / "ns" / "ew" / "arrow"。
// 截图覆盖层是自绘窗口，不走系统控件的 WM_SETCURSOR，需手动 SetCursor。
func SetCursorShape(shape string) {
	var id int
	switch shape {
	case "move":
		id = idcSizeAll
	case "nwse":
		id = idcSizeNWSE
	case "nesw":
		id = idcSizeNESW
	case "ns":
		id = idcSizeNS
	case "ew":
		id = idcSizeWE
	case "arrow":
		id = idcArrow
	default:
		id = idcCross
	}
	procSetCursor.Call(loadCursor(id))
}
