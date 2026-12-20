package ui

import (
	"strings"
	"testing"
	"time"

	mgo "github.com/egoist/mygo/ui"

	"github.com/lishuangquan1987/tol/internal/i18n"
	"github.com/lishuangquan1987/tol/internal/tools/jwtx"
)

func newJWTTestApp() *App {
	return &App{
		lang:          mgo.NewSignal(i18n.ZhHans),
		jwtIn:         mgo.NewSignal(""),
		jwtSecret:     mgo.NewSignal(""),
		jwtOut:        mgo.NewSignal(""),
		jwtErr:        mgo.NewSignal(""),
		jwtDecoded:    mgo.NewSignal[*jwtx.Token](nil),
		jwtSigState:   mgo.NewSignal(""),
		jwtMode:       mgo.NewSignal(""),
		jwtStatus:     mgo.NewSignal(""),
		jwtAutoPaused: mgo.NewSignal(false),
		jwtVerifyAlg:  mgo.NewSignal(0),
		jwtAlg:        mgo.NewSignal(0),
		historyRev:    mgo.NewSignal(0),
		suppressHis:   true,
	}
}

func waitJWTAuto(t *testing.T, done <-chan struct{}) {
	t.Helper()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("scheduled JWT decode/verify did not execute within 2s")
	}
}

func jwtAlgIndex(name string) int {
	for i, alg := range jwtx.Algs {
		if alg == name {
			return i
		}
	}
	return 0
}

func TestJWTAutoDecodeDefaultPauseAndErrors(t *testing.T) {
	oldHook := postUIHook
	done := make(chan struct{}, 6)
	postUIHook = func(fn func()) {
		fn()
		done <- struct{}{}
	}
	defer func() { postUIHook = oldHook }()

	a := newJWTTestApp()
	a.suppressHis = false
	sample := i18n.T(i18n.ZhHans, "jwt.sample")
	a.jwtIn.Set(sample)
	a.scheduleJWT()
	waitJWTAuto(t, done)
	if a.jwtDecoded.Peek() == nil || a.jwtSigState.Peek() != "unverified" || a.lastJWT != "decode" || a.jwtMode.Peek() != "decode" {
		t.Fatalf("auto decode state: decoded=%v sig=%q last=%q mode=%q", a.jwtDecoded.Peek() != nil, a.jwtSigState.Peek(), a.lastJWT, a.jwtMode.Peek())
	}
	if !strings.Contains(a.jwtDecoded.Peek().HeaderJSON, `"alg"`) || !strings.Contains(a.jwtDecoded.Peek().PayloadJSON, `"sub"`) {
		t.Fatalf("decoded parts = %+v", *a.jwtDecoded.Peek())
	}
	if a.jwtOut.Peek() == "" || a.jwtErr.Peek() != "" || len(a.history) != 0 {
		t.Fatalf("auto decode output/err/history: out=%q err=%q hist=%d", a.jwtOut.Peek(), a.jwtErr.Peek(), len(a.history))
	}

	a.jwtIn.Set("abc.def")
	a.scheduleJWT()
	waitJWTAuto(t, done)
	if a.jwtErr.Peek() == "" || a.jwtDecoded.Peek() != nil || a.jwtOut.Peek() != "" || a.jwtSigState.Peek() != "" {
		t.Fatalf("invalid token state: err=%q decoded=%v out=%q sig=%q", a.jwtErr.Peek(), a.jwtDecoded.Peek() != nil, a.jwtOut.Peek(), a.jwtSigState.Peek())
	}
	a.jwtIn.Set("")
	a.scheduleJWT()
	waitJWTAuto(t, done)
	if a.jwtErr.Peek() != "" || a.jwtDecoded.Peek() != nil || a.jwtOut.Peek() != "" || a.jwtStatus.Peek() != "" {
		t.Fatalf("empty token state not cleared: err=%q status=%q", a.jwtErr.Peek(), a.jwtStatus.Peek())
	}

	a.jwtIn.Set(sample + strings.Repeat("a", jwtAutoMaxBytes))
	a.scheduleJWT()
	if !a.jwtAutoPaused.Peek() || a.jwtDecoded.Peek() != nil || a.jwtOut.Peek() != "" || a.jwtErr.Peek() != "" {
		t.Fatalf("large token pause: paused=%v", a.jwtAutoPaused.Peek())
	}
	a.jwtIn.Set(sample)
	a.scheduleJWT()
	waitJWTAuto(t, done)
	if a.jwtAutoPaused.Peek() || a.jwtDecoded.Peek() == nil || a.jwtSigState.Peek() != "unverified" {
		t.Fatalf("resume after shrinking: paused=%v sig=%q", a.jwtAutoPaused.Peek(), a.jwtSigState.Peek())
	}
}

func TestJWTAutoVerifyOnTokenSecretAndAlgorithmChanges(t *testing.T) {
	oldHook := postUIHook
	done := make(chan struct{}, 8)
	postUIHook = func(fn func()) {
		fn()
		done <- struct{}{}
	}
	defer func() { postUIHook = oldHook }()

	token1, err := jwtx.Sign(`{"sub":"one","name":"tol"}`, "HS256", "secret")
	if err != nil {
		t.Fatalf("sign token1: %v", err)
	}
	token2, err := jwtx.Sign(`{"sub":"two","name":"tol"}`, "HS256", "secret")
	if err != nil {
		t.Fatalf("sign token2: %v", err)
	}
	a := newJWTTestApp()
	a.suppressHis = false
	a.jwtIn.Set(token1)
	a.jwtSecret.Set("secret")
	a.runJWT("verify")
	if a.jwtErr.Peek() != "" || a.jwtSigState.Peek() != "valid" || a.jwtDecoded.Peek() == nil || !strings.Contains(a.jwtOut.Peek(), "签名校验通过") {
		t.Fatalf("explicit verify: err=%q sig=%q out=%q", a.jwtErr.Peek(), a.jwtSigState.Peek(), a.jwtOut.Peek())
	}
	hist := len(a.history)

	// 期望算法变化也自动重新验签：HS256 令牌切到 RS256 应报错但仍保留解码结果。
	a.jwtVerifyAlg.Set(jwtAlgIndex("RS256"))
	a.scheduleJWT()
	waitJWTAuto(t, done)
	if a.jwtErr.Peek() == "" || a.jwtSigState.Peek() != "" || a.jwtDecoded.Peek() == nil || a.jwtOut.Peek() != "" {
		t.Fatalf("auto verify algorithm change: err=%q sig=%q decoded=%v out=%q", a.jwtErr.Peek(), a.jwtSigState.Peek(), a.jwtDecoded.Peek() != nil, a.jwtOut.Peek())
	}
	if len(a.history) != hist {
		t.Fatalf("auto algorithm-change verify wrote history: %d -> %d", hist, len(a.history))
	}
	a.jwtVerifyAlg.Set(jwtAlgIndex("HS256"))
	a.scheduleJWT()
	waitJWTAuto(t, done)
	if a.jwtErr.Peek() != "" || a.jwtSigState.Peek() != "valid" {
		t.Fatalf("auto verify algorithm restore: err=%q sig=%q", a.jwtErr.Peek(), a.jwtSigState.Peek())
	}

	// 令牌变化：上次为验签且密钥非空，自动重新验签且不写历史。
	a.jwtIn.Set(token2)
	a.scheduleJWT()
	waitJWTAuto(t, done)
	if a.jwtSigState.Peek() != "valid" || a.jwtErr.Peek() != "" || !strings.Contains(a.jwtDecoded.Peek().PayloadJSON, `"two"`) {
		t.Fatalf("auto verify new token: sig=%q err=%q payload=%q", a.jwtSigState.Peek(), a.jwtErr.Peek(), a.jwtDecoded.Peek().PayloadJSON)
	}
	if len(a.history) != hist {
		t.Fatalf("auto verify wrote history: %d -> %d", hist, len(a.history))
	}

	// 密钥变化：自动验签为 invalid，仍保留已解码的 Header / Payload。
	a.jwtSecret.Set("wrong")
	a.scheduleJWT()
	waitJWTAuto(t, done)
	if a.jwtSigState.Peek() != "invalid" || a.jwtDecoded.Peek() == nil || !strings.Contains(a.jwtOut.Peek(), "签名校验失败") {
		t.Fatalf("auto verify wrong secret: sig=%q decoded=%v out=%q", a.jwtSigState.Peek(), a.jwtDecoded.Peek() != nil, a.jwtOut.Peek())
	}
	if len(a.history) != hist {
		t.Fatalf("auto wrong-secret verify wrote history: %d -> %d", hist, len(a.history))
	}

	// 密钥清空：回退仅解码。
	a.jwtSecret.Set("")
	a.scheduleJWT()
	waitJWTAuto(t, done)
	if a.jwtSigState.Peek() != "unverified" || a.lastJWT != "decode" || a.jwtMode.Peek() != "decode" || a.jwtDecoded.Peek() == nil {
		t.Fatalf("fallback decode when secret empty: sig=%q last=%q mode=%q", a.jwtSigState.Peek(), a.lastJWT, a.jwtMode.Peek())
	}
	if len(a.history) != hist {
		t.Fatalf("fallback decode wrote history: %d -> %d", hist, len(a.history))
	}

	// 回退后重新填写密钥不会自动验签，需用户再点「验签」。
	a.jwtSecret.Set("secret")
	a.scheduleJWT()
	waitJWTAuto(t, done)
	if a.jwtSigState.Peek() != "unverified" || a.lastJWT != "decode" {
		t.Fatalf("secret refill after fallback should stay decode: sig=%q last=%q", a.jwtSigState.Peek(), a.lastJWT)
	}
	a.runJWT("verify")
	if a.jwtSigState.Peek() != "valid" || a.jwtErr.Peek() != "" {
		t.Fatalf("explicit re-verify: sig=%q err=%q", a.jwtSigState.Peek(), a.jwtErr.Peek())
	}

	// 显式解码后，令牌变化应保持仅解码，即使密钥仍非空。
	a.runJWT("decode")
	a.jwtIn.Set(token1)
	a.scheduleJWT()
	waitJWTAuto(t, done)
	if a.jwtSigState.Peek() != "unverified" || a.lastJWT != "decode" {
		t.Fatalf("decode mode should not auto-verify: sig=%q last=%q", a.jwtSigState.Peek(), a.lastJWT)
	}
}

func TestJWTVerifyErrorKeepsDecodedPayload(t *testing.T) {
	a := newJWTTestApp()
	token, err := jwtx.Sign(`{"sub":"err"}`, "HS256", "secret")
	if err != nil {
		t.Fatalf("sign: %v", err)
	}
	a.jwtIn.Set(token)
	a.jwtSecret.Set("secret")
	a.jwtVerifyAlg.Set(jwtAlgIndex("RS256"))
	a.runJWT("verify")
	if a.jwtErr.Peek() == "" || a.jwtOut.Peek() != "" || a.jwtSigState.Peek() != "" {
		t.Fatalf("verify algorithm error state: err=%q out=%q sig=%q", a.jwtErr.Peek(), a.jwtOut.Peek(), a.jwtSigState.Peek())
	}
	if a.jwtDecoded.Peek() == nil || !strings.Contains(a.jwtDecoded.Peek().PayloadJSON, `"err"`) {
		t.Fatalf("decoded payload should remain visible on verify error: %+v", a.jwtDecoded.Peek())
	}
}

func TestJWTClearCancelsPendingAndOpenWithResets(t *testing.T) {
	oldHook := postUIHook
	done := make(chan struct{}, 4)
	postUIHook = func(fn func()) {
		fn()
		done <- struct{}{}
	}
	defer func() { postUIHook = oldHook }()

	a := newJWTTestApp()
	sample := i18n.T(i18n.ZhHans, "jwt.sample")
	a.jwtSecret.Set("secret")
	a.jwtIn.Set(sample)
	a.runJWT("decode")
	a.jwtIn.Set(sample + "pending")
	a.scheduleJWT()
	a.clearJWT()
	waitJWTAuto(t, done)
	if a.jwtIn.Peek() != "" || a.jwtOut.Peek() != "" || a.jwtErr.Peek() != "" || a.jwtStatus.Peek() != "" ||
		a.jwtSigState.Peek() != "" || a.jwtDecoded.Peek() != nil || a.jwtMode.Peek() != "" || a.lastJWT != "" || a.jwtAutoPaused.Peek() {
		t.Fatalf("clearJWT leaked state: in=%q out=%q err=%q outState=%q", a.jwtIn.Peek(), a.jwtOut.Peek(), a.jwtErr.Peek(), a.jwtOut.Peek())
	}
	if a.jwtSecret.Peek() != "secret" {
		t.Fatalf("clearJWT should preserve verification secret, got %q", a.jwtSecret.Peek())
	}

	token1, _ := jwtx.Sign(`{"sub":"old"}`, "HS256", "secret")
	token2, _ := jwtx.Sign(`{"sub":"new"}`, "HS256", "secret")
	b := NewApp("ux-test")
	b.jwtSecret.Set("secret")
	b.jwtIn.Set(token1)
	b.runJWT("verify")
	if b.jwtSigState.Peek() != "valid" {
		t.Fatal("setup verify failed")
	}
	b.openWith("jwt", token2)
	if b.selected.Peek() != "jwt" || b.lastJWT != "decode" || b.jwtMode.Peek() != "decode" || b.jwtSigState.Peek() != "unverified" {
		t.Fatalf("openWith jwt state: selected=%q last=%q mode=%q sig=%q", b.selected.Peek(), b.lastJWT, b.jwtMode.Peek(), b.jwtSigState.Peek())
	}
	if b.jwtDecoded.Peek() == nil || !strings.Contains(b.jwtDecoded.Peek().PayloadJSON, `"new"`) || b.jwtOut.Peek() == "" {
		t.Fatalf("openWith jwt decoded = %+v out=%q", b.jwtDecoded.Peek(), b.jwtOut.Peek())
	}
}
