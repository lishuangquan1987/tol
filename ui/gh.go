package ui

import (
	"fmt"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	mgo "github.com/egoist/mygo/ui"
	"github.com/lishuangquan1987/mygo-antdesign/v2/ant"

	"github.com/lishuangquan1987/tol/internal/i18n"
	"github.com/lishuangquan1987/tol/internal/platform"
	"github.com/lishuangquan1987/tol/internal/tools/ghx"
)

// ghSearchPerPage 是每页仓库数。
const ghSearchPerPage = 15

// GitHub 页的桌面端任务分层：默认链接转换；仓库下载与镜像工具是独立任务。
const (
	ghTabLink = iota
	ghTabRepo
	ghTabMore
)

const ghAutoDelay = 160 * time.Millisecond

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

// ghSpeedText 把字节 / 秒写成 "3.1 MB/s" 或 "820 KB/s"。
func ghSpeedText(bps float64) string {
	if bps >= 1_000_000 {
		return fmt.Sprintf("%.1f MB/s", bps/1_000_000)
	}
	return fmt.Sprintf("%.0f KB/s", bps/1000)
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

		mode := a.tabState("gh")
		if platform.IsDesktop() {
			ant.Segmented(mode,
				[]string{tr("gh.tab_link"), tr("gh.tab_repo"), tr("gh.tab_more")},
				ant.Size(ant.Small), ant.AriaLabel(tr("gh.mode_aria")))
		}

		// 卡片 0：仓库浏览（搜索结果树：仓库行折叠展开 Releases，
		// Release 行折叠展开附件；展开过有缓存，点刷新才重取。桌面专属）
		mgo.Show(func() bool { return platform.IsDesktop() && mode.Get() == ghTabRepo }, func() {
			a.section(tr("gh.browse_title"), func() {
				if !platform.IsDesktop() {
					liveAlert(tr("common.desktop_only"), ant.AlertType(ant.StatusWarning), ant.AlertDescription(tr("gh.web_degrade")))
					return
				}
				// SearchInput 自带主色搜索图标按钮并支持 Enter；不再重复放文字按钮。
				ant.SearchInput(a.ghQuery, ant.Placeholder(tr("gh.search_ph")), ant.AriaLabel(tr("gh.search_aria")), ant.OnSubmit(a.runGhSearch)).Style(s.Width(s.Fill))
				// 状态与错误行
				mgo.Dynamic(func() {
					a.ghTreeRev.Get()
					if msg := a.ghBrowseMsg.Get(); msg != "" {
						liveHintParagraph(msg, ant.TextSecondary())
					}
					if e := a.ghBrowseErr.Get(); e != "" {
						liveAlert(e, ant.AlertType(ant.StatusError))
					}
				})
				// 结果树
				mgo.Dynamic(func() {
					a.ghTreeRev.Get()
					a.ghDlRev.Get()
					a.ghBrowseErr.Get()
					if len(a.ghTree) == 0 {
						if a.ghBrowseMsg.Get() != "" {
							return
						}
						if a.ghQueryText == "" {
							if a.ghBrowseErr.Get() == "" {
								hintParagraph(tr("gh.search_empty_hint"), ant.TextSecondary())
							}
							return
						}
						if a.ghBrowseErr.Get() == "" {
							if a.ghPage > 1 {
								// 恰好满页后翻到空页：保留上一页入口与分页条，不要误报整次搜索无结果。
								hintParagraph(tr("gh.page_empty"), ant.TextSecondary())
								a.ghPager(t, tr)
							} else {
								hintParagraph(tr("gh.search_no_result", a.ghQueryText), ant.TextSecondary())
							}
						}
						return
					}
					for ni := range a.ghTree {
						a.ghRepoNodeView(ni)
					}
					a.ghPager(t, tr)
				})
			})
		})

		// 卡片 1：链接转换（完全离线）
		mgo.Show(func() bool { return !platform.IsDesktop() || mode.Get() == ghTabLink }, func() {
			a.section(tr("gh.mirrors_result"), func() {
				textArea(a.ghIn, 3, tr("gh.placeholder"), tr("gh.aria"), a.scheduleGh)
				prefixField := func() {
					ant.TextInput(a.ghPrefix, ant.Placeholder(tr("gh.custom_ph")), ant.AriaLabel(tr("gh.custom_aria")), ant.OnChange(a.scheduleGh))
				}
				if a.isMobile() {
					mgo.Column().Style(s.Width(s.Fill), s.Gap(t.Space(2))).Children(func() {
						mgo.Column().Style(s.Width(s.Fill)).Children(func() {
							hintParagraph(tr("gh.custom_prefix"), ant.TextSecondary())
							prefixField()
						})
						mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Wrap(true), s.Align(s.Center)).Children(func() {
							ant.Button(tr("gh.run"), ant.Primary(), ant.OnClick(a.runGh))
							ant.Button(tr("common.fill_sample"), ant.ButtonText(), ant.OnClick(func() {
								a.ghIn.Set(tr("gh.sample"))
								a.scheduleGh()
							}))
							ant.Button(tr("common.clear"), ant.ButtonText(), ant.OnClick(a.clearGh))
						})
					})
				} else {
					mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(3)), s.Align(s.End)).Children(func() {
						mgo.Column().Style(a.fieldStyle(), s.Gap(t.Space(1))).Children(func() {
							hintParagraph(tr("gh.custom_prefix"), ant.TextSecondary())
							prefixField()
						})
						ant.Button(tr("gh.run"), ant.Primary(), ant.OnClick(a.runGh)).Style(s.AlignSelf(s.End))
						ant.Button(tr("common.fill_sample"), ant.ButtonText(), ant.OnClick(func() {
							a.ghIn.Set(tr("gh.sample"))
							a.scheduleGh()
						})).Style(s.AlignSelf(s.End))
						ant.Button(tr("common.clear"), ant.ButtonText(), ant.OnClick(a.clearGh)).Style(s.AlignSelf(s.End))
					})
				}
				hintParagraph(tr("gh.link_hint"), ant.TextSecondary())

				mgo.Dynamic(func() {
					if e := a.ghErr.Get(); e != "" {
						liveAlert(tr("common.error_title"), ant.AlertType(ant.StatusError), ant.AlertDescription(e))
						return
					}
					if kind := a.ghKindOut.Get(); kind != "" {
						ant.Tag(kind)
					}
					if mirrors := a.ghMirrorsOut.Get(); mirrors != "" {
						urls := make([]string, 0, 4)
						for _, line := range strings.Split(mirrors, "\n") {
							if _, url, ok := strings.Cut(line, "|"); ok && url != "" {
								urls = append(urls, url)
							}
						}
						if kind := a.ghKindOut.Get(); kind != "" && len(urls) > 0 {
							mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Wrap(true), s.Align(s.Center)).Children(func() {
								mgo.Box().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
									hintParagraph(tr("gh.mirrors_summary", kind, len(urls)), ant.TextSecondary())
								})
								all := strings.Join(urls, "\n")
								ant.Button(tr("gh.copy_all_mirrors"), ant.ButtonText(), ant.OnClick(func() { a.copyText(all) }))
							})
						}
						mgo.Column().Style(s.Width(s.Fill), s.Gap(t.Space(1))).Children(func() {
							for _, line := range strings.Split(mirrors, "\n") {
								if line == "" {
									continue
								}
								// ssh 提示行没有竖线分隔，直接文本展示；
								// 镜像行格式为 name|URL，URL 提供复制按钮。
								name, url, hasURL := strings.Cut(line, "|")
								mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Align(s.Center), s.Wrap(true)).Children(func() {
									mgo.Box().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
										if hasURL {
											ant.Tag(name)
											ant.Paragraph(url)
										} else {
											hintParagraph(line, ant.TextSecondary())
										}
									})
									if hasURL {
										text := url
										ant.Button(tr("gh.copy"), ant.ButtonText(), ant.OnClick(func() { a.copyText(text) }))
									}
								})
							}
						})
					}
				})
			})

			// git 配置片段结果（跟随主结果）
			mgo.Dynamic(func() {
				a.ghErr.Get()
				git := a.ghGitOut.Get()
				if a.ghErr.Peek() != "" {
					return
				}
				if git != "" {
					a.section(tr("gh.git_result"), func() {
						a.codeBlock(git)
						mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2))).Children(func() {
							ant.Button(tr("gh.copy"), ant.ButtonText(), ant.OnClick(func() { a.copyText(git) }))
						})
					})
				}
			})
		})

		// 卡片 2：镜像测速（桌面专属）
		mgo.Show(func() bool { return platform.IsDesktop() && mode.Get() == ghTabMore }, func() {
			a.section(tr("gh.speed_title"), func() {
				if !platform.IsDesktop() {
					liveAlert(tr("common.desktop_only"), ant.AlertType(ant.StatusWarning), ant.AlertDescription(tr("gh.web_degrade")))
					return
				}
				mgo.Dynamic(func() {
					running := a.ghSpeedRunning.Get()
					mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Wrap(true), s.Align(s.Center)).Children(func() {
						ant.Button(tr("gh.speed_run"), ant.Primary(), ant.Disabled(running), ant.OnClick(a.runGhSpeed))
					})
					if running {
						liveHintParagraph(tr("gh.speed_running"), ant.TextSecondary())
						return
					}
					if e := a.ghSpeedErr.Get(); e != "" {
						liveHintErrorParagraph(e, ant.TextSecondary())
						return
					}
					if out := a.ghSpeedOut.Get(); out != "" {
						a.codeBlock(out)
					}
				})
			})

			// 卡片 3：hosts 拉取（桌面专属）
			a.section(tr("gh.hosts_title"), func() {
				hintParagraph(tr("gh.hosts_desc"), ant.TextSecondary())
				if !platform.IsDesktop() {
					liveAlert(tr("common.desktop_only"), ant.AlertType(ant.StatusWarning))
					return
				}
				mgo.Dynamic(func() {
					running := a.ghHostsRunning.Get()
					mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Wrap(true), s.Align(s.Center)).Children(func() {
						ant.Button(tr("gh.hosts_fetch"), ant.Disabled(running), ant.OnClick(a.runGhHosts))
					})
					if running {
						liveHintParagraph(tr("gh.hosts_fetching"), ant.TextSecondary())
						return
					}
					if e := a.ghHostsErr.Get(); e != "" {
						liveHintErrorParagraph(e, ant.TextSecondary())
						return
					}
					if out := a.ghHostsOut.Get(); out != "" {
						mgo.Column().Style(s.Width(s.Fill), s.Gap(t.Space(2))).Children(func() {
							a.codeBlock(out)
							ant.Button(tr("gh.hosts_copy"), ant.ButtonText(), ant.OnClick(func() { a.copyText(a.ghHostsOut.Peek()) }))
						})
					}
				})
				hintParagraph(tr("gh.hosts_path_win"), ant.TextSecondary())
				hintParagraph(tr("gh.hosts_path_mac"), ant.TextSecondary())
				hintParagraph(tr("gh.hosts_path_nix"), ant.TextSecondary())
			})

			// 卡片 4：深度加速指引
			a.section(tr("gh.deep_title"), func() {
				ant.Paragraph(tr("gh.deep_desc"))
				hintParagraph(tr("gh.dev_sidecar"), ant.TextSecondary())
				hintParagraph(tr("gh.fastgithub"), ant.TextSecondary())
				hintParagraph(tr("gh.ghproxy_ref"), ant.TextSecondary())
			})
		})

		// Web 只保留可用的链接转换，其余桌面能力用一句说明带过，不重复三条 Alert。
		mgo.Show(func() bool { return !platform.IsDesktop() }, func() {
			hintParagraph(tr("gh.web_desktop_note"), ant.TextSecondary())
			ant.Link(tr("shot.desktop_download"), "https://github.com/lishuangquan1987/tol/releases/latest")
		})
	})
}

// ghPager 渲染搜索结果分页条；非空结果页与“满页后的空页”共用，后者仍可回上一页。
func (a *App) ghPager(t *mgo.Theme, tr func(string, ...any) string) {
	if a.ghQueryText == "" || a.ghPage <= 0 {
		return
	}
	mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Wrap(true), s.Align(s.Center), s.Padding(t.Space(2), 0)).Children(func() {
		prevPage, nextPage := a.ghPage-1, a.ghPage+1
		ant.Button(tr("gh.prev_page"), ant.Size(ant.Small), ant.Disabled(a.ghPage <= 1), ant.OnClick(func() {
			a.runGhSearchPage(prevPage)
		}))
		hintParagraph(tr("gh.page_summary", a.ghPage, len(a.ghTree)), ant.TextSecondary())
		ant.Button(tr("gh.next_page"), ant.Size(ant.Small), ant.Disabled(!a.ghHasMore), ant.OnClick(func() {
			a.runGhSearchPage(nextPage)
		}))
	})
}

// ghDisclosureRow 渲染「展开/收起」标题行：主按钮只含可读标题且暴露 expanded 状态，
// 刷新按钮留在同一 Row 的兄弟位置，避免 button 嵌套 button 让子节点从可访问树消失。
func ghDisclosureRow(label string, expanded bool, build func(), trailing func(), onClick func()) {
	mgo.Row().Style(s.Width(s.Fill), s.Align(s.Start), s.Gap(tSpace(1))).Children(func() {
		mgo.ButtonBase().Style(s.Width(s.Fill), s.Grow(1), s.MinWidth(0)).
			Role(mgo.RoleDisclosure).Label(label).Expanded(expanded).OnClick(onClick).Children(build)
		if trailing != nil {
			trailing()
		}
	})
}

// ghRepoNodeView 渲染一个仓库卡片（GitHub 搜索结果样式）：
// 头像 + 仓库名 + 描述 + topics 标签 + 元数据行（语言 ● / star / 更新时间），
// 整卡可点折叠展开 Releases（含加载圈 / 错误 Alert / 刷新）。
func (a *App) ghRepoNodeView(ni int) {
	c := mgo.Current()
	t := mgo.Untrack(c.Theme)
	lang := a.lang.Peek()
	tr := func(key string, args ...any) string { return i18n.T(lang, key, args...) }
	node := &a.ghTree[ni]
	repo := node.Repo

	// 头像（桌面端后台拉取+会话缓存；失败显示首字母占位）
	avatar := func() {
		if !platform.IsDesktop() {
			ant.Tag(strings.ToUpper(string(repo.FullName[0])))
			return
		}
		mgo.Dynamic(func() {
			src := a.ghFetchAvatar(repo.AvatarURL)
			if src == nil {
				ant.Tag(strings.ToUpper(string(repo.FullName[0])))
				return
			}
			mgo.Image(func() mgo.ImageSource { return src }).Style(
				s.Width(t.Space(6)), s.Height(t.Space(6)),
				s.Radius(t.Space(1.5)),
			)
		})
	}

	// 元数据行：● 语言 · ★ star · 更新时间（GitHub 搜索结果样式）
	metaLine := func() {
		mgo.Row().Style(s.Gap(t.Space(3)), s.Align(s.Center), s.Wrap(true)).Children(func() {
			if repo.Language != "" {
				hintParagraph(fmt.Sprintf("● %s", repo.Language), ant.TextSecondary())
			}
			hintParagraph(fmt.Sprintf("★ %s", humanStars(repo.Stars)), ant.TextSecondary())
			if age, ok := ghx.ComputeRelativeAge(repo.UpdatedAt, time.Now()); ok {
				hintParagraph(relativeUpdated(lang, age), ant.TextSecondary())
			}
			if repo.Fork {
				ant.Tag(tr("gh.fork"))
			}
		})
	}

	toggleLabel := tr("gh.show_releases", repo.FullName)
	if node.Expanded {
		toggleLabel = tr("gh.hide_releases", repo.FullName)
	}
	// 卡片头部（整卡可点折叠 / 展开）
	ghDisclosureRow(toggleLabel, node.Expanded, func() {
		mgo.Column().Style(s.Width(s.Fill), s.Gap(t.Space(1)), s.Padding(t.Space(1), t.Space(2))).Children(func() {
			mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Align(s.Center)).Children(func() {
				avatar()
				toggle := "▸ " + repo.FullName
				if node.Expanded {
					toggle = "▾ " + repo.FullName
				}
				ant.Paragraph(toggle, ant.TextStrong())
				mgo.Box().Style(s.Grow(1))
			})
			if repo.Description != "" {
				mgo.Row().Style(s.Width(s.Fill)).Children(func() {
					hintParagraph(repo.Description, ant.TextSecondary())
				})
			}
			if len(repo.Topics) > 0 {
				mgo.Row().Style(s.Gap(t.Space(1)), s.Wrap(true)).Children(func() {
					for _, tp := range repo.Topics {
						ant.Tag(tp)
					}
				})
			}
			metaLine()
		})
	}, func() {
		if node.Releases != nil && !node.Loading {
			ant.Tooltip(tr("gh.refresh_tip"), func() {
				ant.Button("", ant.ButtonText(), ant.ButtonIcon(ant.Reload),
					ant.AriaLabel(tr("gh.refresh_repo", repo.FullName)),
					ant.OnClick(func() { a.ghToggleRepo(ni, true) }))
			})
		}
	}, func() { a.ghToggleRepo(ni, false) })

	// 展开区：加载圈 / 错误 / release 折叠列表
	if node.Err != "" {
		mgo.Row().Style(s.Width(s.Fill), s.Padding(0, 0, 0, t.Space(6))).Children(func() {
			liveAlert(node.Err, ant.AlertType(ant.StatusError))
		})
	}
	if node.Loading && node.Expanded {
		mgo.Row().Style(s.Width(s.Fill), s.Padding(0, 0, 0, t.Space(6))).Children(func() {
			liveSpinner(ant.SpinnerTip(tr("gh.loading_releases", node.Repo.FullName)))
		})
		return
	}

	// 展开区：release 折叠列表
	if !node.Expanded || node.Releases == nil {
		return
	}
	if len(node.Releases) == 0 {
		mgo.Row().Style(s.Width(s.Fill), s.Padding(0, 0, 0, t.Space(6))).Children(func() {
			hintParagraph(tr("gh.no_releases", node.Repo.FullName), ant.TextSecondary())
		})
		return
	}
	mgo.Column().Style(s.Width(s.Fill), s.Gap(t.Space(1)), s.Padding(0, 0, 0, t.Space(6))).Children(func() {
		for ri := range node.Releases {
			a.ghReleaseNodeView(ni, ri)
		}
	})
}

// relativeUpdated 把相对时间渲染成本地化文案。
func relativeUpdated(lang i18n.Lang, age ghx.RelativeAge) string {
	if age.Hours < 24 {
		if age.Hours <= 1 {
			return i18n.T(lang, "gh.updated_1h")
		}
		return i18n.T(lang, "gh.updated_nh", age.Hours)
	}
	if age.Days <= 1 {
		return i18n.T(lang, "gh.updated_1d")
	}
	return i18n.T(lang, "gh.updated_nd", age.Days)
}

// ghReleaseNodeView 渲染一个 release 折叠节点：头部 + 展开时的附件列表。
// 附件按「安装包优先、校验/元数据折叠」分组，安装包再按平台归类。
func (a *App) ghReleaseNodeView(ni, ri int) {
	c := mgo.Current()
	t := mgo.Untrack(c.Theme)
	lang := a.lang.Peek()
	tr := func(key string, args ...any) string { return i18n.T(lang, key, args...) }
	node := &a.ghTree[ni]
	rel := node.Releases[ri]
	relOpen := a.ghRelOpen[ghRelKey(ni, ri)]

	// 名称与标签去重：name 与 tag 相同只显示一处
	name := rel.Name
	if name == "" || name == rel.TagName {
		name = ""
	}
	tag := rel.TagName
	if rel.Prerelease {
		tag += " · pre"
	}
	toggleLabel := tr("gh.show_assets", rel.TagName)
	if relOpen {
		toggleLabel = tr("gh.hide_assets", rel.TagName)
	}
	// 头部即折叠按钮：箭头图标 + tag + 名称 + 附件数 Tag，整行可点
	ghDisclosureRow(toggleLabel, relOpen, func() {
		mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Align(s.Center), s.Padding(t.Space(1), t.Space(2))).Children(func() {
			if relOpen {
				ant.Icon(ant.Down, ant.IconSizeDIP(t.Space(3)), ant.IconColor(s.Palette.TextMuted))
			} else {
				ant.Icon(ant.Right, ant.IconSizeDIP(t.Space(3)), ant.IconColor(s.Palette.TextMuted))
			}
			ant.Tag(tag)
			if name != "" {
				ant.Paragraph(name)
			}
			if len(rel.Assets) > 0 {
				ant.Tag(tr("gh.asset_count", len(rel.Assets)))
			}
			mgo.Box().Style(s.Grow(1))
		})
	}, func() {
		if relOpen {
			ant.Tooltip(tr("gh.refresh_tip"), func() {
				ant.Button("", ant.ButtonText(), ant.ButtonIcon(ant.Reload),
					ant.AriaLabel(tr("gh.refresh_release", rel.TagName)),
					ant.OnClick(func() { a.ghRefreshRelease(ni, ri) }))
			})
		}
	}, func() { a.ghToggleRelease(ni, ri) })

	if !relOpen {
		return
	}
	// 附件列表（release 数据已内嵌 assets，无需二次请求）
	if len(rel.Assets) == 0 {
		mgo.Row().Style(s.Width(s.Fill), s.Padding(0, 0, 0, t.Space(6))).Children(func() {
			hintParagraph(tr("gh.no_assets"), ant.TextSecondary())
		})
		return
	}
	installs, others := ghSplitAssets(rel.Assets)
	renderRows := func(title string, list []ghAssetHit, indent s.Attr) {
		if len(list) == 0 {
			return
		}
		mgo.Column().Style(s.Width(s.Fill), s.Gap(t.Space(1)), indent).Children(func() {
			if title != "" {
				ant.Paragraph(title, ant.TextStrong())
			}
			for _, hit := range list {
				ai := hit.Index
				asset := hit.Asset
				key := ghAssetKey(ni, rel.TagName, asset.Name)
				st, has := a.ghDownloads[key]
				running := has && strings.HasPrefix(st, "running:")
				pct := 0
				bps, eta := 0.0, -1
				if running {
					// running:<百分比>:<字节每秒>:<预计剩余秒数>
					fmt.Sscanf(strings.TrimPrefix(st, "running:"), "%d:%f:%d", &pct, &bps, &eta)
				}
				done := has && strings.HasPrefix(st, "done:")
				donePath := ""
				if done {
					donePath = strings.TrimPrefix(st, "done:")
				}
				failed := has && st == "failed"
				mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(3)), s.Align(s.Center)).Children(func() {
					// 下载中：附件名下方显示进度条（占满剩余宽度）；
					// 其余状态：附件名 + 大小 Tag 一行排布。
					if running {
						mgo.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(t.Space(1))).Children(func() {
							ant.Paragraph(asset.Name)
							ant.Progress(float64(pct), ant.ProgressShowText(true))
							// 速度与剩余时间：一眼知道是快是慢；速度未知时只显示百分比。
							speed := ""
							if bps > 0 {
								speed = ghSpeedText(bps)
								if eta >= 0 {
									speed = tr("gh.dl_speed_eta", speed, eta)
								} else {
									speed = tr("gh.dl_speed", speed)
								}
							}
							if speed != "" {
								hintParagraph(speed, ant.TextSecondary())
							}
						})
					} else {
						mgo.Box().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
							ant.Paragraph(asset.Name)
						})
						ant.Tag(ghx.HumanSize(asset.Size))
						if done {
							ant.Icon(ant.Check, ant.IconSizeDIP(t.Space(3)), ant.IconColor(s.Palette.Success))
						} else if failed {
							ant.Tag(tr("gh.dl_failed_short"))
						}
					}
					// 操作列：下载中给「取消」（真正中止请求）；已完成给「打开文件 / 打开所在文件夹」；
					// 其余给下载（Tooltip 标注）。
					switch {
					case running:
						ant.Button("", ant.ButtonText(), ant.ButtonIcon(ant.Close), ant.AriaLabel(tr("gh.dl_cancel")), ant.OnClick(a.ghCancelDownload))
					case done:
						openFileBtn := func() {
							ant.Button("", ant.ButtonIcon(ant.File), ant.AriaLabel(tr("gh.open_file")), ant.OnClick(func() { a.openDownload(donePath, false) }))
						}
						openFolderBtn := func() {
							ant.Button("", ant.ButtonIcon(ant.Folder), ant.AriaLabel(tr("gh.open_folder")), ant.OnClick(func() { a.openDownload(donePath, true) }))
						}
						ant.Tooltip(tr("gh.open_file"), openFileBtn)
						ant.Tooltip(tr("gh.open_folder"), openFolderBtn)
					default:
						dlBtn := func() {
							ant.Button("", ant.ButtonIcon(ant.Download), ant.AriaLabel(tr("gh.download")), ant.OnClick(func() { a.ghDownloadAsset(ni, ri, ai) }))
						}
						ant.Tooltip(tr("gh.download"), dlBtn)
					}
				})
			}
		})
	}
	indent := s.Padding(0, 0, 0, t.Space(6))
	renderRows(tr("gh.assets_installs"), installs, indent)
	renderRows(tr("gh.assets_other"), others, indent)
}

// ghInstallExt 判断附件是否为安装包 / 可执行产物（下载价值最高的那类）。
func ghInstallExt(name string) bool {
	l := strings.ToLower(name)
	for _, ext := range []string{".exe", ".msi", ".dmg", ".pkg", ".deb", ".rpm", ".appimage", ".apk", ".zip", ".tar.gz", ".tgz", ".7z"} {
		if strings.HasSuffix(l, ext) {
			return true
		}
	}
	return false
}

// ghAssetHit 把附件与其在原始列表中的下标配对（保留下载状态键稳定）。
type ghAssetHit struct {
	Index int
	Asset ghx.Asset
}

// ghSplitAssets 把附件分成「安装包 / 其它（blockmap、yml、checksum 等）」
// 两组，组内保持原始顺序。
func ghSplitAssets(assets []ghx.Asset) (installs, others []ghAssetHit) {
	for i, a := range assets {
		if ghInstallExt(a.Name) {
			installs = append(installs, ghAssetHit{Index: i, Asset: a})
		} else {
			others = append(others, ghAssetHit{Index: i, Asset: a})
		}
	}
	return installs, others
}

// humanStars 把 star 数格式化为 1.2k / 12.3k 的紧凑形式。
func humanStars(n int) string {
	if n < 1000 {
		return fmt.Sprintf("%d", n)
	}
	return fmt.Sprintf("%.1fk", float64(n)/1000)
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

// clearGhOutputs 清空链接转换结果与错误（保留输入 / 前缀）。
func (a *App) clearGhOutputs() {
	a.ghErrRaw = nil
	a.ghErr.Set("")
	a.ghKindOut.Set("")
	a.ghMirrorsOut.Set("")
	a.ghGitOut.Set("")
}

// clearGh 取消待执行自动转换，并清空输入 / 自定义前缀 / 结果 / 错误。
func (a *App) clearGh() {
	a.ghAutoGen++
	a.clearGhOutputs()
	a.ghIn.Set("")
	a.ghPrefix.Set("")
}

// runGh 是显式入口：取消待执行自动转换并立即生成，成功写一次历史。
func (a *App) runGh() {
	a.ghAutoGen++
	a.runGhNow(true)
}

// scheduleGh 在链接输入或自定义前缀变化后 160 ms 自动生成（不写历史）；空输入
// 静默清空旧结果；错误 / 成功都会覆盖旧结果，generation 丢弃过期任务。
func (a *App) scheduleGh() {
	a.ghAutoGen++
	seq := a.ghAutoGen
	run := func() {
		if seq != a.ghAutoGen {
			return
		}
		if strings.TrimSpace(a.ghIn.Peek()) == "" {
			a.clearGhOutputs()
			return
		}
		a.runGhNow(false)
	}
	if ctx := currentUIContext(); ctx != nil {
		ctx.After(ghAutoDelay, run)
		return
	}
	time.AfterFunc(ghAutoDelay, func() { a.postUI(run) })
}

// runGhNow 执行链接识别与镜像生成（离线，同步）。
func (a *App) runGhNow(record bool) {
	lang := a.lang.Peek()
	raw := strings.TrimSpace(a.ghIn.Peek())
	if raw == "" {
		a.clearGhOutputs()
		if record {
			a.ghErrRaw = i18n.E("err.ghx.empty")
			a.ghErr.Set(a.errText(a.ghErrRaw))
		}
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
	a.ghKindOut.Set(kindLabel)
	a.ghMirrorsOut.Set(a.ghMirrorsText(l, links))
	a.ghGitOut.Set(a.gitSnippet(links[0].Base, lang))
	if record {
		a.pushHistory("github", raw)
	}
}

// ghMirrorsText 用当前界面语言把镜像列表与 SSH 提示渲染为 ghMirrorsOut 的文本：
// 镜像行是 name|URL，SSH 提示行没有竖线分隔。SSH 提示只由 ghx.Parse 的 IsSSH
// 决定，语言切换时据此按新语言重建，不依赖旧语言文本的子串匹配。
func (a *App) ghMirrorsText(l ghx.Link, links []ghx.MirrorLink) string {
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
	return strings.TrimRight(b.String(), "\n")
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
// ErrRaw 重译；此处处理全局错误、搜索进度提示、已识别结果与测速 / hosts 输出）。
func (a *App) refreshGhTexts() {
	lang := a.lang.Peek()
	if a.ghErrRaw != nil {
		a.ghErr.Set(a.errText(a.ghErrRaw))
	}
	if a.ghBrowseErrR != nil {
		a.ghBrowseErr.Set(a.errText(a.ghBrowseErrR))
	}
	if a.ghBrowseMsgKey != "" {
		a.ghBrowseMsg.Set(i18n.T(lang, a.ghBrowseMsgKey))
	}
	for i := range a.ghTree {
		n := &a.ghTree[i]
		if n.ErrRaw != nil {
			n.Err = a.errText(n.ErrRaw)
		}
	}
	a.refreshGhActionTexts()
	raw := strings.TrimSpace(a.ghIn.Peek())
	if raw == "" || a.ghKindOut.Peek() == "" {
		return
	}
	links, err := ghx.Accelerate(raw, a.ghPrefix.Peek())
	if err != nil {
		return
	}
	l, perr := ghx.Parse(raw)
	if perr == nil {
		a.ghKindOut.Set(i18n.T(lang, l.Kind.Label()))
	}
	a.ghMirrorsOut.Set(a.ghMirrorsText(l, links))
	a.ghGitOut.Set(a.gitSnippet(links[0].Base, lang))
}

// ghTreeNeedsRefresh 报告搜索结果树里是否有保存了原始错误的节点（Releases 拉取 /
// 解析失败）；refreshOutputs 据此决定是否调用 refreshGhTexts 重译节点错误。
func (a *App) ghTreeNeedsRefresh() bool {
	for i := range a.ghTree {
		if a.ghTree[i].ErrRaw != nil {
			return true
		}
	}
	return false
}
