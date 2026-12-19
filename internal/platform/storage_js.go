//go:build js && wasm

package platform

import (
	"errors"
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

// StoreSet 把字符串值写入浏览器 localStorage；配额已满或隐私模式拒绝时返回错误。
func StoreSet(key, value string) (err error) {
	defer func() {
		if recover() != nil {
			err = errors.New("localStorage write failed")
		}
	}()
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

// SetURLParam 更新浏览器地址里的 query 参数（value 为空则删除），保留其它参数与 hash，
// 用 history.replaceState 原地更新，不刷新页面也不产生新的浏览历史。
func SetURLParam(name, value string) {
	defer func() { _ = recover() }()
	if name == "" {
		return
	}
	href := locationPart("href")
	if href == "" {
		return
	}
	u, err := url.Parse(href)
	if err != nil {
		return
	}
	q := u.Query()
	if value == "" {
		q.Del(name)
	} else {
		q.Set(name, value)
	}
	u.RawQuery = q.Encode()
	js.Global().Get("history").Call("replaceState", js.Null(), "", u.String())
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

// SaveFileFor 与 SaveFile 相同；Web 端没有系统父窗口概念，忽略 parent。
func SaveFileFor(title, defaultName string, data []byte, _ any) (string, error) {
	return SaveFile(title, defaultName, data)
}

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

// WriteClipboardText 在浏览器端不直接写系统剪贴板（需要用户手势与 Clipboard API）。
func WriteClipboardText(string) error { return ErrUnsupported }

// ViewportWidth 返回浏览器视口宽度（CSS 像素）；不可用时返回 0。
func ViewportWidth() int {
	defer func() { _ = recover() }()
	return js.Global().Get("innerWidth").Int()
}

func pickFileData(_ string, filters []FileFilter, done func(name string, data []byte, err error)) {
	safeDone := func(name string, data []byte, err error) {
		defer func() { _ = recover() }()
		done(name, data, err)
	}
	defer func() {
		if r := recover(); r != nil {
			safeDone("", nil, ErrUnsupported)
		}
	}()
	doc := js.Global().Get("document")
	if doc.IsUndefined() || doc.IsNull() {
		safeDone("", nil, ErrUnsupported)
		return
	}
	input := doc.Call("createElement", "input")
	input.Set("type", "file")
	var exts []string
	for _, f := range filters {
		for _, e := range f.Exts {
			exts = append(exts, "."+strings.TrimPrefix(strings.ToLower(e), "."))
		}
	}
	if len(exts) > 0 {
		input.Set("accept", strings.Join(exts, ","))
	}
	input.Set("style", "display:none")
	var onChange js.Func
	onChange = js.FuncOf(func(this js.Value, args []js.Value) any {
		defer onChange.Release()
		files := input.Get("files")
		if files.IsUndefined() || files.IsNull() || files.Length() == 0 {
			input.Call("remove")
			safeDone("", nil, nil)
			return nil
		}
		file := files.Index(0)
		name := file.Get("name").String()
		input.Call("remove")
		var onOK, onFail js.Func
		onOK = js.FuncOf(func(this js.Value, args []js.Value) any {
			defer onOK.Release()
			defer onFail.Release()
			if len(args) == 0 {
				safeDone(name, nil, ErrUnsupported)
				return nil
			}
			u8 := js.Global().Get("Uint8Array").New(args[0])
			data := make([]byte, u8.Length())
			js.CopyBytesToGo(data, u8)
			safeDone(name, data, nil)
			return nil
		})
		onFail = js.FuncOf(func(this js.Value, args []js.Value) any {
			defer onOK.Release()
			defer onFail.Release()
			err := errors.New("file read failed")
			if len(args) > 0 {
				if msg := args[0].Get("message"); msg.Type() == js.TypeString {
					err = errors.New(msg.String())
				}
			}
			safeDone(name, nil, err)
			return nil
		})
		file.Call("arrayBuffer").Call("then", onOK, onFail)
		return nil
	})
	input.Set("onchange", onChange)
	doc.Get("body").Call("appendChild", input)
	input.Call("click")
}

func readClipboardImageAsync(done func(data []byte, err error)) {
	safeDone := func(data []byte, err error) {
		defer func() { _ = recover() }()
		done(data, err)
	}
	defer func() {
		if r := recover(); r != nil {
			safeDone(nil, ErrUnsupported)
		}
	}()
	nav := js.Global().Get("navigator")
	if nav.IsUndefined() || nav.IsNull() {
		safeDone(nil, ErrUnsupported)
		return
	}
	clip := nav.Get("clipboard")
	if clip.IsUndefined() || clip.IsNull() || !clip.Get("read").Truthy() {
		safeDone(nil, ErrUnsupported)
		return
	}
	var onRead, onReadFail js.Func
	onRead = js.FuncOf(func(this js.Value, args []js.Value) any {
		defer onRead.Release()
		defer onReadFail.Release()
		if len(args) == 0 {
			safeDone(nil, nil)
			return nil
		}
		items := args[0]
		for i := 0; i < items.Length(); i++ {
			item := items.Index(i)
			types := item.Get("types")
			for j := 0; j < types.Length(); j++ {
				typ := types.Index(j).String()
				if !strings.HasPrefix(typ, "image/") {
					continue
				}
				blob := item.Call("getType", typ)
				var onBuf, onBufFail js.Func
				onBuf = js.FuncOf(func(this js.Value, args []js.Value) any {
					defer onBuf.Release()
					defer onBufFail.Release()
					if len(args) == 0 {
						safeDone(nil, ErrUnsupported)
						return nil
					}
					u8 := js.Global().Get("Uint8Array").New(args[0])
					data := make([]byte, u8.Length())
					js.CopyBytesToGo(data, u8)
					safeDone(data, nil)
					return nil
				})
				onBufFail = js.FuncOf(func(this js.Value, args []js.Value) any {
					defer onBuf.Release()
					defer onBufFail.Release()
					safeDone(nil, errors.New("clipboard read failed"))
					return nil
				})
				blob.Call("arrayBuffer").Call("then", onBuf, onBufFail)
				return nil
			}
		}
		safeDone(nil, nil)
		return nil
	})
	onReadFail = js.FuncOf(func(this js.Value, args []js.Value) any {
		defer onRead.Release()
		defer onReadFail.Release()
		safeDone(nil, errors.New("clipboard permission denied"))
		return nil
	})
	clip.Call("read").Call("then", onRead, onReadFail)
}
