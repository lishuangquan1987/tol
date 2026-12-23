//go:build js && wasm

package ui

import (
	mgo "github.com/egoist/mygo/ui"
)

// Web 构建桩：仓库树的抓取 / 下载在浏览器端不可用。
// gh 页的浏览卡片已被 platform.IsDesktop() 分流隐藏，不会触达这些入口。
func (a *App) runGhSearch() {}

func (a *App) runGhSearchPage(page int) {}

func (a *App) ghToggleRepo(ni int, refresh bool) {}

func (a *App) ghToggleRelease(ni, ri int) {}

func (a *App) ghRefreshRelease(ni, ri int) {}

func (a *App) ghDownloadAsset(ni, ri, ai int) {}

// ghCancelDownload 在 Web 端无下载可取消（附件下载为桌面专属）。
func (a *App) ghCancelDownload() {}

func (a *App) openDownload(path string, withFolder bool) {}

func (a *App) ghFetchAvatar(url string) mgo.ImageSource { return nil }
