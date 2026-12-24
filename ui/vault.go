package ui

import (
	"strings"

	s "github.com/egoist/mygo/style"
	mgo "github.com/egoist/mygo/ui"
	"github.com/lishuangquan1987/mygo-antdesign/v2/ant"

	"github.com/lishuangquan1987/tol/internal/i18n"
	"github.com/lishuangquan1987/tol/internal/platform"
	"github.com/lishuangquan1987/tol/internal/tools/hashx"
	"github.com/lishuangquan1987/tol/internal/tools/vaultx"
)

const vaultMinMasterLen = 8

// 导入来源（ToggleGroup 下标），两端共用以便页面渲染；文件过滤器与动作在 vault_actions。
const (
	vaultImportSrcTOL = iota
	vaultImportSrcChrome
	vaultImportSrcFirefox
	vaultImportSrcBitwarden
	vaultImportSrcKeePass
	vaultImportSrcOther
	vaultImportSrcCount
)

// vaultNotice 是密码箱列表上方的绿色提示（导入汇总 / 备份路径），Key 为 i18n key。
type vaultNotice struct {
	Key  string
	Args []any
}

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
		hintParagraph(tr("vault.desc"), ant.TextSecondary())

		if !platform.IsDesktop() {
			liveAlert(tr("common.desktop_only"), ant.AlertType(ant.StatusWarning),
				ant.AlertDescription(tr("vault.web_degrade")))
			return
		}

		mgo.Dynamic(func() {
			a.vaultRev.Get()
			if e := a.vaultErr.Get(); e != "" {
				liveAlert(e, ant.AlertType(ant.StatusError))
			}
			for _, n := range a.vaultNotices {
				liveAlert(tr(n.Key, n.Args...), ant.AlertType(ant.StatusSuccess))
			}
			if a.vaultUnlocked {
				a.vaultListBody(tr)
			} else if platform.VaultExists() {
				a.vaultUnlockBody(tr)
			} else {
				a.vaultCreateBody(tr)
				// 换机 / 重装时用户只有备份文件、还没有本地密码箱：在首屏直接提供
				// 「从 TOL 备份恢复」，不用先创建一个空密码箱再解锁找导入。
				_ = a.vaultImportOpen.Get()
				if a.vaultImportOpen.Get() {
					a.vaultImportBody(tr, t)
				}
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
			hintParagraph(tr("vault.unlock_desc"), ant.TextSecondary())
			ant.PasswordInput(a.vaultPassIn, ant.Placeholder(tr("vault.pass_ph")), ant.AriaLabel(tr("vault.pass_aria")), ant.OnSubmit(a.vaultUnlock)).Style(s.Width(s.Fill))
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
			hintParagraph(tr("vault.create_desc"), ant.TextSecondary())
			mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(3)), s.Wrap(true)).Children(func() {
				mgo.Column().Style(a.fieldStyle(), s.Gap(t.Space(1))).Children(func() {
					ant.Paragraph(tr("vault.new_pass"), ant.TextStrong())
					ant.PasswordInput(a.vaultNewPass, ant.Placeholder(tr("vault.new_pass_ph")), ant.AriaLabel(tr("vault.new_pass_aria"))).Style(s.Width(s.Fill))
				})
				mgo.Column().Style(a.fieldStyle(), s.Gap(t.Space(1))).Children(func() {
					ant.Paragraph(tr("vault.new_pass2"), ant.TextStrong())
					ant.PasswordInput(a.vaultNewPass2, ant.Placeholder(tr("vault.new_pass2_ph")), ant.AriaLabel(tr("vault.new_pass2_aria"))).Style(s.Width(s.Fill))
				})
			})
			mgo.Dynamic(func() {
				pw := a.vaultNewPass.Get()
				if pw == "" {
					return
				}
				level, scoreKey := hashx.Strength(pw)
				mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Align(s.Center), s.Wrap(true)).Children(func() {
					a.passwordStrengthMeter(t, level)
					ant.Tag(tr("hash.strength", tr(scoreKey)))
					if n := len([]rune(pw)); n < vaultMinMasterLen {
						hintParagraph(tr("vault.min_hint", vaultMinMasterLen, n), ant.TextSecondary())
					}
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
				ant.Button(tr("vault.restore"), ant.ButtonText(), ant.OnClick(a.vaultStartRestore))
			})
		})
	})
}

// vaultListBody 已解锁：搜索 + 条目列表 + 新增 / 锁定。
func (a *App) vaultListBody(tr func(string, ...any) string) {
	t := vaultTheme()
	t = mgo.Untrack(mgo.Current().Theme)
	mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Align(s.Center), s.Wrap(true)).Children(func() {
		ant.SearchInput(a.vaultSearch, ant.Placeholder(tr("vault.search_ph")), ant.AriaLabel(tr("vault.search_aria")), ant.OnChange(func() { a.vaultCancelDelete() })).Style(s.Grow(1))
		ant.Button(tr("vault.add"), ant.Primary(), ant.OnClick(func() { a.vaultOpenForm("") }))
		ant.Button(tr("vault.import"), ant.ButtonText(), ant.OnClick(a.vaultToggleImport))
		ant.Button(tr("vault.export"), ant.ButtonText(), ant.OnClick(a.vaultExport))
		ant.Button(tr("vault.lock"), ant.ButtonText(), ant.OnClick(a.vaultLock))
	})
	mgo.Dynamic(func() {
		a.vaultSearch.Get()
		a.vaultFormOpen.Get()
		a.vaultFormErr.Get()
		a.vaultUiRev.Get()
		all := len(a.vaultEntries)
		kw := strings.TrimSpace(a.vaultSearch.Peek())
		visible := vaultx.Search(a.vaultEntries, kw)
		if all == 0 {
			hintParagraph(tr("vault.empty"), ant.TextSecondary())
			hintParagraph(tr("vault.empty_import_hint"), ant.TextSecondary())
		} else {
			if kw == "" {
				hintParagraph(tr("vault.count", all), ant.TextSecondary())
			} else {
				hintParagraph(tr("vault.count_match", len(visible), all), ant.TextSecondary())
			}
		}
		if a.vaultFormOpen.Peek() {
			a.vaultFormBody(tr)
		}
		mgo.Dynamic(func() {
			if a.vaultImportOpen.Get() {
				a.vaultImportBody(tr, t)
			}
		})
		if all == 0 {
			return
		}
		if len(visible) == 0 {
			mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Align(s.Center), s.Wrap(true)).Children(func() {
				hintParagraph(tr("vault.no_match", kw), ant.TextSecondary())
				ant.Button(tr("vault.clear_search"), ant.ButtonText(), ant.OnClick(a.vaultClearSearch))
			})
			return
		}
		mgo.Column().Style(s.Width(s.Fill), s.Gap(t.Space(2))).Children(func() {
			for _, e := range visible {
				a.vaultEntryRow(e)
			}
		})
	})
}

// vaultImportBody 是「导入密码」卡片：来源 ToggleGroup（默认 TOL 备份）、TOL 备份主口令、
// 选择文件 + 导入 / 取消；错误留在卡片内，成功后由列表上方的绿色提示汇报。
func (a *App) vaultImportBody(tr func(string, ...any) string, t *mgo.Theme) {
	mgo.Dynamic(func() {
		// 只跟踪来源与卡片状态：输入备份主口令时不重建卡片，避免输入框每敲一个字就丢焦点；
		// 「导入」按钮的可用态由它自己的 Dynamic 跟踪主口令。
		src := a.vaultImportSrc.Get()
		a.vaultUiRev.Get()
		restore := !a.vaultUnlocked
		if restore {
			// 无本地密码箱时只允许恢复 TOL 加密备份；CSV 导入会要求已有主口令。
			src = vaultImportSrcTOL
		}
		title := tr("vault.import_card")
		if restore {
			title = tr("vault.restore_card")
		}
		ant.Card(title, func() {
			mgo.Column().Style(s.Width(s.Fill), s.Gap(t.Space(3))).Children(func() {
				if !restore {
					mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Wrap(true), s.Align(s.Center)).Children(func() {
						ant.Paragraph(tr("vault.import_source"), ant.TextStrong())
						ant.ToggleGroup(a.vaultImportSrc, []string{
							tr("vault.import_src.tol"), tr("vault.import_src.chrome"), tr("vault.import_src.firefox"),
							tr("vault.import_src.bitwarden"), tr("vault.import_src.keepass"), tr("vault.import_src.other"),
						}, ant.AriaLabel(tr("vault.import_source")), ant.OnChange(a.vaultSetImportSource))
					})
				}
				if src == vaultImportSrcTOL {
					ant.PasswordInput(a.vaultImportPass, ant.Placeholder(tr("vault.import_pass_ph")), ant.AriaLabel(tr("vault.import_pass"))).Style(s.Width(s.Fill))
					hintParagraph(tr("vault.import_pass_hint"), ant.TextSecondary())
				}
				if a.vaultImportErrRaw != nil {
					liveAlert(a.errText(a.vaultImportErrRaw), ant.AlertType(ant.StatusError))
				}
				mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Wrap(true), s.Align(s.Center)).Children(func() {
					ant.Button(tr("vault.import_pick"), ant.OnClick(a.vaultPickImportFile))
					if a.vaultImportName != "" {
						hintParagraph(tr("vault.import_picked", a.vaultImportName), ant.TextSecondary())
					}
					mgo.Dynamic(func() {
						pass := a.vaultImportPass.Get()
						ready := len(a.vaultImportData) > 0 && (src != vaultImportSrcTOL || pass != "")
						opts := []ant.ControlOption{ant.Primary(), ant.AriaLabel(tr("vault.import_do_aria")), ant.OnClick(a.vaultDoImport)}
						if !ready {
							opts = append(opts, ant.Disabled(true))
						}
						ant.Button(tr("vault.import_do"), opts...)
					})
					ant.Button(tr("vault.cancel"), ant.ButtonText(), ant.OnClick(a.vaultCloseImport))
				})
				if restore {
					hintParagraph(tr("vault.restore_hint"), ant.TextSecondary())
				} else {
					hintParagraph(tr("vault.import_hint"), ant.TextSecondary())
				}
			})
		})
	})
}

// vaultEntryRow 渲染一条凭据卡片：标题 + 账号 + 密码（显隐 / 复制）+ 备注 + 编辑 / 删除。
func (a *App) vaultEntryRow(e vaultx.Entry) {
	t := mgo.Untrack(mgo.Current().Theme)
	tr := func(key string, args ...any) string { return i18n.T(a.tLang(), key, args...) }
	key := e.ID
	revealed := a.vaultRevealed[key]

	passText := "••••••••"
	showIcon := ant.Eye
	if revealed {
		passText = e.Password
		showIcon = ant.Close
	}
	ant.Card("", func() {
		mgo.Column().Style(s.Width(s.Fill), s.Gap(t.Space(2))).Children(func() {
			mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(3)), s.Align(s.Start), s.Wrap(true)).Children(func() {
				mgo.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(t.Space(1))).Children(func() {
					ant.Paragraph(e.Title, ant.TextStrong())
					if e.Username != "" {
						mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Align(s.Center), s.Wrap(true)).Children(func() {
							hintParagraph(e.Username, ant.TextSecondary())
							ant.Button(tr("vault.copy_user"), ant.ButtonText(), ant.ButtonIcon(ant.Copy), ant.AriaLabel(tr("vault.copy_user")), ant.OnClick(func() {
								a.copyText(e.Username)
							}))
						})
					}
					if e.Password != "" {
						toggleKey := "vault.reveal"
						if revealed {
							toggleKey = "vault.hide"
						}
						mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Align(s.Center), s.Wrap(true)).Children(func() {
							ant.Paragraph(passText)
							ant.Button(tr(toggleKey), ant.ButtonText(), ant.ButtonIcon(showIcon), ant.AriaLabel(tr(toggleKey)), ant.OnClick(func() {
								a.vaultToggleReveal(key)
							}))
							ant.Button(tr("vault.copy_pass"), ant.ButtonText(), ant.ButtonIcon(ant.Copy), ant.AriaLabel(tr("vault.copy_pass")), ant.OnClick(func() {
								a.copyText(e.Password)
							}))
						})
					}
					if e.URL != "" {
						mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Align(s.Center), s.Wrap(true)).Children(func() {
							hintParagraph(e.URL, ant.TextSecondary())
							ant.Button(tr("vault.copy_url"), ant.ButtonText(), ant.ButtonIcon(ant.Copy), ant.AriaLabel(tr("vault.copy_url")), ant.OnClick(func() {
								a.copyText(e.URL)
							}))
						})
					}
					if e.Note != "" {
						hintParagraph(e.Note, ant.TextSecondary())
					}
				})
				mgo.Row().Style(s.Gap(t.Space(1)), s.NoShrink(true)).Children(func() {
					ant.Tooltip(tr("vault.edit"), func() {
						ant.Button("", ant.ButtonText(), ant.ButtonIcon(ant.Edit), ant.AriaLabel(tr("vault.edit")), ant.OnClick(func() {
							a.vaultOpenForm(e.ID)
						}))
					})
					ant.Tooltip(tr("vault.delete"), func() {
						ant.Button("", ant.ButtonText(), ant.ButtonIcon(ant.IconDelete), ant.AriaLabel(tr("vault.delete")), ant.OnClick(func() {
							a.vaultAskDelete(e.ID)
						}))
					})
				})
			})
			if a.vaultDeleteID == key {
				mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Align(s.Center), s.Wrap(true)).Children(func() {
					ant.Paragraph(tr("vault.delete_confirm", e.Title), ant.TextStrong())
					ant.Button(tr("vault.delete_yes"), ant.Danger(), ant.OnClick(func() { a.vaultConfirmDelete(key) }))
					ant.Button(tr("vault.cancel"), ant.ButtonText(), ant.OnClick(a.vaultCancelDelete))
				})
			}
		})
	})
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
				liveAlert(e, ant.AlertType(ant.StatusError))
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
					mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(1)), s.Wrap(true), s.Align(s.Center)).Children(func() {
						ant.PasswordInput(a.vaultFPass, ant.Placeholder(tr("vault.f_pass_ph")), ant.AriaLabel(tr("vault.f_pass"))).Style(s.Grow(1))
						ant.Button(tr("vault.gen_pass2"), ant.ButtonText(), ant.ButtonIcon(ant.Reload), ant.AriaLabel(tr("vault.gen_pass2")), ant.OnClick(func() {
							if pw, err := hashx.Password(hashx.PasswordOptions{
								Length: 20, Upper: true, Lower: true, Digits: true, Symbols: true,
							}); err == nil {
								a.vaultFPass.Set(pw)
							}
						}))
					})
					mgo.Dynamic(func() {
						pw := a.vaultFPass.Get()
						if pw == "" {
							return
						}
						level, scoreKey := hashx.Strength(pw)
						mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Align(s.Center), s.Wrap(true)).Children(func() {
							a.passwordStrengthMeter(t, level)
							ant.Tag(tr("hash.strength", tr(scoreKey)))
						})
					})
					hintParagraph(tr("vault.f_pass_hint"), ant.TextSecondary())
				})
			})
			textField(tr("vault.f_url"), tr("vault.f_url_ph"), tr("vault.f_url"), a.vaultFURL)
			mgo.Column().Style(s.Width(s.Fill), s.Gap(t.Space(1))).Children(func() {
				ant.Paragraph(tr("vault.f_note"), ant.TextStrong())
				textArea(a.vaultFNote, 3, tr("vault.f_note_ph"), tr("vault.f_note"), nil)
			})
			mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2))).Children(func() {
				ant.Button(tr("vault.save"), ant.Primary(), ant.OnClick(a.vaultSaveEntry))
				ant.Button(tr("vault.cancel"), ant.ButtonText(), ant.OnClick(a.vaultCloseForm))
			})
		})
	})
}
