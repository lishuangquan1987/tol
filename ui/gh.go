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

// ghSearchPerPage 是每页仓库数。
const ghSearchPerPage = 15

// ghRepoNode 是搜索结果树的一个仓库节点：点击头部展开就地拉取 Releases。
// GitHub releases API 响应内嵌 assets，展开过的仓库缓存结果；
// 点刷新才强制重取。所有字段仅主线程读写。
type ghRepoNode struct {
	Repo       ghx.RepoSummary
	Expanded   bool
	Loading    bool          // Releases 正在获取
	Err        string        // 拉取失败信息（已渲染文本）
	ErrRaw     error         // 语言切换后据此重译
	Releases   []ghx.Release // nil = 未获取过；非 nil（可空切片）= 已获取
	RefreshGen int           // 刷新代次：过期的响应直接丢弃
}

// ghAssetKey 生成附件下载状态键（跨仓库唯一）。
func ghAssetKey(repoIdx int, tag, assetName string) string {
	return fmt.Sprintf("%d/%s/%s", repoIdx, tag, assetName)
}

func (a *App) ghPageView() {
	c := mgo.Current()
	t := mgo.Untrack(c.Theme)
	lang := a.lang.Peek()
	tr := func(key string, args ...any) string { return i18n.T(lang, key, args...) }
	col := a.pageColumn(t)
	col.Children(func() {
		ant.Title(tr("gh.title"), ant.H3)
		ant.Paragraph(tr("gh.desc"))

		// 卡片 0：仓库浏览（搜索结果树：仓库行折叠展开 Releases，
		// Release 行折叠展开附件；展开过有缓存，点刷新才重取。桌面专属）
		ant.Card(tr("gh.browse_title"), func() {
			if !platform.IsDesktop() {
				ant.Alert(tr("common.desktop_only"), ant.AlertType(ant.StatusWarning), ant.AlertDescription(tr("gh.web_degrade")))
				return
			}
			ant.SearchInput(a.ghQuery,
				ant.Placeholder(tr("gh.search_ph")),
				ant.AriaLabel(tr("gh.search_aria")),
				ant.OnSubmit(a.runGhSearch)).Style(s.Width(s.Fill))
			// 状态与错误行
			mgo.Dynamic(func() {
				a.ghTreeRev.Get()
				if msg := a.ghBrowseMsg.Get(); msg != "" {
					ant.Paragraph(msg, ant.TextSecondary())
				}
				if e := a.ghBrowseErr.Get(); e != "" {
					ant.Alert(e, ant.AlertType(ant.StatusError))
				}
			})
			// 结果树
			mgo.Dynamic(func() {
				a.ghTreeRev.Get()
				a.ghDlRev.Get()
				a.ghBrowseErr.Get()
				if len(a.ghTree) == 0 {
					if a.ghQueryText != "" && a.ghBrowseMsg.Get() == "" {
						ant.Paragraph(tr("gh.search_no_result", a.ghQueryText), ant.TextSecondary())
					}
					return
				}
				for ni := range a.ghTree {
					a.ghRepoNodeView(ni)
				}
			})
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
				ant.Alert(tr("common.desktop_only"), ant.AlertType(ant.StatusWarning))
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

// ghRepoNodeView 渲染一个仓库节点：头部行（点击折叠/展开）+ 展开时的
// Releases 列表（每个 release 又是折叠的附件区）。
func (a *App) ghRepoNodeView(ni int) {
	c := mgo.Current()
	t := mgo.Untrack(c.Theme)
	lang := a.lang.Peek()
	tr := func(key string, args ...any) string { return i18n.T(lang, key, args...) }
	node := &a.ghTree[ni]

	// 头部：★star 仓库名 + 描述 + 展开/刷新
	mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Align(s.Center)).Children(func() {
		mgo.Box().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
			arrow := "▸"
			if node.Expanded {
				arrow = "▾"
			}
			ant.Paragraph(fmt.Sprintf("%s ★%d  %s", arrow, node.Repo.Stars, node.Repo.FullName), ant.TextStrong())
			if node.Repo.Description != "" {
				ant.Paragraph(node.Repo.Description, ant.TextSecondary())
			}
		})
		if node.Releases != nil {
			// 已获取过：给刷新按钮（强制重取）
			ant.Button(tr("gh.refresh"), ant.ButtonText(), ant.OnClick(func() { a.ghToggleRepo(ni, true) }))
		}
	})
	// 头部点击整行折叠 / 展开（展开时首次拉取）
	mgo.Box().Style(s.Width(s.Fill)).Children(func() {
		ant.Button(tr("gh.toggle_expand", map[bool]string{true: tr("gh.collapse"), false: tr("gh.expand")}[node.Expanded]), ant.ButtonText(), ant.OnClick(func() {
			a.ghToggleRepo(ni, false)
		}))
	})

	// 展开区：加载中 / 错误 / release 折叠列表
	if !node.Expanded {
		return
	}
	mgo.Column().Style(s.Width(s.Fill), s.Gap(t.Space(1)), s.Padding(0, 0, 0, t.Space(4))).Children(func() {
		switch {
		case node.Loading:
			ant.Paragraph(tr("gh.loading_releases", node.Repo.FullName), ant.TextSecondary())
			return
		case node.Err != "":
			ant.Alert(node.Err, ant.AlertType(ant.StatusError))
			return
		case node.Releases == nil:
			ant.Paragraph(tr("gh.loading_releases", node.Repo.FullName), ant.TextSecondary())
			return
		case len(node.Releases) == 0:
			ant.Paragraph(tr("gh.no_releases", node.Repo.FullName), ant.TextSecondary())
			return
		}
		for ri := range node.Releases {
			a.ghReleaseNodeView(ni, ri)
		}
	})
}

// ghReleaseNodeView 渲染一个 release 折叠节点：头部 + 展开时的附件列表。
func (a *App) ghReleaseNodeView(ni, ri int) {
	c := mgo.Current()
	t := mgo.Untrack(c.Theme)
	lang := a.lang.Peek()
	tr := func(key string, args ...any) string { return i18n.T(lang, key, args...) }
	node := &a.ghTree[ni]
	rel := node.Releases[ri]
	relOpen := a.ghRelExpanded(ni, ri)
	relKey := fmt.Sprintf("%d/%s", ni, rel.TagName)

	name := rel.Name
	if name == "" {
		name = rel.TagName
	}
	tag := rel.TagName
	if rel.Prerelease {
		tag += " · pre"
	}
	mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Align(s.Center)).Children(func() {
		arrow := "▸"
		if relOpen {
			arrow = "▾"
		}
		ant.Button(arrow+" "+tag, ant.ButtonText(), ant.OnClick(func() { a.ghToggleRelease(ni, ri) }))
		ant.Paragraph(name)
		if len(rel.Assets) > 0 {
			ant.Tag(tr("gh.asset_count", len(rel.Assets)))
		}
		// 刷新单个 release（强制重取 assets）
		if relOpen {
			ant.Button(tr("gh.refresh"), ant.ButtonText(), ant.OnClick(func() { a.ghRefreshRelease(ni, ri) }))
		}
	})
	_ = relKey
	if !relOpen {
		return
	}
	// 附件列表（release 数据已内嵌 assets，无需二次请求）
	if len(rel.Assets) == 0 {
		ant.Paragraph(tr("gh.no_assets"), ant.TextSecondary())
		return
	}
	mgo.Column().Style(s.Width(s.Fill), s.Gap(t.Space(1)), s.Padding(0, 0, 0, t.Space(6))).Children(func() {
		for ai, asset := range rel.Assets {
			key := ghAssetKey(ni, rel.TagName, asset.Name)
			asset := asset
			mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Align(s.Center)).Children(func() {
				mgo.Box().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
					ant.Paragraph(asset.Line())
					if st, ok := a.ghDownloads[key]; ok {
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
				if st, busy := a.ghDownloads[key]; busy && strings.HasPrefix(st, "running:") {
					ant.Button(tr("gh.download"), ant.Disabled(true), ant.OnClick(func() { a.ghDownloadAsset(ni, ri, ai) }))
				} else {
					ant.Button(tr("gh.download"), ant.OnClick(func() { a.ghDownloadAsset(ni, ri, ai) }))
				}
			})
		}
	})
}

// ghRelExpanded 报告某仓库某 release 是否展开（以展开状态字典模拟，仅主线程）。
// 用 tag 记录：仓库节点未存 per-release 状态，改用统一 map。
func (a *App) ghRelExpanded(ni, ri int) bool {
	return a.ghRelOpen[ghRelKey(ni, ri)]
}

// ghRelKey 生成 release 展开状态键。
func ghRelKey(ni, ri int) string {
	return fmt.Sprintf("%d/%d", ni, ri)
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

// refreshGhTexts 语言切换后重译 gh 页错误（树节点的错误在重展开时按
// ErrRaw 重译；此处处理全局错误与已识别结果）。
func (a *App) refreshGhTexts() {
	if a.ghErrRaw != nil {
		a.ghErr.Set(a.errText(a.ghErrRaw))
	}
	if a.ghBrowseErrR != nil {
		a.ghBrowseErr.Set(a.errText(a.ghBrowseErrR))
	}
	for i := range a.ghTree {
		n := &a.ghTree[i]
		if n.ErrRaw != nil {
			n.Err = a.errText(n.ErrRaw)
		}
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
