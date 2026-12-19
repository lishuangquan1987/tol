package ui

import (
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	mgo "github.com/egoist/mygo/ui"
	"github.com/lishuangquan1987/mygo-antdesign/v2/ant"

	"github.com/lishuangquan1987/tol/internal/i18n"
	"github.com/lishuangquan1987/tol/internal/platform"
	"github.com/lishuangquan1987/tol/internal/tools/ghx"
)

func (a *App) ghPageView() {
	c := mgo.Current()
	t := mgo.Untrack(c.Theme)
	lang := a.lang.Peek()
	tr := func(key string, args ...any) string { return i18n.T(lang, key, args...) }
	col := a.pageColumn(t)
	col.Children(func() {
		ant.Title(tr("gh.title"), ant.H3)
		ant.Paragraph(tr("gh.desc"))

		// 卡片 0：仓库浏览（可折叠面板，展开时才拉取数据；桌面专属）
		ant.Card(tr("gh.browse_title"), func() {
			if !platform.IsDesktop() {
				ant.Alert(tr("common.desktop_only"), ant.AlertType(ant.StatusWarning), ant.AlertDescription(tr("gh.web_degrade")))
				return
			}
			if a.ghCollapseKeys == nil {
				a.ghCollapseKeys = mgo.NewSignalFunc([]string{ghCollapseSearch}, func(a, b []string) bool {
					return len(a) == len(b) && (len(a) == 0 || a[0] == b[0])
				})
			}
			// 面板内容在展开时才构建（Collapse 内部用 ui.Show），配合
			// ghLoaded* 标记实现「首次展开发请求、再展开用缓存」。
			ensureLoaded := func(loaded *bool, load func()) {
				if !*loaded {
					*loaded = true
					load()
				}
			}
			items := []ant.CollapseItem{
				{
					Key:    ghCollapseSearch,
					Header: tr("gh.panel_search"),
					Content: func() {
						ensureLoaded(&a.ghLoadedSearch, a.runGhSearch)
						a.ghBrowseBody()
					},
				},
				{
					Key:    ghCollapseReleases,
					Header: tr("gh.panel_releases"),
					Content: func() {
						// release 面板依赖选中仓库；未选中时引导先搜索
						if a.ghSelRepo < 0 {
							ant.Paragraph(tr("gh.need_repo_first"), ant.TextSecondary())
							return
						}
						ensureLoaded(&a.ghLoadedReleases, func() { a.runGhReleases(a.ghSelRepo) })
						a.ghReleasesBody()
					},
				},
				{
					Key:    ghCollapseAssets,
					Header: tr("gh.panel_assets"),
					Content: func() {
						if a.ghAssetName == "" {
							ant.Paragraph(tr("gh.need_release_first"), ant.TextSecondary())
							return
						}
						a.ghAssetsBody()
					},
				},
			}
			ant.Collapse(items, ant.CollapseActiveKeys(a.ghCollapseKeys))
		})

		// 卡片 1：链接转换（完全离线）
		ant.Card(tr("gh.mirrors_result"), func() {
			textArea(a.ghIn,
				ant.Placeholder(tr("gh.placeholder")),
				ant.TextAreaRows(3),
				ant.AriaLabel(tr("gh.aria")))
			prefixField := func() {
				ant.TextInput(a.ghPrefix,
					ant.Placeholder(tr("gh.custom_ph")),
					ant.AriaLabel(tr("gh.custom_aria")))
			}
			if a.isMobile() {
				mgo.Column().Style(s.Width(s.Fill), s.Gap(t.Space(2))).Children(func() {
					mgo.Column().Style(s.Width(s.Fill)).Children(func() {
						ant.Paragraph(tr("gh.custom_prefix"), ant.TextSecondary())
						prefixField()
					})
					mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Wrap(true), s.Align(s.Center)).Children(func() {
						ant.Button(tr("gh.run"), ant.Primary(), ant.OnClick(a.runGh))
						ant.Button(tr("common.fill_sample"), ant.ButtonText(), ant.OnClick(func() { a.ghIn.Set(tr("gh.sample")) }))
						a.clearButton(a.ghIn, a.ghPrefix, a.ghKindOut, a.ghMirrorsOut, a.ghGitOut, a.ghErr)
						// 清空同时重置浏览层级与下载状态
						ant.Button(tr("gh.browse_clear"), ant.ButtonText(), ant.OnClick(a.ghBackToSearch))
					})
				})
			} else {
				mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(3)), s.Align(s.End)).Children(func() {
					mgo.Column().Style(a.fieldStyle(), s.Gap(t.Space(1))).Children(func() {
						ant.Paragraph(tr("gh.custom_prefix"), ant.TextSecondary())
						prefixField()
					})
					ant.Button(tr("gh.run"), ant.Primary(), ant.OnClick(a.runGh))
					ant.Button(tr("common.fill_sample"), ant.ButtonText(), ant.OnClick(func() { a.ghIn.Set(tr("gh.sample")) }))
					a.clearButton(a.ghIn, a.ghPrefix, a.ghKindOut, a.ghMirrorsOut, a.ghGitOut, a.ghErr)
					// 清空同时重置浏览层级与下载状态
					ant.Button(tr("gh.browse_clear"), ant.ButtonText(), ant.OnClick(a.ghBackToSearch))
				})
			}

			mgo.Dynamic(func() {
				if e := a.ghErr.Get(); e != "" {
					ant.Paragraph(e, ant.TextSecondary())
					return
				}
				if kind := a.ghKindOut.Get(); kind != "" {
					ant.Tag(kind)
				}
				if mirrors := a.ghMirrorsOut.Get(); mirrors != "" {
					mgo.Column().Style(s.Width(s.Fill), s.Gap(t.Space(1))).Children(func() {
						for _, line := range strings.Split(mirrors, "\n") {
							if line == "" {
								continue
							}
							// ssh 提示行没有竖线分隔，直接文本展示；
							// 镜像行格式为 name|URL，URL 提供复制按钮。
							name, url, hasURL := strings.Cut(line, "|")
							mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Align(s.Center)).Children(func() {
								mgo.Box().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
									if hasURL {
										ant.Tag(name)
										ant.Paragraph(url)
									} else {
										ant.Paragraph(line, ant.TextSecondary())
									}
								})
							})
							if hasURL {
								text := url
								mgo.Row().Style(s.Gap(t.Space(2))).Children(func() {
									ant.Button(tr("gh.copy"), ant.ButtonText(), ant.OnClick(func() { a.copyText(text) }))
								})
							}
						}
					})
				}
			})
		})

		// git 配置片段结果（跟随主结果）
		mgo.Dynamic(func() {
			if a.ghErr.Peek() != "" {
				return
			}
			if git := a.ghGitOut.Peek(); git != "" {
				ant.Card(tr("gh.git_result"), func() {
					a.codeBlock(git)
					mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2))).Children(func() {
						ant.Button(tr("gh.copy"), ant.ButtonText(), ant.OnClick(func() { a.copyText(git) }))
					})
				})
			}
		})

		// 卡片 2：镜像测速（桌面专属）
		ant.Card(tr("gh.speed_title"), func() {
			if !platform.IsDesktop() {
				ant.Alert(tr("common.desktop_only"), ant.AlertType(ant.StatusWarning), ant.AlertDescription(tr("gh.web_degrade")))
				return
			}
			mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Wrap(true), s.Align(s.Center)).Children(func() {
				ant.Button(tr("gh.speed_run"), ant.Primary(), ant.OnClick(a.runGhSpeed))
			})
			mgo.Dynamic(func() {
				if a.ghRunning.Get() {
					ant.Paragraph(tr("gh.speed_running"), ant.TextSecondary())
					return
				}
				if e := a.ghSpeedErr.Get(); e != "" {
					ant.Paragraph(e, ant.TextSecondary())
					return
				}
				if out := a.ghSpeedOut.Get(); out != "" {
					a.codeBlock(out)
				}
			})
		})

		// 卡片 3：hosts 拉取（桌面专属）
		ant.Card(tr("gh.hosts_title"), func() {
			ant.Paragraph(tr("gh.hosts_desc"), ant.TextSecondary())
			if !platform.IsDesktop() {
				ant.Alert(tr("common.desktop_only"), ant.AlertType(ant.StatusWarning), ant.AlertDescription(tr("gh.web_degrade")))
				return
			}
			mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Wrap(true), s.Align(s.Center)).Children(func() {
				ant.Button(tr("gh.hosts_fetch"), ant.OnClick(a.runGhHosts))
			})
			mgo.Dynamic(func() {
				if a.ghRunning.Get() {
					ant.Paragraph(tr("gh.hosts_fetching"), ant.TextSecondary())
					return
				}
				if e := a.ghHostsErr.Get(); e != "" {
					ant.Paragraph(e, ant.TextSecondary())
					return
				}
				if out := a.ghHostsOut.Get(); out != "" {
					mgo.Column().Style(s.Width(s.Fill), s.Gap(t.Space(2))).Children(func() {
						a.codeBlock(out)
						ant.Button(tr("gh.hosts_copy"), ant.ButtonText(), ant.OnClick(func() { a.copyText(a.ghHostsOut.Peek()) }))
					})
				}
			})
			ant.Paragraph(tr("gh.hosts_path_win"), ant.TextSecondary())
			ant.Paragraph(tr("gh.hosts_path_mac"), ant.TextSecondary())
			ant.Paragraph(tr("gh.hosts_path_nix"), ant.TextSecondary())
		})

		// 卡片 4：深度加速指引
		ant.Card(tr("gh.deep_title"), func() {
			ant.Paragraph(tr("gh.deep_desc"))
			ant.Paragraph(tr("gh.dev_sidecar"), ant.TextSecondary())
			ant.Paragraph(tr("gh.fastgithub"), ant.TextSecondary())
			ant.Paragraph(tr("gh.ghproxy_ref"), ant.TextSecondary())
		})
	})
}

// runGh 执行链接识别与镜像生成（离线，同步）。
func (a *App) runGh() {
	lang := a.lang.Peek()
	raw := strings.TrimSpace(a.ghIn.Peek())
	if raw == "" {
		a.ghErr.Set(a.t("err.ghx.empty"))
		a.ghKindOut.Set("")
		a.ghMirrorsOut.Set("")
		a.ghGitOut.Set("")
		return
	}
	links, err := ghx.Accelerate(raw, a.ghPrefix.Peek())
	if err != nil {
		a.ghErrRaw = err
		a.ghErr.Set(a.errText(err))
		a.ghKindOut.Set("")
		a.ghMirrorsOut.Set("")
		a.ghGitOut.Set("")
		return
	}
	a.ghErrRaw = nil
	a.ghErr.Set("")
	l, _ := ghx.Parse(raw)
	kindLabel := i18n.T(lang, l.Kind.Label())
	var b strings.Builder
	if l.IsSSH {
		b.WriteString(a.t("gh.ssh_line") + "\n")
	}
	for _, m := range links {
		name := m.Name
		if m.Custom {
			name = a.t("gh.mirror_custom", m.Name)
		}
		fmt.Fprintf(&b, "%s|%s\n", name, m.URL)
	}
	a.ghKindOut.Set(kindLabel)
	a.ghMirrorsOut.Set(strings.TrimRight(b.String(), "\n"))
	a.ghGitOut.Set(a.gitSnippet(links[0].Base, lang))
	a.pushHistory("github", raw)
}

// gitSnippet 用当前语言的注释说明 + ghx 命令数据拼装 git 配置片段。
func (a *App) gitSnippet(mirror string, lang i18n.Lang) string {
	notes := []string{
		i18n.T(lang, "gh.git_note_1"),
		i18n.T(lang, "gh.git_note_2"),
		i18n.T(lang, "gh.git_note_3"),
	}
	var b strings.Builder
	for i, cmd := range ghx.GitConfigCommands(mirror) {
		b.WriteString("# " + notes[i] + "\n")
		b.WriteString(cmd + "\n\n")
	}
	return strings.TrimRight(b.String(), "\n")
}

// ghSearchPerPage 是每页仓库数。
const ghSearchPerPage = 15

// ghCollapse 面板 key。
const (
	ghCollapseSearch   = "search"
	ghCollapseReleases = "releases"
	ghCollapseAssets   = "assets"
)

// runGhSearch 是搜索面板首次展开 / 点搜索按钮的入口：无结果时自动拉第 1 页。
func (a *App) runGhSearch() {
	lang := a.lang.Peek()
	query := strings.TrimSpace(a.ghQuery.Peek())
	if query == "" {
		a.ghBrowseErr.Set(i18n.T(lang, "err.ghx.empty_search"))
		return
	}
	if a.ghQueryText == query && len(a.ghRepos) > 0 {
		return // 已有同一关键字的结果：缓存即用
	}
	a.ghQueryText = query
	// 新关键字：重置层级到搜索结果
	a.ghSelRepo = -1
	a.ghSelRepoName = ""
	a.ghAssetName = ""
	a.ghAssetRel = ghx.Release{}
	a.ghReleases = nil
	a.ghRelOwner = ""
	a.ghDownloads = map[int]string{}
	a.ghDlRev.Set(a.ghDlRev.Peek() + 1)
	a.ghRelRev.Set(a.ghRelRev.Peek() + 1)
	a.ghAssetRev.Set(a.ghAssetRev.Peek() + 1)
	a.runGhSearchPage(1)
}

// runGhSearchPage 拉取指定页的搜索结果（后台执行，桌面端专属）。
func (a *App) runGhSearchPage(page int) {
	if a.ghDownloading || page < 1 || a.ghQueryText == "" {
		return
	}
	lang := a.lang.Peek()
	a.ghBrowseErr.Set("")
	a.ghBrowseMsg.Set(i18n.T(lang, "gh.searching"))
	// 换关键字搜索（第 1 页）时清空下游列表；翻页保留上游不动
	if page == 1 {
		a.ghReleases = nil
		a.ghRelRev.Set(a.ghRelRev.Peek() + 1)
		a.ghAssetRel = ghx.Release{}
		a.ghAssetRev.Set(a.ghAssetRev.Peek() + 1)
	}
	a.ghRepos = nil
	a.ghRepoRev.Set(a.ghRepoRev.Peek() + 1)
	url := ghx.SearchAPIURL(a.ghQueryText, ghSearchPerPage, page)
	// 信号只能在主线程写：goroutine 完成后统一走 a.postUI（Window.Update）。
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
			a.ghRepos = repos
			a.ghPage = page
			// 满页说明大概率还有下一页（GitHub 语义：不足一页即到底）
			a.ghHasMore = len(repos) >= ghSearchPerPage
			a.ghBrowseMsg.Set("")
			a.ghBrowseErr.Set("")
			a.ghRepoRev.Set(a.ghRepoRev.Peek() + 1)
		})
	}()
}

// runGhReleases 选中仓库并拉取其 release 列表（后台执行）。
// 选中后搜索结果列表收起，由面包屑「返回搜索结果」恢复。
func (a *App) runGhReleases(idx int) {
	if idx < 0 || idx >= len(a.ghRepos) || a.ghDownloading {
		return
	}
	lang := a.lang.Peek()
	full := a.ghRepos[idx].FullName
	a.ghSelRepo = idx
	a.ghSelRepoName = full
	a.ghAssetName = ""
	a.ghAssetRel = ghx.Release{}
	a.ghDownloads = map[int]string{}
	a.ghDlRev.Set(a.ghDlRev.Peek() + 1)
	a.ghBrowseErr.Set("")
	a.ghBrowseMsg.Set(i18n.T(lang, "gh.loading_releases", full))
	a.ghReleases = nil
	a.ghRelRev.Set(a.ghRelRev.Peek() + 1)
	a.ghRepoRev.Set(a.ghRepoRev.Peek() + 1) // 收起搜索列表并渲染面包屑
	url := ghx.ReleasesAPIURL(full)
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
		rels, perr := ghx.ParseReleases(body)
		if perr != nil {
			a.postUI(func() {
				a.ghBrowseMsg.Set("")
				a.ghBrowseErrR = perr
				a.ghBrowseErr.Set(a.errText(perr))
			})
			return
		}
		a.postUI(func() {
			a.ghRelOwner = full
			a.ghReleases = rels
			a.ghBrowseMsg.Set("")
			a.ghBrowseErr.Set("")
			a.ghRelRev.Set(a.ghRelRev.Peek() + 1)
		})
	}()
}

// ghBackToSearch 返回搜索结果列表（收起 release / 附件层级）。
func (a *App) ghBackToSearch() {
	if a.ghDownloading {
		return
	}
	a.ghSelRepo = -1
	a.ghSelRepoName = ""
	a.ghAssetName = ""
	a.ghAssetRel = ghx.Release{}
	a.ghReleases = nil
	a.ghRelOwner = ""
	a.ghDownloads = map[int]string{}
	a.ghDlRev.Set(a.ghDlRev.Peek() + 1)
	a.ghRelRev.Set(a.ghRelRev.Peek() + 1)
	a.ghAssetRev.Set(a.ghAssetRev.Peek() + 1)
	a.ghBrowseMsg.Set("")
	a.ghBrowseErr.Set("")
	a.ghRepoRev.Set(a.ghRepoRev.Peek() + 1)
}

// showAssets 进入某 release 的附件列表（纯内存切换，无需网络）。
func (a *App) showAssets(idx int) {
	if idx < 0 || idx >= len(a.ghReleases) || a.ghDownloading {
		return
	}
	a.ghAssetRel = a.ghReleases[idx]
	a.ghAssetName = a.ghAssetRel.TagName
	a.ghDownloads = map[int]string{}
	a.ghDlRev.Set(a.ghDlRev.Peek() + 1)
	a.ghAssetRev.Set(a.ghAssetRev.Peek() + 1)
	a.ghRelRev.Set(a.ghRelRev.Peek() + 1) // 让面包屑区域重建
}

// runGhDownload 竞速下载附件：全部候选镜像同时请求，最先成功者胜出，
// 失败自动被其余镜像顶替。进度与结果写在该附件行上（ghDownloads）。
func (a *App) runGhDownload(idx int) {
	if a.ghDownloading {
		return
	}
	if idx < 0 || idx >= len(a.ghAssetRel.Assets) {
		return
	}
	asset := a.ghAssetRel.Assets[idx]
	a.ghDownloading = true
	a.ghBrowseErr.Set("")
	a.ghDownloads[idx] = "running:0"
	a.ghDlRev.Set(a.ghDlRev.Peek() + 1)
	go func() {
		// 顺手刷新测速缓存（探测本身也是并发，不阻塞下载竞速）
		a.ghProbes = probeMirrors()
		fallbacks := ghx.MirrorFallbacks(a.ghProbes)
		path, err := a.downloadViaMirrors(asset, fallbacks, "", func(percent int) {
			a.postUI(func() {
				a.ghDownloads[idx] = fmt.Sprintf("running:%d", percent)
				a.ghDlRev.Set(a.ghDlRev.Peek() + 1)
			})
		})
		a.postUI(func() {
			a.ghDownloading = false
			if err != nil {
				a.ghDownloads[idx] = "failed"
				a.ghBrowseErrR = err
				a.ghBrowseErr.Set(a.errText(err))
				a.ghDlRev.Set(a.ghDlRev.Peek() + 1)
				return
			}
			a.ghBrowseErr.Set("")
			a.ghDownloads[idx] = "done:" + path
			a.ghDlRev.Set(a.ghDlRev.Peek() + 1)
		})
	}()
}

// ghBrowseBody 渲染搜索面板：SearchInput（Enter 提交）+ 结果列表 + 分页。
func (a *App) ghBrowseBody() {
	c := mgo.Current()
	t := mgo.Untrack(c.Theme)
	lang := a.lang.Peek()
	tr := func(key string, args ...any) string { return i18n.T(lang, key, args...) }
	ant.SearchInput(a.ghQuery,
		ant.Placeholder(tr("gh.search_ph")),
		ant.AriaLabel(tr("gh.search_aria")),
		ant.OnSubmit(a.runGhSearch)).Style(s.Width(s.Fill))
	mgo.Dynamic(func() {
		if msg := a.ghBrowseMsg.Get(); msg != "" {
			ant.Paragraph(msg, ant.TextSecondary())
		}
		if e := a.ghBrowseErr.Get(); e != "" {
			ant.Alert(e, ant.AlertType(ant.StatusError))
		}
	})
	mgo.Dynamic(func() {
		// 信号读取必须无条件先行：短路求值会跳过订阅，
		// 导致后续 Set 不再触发本区域重建。
		rev := a.ghRepoRev.Get()
		relRev := a.ghRelRev.Get()
		assetRev := a.ghAssetRev.Get()
		dlRev := a.ghDlRev.Get()
		_ = relRev
		_ = assetRev
		_ = dlRev
		if rev == 0 {
			ant.Paragraph(tr("gh.search_empty_hint"), ant.TextSecondary())
			return
		}
		if len(a.ghRepos) == 0 {
			ant.Paragraph(tr("gh.search_no_result", a.ghQueryText), ant.TextSecondary())
			return
		}
		// 面包屑：搜索结果 › 仓库 › release（选中后仍可回看结果）
		if a.ghSelRepo >= 0 {
			mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Align(s.Center), s.Wrap(true)).Children(func() {
				ant.Tag(tr("gh.page_n", a.ghPage))
				ant.Tag(a.ghSelRepoName)
				if a.ghAssetName != "" {
					ant.Paragraph("›", ant.TextSecondary())
					ant.Tag(a.ghAssetName)
				}
			})
		}
		// 仓库列表
		mgo.Column().Style(s.Width(s.Fill), s.Gap(t.Space(1))).Children(func() {
			for i, r := range a.ghRepos {
				idx := i
				repo := r
				mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Align(s.Center)).Children(func() {
					mgo.Box().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
						ant.Paragraph(fmt.Sprintf("★%d  %s", repo.Stars, repo.FullName), ant.TextStrong())
						if repo.Description != "" {
							ant.Paragraph(repo.Description, ant.TextSecondary())
						}
					})
					ant.Button(tr("gh.view_releases"), ant.ButtonText(), ant.OnClick(func() {
						a.ghCollapseKeys.Set([]string{ghCollapseReleases})
						a.runGhReleases(idx)
					}))
				})
			}
		})
		// 分页：上一页 / 第 N 页 / 下一页
		page := a.ghPage
		mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Align(s.Center)).Children(func() {
			if page > 1 {
				ant.Button(tr("gh.prev_page"), ant.ButtonText(), ant.OnClick(func() { a.runGhSearchPage(page - 1) }))
			}
			ant.Tag(tr("gh.page_n", page))
			if a.ghHasMore {
				ant.Button(tr("gh.next_page"), ant.ButtonText(), ant.OnClick(func() { a.runGhSearchPage(page + 1) }))
			}
		})
	})
}

// ghReleasesBody 渲染 release 面板：面包屑 + release 列表（带附件数）。
func (a *App) ghReleasesBody() {
	c := mgo.Current()
	t := mgo.Untrack(c.Theme)
	lang := a.lang.Peek()
	tr := func(key string, args ...any) string { return i18n.T(lang, key, args...) }
	// 信号读取无条件先行（订阅 ghRelRev / ghRepoRev）
	relRev := a.ghRelRev.Get()
	repoRev := a.ghRepoRev.Get()
	_ = repoRev
	mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Align(s.Center), s.Wrap(true)).Children(func() {
		ant.Button(tr("gh.back_search"), ant.ButtonText(), ant.OnClick(func() {
			a.ghCollapseKeys.Set([]string{ghCollapseSearch})
			a.ghBackToSearch()
		}))
		ant.Tag(a.ghSelRepoName)
	})
	// 拉取失败在此面板内显式展示（需求：任何失败都显示错误信息）
	if e := a.ghBrowseErr.Get(); e != "" {
		ant.Alert(e, ant.AlertType(ant.StatusError))
	}
	mgo.Dynamic(func() {
		if relRev == 0 || a.ghSelRepoName == "" {
			return
		}
		if a.ghReleases == nil {
			ant.Paragraph(tr("gh.loading_releases", a.ghSelRepoName), ant.TextSecondary())
			return
		}
		if len(a.ghReleases) == 0 {
			ant.Paragraph(tr("gh.no_releases", a.ghSelRepoName), ant.TextSecondary())
			return
		}
		mgo.Column().Style(s.Width(s.Fill), s.Gap(t.Space(1))).Children(func() {
			for i, rel := range a.ghReleases {
				idx := i
				release := rel
				name := release.Name
				if name == "" {
					name = release.TagName
				}
				tag := release.TagName
				if release.Prerelease {
					tag += " · pre"
				}
				nAssets := len(release.Assets)
				mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Align(s.Center)).Children(func() {
					mgo.Box().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
						ant.Tag(tag)
						ant.Paragraph(name)
					})
					if nAssets > 0 {
						ant.Tag(tr("gh.asset_count", nAssets))
					}
					ant.Button(tr("gh.view_assets"), ant.ButtonText(), ant.OnClick(func() {
						a.ghCollapseKeys.Set([]string{ghCollapseAssets})
						a.showAssets(idx)
					}))
				})
			}
		})
	})
}

// ghAssetsBody 渲染附件面板：面包屑 + 附件列表（逐附件下载状态）。
func (a *App) ghAssetsBody() {
	c := mgo.Current()
	t := mgo.Untrack(c.Theme)
	lang := a.lang.Peek()
	tr := func(key string, args ...any) string { return i18n.T(lang, key, args...) }
	// 信号读取无条件先行（订阅 ghDlRev / ghAssetRev / ghBrowseErr）
	dlRev := a.ghDlRev.Get()
	assetRev := a.ghAssetRev.Get()
	browseErr := a.ghBrowseErr.Get()
	_ = assetRev
	_ = browseErr
	mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Align(s.Center), s.Wrap(true)).Children(func() {
		ant.Button(tr("gh.back_releases"), ant.ButtonText(), ant.OnClick(func() {
			a.ghCollapseKeys.Set([]string{ghCollapseReleases})
			a.ghAssetName = ""
			a.ghAssetRel = ghx.Release{}
			a.ghDownloads = map[int]string{}
			a.ghDlRev.Set(a.ghDlRev.Peek() + 1)
			a.ghAssetRev.Set(a.ghAssetRev.Peek() + 1)
		}))
		ant.Tag(a.ghSelRepoName)
		ant.Paragraph("›", ant.TextSecondary())
		ant.Tag(a.ghAssetName)
	})
	mgo.Dynamic(func() {
		cur := a.ghDlRev.Get()
		_ = cur
		_ = dlRev
		if len(a.ghAssetRel.Assets) == 0 {
			ant.Paragraph(tr("gh.no_assets"), ant.TextSecondary())
			return
		}
		if e := a.ghBrowseErr.Get(); e != "" {
			ant.Alert(e, ant.AlertType(ant.StatusError))
		}
		mgo.Column().Style(s.Width(s.Fill), s.Gap(t.Space(1))).Children(func() {
			for i, asset := range a.ghAssetRel.Assets {
				idx := i
				asset := asset
				mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Align(s.Center)).Children(func() {
					mgo.Box().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
						ant.Paragraph(asset.Line())
						// 逐附件状态：进行中百分比 / 已完成路径 / 失败可重试
						if st, ok := a.ghDownloads[idx]; ok {
							switch {
							case strings.HasPrefix(st, "running:"):
								ant.Paragraph(tr("gh.dl_progress_pct", strings.TrimPrefix(st, "running:")), ant.TextSecondary())
							case strings.HasPrefix(st, "done:"):
								ant.Paragraph(tr("gh.dl_done_short", strings.TrimPrefix(st, "done:")), ant.TextSecondary())
							case st == "failed":
								ant.Paragraph(tr("gh.dl_failed_retry"), ant.TextSecondary())
							}
						}
					})
					if st, running := a.ghDownloads[idx]; running && strings.HasPrefix(st, "running:") {
						ant.Button(tr("gh.download"), ant.Disabled(true), ant.OnClick(func() { a.runGhDownload(idx) }))
					} else {
						ant.Button(tr("gh.download"), ant.OnClick(func() { a.runGhDownload(idx) }))
					}
				})
			}
		})
	})
}

// refreshGhTexts 语言切换后重译 gh 页错误与已识别结果（错误、类型标签、
// 镜像列表与 git 片段基于缓存输入重新生成）。
func (a *App) refreshGhTexts() {
	if a.ghErrRaw != nil {
		a.ghErr.Set(a.errText(a.ghErrRaw))
	}
	if a.ghBrowseErrR != nil {
		a.ghBrowseErr.Set(a.errText(a.ghBrowseErrR))
	}
	raw := strings.TrimSpace(a.ghIn.Peek())
	if raw == "" || a.ghKindOut.Peek() == "" {
		return
	}
	links, err := ghx.Accelerate(raw, a.ghPrefix.Peek())
	if err != nil {
		return
	}
	lang := a.lang.Peek()
	if l, perr := ghx.Parse(raw); perr == nil {
		a.ghKindOut.Set(i18n.T(lang, l.Kind.Label()))
	}
	var b strings.Builder
	if strings.Contains(a.ghMirrorsOut.Peek(), a.t("gh.ssh_line")) {
		b.WriteString(a.t("gh.ssh_line") + "\n")
	}
	for _, m := range links {
		name := m.Name
		if m.Custom {
			name = i18n.T(lang, "gh.mirror_custom", m.Name)
		}
		fmt.Fprintf(&b, "%s|%s\n", name, m.URL)
	}
	a.ghMirrorsOut.Set(strings.TrimRight(b.String(), "\n"))
	a.ghGitOut.Set(a.gitSnippet(links[0].Base, lang))
}
