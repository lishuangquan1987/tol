package ui

import (
	"strings"
	"testing"
	"time"

	mgo "github.com/egoist/mygo/ui"

	"github.com/lishuangquan1987/tol/internal/i18n"
)

const (
	testComposeYAML = "services:\n  web:\n    image: nginx:alpine\n    ports:\n      - \"8080:80\"\n    environment:\n      - APP_ENV=prod\n"
	testDockerRun   = "docker run -d --name web -p 8080:80 -e APP_ENV=prod nginx:alpine"
)

func newComposeTestApp() *App {
	return &App{
		lang:           mgo.NewSignal(i18n.ZhHans),
		compIn:         mgo.NewSignal(""),
		compOut:        mgo.NewSignal(""),
		compErr:        mgo.NewSignal(""),
		compDir:        mgo.NewSignal(""),
		compAutoPaused: mgo.NewSignal(false),
		historyRev:     mgo.NewSignal(0),
		suppressHis:    true,
	}
}

func waitCompose(t *testing.T, done <-chan struct{}, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		select {
		case <-done:
		case <-time.After(15 * time.Millisecond):
		}
	}
	t.Fatal("compose condition not reached within 2s")
}

func TestComposeAutoDetectBothDirectionsAndHistory(t *testing.T) {
	oldHook := postUIHook
	done := make(chan struct{}, 16)
	postUIHook = func(fn func()) {
		fn()
		done <- struct{}{}
	}
	defer func() { postUIHook = oldHook }()

	a := newComposeTestApp()
	a.suppressHis = false
	a.compIn.Set(testComposeYAML)
	a.scheduleCompose()
	waitCompose(t, done, func() bool { return a.compOut.Peek() != "" })
	if a.compDir.Peek() != "to_run" || a.compErr.Peek() != "" || len(a.history) != 0 {
		t.Fatalf("auto compose→run state: dir=%q err=%q hist=%d", a.compDir.Peek(), a.compErr.Peek(), len(a.history))
	}
	for _, want := range []string{"docker run", "--name web", "-p 8080:80", "nginx:alpine"} {
		if !strings.Contains(a.compOut.Peek(), want) {
			t.Errorf("compose→run output missing %q: %q", want, a.compOut.Peek())
		}
	}

	// 改为 docker run 输入：自动识别反方向（docker run → Compose），不写历史。
	a.compIn.Set(testDockerRun)
	a.scheduleCompose()
	waitCompose(t, done, func() bool { return a.compDir.Peek() == "from_run" && a.compOut.Peek() != "" })
	if a.compErr.Peek() != "" || len(a.history) != 0 {
		t.Fatalf("auto run→compose state: err=%q hist=%d", a.compErr.Peek(), len(a.history))
	}
	for _, want := range []string{"services:", "web:", "nginx:alpine", "8080:80"} {
		if !strings.Contains(a.compOut.Peek(), want) {
			t.Errorf("run→compose output missing %q: %q", want, a.compOut.Peek())
		}
	}

	// 显式方向按钮写一次历史；随后自动转换不追加历史。
	a.compIn.Set(testComposeYAML)
	a.runCompose("to_run")
	if a.compDir.Peek() != "to_run" || !strings.Contains(a.compOut.Peek(), "docker run") || len(a.history) != 1 {
		t.Fatalf("explicit compose: dir=%q hist=%d", a.compDir.Peek(), len(a.history))
	}
	a.compIn.Set(testDockerRun)
	a.scheduleCompose()
	waitCompose(t, done, func() bool { return a.compDir.Peek() == "from_run" && strings.Contains(a.compOut.Peek(), "services:") })
	if len(a.history) != 1 {
		t.Fatalf("auto compose after explicit wrote history: %d", len(a.history))
	}

	// 无法识别方向的文本：沿用上次方向报错并清旧结果；换成合法 docker run 自动恢复。
	a.compIn.Set("hello world")
	a.scheduleCompose()
	waitCompose(t, done, func() bool { return a.compErr.Peek() != "" })
	if a.compOut.Peek() != "" || a.compDir.Peek() != "from_run" || len(a.history) != 1 {
		t.Fatalf("invalid compose text: out=%q dir=%q err=%q", a.compOut.Peek(), a.compDir.Peek(), a.compErr.Peek())
	}
	a.compIn.Set("docker run --name again alpine echo hi")
	a.scheduleCompose()
	waitCompose(t, done, func() bool { return a.compErr.Peek() == "" && a.compDir.Peek() == "from_run" && a.compOut.Peek() != "" })
	if !strings.Contains(a.compOut.Peek(), "again:") || len(a.history) != 1 {
		t.Fatalf("compose error recovery: out=%q hist=%d", a.compOut.Peek(), len(a.history))
	}

	// 显式转换空输入：清理结果 / 错误 / 方向，不报错。
	a.compIn.Set("")
	a.runCompose("to_run")
	if a.compOut.Peek() != "" || a.compErr.Peek() != "" || a.compDir.Peek() != "" {
		t.Fatalf("explicit empty compose: out=%q err=%q dir=%q", a.compOut.Peek(), a.compErr.Peek(), a.compDir.Peek())
	}
}

func TestComposePauseClearApplyAndOpenWith(t *testing.T) {
	oldHook := postUIHook
	done := make(chan struct{}, 16)
	postUIHook = func(fn func()) {
		fn()
		done <- struct{}{}
	}
	defer func() { postUIHook = oldHook }()

	a := newComposeTestApp()
	a.compIn.Set(strings.Repeat("x", composeAutoMaxBytes+1))
	a.scheduleCompose()
	if !a.compAutoPaused.Peek() || a.compOut.Peek() != "" || a.compErr.Peek() != "" {
		t.Fatalf("large compose pause: paused=%v", a.compAutoPaused.Peek())
	}
	a.compIn.Set(testDockerRun)
	a.scheduleCompose()
	waitCompose(t, done, func() bool { return a.compOut.Peek() != "" })
	if a.compAutoPaused.Peek() || a.compDir.Peek() != "from_run" || a.compErr.Peek() != "" {
		t.Fatalf("compose resume: paused=%v dir=%q err=%q", a.compAutoPaused.Peek(), a.compDir.Peek(), a.compErr.Peek())
	}

	// 用作输入：回填结果、清空旧结果与方向（不自动反向转换）。
	oldOut := a.compOut.Peek()
	a.applyComposeResult()
	if a.compIn.Peek() != oldOut || a.compOut.Peek() != "" || a.compErr.Peek() != "" || a.compDir.Peek() != "" || a.lastCompOp != "" {
		t.Fatalf("apply compose result: in=%q out=%q dir=%q last=%q", a.compIn.Peek(), a.compOut.Peek(), a.compDir.Peek(), a.lastCompOp)
	}
	a.compIn.Set(testComposeYAML)
	a.scheduleCompose()
	waitCompose(t, done, func() bool { return a.compDir.Peek() == "to_run" && a.compOut.Peek() != "" })
	if !strings.Contains(a.compOut.Peek(), "docker run") || len(a.history) != 0 {
		t.Fatalf("compose after apply: out=%q hist=%d", a.compOut.Peek(), len(a.history))
	}

	// 清空取消待执行自动转换并复位输入 / 结果 / 错误 / 方向 / 暂停。
	a.compIn.Set(testDockerRun)
	a.scheduleCompose()
	a.clearCompose()
	time.Sleep(260 * time.Millisecond)
	if a.compIn.Peek() != "" || a.compOut.Peek() != "" || a.compErr.Peek() != "" || a.compDir.Peek() != "" || a.lastCompOp != "" || a.compAutoPaused.Peek() {
		t.Fatalf("clearCompose leaked state: in=%q out=%q dir=%q last=%q", a.compIn.Peek(), a.compOut.Peek(), a.compDir.Peek(), a.lastCompOp)
	}

	b := NewApp("ux-test")
	hist := len(b.history)
	b.openWith("compose", "  "+testDockerRun+"  ")
	if b.selected.Peek() != "compose" || b.compIn.Peek() != testDockerRun || b.compDir.Peek() != "from_run" || b.compErr.Peek() != "" {
		t.Fatalf("openWith compose run: selected=%q dir=%q err=%q", b.selected.Peek(), b.compDir.Peek(), b.compErr.Peek())
	}
	if !strings.Contains(b.compOut.Peek(), "services:") || !strings.Contains(b.compOut.Peek(), "web:") {
		t.Fatalf("openWith docker run output = %q", b.compOut.Peek())
	}
	if len(b.history) != hist {
		t.Fatalf("openWith docker run wrote history: %d -> %d", hist, len(b.history))
	}
	b.openWith("compose", testComposeYAML)
	if b.compDir.Peek() != "to_run" || !strings.Contains(b.compOut.Peek(), "docker run") || len(b.history) != hist {
		t.Fatalf("openWith compose yaml: dir=%q out=%q hist=%d->%d", b.compDir.Peek(), b.compOut.Peek(), hist, len(b.history))
	}
}
