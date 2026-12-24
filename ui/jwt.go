package ui

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	mgo "github.com/egoist/mygo/ui"
	"github.com/lishuangquan1987/mygo-antdesign/v2/ant"

	"github.com/lishuangquan1987/tol/internal/i18n"
	"github.com/lishuangquan1987/tol/internal/tools/jwtx"
	"github.com/lishuangquan1987/tol/internal/tools/timex"
)

const (
	jwtAutoDelay    = 180 * time.Millisecond
	jwtAutoMaxBytes = 256 << 10
)

func jwtAlgAt(sig *mgo.Signal[int]) string {
	idx := sig.Peek()
	if idx < 0 || idx >= len(jwtx.Algs) {
		return jwtx.Algs[0]
	}
	return jwtx.Algs[idx]
}

func (a *App) jwtAlgName() string { return jwtAlgAt(a.jwtAlg) }

func (a *App) jwtPage() {
	t := mgoUntrackTheme()
	lang := a.lang.Peek()
	tr := func(key string, args ...any) string { return i18n.T(lang, key, args...) }
	col := a.fillPageColumn(t)
	col.Children(func() {
		a.fillHeader(t, tr("jwt.title"), tr("jwt.desc"))

		// 统一骨架：算法 / 解码 / 验签 / 示例 / 清空 / 提示都在上方整行工具区；下方左栏是
		// 令牌（大）+ 密钥，右栏是「解码 / 验签结果」与「签发」两个 tab，顶底对齐。
		tabLabels := []string{tr("jwt.result_title"), tr("jwt.sign_title")}
		// 右栏内容在工具区闭包里先定义（此时 t / tr / lang 都已就绪），随后由 workbench 的右栏
		// 闭包渲染——工具区先于左右内容区构建，因此引用时已赋值。
		var resultsAndStatus, signBody func()
		a.workbench(t, func() {
			a.fillToolbar(func() {
				hintParagraph(tr("jwt.verify_alg"), ant.TextSecondary())
				mgo.Dynamic(func() {
					items := make([]ant.SelectItem[int], 0, len(jwtx.Algs))
					for i, alg := range jwtx.Algs {
						items = append(items, ant.SelectItem[int]{Label: alg, Value: i})
					}
					ant.SelectOf[int](a.jwtVerifyAlg, items, ant.Size(ant.Small), ant.AriaLabel(tr("jwt.verify_alg_aria")), ant.OnChange(a.scheduleJWT))
				})
			}, func() {
				// 解码 / 验签与示例 / 清空同属右侧动作组：手机端右侧独占一行时不会
				// 再与左侧「验签算法」标签挤在同一个 Wrap 行造成英文 Load sample 裁切。
				mgo.Dynamic(func() {
					signTab := a.tabState("jwt").Get() == 1
					if a.jwtMode.Get() == "verify" {
						ant.Button(tr("jwt.decode"), ant.Size(ant.Small), ant.OnClick(func() { a.runJWT("decode") }))
						opts := []ant.ControlOption{ant.Size(ant.Small), ant.OnClick(func() { a.runJWT("verify") })}
						if !signTab {
							opts = append(opts, ant.Primary())
						}
						ant.Button(tr("jwt.verify"), opts...)
					} else {
						opts := []ant.ControlOption{ant.Size(ant.Small), ant.OnClick(func() { a.runJWT("decode") })}
						if !signTab {
							opts = append(opts, ant.Primary())
						}
						ant.Button(tr("jwt.decode"), opts...)
						ant.Button(tr("jwt.verify"), ant.Size(ant.Small), ant.OnClick(func() { a.runJWT("verify") }))
					}
				})
				a.smallText(tr("common.fill_sample"), func() {
					a.jwtIn.Set(tr("jwt.sample"))
					a.runJWT("decode")
				})
				a.smallText(tr("common.clear"), a.clearJWT)
			})
			mgo.Dynamic(func() {
				if a.jwtAutoPaused.Get() {
					liveAlert(tr("jwt.live_paused_title"), ant.AlertType(ant.StatusWarning), ant.AlertDescription(tr("jwt.live_paused_desc", jwtAutoMaxBytes/1024)))
				}
			})
			a.errorAlert(a.jwtErr)

			resultsAndStatus = func() {
				// 签名状态先于时间声明：未验签或验签失败时，不能让「有效（未过期）」成为
				// 右栏第一句结论。过期 / 未过期只陈述 exp 事实，不再暗示令牌可信。
				mgo.Dynamic(func() {
					state := a.jwtSigState.Get()
					alg := ""
					if tok := a.jwtDecoded.Get(); tok != nil {
						alg = tok.Algorithm
					}
					switch state {
					case "valid":
						liveAlert(tr("jwt.sig_valid", alg), ant.AlertType(ant.StatusSuccess))
					case "invalid":
						liveAlert(tr("jwt.sig_invalid", alg), ant.AlertType(ant.StatusError))
					case "unverified":
						hintParagraph(tr("jwt.sig_unverified"), ant.TextSecondary())
					}
				})
				mgo.Dynamic(func() {
					switch a.jwtStatus.Get() {
					case "expired":
						liveAlert(tr("jwt.status_expired"), ant.AlertType(ant.StatusError))
					case "valid":
						ant.Paragraph(tr("jwt.status_valid"), ant.TextStrong())
					case "unknown":
						hintParagraph(tr("jwt.status_unknown"), ant.TextSecondary())
					}
				})
				a.jwtResultCard(t, tr, lang)
			}

			signBody = func() {
				// tab 已经写着「签发 JWT」，正文不再重复同名节标题。
				a.section("", func() {
					ant.Paragraph(tr("jwt.sign_desc"))
					textArea(a.jwtClaims, 4, tr("jwt.claims_placeholder"), tr("jwt.claims_aria"), nil)
					mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Wrap(true), s.Align(s.Center)).Children(func() {
						mgo.Dynamic(func() {
							items := make([]ant.SelectItem[int], 0, len(jwtx.Algs))
							for i, alg := range jwtx.Algs {
								items = append(items, ant.SelectItem[int]{Label: alg, Value: i})
							}
							ant.SelectOf[int](a.jwtAlg, items, ant.AriaLabel(tr("jwt.alg_aria")))
						})
						ant.Button(tr("jwt.sign"), ant.Primary(), ant.OnClick(a.runJWTSign))
						ant.Button(tr("jwt.keygen"), ant.OnClick(a.runJWTKeygen))
						ant.Button(tr("jwt.fill_payload_sample"), ant.ButtonText(), ant.OnClick(func() { a.jwtClaims.Set(tr("jwt.claims_sample")) }))
					})
					textArea(a.jwtPriv, 6, tr("jwt.priv_placeholder"), tr("jwt.priv_aria"), nil)
					a.errorAlert(a.jwtSignErr)
					a.resultCard(tr("jwt.sign_result_title"), a.jwtSignOut)
					ant.Paragraph(tr("jwt.keygen_note"))
					a.resultCard(tr("jwt.keygen_result_title"), a.jwtKeyOut)
				})

				// 表单化编辑 Payload
				a.section(tr("jwt.form_title"), func() {
					hintParagraph(tr("jwt.form_desc"), ant.TextSecondary())
					row := func(fn func()) {
						mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(3)), s.Wrap(true)).Children(fn)
					}
					field := func(label string, sig *mgo.Signal[string]) {
						fieldLabel := label
						mgo.Column().Style(s.Width(s.Fill), s.Grow(1), s.Gap(t.Space(1))).Children(func() {
							ant.Paragraph(fieldLabel, ant.TextStrong())
							mutedTextInput(sig, "", fieldLabel, false, nil)
						})
					}
					row(func() {
						field(tr("jwt.f_sub"), a.jwtSub)
						field(tr("jwt.f_iss"), a.jwtIss)
						field(tr("jwt.f_aud"), a.jwtAud)
					})
					row(func() {
						field(tr("jwt.f_jti"), a.jwtJti)
						field(tr("jwt.f_ttl"), a.jwtTTL)
					})
					mgo.Column().Style(s.Width(s.Fill), s.Gap(t.Space(1))).Children(func() {
						ant.Paragraph(tr("jwt.f_extra"), ant.TextStrong())
						textArea(a.jwtExtra, 2, `{"role":"admin","scope":["read","write"]}`, tr("jwt.f_extra"), nil)
					})
					ant.Button(tr("jwt.form_apply"), ant.OnClick(a.runJWTForm))
				})
			}
		}, func() {
			a.paneTitle(tr("workbench.input"))
		}, func() {
			a.resultTabBar("jwt", tabLabels)
		}, func() {
			a.editorInput(a.jwtIn, tr("jwt.placeholder"), tr("jwt.aria"), a.scheduleJWT).Style(s.Grow(3))

			// 密钥框固定约 3 行高：它是附属输入，把高度让给令牌编辑器。
			a.editorInput(a.jwtSecret, tr("jwt.secret_placeholder"), tr("jwt.secret_aria"), a.scheduleJWT).Style(s.Grow(0), s.Height(t.Space(19)))
		}, func() {
			a.resultTabBody("jwt", tabLabels,
				func() {
					mgo.Dynamic(func() {
						if strings.TrimSpace(a.jwtIn.Get()) == "" {
							a.emptyHint(tr("jwt.empty_hint"))
							return
						}
						if a.jwtAutoPaused.Get() {
							// 暂停时不要叠一个只有边框的空结果面板。
							a.resultPanel(func() {
								hintParagraph(tr("workbench.paused_hint"), ant.TextSecondary())
							})
							return
						}
						a.resultPanel(func() {
							mgo.ScrollView().Style(s.Width(s.Fill), s.Grow(1), s.Shrink(1), s.MinHeight(0)).Children(resultsAndStatus)
						})
					})
				},
				func() {
					a.resultPanel(func() {
						mgo.ScrollView().Style(s.Width(s.Fill), s.Grow(1), s.Shrink(1), s.MinHeight(0)).Children(signBody)
					})
				},
			)
		})
	})
}

// jwtResultCard 把解码结果拆成独立的 Header / Payload JSON 块，各自复制；同时
// 保留时间声明与「复制全部文本」。签名 / 有效期状态在卡片上方单独展示；验签
// 出错时仍展示已解码内容。
func (a *App) jwtResultCard(t *mgo.Theme, tr func(string, ...any) string, lang i18n.Lang) {
	mgo.Dynamic(func() {
		tok := a.jwtDecoded.Get()
		outAll := a.jwtOut.Get()
		if tok == nil {
			return
		}
		// tab「解析结果」已经承担标题，卡片里不再重复同名 section。
		a.section("", func() {
			section := func(labelKey, body, copyKey string) {
				mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Wrap(true), s.Align(s.Center)).Children(func() {
					ant.Paragraph(tr(labelKey), ant.TextStrong())
					mgo.Box().Style(s.Grow(1))
					ant.Button(tr(copyKey), ant.ButtonText(), ant.OnClick(func() { a.copyText(body) }))
				})
				a.codeBlock(a.clip(body))
			}
			section("jwt.header", tok.HeaderJSON, "jwt.copy_header")
			section("jwt.payload", tok.PayloadJSON, "jwt.copy_payload")

			if tok.Exp != nil || tok.Iat != nil || tok.Nbf != nil {
				mgo.Column().Style(s.Width(s.Fill), s.Gap(t.Space(1))).Children(func() {
					appendTime := func(name string, ts *int64) {
						if ts == nil {
							return
						}
						when := time.Unix(*ts, 0)
						note := " (" + timex.TimeAgo(when, lang) + ")"
						ant.Paragraph(tr("jwt.time_line", name, when.UTC().Format("2006-01-02 15:04:05 MST"), note))
					}
					appendTime("exp", tok.Exp)
					appendTime("iat", tok.Iat)
					appendTime("nbf", tok.Nbf)
				})
			}

			if outAll != "" {
				mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Align(s.Center)).Children(func() {
					mgo.Box().Style(s.Grow(1))
					ant.Button(tr("jwt.copy_all"), ant.ButtonText(), ant.OnClick(func() { a.copyText(outAll) }))
				})
			}
		})
	})
}

// scheduleJWT 在令牌 / 密钥 / 期望算法变化后自动重跑（180 ms 防抖，不写历史）：
// 默认只解码；上次是验签且密钥非空时自动继续验签；密钥清空则回退到仅解码。
func (a *App) scheduleJWT() {
	a.jwtAutoGen++
	seq := a.jwtAutoGen
	if len(a.jwtIn.Peek()) > jwtAutoMaxBytes {
		a.jwtOut.Set("")
		a.jwtErr.Set("")
		a.jwtStatus.Set("")
		a.jwtSigState.Set("")
		a.jwtDecoded.Set(nil)
		a.jwtAutoPaused.Set(true)
		return
	}
	a.jwtAutoPaused.Set(false)
	a.deferAuto(jwtAutoDelay, seq, &a.jwtAutoGen, func() {
		if strings.TrimSpace(a.jwtIn.Peek()) == "" {
			a.jwtOut.Set("")
			a.jwtErr.Set("")
			a.jwtStatus.Set("")
			a.jwtSigState.Set("")
			a.jwtDecoded.Set(nil)
			return
		}
		mode := "decode"
		if a.lastJWT == "verify" && strings.TrimSpace(a.jwtSecret.Peek()) != "" {
			mode = "verify"
		}
		oldSuppress := a.suppressHis
		a.suppressHis = true
		a.runJWTNow(mode)
		a.suppressHis = oldSuppress
	})
}

// runJWT 是显式入口：取消待执行自动任务并立即解码或验签。
func (a *App) runJWT(mode string) {
	a.jwtAutoGen++
	a.runJWTNow(mode)
}

func (a *App) runJWTNow(mode string) {
	a.jwtAutoPaused.Set(false)
	a.lastJWT = mode
	a.jwtMode.Set(mode)
	a.jwtErr.Set("")
	a.jwtStatus.Set("")
	a.jwtSigState.Set("")
	token := strings.TrimSpace(a.jwtIn.Peek())
	if token == "" {
		a.jwtOut.Set("")
		a.jwtDecoded.Set(nil)
		return
	}
	tok, err := jwtx.Decode(token)
	if err != nil {
		a.jwtErr.Set(a.errText(err))
		a.jwtOut.Set("")
		a.jwtDecoded.Set(nil)
		return
	}
	a.jwtDecoded.Set(&tok)
	tr := a.t
	lang := a.lang.Peek()
	var b strings.Builder
	fmt.Fprintf(&b, "== %s ==\n%s\n\n", tr("jwt.header"), tok.HeaderJSON)
	fmt.Fprintf(&b, "== %s ==\n%s\n", tr("jwt.payload"), tok.PayloadJSON)
	if tok.Algorithm != "" {
		b.WriteString("\nalg: " + tok.Algorithm + "\n")
	}
	appendTime := func(name string, ts *int64) {
		if ts == nil {
			return
		}
		when := time.Unix(*ts, 0)
		note := " (" + timex.TimeAgo(when, lang) + ")"
		fmt.Fprintf(&b, "%s\n", tr("jwt.time_line", name, when.UTC().Format("2006-01-02 15:04:05 MST"), note))
	}
	appendTime("exp", tok.Exp)
	appendTime("iat", tok.Iat)
	appendTime("nbf", tok.Nbf)

	switch tok.Status(time.Now()) {
	case jwtx.ExpiryExpired:
		a.jwtStatus.Set("expired")
		b.WriteString("\n" + tr("jwt.expired_banner", timex.TimeAgo(time.Unix(*tok.Exp, 0), lang)) + "\n")
	case jwtx.ExpiryValid:
		a.jwtStatus.Set("valid")
		b.WriteString("\n" + tr("jwt.valid_banner", timex.TimeAgo(time.Unix(*tok.Exp, 0), lang)) + "\n")
	default:
		a.jwtStatus.Set("unknown")
	}

	if mode == "verify" {
		ok, err := jwtx.Verify(token, a.jwtSecret.Peek(), jwtAlgAt(a.jwtVerifyAlg))
		if err != nil {
			a.jwtErr.Set(a.errText(err))
			a.jwtOut.Set("")
			return
		}
		if ok {
			a.jwtSigState.Set("valid")
			b.WriteString("\n" + tr("jwt.sig_valid", tok.Algorithm) + "\n")
		} else {
			a.jwtSigState.Set("invalid")
			b.WriteString("\n" + tr("jwt.sig_invalid", tok.Algorithm) + "\n")
		}
	} else {
		a.jwtSigState.Set("unverified")
		b.WriteString("\n" + tr("jwt.sig_unverified") + "\n")
	}
	a.jwtOut.Set(strings.TrimRight(b.String(), "\n"))
	a.pushHistory("jwt", token)
}

// clearJWT 取消待执行自动任务并清空令牌结果 / 当前模式；验签密钥保持不丢，
// 清理后可立刻用新令牌重试。
func (a *App) clearJWT() {
	a.jwtAutoGen++
	a.jwtIn.Set("")
	a.jwtOut.Set("")
	a.jwtErr.Set("")
	a.jwtStatus.Set("")
	a.jwtSigState.Set("")
	a.jwtDecoded.Set(nil)
	a.jwtAutoPaused.Set(false)
	a.lastJWT = ""
	a.jwtMode.Set("")
}

// openWithJWT 接收首页 / 外部令牌：重置旧结果与模式，立即按仅解码出结构化结果。
func (a *App) openWithJWT(text string) {
	a.jwtAutoGen++
	a.jwtIn.Set(text)
	a.jwtOut.Set("")
	a.jwtErr.Set("")
	a.jwtStatus.Set("")
	a.jwtSigState.Set("")
	a.jwtDecoded.Set(nil)
	a.jwtAutoPaused.Set(false)
	a.lastJWT = "decode"
	a.jwtMode.Set("decode")
	if strings.TrimSpace(text) != "" {
		a.runJWT("decode")
	}
}

func (a *App) runJWTForm() {
	ttlText := strings.TrimSpace(a.jwtTTL.Peek())
	var ttl int64
	if ttlText != "" {
		parsed, err := strconv.ParseInt(ttlText, 10, 64)
		if err != nil || parsed < 0 {
			// 非空却非法 / 为负的 TTL 不能静默当作 0（永不过期）；保留上一次
			// claims，显示可随语言重译的本地化错误。
			terr := i18n.E("err.jwt.ttl_invalid", ttlText)
			a.jwtSignErrRaw = terr
			a.jwtSignErr.Set(a.errText(terr))
			return
		}
		ttl = parsed
	}
	raw, err := jwtx.BuildClaims(jwtx.ClaimForm{
		Sub:        a.jwtSub.Peek(),
		Iss:        a.jwtIss.Peek(),
		Aud:        a.jwtAud.Peek(),
		Jti:        a.jwtJti.Peek(),
		Extra:      a.jwtExtra.Peek(),
		TTLSeconds: ttl,
	}, time.Now())
	if err != nil {
		a.jwtSignErr.Set(a.errText(err))
		a.jwtSignErrRaw = err
		return
	}
	a.jwtSignErr.Set("")
	a.jwtSignErrRaw = nil
	a.jwtClaims.Set(raw)
}

func (a *App) runJWTSign() {
	claims := a.jwtClaims.Peek()
	alg := a.jwtAlgName()
	a.jwtSignErr.Set("")
	a.jwtSignErrRaw = nil
	tok, err := jwtx.Sign(claims, alg, a.jwtPriv.Peek())
	if err != nil {
		a.jwtSignErrRaw = err
		a.jwtSignErr.Set(a.errText(err))
		a.jwtSignOut.Set("")
		return
	}
	a.jwtSignOut.Set(tok)
	a.pushHistory("jwt", tok)
}

func (a *App) runJWTKeygen() {
	kp, err := jwtx.GenerateKey(a.jwtAlgName())
	a.jwtSignErr.Set("")
	a.jwtSignErrRaw = nil
	if err != nil {
		a.jwtSignErrRaw = err
		a.jwtSignErr.Set(a.errText(err))
		a.jwtKeyOut.Set("")
		return
	}
	a.jwtPriv.Set(kp.Private)
	a.jwtSecret.Set(kp.Public)
	// 生成密钥对后把验签算法切到同一算法，免得默认 HS256 验 RS/ES/PS 令牌报错。
	a.jwtVerifyAlg.Set(a.jwtAlg.Peek())
	if kp.Private == kp.Public {
		a.jwtKeyOut.Set(kp.Private)
	} else {
		a.jwtKeyOut.Set(kp.Private + "\n" + kp.Public)
	}
}
