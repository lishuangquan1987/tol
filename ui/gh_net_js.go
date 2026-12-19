//go:build js && wasm

package ui

import (
	"github.com/lishuangquan1987/tol/internal/tools/ghx"
)

// Web 构建桩：仓库浏览的抓取 / 下载函数在浏览器端不可用。
// gh 页的浏览卡片已被 platform.IsDesktop() 分流隐藏，不会触达这里。
func ghAPIGet(url string) ([]byte, error) { return nil, errWebStub }

func (a *App) ensureProbes() []ghx.MirrorProbe { return nil }

func (a *App) downloadViaMirrors(asset ghx.Asset, fallbacks []string, outPath string, progress func(percent int)) (string, error) {
	return "", errWebStub
}

type webStubError struct{}

func (webStubError) Error() string { return "web build has no network bridge" }

var errWebStub = webStubError{}
