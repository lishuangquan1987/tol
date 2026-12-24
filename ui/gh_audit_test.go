package ui

import (
	"errors"
	"strings"
	"testing"

	mgo "github.com/egoist/mygo/ui"

	"github.com/lishuangquan1987/tol/internal/i18n"
)

func TestGhAuditEmptyLaterPageKeepsPagerAndResetsPageState(t *testing.T) {
	setupTempGhAppData(t)
	oldHook := postUIHook
	done := make(chan struct{}, 64)
	postUIHook = func(fn func()) {
		fn()
		done <- struct{}{}
	}
	defer func() { postUIHook = oldHook }()

	origAPI := ghSearchAPI
	defer func() { ghSearchAPI = origAPI }()
	ghSearchAPI = func(url string) ([]byte, error) {
		switch {
		case strings.Contains(url, "q=exact15") && strings.Contains(url, "page=2"):
			return []byte(`{"items":[]}`), nil
		case strings.Contains(url, "q=exact15"):
			return ghSearchBody("exact15", ghSearchPerPage), nil
		default:
			return []byte(`{"items":[]}`), nil
		}
	}

	a := newGhTestApp()
	a.ghQuery.Set("exact15")
	a.runGhSearch()
	waitGh(t, done, func() bool {
		return len(a.ghTree) == ghSearchPerPage && a.ghPage == 1 && a.ghBrowseMsg.Peek() == ""
	})
	if !a.ghHasMore {
		t.Fatal("a full page should offer Next")
	}
	// 上一页的展开 / 下载记录使用页内下标做 key；翻到第 2 页前先种下状态，
	// 翻页后必须被清掉，不能污染新一页同下标仓库 / 附件。
	a.ghRelOpen[ghRelKey(0, 0)] = true
	a.ghDownloads[ghAssetKey(0, "v1", "app.zip")] = "done:/tmp/old"
	rev := a.ghDlRev.Peek()

	a.runGhSearchPage(2)
	waitGh(t, done, func() bool {
		return len(a.ghTree) == 0 && a.ghPage == 2 && a.ghBrowseMsg.Peek() == "" && a.ghBrowseErr.Peek() == ""
	})
	if a.ghHasMore || a.ghPage != 2 || len(a.ghRelOpen) != 0 || len(a.ghDownloads) != 0 || a.ghDlRev.Peek() <= rev {
		t.Fatalf("empty page state: page=%d hasMore=%v relOpen=%v downloads=%v dlRev=%d->%d", a.ghPage, a.ghHasMore, a.ghRelOpen, a.ghDownloads, rev, a.ghDlRev.Peek())
	}
	a.selected.Set("github")
	func() {
		tt := mgo.NewTester(a.View, 1440, 1000)
		defer tt.Close()
		tt.Frame()
		if err := tt.Click(i18n.T(i18n.ZhHans, "gh.tab_repo")); err != nil {
			t.Fatalf("open repo downloads tab: %v", err)
		}
		tt.Frame()
		texts := strings.Join(tt.Texts(), " | ")
		if !strings.Contains(texts, "已到最后一页：本页没有更多仓库") || !strings.Contains(texts, "上一页") {
			t.Fatalf("empty later page should keep end-of-results hint and pager; texts=%s", texts)
		}
		if strings.Contains(texts, "没有找到匹配仓库") {
			t.Fatalf("empty later page must not claim the whole query has no results")
		}
	}()
	// 关闭 Tester 后再驱动网络回调（测试桩直接同步回调，不能从网络 goroutine 驱动界面）。
	a.runGhSearchPage(1)
	waitGh(t, done, func() bool {
		return len(a.ghTree) == ghSearchPerPage && a.ghPage == 1 && a.ghBrowseMsg.Peek() == ""
	})
	if len(a.ghTree) != ghSearchPerPage || a.ghPage != 1 {
		t.Fatalf("previous page did not recover: page=%d tree=%d", a.ghPage, len(a.ghTree))
	}
}

func TestGhAuditEmptySearchErrorRetranslates(t *testing.T) {
	setupTempGhAppData(t)
	a := newGhTestApp()
	a.runGhSearch()
	zhErr := i18n.T(i18n.ZhHans, "err.ghx.empty_search")
	if a.ghBrowseErr.Peek() != zhErr {
		t.Fatalf("empty search error = %q, want %q", a.ghBrowseErr.Peek(), zhErr)
	}
	a.lang.Set(i18n.En)
	a.refreshOutputs()
	enErr := i18n.T(i18n.En, "err.ghx.empty_search")
	if a.ghBrowseErr.Peek() != enErr || a.ghBrowseErr.Peek() == zhErr {
		t.Fatalf("empty search error after language switch = %q, want %q", a.ghBrowseErr.Peek(), enErr)
	}
}

func TestGhAuditStaleSlowErrorsDropped(t *testing.T) {
	cases := []struct {
		name      string
		slowQuery string
		slowBody  []byte
		slowErr   error
	}{
		{"network-error", "slowerr", nil, errors.New("late network boom")},
		{"parse-error", "slowparse", []byte(`{"items":"bad"}`), nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			setupTempGhAppData(t)
			oldHook := postUIHook
			callbacks := make(chan struct{}, 16)
			postUIHook = func(fn func()) {
				fn()
				select {
				case callbacks <- struct{}{}:
				default:
				}
			}
			defer func() { postUIHook = oldHook }()
			origAPI := ghSearchAPI
			defer func() { ghSearchAPI = origAPI }()
			slowStarted := make(chan struct{}, 1)
			slowRelease := make(chan struct{})
			ghSearchAPI = func(url string) ([]byte, error) {
				if strings.Contains(url, "q="+tc.slowQuery) {
					slowStarted <- struct{}{}
					<-slowRelease
					return tc.slowBody, tc.slowErr
				}
				if strings.Contains(url, "q=fastpipe") {
					return ghSearchBody("fast", 1), nil
				}
				return []byte(`{"items":[]}`), nil
			}

			a := newGhTestApp()
			a.ghQuery.Set(tc.slowQuery)
			a.runGhSearch()
			waitGhSignal(t, slowStarted)
			a.ghQuery.Set("fastpipe")
			a.runGhSearch()
			waitGh(t, callbacks, func() bool {
				return len(a.ghTree) == 1 && a.ghQueryText == "fastpipe" && a.ghBrowseMsg.Peek() == ""
			})

			// 让慢响应的 postUI 回调可被确定性地观察到，再释放它；旧代次的错误
			// 回调必须被 generation 守卫丢弃，不能覆盖新查询的结果。
			staleRan := make(chan struct{}, 1)
			postUIHook = func(fn func()) {
				fn()
				staleRan <- struct{}{}
			}
			close(slowRelease)
			waitGhSignal(t, staleRan)
			if a.ghBrowseErr.Peek() != "" || a.ghBrowseErrR != nil || len(a.ghTree) != 1 || a.ghTree[0].Repo.FullName != "fast-0/repo" || a.ghQueryText != "fastpipe" || a.ghPage != 1 {
				t.Fatalf("late slow error overwrote fast query: err=%q raw=%v tree=%d query=%q page=%d", a.ghBrowseErr.Peek(), a.ghBrowseErrR, len(a.ghTree), a.ghQueryText, a.ghPage)
			}
		})
	}
}
