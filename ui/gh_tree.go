//go:build !js

package ui

import (
	"fmt"
	"strings"

	mygo "github.com/egoist/mygo"

	"github.com/lishuangquan1987/tol/internal/i18n"
	"github.com/lishuangquan1987/tol/internal/tools/ghx"
)

// ghRelOpen 记录 release 折叠展开状态（键 ni/ri，仅主线程读写）。
// App 的 map 字段，见 app.go ghRelOpen。

// ghSearchAPI 是仓库搜索的网络入口；默认直连 ghAPIGet，测试可替换为桩。
var ghSearchAPI = ghAPIGet

// ghReleasesAPI 是仓库 Releases 的网络入口；默认直连 ghAPIGet，测试可替换为桩。
var ghReleasesAPI = ghAPIGet

// ghSaveDialog 是附件保存对话框入口；测试可替换为桩以覆盖确认 / 取消路径。
var ghSaveDialog = func(opts mygo.SaveDialogOptions) (string, error) { return mygo.Dialog.Save(opts) }

// ghDownloadViaMirrors 是附件下载入口；默认走竞速镜像下载，测试可替换为桩以
// 确定性驱动进度 / 完成回调。
var ghDownloadViaMirrors = func(a *App, asset ghx.Asset, fallbacks []string, outPath string, progress func(int)) (string, error) {
	return a.downloadViaMirrors(asset, fallbacks, outPath, progress)
}

// setGhBrowseMsg 以文案 key 记录浏览区进度提示（如 "gh.searching"），语言切换后
// 按当前语言重译；空 key 清空提示。
func (a *App) setGhBrowseMsg(key string) {
	a.ghBrowseMsgKey = key
	if key == "" {
		a.ghBrowseMsg.Set("")
		return
	}
	a.ghBrowseMsg.Set(i18n.T(a.lang.Peek(), key))
}

// cancelGhDownload 让进行中的附件下载回调失效并解除浏览区的下载占位：新搜索 /
// 翻页 / 展开仓库时调用。后台网络流无法从 UI 层中止，但其进度与结果不会再写入
// 新的搜索结果，也不会恢复旧的 ghDownloading 状态。
func (a *App) cancelGhDownload() {
	if !a.ghDownloading {
		return
	}
	a.ghDownloadGen++
	a.ghDownloading = false
	for k, v := range a.ghDownloads {
		if strings.HasPrefix(v, "running:") {
			delete(a.ghDownloads, k)
		}
	}
	a.clearGhDownloadNotice()
	a.ghDlRev.Set(a.ghDlRev.Peek() + 1)
}

// clearGhDownloadNotice 清掉「已有下载进行中」的浏览区提示（不触碰搜索进度提示）。
func (a *App) clearGhDownloadNotice() {
	if !a.ghDlBusyNotified {
		return
	}
	a.ghDlBusyNotified = false
	if a.ghBrowseMsgKey == "gh.dl_busy" {
		a.setGhBrowseMsg("")
	}
}

// runGhSearch 搜索（Enter 或按钮）：新关键字重置树；同关键字且有结果用缓存。
// 新搜索会作废进行中的下载占位（见 cancelGhDownload），并在发请求前重置
// 页码 / 是否还有下一页 / 树版本，避免下载中搜索时页面停在旧页码或空白。
func (a *App) runGhSearch() {
	query := strings.TrimSpace(a.ghQuery.Peek())
	if query == "" {
		a.ghSearchGen++
		a.cancelGhDownload()
		a.ghQueryText = ""
		a.ghPage = 0
		a.ghHasMore = false
		a.ghTree = nil
		a.ghRelOpen = map[string]bool{}
		a.ghDownloads = map[string]string{}
		a.ghDlRev.Set(a.ghDlRev.Peek() + 1)
		a.setGhBrowseMsg("")
		a.ghBrowseErrR = i18n.E("err.ghx.empty_search")
		a.ghBrowseErr.Set(a.errText(a.ghBrowseErrR))
		a.ghTreeRev.Set(a.ghTreeRev.Peek() + 1)
		return
	}
	if a.ghQueryText == query && len(a.ghTree) > 0 {
		return // 已有同一关键字的结果：缓存即用
	}
	a.cancelGhDownload()
	a.ghQueryText = query
	a.ghPage = 0
	a.ghHasMore = false
	a.ghTree = nil
	a.ghRelOpen = map[string]bool{}
	a.ghDownloads = map[string]string{}
	a.ghDlRev.Set(a.ghDlRev.Peek() + 1)
	a.ghTreeRev.Set(a.ghTreeRev.Peek() + 1)
	a.runGhSearchPage(1)
}

// runGhSearchPage 拉取指定页的搜索结果（竞速通道，后台执行）。
// 下载进行中翻页会作废旧下载的界面跟踪（cancelGhDownload），不再静默 no-op。
func (a *App) runGhSearchPage(page int) {
	if page < 1 || a.ghQueryText == "" {
		return
	}
	a.cancelGhDownload()
	// 新请求取消旧请求的界面写入权；慢响应不能覆盖新关键字 / 新页码的结果。
	a.ghSearchGen++
	gen := a.ghSearchGen
	a.ghBrowseErr.Set("")
	a.ghBrowseErrR = nil
	a.setGhBrowseMsg("gh.searching")
	a.ghTree = nil
	a.ghHasMore = false
	// 分页状态键使用页内下标；翻页前清掉上一页的展开 / 下载记录，避免新一页
	// 同下标的仓库 / 附件继承了上一页的展开与“已下载”状态。
	a.ghRelOpen = map[string]bool{}
	a.ghDownloads = map[string]string{}
	a.ghDlRev.Set(a.ghDlRev.Peek() + 1)
	a.ghTreeRev.Set(a.ghTreeRev.Peek() + 1)
	url := ghx.SearchAPIURL(a.ghQueryText, ghSearchPerPage, page)
	go func() {
		body, err := ghSearchAPI(url)
		if err != nil {
			a.postUI(func() {
				if gen != a.ghSearchGen {
					return
				}
				a.setGhBrowseMsg("")
				a.ghBrowseErrR = err
				a.ghBrowseErr.Set(a.errText(err))
				a.ghTreeRev.Set(a.ghTreeRev.Peek() + 1)
			})
			return
		}
		repos, perr := ghx.ParseRepoSearch(body)
		if perr != nil {
			a.postUI(func() {
				if gen != a.ghSearchGen {
					return
				}
				a.setGhBrowseMsg("")
				a.ghBrowseErrR = perr
				a.ghBrowseErr.Set(a.errText(perr))
				a.ghTreeRev.Set(a.ghTreeRev.Peek() + 1)
			})
			return
		}
		a.postUI(func() {
			if gen != a.ghSearchGen {
				return
			}
			nodes := make([]ghRepoNode, len(repos))
			for i, r := range repos {
				nodes[i] = ghRepoNode{Repo: r}
			}
			a.ghTree = nodes
			a.ghPage = page
			// 满页说明大概率还有下一页（GitHub 语义：不足一页即到底）
			a.ghHasMore = len(repos) >= ghSearchPerPage
			a.setGhBrowseMsg("")
			a.ghBrowseErrR = nil
			a.ghBrowseErr.Set("")
			a.ghTreeRev.Set(a.ghTreeRev.Peek() + 1)
		})
	}()
}

// ghToggleRepo 展开 / 折叠仓库节点。展开且未获取过 Releases 时自动拉取；
// refresh 为 true 时强制重取（点刷新按钮）。
func (a *App) ghToggleRepo(ni int, refresh bool) {
	if ni < 0 || ni >= len(a.ghTree) {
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
	// 真正要发 Releases 请求时才作废下载占位：单纯折叠 / 展开缓存不受下载影响，
	// 展开 / 刷新也不会被下载静默阻塞。
	a.cancelGhDownload()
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
		body, err := ghReleasesAPI(url)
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
// 进度与结果按附件键写入 ghDownloads。下载绑定 ghDownloadGen：输入新搜索 / 翻页 /
// 展开仓库会作废旧回调，避免旧进度污染新的结果树或错误行。
func (a *App) ghDownloadAsset(ni, ri, ai int) {
	if a.ghDownloading {
		// 已有下载进行中：给出可见的本地化提示（不再静默忽略点击）。
		if !a.ghDlBusyNotified {
			a.ghDlBusyNotified = true
			a.setGhBrowseMsg("gh.dl_busy")
		}
		return
	}
	if ni < 0 || ni >= len(a.ghTree) {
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
	a.ghDownloadGen++
	gen := a.ghDownloadGen
	a.ghDownloading = true
	a.ghBrowseErr.Set("")
	a.ghBrowseErrR = nil
	a.ghDownloads[key] = "running:0"
	a.ghDlRev.Set(a.ghDlRev.Peek() + 1)
	// 先弹系统保存对话框让用户选择保存位置（默认文件名 = 附件名），
	// 用户取消则直接还原状态；确认后再走镜像竞速下载。
	outPath, canceled := a.ghPickSavePath(asset.Name)
	if canceled {
		if gen == a.ghDownloadGen {
			a.ghDownloading = false
			delete(a.ghDownloads, key)
			a.ghDlRev.Set(a.ghDlRev.Peek() + 1)
		}
		return
	}
	fallbacks := ghx.MirrorFallbacks(a.ghProbes)
	go func() {
		path, err := ghDownloadViaMirrors(a, asset, fallbacks, outPath, func(percent int) {
			a.postUI(func() {
				if gen != a.ghDownloadGen {
					return
				}
				a.ghDownloads[key] = fmt.Sprintf("running:%d", percent)
				a.ghDlRev.Set(a.ghDlRev.Peek() + 1)
			})
		})
		a.postUI(func() {
			if gen != a.ghDownloadGen {
				return // 新搜索 / 翻页 / 展开已作废本次下载的界面跟踪
			}
			a.ghDownloading = false
			a.clearGhDownloadNotice()
			if err != nil {
				a.ghDownloads[key] = "failed"
				a.ghBrowseErrR = err
				a.ghBrowseErr.Set(a.errText(err))
				a.ghDlRev.Set(a.ghDlRev.Peek() + 1)
				return
			}
			a.ghBrowseErrR = nil
			a.ghBrowseErr.Set("")
			a.ghDownloads[key] = "done:" + path
			a.ghDlRev.Set(a.ghDlRev.Peek() + 1)
		})
	}()
}

// ghPickSavePath 弹出系统保存对话框（同步，主线程），返回所选路径与是否取消。
func (a *App) ghPickSavePath(defaultName string) (string, bool) {
	opts := mygo.SaveDialogOptions{Title: a.t("gh.save_attachment"), DefaultPath: defaultName}
	path, err := ghSaveDialog(opts)
	if err != nil {
		return "", true
	}
	if path == "" {
		return "", true // 用户取消
	}
	return path, false
}

// openDownload 打开下载完成的文件（withFolder=false）或在文件管理器中
// 显示所在文件夹（true）。失败时错误写全局消息行。
func (a *App) openDownload(path string, withFolder bool) {
	var err error
	if withFolder {
		mygo.Shell.ShowItemInFolder(path)
		return
	}
	err = mygo.Shell.OpenPath(path)
	if err != nil {
		a.postUI(func() {
			a.ghBrowseErrR = err
			a.ghBrowseErr.Set(a.errText(err))
		})
	}
}
