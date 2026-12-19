//go:build !js

package ui

import (
	"fmt"
	"strings"

	"github.com/lishuangquan1987/tol/internal/i18n"
	"github.com/lishuangquan1987/tol/internal/tools/ghx"
)

// ghRelOpen 记录 release 折叠展开状态（键 ni/ri，仅主线程读写）。
// App 的 map 字段，见 app.go ghRelOpen。

// runGhSearch 搜索（Enter 或按钮）：新关键字重置树；同关键字且有结果用缓存。
func (a *App) runGhSearch() {
	lang := a.lang.Peek()
	query := strings.TrimSpace(a.ghQuery.Peek())
	if query == "" {
		a.ghBrowseErr.Set(i18n.T(lang, "err.ghx.empty_search"))
		return
	}
	if a.ghQueryText == query && len(a.ghTree) > 0 {
		return // 已有同一关键字的结果：缓存即用
	}
	a.ghQueryText = query
	a.ghTree = nil
	a.ghRelOpen = map[string]bool{}
	a.ghDownloads = map[string]string{}
	a.ghDlRev.Set(a.ghDlRev.Peek() + 1)
	a.runGhSearchPage(1)
}

// runGhSearchPage 拉取指定页的搜索结果（竞速通道，后台执行）。
func (a *App) runGhSearchPage(page int) {
	if a.ghDownloading || page < 1 || a.ghQueryText == "" {
		return
	}
	a.ghBrowseErr.Set("")
	a.ghBrowseMsg.Set(i18n.T(a.lang.Peek(), "gh.searching"))
	a.ghTree = nil
	a.ghTreeRev.Set(a.ghTreeRev.Peek() + 1)
	url := ghx.SearchAPIURL(a.ghQueryText, ghSearchPerPage, page)
	go func() {
		body, err := ghAPIGet(url)
		if err != nil {
			a.postUI(func() {
				a.ghBrowseMsg.Set("")
				a.ghBrowseErrR = err
				a.ghBrowseErr.Set(a.errText(err))
			})
			return
		}
		repos, perr := ghx.ParseRepoSearch(body)
		if perr != nil {
			a.postUI(func() {
				a.ghBrowseMsg.Set("")
				a.ghBrowseErrR = perr
				a.ghBrowseErr.Set(a.errText(perr))
			})
			return
		}
		a.postUI(func() {
			nodes := make([]ghRepoNode, len(repos))
			for i, r := range repos {
				nodes[i] = ghRepoNode{Repo: r}
			}
			a.ghTree = nodes
			a.ghPage = page
			// 满页说明大概率还有下一页（GitHub 语义：不足一页即到底）
			a.ghHasMore = len(repos) >= ghSearchPerPage
			a.ghBrowseMsg.Set("")
			a.ghBrowseErr.Set("")
			a.ghTreeRev.Set(a.ghTreeRev.Peek() + 1)
		})
	}()
}

// ghToggleRepo 展开 / 折叠仓库节点。展开且未获取过 Releases 时自动拉取；
// refresh 为 true 时强制重取（点刷新按钮）。
func (a *App) ghToggleRepo(ni int, refresh bool) {
	if ni < 0 || ni >= len(a.ghTree) || a.ghDownloading {
		return
	}
	node := &a.ghTree[ni]
	if !refresh {
		node.Expanded = !node.Expanded
		a.ghTreeRev.Set(a.ghTreeRev.Peek() + 1)
		if !node.Expanded {
			return
		}
		// 已获取过（含空列表）：缓存即用
		if node.Releases != nil || node.Loading {
			return
		}
	} else {
		node.Expanded = true
		if node.Loading {
			return
		}
	}
	// 展开且未获取过（或刷新）：后台拉取
	node.Loading = true
	node.Err = ""
	node.ErrRaw = nil
	node.RefreshGen++
	gen := node.RefreshGen
	full := node.Repo.FullName
	a.ghTreeRev.Set(a.ghTreeRev.Peek() + 1)
	url := ghx.ReleasesAPIURL(full)
	go func() {
		body, err := ghAPIGet(url)
		if err != nil {
			a.postUI(func() {
				if ni >= len(a.ghTree) || a.ghTree[ni].RefreshGen != gen {
					return // 节点已刷新过：丢弃过期响应
				}
				n := &a.ghTree[ni]
				n.Loading = false
				n.ErrRaw = err
				n.Err = a.errText(err)
				a.ghTreeRev.Set(a.ghTreeRev.Peek() + 1)
			})
			return
		}
		rels, perr := ghx.ParseReleases(body)
		if perr != nil {
			a.postUI(func() {
				if ni >= len(a.ghTree) || a.ghTree[ni].RefreshGen != gen {
					return
				}
				n := &a.ghTree[ni]
				n.Loading = false
				n.ErrRaw = perr
				n.Err = a.errText(perr)
				a.ghTreeRev.Set(a.ghTreeRev.Peek() + 1)
			})
			return
		}
		a.postUI(func() {
			if ni >= len(a.ghTree) || a.ghTree[ni].RefreshGen != gen {
				return
			}
			n := &a.ghTree[ni]
			n.Loading = false
			n.Releases = rels
			a.ghTreeRev.Set(a.ghTreeRev.Peek() + 1)
		})
	}()
}

// ghToggleRelease 展开 / 折叠某仓库的某个 release（纯内存切换，无需请求）。
func (a *App) ghToggleRelease(ni, ri int) {
	if ni < 0 || ni >= len(a.ghTree) {
		return
	}
	key := ghRelKey(ni, ri)
	a.ghRelOpen[key] = !a.ghRelOpen[key]
	if !a.ghRelOpen[key] {
		a.ghTreeRev.Set(a.ghTreeRev.Peek() + 1)
		return
	}
	// 首次展开附件区：附带一次镜像探测（缓存测速结果，竞速下载也会再刷新）
	if len(a.ghProbes) == 0 && !a.ghDownloading {
		go func() {
			probes := probeMirrors()
			a.postUI(func() { a.ghProbes = probes })
		}()
	}
	a.ghTreeRev.Set(a.ghTreeRev.Peek() + 1)
}

// ghRefreshRelease 强制重取某仓库的 releases（刷新按钮，含 assets）。
func (a *App) ghRefreshRelease(ni, ri int) {
	a.ghToggleRepo(ni, true)
}

// ghDownloadAsset 竞速下载附件：全部候选镜像同时请求，最先成功者胜出。
// 进度与结果按附件键写入 ghDownloads。
func (a *App) ghDownloadAsset(ni, ri, ai int) {
	if a.ghDownloading || ni < 0 || ni >= len(a.ghTree) {
		return
	}
	node := &a.ghTree[ni]
	if ri < 0 || ri >= len(node.Releases) {
		return
	}
	rel := node.Releases[ri]
	if ai < 0 || ai >= len(rel.Assets) {
		return
	}
	asset := rel.Assets[ai]
	key := ghAssetKey(ni, rel.TagName, asset.Name)
	a.ghDownloading = true
	a.ghBrowseErr.Set("")
	a.ghDownloads[key] = "running:0"
	a.ghDlRev.Set(a.ghDlRev.Peek() + 1)
	lang := a.lang.Peek()
	go func() {
		fallbacks := ghx.MirrorFallbacks(a.ghProbes)
		path, err := a.downloadViaMirrors(asset, fallbacks, "", func(percent int) {
			a.postUI(func() {
				a.ghDownloads[key] = fmt.Sprintf("running:%d", percent)
				a.ghDlRev.Set(a.ghDlRev.Peek() + 1)
			})
		})
		a.postUI(func() {
			a.ghDownloading = false
			if err != nil {
				a.ghDownloads[key] = "failed"
				a.ghBrowseErrR = err
				a.ghBrowseErr.Set(a.errText(err))
				a.ghDlRev.Set(a.ghDlRev.Peek() + 1)
				return
			}
			_ = lang
			a.ghBrowseErr.Set("")
			a.ghDownloads[key] = "done:" + path
			a.ghDlRev.Set(a.ghDlRev.Peek() + 1)
		})
	}()
}
