package ui

import (
	"fmt"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	mgo "github.com/egoist/mygo/ui"
	"github.com/lishuangquan1987/mygo-antdesign/v2/ant"

	"github.com/lishuangquan1987/tol/internal/i18n"
	"github.com/lishuangquan1987/tol/internal/tools/jwtx"
	"github.com/lishuangquan1987/tol/internal/tools/timex"
)

func (a *App) jwtPage() {
	c := mgo.Current()
	t := mgo.Untrack(c.Theme)
	lang := a.lang.Peek()
	tr := func(key string, args ...any) string { return i18n.T(lang, key, args...) }
	col := mgo.Column().Style(s.Width(s.Fill), s.Padding(t.Space(5)), s.Gap(t.Space(4)))
	col.Children(func() {
		ant.Title(tr("jwt.title"), ant.H3)
		ant.Paragraph(tr("jwt.desc"))

		ant.TextArea(a.jwtIn,
			ant.Placeholder(tr("jwt.placeholder")),
			ant.TextAreaRows(5),
			ant.AriaLabel(tr("jwt.aria")))

		ant.TextInput(a.jwtSecret,
			ant.Placeholder(tr("jwt.secret_placeholder")),
			ant.AriaLabel(tr("jwt.secret_aria")))

		mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Wrap(true)).Children(func() {
			ant.Button(tr("jwt.decode"), ant.Primary(), ant.OnClick(func() { a.runJWT("decode") }))
			ant.Button(tr("jwt.verify"), ant.OnClick(func() { a.runJWT("verify") }))
			ant.Button(tr("common.fill_sample"), ant.ButtonText(), ant.OnClick(func() { a.jwtIn.Set(tr("jwt.sample")) }))
		})

		a.errorAlert(a.jwtErr)
		a.resultCard(tr("jwt.result_title"), a.jwtOut)
	})
}

func (a *App) runJWT(mode string) {
	token := strings.TrimSpace(a.jwtIn.Peek())
	a.lastJWT = mode
	a.jwtErr.Set("")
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

	if mode == "verify" {
		ok, err := jwtx.VerifyHS256(token, a.jwtSecret.Peek())
		if err != nil {
			a.jwtErr.Set(a.errText(err))
			a.jwtOut.Set("")
			return
		}
		if ok {
			b.WriteString("\n" + tr("jwt.sig_valid") + "\n")
		} else {
			b.WriteString("\n" + tr("jwt.sig_invalid") + "\n")
		}
	} else {
		b.WriteString("\n" + tr("jwt.sig_unverified") + "\n")
	}
	a.jwtOut.Set(strings.TrimRight(b.String(), "\n"))
	a.pushHistory("jwt", token)
}
