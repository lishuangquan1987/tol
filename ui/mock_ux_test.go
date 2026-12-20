package ui

import (
	"strings"
	"testing"
	"time"

	mgo "github.com/egoist/mygo/ui"

	"github.com/lishuangquan1987/tol/internal/i18n"
)

func newMockTestApp() *App {
	return &App{
		lang:        mgo.NewSignal(i18n.ZhHans),
		mockCount:   mgo.NewSignal("10"),
		mockSeed:    mgo.NewSignal("42"),
		mockLocale:  mgo.NewSignal(0),
		mockFormat:  mgo.NewSignal(0),
		mockOut:     mgo.NewSignal(""),
		mockErr:     mgo.NewSignal(""),
		mockMeta:    mgo.NewSignal(""),
		historyRev:  mgo.NewSignal(0),
		suppressHis: true,
	}
}

func waitMock(t *testing.T, done <-chan struct{}, cond func() bool) {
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
	t.Fatal("mock condition not reached within 2s")
}

func TestMockAutoDeterministicMetaAndValidation(t *testing.T) {
	oldHook := postUIHook
	done := make(chan struct{}, 32)
	postUIHook = func(fn func()) {
		fn()
		done <- struct{}{}
	}
	defer func() { postUIHook = oldHook }()

	a := newMockTestApp()
	a.suppressHis = false
	a.mockCount.Set("3")
	a.mockSeed.Set("42")
	a.scheduleMock()
	waitMock(t, done, func() bool { return a.mockOut.Peek() != "" })
	out42 := a.mockOut.Peek()
	if a.mockMeta.Peek() != "3 条 · 中文 · JSON · 种子 42" || a.mockErr.Peek() != "" || len(a.history) != 0 {
		t.Fatalf("auto mock state: meta=%q err=%q hist=%d", a.mockMeta.Peek(), a.mockErr.Peek(), len(a.history))
	}
	if !strings.Contains(out42, "\"id\": 1") || !strings.Contains(out42, "\"id\": 3") || strings.Contains(out42, "\"id\": 4") {
		t.Fatalf("mock JSON count mismatch: %q", out42[:minInt(len(out42), 200)])
	}

	// 换种子：自动重生成且输出不同；同种子再次自动生成完全一致（可复现）。
	a.mockSeed.Set("7")
	a.scheduleMock()
	waitMock(t, done, func() bool { return strings.Contains(a.mockMeta.Peek(), "种子 7") && a.mockOut.Peek() != "" })
	out7 := a.mockOut.Peek()
	if out7 == out42 || len(a.history) != 0 {
		t.Fatalf("seed change: same output=%v hist=%d", out7 == out42, len(a.history))
	}
	a.mockSeed.Set("42")
	a.scheduleMock()
	waitMock(t, done, func() bool {
		return a.mockMeta.Peek() == "3 条 · 中文 · JSON · 种子 42" && a.mockOut.Peek() != ""
	})
	if a.mockOut.Peek() != out42 {
		t.Fatalf("same seed should reproduce output")
	}

	// 格式：CSV；语言：English；数量：2 —— 均自动重生成、不写历史。
	a.mockFormat.Set(1)
	a.scheduleMock()
	waitMock(t, done, func() bool { return strings.Contains(a.mockMeta.Peek(), "CSV") && a.mockOut.Peek() != "" })
	csvZH := a.mockOut.Peek()
	if !strings.HasPrefix(csvZH, "id,name,gender,email") || len(strings.Split(csvZH, "\n")) != 4 {
		t.Fatalf("CSV mock unexpected: %q", csvZH)
	}
	a.mockLocale.Set(1)
	a.scheduleMock()
	waitMock(t, done, func() bool { return strings.Contains(a.mockMeta.Peek(), "English") && a.mockOut.Peek() != "" })
	csvEN := a.mockOut.Peek()
	if csvEN == csvZH || !strings.Contains(csvEN, "@example.com") || a.mockMeta.Peek() != "3 条 · English · CSV · 种子 42" {
		t.Fatalf("English CSV mock meta=%q out=%q", a.mockMeta.Peek(), csvEN[:minInt(len(csvEN), 160)])
	}
	if len(a.history) != 0 {
		t.Fatalf("auto format/locale wrote history: %d", len(a.history))
	}
	a.mockCount.Set("2")
	a.scheduleMock()
	waitMock(t, done, func() bool {
		return a.mockMeta.Peek() == "2 条 · English · CSV · 种子 42" && a.mockOut.Peek() != ""
	})
	if len(strings.Split(a.mockOut.Peek(), "\n")) != 3 || len(a.history) != 0 {
		t.Fatalf("count=2 CSV lines=%d hist=%d", len(strings.Split(a.mockOut.Peek(), "\n")), len(a.history))
	}

	// 显式生成：同参数输出一致并写一次历史；后续自动不追加。
	beforeExplicit := a.mockOut.Peek()
	a.runMock()
	if a.mockOut.Peek() != beforeExplicit || len(a.history) != 1 {
		t.Fatalf("explicit mock: same=%v hist=%d", a.mockOut.Peek() == beforeExplicit, len(a.history))
	}
	a.mockSeed.Set("43")
	a.scheduleMock()
	waitMock(t, done, func() bool { return strings.Contains(a.mockMeta.Peek(), "种子 43") && a.mockOut.Peek() != "" })
	if a.mockOut.Peek() == beforeExplicit || len(a.history) != 1 {
		t.Fatalf("auto after explicit: hist=%d same=%v", len(a.history), a.mockOut.Peek() == beforeExplicit)
	}

	// 非法数量：报错清旧结果；非法种子同理；改回合法值自动恢复。
	for _, bad := range []string{"0", "1001", "abc"} {
		a.mockCount.Set(bad)
		a.scheduleMock()
		waitMock(t, done, func() bool { return a.mockErr.Peek() != "" })
		if a.mockOut.Peek() != "" || a.mockMeta.Peek() != "" || !strings.Contains(a.mockErr.Peek(), "数量需为 1–1000 的整数") {
			t.Fatalf("invalid count %q: err=%q out=%q meta=%q", bad, a.mockErr.Peek(), a.mockOut.Peek(), a.mockMeta.Peek())
		}
	}
	a.mockCount.Set("3")
	a.scheduleMock()
	waitMock(t, done, func() bool { return a.mockErr.Peek() == "" && a.mockOut.Peek() != "" })
	if a.mockMeta.Peek() != "3 条 · English · CSV · 种子 43" {
		t.Fatalf("mock recovery meta=%q", a.mockMeta.Peek())
	}
	a.mockSeed.Set("abc")
	a.scheduleMock()
	waitMock(t, done, func() bool { return a.mockErr.Peek() != "" })
	if a.mockOut.Peek() != "" || a.mockMeta.Peek() != "" || !strings.Contains(a.mockErr.Peek(), "随机种子需为整数") {
		t.Fatalf("invalid seed: err=%q out=%q meta=%q", a.mockErr.Peek(), a.mockOut.Peek(), a.mockMeta.Peek())
	}
	a.mockSeed.Set("42")
	a.scheduleMock()
	waitMock(t, done, func() bool { return a.mockErr.Peek() == "" && a.mockOut.Peek() != "" })
	if a.mockMeta.Peek() != "3 条 · English · CSV · 种子 42" || len(a.history) != 1 {
		t.Fatalf("seed recovery meta=%q hist=%d", a.mockMeta.Peek(), len(a.history))
	}
}

func TestMockRegenerateIncrementsSeedAndHistory(t *testing.T) {
	oldHook := postUIHook
	postUIHook = func(fn func()) { fn() }
	defer func() { postUIHook = oldHook }()

	a := newMockTestApp()
	a.suppressHis = false
	a.mockCount.Set("2")
	a.runMock()
	out1 := a.mockOut.Peek()
	if a.mockSeed.Peek() != "42" || a.mockMeta.Peek() != "2 条 · 中文 · JSON · 种子 42" || len(a.history) != 1 {
		t.Fatalf("explicit mock: seed=%q meta=%q hist=%d", a.mockSeed.Peek(), a.mockMeta.Peek(), len(a.history))
	}
	a.regenerateMock()
	if a.mockSeed.Peek() != "43" || a.mockOut.Peek() == out1 || a.mockMeta.Peek() != "2 条 · 中文 · JSON · 种子 43" || len(a.history) != 2 {
		t.Fatalf("regenerate mock: seed=%q meta=%q hist=%d changed=%v", a.mockSeed.Peek(), a.mockMeta.Peek(), len(a.history), a.mockOut.Peek() != out1)
	}
	out43 := a.mockOut.Peek()
	a.regenerateMock()
	if a.mockSeed.Peek() != "44" || a.mockOut.Peek() == out43 || a.mockMeta.Peek() != "2 条 · 中文 · JSON · 种子 44" || len(a.history) != 3 {
		t.Fatalf("second regenerate: seed=%q meta=%q hist=%d", a.mockSeed.Peek(), a.mockMeta.Peek(), len(a.history))
	}
	// 非法种子时「换一批」回到默认种子 +1，仍可生成。
	a.mockSeed.Set("abc")
	a.regenerateMock()
	if a.mockSeed.Peek() != "43" || a.mockErr.Peek() != "" || a.mockMeta.Peek() != "2 条 · 中文 · JSON · 种子 43" || len(a.history) != 4 {
		t.Fatalf("regenerate invalid seed: seed=%q err=%q meta=%q hist=%d", a.mockSeed.Peek(), a.mockErr.Peek(), a.mockMeta.Peek(), len(a.history))
	}
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
