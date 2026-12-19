//go:build js && wasm

package platform

import "github.com/lishuangquan1987/tol/internal/i18n"

// MD5Result 是在线反查渠道的结果（Web 端不会产生结果）。
type MD5Result struct {
	Provider  string
	Plaintext string
	Found     bool
}

// LookupMD5 在 Web 构建中不可用：浏览器端不做网络代理桥，直接返回
// "需桌面端"错误，由 UI 层置灰入口并提示原因。
func LookupMD5(hash string, md5decryptKey string) ([]MD5Result, error) {
	return nil, i18n.E("common.desktop_only")
}
