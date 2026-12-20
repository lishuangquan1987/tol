package ui

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	mygo "github.com/egoist/mygo"

	"github.com/lishuangquan1987/tol/internal/i18n"
)

func setupTempGhAppData(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	mygo.App.SetPath(mygo.PathUserData, dir)
	t.Cleanup(func() { mygo.App.SetPath(mygo.PathUserData, "") })
	return dir
}

func newGhTestApp() *App {
	a := NewApp("ux-test")
	a.lang.Set(i18n.ZhHans)
	a.suppressHis = false
	return a
}

func waitGh(t *testing.T, done <-chan struct{}, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(4 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		select {
		case <-done:
		case <-time.After(15 * time.Millisecond):
		}
	}
	t.Fatal("gh condition not reached within 4s")
}

func waitGhSignal(t *testing.T, ch <-chan struct{}) {
	t.Helper()
	select {
	case <-ch:
	case <-time.After(4 * time.Second):
		t.Fatal("gh stub signal timed out")
	}
}

func TestGhLinkAutoConversionValidationAndClear(t *testing.T) {
	setupTempGhAppData(t)
	oldHook := postUIHook
	done := make(chan struct{}, 64)
	postUIHook = func(fn func()) {
		fn()
		done <- struct{}{}
	}
	defer func() { postUIHook = oldHook }()

	a := newGhTestApp()
	hist := len(a.history)
	sample := "https://github.com/golang/go/tags"

	// 输入后 160 ms 自动生成，不写历史。
	a.ghIn.Set(sample)
	a.scheduleGh()
	waitGh(t, done, func() bool { return a.ghKindOut.Peek() != "" && a.ghMirrorsOut.Peek() != "" && a.ghGitOut.Peek() != "" })
	if a.ghErr.Peek() != "" || len(a.history) != hist {
		t.Fatalf("gh auto: err=%q hist=%d->%d", a.ghErr.Peek(), hist, len(a.history))
	}
	kind := a.ghKindOut.Peek()
	mirrorsBefore := a.ghMirrorsOut.Peek()
	if !strings.Contains(mirrorsBefore, "https://") || !strings.Contains(mirrorsBefore, "github.com/golang/go/tags") {
		t.Fatalf("gh mirrors = %q", mirrorsBefore)
	}

	// 自定义前缀变化同样自动重算（不写历史），结果标为自定义。
	a.ghPrefix.Set("https://my.mirror.example")
	a.scheduleGh()
	waitGh(t, done, func() bool {
		return strings.Contains(a.ghMirrorsOut.Peek(), "my.mirror.example") && strings.Contains(a.ghMirrorsOut.Peek(), "（自定义）")
	})
	if !strings.Contains(a.ghMirrorsOut.Peek(), "https://my.mirror.example/https://github.com/golang/go/tags") || a.ghErr.Peek() != "" || len(a.history) != hist || a.ghKindOut.Peek() != kind {
		t.Fatalf("gh custom prefix: err=%q out=%q hist=%d", a.ghErr.Peek(), a.ghMirrorsOut.Peek(), len(a.history))
	}
	a.ghPrefix.Set("")
	a.scheduleGh()
	waitGh(t, done, func() bool {
		return !strings.Contains(a.ghMirrorsOut.Peek(), "（自定义）") && a.ghMirrorsOut.Peek() != ""
	})

	// 非法链接：本地化错误、清空旧结果 / git 片段、保留原始错误供切语言重译。
	a.ghIn.Set("https://example.com/foo")
	a.scheduleGh()
	waitGh(t, done, func() bool { return strings.Contains(a.ghErr.Peek(), "不是 GitHub 站点") })
	if a.ghKindOut.Peek() != "" || a.ghMirrorsOut.Peek() != "" || a.ghGitOut.Peek() != "" || a.ghErrRaw == nil || len(a.history) != hist {
		t.Fatalf("gh invalid: err=%q kind=%q mirrors=%q git=%q", a.ghErr.Peek(), a.ghKindOut.Peek(), a.ghMirrorsOut.Peek(), a.ghGitOut.Peek())
	}
	a.lang.Set(i18n.En)
	a.refreshGhTexts()
	if !strings.Contains(a.ghErr.Peek(), "Not a GitHub site link") {
		t.Fatalf("gh error not re-translated: %q", a.ghErr.Peek())
	}
	a.lang.Set(i18n.ZhHans)
	a.refreshGhTexts()

	// 超长链接给出明确上限错误。
	a.ghIn.Set(strings.Repeat("a", 2049))
	a.scheduleGh()
	waitGh(t, done, func() bool { return strings.Contains(a.ghErr.Peek(), "链接过长") })
	if a.ghMirrorsOut.Peek() != "" || len(a.history) != hist {
		t.Fatalf("gh too long leaked outputs: %q", a.ghMirrorsOut.Peek())
	}

	// 空输入自动运行时静默清空；显式生成空输入仍提示错误且不写历史。
	a.ghIn.Set("")
	a.scheduleGh()
	waitGh(t, done, func() bool { return a.ghErr.Peek() == "" && a.ghMirrorsOut.Peek() == "" && a.ghKindOut.Peek() == "" })
	a.runGh()
	if a.ghErr.Peek() != i18n.T(i18n.ZhHans, "err.ghx.empty") || a.ghMirrorsOut.Peek() != "" || a.ghKindOut.Peek() != "" || a.ghGitOut.Peek() != "" || len(a.history) != hist {
		t.Fatalf("gh explicit empty: err=%q mirrors=%q hist=%d", a.ghErr.Peek(), a.ghMirrorsOut.Peek(), len(a.history))
	}

	// 显式生成写一次历史；后续自动刷新不追加。
	a.ghIn.Set(sample)
	a.runGh()
	if a.ghErr.Peek() != "" || a.ghKindOut.Peek() == "" || a.ghMirrorsOut.Peek() == "" || len(a.history) != hist+1 {
		t.Fatalf("gh explicit: err=%q res=%q hist=%d->%d", a.ghErr.Peek(), a.ghMirrorsOut.Peek(), hist, len(a.history))
	}
	a.ghIn.Set("https://github.com/golang/go")
	a.scheduleGh()
	waitGh(t, done, func() bool {
		out := a.ghMirrorsOut.Peek()
		return a.ghKindOut.Peek() != "" && a.ghErr.Peek() == "" && strings.Contains(out, "github.com/golang/go\n") && !strings.Contains(out, "/tags")
	})
	if len(a.history) != hist+1 {
		t.Fatalf("gh auto after explicit wrote history: %d", len(a.history))
	}

	// 清空取消待执行自动任务并复位输入 / 前缀 / 结果 / 错误 / 原始错误。
	a.ghPrefix.Set("https://pending.example")
	a.ghIn.Set(sample)
	a.scheduleGh()
	a.clearGh()
	time.Sleep(260 * time.Millisecond)
	if a.ghIn.Peek() != "" || a.ghPrefix.Peek() != "" || a.ghKindOut.Peek() != "" || a.ghMirrorsOut.Peek() != "" || a.ghGitOut.Peek() != "" || a.ghErr.Peek() != "" || a.ghErrRaw != nil || len(a.history) != hist+1 {
		t.Fatalf("clearGh leaked state: in=%q prefix=%q mirrors=%q err=%q raw=%v hist=%d", a.ghIn.Peek(), a.ghPrefix.Peek(), a.ghMirrorsOut.Peek(), a.ghErr.Peek(), a.ghErrRaw, len(a.history))
	}
}

func ghSearchBody(prefix string, n int) []byte {
	items := make([]map[string]any, 0, n)
	for i := 0; i < n; i++ {
		items = append(items, map[string]any{
			"full_name":        fmt.Sprintf("%s-%d/repo", prefix, i),
			"description":      "stub repo for GitHub search UX test",
			"stargazers_count": 100 - i,
			"language":         "Go",
			"html_url":         "https://github.com/" + prefix,
			"topics":           []string{"stub"},
			"updated_at":       "2026-12-01T00:00:00Z",
			"fork":             false,
			"owner":            map[string]any{"avatar_url": ""},
		})
	}
	b, _ := json.Marshal(map[string]any{"items": items})
	return b
}

func TestGhSearchPagingStaleGuardEmptyAndErrors(t *testing.T) {
	setupTempGhAppData(t)
	oldHook := postUIHook
	done := make(chan struct{}, 96)
	postUIHook = func(fn func()) {
		fn()
		done <- struct{}{}
	}
	defer func() { postUIHook = oldHook }()

	origAPI := ghSearchAPI
	defer func() { ghSearchAPI = origAPI }()
	var mu sync.Mutex
	calls := []string{}
	slowStarted := make(chan struct{}, 1)
	slowRelease := make(chan struct{})
	slow2Started := make(chan struct{}, 1)
	slow2Release := make(chan struct{})
	pageSlowStarted := make(chan struct{}, 1)
	pageSlowRelease := make(chan struct{})
	ghSearchAPI = func(url string) ([]byte, error) {
		mu.Lock()
		calls = append(calls, url)
		mu.Unlock()
		switch {
		case strings.Contains(url, "q=slow&") || strings.Contains(url, "q=slow%20"):
			slowStarted <- struct{}{}
			<-slowRelease
			return ghSearchBody("slow", 1), nil
		case strings.Contains(url, "q=slow2"):
			slow2Started <- struct{}{}
			<-slow2Release
			return ghSearchBody("slow2", 1), nil
		case strings.Contains(url, "q=many"):
			if strings.Contains(url, "page=2") {
				return ghSearchBody("page2", 5), nil
			}
			return ghSearchBody("many", ghSearchPerPage), nil
		case strings.Contains(url, "q=pagerace"):
			switch {
			case strings.Contains(url, "page=3"):
				return ghSearchBody("p3", 5), nil
			case strings.Contains(url, "page=2"):
				pageSlowStarted <- struct{}{}
				<-pageSlowRelease
				return ghSearchBody("p2", 5), nil
			default:
				return ghSearchBody("race1", ghSearchPerPage), nil
			}
		case strings.Contains(url, "q=alpha"):
			return ghSearchBody("alpha", 1), nil
		case strings.Contains(url, "q=beta"):
			return ghSearchBody("beta", 1), nil
		case strings.Contains(url, "q=fail"):
			return nil, errors.New("stub network exploded")
		default:
			return []byte(`{"items":[]}`), nil
		}
	}

	a := newGhTestApp()
	hist := len(a.history)

	// 空关键字：清空旧结果 / 分页 / 下载状态，本地化错误，不写历史。
	a.runGhSearch()
	emptyErr := i18n.T(i18n.ZhHans, "err.ghx.empty_search")
	if a.ghBrowseErr.Peek() != emptyErr || a.ghQueryText != "" || a.ghPage != 0 || a.ghHasMore || a.ghTree != nil || a.ghBrowseMsg.Peek() != "" || len(a.history) != hist {
		t.Fatalf("empty search: err=%q query=%q page=%d tree=%d msg=%q", a.ghBrowseErr.Peek(), a.ghQueryText, a.ghPage, len(a.ghTree), a.ghBrowseMsg.Peek())
	}

	// 过期响应：先发起 slow，再搜索 beta；beta 先返回后，迟到的 slow 必须被丢弃。
	a.ghQuery.Set("slow")
	a.runGhSearch()
	waitGhSignal(t, slowStarted)
	waitGh(t, done, func() bool { return a.ghBrowseMsg.Peek() != "" })
	a.ghQuery.Set("beta")
	a.runGhSearch()
	waitGh(t, done, func() bool {
		return len(a.ghTree) == 1 && a.ghTree[0].Repo.FullName == "beta-0/repo" && a.ghBrowseMsg.Peek() == ""
	})
	close(slowRelease)
	time.Sleep(90 * time.Millisecond)
	if a.ghQueryText != "beta" || len(a.ghTree) != 1 || a.ghTree[0].Repo.FullName != "beta-0/repo" || a.ghPage != 1 || a.ghBrowseErr.Peek() != "" || a.ghHasMore || len(a.history) != hist {
		t.Fatalf("stale search overwrote new query: text=%q tree=%v page=%d err=%q", a.ghQueryText, a.ghTree, a.ghPage, a.ghBrowseErr.Peek())
	}

	// 分页：满页 15 条 → 下一页 5 条 → hasMore=false；回到上一页恢复 15 条与 hasMore。
	a.ghQuery.Set("many")
	a.runGhSearch()
	waitGh(t, done, func() bool { return len(a.ghTree) == ghSearchPerPage && a.ghPage == 1 && a.ghBrowseMsg.Peek() == "" })
	if !a.ghHasMore || a.ghTree[0].Repo.FullName != "many-0/repo" || a.ghBrowseErr.Peek() != "" {
		t.Fatalf("page1: hasMore=%v first=%q err=%q", a.ghHasMore, a.ghTree[0].Repo.FullName, a.ghBrowseErr.Peek())
	}
	a.runGhSearchPage(2)
	waitGh(t, done, func() bool { return len(a.ghTree) == 5 && a.ghPage == 2 && a.ghBrowseMsg.Peek() == "" })
	if a.ghHasMore || a.ghTree[0].Repo.FullName != "page2-0/repo" || a.ghBrowseErr.Peek() != "" {
		t.Fatalf("page2: hasMore=%v first=%q err=%q", a.ghHasMore, a.ghTree[0].Repo.FullName, a.ghBrowseErr.Peek())
	}
	a.runGhSearchPage(1)
	waitGh(t, done, func() bool { return len(a.ghTree) == ghSearchPerPage && a.ghPage == 1 && a.ghBrowseMsg.Peek() == "" })
	if !a.ghHasMore {
		t.Fatalf("returning to page1 should restore hasMore")
	}
	mu.Lock()
	joined := strings.Join(calls, "\n")
	mu.Unlock()
	if !strings.Contains(joined, "q=many") || !strings.Contains(joined, "page=2") {
		t.Fatalf("search API calls missing paging urls: %s", joined)
	}

	// 翻页竞态：先发慢的 page2，再发快的 page3；迟到的 page2 不能覆盖 page3。
	a.ghQuery.Set("pagerace")
	a.runGhSearch()
	waitGh(t, done, func() bool { return len(a.ghTree) == ghSearchPerPage && a.ghPage == 1 && a.ghBrowseMsg.Peek() == "" })
	a.runGhSearchPage(2)
	waitGhSignal(t, pageSlowStarted)
	waitGh(t, done, func() bool { return a.ghBrowseMsg.Peek() != "" })
	a.runGhSearchPage(3)
	waitGh(t, done, func() bool {
		return len(a.ghTree) == 5 && a.ghPage == 3 && a.ghBrowseMsg.Peek() == "" && a.ghTree[0].Repo.FullName == "p3-0/repo"
	})
	close(pageSlowRelease)
	time.Sleep(90 * time.Millisecond)
	if a.ghPage != 3 || len(a.ghTree) != 5 || a.ghTree[0].Repo.FullName != "p3-0/repo" || a.ghBrowseErr.Peek() != "" {
		t.Fatalf("stale page overwrote newer page: page=%d first=%q err=%q", a.ghPage, a.ghTree[0].Repo.FullName, a.ghBrowseErr.Peek())
	}

	// 空关键字提交取消慢请求，迟到响应不得重填结果或覆盖错误。
	a.ghQuery.Set("slow2")
	a.runGhSearch()
	waitGhSignal(t, slow2Started)
	a.ghQuery.Set("")
	a.runGhSearch()
	close(slow2Release)
	time.Sleep(90 * time.Millisecond)
	if a.ghBrowseErr.Peek() != emptyErr || len(a.ghTree) != 0 || a.ghQueryText != "" || a.ghHasMore || a.ghPage != 0 || a.ghBrowseMsg.Peek() != "" {
		t.Fatalf("empty search failed to cancel slow response: err=%q tree=%d query=%q msg=%q", a.ghBrowseErr.Peek(), len(a.ghTree), a.ghQueryText, a.ghBrowseMsg.Peek())
	}

	// 搜索失败：清结果 / 分页、错误可见，不写历史；换关键字自动清除旧错误并恢复。
	a.ghQuery.Set("fail")
	a.runGhSearch()
	waitGh(t, done, func() bool { return a.ghBrowseErr.Peek() != "" && a.ghBrowseMsg.Peek() == "" })
	if !strings.Contains(a.ghBrowseErr.Peek(), "stub network exploded") || len(a.ghTree) != 0 || a.ghHasMore || a.ghBrowseErrR == nil || len(a.history) != hist {
		t.Fatalf("search failure: err=%q tree=%d hasMore=%v raw=%v", a.ghBrowseErr.Peek(), len(a.ghTree), a.ghHasMore, a.ghBrowseErrR)
	}
	a.ghQuery.Set("alpha")
	a.runGhSearch()
	waitGh(t, done, func() bool {
		return len(a.ghTree) == 1 && a.ghTree[0].Repo.FullName == "alpha-0/repo" && a.ghBrowseMsg.Peek() == ""
	})
	if a.ghBrowseErr.Peek() != "" || a.ghBrowseErrR != nil || !strings.Contains(a.ghQueryText, "alpha") || len(a.history) != hist {
		t.Fatalf("search recovery: err=%q raw=%v text=%q hist=%d", a.ghBrowseErr.Peek(), a.ghBrowseErrR, a.ghQueryText, len(a.history))
	}
}
