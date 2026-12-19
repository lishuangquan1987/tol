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
							mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Align(s.Center)).Children(func() {
								mgo.Box().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
									ant.Paragraph(line)
								})
								ant.Button(tr("gh.copy"), ant.ButtonText(), ant.OnClick(func() { a.copyText(line) }))
							})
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
				ant.Alert(tr("common.desktop_only"), ant.AlertType(ant.StatusWarning), ant.AlertDescription(tr("gh.speed_hint")))
				return
			}
			mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Wrap(true), s.Align(s.Center)).Children(func() {
				ant.Button(a.speedButtonText(tr), ant.Primary(), ant.OnClick(a.runGhSpeed))
			})
			mgo.Dynamic(func() {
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
				ant.Button(a.hostsButtonText(tr), ant.OnClick(a.runGhHosts))
				if a.ghHostsOut.Peek() != "" {
					ant.Button(tr("gh.hosts_copy"), ant.ButtonText(), ant.OnClick(func() { a.copyText(a.ghHostsOut.Peek()) }))
				}
			})
			mgo.Dynamic(func() {
				if e := a.ghHostsErr.Get(); e != "" {
					ant.Paragraph(e, ant.TextSecondary())
					return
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

// speedButtonText / hostsButtonText 在测速 / 拉取进行中切换按钮文案。
func (a *App) speedButtonText(tr func(string, ...any) string) string {
	if a.ghRunning.Peek() {
		return tr("gh.speed_running")
	}
	return tr("gh.speed_run")
}

func (a *App) hostsButtonText(tr func(string, ...any) string) string {
	if a.ghRunning.Peek() {
		return tr("gh.hosts_fetching")
	}
	return tr("gh.hosts_fetch")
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
	if l.Owner != "" && l.Repo != "" {
		fmt.Fprintf(&b, "%s / %s", l.Owner, l.Repo)
		if l.Path != "" {
			fmt.Fprintf(&b, " · %s", l.Path)
		}
		b.WriteString("\n")
	}
	if l.IsSSH {
		b.WriteString(a.t("gh.ssh_line") + "\n")
	}
	for _, m := range links {
		fmt.Fprintf(&b, "%s\n", m.URL)
	}
	a.ghKindOut.Set(kindLabel)
	a.ghMirrorsOut.Set(strings.TrimRight(b.String(), "\n"))
	a.ghGitOut.Set(ghx.GitConfigSnippet(links[0].URL[:strings.Index(links[0].URL, "https://github.")]))
	a.pushHistory("github", raw)
}

// refreshGhTexts 语言切换后重译 gh 页错误与已识别结果。
func (a *App) refreshGhTexts() {
	if a.ghErrRaw != nil {
		a.ghErr.Set(a.errText(a.ghErrRaw))
	}
	if a.ghKindOut.Peek() == "" {
		return
	}
	// ghKindOut 已是翻译后文本；重新识别一次拿到最新语言标签。
	if raw := strings.TrimSpace(a.ghIn.Peek()); raw != "" {
		if l, err := ghx.Parse(raw); err == nil {
			a.ghKindOut.Set(i18n.T(a.lang.Peek(), l.Kind.Label()))
		}
	}
}
