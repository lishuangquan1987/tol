package ui

import (
	"fmt"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	mgo "github.com/egoist/mygo/ui"
	"github.com/lishuangquan1987/mygo-antdesign/v2/ant"

	"github.com/lishuangquan1987/tol/internal/i18n"
	"github.com/lishuangquan1987/tol/internal/tools/certx"
)

func (a *App) certPage() {
	c := mgo.Current()
	t := mgo.Untrack(c.Theme)
	lang := a.lang.Peek()
	tr := func(key string, args ...any) string { return i18n.T(lang, key, args...) }
	col := a.pageColumn(t)
	col.Children(func() {
		ant.Title(tr("cert.title"), ant.H3)
		ant.Paragraph(tr("cert.desc"))

		textArea(a.certIn,
			ant.Placeholder(tr("cert.placeholder")),
			ant.TextAreaRows(9),
			ant.AriaLabel(tr("cert.aria")))

		mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Wrap(true), s.Align(s.Center)).Children(func() {
			ant.Button(tr("cert.parse"), ant.Primary(), ant.OnClick(func() { a.runCert(true) }))
			ant.Button(tr("common.fill_sample"), ant.ButtonText(), ant.OnClick(func() {
				a.certIn.Set(certx.Sample())
				a.runCert(true)
			}))
			ant.Button(tr("common.clear"), ant.ButtonText(), ant.OnClick(func() {
				a.certIn.Set("")
				a.certOut.Set("")
				a.certErr.Set("")
			}))
		})

		a.errorAlert(a.certErr)
		a.resultCard(tr("cert.result_title"), a.certOut)
	})
}

func (a *App) runCert(record bool) {
	a.certErr.Set("")
	infos, err := certx.Parse([]byte(a.certIn.Peek()))
	if err != nil {
		a.certOut.Set("")
		a.certErr.Set(a.errText(err))
		return
	}
	lang := a.lang.Peek()
	tr := func(key string, args ...any) string { return i18n.T(lang, key, args...) }
	a.certOut.Set(formatCertReport(infos, time.Now(), tr))
	if record {
		a.pushHistory("cert", a.certIn.Peek())
	}
}

func formatCertReport(infos []certx.CertInfo, now time.Time, tr func(string, ...any) string) string {
	var b strings.Builder
	for i, info := range infos {
		if i > 0 {
			b.WriteString("\n\n")
		}
		yesNo := func(v bool) string {
			if v {
				return tr("common.yes")
			}
			return tr("common.no")
		}
		statusKey, days := certx.Status(info, now)
		san := make([]string, 0, len(info.DNSNames)+len(info.IPAddresses)+len(info.Emails))
		for _, d := range info.DNSNames {
			san = append(san, "DNS:"+d)
		}
		for _, ip := range info.IPAddresses {
			san = append(san, "IP:"+ip)
		}
		for _, e := range info.Emails {
			san = append(san, "Email:"+e)
		}
		sanText := strings.Join(san, ", ")
		if sanText == "" {
			sanText = tr("cert.san_none")
		}
		fmt.Fprintf(&b, "%s\n", tr("cert.item", info.Index))
		fmt.Fprintf(&b, "%s: %s\n", tr("cert.subject"), info.Subject)
		fmt.Fprintf(&b, "%s: %s\n", tr("cert.issuer"), info.Issuer)
		fmt.Fprintf(&b, "%s: %s\n", tr("cert.serial"), info.Serial)
		fmt.Fprintf(&b, "%s: %s\n", tr("cert.status"), tr(statusKey, days))
		fmt.Fprintf(&b, "%s: %s\n", tr("cert.not_before"), info.NotBefore.UTC().Format(time.RFC3339))
		fmt.Fprintf(&b, "%s: %s\n", tr("cert.not_after"), info.NotAfter.UTC().Format(time.RFC3339))
		fmt.Fprintf(&b, "%s: %s\n", tr("cert.san"), sanText)
		fmt.Fprintf(&b, "%s: %s\n", tr("cert.key"), info.KeyType)
		fmt.Fprintf(&b, "%s: %s\n", tr("cert.sig_alg"), info.SigAlg)
		fmt.Fprintf(&b, "%s: %s\n", tr("cert.is_ca"), yesNo(info.IsCA))
		fmt.Fprintf(&b, "%s: %s\n", tr("cert.self_signed"), yesNo(info.SelfSigned))
		fmt.Fprintf(&b, "%s: %s\n", tr("cert.fingerprint_sha1"), info.SHA1)
		fmt.Fprintf(&b, "%s: %s", tr("cert.fingerprint_sha256"), info.SHA256)
	}
	return b.String()
}
