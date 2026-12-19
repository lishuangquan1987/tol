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

// refreshGhTexts 语言切换后重译 gh 页错误与已识别结果（错误、类型标签、
// 镜像列表与 git 片段基于缓存输入重新生成）。
func (a *App) refreshGhTexts() {
	if a.ghErrRaw != nil {
		a.ghErr.Set(a.errText(a.ghErrRaw))
		return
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
