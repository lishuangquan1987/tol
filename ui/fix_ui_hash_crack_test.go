package ui

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/lishuangquan1987/tol/internal/i18n"
	"github.com/lishuangquan1987/tol/internal/platform"
	"github.com/lishuangquan1987/tol/internal/tools/hashx"
)

const (
	testMD5Password = "5f4dcc3b5aa765d61d8327deb882cf99"
	testMD5Hello    = "5d41402abc4b2a76b9719d911017c592"
)

func newCrackTestApp(lang i18n.Lang) *App {
	a := NewApp("ux-test")
	a.lang.Set(lang)
	a.suppressHis = true
	return a
}

func waitCrackStart(t *testing.T, started <-chan struct{}) {
	t.Helper()
	select {
	case <-started:
	case <-time.After(4 * time.Second):
		t.Fatal("crack stub did not start within 4s")
	}
}

func waitCrackCallback(t *testing.T, callbacks <-chan func()) func() {
	t.Helper()
	select {
	case cb := <-callbacks:
		return cb
	case <-time.After(4 * time.Second):
		t.Fatal("crack postUI callback did not arrive within 4s")
		return nil
	}
}

// TestCrackInputChangeAndClearInvalidateInFlight 覆盖 MD5 反查的异步竞态：
//   - 修改输入后，旧查询的迟到命中不能覆盖新输入；
//   - 清空反查输入立即作废在途查询；回调到家前保持 running/aborting（界面不假装
//     可操作），旧结果不能“复活”。
func TestCrackInputChangeAndClearInvalidateInFlight(t *testing.T) {
	oldHook := postUIHook
	oldLocal := crackLocalAPI
	defer func() {
		postUIHook = oldHook
		crackLocalAPI = oldLocal
	}()

	queue := make(chan func(), 8)
	postUIHook = func(fn func()) { queue <- fn }

	started := make(chan struct{}, 2)
	release := make(chan struct{})
	crackLocalAPI = func(ctx context.Context, raw string, modes []hashx.CrackMode) (string, hashx.CrackStatus, error) {
		started <- struct{}{}
		<-release
		return "password", hashx.CrackFound, nil
	}

	a := newCrackTestApp(i18n.ZhHans)
	a.crackIn.Set(testMD5Password)
	a.runCrack()
	waitCrackStart(t, started)
	if !a.crackRunning.Peek() {
		t.Fatal("runCrack should mark crackRunning=true")
	}

	// 用户改成另一个哈希（通过控件 OnChange 入口）：旧命中必须被丢弃；旧回调未到前
	// 保持 running/aborting，不让按钮变成看起来可点却被 busy 吞掉。
	a.crackIn.Set(testMD5Hello)
	a.onCrackInputChanged()
	if !a.crackRunning.Peek() || !a.crackAbortingSignal().Peek() || a.crackOut.Peek() != "" || a.crackErr.Peek() != "" {
		t.Fatalf("input change should keep running/aborting until callback: running=%v aborting=%v out=%q err=%q", a.crackRunning.Peek(), a.crackAbortingSignal().Peek(), a.crackOut.Peek(), a.crackErr.Peek())
	}
	close(release)
	cb := waitCrackCallback(t, queue)
	cb()
	if a.crackOut.Peek() != "" || a.crackErr.Peek() != "" || a.crackRunning.Peek() {
		t.Fatalf("stale crack result resurrected after input change: out=%q err=%q running=%v", a.crackOut.Peek(), a.crackErr.Peek(), a.crackRunning.Peek())
	}
	if a.crackIn.Peek() != testMD5Hello {
		t.Fatalf("input changed by stale callback: %q", a.crackIn.Peek())
	}

	// 清空：在途查询的迟到结果不能写回；回调前保持 running/aborting，随后统一清掉。
	started2 := make(chan struct{}, 1)
	release2 := make(chan struct{})
	crackLocalAPI = func(ctx context.Context, raw string, modes []hashx.CrackMode) (string, hashx.CrackStatus, error) {
		started2 <- struct{}{}
		<-release2
		return "password", hashx.CrackFound, nil
	}
	a.crackIn.Set(testMD5Password)
	a.runCrack()
	waitCrackStart(t, started2)
	if !a.crackRunning.Peek() {
		t.Fatal("second runCrack should mark running")
	}
	a.clearCrack()
	if a.crackIn.Peek() != "" || !a.crackRunning.Peek() || !a.crackAbortingSignal().Peek() || a.crackOut.Peek() != "" || a.crackErr.Peek() != "" {
		t.Fatalf("clearCrack state during callback wait: in=%q running=%v aborting=%v out=%q err=%q", a.crackIn.Peek(), a.crackRunning.Peek(), a.crackAbortingSignal().Peek(), a.crackOut.Peek(), a.crackErr.Peek())
	}
	close(release2)
	cb = waitCrackCallback(t, queue)
	cb()
	if a.crackIn.Peek() != "" || a.crackOut.Peek() != "" || a.crackErr.Peek() != "" || a.crackRunning.Peek() {
		t.Fatalf("cleared crack resurrected by late callback: in=%q out=%q err=%q running=%v", a.crackIn.Peek(), a.crackOut.Peek(), a.crackErr.Peek(), a.crackRunning.Peek())
	}
}

// TestCrackAsyncResultsRenderInCurrentLanguage 覆盖反查结果 / 错误的结构化保存与
// 当前语言渲染：在途查询期间切换语言，返回后必须用新语言；切回后 refreshOutputs
// 只重译、不重新查询。
func TestCrackAsyncResultsRenderInCurrentLanguage(t *testing.T) {
	oldHook := postUIHook
	oldLocal := crackLocalAPI
	oldOnline := crackOnlineAPI
	defer func() {
		postUIHook = oldHook
		crackLocalAPI = oldLocal
		crackOnlineAPI = oldOnline
	}()

	queue := make(chan func(), 16)
	postUIHook = func(fn func()) { queue <- fn }

	t.Run("local-found-switch-language-before-delivery", func(t *testing.T) {
		started := make(chan struct{}, 1)
		release := make(chan struct{})
		calls := 0
		crackLocalAPI = func(ctx context.Context, raw string, modes []hashx.CrackMode) (string, hashx.CrackStatus, error) {
			calls++
			started <- struct{}{}
			<-release
			return "password", hashx.CrackFound, nil
		}
		a := newCrackTestApp(i18n.ZhHans)
		a.crackIn.Set(testMD5Password)
		a.runCrack()
		waitCrackStart(t, started)

		// 在途时切到英文：不取消查询，但结果必须按当前（英文）语言渲染。
		a.lang.Set(i18n.En)
		a.refreshOutputs()
		if !a.crackRunning.Peek() || a.crackOut.Peek() != "" || a.crackErr.Peek() != "" {
			t.Fatalf("language switch while running: running=%v out=%q err=%q", a.crackRunning.Peek(), a.crackOut.Peek(), a.crackErr.Peek())
		}
		close(release)
		cb := waitCrackCallback(t, queue)
		cb()
		wantEn := i18n.T(i18n.En, "hash.crack_found", "password")
		if a.crackRunning.Peek() || a.crackOut.Peek() != wantEn || a.crackErr.Peek() != "" {
			t.Fatalf("crack result not rendered in current language: running=%v out=%q want=%q err=%q", a.crackRunning.Peek(), a.crackOut.Peek(), wantEn, a.crackErr.Peek())
		}
		if strings.Contains(a.crackOut.Peek(), "命中") {
			t.Fatalf("crack result leaked old-language text: %q", a.crackOut.Peek())
		}

		// 切回中文：只重译，不重新查询。
		a.lang.Set(i18n.ZhHans)
		a.refreshOutputs()
		wantZh := i18n.T(i18n.ZhHans, "hash.crack_found", "password")
		if a.crackOut.Peek() != wantZh || calls != 1 || a.crackRunning.Peek() {
			t.Fatalf("crack zh refresh: out=%q want=%q calls=%d running=%v", a.crackOut.Peek(), wantZh, calls, a.crackRunning.Peek())
		}
		if !strings.Contains(a.crackOut.Peek(), "命中") {
			t.Fatalf("crack zh output = %q", a.crackOut.Peek())
		}
	})

	t.Run("budget-error-rerender-without-rerun", func(t *testing.T) {
		started := make(chan struct{}, 1)
		release := make(chan struct{})
		calls := 0
		crackLocalAPI = func(ctx context.Context, raw string, modes []hashx.CrackMode) (string, hashx.CrackStatus, error) {
			calls++
			started <- struct{}{}
			<-release
			return "", hashx.CrackBudget, nil
		}
		a := newCrackTestApp(i18n.En)
		a.crackIn.Set(testMD5Password)
		a.runCrack()
		waitCrackStart(t, started)
		close(release)
		cb := waitCrackCallback(t, queue)
		cb()
		wantEn := i18n.T(i18n.En, "hash.crack_budget")
		if a.crackOut.Peek() != "" || a.crackErr.Peek() != wantEn || a.crackRunning.Peek() {
			t.Fatalf("budget state en: out=%q err=%q want=%q running=%v", a.crackOut.Peek(), a.crackErr.Peek(), wantEn, a.crackRunning.Peek())
		}
		a.lang.Set(i18n.ZhHans)
		a.refreshOutputs()
		wantZh := i18n.T(i18n.ZhHans, "hash.crack_budget")
		if a.crackErr.Peek() != wantZh || calls != 1 || a.crackOut.Peek() != "" {
			t.Fatalf("budget zh refresh: err=%q want=%q calls=%d out=%q", a.crackErr.Peek(), wantZh, calls, a.crackOut.Peek())
		}
	})

	t.Run("online-error-relocalizes", func(t *testing.T) {
		started := make(chan struct{}, 1)
		release := make(chan struct{})
		crackOnlineAPI = func(raw, key string) ([]platform.MD5Result, error) {
			started <- struct{}{}
			<-release
			return nil, i18n.E("err.hashx.crack_online_none")
		}
		a := newCrackTestApp(i18n.ZhHans)
		a.crackIn.Set(testMD5Password)
		a.runCrackOnline()
		waitCrackStart(t, started)
		a.lang.Set(i18n.En)
		a.refreshOutputs()
		close(release)
		cb := waitCrackCallback(t, queue)
		cb()
		wantEn := i18n.T(i18n.En, "err.hashx.crack_online_none")
		if a.crackErr.Peek() != wantEn || a.crackErrRaw == nil || a.crackOut.Peek() != "" || a.crackRunning.Peek() {
			t.Fatalf("online error en: err=%q want=%q raw=%v out=%q running=%v", a.crackErr.Peek(), wantEn, a.crackErrRaw, a.crackOut.Peek(), a.crackRunning.Peek())
		}
		a.lang.Set(i18n.ZhHans)
		a.refreshOutputs()
		if got, want := a.crackErr.Peek(), i18n.T(i18n.ZhHans, "err.hashx.crack_online_none"); got != want {
			t.Fatalf("online error zh refresh: got=%q want=%q", got, want)
		}
	})

	t.Run("online-stale-after-clear", func(t *testing.T) {
		started := make(chan struct{}, 1)
		release := make(chan struct{})
		crackOnlineAPI = func(raw, key string) ([]platform.MD5Result, error) {
			started <- struct{}{}
			<-release
			return []platform.MD5Result{{Plaintext: "password", Provider: "stub", Found: true}}, nil
		}
		a := newCrackTestApp(i18n.ZhHans)
		a.crackIn.Set(testMD5Password)
		a.runCrackOnline()
		waitCrackStart(t, started)
		a.clearCrack()
		if !a.crackRunning.Peek() || !a.crackAbortingSignal().Peek() {
			t.Fatal("clearCrack during online lookup should keep running/aborting until callback")
		}
		close(release)
		cb := waitCrackCallback(t, queue)
		cb()
		if a.crackOut.Peek() != "" || a.crackErr.Peek() != "" || a.crackRunning.Peek() || a.crackIn.Peek() != "" {
			t.Fatalf("stale online result resurrected after clear: out=%q err=%q running=%v in=%q", a.crackOut.Peek(), a.crackErr.Peek(), a.crackRunning.Peek(), a.crackIn.Peek())
		}
	})
}

// TestCrackEmptyAndNoteFoundErrorsRelocalize 覆盖显式空输入错误与未命中错误都保留
// 可重译状态；切换语言后 refreshOutputs 用当前语言重建。
func TestCrackEmptyAndNotFoundErrorsRelocalize(t *testing.T) {
	oldHook := postUIHook
	oldLocal := crackLocalAPI
	defer func() {
		postUIHook = oldHook
		crackLocalAPI = oldLocal
	}()

	a := newCrackTestApp(i18n.ZhHans)

	// 显式查询空输入：错误可重译。
	a.crackIn.Set("")
	a.runCrack()
	zhEmpty := a.crackErr.Peek()
	if zhEmpty == "" || zhEmpty != i18n.T(i18n.ZhHans, "err.hashx.crack_empty") || a.crackErrRaw == nil || a.crackRunning.Peek() {
		t.Fatalf("empty crack setup: err=%q raw=%v running=%v", zhEmpty, a.crackErrRaw, a.crackRunning.Peek())
	}
	a.lang.Set(i18n.En)
	a.refreshOutputs()
	enEmpty := a.crackErr.Peek()
	if enEmpty == zhEmpty || enEmpty != i18n.T(i18n.En, "err.hashx.crack_empty") || strings.Contains(enEmpty, "请输入") {
		t.Fatalf("empty crack error not re-localized: zh=%q en=%q", zhEmpty, enEmpty)
	}

	// 未命中：保留结构化状态，切语言只重译。
	queue := make(chan func(), 4)
	postUIHook = func(fn func()) { queue <- fn }
	crackLocalAPI = func(ctx context.Context, raw string, modes []hashx.CrackMode) (string, hashx.CrackStatus, error) {
		return "", hashx.CrackNotFound, nil
	}
	a.lang.Set(i18n.ZhHans)
	a.crackIn.Set(testMD5Password)
	a.runCrack()
	cb := waitCrackCallback(t, queue)
	cb()
	zhNF := a.crackErr.Peek()
	if zhNF != i18n.T(i18n.ZhHans, "hash.crack_not_found") || a.crackErrRaw != nil || a.crackOut.Peek() != "" || a.crackRunning.Peek() {
		t.Fatalf("not-found setup: err=%q raw=%v out=%q running=%v", zhNF, a.crackErrRaw, a.crackOut.Peek(), a.crackRunning.Peek())
	}
	a.lang.Set(i18n.En)
	a.refreshOutputs()
	enNF := a.crackErr.Peek()
	if enNF == zhNF || enNF != i18n.T(i18n.En, "hash.crack_not_found") || strings.Contains(enNF, "未命中") {
		t.Fatalf("not-found error not re-localized: zh=%q en=%q", zhNF, enNF)
	}
	a.lang.Set(i18n.ZhHans)
	a.refreshOutputs()
	if a.crackErr.Peek() != zhNF {
		t.Fatalf("not-found error zh roundtrip = %q, want %q", a.crackErr.Peek(), zhNF)
	}
}

func TestCrackInvalidLocalHashShowsFormatError(t *testing.T) {
	oldLocal := crackLocalAPI
	defer func() { crackLocalAPI = oldLocal }()
	called := false
	crackLocalAPI = func(ctx context.Context, raw string, modes []hashx.CrackMode) (string, hashx.CrackStatus, error) {
		called = true
		return "", hashx.CrackNotFound, nil
	}
	a := newCrackTestApp(i18n.ZhHans)
	a.crackIn.Set("abc")
	a.runCrack()
	if called {
		t.Fatal("malformed hash must be rejected before starting a crack")
	}
	if a.crackErrRaw == nil || a.crackRunning.Peek() || a.crackOut.Peek() != "" {
		t.Fatalf("invalid hash state: raw=%v running=%v out=%q", a.crackErrRaw, a.crackRunning.Peek(), a.crackOut.Peek())
	}
	zh := a.crackErr.Peek()
	wantZh := i18n.T(i18n.ZhHans, "err.hashx.crack_len", len("abc"))
	if zh != wantZh {
		t.Fatalf("zh invalid-hash error = %q, want %q", zh, wantZh)
	}
	a.lang.Set(i18n.En)
	a.refreshOutputs()
	en := a.crackErr.Peek()
	wantEn := i18n.T(i18n.En, "err.hashx.crack_len", len("abc"))
	if en == zh || en != wantEn {
		t.Fatalf("invalid-hash error not re-localized: zh=%q en=%q want=%q", zh, en, wantEn)
	}
}

// TestCrackSingleFlightBusyBlocksOverlappingRuns 覆盖单飞守卫与本地 context 取消：
// 输入变化后 crackRunning 立即复位，但旧 goroutine 未结束（回调尚未执行）时，
// 再次点本地 / 在线反查都不能进入 API 叠加第二轮；旧回调执行后解除 busy，才允许
// 新查询。同时验证输入变化会取消本地计算的 context。
func TestCrackSingleFlightBusyBlocksOverlappingRuns(t *testing.T) {
	oldHook := postUIHook
	oldLocal := crackLocalAPI
	oldOnline := crackOnlineAPI
	defer func() {
		postUIHook = oldHook
		crackLocalAPI = oldLocal
		crackOnlineAPI = oldOnline
	}()

	queue := make(chan func(), 8)
	postUIHook = func(fn func()) { queue <- fn }

	started := make(chan struct{}, 1)
	release := make(chan struct{})
	localCalls := 0
	crackLocalAPI = func(ctx context.Context, raw string, modes []hashx.CrackMode) (string, hashx.CrackStatus, error) {
		localCalls++
		started <- struct{}{}
		select {
		case <-ctx.Done():
			// 输入变化时 invalidateCrack 取消 context，旧任务及时退出。
			return "", hashx.CrackBudget, nil
		case <-release:
			return "password", hashx.CrackFound, nil
		}
	}
	onlineCalls := 0
	crackOnlineAPI = func(raw, key string) ([]platform.MD5Result, error) {
		onlineCalls++
		return nil, i18n.E("err.hashx.crack_online_none")
	}

	a := newCrackTestApp(i18n.ZhHans)
	a.crackIn.Set(testMD5Password)
	a.runCrack()
	waitCrackStart(t, started)
	if localCalls != 1 || !a.crackBusy {
		t.Fatalf("first run setup: calls=%d busy=%v", localCalls, a.crackBusy)
	}

	// 输入变化：context 被取消，在旧回调回到主线程前保持 running + aborting，避免
	// 界面变得可点但被 busy 静默吞掉；回调到家后统一清理。
	a.crackIn.Set(testMD5Hello)
	a.onCrackInputChanged()
	if !a.crackRunning.Peek() || !a.crackAbortingSignal().Peek() {
		t.Fatalf("input change during in-flight lookup should keep running/aborting: running=%v aborting=%v", a.crackRunning.Peek(), a.crackAbortingSignal().Peek())
	}
	cb := waitCrackCallback(t, queue) // 旧任务因 ctx 取消完成并排队 postUI 回调
	if !a.crackBusy {
		t.Fatal("crackBusy must stay true until the stale callback is delivered")
	}

	// 旧回调尚未解除 busy 时再次点本地 / 在线反查：不得进入 API 叠加第二轮。
	a.runCrack()
	a.runCrackOnline()
	if localCalls != 1 || onlineCalls != 0 {
		t.Fatalf("overlapping runs entered API while old task in flight: local=%d online=%d", localCalls, onlineCalls)
	}

	// 执行迟到的旧回调：清 busy、丢弃过期结果。
	cb()
	if a.crackBusy || a.crackRunning.Peek() || a.crackOut.Peek() != "" || a.crackErr.Peek() != "" {
		t.Fatalf("stale callback state: busy=%v running=%v out=%q err=%q", a.crackBusy, a.crackRunning.Peek(), a.crackOut.Peek(), a.crackErr.Peek())
	}

	// busy 解除后新查询才真正进入 API；返回结果按当前语言渲染。
	crackLocalAPI = func(ctx context.Context, raw string, modes []hashx.CrackMode) (string, hashx.CrackStatus, error) {
		localCalls++
		return "password", hashx.CrackFound, nil
	}
	a.crackIn.Set(testMD5Hello)
	a.runCrack()
	cb = waitCrackCallback(t, queue)
	cb()
	want := i18n.T(i18n.ZhHans, "hash.crack_found", "password")
	if localCalls != 2 || a.crackOut.Peek() != want || a.crackErr.Peek() != "" || a.crackBusy || a.crackRunning.Peek() {
		t.Fatalf("second run after busy cleared: calls=%d out=%q want=%q err=%q busy=%v running=%v", localCalls, a.crackOut.Peek(), want, a.crackErr.Peek(), a.crackBusy, a.crackRunning.Peek())
	}
	close(release) // 释放可能仍阻塞的首次 stub（已取消，不会再用到）
}
