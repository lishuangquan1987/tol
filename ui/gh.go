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

func (a *App) ghPage() {
	c := mgo.Current()
	t := mgo.Untrack(c.Theme)
	lang := a.lang.Peek()
	tr := func(key string, args ...any) string { return i18n.T(lang, key, args...) }
	col := a.pageColumn(t)
	col.Children(func() {
		ant.Title(tr("gh.title"), ant.H3)
		ant.Paragraph(tr("gh.desc"))

		// 卡片 0：仓库浏览（搜索 → release → 附件 → 下载，桌面专属）
		ant.Card(tr("gh.browse_title"), func() {
			if !platform.IsDesktop() {
				ant.Alert(tr("common.desktop_only"), ant.AlertType(ant.StatusWarning), ant.AlertDescription(tr("gh.web_degrade")))
				return
			}
			mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Align(s.Center)).Children(func() {
				mgo.Column().Style(a.fieldStyle(), s.Gap(t.Space(1))).Children(func() {
					ant.TextInput(a.ghQuery,
						ant.Placeholder(tr("gh.search_ph")),
						ant.AriaLabel(tr("gh.search_aria")))
				})
				ant.Button(tr("gh.search_run"), ant.Primary(), ant.OnClick(a.runGhSearch))
			})
			mgo.Dynamic(func() {
				if msg := a.ghBrowseMsg.Get(); msg != "" {
					ant.Paragraph(msg, ant.TextSecondary())
				}
				if e := a.ghBrowseErr.Get(); e != "" {
					ant.Paragraph(e, ant.TextSecondary())
				}
			})
			mgo.Dynamic(func() {
				rev := a.ghRepoRev.Get()
				if len(a.ghRepos) == 0 || rev == 0 {
					return
				}
				// 仓库列表：名称 + star + 描述，点击进入 release 列表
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
							ant.Button(tr("gh.view_releases"), ant.ButtonText(), ant.OnClick(func() { a.runGhReleases(idx) }))
						})
					}
				})
			})
			mgo.Dynamic(func() {
				if len(a.ghReleases) == 0 || a.ghRelRev.Get() == 0 {
					return
				}
				// release 列表：标签 + 名称，点击进入附件列表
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
						mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Align(s.Center)).Children(func() {
							mgo.Box().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
								ant.Tag(tag)
								ant.Paragraph(name)
							})
							ant.Button(tr("gh.view_assets"), ant.ButtonText(), ant.OnClick(func() { a.showAssets(idx) }))
						})
					}
				})
			})
			mgo.Dynamic(func() {
				if len(a.ghAssetRel.Assets) == 0 || a.ghAssetRev.Get() == 0 {
					return
				}
				// 附件列表：名称 + 大小 + 下载按钮（自动镜像切换）
				mgo.Column().Style(s.Width(s.Fill), s.Gap(t.Space(1))).Children(func() {
					for i, asset := range a.ghAssetRel.Assets {
						idx := i
						asset := asset
						mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Align(s.Center)).Children(func() {
							mgo.Box().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
								ant.Paragraph(asset.Line())
							})
							ant.Button(tr("gh.download"), ant.OnClick(func() { a.runGhDownload(idx) }))
						})
					}
				})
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

// runGhSearch 搜索 GitHub 仓库（桌面端后台执行）。
func (a *App) runGhSearch() {
	lang := a.lang.Peek()
	query := strings.TrimSpace(a.ghQuery.Peek())
	if query == "" {
		a.ghBrowseErr.Set(i18n.T(lang, "err.ghx.empty_search"))
		return
	}
	if a.ghDownloading {
		return
	}
	a.ghBrowseErr.Set("")
	a.ghBrowseMsg.Set(i18n.T(lang, "gh.searching"))
	// 清空下游列表
	a.ghRepos = nil
	a.ghRepoRev.Set(a.ghRepoRev.Peek() + 1)
	a.ghReleases = nil
	a.ghRelRev.Set(a.ghRelRev.Peek() + 1)
	a.ghAssetRel = ghx.Release{}
	a.ghAssetRev.Set(a.ghAssetRev.Peek() + 1)
	url := ghx.SearchAPIURL(query, 15)
	go func() {
		body, err := ghAPIGet(url)
		if err != nil {
			a.ghBrowseMsg.Set("")
			a.ghBrowseErrR = err
			a.ghBrowseErr.Set(a.errText(err))
			return
		}
		repos, perr := ghx.ParseRepoSearch(body)
		if perr != nil {
			a.ghBrowseMsg.Set("")
			a.ghBrowseErrR = perr
			a.ghBrowseErr.Set(a.errText(perr))
			return
		}
		a.ghRepos = repos
		a.ghBrowseMsg.Set("")
		a.ghBrowseErr.Set("")
		a.ghRepoRev.Set(a.ghRepoRev.Peek() + 1)
	}()
}

// runGhReleases 拉取某仓库的 release 列表（后台执行）。
func (a *App) runGhReleases(idx int) {
	if idx < 0 || idx >= len(a.ghRepos) || a.ghDownloading {
		return
	}
	lang := a.lang.Peek()
	full := a.ghRepos[idx].FullName
	a.ghBrowseErr.Set("")
	a.ghBrowseMsg.Set(i18n.T(lang, "gh.loading_releases", full))
	a.ghReleases = nil
	a.ghRelRev.Set(a.ghRelRev.Peek() + 1)
	a.ghAssetRel = ghx.Release{}
	a.ghAssetRev.Set(a.ghAssetRev.Peek() + 1)
	url := ghx.ReleasesAPIURL(full)
	go func() {
		body, err := ghAPIGet(url)
		if err != nil {
			a.ghBrowseMsg.Set("")
			a.ghBrowseErrR = err
			a.ghBrowseErr.Set(a.errText(err))
			return
		}
		rels, perr := ghx.ParseReleases(body)
		if perr != nil {
			a.ghBrowseMsg.Set("")
			a.ghBrowseErrR = perr
			a.ghBrowseErr.Set(a.errText(perr))
			return
		}
		a.ghRelOwner = full
		a.ghReleases = rels
		a.ghBrowseMsg.Set("")
		a.ghBrowseErr.Set("")
		a.ghRelRev.Set(a.ghRelRev.Peek() + 1)
	}()
}

// showAssets 进入某 release 的附件列表（纯内存切换，无需网络）。
func (a *App) showAssets(idx int) {
	if idx < 0 || idx >= len(a.ghReleases) || a.ghDownloading {
		return
	}
	a.ghAssetRel = a.ghReleases[idx]
	a.ghAssetRev.Set(a.ghAssetRev.Peek() + 1)
}

// runGhDownload 下载附件：先确保镜像探测缓存，按延迟优先级逐个镜像尝试，
// 全部失败时报错。进度通过 ghBrowseMsg 更新。
func (a *App) runGhDownload(idx int) {
	if a.ghDownloading {
		return
	}
	if idx < 0 || idx >= len(a.ghAssetRel.Assets) {
		return
	}
	lang := a.lang.Peek()
	asset := a.ghAssetRel.Assets[idx]
	a.ghDownloading = true
	a.ghBrowseErr.Set("")
	a.ghBrowseMsg.Set(i18n.T(lang, "gh.dl_probing"))
	probes := a.ensureProbes()
	fallbacks := ghx.MirrorFallbacks(probes)
	go func() {
		path, err := a.downloadViaMirrors(asset, fallbacks, "", func(percent int) {
			a.ghBrowseMsg.Set(i18n.T(lang, "gh.dl_progress", percent))
		})
		a.ghDownloading = false
		if err != nil {
			a.ghBrowseMsg.Set("")
			a.ghBrowseErrR = err
			a.ghBrowseErr.Set(a.errText(err))
			return
		}
		a.ghBrowseErr.Set("")
		a.ghBrowseMsg.Set(i18n.T(lang, "gh.dl_done", path))
	}()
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
