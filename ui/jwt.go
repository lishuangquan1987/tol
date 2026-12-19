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

func jwtAlgAt(sig *mgo.Signal[int]) string {
	idx := sig.Peek()
	if idx < 0 || idx >= len(jwtx.Algs) {
		return jwtx.Algs[0]
	}
	return jwtx.Algs[idx]
}

func (a *App) jwtAlgName() string { return jwtAlgAt(a.jwtAlg) }

func (a *App) jwtPage() {
	c := mgo.Current()
	t := mgo.Untrack(c.Theme)
	lang := a.lang.Peek()
	tr := func(key string, args ...any) string { return i18n.T(lang, key, args...) }
	col := a.pageColumn(t)
	col.Children(func() {
		ant.Title(tr("jwt.title"), ant.H3)
		ant.Paragraph(tr("jwt.desc"))

		ant.Paragraph(tr("jwt.token_label"), ant.TextStrong())
		textArea(a.jwtIn,
			ant.Placeholder(tr("jwt.placeholder")),
			ant.TextAreaRows(4),
			ant.AriaLabel(tr("jwt.aria")))

		ant.Paragraph(tr("jwt.secret_label"), ant.TextStrong())
		textArea(a.jwtSecret,
			ant.Placeholder(tr("jwt.secret_placeholder")),
			ant.TextAreaRows(3),
			ant.AriaLabel(tr("jwt.secret_aria")))

		mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Wrap(true), s.Align(s.Center)).Children(func() {
			ant.Paragraph(tr("jwt.verify_alg"), ant.TextStrong())
			mgo.Dynamic(func() {
				items := make([]ant.SelectItem[int], 0, len(jwtx.Algs))
				for i, alg := range jwtx.Algs {
					items = append(items, ant.SelectItem[int]{Label: alg, Value: i})
				}
				ant.SelectOf[int](a.jwtVerifyAlg, items, ant.AriaLabel(tr("jwt.verify_alg_aria")))
			})
			ant.Button(tr("jwt.decode"), ant.Primary(), ant.OnClick(func() { a.runJWT("decode") }))
			ant.Button(tr("jwt.verify"), ant.OnClick(func() { a.runJWT("verify") }))
			ant.Button(tr("common.fill_sample"), ant.ButtonText(), ant.OnClick(func() { a.jwtIn.Set(tr("jwt.sample")) }))
			ant.Button(tr("common.clear"), ant.ButtonText(), ant.OnClick(func() {
				a.jwtIn.Set("")
				a.jwtOut.Set("")
				a.jwtErr.Set("")
				a.jwtStatus.Set("")
				a.lastJWT = ""
			}))
		})

		a.errorAlert(a.jwtErr)
		mgo.Dynamic(func() {
			switch a.jwtStatus.Get() {
			case "expired":
				ant.Alert(tr("jwt.status_expired"), ant.AlertType(ant.StatusError))
			case "valid":
				ant.Paragraph(tr("jwt.status_valid"), ant.TextStrong())
			case "unknown":
				ant.Paragraph(tr("jwt.status_unknown"), ant.TextSecondary())
			}
		})
		a.resultCard(tr("jwt.result_title"), a.jwtOut)

		ant.Card(tr("jwt.sign_title"), func() {
			ant.Paragraph(tr("jwt.sign_desc"))
			textArea(a.jwtClaims,
				ant.Placeholder(tr("jwt.claims_placeholder")),
				ant.TextAreaRows(4),
				ant.AriaLabel(tr("jwt.claims_aria")))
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
				ant.Button(tr("common.fill_sample"), ant.ButtonText(), ant.OnClick(func() { a.jwtClaims.Set(tr("jwt.claims_sample")) }))
			})
			textArea(a.jwtPriv,
				ant.Placeholder(tr("jwt.priv_placeholder")),
				ant.TextAreaRows(6),
				ant.AriaLabel(tr("jwt.priv_aria")))
			a.errorAlert(a.jwtSignErr)
			a.resultCard(tr("jwt.sign_result_title"), a.jwtSignOut)
			ant.Paragraph(tr("jwt.keygen_note"))
			a.resultCard(tr("jwt.keygen_result_title"), a.jwtKeyOut)
		})

		// 表单化编辑 Payload
		ant.Card(tr("jwt.form_title"), func() {
			ant.Paragraph(tr("jwt.form_desc"), ant.TextSecondary())
			row := func(fn func()) {
				mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(3)), s.Wrap(true)).Children(fn)
			}
			field := func(label string, sig *mgo.Signal[string]) {
				mgo.Column().Style(s.Width(s.Fill), s.Grow(1), s.Gap(t.Space(1))).Children(func() {
					ant.Paragraph(label, ant.TextStrong())
					ant.TextInput(sig, ant.AriaLabel(label))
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
				textArea(a.jwtExtra,
					ant.Placeholder(`{"role":"admin","scope":["read","write"]}`),
					ant.TextAreaRows(2),
					ant.AriaLabel(tr("jwt.f_extra")))
			})
			ant.Button(tr("jwt.form_apply"), ant.OnClick(a.runJWTForm))
		})
	})
}

func (a *App) runJWTForm() {
	ttl, _ := strconv.ParseInt(strings.TrimSpace(a.jwtTTL.Peek()), 10, 64)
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

func (a *App) runJWT(mode string) {
	token := strings.TrimSpace(a.jwtIn.Peek())
	a.lastJWT = mode
	a.jwtErr.Set("")
	a.jwtStatus.Set("")
	tok, err := jwtx.Decode(token)
	if err != nil {
		a.jwtErr.Set(a.errText(err))
		a.jwtOut.Set("")
		return
	}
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
			b.WriteString("\n" + tr("jwt.sig_valid", tok.Algorithm) + "\n")
		} else {
			b.WriteString("\n" + tr("jwt.sig_invalid", tok.Algorithm) + "\n")
		}
	} else {
		b.WriteString("\n" + tr("jwt.sig_unverified") + "\n")
	}
	a.jwtOut.Set(strings.TrimRight(b.String(), "\n"))
	a.pushHistory("jwt", token)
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
