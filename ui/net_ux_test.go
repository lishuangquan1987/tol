package ui

import (
	"strings"
	"testing"
	"time"

	mgo "github.com/egoist/mygo/ui"

	"github.com/lishuangquan1987/tol/internal/i18n"
	"github.com/lishuangquan1987/tol/internal/tools/netx"
)

func newNetTestApp() *App {
	return &App{
		lang:           mgo.NewSignal(i18n.ZhHans),
		urlIn:          mgo.NewSignal(""),
		urlOut:         mgo.NewSignal(""),
		urlErr:         mgo.NewSignal(""),
		urlResult:      mgo.NewSignal[*netx.URLParts](nil),
		urlAutoPaused:  mgo.NewSignal(false),
		cidrIn:         mgo.NewSignal(""),
		cidrOut:        mgo.NewSignal(""),
		cidrErr:        mgo.NewSignal(""),
		cidrInfo:       mgo.NewSignal[*netx.CIDRInfo](nil),
		cidrAutoPaused: mgo.NewSignal(false),
		historyRev:     mgo.NewSignal(0),
		suppressHis:    true,
	}
}

func waitNetAuto(t *testing.T, done <-chan struct{}) {
	t.Helper()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("scheduled URL/CIDR parse did not execute within 2s")
	}
}

func TestURLAutoParseAndPauseResume(t *testing.T) {
	oldHook := postUIHook
	done := make(chan struct{}, 4)
	postUIHook = func(fn func()) {
		fn()
		done <- struct{}{}
	}
	defer func() { postUIHook = oldHook }()

	a := newNetTestApp()
	a.suppressHis = false
	sample := "https://example.com:8080/api/users?page=2&q=tol%20toolbox#top"
	a.urlIn.Set(sample)
	a.scheduleURL()
	waitNetAuto(t, done)
	p := a.urlResult.Peek()
	if p == nil {
		t.Fatal("auto URL parse produced no structured result")
	}
	if p.Scheme != "https" || p.Host != "example.com" || p.Port != "8080" || p.Path != "/api/users" || p.Fragment != "top" {
		t.Fatalf("parsed URL fields = %+v", *p)
	}
	if len(p.Query) != 2 || p.Query[0].Key != "page" || p.Query[0].Value != "2" || p.Query[1].Key != "q" || p.Query[1].Value != "tol toolbox" {
		t.Fatalf("parsed query = %+v", p.Query)
	}
	if !strings.Contains(a.urlOut.Peek(), "tol toolbox") || a.urlErr.Peek() != "" {
		t.Fatalf("URL text result = %q err=%q", a.urlOut.Peek(), a.urlErr.Peek())
	}
	if len(a.history) != 0 {
		t.Fatalf("automatic URL parse wrote history: %d", len(a.history))
	}

	a.urlIn.Set("http://[::1")
	a.scheduleURL()
	waitNetAuto(t, done)
	if a.urlErr.Peek() == "" || a.urlResult.Peek() != nil || a.urlOut.Peek() != "" {
		t.Fatalf("invalid URL auto state: err=%q result=%+v out=%q", a.urlErr.Peek(), a.urlResult.Peek(), a.urlOut.Peek())
	}

	a.urlIn.Set("")
	a.scheduleURL()
	waitNetAuto(t, done)
	if a.urlErr.Peek() != "" || a.urlOut.Peek() != "" || a.urlResult.Peek() != nil {
		t.Fatalf("empty URL auto state not cleared: err=%q", a.urlErr.Peek())
	}

	a.urlIn.Set("https://example.com/" + strings.Repeat("a", netAutoMaxBytes))
	a.scheduleURL()
	if !a.urlAutoPaused.Peek() || a.urlResult.Peek() != nil || a.urlOut.Peek() != "" {
		t.Fatalf("large URL pause: paused=%v", a.urlAutoPaused.Peek())
	}
	a.urlIn.Set("https://example.org/x")
	a.scheduleURL()
	waitNetAuto(t, done)
	if a.urlAutoPaused.Peek() || a.urlResult.Peek() == nil || a.urlResult.Peek().Host != "example.org" {
		t.Fatalf("URL resume after shrinking: paused=%v result=%+v", a.urlAutoPaused.Peek(), a.urlResult.Peek())
	}
}

func TestCIDRAutoParseAndIPv6Membership(t *testing.T) {
	oldHook := postUIHook
	done := make(chan struct{}, 2)
	postUIHook = func(fn func()) {
		fn()
		done <- struct{}{}
	}
	defer func() { postUIHook = oldHook }()

	a := newNetTestApp()
	a.cidrIn.Set("10.0.0.0/24 10.0.0.5")
	a.scheduleCIDR()
	waitNetAuto(t, done)
	info := a.cidrInfo.Peek()
	if info == nil {
		t.Fatal("auto CIDR parse produced no structured result")
	}
	if info.Prefix != "10.0.0.0/24" || info.Network != "10.0.0.0" || info.Broadcast != "10.0.0.255" ||
		info.Mask != "255.255.255.0" || info.Hosts != "254" || info.RangeFrom != "10.0.0.1" ||
		info.RangeTo != "10.0.0.254" || info.Contains == nil || !*info.Contains || info.CheckIP != "10.0.0.5" {
		t.Fatalf("CIDR info = %+v", *info)
	}
	if a.cidrOut.Peek() == "" || a.cidrErr.Peek() != "" || len(a.history) != 0 {
		t.Fatalf("CIDR text/state: out=%q err=%q hist=%d", a.cidrOut.Peek(), a.cidrErr.Peek(), len(a.history))
	}

	a.cidrIn.Set("2001:db8::/32 2001:db8::1")
	a.scheduleCIDR()
	waitNetAuto(t, done)
	info = a.cidrInfo.Peek()
	if info == nil || info.Version != 128 || info.Contains == nil || !*info.Contains {
		t.Fatalf("IPv6 CIDR info = %+v", info)
	}
	if !strings.Contains(a.cidrOut.Peek(), "IPv6") {
		t.Fatalf("IPv6 text output missing version: %q", a.cidrOut.Peek())
	}

	a.cidrIn.Set("10.0.0.0/33")
	a.scheduleCIDR()
	waitNetAuto(t, done)
	if a.cidrErr.Peek() == "" || a.cidrInfo.Peek() != nil || a.cidrOut.Peek() != "" {
		t.Fatalf("invalid CIDR auto state: err=%q info=%+v", a.cidrErr.Peek(), a.cidrInfo.Peek())
	}
	a.cidrIn.Set("")
	a.scheduleCIDR()
	waitNetAuto(t, done)
	if a.cidrErr.Peek() != "" || a.cidrInfo.Peek() != nil || a.cidrOut.Peek() != "" {
		t.Fatalf("empty CIDR auto state not cleared: err=%q", a.cidrErr.Peek())
	}
}

func TestNetClearCancelsPendingAndLargeCIDRPause(t *testing.T) {
	oldHook := postUIHook
	done := make(chan struct{}, 4)
	postUIHook = func(fn func()) {
		fn()
		done <- struct{}{}
	}
	defer func() { postUIHook = oldHook }()

	a := newNetTestApp()
	a.urlIn.Set("https://example.com/pending")
	a.scheduleURL()
	a.clearURL()
	waitNetAuto(t, done)
	if a.urlIn.Peek() != "" || a.urlOut.Peek() != "" || a.urlErr.Peek() != "" || a.urlResult.Peek() != nil || a.urlAutoPaused.Peek() {
		t.Fatalf("clearURL leaked state: in=%q out=%q", a.urlIn.Peek(), a.urlOut.Peek())
	}

	a.cidrIn.Set("10.0.0.0/24 " + strings.Repeat("1", netAutoMaxBytes))
	a.scheduleCIDR()
	if !a.cidrAutoPaused.Peek() || a.cidrInfo.Peek() != nil || a.cidrOut.Peek() != "" {
		t.Fatalf("large CIDR pause state: paused=%v", a.cidrAutoPaused.Peek())
	}
	a.cidrIn.Set("192.168.1.10/24")
	a.scheduleCIDR()
	waitNetAuto(t, done)
	if a.cidrAutoPaused.Peek() || a.cidrInfo.Peek() == nil || a.cidrInfo.Peek().Prefix != "192.168.1.0/24" {
		t.Fatalf("CIDR resume: paused=%v info=%+v", a.cidrAutoPaused.Peek(), a.cidrInfo.Peek())
	}
	a.cidrIn.Set("pending")
	a.scheduleCIDR()
	a.clearCIDR()
	waitNetAuto(t, done)
	if a.cidrIn.Peek() != "" || a.cidrOut.Peek() != "" || a.cidrErr.Peek() != "" || a.cidrInfo.Peek() != nil || a.cidrAutoPaused.Peek() {
		t.Fatalf("clearCIDR leaked state: in=%q out=%q", a.cidrIn.Peek(), a.cidrOut.Peek())
	}
}

func TestNetOpenWithParsesURLImmediately(t *testing.T) {
	a := NewApp("ux-test")
	a.openWith("net", "https://example.com/a?x=1&y=2")
	if a.selected.Peek() != "net" {
		t.Fatalf("openWith selected = %q", a.selected.Peek())
	}
	p := a.urlResult.Peek()
	if p == nil || p.Host != "example.com" || len(p.Query) != 2 || a.urlOut.Peek() == "" || a.urlErr.Peek() != "" {
		t.Fatalf("openWith net result: parts=%+v out=%q err=%q", p, a.urlOut.Peek(), a.urlErr.Peek())
	}
}
