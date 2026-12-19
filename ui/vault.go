package ui

import (
	s "github.com/egoist/mygo/style"
	mgo "github.com/egoist/mygo/ui"
	"github.com/lishuangquan1987/mygo-antdesign/v2/ant"

	"github.com/lishuangquan1987/tol/internal/i18n"
	"github.com/lishuangquan1987/tol/internal/platform"
	"github.com/lishuangquan1987/tol/internal/tools/hashx"
	"github.com/lishuangquan1987/tol/internal/tools/vaultx"
)

// vaultPage 是密码箱页（桌面专属）：主口令解锁 → 条目列表 → 增删改查。
// 主口令只在内存，退出应用即失效；条目全局加密文件存储。
func (a *App) vaultPage() {
	c := mgo.Current()
	t := mgo.Untrack(c.Theme)
	lang := a.lang.Peek()
	tr := func(key string, args ...any) string { return i18n.T(lang, key, args...) }
	col := a.pageColumn(t)
	col.Children(func() {
		ant.Title(tr("vault.title"), ant.H3)
		ant.Paragraph(tr("vault.desc"), ant.TextSecondary())

		if !platform.IsDesktop() {
			ant.Alert(tr("common.desktop_only"), ant.AlertType(ant.StatusWarning),
				ant.AlertDescription(tr("vault.web_degrade")))
			return
		}

		mgo.Dynamic(func() {
			a.vaultRev.Get()
			if e := a.vaultErr.Get(); e != "" {
				ant.Alert(e, ant.AlertType(ant.StatusError))
			}
			if a.vaultUnlocked {
				a.vaultListBody(tr)
			} else if vaultx.Exists() {
				a.vaultUnlockBody(tr)
			} else {
				a.vaultCreateBody(tr)
			}
		})
	})
}

// vaultTheme 获取当前主题（各 body 函数独立取用，避免依赖外层构建值）。
func vaultTheme() *mgo.Theme {
	return mgo.Untrack(mgo.Current().Theme)
}

// vaultUnlockBody 已有密码箱：主口令解锁界面。
func (a *App) vaultUnlockBody(tr func(string, ...any) string) {
	t := vaultTheme()
	th := mgo.Untrack(mgo.Current().Theme)
	_ = th
	t = th
	ant.Card(tr("vault.unlock_card"), func() {
		mgo.Column().Style(s.Width(s.Fill), s.Gap(t.Space(3))).Children(func() {
			ant.Paragraph(tr("vault.unlock_desc"), ant.TextSecondary())
			ant.PasswordInput(a.vaultPassIn,
				ant.Placeholder(tr("vault.pass_ph")),
				ant.AriaLabel(tr("vault.pass_aria")),
				ant.OnSubmit(a.vaultUnlock)).Style(s.Width(s.Fill))
			mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2))).Children(func() {
				ant.Button(tr("vault.unlock"), ant.Primary(), ant.OnSubmit(a.vaultUnlock), ant.OnClick(a.vaultUnlock))
			})
		})
	})
}

// vaultCreateBody 首次使用：创建主口令（两次输入一致才生效）。
func (a *App) vaultCreateBody(tr func(string, ...any) string) {
	t := vaultTheme()
	th := mgo.Untrack(mgo.Current().Theme)
	_ = th
	t = th
	ant.Card(tr("vault.create_card"), func() {
		mgo.Column().Style(s.Width(s.Fill), s.Gap(t.Space(3))).Children(func() {
			ant.Paragraph(tr("vault.create_desc"), ant.TextSecondary())
			mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(3)), s.Wrap(true)).Children(func() {
				mgo.Column().Style(a.fieldStyle(), s.Gap(t.Space(1))).Children(func() {
					ant.Paragraph(tr("vault.new_pass"), ant.TextStrong())
					ant.PasswordInput(a.vaultNewPass,
						ant.Placeholder(tr("vault.new_pass_ph")),
						ant.AriaLabel(tr("vault.new_pass_aria"))).Style(s.Width(s.Fill))
				})
				mgo.Column().Style(a.fieldStyle(), s.Gap(t.Space(1))).Children(func() {
					ant.Paragraph(tr("vault.new_pass2"), ant.TextStrong())
					ant.PasswordInput(a.vaultNewPass2,
						ant.Placeholder(tr("vault.new_pass2_ph")),
						ant.AriaLabel(tr("vault.new_pass2_aria"))).Style(s.Width(s.Fill))
				})
			})
			mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Wrap(true)).Children(func() {
				ant.Button(tr("vault.create"), ant.Primary(), ant.OnClick(a.vaultCreate))
				ant.Button(tr("vault.gen_pass"), ant.ButtonText(), ant.OnClick(func() {
					if pw, err := hashx.Password(hashx.PasswordOptions{
						Length: 20, Upper: true, Lower: true, Digits: true, Symbols: true,
					}); err == nil {
						a.vaultNewPass.Set(pw)
						a.vaultNewPass2.Set(pw)
					}
				}))
			})
			ant.Paragraph(tr("vault.create_hint"), ant.TextSecondary())
		})
	})
}

// vaultListBody 已解锁：搜索 + 条目列表 + 新增 / 锁定。
func (a *App) vaultListBody(tr func(string, ...any) string) {
	t := vaultTheme()
	t = mgo.Untrack(mgo.Current().Theme)
	mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(3)), s.Align(s.Center)).Children(func() {
		ant.SearchInput(a.vaultSearch,
			ant.Placeholder(tr("vault.search_ph")),
			ant.AriaLabel(tr("vault.search_aria"))).Style(s.Grow(1))
		ant.Button(tr("vault.add"), ant.Primary(), ant.OnClick(func() { a.vaultOpenForm("") }))
		ant.Button(tr("vault.lock"), ant.ButtonText(), ant.OnClick(a.vaultLock))
	})
	mgo.Dynamic(func() {
		a.vaultSearch.Get()
		a.vaultFormOpen.Get()
		a.vaultFormErr.Get()
		if a.vaultFormOpen.Peek() {
			a.vaultFormBody(tr)
		}
		visible := vaultx.Search(a.vaultEntries, a.vaultSearch.Peek())
		if len(visible) == 0 {
			ant.Paragraph(tr("vault.empty"), ant.TextSecondary())
			return
		}
		mgo.Column().Style(s.Width(s.Fill), s.Gap(t.Space(2))).Children(func() {
			for _, e := range visible {
				a.vaultEntryRow(e)
			}
		})
	})
}

// vaultEntryRow 渲染一条凭据卡片：标题 + 账号 + 密码（显隐 / 复制）+ 备注 + 编辑 / 删除。
func (a *App) vaultEntryRow(e vaultx.Entry) {
	_ = vaultTheme()
	t := mgo.Untrack(mgo.Current().Theme)
	tr := func(key string, args ...any) string { return i18n.T(a.tLang(), key, args...) }
	_ = tr
	key := e.ID
	revealed := a.vaultRevealed[key]

	passText := "••••••••"
	showIcon := ant.Eye
	if revealed {
		passText = e.Password
		showIcon = ant.Close
	}
	ant.Card("", func() {
		mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(3)), s.Align(s.Start)).Children(func() {
			mgo.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(t.Space(1))).Children(func() {
				ant.Paragraph(e.Title, ant.TextStrong())
				if e.Username != "" {
					ant.Paragraph(e.Username, ant.TextSecondary())
				}
				if e.Password != "" {
					mgo.Row().Style(s.Gap(t.Space(2)), s.Align(s.Center)).Children(func() {
						ant.Paragraph(passText)
						ant.Button("", ant.ButtonText(), ant.ButtonIcon(showIcon), ant.OnClick(func() {
							a.vaultToggleReveal(key)
						}))
						ant.Button("", ant.ButtonText(), ant.ButtonIcon(ant.Copy), ant.OnClick(func() {
							a.copyText(e.Password)
						}))
					})
				}
				if e.URL != "" {
					ant.Paragraph(e.URL, ant.TextSecondary())
				}
				if e.Note != "" {
					ant.Paragraph(e.Note, ant.TextSecondary())
				}
			})
			mgo.Row().Style(s.Gap(t.Space(1)), s.NoShrink(true)).Children(func() {
				ant.Button("", ant.ButtonText(), ant.ButtonIcon(ant.Edit), ant.OnClick(func() {
					a.vaultOpenForm(e.ID)
				}))
				ant.Button("", ant.ButtonText(), ant.ButtonIcon(ant.IconDelete), ant.OnClick(func() {
					a.vaultDelete(e.ID)
				}))
			})
		})
	})
	_ = t
}

// vaultFormBody 新增 / 编辑表单。
func (a *App) vaultFormBody(tr func(string, ...any) string) {
	t := vaultTheme()
	t = mgo.Untrack(mgo.Current().Theme)
	title := tr("vault.add")
	if a.vaultEditID != "" {
		title = tr("vault.edit")
	}
	ant.Card(title, func() {
		mgo.Column().Style(s.Width(s.Fill), s.Gap(t.Space(3))).Children(func() {
			if e := a.vaultFormErr.Peek(); e != "" {
				ant.Alert(e, ant.AlertType(ant.StatusError))
			}
			textField := func(label, ph, aria string, sig *mgo.Signal[string]) {
				mgo.Column().Style(s.Width(s.Fill), s.Gap(t.Space(1))).Children(func() {
					ant.Paragraph(label, ant.TextStrong())
					ant.TextInput(sig, ant.Placeholder(ph), ant.AriaLabel(aria)).Style(s.Width(s.Fill))
				})
			}
			textField(tr("vault.f_title"), tr("vault.f_title_ph"), tr("vault.f_title"), a.vaultFTitle)
			mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(3)), s.Wrap(true)).Children(func() {
				mgo.Column().Style(a.fieldStyle(), s.Gap(t.Space(1))).Children(func() {
					ant.Paragraph(tr("vault.f_user"), ant.TextStrong())
					ant.TextInput(a.vaultFUser, ant.Placeholder(tr("vault.f_user_ph")), ant.AriaLabel(tr("vault.f_user"))).Style(s.Width(s.Fill))
				})
				mgo.Column().Style(a.fieldStyle(), s.Gap(t.Space(1))).Children(func() {
					ant.Paragraph(tr("vault.f_pass"), ant.TextStrong())
					mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(1))).Children(func() {
						ant.PasswordInput(a.vaultFPass, ant.Placeholder(tr("vault.f_pass_ph")), ant.AriaLabel(tr("vault.f_pass"))).Style(s.Grow(1))
						ant.Tooltip(tr("vault.gen_pass2"), func() {
							ant.Button("", ant.ButtonIcon(ant.Reload), ant.OnClick(func() {
								if pw, err := hashx.Password(hashx.PasswordOptions{
									Length: 20, Upper: true, Lower: true, Digits: true, Symbols: true,
								}); err == nil {
									a.vaultFPass.Set(pw)
								}
							}))
						})
					})
				})
			})
			textField(tr("vault.f_url"), tr("vault.f_url_ph"), tr("vault.f_url"), a.vaultFURL)
			mgo.Column().Style(s.Width(s.Fill), s.Gap(t.Space(1))).Children(func() {
				ant.Paragraph(tr("vault.f_note"), ant.TextStrong())
				textArea(a.vaultFNote,
					ant.Placeholder(tr("vault.f_note_ph")),
					ant.TextAreaRows(3),
					ant.AriaLabel(tr("vault.f_note")))
			})
			mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2))).Children(func() {
				ant.Button(tr("vault.save"), ant.Primary(), ant.OnClick(a.vaultSaveEntry))
				ant.Button(tr("vault.cancel"), ant.ButtonText(), ant.OnClick(a.vaultCloseForm))
			})
		})
	})
}
