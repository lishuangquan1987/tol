package ui

import (
	"strings"
	"testing"
	"time"

	mgo "github.com/egoist/mygo/ui"

	"github.com/lishuangquan1987/tol/internal/i18n"
	"github.com/lishuangquan1987/tol/internal/tools/certx"
)

func newCertTestApp() *App {
	return &App{
		lang:           mgo.NewSignal(i18n.ZhHans),
		certIn:         mgo.NewSignal(""),
		certOut:        mgo.NewSignal(""),
		certErr:        mgo.NewSignal(""),
		certInfos:      mgo.NewSignal[*[]certx.CertInfo](nil),
		certAutoPaused: mgo.NewSignal(false),
		historyRev:     mgo.NewSignal(0),
		suppressHis:    true,
	}
}

func waitCertAuto(t *testing.T, done <-chan struct{}) {
	t.Helper()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("scheduled certificate parse did not execute within 2s")
	}
}

func certInfosOf(a *App) []certx.CertInfo {
	if p := a.certInfos.Peek(); p != nil {
		return *p
	}
	return nil
}

func TestCertAutoStructuredParsePauseAndErrors(t *testing.T) {
	oldHook := postUIHook
	done := make(chan struct{}, 6)
	postUIHook = func(fn func()) {
		fn()
		done <- struct{}{}
	}
	defer func() { postUIHook = oldHook }()

	a := newCertTestApp()
	a.suppressHis = false
	sample := certx.Sample()
	a.certIn.Set(sample)
	a.scheduleCert()
	waitCertAuto(t, done)
	infos := certInfosOf(a)
	if len(infos) != 1 || !strings.Contains(infos[0].Subject, "TOL Sample") || infos[0].SHA256 == "" {
		t.Fatalf("auto cert parse infos = %+v", infos)
	}
	if a.certErr.Peek() != "" || a.certOut.Peek() == "" || !strings.Contains(a.certOut.Peek(), "TOL Sample") {
		t.Fatalf("auto cert report: out=%q err=%q", a.certOut.Peek(), a.certErr.Peek())
	}
	if len(a.history) != 0 {
		t.Fatalf("automatic cert parse wrote history: %d", len(a.history))
	}

	a.certIn.Set("not a certificate")
	a.scheduleCert()
	waitCertAuto(t, done)
	if a.certErr.Peek() == "" || certInfosOf(a) != nil || a.certOut.Peek() != "" {
		t.Fatalf("invalid certificate state: err=%q infos=%v out=%q", a.certErr.Peek(), certInfosOf(a), a.certOut.Peek())
	}
	a.certIn.Set("")
	a.scheduleCert()
	waitCertAuto(t, done)
	if a.certErr.Peek() != "" || certInfosOf(a) != nil || a.certOut.Peek() != "" {
		t.Fatalf("empty certificate state not cleared: err=%q", a.certErr.Peek())
	}

	a.certIn.Set("x" + strings.Repeat("a", certAutoMaxBytes))
	a.scheduleCert()
	if !a.certAutoPaused.Peek() || certInfosOf(a) != nil || a.certOut.Peek() != "" || a.certErr.Peek() != "" {
		t.Fatalf("large certificate pause: paused=%v", a.certAutoPaused.Peek())
	}
	a.certIn.Set(sample)
	a.scheduleCert()
	waitCertAuto(t, done)
	if a.certAutoPaused.Peek() || len(certInfosOf(a)) != 1 || a.certErr.Peek() != "" {
		t.Fatalf("cert resume after shrinking: paused=%v infos=%d", a.certAutoPaused.Peek(), len(certInfosOf(a)))
	}
}

func TestCertChainExplicitRecordAndClear(t *testing.T) {
	oldHook := postUIHook
	done := make(chan struct{}, 4)
	postUIHook = func(fn func()) {
		fn()
		done <- struct{}{}
	}
	defer func() { postUIHook = oldHook }()

	a := newCertTestApp()
	a.suppressHis = false
	sample := certx.Sample()
	chain := sample + "\n" + sample
	a.certIn.Set(chain)
	a.runCert(true)
	infos := certInfosOf(a)
	if len(infos) != 2 || infos[1].Index != 2 {
		t.Fatalf("chain parse infos = %+v", infos)
	}
	if !strings.Contains(a.certOut.Peek(), i18n.T(i18n.ZhHans, "cert.item", 2)) {
		t.Fatalf("chain report missing second certificate: %q", a.certOut.Peek())
	}
	if len(a.history) != 1 {
		t.Fatalf("explicit cert parse should record one history entry, got %d", len(a.history))
	}

	a.certIn.Set(sample)
	a.scheduleCert()
	waitCertAuto(t, done)
	if len(certInfosOf(a)) != 1 || len(a.history) != 1 {
		t.Fatalf("auto single parse after chain: infos=%d hist=%d", len(certInfosOf(a)), len(a.history))
	}

	a.certIn.Set(chain)
	a.scheduleCert()
	a.clearCert()
	waitCertAuto(t, done)
	if a.certIn.Peek() != "" || a.certOut.Peek() != "" || a.certErr.Peek() != "" || certInfosOf(a) != nil || a.certAutoPaused.Peek() {
		t.Fatalf("clearCert leaked state: in=%q out=%q infos=%v", a.certIn.Peek(), a.certOut.Peek(), certInfosOf(a))
	}
}

func TestCertOpenWithParsesImmediatelyWithoutHistory(t *testing.T) {
	a := NewApp("ux-test")
	sample := certx.Sample()
	a.certIn.Set("not a certificate")
	a.runCert(true)
	hist := len(a.history)
	a.openWith("cert", sample)
	if a.selected.Peek() != "cert" || a.certErr.Peek() != "" {
		t.Fatalf("openWith cert state: selected=%q err=%q", a.selected.Peek(), a.certErr.Peek())
	}
	infos := certInfosOf(a)
	if len(infos) != 1 || !strings.Contains(infos[0].Subject, "TOL Sample") || a.certOut.Peek() == "" {
		t.Fatalf("openWith cert infos = %+v out=%q", infos, a.certOut.Peek())
	}
	if len(a.history) != hist {
		t.Fatalf("openWith cert should not add history: %d -> %d", hist, len(a.history))
	}
}
