//go:build js && wasm

package platform

// ReadMD5DecryptKey 在浏览器端没有本地偏好文件，返回空串。
func ReadMD5DecryptKey() string { return "" }
