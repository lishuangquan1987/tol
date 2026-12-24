package ui

import (
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	mgo "github.com/egoist/mygo/ui"
	"github.com/lishuangquan1987/mygo-antdesign/v2/ant"

	"github.com/lishuangquan1987/tol/internal/i18n"
	"github.com/lishuangquan1987/tol/internal/tools/cryptox"
)

const (
	cryptoHmacDelay    = 160 * time.Millisecond
	cryptoAesDelay     = 200 * time.Millisecond
	cryptoAutoMaxBytes = 256 << 10
)

func (a *App) cryptoPage() {
	c := mgo.Current()
	t := mgo.Untrack(c.Theme)
	lang := a.lang.Peek()
	tr := func(key string, args ...any) string { return i18n.T(lang, key, args...) }
	col := a.pageColumn(t)
	col.Children(func() {
		ant.Title(tr("crypto.title"), ant.H3)
		ant.Paragraph(tr("crypto.desc"))

		// HMAC 签名：算法 / 密钥 / 消息变化后 160 ms 防抖自动重算（不写历史）。
		a.section(tr("crypto.hmac_title"), func() {
			mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(3)), s.Wrap(true), s.Align(s.End)).Children(func() {
				selectStyle := s.Width(t.Space(36))
				if a.isMobile() {
					selectStyle = s.Width(s.Fill)
				}
				mgo.Column().Style(selectStyle, s.Gap(t.Space(1))).Children(func() {
					ant.Paragraph(tr("crypto.hmac_algo"), ant.TextStrong())
					items := []ant.SelectItem[int]{
						{Label: tr("crypto.algo_sha256"), Value: 0},
						{Label: tr("crypto.algo_sha512"), Value: 1},
						{Label: tr("crypto.algo_sha1"), Value: 2},
						{Label: tr("crypto.algo_md5"), Value: 3},
					}
					ant.SelectOf[int](a.cryptoHmacAlgo, items,
						ant.AriaLabel(tr("crypto.hmac_algo")),
						ant.OnChange(a.scheduleHMAC)).Style(s.Width(s.Fill))
				})
				mgo.Column().Style(a.fieldStyle(), s.MinWidth(t.Space(20)), s.Gap(t.Space(1))).Children(func() {
					ant.Paragraph(tr("crypto.hmac_key"), ant.TextStrong())
					ant.TextInput(a.cryptoHmacKey, ant.Placeholder(tr("crypto.hmac_key_ph")), ant.AriaLabel(tr("crypto.hmac_key_aria")), ant.OnChange(a.scheduleHMAC))
				})
			})

			mgo.Column().Style(s.Width(s.Fill), s.Gap(t.Space(1))).Children(func() {
				ant.Paragraph(tr("crypto.hmac_msg"), ant.TextStrong())
				textArea(a.cryptoHmacMsg, 4, tr("crypto.hmac_msg_ph"), tr("crypto.hmac_msg_aria"), a.scheduleHMAC)
			})

			mgo.Dynamic(func() {
				if a.cryptoHmacPaused.Get() {
					liveAlert(tr("crypto.hmac_paused_title"), ant.AlertType(ant.StatusWarning), ant.AlertDescription(tr("crypto.hmac_paused_desc", cryptoAutoMaxBytes/1024)))
				}
			})
			mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Wrap(true), s.Align(s.Center)).Children(func() {
				a.smallText(tr("crypto.hmac_run"), a.runHMAC)
				a.smallText(tr("crypto.hmac_sample"), a.fillHMACSample)
				a.smallText(tr("crypto.hmac_clear"), a.clearHMAC)
			})
			a.errorAlert(a.cryptoHmacErr)
			mgo.Dynamic(func() {
				if a.cryptoHmacHex.Get() == "" && a.cryptoHmacB64.Get() == "" &&
					a.cryptoHmacErr.Get() == "" && !a.cryptoHmacPaused.Get() {
					hintParagraph(tr("crypto.hmac_empty"), ant.TextSecondary())
				}
			})
			a.hmacResultCard(t, tr)
		})

		// AES-256-GCM：口令经 SHA-256 派生 256 位密钥，随机 nonce。首次需显式选
		// 加密或解密方向；之后输入 / 口令变化自动沿用上次方向重算。
		a.section(tr("crypto.aes_title"), func() {
			a.inlineFieldRow(t, func() {
				mgo.Column().Style(s.Width(s.Fill), s.Gap(t.Space(1))).Children(func() {
					ant.Paragraph(tr("crypto.aes_pass"), ant.TextStrong())
					ant.TextInput(a.cryptoPass, ant.Placeholder(tr("crypto.aes_pass_ph")), ant.AriaLabel(tr("crypto.aes_pass_aria")), ant.OnChange(a.scheduleAES))
				})
			}, func() {
				ant.Button(tr("crypto.gen_key"), ant.ButtonText(), ant.OnClick(func() {
					if key, err := cryptox.NewRandomKey(); err == nil {
						a.cryptoPass.Set(key)
						a.scheduleAES()
					}
				}))
			})

			mgo.Column().Style(s.Width(s.Fill), s.Gap(t.Space(1))).Children(func() {
				ant.Paragraph(tr("crypto.aes_input"), ant.TextStrong())
				textArea(a.cryptoAesIn, 5, tr("crypto.aes_input_ph"), tr("crypto.aes_input_aria"), a.scheduleAES)
			})
			hintParagraph(tr("crypto.aes_hint"), ant.TextSecondary())
			mgo.Dynamic(func() {
				if a.cryptoAesPaused.Get() {
					liveAlert(tr("crypto.aes_paused_title"), ant.AlertType(ant.StatusWarning), ant.AlertDescription(tr("crypto.aes_paused_desc", cryptoAutoMaxBytes/1024)))
				}
			})
			a.errorAlert(a.cryptoAesErr)
			mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Wrap(true), s.Align(s.Center)).Children(func() {
				mgo.Dynamic(func() {
					if a.cryptoAesMode.Get() == "decrypt" {
						ant.Button(tr("crypto.encrypt"), ant.OnClick(func() { a.runAES("encrypt") }))
						ant.Button(tr("crypto.decrypt"), ant.Primary(), ant.OnClick(func() { a.runAES("decrypt") }))
					} else {
						ant.Button(tr("crypto.encrypt"), ant.Primary(), ant.OnClick(func() { a.runAES("encrypt") }))
						ant.Button(tr("crypto.decrypt"), ant.OnClick(func() { a.runAES("decrypt") }))
					}
				})
				a.smallText(tr("crypto.aes_sample"), a.fillAESSample)
				a.smallText(tr("crypto.aes_clear"), a.clearAES)
			})
			mgo.Dynamic(func() {
				if a.cryptoAesOut.Get() == "" && a.cryptoAesErr.Get() == "" && !a.cryptoAesPaused.Get() {
					hintParagraph(tr("crypto.aes_empty"), ant.TextSecondary())
				}
			})
			a.aesResultCard(t, tr)
		})
	})
}

// fillHMACSample / fillAESSample 填入一组能立刻出结果的示例（首次进入不再是空表单）。
// 示例数据不是自然语言文案：密钥 / 明文 / 口令都是任意字节。
const (
	cryptoSampleHMACKey  = "tol-secret-key"
	cryptoSampleHMACMsg  = "hello tol"
	cryptoSampleAESPass  = "correct-horse-battery"
	cryptoSampleAESPlain = "hello tol"
)

func (a *App) fillHMACSample() {
	a.cryptoHmacKey.Set(cryptoSampleHMACKey)
	a.cryptoHmacMsg.Set(cryptoSampleHMACMsg)
	a.runHMAC()
}

func (a *App) fillAESSample() {
	a.cryptoPass.Set(cryptoSampleAESPass)
	a.cryptoAesIn.Set(cryptoSampleAESPlain)
	a.runAES("encrypt")
}

// hmacResultCard 把 HEX 与 Base64 分成两个可独立复制的代码块；cryptoHmacOut
// 保留拼接文本，供「复制全部文本」与旧行为兼容。
func (a *App) hmacResultCard(t *mgo.Theme, tr func(string, ...any) string) {
	mgo.Dynamic(func() {
		hexDigest := a.cryptoHmacHex.Get()
		b64Digest := a.cryptoHmacB64.Get()
		if hexDigest == "" && b64Digest == "" {
			return
		}
		a.section(tr("crypto.hmac_result"), func() {
			section := func(labelKey, copyKey, body string) {
				mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Wrap(true), s.Align(s.Center)).Children(func() {
					ant.Paragraph(tr(labelKey), ant.TextStrong())
					mgo.Box().Style(s.Grow(1))
					a.linkButton(tr(copyKey), func() { a.copyText(body) })
				})
				a.codeBlock(a.clip(body))
			}
			if hexDigest != "" {
				section("crypto.hmac_hex", "crypto.copy_hex", hexDigest)
			}
			if b64Digest != "" {
				section("crypto.hmac_base64", "crypto.copy_base64", b64Digest)
			}
			a.linkButton(tr("crypto.copy_all"), func() { a.copyText(a.cryptoHmacOut.Peek()) })
		})
	})
}

// aesResultCard 标题直接标明「加密结果（Base64 密文）」或「解密结果（明文）」，
// 结果位于加解密按钮之前，并提供复制与「用作输入」。
func (a *App) aesResultCard(t *mgo.Theme, tr func(string, ...any) string) {
	mgo.Dynamic(func() {
		out := a.cryptoAesOut.Get()
		if strings.TrimSpace(out) == "" {
			return
		}
		titleKey := "crypto.aes_result"
		if a.cryptoAesMode.Get() == "encrypt" {
			titleKey = "crypto.aes_encrypt_result"
		} else if a.cryptoAesMode.Get() == "decrypt" {
			titleKey = "crypto.aes_decrypt_result"
		}
		a.section(tr(titleKey), func() {
			a.codeBlock(a.clip(out))
			mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Wrap(true), s.Align(s.Center)).Children(func() {
				a.linkButton(tr("common.copy_result"), func() { a.copyText(a.cryptoAesOut.Peek()) })
				a.linkButton(tr("crypto.apply_input"), a.applyAESResult)
			})
		})
	})
}

// scheduleHMAC 在算法 / 密钥 / 消息变化后 160 ms 自动重算；超过 256 KiB 清空
// 过期结果并暂停，显式「重新计算」仍可运行。HMAC 计算不写历史。
func (a *App) scheduleHMAC() {
	a.cryptoHmacAutoGen++
	seq := a.cryptoHmacAutoGen
	if len(a.cryptoHmacMsg.Peek()) > cryptoAutoMaxBytes {
		a.cryptoHmacOut.Set("")
		a.cryptoHmacHex.Set("")
		a.cryptoHmacB64.Set("")
		a.cryptoHmacErr.Set("")
		a.cryptoHmacErrRaw = nil
		a.cryptoHmacPaused.Set(true)
		return
	}
	a.cryptoHmacPaused.Set(false)
	a.deferAuto(cryptoHmacDelay, seq, &a.cryptoHmacAutoGen, func() {
		a.runHMACNow()
	})
}

func (a *App) runHMAC() {
	a.cryptoHmacAutoGen++
	a.runHMACNow()
}

func (a *App) runHMACNow() {
	a.cryptoHmacPaused.Set(false)
	a.cryptoHmacErr.Set("")
	a.cryptoHmacErrRaw = nil
	msg := a.cryptoHmacMsg.Peek()
	key := a.cryptoHmacKey.Peek()
	if msg == "" || key == "" {
		a.cryptoHmacOut.Set("")
		a.cryptoHmacHex.Set("")
		a.cryptoHmacB64.Set("")
		return
	}
	idx := a.cryptoHmacAlgo.Peek()
	if idx < 0 || idx >= len(cryptox.HMACAlgos) {
		idx = 0
	}
	hexDigest, b64Digest, err := cryptox.HMACResult(cryptox.HMACAlgos[idx], key, msg)
	if err != nil {
		a.cryptoHmacErrRaw = err
		a.cryptoHmacErr.Set(a.errText(err))
		a.cryptoHmacOut.Set("")
		a.cryptoHmacHex.Set("")
		a.cryptoHmacB64.Set("")
		return
	}
	a.cryptoHmacHex.Set(hexDigest)
	a.cryptoHmacB64.Set(b64Digest)
	a.cryptoHmacOut.Set(a.hmacCombinedText())
}

// hmacCombinedText 用当前界面语言把结构化 HEX / Base64 摘要拼成「复制全部」文本，
// 语言切换时据此重建 cryptoHmacOut，避免残留旧语言的 HEX： / Base64： 标签。
func (a *App) hmacCombinedText() string {
	lines := make([]string, 0, 2)
	if hexDigest := a.cryptoHmacHex.Peek(); hexDigest != "" {
		lines = append(lines, a.t("crypto.hex_line", hexDigest))
	}
	if b64Digest := a.cryptoHmacB64.Peek(); b64Digest != "" {
		lines = append(lines, a.t("crypto.base64_line", b64Digest))
	}
	return strings.Join(lines, "\n")
}

// refreshCryptoTexts 在切换语言后重译 HMAC / AES 的派生文案与错误：
// HMAC 的拼接输出按当前语言重建，原始错误按当前语言重新格式化。
func (a *App) refreshCryptoTexts() {
	if a.cryptoHmacErrRaw != nil {
		a.cryptoHmacErr.Set(a.errText(a.cryptoHmacErrRaw))
	}
	if a.cryptoHmacHex.Peek() != "" || a.cryptoHmacB64.Peek() != "" {
		a.cryptoHmacOut.Set(a.hmacCombinedText())
	}
	if a.cryptoAesErrRaw != nil {
		a.cryptoAesErr.Set(a.errText(a.cryptoAesErrRaw))
	}
}

// clearHMAC 取消待执行自动计算并清空消息 / 密钥 / 结果 / 错误 / 暂停；算法保留。
func (a *App) clearHMAC() {
	a.cryptoHmacAutoGen++
	a.cryptoHmacKey.Set("")
	a.cryptoHmacMsg.Set("")
	a.cryptoHmacOut.Set("")
	a.cryptoHmacHex.Set("")
	a.cryptoHmacB64.Set("")
	a.cryptoHmacErr.Set("")
	a.cryptoHmacErrRaw = nil
	a.cryptoHmacPaused.Set(false)
}

// openWithCrypto 接收首页 / 外部文本：清空旧结果与旧密钥（避免用陈旧密钥悄悄
// 签名新文本）；密钥由用户重新填写后自动计算。
func (a *App) openWithCrypto(text string) {
	a.cryptoHmacAutoGen++
	a.cryptoHmacKey.Set("")
	a.cryptoHmacMsg.Set(text)
	a.cryptoHmacOut.Set("")
	a.cryptoHmacHex.Set("")
	a.cryptoHmacB64.Set("")
	a.cryptoHmacErr.Set("")
	a.cryptoHmacErrRaw = nil
	a.cryptoHmacPaused.Set(false)
}

// scheduleAES 在口令 / 输入变化后 200 ms 自动按上次方向重算；尚未选择方向时
// 不自动默认（避免把密文误加密）。>256 KiB 清空过期结果并暂停。
func (a *App) scheduleAES() {
	a.cryptoAesAutoGen++
	seq := a.cryptoAesAutoGen
	if len(a.cryptoAesIn.Peek()) > cryptoAutoMaxBytes {
		a.cryptoAesOut.Set("")
		a.cryptoAesErr.Set("")
		a.cryptoAesErrRaw = nil
		a.cryptoAesPaused.Set(true)
		return
	}
	a.cryptoAesPaused.Set(false)
	a.deferAuto(cryptoAesDelay, seq, &a.cryptoAesAutoGen, func() {
		mode := a.cryptoAesMode.Peek()
		if mode == "" {
			return
		}
		if strings.TrimSpace(a.cryptoAesIn.Peek()) == "" {
			a.cryptoAesOut.Set("")
			a.cryptoAesErr.Set("")
			a.cryptoAesErrRaw = nil
			return
		}
		oldSuppress := a.suppressHis
		a.suppressHis = true
		a.runAESNow(mode)
		a.suppressHis = oldSuppress
	})
}

// runAES 是显式入口：取消待执行自动任务并立即按所选方向运行。
func (a *App) runAES(mode string) {
	a.cryptoAesAutoGen++
	a.runAESNow(mode)
}

func (a *App) runAESNow(mode string) {
	a.cryptoAesPaused.Set(false)
	a.cryptoAesMode.Set(mode)
	a.cryptoAesErr.Set("")
	a.cryptoAesErrRaw = nil
	if strings.TrimSpace(a.cryptoAesIn.Peek()) == "" {
		a.cryptoAesOut.Set("")
		return
	}
	pass := a.cryptoPass.Peek()
	if pass == "" {
		a.cryptoAesOut.Set("")
		a.cryptoAesErrRaw = i18n.E("err.cryptox.need_pass")
		a.cryptoAesErr.Set(a.errText(a.cryptoAesErrRaw))
		return
	}
	var out string
	var err error
	if mode == "decrypt" {
		out, err = cryptox.DecryptGCM(pass, a.cryptoAesIn.Peek())
	} else {
		out, err = cryptox.EncryptGCM(pass, a.cryptoAesIn.Peek())
	}
	if err != nil {
		a.cryptoAesOut.Set("")
		a.cryptoAesErrRaw = err
		a.cryptoAesErr.Set(a.errText(err))
		return
	}
	a.cryptoAesOut.Set(out)
}

// clearAES 取消待执行自动任务并清空口令 / 输入 / 结果 / 错误 / 当前方向 / 暂停。
func (a *App) clearAES() {
	a.cryptoAesAutoGen++
	a.cryptoPass.Set("")
	a.cryptoAesIn.Set("")
	a.cryptoAesOut.Set("")
	a.cryptoAesErr.Set("")
	a.cryptoAesErrRaw = nil
	a.cryptoAesMode.Set("")
	a.cryptoAesPaused.Set(false)
}

// applyAESResult 把结果回填为输入并清空结果 / 当前方向，便于接续处理（例如
// 加密后把密文用作输入，再点「解密」验证往返）；不写历史。
func (a *App) applyAESResult() {
	out := a.cryptoAesOut.Peek()
	if out == "" {
		return
	}
	a.cryptoAesAutoGen++
	a.cryptoAesIn.Set(out)
	a.cryptoAesOut.Set("")
	a.cryptoAesErr.Set("")
	a.cryptoAesErrRaw = nil
	a.cryptoAesMode.Set("")
	a.cryptoAesPaused.Set(false)
}
