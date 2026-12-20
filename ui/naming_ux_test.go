package ui

import (
	"strings"
	"testing"
	"time"

	mgo "github.com/egoist/mygo/ui"

	"github.com/lishuangquan1987/tol/internal/i18n"
)

func newNamingTestApp() *App {
	return &App{
		lang:           mgo.NewSignal(i18n.ZhHans),
		nameIn:         mgo.NewSignal(""),
		nameOut:        mgo.NewSignal(""),
		nameErr:        mgo.NewSignal(""),
		nameResults:    mgo.NewSignal[*[]namingResult](nil),
		nameAutoPaused: mgo.NewSignal(false),
		historyRev:     mgo.NewSignal(0),
		suppressHis:    true,
	}
}

func waitNamingAuto(t *testing.T, done <-chan struct{}) {
	t.Helper()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("scheduled naming conversion did not execute within 2s")
	}
}

func namingResultsOf(a *App) []namingResult {
	if p := a.nameResults.Peek(); p != nil {
		return *p
	}
	return nil
}

func namingValue(results []namingResult, style string) string {
	for _, r := range results {
		if r.Style == style {
			return r.Value
		}
	}
	return ""
}

func TestNamingAutoListsAllStylesAndHistory(t *testing.T) {
	oldHook := postUIHook
	done := make(chan struct{}, 8)
	postUIHook = func(fn func()) {
		fn()
		done <- struct{}{}
	}
	defer func() { postUIHook = oldHook }()

	a := newNamingTestApp()
	a.suppressHis = false
	a.nameIn.Set("user_profile_image")
	a.scheduleNaming()
	waitNamingAuto(t, done)
	results := namingResultsOf(a)
	if len(results) != 6 {
		t.Fatalf("expected 6 naming styles, got %d: %+v", len(results), results)
	}
	want := map[string]string{
		"snake":  "user_profile_image",
		"camel":  "userProfileImage",
		"pascal": "UserProfileImage",
		"kebab":  "user-profile-image",
		"const":  "USER_PROFILE_IMAGE",
		"dot":    "user.profile.image",
	}
	for style, value := range want {
		if got := namingValue(results, style); got != value {
			t.Errorf("%s = %q, want %q", style, got, value)
		}
	}
	for _, line := range []string{"snake_case: user_profile_image", "camelCase: userProfileImage", "PascalCase: UserProfileImage", "kebab-case: user-profile-image", "CONSTANT_CASE: USER_PROFILE_IMAGE", "dot.case: user.profile.image"} {
		if !strings.Contains(a.nameOut.Peek(), line) {
			t.Errorf("combined naming report missing %q: %q", line, a.nameOut.Peek())
		}
	}
	if a.nameErr.Peek() != "" || len(a.history) != 0 {
		t.Fatalf("auto naming state: err=%q hist=%d", a.nameErr.Peek(), len(a.history))
	}

	// 驼峰与缩写边界：输入变化后自动重算六种结果，不写历史。
	a.nameIn.Set("HTTPServer get2-id")
	a.scheduleNaming()
	waitNamingAuto(t, done)
	results = namingResultsOf(a)
	if namingValue(results, "snake") != "http_server_get2_id" || namingValue(results, "camel") != "httpServerGet2Id" || namingValue(results, "pascal") != "HttpServerGet2Id" || namingValue(results, "const") != "HTTP_SERVER_GET2_ID" {
		t.Fatalf("auto rerun naming = %+v", results)
	}
	if len(a.history) != 0 {
		t.Fatalf("auto naming rerun wrote history: %d", len(a.history))
	}

	// 显式转换写一次历史；随后自动重算不追加。
	a.nameIn.Set("helloWorld")
	a.runNaming()
	if len(namingResultsOf(a)) != 6 || namingValue(namingResultsOf(a), "snake") != "hello_world" || len(a.history) != 1 {
		t.Fatalf("explicit naming: results=%+v hist=%d", namingResultsOf(a), len(a.history))
	}
	a.nameIn.Set("foo bar")
	a.scheduleNaming()
	waitNamingAuto(t, done)
	if namingValue(namingResultsOf(a), "snake") != "foo_bar" || len(a.history) != 1 {
		t.Fatalf("auto naming after explicit: snake=%q hist=%d", namingValue(namingResultsOf(a), "snake"), len(a.history))
	}

	// 只有分隔符的输入给出错误并清旧结果；改为有效输入后自动恢复。
	a.nameIn.Set("___")
	a.scheduleNaming()
	waitNamingAuto(t, done)
	if a.nameErr.Peek() == "" || len(namingResultsOf(a)) != 0 || a.nameOut.Peek() != "" {
		t.Fatalf("invalid naming input: err=%q results=%v out=%q", a.nameErr.Peek(), namingResultsOf(a), a.nameOut.Peek())
	}
	a.nameIn.Set("ok")
	a.scheduleNaming()
	waitNamingAuto(t, done)
	if a.nameErr.Peek() != "" || namingValue(namingResultsOf(a), "pascal") != "Ok" {
		t.Fatalf("naming recovery: err=%q results=%+v", a.nameErr.Peek(), namingResultsOf(a))
	}
}

func TestNamingPauseClearAndOpenWith(t *testing.T) {
	oldHook := postUIHook
	done := make(chan struct{}, 5)
	postUIHook = func(fn func()) {
		fn()
		done <- struct{}{}
	}
	defer func() { postUIHook = oldHook }()

	a := newNamingTestApp()
	a.nameIn.Set(strings.Repeat("a", namingAutoMaxBytes+1))
	a.scheduleNaming()
	if !a.nameAutoPaused.Peek() || namingResultsOf(a) != nil || a.nameOut.Peek() != "" || a.nameErr.Peek() != "" {
		t.Fatalf("large naming pause: paused=%v", a.nameAutoPaused.Peek())
	}
	a.nameIn.Set("user name")
	a.scheduleNaming()
	waitNamingAuto(t, done)
	if a.nameAutoPaused.Peek() || namingValue(namingResultsOf(a), "kebab") != "user-name" || a.nameErr.Peek() != "" {
		t.Fatalf("naming resume: paused=%v results=%+v", a.nameAutoPaused.Peek(), namingResultsOf(a))
	}

	a.nameIn.Set("pending")
	a.scheduleNaming()
	a.clearNaming()
	waitNamingAuto(t, done)
	if a.nameIn.Peek() != "" || a.nameOut.Peek() != "" || a.nameErr.Peek() != "" || namingResultsOf(a) != nil || a.nameAutoPaused.Peek() {
		t.Fatalf("clearNaming leaked state: in=%q out=%q results=%v", a.nameIn.Peek(), a.nameOut.Peek(), namingResultsOf(a))
	}

	b := NewApp("ux-test")
	b.nameIn.Set("oldValue")
	b.runNaming()
	hist := len(b.history)
	b.openWith("naming", "samurai sword")
	if b.selected.Peek() != "naming" || b.nameErr.Peek() != "" || len(namingResultsOf(b)) != 6 {
		t.Fatalf("openWith naming: selected=%q err=%q results=%+v", b.selected.Peek(), b.nameErr.Peek(), namingResultsOf(b))
	}
	if namingValue(namingResultsOf(b), "snake") != "samurai_sword" || namingValue(namingResultsOf(b), "pascal") != "SamuraiSword" || b.nameOut.Peek() == "" {
		t.Fatalf("openWith naming results = %+v", namingResultsOf(b))
	}
	if len(b.history) != hist {
		t.Fatalf("openWith naming should not add history: %d -> %d", hist, len(b.history))
	}
}
