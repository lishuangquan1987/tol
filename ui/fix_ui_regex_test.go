package ui

import (
	"strings"
	"testing"
	"time"

	mgo "github.com/egoist/mygo/ui"

	"github.com/lishuangquan1987/tol/internal/i18n"
)

// TestRegexGeneratedCodeInvalidatesOnInputChanges 覆盖：生成 Go / JS / Python 代码后，
// 修改 pattern / input / replacement / i·m·s 选项都会立即隐藏旧代码（包含防抖窗口内），
// 且按新输入重算后旧代码不会复活；同一输入再次匹配则保留仍匹配的代码。
func TestRegexGeneratedCodeInvalidatesOnInputChanges(t *testing.T) {
	oldHook := postUIHook
	postUIHook = func(fn func()) { fn() } // 防抖回退定时器直接执行（过期任务由 generation 丢弃）
	defer func() { postUIHook = oldHook }()

	a := newRegexTestApp()
	a.rePattern.Set(`(\w+)=(\d+)`)
	a.reInput.Set("a=1")
	a.reRepl.Set("<$1>")

	a.genRegexCode("go")
	code := a.reCode.Peek()
	if code == "" || !strings.Contains(code, `(\w+)=(\d+)`) || !strings.Contains(code, `"a=1"`) || !strings.Contains(code, "ReplaceAllString") {
		t.Fatalf("generated go code unexpected: %q", code)
	}
	// 同一输入 / 选项再次执行主操作：快照匹配，代码保留。
	a.runRegex("find")
	if a.reCode.Peek() != code {
		t.Fatalf("run with unchanged inputs cleared matching code: %q", a.reCode.Peek())
	}

	// 修改输入：scheduleRegex 在防抖窗口内立即让旧代码失效；自动 / 显式重算后也不复活。
	a.reInput.Set("a=2")
	a.scheduleRegex()
	if a.reCode.Peek() != "" {
		t.Fatalf("input change left stale code visible: %q", a.reCode.Peek())
	}
	a.runRegex("find")
	if a.reCode.Peek() != "" || !strings.Contains(a.reOut.Peek(), "a=2") {
		t.Fatalf("after input change rerun: code=%q out=%q", a.reCode.Peek(), a.reOut.Peek())
	}

	// 重新生成后修改 pattern。
	a.genRegexCode("go")
	if a.reCode.Peek() == "" {
		t.Fatal("re-generated code missing")
	}
	a.rePattern.Set(`(\w+):(\d+)`)
	a.scheduleRegex()
	if a.reCode.Peek() != "" {
		t.Fatalf("pattern change left stale code visible: %q", a.reCode.Peek())
	}
	a.runRegex("find")
	if a.reCode.Peek() != "" {
		t.Fatalf("pattern change code resurrected after rerun: %q", a.reCode.Peek())
	}

	// 重新生成后修改 replacement（replace 代码才依赖它，但 find 代码也应失效）。
	a.rePattern.Set(`(\w+)=(\d+)`)
	a.reInput.Set("a=1")
	a.genRegexCode("js")
	if js := a.reCode.Peek(); js == "" || !strings.Contains(js, "input.replace") {
		t.Fatalf("generated js code unexpected: %q", js)
	}
	a.reRepl.Set("[$1]")
	a.scheduleRegex()
	if a.reCode.Peek() != "" {
		t.Fatalf("replacement change left stale code visible: %q", a.reCode.Peek())
	}
	a.runRegex("replace")
	if a.reCode.Peek() != "" {
		t.Fatalf("replacement change code resurrected after rerun: %q", a.reCode.Peek())
	}

	// 重新生成后修改 i / m / s 选项。
	a.genRegexCode("python")
	if py := a.reCode.Peek(); py == "" || !strings.Contains(py, "pattern.sub") {
		t.Fatalf("generated python code unexpected: %q", py)
	}
	a.reIgnoreCase.Set(true)
	a.scheduleRegex()
	if a.reCode.Peek() != "" {
		t.Fatalf("ignore-case change left stale code visible: %q", a.reCode.Peek())
	}
	a.runRegex("replace")
	// 重新生成（已忽略大小写），再改 m / s 也要失效。
	a.genRegexCode("go")
	if a.reCode.Peek() == "" {
		t.Fatal("code after ignore-case regenerate missing")
	}
	a.reMultiline.Set(true)
	a.scheduleRegex()
	if a.reCode.Peek() != "" {
		t.Fatalf("multiline change left stale code visible: %q", a.reCode.Peek())
	}
	a.runRegex("find")
	a.genRegexCode("go")
	if a.reCode.Peek() == "" {
		t.Fatal("code after multiline regenerate missing")
	}
	a.reDotAll.Set(true)
	a.scheduleRegex()
	if a.reCode.Peek() != "" {
		t.Fatalf("dotall change left stale code visible: %q", a.reCode.Peek())
	}
	a.runRegex("find")

	// 防御性路径：直接改信号（不经 scheduleRegex）后运行 runRegexNow，旧代码也会被清掉。
	a.reIgnoreCase.Set(false)
	a.reMultiline.Set(false)
	a.reDotAll.Set(false)
	a.reInput.Set("a=1")
	a.genRegexCode("go")
	if a.reCode.Peek() == "" {
		t.Fatal("code before direct-signal change missing")
	}
	a.reInput.Set("z=9")
	a.runRegexNow("find")
	if a.reCode.Peek() != "" {
		t.Fatalf("runRegexNow left stale code visible: %q", a.reCode.Peek())
	}
	// 清空也复位快照；重新填入相同输入并生成后不会被误清。
	a.clearRegex()
	a.rePattern.Set(`(\w+)=(\d+)`)
	a.reInput.Set("a=1")
	a.reRepl.Set("<$1>")
	a.genRegexCode("go")
	if a.reCode.Peek() == "" {
		t.Fatal("code after clear/regenerate missing")
	}
	a.runRegex("find")
	if a.reCode.Peek() == "" {
		t.Fatal("code cleared after matching-identical run")
	}
	// 排空本用例 scheduleRegex 留下的 160 ms 回退定时器：它们已因 generation 失效，
	// 但仍会调用 postUI；在本用例的 hook 仍安装时等它们结束，避免串到后续用例。
	time.Sleep(220 * time.Millisecond)
}

// TestRegexDebounceCompletesAfterNavigatingAway 覆盖：编辑后 160 ms 内切到其它页面，
// 到期任务仍应完成计算；返回正则页时直接看到新结果（不再因页面位置守卫丢任务）。
func TestRegexDebounceCompletesAfterNavigatingAway(t *testing.T) {
	oldHook := postUIHook
	done := make(chan struct{}, 4)
	postUIHook = func(fn func()) {
		fn()
		done <- struct{}{}
	}
	defer func() { postUIHook = oldHook }()

	a := newRegexTestApp()
	a.selected = mgo.NewSignal("regex")
	a.rePattern.Set("hello")
	a.reInput.Set("say hello")
	a.scheduleRegex()

	// 防抖尚未到期就导航到其他页面。
	a.selected.Set("home")

	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("regex debounce was dropped after navigating away (no postUI callback)")
	}
	st := a.reView.Peek()
	if a.reErr.Peek() != "" || st.Mode != "find" || len(st.Matches) != 1 || st.Matches[0].Text != "hello" || a.reOut.Peek() != "hello" {
		t.Fatalf("debounced regex run after navigating away: err=%q state=%+v out=%q", a.reErr.Peek(), st, a.reOut.Peek())
	}

	// 返回正则页：更新的结果已在，不需要再手动触发。
	a.selected.Set("regex")
	if a.reOut.Peek() != "hello" || a.reView.Peek().Mode != "find" {
		t.Fatalf("returning to regex page shows stale result: out=%q state=%+v", a.reOut.Peek(), a.reView.Peek())
	}
	if len(a.history) != 0 {
		t.Fatalf("automatic regex run wrote history: %d", len(a.history))
	}
	if a.lang.Peek() != i18n.ZhHans {
		t.Fatalf("unexpected lang: %q", a.lang.Peek())
	}
}
