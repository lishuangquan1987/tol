//go:build js && wasm

package platform

import (
	"net/url"
	"strings"
	"syscall/js"
)

func localStorage() js.Value {
	defer func() { _ = recover() }()
	return js.Global().Get("localStorage")
}

// StoreGet 从浏览器 localStorage 读取字符串值。沙箱 / 隐私模式下不可用时返回 false。
func StoreGet(key string) (v string, ok bool) {
	defer func() { _ = recover() }()
	ls := localStorage()
	if ls.IsUndefined() || ls.IsNull() {
		return "", false
	}
	item := ls.Call("getItem", "tol:"+key)
	if item.Type() != js.TypeString {
		return "", false
	}
	return item.String(), true
}

// StoreSet 把字符串值写入浏览器 localStorage。
func StoreSet(key, value string) error {
	defer func() { _ = recover() }()
	ls := localStorage()
	if ls.IsUndefined() || ls.IsNull() {
		return ErrUnsupported
	}
	ls.Call("setItem", "tol:"+key, value)
	return nil
}

// StoreDelete 删除浏览器 localStorage 里的值。
func StoreDelete(key string) {
	defer func() { _ = recover() }()
	ls := localStorage()
	if ls.IsUndefined() || ls.IsNull() {
		return
	}
	ls.Call("removeItem", "tol:"+key)
}

func location() js.Value {
	defer func() { _ = recover() }()
	return js.Global().Get("location")
}

func locationPart(name string) string {
	defer func() { _ = recover() }()
	v := location().Get(name)
	if v.Type() != js.TypeString {
		return ""
	}
	return v.String()
}

// URLParam 读取页面地址（query 与 hash 里的 params）中的参数。
func URLParam(name string) string {
	search := locationPart("search")
	hash := locationPart("hash")
	if i := strings.IndexByte(hash, '?'); i >= 0 {
		hash = hash[i:]
	} else if strings.HasPrefix(hash, "#") && strings.Contains(hash, "=") {
		hash = "?" + hash[1:]
	} else {
		hash = ""
	}
	for _, raw := range []string{search, hash} {
		if raw == "" {
			continue
		}
		if q, err := url.ParseQuery(strings.TrimPrefix(raw, "?")); err == nil {
			if v := q.Get(name); v != "" {
				return v
			}
		}
	}
	return ""
}

// PageURL 返回当前页面的 origin + pathname（去掉 query / hash），用于生成分享链接。
func PageURL() string {
	origin := locationPart("origin")
	path := locationPart("pathname")
	if origin == "" || origin == "null" {
		return ""
	}
	return strings.TrimRight(origin, "/") + path
}

// PickFile 在浏览器里没有同步的系统文件选择对话框；页面提示用户拖入文件。
func PickFile(string, []FileFilter) (string, error) { return "", ErrUnsupported }

// SaveFile 在浏览器里触发一次下载。
func SaveFile(_ string, defaultName string, data []byte) (string, error) {
	defer func() { _ = recover() }()
	if defaultName == "" {
		defaultName = "download"
	}
	ua := js.Global().Get("Uint8Array").New(len(data))
	js.CopyBytesToJS(ua, data)
	blob := js.Global().Get("Blob").New([]any{ua})
	href := js.Global().Get("URL").Call("createObjectURL", blob)
	doc := js.Global().Get("document")
	a := doc.Call("createElement", "a")
	a.Set("href", href)
	a.Set("download", defaultName)
	doc.Get("body").Call("appendChild", a)
	a.Call("click")
	a.Call("remove")
	js.Global().Get("URL").Call("revokeObjectURL", href)
	return defaultName, nil
}

// ReadClipboardImage 在浏览器中无法同步读取系统剪贴板的图片；由页面交互降级。
func ReadClipboardImage() []byte { return nil }

// IsDesktop 报告当前是否为桌面端构建。
func IsDesktop() bool { return false }

// ReadFile 在浏览器端无法按路径读取本地文件。
func ReadFile(string) ([]byte, error) { return nil, ErrUnsupported }

// WriteClipboardImage 在浏览器端不直接写系统剪贴板（需要用户手势与 Clipboard API）。
func WriteClipboardImage([]byte) error { return ErrUnsupported }

// ViewportWidth 返回浏览器视口宽度（CSS 像素）；不可用时返回 0。
func ViewportWidth() int {
	defer func() { _ = recover() }()
	return js.Global().Get("innerWidth").Int()
}
