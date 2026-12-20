package ui

import (
	"fmt"
	"testing"
	"time"

	mgo "github.com/egoist/mygo/ui"

	"github.com/lishuangquan1987/tol/internal/i18n"
	"github.com/lishuangquan1987/tol/internal/platform"
	"github.com/lishuangquan1987/tol/internal/tools/hashx"
	"github.com/lishuangquan1987/tol/internal/tools/imgx"
	"github.com/lishuangquan1987/tol/internal/tools/jwtx"
	"github.com/lishuangquan1987/tol/internal/tools/recipe"
)

func TestRefreshPasswordTextsKeepsPassword(t *testing.T) {
	pw := "Abcdef123456!@#"
	out := mgo.NewSignal(pw)
	score := mgo.NewSignal("strength.empty")
	errSig := mgo.NewSignal("")
	a := &App{
		lang:    mgo.NewSignal(i18n.En),
		pwOut:   out,
		pwScore: score,
		pwErr:   errSig,
	}
	a.refreshPasswordTexts()
	if out.Peek() != pw {
		t.Fatalf("language refresh regenerated password: got %q want %q", out.Peek(), pw)
	}
	_, wantScore := hashx.Strength(pw)
	if score.Peek() != wantScore {
		t.Fatalf("score key = %q, want %q", score.Peek(), wantScore)
	}
	// 密码生成错误按新语言重译
	a2 := &App{
		lang:     mgo.NewSignal(i18n.En),
		pwOut:    mgo.NewSignal(""),
		pwScore:  mgo.NewSignal(""),
		pwErr:    mgo.NewSignal(""),
		pwErrRaw: i18n.E("err.hashx.no_charset"),
	}
	a2.refreshPasswordTexts()
	if got, want := a2.pwErr.Peek(), i18n.T(i18n.En, "err.hashx.no_charset"); got != want {
		t.Fatalf("pwErr = %q, want %q", got, want)
	}
}

func TestJWTHistoryNotRecordedAndOldEntriesPurged(t *testing.T) {
	token := "eyJhbGciOiJIUzI1NiJ9.eyJzdWIiOiIxIn0.signature"
	if _, ok := newHistoryItem("jwt", token, time.Unix(1, 0)); ok {
		t.Fatal("JWT must not be recorded in history")
	}
	if historyAllowed("jwt") || !historyAllowed("json") {
		t.Fatal("historyAllowed mismatch")
	}
	raw := `[{"tool_id":"jwt","preview":"` + token + `","text":"` + token + `","at":1},` +
		`{"tool_id":"json","preview":"{\"a\":1}","text":"{\"a\":1}","at":2}]`
	items, dropped := decodeHistory(raw)
	if !dropped || len(items) != 1 || items[0].ToolID != "json" {
		t.Fatalf("decodeHistory = %+v dropped=%v", items, dropped)
	}
	if items[0].Text != `{"a":1}` {
		t.Fatalf("remaining item text = %q", items[0].Text)
	}
}

func TestPlatformErrorsLocalizedInUI(t *testing.T) {
	a := &App{lang: mgo.NewSignal(i18n.En)}
	cases := []struct {
		err error
		key string
	}{
		{platform.ErrUnsupported, "err.platform.unsupported"},
		{fmt.Errorf("wrapped: %w", platform.ErrCaptureTimeout), "err.platform.capture_timeout"},
		{i18n.E("err.platform.file_too_large", 64), "err.platform.file_too_large"},
	}
	for _, c := range cases {
		want := i18n.T(i18n.En, c.key)
		if c.key == "err.platform.file_too_large" {
			want = i18n.T(i18n.En, c.key, 64)
		}
		if got := a.errText(c.err); got != want {
			t.Errorf("errText(%v) = %q, want %q", c.err, got, want)
		}
	}
}

func TestAddRecipeStepRespectsLimit(t *testing.T) {
	a := &App{
		lang:        mgo.NewSignal(i18n.ZhHans),
		recipeErr:   mgo.NewSignal(""),
		recipeSteps: make([]recipeStepState, recipe.MaxSteps),
		recipeRev:   mgo.NewSignal(0),
	}
	a.addRecipeStep("text_trim")
	if len(a.recipeSteps) != recipe.MaxSteps {
		t.Fatalf("steps = %d, want %d", len(a.recipeSteps), recipe.MaxSteps)
	}
	if got, want := a.recipeErr.Peek(), "err.recipe.too_many_steps"; got != want {
		t.Fatalf("recipeErr key = %q, want %q", got, want)
	}
	if got, want := i18n.T(i18n.ZhHans, a.recipeErr.Peek(), a.recipeErrArgs...), i18n.T(i18n.ZhHans, "err.recipe.too_many_steps", recipe.MaxSteps); got != want {
		t.Fatalf("recipeErr text = %q, want %q", got, want)
	}
}

func TestImageResultMetaUsesActualOutputFormat(t *testing.T) {
	// GIF 输入“保持原格式”时 imgx 实际输出 PNG，扩展名应为 .png
	format, ext := imageResultMeta(imgx.ImageInfo{Format: "png"}, nil, "", "anim.gif")
	if format != "PNG" || ext != ".png" {
		t.Fatalf("gif keep -> %s %s, want PNG .png", format, ext)
	}
	format, ext = imageResultMeta(imgx.ImageInfo{Format: "jpeg"}, nil, "jpeg", "photo.png")
	if format != "JPEG" || ext != ".jpg" {
		t.Fatalf("jpeg -> %s %s, want JPEG .jpg", format, ext)
	}
	// info 读取失败时按选项 / 源文件推断
	format, ext = imageResultMeta(imgx.ImageInfo{}, fmt.Errorf("bad"), "", "photo.JPG")
	if format != "JPEG" || ext != ".jpg" {
		t.Fatalf("fallback jpg -> %s %s", format, ext)
	}
	format, ext = imageResultMeta(imgx.ImageInfo{}, fmt.Errorf("bad"), "jpeg", "a.png")
	if format != "JPEG" || ext != ".jpg" {
		t.Fatalf("fallback opt jpeg -> %s %s", format, ext)
	}
}

func TestJWTAlgAtAndKeygenSyncsVerifyAlg(t *testing.T) {
	if got := jwtAlgAt(mgo.NewSignal(0)); got != jwtx.Algs[0] {
		t.Fatalf("index 0 -> %q, want %q", got, jwtx.Algs[0])
	}
	if got := jwtAlgAt(mgo.NewSignal(999)); got != jwtx.Algs[0] {
		t.Fatalf("out-of-range index -> %q, want %q", got, jwtx.Algs[0])
	}
	idx := -1
	for i, alg := range jwtx.Algs {
		if alg == jwtx.AlgES256 {
			idx = i
			break
		}
	}
	a := &App{
		lang:          mgo.NewSignal(i18n.ZhHans),
		jwtAlg:        mgo.NewSignal(idx),
		jwtVerifyAlg:  mgo.NewSignal(0),
		jwtPriv:       mgo.NewSignal(""),
		jwtSecret:     mgo.NewSignal(""),
		jwtKeyOut:     mgo.NewSignal(""),
		jwtSignErr:    mgo.NewSignal(""),
		jwtSignErrRaw: nil,
	}
	a.runJWTKeygen()
	if a.jwtSignErr.Peek() != "" {
		t.Fatalf("keygen error: %s", a.jwtSignErr.Peek())
	}
	if a.jwtVerifyAlg.Peek() != idx {
		t.Fatalf("verify alg index = %d, want %d", a.jwtVerifyAlg.Peek(), idx)
	}
	if a.jwtSecret.Peek() == "" || a.jwtPriv.Peek() == "" || a.jwtKeyOut.Peek() == "" {
		t.Fatal("keygen should fill secret, private key and key output")
	}
}
