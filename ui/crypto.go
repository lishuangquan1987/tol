package ui

import (
	"strings"

	s "github.com/egoist/mygo/style"
	mgo "github.com/egoist/mygo/ui"
	"github.com/lishuangquan1987/mygo-antdesign/v2/ant"

	"github.com/lishuangquan1987/tol/internal/i18n"
	"github.com/lishuangquan1987/tol/internal/tools/cryptox"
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

		// HMAC 签名：算法 / 密钥 / 消息变化时实时重算。
		ant.Card(tr("crypto.hmac_title"), func() {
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
						ant.OnChange(a.runHMAC)).Style(s.Width(s.Fill))
				})
				mgo.Column().Style(a.fieldStyle(), s.MinWidth(t.Space(20)), s.Gap(t.Space(1))).Children(func() {
					ant.Paragraph(tr("crypto.hmac_key"), ant.TextStrong())
					ant.TextInput(a.cryptoHmacKey,
						ant.Placeholder(tr("crypto.hmac_key_ph")),
						ant.AriaLabel(tr("crypto.hmac_key_aria")),
						ant.OnChange(a.runHMAC))
				})
			})

			mgo.Column().Style(s.Width(s.Fill), s.Gap(t.Space(1))).Children(func() {
				ant.Paragraph(tr("crypto.hmac_msg"), ant.TextStrong())
				textArea(a.cryptoHmacMsg,
					ant.Placeholder(tr("crypto.hmac_msg_ph")),
					ant.TextAreaRows(4),
					ant.AriaLabel(tr("crypto.hmac_msg_aria")),
					ant.OnChange(a.runHMAC))
			})

			mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Wrap(true), s.Align(s.Center)).Children(func() {
				a.clearButton(a.cryptoHmacKey, a.cryptoHmacMsg, a.cryptoHmacOut)
			})
			a.resultCard(tr("crypto.hmac_result"), a.cryptoHmacOut)
		})

		// AES-256-GCM：口令经 SHA-256 派生 256 位密钥，随机 nonce。
		ant.Card(tr("crypto.aes_title"), func() {
			a.inlineFieldRow(t, func() {
				mgo.Column().Style(s.Width(s.Fill), s.Gap(t.Space(1))).Children(func() {
					ant.Paragraph(tr("crypto.aes_pass"), ant.TextStrong())
					ant.TextInput(a.cryptoPass,
						ant.Placeholder(tr("crypto.aes_pass_ph")),
						ant.AriaLabel(tr("crypto.aes_pass_aria")))
				})
			}, func() {
				ant.Button(tr("crypto.gen_key"), ant.ButtonText(), ant.OnClick(func() {
					if key, err := cryptox.NewRandomKey(); err == nil {
						a.cryptoPass.Set(key)
					}
				}))
			})

			mgo.Column().Style(s.Width(s.Fill), s.Gap(t.Space(1))).Children(func() {
				ant.Paragraph(tr("crypto.aes_input"), ant.TextStrong())
				textArea(a.cryptoAesIn,
					ant.Placeholder(tr("crypto.aes_input_ph")),
					ant.TextAreaRows(5),
					ant.AriaLabel(tr("crypto.aes_input_aria")),
					ant.OnChange(func() {
						if a.cryptoAesErr.Peek() != "" {
							a.cryptoAesErr.Set("")
						}
					}))
			})
			ant.Paragraph(tr("crypto.aes_hint"), ant.TextSecondary())

			mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Wrap(true), s.Align(s.Center)).Children(func() {
				ant.Button(tr("crypto.encrypt"), ant.Primary(), ant.OnClick(func() { a.runAES("encrypt") }))
				ant.Button(tr("crypto.decrypt"), ant.OnClick(func() { a.runAES("decrypt") }))
				a.clearButton(a.cryptoPass, a.cryptoAesIn, a.cryptoAesOut, a.cryptoAesErr)
			})

			a.errorAlert(a.cryptoAesErr)
			a.resultCard(tr("crypto.aes_result"), a.cryptoAesOut)
		})
	})
}

func (a *App) runHMAC() {
	a.cryptoHmacOut.Set("")
	msg := a.cryptoHmacMsg.Peek()
	key := a.cryptoHmacKey.Peek()
	if msg == "" || key == "" {
		return
	}
	idx := a.cryptoHmacAlgo.Peek()
	if idx < 0 || idx >= len(cryptox.HMACAlgos) {
		idx = 0
	}
	hexDigest, b64Digest, err := cryptox.HMACResult(cryptox.HMACAlgos[idx], key, msg)
	if err != nil {
		a.cryptoHmacOut.Set(a.errText(err))
		return
	}
	a.cryptoHmacOut.Set(a.t("crypto.hex_line", hexDigest) + "\n" + a.t("crypto.base64_line", b64Digest))
}

func (a *App) runAES(mode string) {
	a.cryptoAesErr.Set("")
	if strings.TrimSpace(a.cryptoAesIn.Peek()) == "" {
		a.cryptoAesOut.Set("")
		return
	}
	pass := a.cryptoPass.Peek()
	if pass == "" {
		a.cryptoAesOut.Set("")
		a.cryptoAesErr.Set(a.t("err.cryptox.need_pass"))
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
		a.cryptoAesErr.Set(a.errText(err))
		return
	}
	a.cryptoAesOut.Set(out)
}
