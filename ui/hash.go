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
	"github.com/lishuangquan1987/tol/internal/tools/hashx"
)

const (
	hashAutoDelay     = 220 * time.Millisecond
	hashAutoMaxBytes  = 256 << 10
	passwordAutoDelay = 180 * time.Millisecond
)

func (a *App) hashPage() {
	c := mgo.Current()
	t := mgo.Untrack(c.Theme)
	lang := a.lang.Peek()
	tr := func(key string, args ...any) string { return i18n.T(lang, key, args...) }
	col := a.pageColumn(t)
	col.Children(func() {
		ant.Title(tr("hash.title"), ant.H3)
		ant.Paragraph(tr("hash.desc"))

		textArea(a.hashIn,
			ant.Placeholder(tr("hash.placeholder")),
			ant.TextAreaRows(6),
			ant.AriaLabel(tr("hash.aria")),
			ant.OnChange(a.scheduleHash))

		mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Wrap(true)).Children(func() {
			ant.Button(tr("hash.calc"), ant.Primary(), ant.OnClick(a.runHash))
			ant.Button(tr("hash.uuid"), ant.OnClick(a.runUUID))
			ant.Button(tr("common.fill_sample"), ant.ButtonText(), ant.OnClick(func() {
				a.hashIn.Set(tr("hash.sample"))
				a.runHash()
			}))
			ant.Button(tr("common.clear"), ant.ButtonText(), ant.OnClick(a.clearHash))
		})
		ant.Paragraph(tr("hash.live_hint", hashAutoMaxBytes/1024), ant.TextSecondary())
		mgo.Dynamic(func() {
			if a.hashAutoPaused.Get() {
				ant.Alert(tr("hash.live_paused_title"), ant.AlertType(ant.StatusWarning), ant.AlertDescription(tr("hash.live_paused_desc", hashAutoMaxBytes/1024)))
			}
		})

		// 哈希结果：每种算法一行（名称 + 摘要 + 单独复制）
		mgo.Dynamic(func() {
			a.hashRev.Get()
			a.hashOut.Get()
			if len(a.hashItems) == 0 || a.hashOut.Peek() == "" {
				return
			}
			ant.Card(tr("hash.hash_result"), func() {
				mgo.Column().Style(s.Width(s.Fill), s.Gap(t.Space(2))).Children(func() {
					for _, item := range a.hashItems {
						item := item
						// 算法名列固定宽度且不收缩（ant.Tag 在 flex 行里会被压缩
						// 成「SH…」省略，因此改用 TextStrong 纯文本列，GitHub 同款）。
						mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(4)), s.Align(s.Center)).Children(func() {
							mgo.Box().Style(s.Width(t.Space(14)), s.NoShrink(true), s.Align(s.Center)).Children(func() {
								ant.Paragraph(item.Name, ant.TextStrong())
							})
							mgo.Box().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
								ant.Paragraph(item.Value)
							})
							ant.Tooltip(tr("common.copy"), func() {
								ant.Button("", ant.ButtonIcon(ant.Copy), ant.OnClick(func() { a.copyText(item.Value) }))
							})
						})
					}
				})
				ant.Button(tr("hash.copy_all"), ant.ButtonText(), ant.OnClick(func() { a.copyText(a.hashOut.Peek()) }))
			})
		})
		a.resultCard(tr("hash.uuid_result"), a.uuidOut)
		// 密码生成器比 MD5 反查更常用：提到并排位置，避免首屏先被反查卡片占满。
		a.passwordCard(t, tr)

		// MD5 反查卡片
		ant.Card(tr("hash.crack_title"), func() {
			ant.Paragraph(tr("hash.crack_desc"), ant.TextSecondary())
			textArea(a.crackIn,
				ant.Placeholder(tr("hash.crack_ph")),
				ant.TextAreaRows(2),
				ant.AriaLabel(tr("hash.crack_aria")))
			mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(4)), s.Wrap(true), s.Align(s.Center)).Children(func() {
				ant.Checkbox(a.crackDict, tr("hash.crack_dict"))
				ant.Checkbox(a.crackDigits, tr("hash.crack_digits"))
				ant.Checkbox(a.crackLower, tr("hash.crack_lower"))
				ant.Checkbox(a.crackAlnum, tr("hash.crack_alnum"))
			})
			mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Wrap(true)).Children(func() {
				ant.Button(tr("hash.crack_local_run"), ant.Primary(), ant.OnClick(a.runCrack))
				if platform.IsDesktop() {
					ant.Button(tr("hash.crack_online_run"), ant.OnClick(a.runCrackOnline))
				}
				a.clearButton(a.crackIn, a.crackOut, a.crackErr)
			})
			if !platform.IsDesktop() {
				ant.Paragraph(tr("hash.crack_online_desktop_only"), ant.TextSecondary())
			}
			mgo.Dynamic(func() {
				if a.crackRunning.Get() {
					ant.Paragraph(tr("hash.crack_running"), ant.TextSecondary())
					return
				}
				if e := a.crackErr.Get(); e != "" {
					ant.Paragraph(e, ant.TextSecondary())
					return
				}
				if out := a.crackOut.Get(); out != "" {
					mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Align(s.Center), s.Wrap(true)).Children(func() {
						a.codeBlock(out)
						ant.Button(tr("common.copy"), ant.ButtonText(), ant.OnClick(func() { a.copyText(a.crackOut.Peek()) }))
					})
				}
			})
		})

	})
}

// passwordCard 渲染密码生成器：长度 / 字符集改动 180 ms 后自动重生成，并显示
// 4 段强度条与文字强度。首屏位置放在哈希结果与 MD5 反查之间。
func (a *App) passwordCard(t *mgo.Theme, tr func(string, ...any) string) {
	ant.Card(tr("hash.pw_card"), func() {
		// 长度输入框占满“生成”按钮之外的全部宽度；移动端上下堆叠。
		pwField := func() {
			mgo.Column().Style(a.fieldStyle(), s.MinWidth(t.Space(22)), s.Gap(t.Space(1))).Children(func() {
				ant.Paragraph(tr("hash.length"), ant.TextStrong())
				ant.NumberInput(a.pwLen, ant.NumberRange(4, 128), ant.NumberStep(1), ant.AriaLabel(tr("hash.len_aria")), ant.OnChange(a.schedulePassword)).Style(s.Width(s.Fill))
			})
		}
		if a.isMobile() {
			mgo.Column().Style(s.Width(s.Fill), s.Gap(t.Space(3))).Children(func() {
				pwField()
				mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Wrap(true), s.Align(s.Center)).Children(func() {
					ant.Button(tr("hash.gen_pw"), ant.Primary(), ant.OnClick(a.runPassword))
				})
			})
		} else {
			mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(3)), s.Align(s.End)).Children(func() {
				pwField()
				ant.Button(tr("hash.gen_pw"), ant.Primary(), ant.OnClick(a.runPassword))
			})
		}
		mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(4)), s.Wrap(true), s.Align(s.Center)).Children(func() {
			ant.Checkbox(a.pwUpper, tr("hash.opt_upper"), ant.OnChange(a.schedulePassword))
			ant.Checkbox(a.pwLower, tr("hash.opt_lower"), ant.OnChange(a.schedulePassword))
			ant.Checkbox(a.pwDigit, tr("hash.opt_digit"), ant.OnChange(a.schedulePassword))
			ant.Checkbox(a.pwSym, tr("hash.opt_sym"), ant.OnChange(a.schedulePassword))
			ant.Checkbox(a.pwNoAmb, tr("hash.opt_noamb"), ant.OnChange(a.schedulePassword))
		})

		mgo.Dynamic(func() {
			pw := a.pwOut.Get()
			scoreKey := a.pwScore.Get()
			if e := a.pwErr.Get(); e != "" {
				ant.Paragraph(e, ant.TextSecondary())
				return
			}
			if pw == "" || scoreKey == "" {
				return
			}
			score := tr(scoreKey)
			level, _ := hashx.Strength(pw)
			actions := func() {
				mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Align(s.Center), s.Wrap(true)).Children(func() {
					a.passwordStrengthMeter(t, level)
					ant.Tag(tr("hash.strength", score))
					ant.Button(tr("common.copy"), ant.ButtonText(), ant.OnClick(func() { a.copyText(a.pwOut.Peek()) }))
				})
			}
			if a.isMobile() {
				mgo.Column().Style(s.Width(s.Fill), s.Gap(t.Space(2))).Children(func() {
					a.codeBlock(pw)
					actions()
				})
				return
			}
			mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Align(s.Center), s.Wrap(true)).Children(func() {
				a.codeBlock(pw)
				actions()
			})
		})
	})
}

// scheduleHash 在输入变化后自动计算摘要（220 ms 防抖）。超过 256 KiB 时
// 清空过期结果并暂停自动执行，显式按钮仍可处理。
func (a *App) scheduleHash() {
	a.hashAutoGen++
	seq := a.hashAutoGen
	if len(a.hashIn.Peek()) > hashAutoMaxBytes {
		a.hashOut.Set("")
		a.hashItems = nil
		a.hashRev.Set(a.hashRev.Peek() + 1)
		a.hashAutoPaused.Set(true)
		return
	}
	a.hashAutoPaused.Set(false)
	time.AfterFunc(hashAutoDelay, func() {
		a.postUI(func() {
			if seq != a.hashAutoGen {
				return
			}
			oldSuppress := a.suppressHis
			a.suppressHis = true
			a.runHashNow()
			a.suppressHis = oldSuppress
		})
	})
}

func (a *App) clearHash() {
	a.hashAutoGen++
	a.hashIn.Set("")
	a.hashOut.Set("")
	a.hashItems = nil
	a.hashRev.Set(a.hashRev.Peek() + 1)
	a.hashAutoPaused.Set(false)
}

// runHash 是显式立即计算入口：取消尚未触发的自动任务并清除暂停提示。
func (a *App) runHash() {
	a.hashAutoGen++
	a.runHashNow()
}

func (a *App) runHashNow() {
	a.hashAutoPaused.Set(false)
	text := a.hashIn.Peek()
	if text == "" {
		a.hashOut.Set("")
		a.hashItems = nil
		a.hashRev.Set(a.hashRev.Peek() + 1)
		return
	}
	a.hashItems = hashx.Hashes(text)
	var b strings.Builder
	for _, it := range a.hashItems {
		fmt.Fprintf(&b, "%-8s %s\n", it.Name, it.Value)
	}
	a.hashOut.Set(strings.TrimRight(b.String(), "\n"))
	a.hashRev.Set(a.hashRev.Peek() + 1)
	a.pushHistory("hash", text)
}

func (a *App) runUUID() {
	u, err := hashx.UUIDv4()
	if err != nil {
		a.uuidOut.Set(a.t("hash.gen_failed", a.errText(err)))
		return
	}
	a.uuidOut.Set(u)
}

// schedulePassword 在长度 / 字符集选项变化后自动重新生成密码，避免用户调整
// 选项后还要记得点一次按钮；手动按钮仍可立即换一批。
func (a *App) schedulePassword() {
	a.pwAutoGen++
	seq := a.pwAutoGen
	time.AfterFunc(passwordAutoDelay, func() {
		a.postUI(func() {
			if seq != a.pwAutoGen {
				return
			}
			a.runPasswordNow()
		})
	})
}

func (a *App) runPassword() {
	a.pwAutoGen++
	a.runPasswordNow()
}

func (a *App) runPasswordNow() {
	pw, err := hashx.Password(hashx.PasswordOptions{
		Length:           int(a.pwLen.Peek()),
		Upper:            a.pwUpper.Peek(),
		Lower:            a.pwLower.Peek(),
		Digits:           a.pwDigit.Peek(),
		Symbols:          a.pwSym.Peek(),
		ExcludeAmbiguous: a.pwNoAmb.Peek(),
	})
	if err != nil {
		a.pwErrRaw = err
		a.pwOut.Set("")
		a.pwScore.Set("")
		a.pwErr.Set(a.errText(err))
		return
	}
	a.pwErrRaw = nil
	a.pwErr.Set("")
	a.pwOut.Set(pw)
	_, scoreKey := hashx.Strength(pw)
	a.pwScore.Set(scoreKey)
}

// ensurePassword 首次打开哈希页时生成一个默认密码；已有密码或错误时不打扰。
func (a *App) ensurePassword() {
	if a.pwOut.Peek() == "" && a.pwErr.Peek() == "" {
		a.runPasswordNow()
	}
}

// passwordStrengthMeter 用 4 段主题色条配合文字强度标签显示评分。仅用给定
// 0–4 级分数着色：弱→Danger，一般→Warning，强 / 很强→Success。
func (a *App) passwordStrengthMeter(t *mgo.Theme, level int) {
	if level < 0 {
		level = 0
	}
	if level > 4 {
		level = 4
	}
	mgo.Row().Style(s.Width(t.Space(24)), s.Gap(t.Space(0.75)), s.Align(s.Center)).Children(func() {
		for i := 0; i < 4; i++ {
			bg := t.SurfacePressed
			if i < level {
				switch level {
				case 1:
					bg = t.Danger
				case 2:
					bg = t.Warning
				default:
					bg = t.Success
				}
			}
			mgo.Box().Style(s.Grow(1), s.MinHeight(t.Space(1.25)), s.Background(bg), s.Radius(t.Space(0.6)))
		}
	})
}

// refreshPasswordTexts 在切换语言后只重译密码强度与错误文案，绝不重新随机生成密码，
// 避免用户已生成 / 复制的密码被悄悄替换。强度只改 scoreKey，密码本身保持不变。
func (a *App) refreshPasswordTexts() {
	a.pwAutoGen++ // 取消语言切换前尚未触发的自动重生成，密码绝不因切换语言而改变
	if pw := a.pwOut.Peek(); pw != "" {
		if _, scoreKey := hashx.Strength(pw); scoreKey != "" {
			a.pwScore.Set(scoreKey)
		}
	}
	if a.pwErrRaw != nil {
		a.pwErr.Set(a.errText(a.pwErrRaw))
	}
	if a.crackErrRaw != nil {
		a.crackErr.Set(a.errText(a.crackErrRaw))
	}
}

// selectedCrackModes 读取勾选的反查模式集合。
func (a *App) selectedCrackModes() []hashx.CrackMode {
	var modes []hashx.CrackMode
	if a.crackDict.Peek() {
		modes = append(modes, hashx.ModeDict)
	}
	if a.crackDigits.Peek() {
		modes = append(modes, hashx.ModeDigits)
	}
	if a.crackLower.Peek() {
		modes = append(modes, hashx.ModeLower)
	}
	if a.crackAlnum.Peek() {
		modes = append(modes, hashx.ModeAlnum)
	}
	if len(modes) == 0 {
		modes = []hashx.CrackMode{hashx.ModeDict}
	}
	return modes
}

// runCrack 本地反查：依次跑勾选的模式（命中即停），后台执行避免冻结界面。
// 预算为全部模式共享一份：多选时总尝试次数仍受 MaxCrackCandidates 约束。
func (a *App) runCrack() {
	if a.crackRunning.Peek() {
		return
	}
	lang := a.lang.Peek()
	raw := a.crackIn.Peek()
	if strings.TrimSpace(raw) == "" {
		a.crackErr.Set(i18n.T(lang, "err.hashx.crack_empty"))
		a.crackOut.Set("")
		return
	}
	a.crackErr.Set("")
	a.crackOut.Set("")
	a.crackRunning.Set(true)
	modes := a.selectedCrackModes()
	// 信号只能在主线程写：后台算完经 postUI（Window.Update）回主线程更新。
	go func() {
		plain, status := hashx.CrackMD5Multi(raw, modes)
		a.postUI(func() {
			a.crackRunning.Set(false)
			switch status {
			case hashx.CrackFound:
				a.crackOut.Set(i18n.T(lang, "hash.crack_found", plain))
			case hashx.CrackBudget:
				a.crackErrRaw = i18n.E("hash.crack_budget")
				a.crackErr.Set(i18n.T(lang, "hash.crack_budget"))
			default:
				a.crackErrRaw = nil
				a.crackErr.Set(i18n.T(lang, "hash.crack_not_found"))
			}
		})
	}()
}

// runCrackOnline 在线反查（桌面端专属）：命中结果已在 platform 层本地复核。
// md5decrypt key 来自设置页（本地偏好存储）。
func (a *App) runCrackOnline() {
	if a.crackRunning.Peek() {
		return
	}
	lang := a.lang.Peek()
	raw := a.crackIn.Peek()
	if strings.TrimSpace(raw) == "" {
		a.crackErr.Set(i18n.T(lang, "err.hashx.crack_empty"))
		a.crackOut.Set("")
		return
	}
	a.crackErr.Set("")
	a.crackOut.Set("")
	a.crackRunning.Set(true)
	key := a.md5decryptKey.Peek()
	go func() {
		res, err := platform.LookupMD5(raw, key)
		a.postUI(func() {
			a.crackRunning.Set(false)
			if err != nil {
				a.crackErrRaw = err
				a.crackErr.Set(a.errText(err))
				return
			}
			var lines []string
			for _, r := range res {
				lines = append(lines, fmt.Sprintf("%s\n%s", r.Plaintext, r.Provider))
			}
			a.crackErrRaw = nil
			a.crackOut.Set(strings.Join(lines, "\n"))
		})
	}()
}
