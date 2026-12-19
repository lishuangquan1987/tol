package ui

import (
	"fmt"
	"strings"

	mgo "github.com/egoist/mygo/ui"
	"github.com/lishuangquan1987/mygo-antdesign/v2/ant"

	"github.com/lishuangquan1987/tol/internal/i18n"
	"github.com/lishuangquan1987/tol/internal/tools/netx"
)

func (a *App) netPage() {
	c := mgo.Current()
	t := mgo.Untrack(c.Theme)
	lang := a.lang.Peek()
	tr := func(key string, args ...any) string { return i18n.T(lang, key, args...) }
	col := a.pageColumn(t)
	col.Children(func() {
		ant.Title(tr("net.title"), ant.H3)
		ant.Paragraph(tr("net.desc"))

		ant.Card(tr("net.url_card"), func() {
			a.inlineFieldRow(t, func() {
				ant.TextInput(a.urlIn,
					ant.Placeholder(tr("net.url_placeholder")),
					ant.AriaLabel(tr("net.url_aria")))
			}, func() {
				ant.Button(tr("net.url_run"), ant.Primary(), ant.OnClick(a.runURL))
				ant.Button(tr("common.fill_sample"), ant.ButtonText(), ant.OnClick(func() {
					a.urlIn.Set(tr("net.url_sample"))
					a.runURL()
				}))
				a.clearButton(a.urlIn, a.urlOut, a.urlErr)
			})
			a.errorAlert(a.urlErr)
			a.resultCard(tr("net.url_result"), a.urlOut)
		})

		ant.Card(tr("net.cidr_card"), func() {
			a.inlineFieldRow(t, func() {
				ant.TextInput(a.cidrIn,
					ant.Placeholder(tr("net.cidr_placeholder")),
					ant.AriaLabel(tr("net.cidr_aria")))
			}, func() {
				ant.Button(tr("net.cidr_run"), ant.Primary(), ant.OnClick(a.runCIDR))
				ant.Button(tr("common.fill_sample"), ant.ButtonText(), ant.OnClick(func() {
					a.cidrIn.Set(tr("net.cidr_sample"))
					a.runCIDR()
				}))
				a.clearButton(a.cidrIn, a.cidrOut, a.cidrErr)
			})
			a.errorAlert(a.cidrErr)
			a.resultCard(tr("net.cidr_result"), a.cidrOut)
		})
	})
}

func (a *App) runURL() {
	raw := a.urlIn.Peek()
	parts, err := netx.ParseURL(raw)
	a.urlErr.Set("")
	if err != nil {
		a.urlErr.Set(a.errText(err))
		a.urlOut.Set("")
		return
	}
	tr := a.t
	var b strings.Builder
	lines := [][2]string{
		{"net.scheme", parts.Scheme},
		{"net.host", parts.Host},
		{"net.port", parts.Port},
		{"net.path", parts.Path},
		{"net.user", parts.User},
		{"net.fragment", parts.Fragment},
	}
	for _, kv := range lines {
		if kv[1] == "" {
			continue
		}
		fmt.Fprintf(&b, "%s: %s\n", tr(kv[0]), kv[1])
	}
	fmt.Fprintf(&b, "%s (%s):\n", tr("net.query"), tr("net.query_count", len(parts.Query)))
	if len(parts.Query) == 0 {
		fmt.Fprintf(&b, "  %s\n", tr("net.no_query"))
	}
	for _, q := range parts.Query {
		fmt.Fprintf(&b, "  %s\n", tr("net.query_item", q.Key, q.Value))
	}
	a.urlOut.Set(strings.TrimRight(b.String(), "\n"))
	a.pushHistory("net", raw)
}

func (a *App) runCIDR() {
	raw := a.cidrIn.Peek()
	info, err := netx.ParseCIDR(raw)
	a.cidrErr.Set("")
	if err != nil {
		a.cidrErr.Set(a.errText(err))
		a.cidrOut.Set("")
		return
	}
	tr := a.t
	var b strings.Builder
	fmt.Fprintf(&b, "%s: %s\n", tr("net.cidr.prefix"), info.Prefix)
	fmt.Fprintf(&b, "%s: %s\n", tr("net.cidr.network"), info.Network)
	fmt.Fprintf(&b, "%s: %s\n", tr("net.cidr.broadcast"), info.Broadcast)
	fmt.Fprintf(&b, "%s: %s\n", tr("net.cidr.mask"), info.Mask)
	fmt.Fprintf(&b, "%s: %s\n", tr("net.cidr.hosts"), info.Hosts)
	fmt.Fprintf(&b, "%s: %s ~ %s\n", tr("net.cidr.range"), info.RangeFrom, info.RangeTo)
	ver := "IPv4"
	if info.Version == 128 {
		ver = "IPv6"
	}
	fmt.Fprintf(&b, "%s: %s\n", tr("net.cidr.version"), ver)
	if info.Contains != nil {
		if *info.Contains {
			fmt.Fprintf(&b, "%s: %s\n", tr("net.cidr.contains"), tr("net.cidr.contains_yes", info.CheckIP))
		} else {
			fmt.Fprintf(&b, "%s: %s\n", tr("net.cidr.contains"), tr("net.cidr.contains_no", info.CheckIP))
		}
	}
	a.cidrOut.Set(strings.TrimRight(b.String(), "\n"))
	a.pushHistory("net", raw)
}
