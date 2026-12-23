//go:build !js

package ui

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	mygo "github.com/egoist/mygo"

	"github.com/lishuangquan1987/tol/internal/i18n"
	"github.com/lishuangquan1987/tol/internal/tools/ghx"
)

func waitFixSignal(t *testing.T, ch <-chan struct{}, what string) {
	t.Helper()
	select {
	case <-ch:
	case <-time.After(4 * time.Second):
		t.Fatalf("%s did not arrive within 4s", what)
	}
}

func waitFixCallback(t *testing.T, callbacks <-chan func()) func() {
	t.Helper()
	select {
	case cb := <-callbacks:
		return cb
	case <-time.After(4 * time.Second):
		t.Fatal("queued postUI callback did not arrive within 4s")
		return nil
	}
}

// TestGhSearchAndPagingWorkWhileDownloading 覆盖：下载进行中发起的搜索 / 翻页不能被
// ghDownloading 静默挡住，也不能留下旧页码 / 空树 / 旧 hasMore；新搜索必须重置分页状态。
func TestGhSearchAndPagingWorkWhileDownloading(t *testing.T) {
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
		case strings.Contains(url, "q=busy"):
			if strings.Contains(url, "page=2") {
				return ghSearchBody("busy-p2", 2), nil
			}
			return ghSearchBody("busy", ghSearchPerPage), nil
		case strings.Contains(url, "q=fresh"):
			return ghSearchBody("fresh", 3), nil
		default:
			return []byte(`{"items":[]}`), nil
		}
	}

	a := newGhTestApp()
	a.ghQuery.Set("busy")
	a.runGhSearch()
	waitGh(t, done, func() bool { return len(a.ghTree) == ghSearchPerPage && a.ghPage == 1 && a.ghBrowseMsg.Peek() == "" })
	if !a.ghHasMore {
		t.Fatal("full first page should offer next page")
	}

	// 模拟附件下载进行中：翻页必须照常拉取第 2 页，并解除下载占位 / 清掉 running 项。
	a.ghDownloading = true
	a.ghDownloadGen = 3
	a.ghDownloads[ghAssetKey(0, "v1", "app.zip")] = "running:10"
	a.runGhSearchPage(2)
	waitGh(t, done, func() bool { return len(a.ghTree) == 2 && a.ghPage == 2 && a.ghBrowseMsg.Peek() == "" })
	if a.ghDownloading || len(a.ghDownloads) != 0 || a.ghHasMore || a.ghTree[0].Repo.FullName != "busy-p2-0/repo" || a.ghBrowseErr.Peek() != "" {
		t.Fatalf("paging while downloading: downloading=%v downloads=%v hasMore=%v tree=%q err=%q", a.ghDownloading, a.ghDownloads, a.ghHasMore, a.ghTree[0].Repo.FullName, a.ghBrowseErr.Peek())
	}

	// 下载中提交全新关键字：重置 page/hasMore/treeRev，加载第 1 页而不是停在旧页码或空白。
	revBefore := a.ghTreeRev.Peek()
	a.ghDownloading = true
	a.ghDownloadGen = 9
	a.ghDownloads[ghAssetKey(0, "v1", "app.zip")] = "running:20"
	a.ghQuery.Set("fresh")
	a.runGhSearch()
	waitGh(t, done, func() bool { return len(a.ghTree) == 3 && a.ghQueryText == "fresh" && a.ghBrowseMsg.Peek() == "" })
	if a.ghDownloading || a.ghPage != 1 || a.ghHasMore || len(a.ghDownloads) != 0 || a.ghBrowseErr.Peek() != "" || a.ghTreeRev.Peek() <= revBefore {
		t.Fatalf("search while downloading: downloading=%v page=%d hasMore=%v downloads=%v err=%q rev=%d->%d", a.ghDownloading, a.ghPage, a.ghHasMore, a.ghDownloads, a.ghBrowseErr.Peek(), revBefore, a.ghTreeRev.Peek())
	}
	if a.ghTree[0].Repo.FullName != "fresh-0/repo" {
		t.Fatalf("search while downloading loaded wrong tree: %q", a.ghTree[0].Repo.FullName)
	}

	// 下载中清空关键字：也要解除下载占位并复位页码 / 树 / 错误（可重译）。
	a.ghDownloading = true
	a.ghDownloadGen = 11
	a.ghDownloads[ghAssetKey(0, "v1", "x.zip")] = "running:30"
	a.ghQuery.Set("")
	a.runGhSearch()
	if a.ghDownloading || a.ghPage != 0 || a.ghHasMore || a.ghTree != nil || a.ghQueryText != "" || len(a.ghDownloads) != 0 || a.ghBrowseErrR == nil {
		t.Fatalf("empty search while downloading: downloading=%v page=%d hasMore=%v tree=%v query=%q downloads=%v raw=%v", a.ghDownloading, a.ghPage, a.ghHasMore, a.ghTree, a.ghQueryText, a.ghDownloads, a.ghBrowseErrR)
	}
}

// TestGhStaleDownloadCallbackIgnoredAfterSearch 覆盖：搜索 / 翻页解除下载占位后，
// 旧下载的进度与完成回调必须被代次守卫丢弃；同时覆盖下载进行中再次点下载的
// 本地化可见提示及其随语言切换的重译。
func TestGhStaleDownloadCallbackIgnoredAfterSearch(t *testing.T) {
	setupTempGhAppData(t)
	oldHook := postUIHook
	callbacks := make(chan func(), 8)
	postUIHook = func(fn func()) { callbacks <- fn }
	defer func() { postUIHook = oldHook }()

	origAPI := ghSearchAPI
	defer func() { ghSearchAPI = origAPI }()
	ghSearchAPI = func(url string) ([]byte, error) {
		if strings.Contains(url, "q=fresh") {
			return ghSearchBody("fresh", 1), nil
		}
		return []byte(`{"items":[]}`), nil
	}

	origSave := ghSaveDialog
	defer func() { ghSaveDialog = origSave }()
	ghSaveDialog = func(opts mygo.SaveDialogOptions) (string, error) { return "/tmp/stub/app.zip", nil }

	origDownload := ghDownloadViaMirrors
	defer func() { ghDownloadViaMirrors = origDownload }()
	started := make(chan struct{}, 1)
	release := make(chan struct{})
	ghDownloadViaMirrors = func(a *App, ctx context.Context, asset ghx.Asset, fallbacks []string, outPath string, progress func(ghDlProgress)) (string, error) {
		started <- struct{}{}
		progress(ghDlProgress{Percent: 50})
		<-release
		return outPath, nil
	}

	a := newGhTestApp()
	a.ghTree = []ghRepoNode{{
		Repo: ghx.RepoSummary{FullName: "old/repo"},
		Releases: []ghx.Release{{
			TagName: "v1",
			Assets:  []ghx.Asset{{Name: "app.zip", Size: 100, DownloadURL: "https://github.com/old/repo/releases/download/v1/app.zip"}},
		}},
	}}
	key := ghAssetKey(0, "v1", "app.zip")
	a.ghDownloadAsset(0, 0, 0)
	waitFixSignal(t, started, "download stub start")
	waitFixCallback(t, callbacks)()
	if !a.ghDownloading || !strings.HasPrefix(a.ghDownloads[key], "running:50:") {
		t.Fatalf("download running setup: downloading=%v downloads=%v", a.ghDownloading, a.ghDownloads)
	}

	// 下载进行中再次点下载：显示本地化「已有下载」提示，不静默忽略；切语言可重译。
	a.ghDownloadAsset(0, 0, 0)
	if got, want := a.ghBrowseMsg.Peek(), i18n.T(i18n.ZhHans, "gh.dl_busy"); got != want {
		t.Fatalf("busy download notice = %q, want %q", got, want)
	}
	a.lang.Set(i18n.En)
	a.refreshOutputs()
	if got, want := a.ghBrowseMsg.Peek(), i18n.T(i18n.En, "gh.dl_busy"); got != want {
		t.Fatalf("busy download notice after en refresh = %q, want %q", got, want)
	}
	a.lang.Set(i18n.ZhHans)
	a.refreshOutputs()
	if got, want := a.ghBrowseMsg.Peek(), i18n.T(i18n.ZhHans, "gh.dl_busy"); got != want {
		t.Fatalf("busy download notice after zh refresh = %q, want %q", got, want)
	}

	// 新搜索：作废进行中的下载（清 running 项 / 提示），正常拉取第 1 页。
	a.ghQuery.Set("fresh")
	a.runGhSearch()
	waitFixCallback(t, callbacks)()
	if a.ghQueryText != "fresh" || len(a.ghTree) != 1 || a.ghPage != 1 || a.ghDownloading || a.ghBrowseMsg.Peek() != "" || len(a.ghDownloads) != 0 {
		t.Fatalf("search during download: query=%q tree=%d page=%d downloading=%v msg=%q downloads=%v", a.ghQueryText, len(a.ghTree), a.ghPage, a.ghDownloading, a.ghBrowseMsg.Peek(), a.ghDownloads)
	}

	// 旧下载完成：迟到的完成回调必须被丢弃，不能把旧状态写回新搜索结果或错误行。
	close(release)
	waitFixCallback(t, callbacks)()
	if a.ghDownloading || a.ghBrowseErr.Peek() != "" || a.ghBrowseErrR != nil || len(a.ghDownloads) != 0 {
		t.Fatalf("stale download completion leaked: downloading=%v err=%q raw=%v downloads=%v", a.ghDownloading, a.ghBrowseErr.Peek(), a.ghBrowseErrR, a.ghDownloads)
	}
	if len(a.ghTree) != 1 || a.ghTree[0].Repo.FullName != "fresh-0/repo" || a.ghQueryText != "fresh" {
		t.Fatalf("stale download callback changed search state: tree=%v query=%q", a.ghTree, a.ghQueryText)
	}
}

// TestGhToggleRepoNotBlockedByDownload 覆盖：下载进行中展开仓库不再静默 no-op；
// 会作废下载占位并正常拉取 Releases（Releases API 用桩，不打网络）。
func TestGhToggleRepoNotBlockedByDownload(t *testing.T) {
	setupTempGhAppData(t)
	oldHook := postUIHook
	done := make(chan struct{}, 16)
	postUIHook = func(fn func()) {
		fn()
		done <- struct{}{}
	}
	defer func() { postUIHook = oldHook }()

	origReleases := ghReleasesAPI
	defer func() { ghReleasesAPI = origReleases }()
	ghReleasesAPI = func(url string) ([]byte, error) {
		return []byte(`[{"tag_name":"v1","name":"First","assets":[{"name":"app.zip","size":100,"browser_download_url":"https://github.com/o/r/releases/download/v1/app.zip"}]}]`), nil
	}

	a := newGhTestApp()
	a.ghTree = []ghRepoNode{{Repo: ghx.RepoSummary{FullName: "owner/repo"}}}
	a.ghDownloading = true
	a.ghDownloadGen = 5
	a.ghDownloads[ghAssetKey(0, "v1", "app.zip")] = "running:40"
	a.ghToggleRepo(0, false)
	waitGh(t, done, func() bool {
		return len(a.ghTree) == 1 && a.ghTree[0].Expanded && !a.ghTree[0].Loading && a.ghTree[0].Releases != nil
	})
	if a.ghDownloading || len(a.ghDownloads) != 0 || a.ghTree[0].Err != "" || len(a.ghTree[0].Releases) != 1 {
		t.Fatalf("expand while downloading: downloading=%v downloads=%v err=%q releases=%d", a.ghDownloading, a.ghDownloads, a.ghTree[0].Err, len(a.ghTree[0].Releases))
	}
}

// TestGhSshHintSurvivesLanguageRoundTrip 覆盖：SSH 提示不再依赖旧语言文本子串匹配，
// zh→en→zh 往返都保留提示，非 SSH 链接不会误加提示。
func TestGhSshHintSurvivesLanguageRoundTrip(t *testing.T) {
	setupTempGhAppData(t)
	a := newGhTestApp()
	a.ghIn.Set("git@github.com:golang/go.git")
	a.runGh()
	zhHint := i18n.T(i18n.ZhHans, "gh.ssh_line")
	enHint := i18n.T(i18n.En, "gh.ssh_line")
	if !strings.Contains(a.ghMirrorsOut.Peek(), zhHint) || !strings.Contains(a.ghMirrorsOut.Peek(), "github.com/golang/go") {
		t.Fatalf("zh ssh setup output = %q", a.ghMirrorsOut.Peek())
	}

	a.lang.Set(i18n.En)
	a.refreshOutputs()
	enOut := a.ghMirrorsOut.Peek()
	if !strings.Contains(enOut, enHint) || strings.Contains(enOut, zhHint) {
		t.Fatalf("SSH hint lost after zh->en: %q", enOut)
	}
	if !strings.Contains(a.ghGitOut.Peek(), i18n.T(i18n.En, "gh.git_note_1")) {
		t.Fatalf("git snippet not re-localized: %q", a.ghGitOut.Peek())
	}
	if !strings.Contains(a.ghKindOut.Peek(), i18n.T(i18n.En, "gh.kind_repo")) {
		t.Fatalf("kind label not re-localized: %q", a.ghKindOut.Peek())
	}

	a.lang.Set(i18n.ZhHans)
	a.refreshOutputs()
	zhOut := a.ghMirrorsOut.Peek()
	if !strings.Contains(zhOut, zhHint) || strings.Contains(zhOut, enHint) {
		t.Fatalf("SSH hint not restored after en->zh: %q", zhOut)
	}
	if !strings.Contains(a.ghGitOut.Peek(), i18n.T(i18n.ZhHans, "gh.git_note_1")) {
		t.Fatalf("git snippet not restored to zh: %q", a.ghGitOut.Peek())
	}

	// 非 SSH 链接：往返后也不能被加上 SSH 提示。
	a.ghIn.Set("https://github.com/golang/go")
	a.runGh()
	if strings.Contains(a.ghMirrorsOut.Peek(), zhHint) {
		t.Fatalf("https link got ssh hint: %q", a.ghMirrorsOut.Peek())
	}
	a.lang.Set(i18n.En)
	a.refreshOutputs()
	if strings.Contains(a.ghMirrorsOut.Peek(), enHint) || strings.Contains(a.ghMirrorsOut.Peek(), zhHint) {
		t.Fatalf("https link got ssh hint after en refresh: %q", a.ghMirrorsOut.Peek())
	}
}

// TestGhEmptyConvertAndSearchingProgressReLocalize 覆盖：
//   - 显式空输入转换错误保留 ghErrRaw，切语言后重译；
//   - "gh.searching" 进度提示按文案 key 保存，在途切语言后立即重译。
func TestGhEmptyConvertAndSearchingProgressReLocalize(t *testing.T) {
	setupTempGhAppData(t)
	oldHook := postUIHook
	done := make(chan struct{}, 16)
	postUIHook = func(fn func()) {
		fn()
		done <- struct{}{}
	}
	defer func() { postUIHook = oldHook }()

	origAPI := ghSearchAPI
	defer func() { ghSearchAPI = origAPI }()
	slowStarted := make(chan struct{}, 1)
	slowRelease := make(chan struct{})
	ghSearchAPI = func(url string) ([]byte, error) {
		if strings.Contains(url, "q=slow") {
			slowStarted <- struct{}{}
			<-slowRelease
			return ghSearchBody("slow", 1), nil
		}
		return []byte(`{"items":[]}`), nil
	}

	a := newGhTestApp()
	a.ghIn.Set("")
	a.runGh()
	zhConvertErr := a.ghErr.Peek()
	if zhConvertErr != i18n.T(i18n.ZhHans, "err.ghx.empty") || a.ghErrRaw == nil {
		t.Fatalf("explicit empty convert: err=%q raw=%v", zhConvertErr, a.ghErrRaw)
	}
	a.lang.Set(i18n.En)
	a.refreshOutputs()
	enConvertErr := a.ghErr.Peek()
	if enConvertErr == zhConvertErr || enConvertErr != i18n.T(i18n.En, "err.ghx.empty") || a.ghErrRaw == nil {
		t.Fatalf("empty convert error not re-localized: zh=%q en=%q raw=%v", zhConvertErr, enConvertErr, a.ghErrRaw)
	}
	a.lang.Set(i18n.ZhHans)
	a.refreshOutputs()
	if got := a.ghErr.Peek(); got != zhConvertErr {
		t.Fatalf("empty convert error zh roundtrip = %q, want %q", got, zhConvertErr)
	}

	// 搜索在途：进度提示按 key 保存，切语言后 refreshOutputs 立即重译（请求仍在途）。
	a.ghQuery.Set("slow")
	a.runGhSearch()
	waitFixSignal(t, slowStarted, "slow search start")
	if got, want := a.ghBrowseMsg.Peek(), i18n.T(i18n.ZhHans, "gh.searching"); got != want {
		t.Fatalf("searching message zh = %q, want %q", got, want)
	}
	a.lang.Set(i18n.En)
	a.refreshOutputs()
	if got, want := a.ghBrowseMsg.Peek(), i18n.T(i18n.En, "gh.searching"); got != want {
		t.Fatalf("searching message after en refresh = %q, want %q", got, want)
	}
	if a.ghBrowseErr.Peek() != "" || a.ghBrowseErrR != nil {
		t.Fatalf("searching refresh leaked error: %q raw=%v", a.ghBrowseErr.Peek(), a.ghBrowseErrR)
	}
	close(slowRelease)
	waitGh(t, done, func() bool { return len(a.ghTree) == 1 && a.ghBrowseMsg.Peek() == "" })
	if a.ghBrowseErr.Peek() != "" || a.ghTree[0].Repo.FullName != "slow-0/repo" {
		t.Fatalf("slow search completion: err=%q tree=%v", a.ghBrowseErr.Peek(), a.ghTree)
	}
}

// TestGhSpeedAndHostsRenderCurrentLanguageAtomically 覆盖：
//   - 后台只产出结构化结果，单一 postUI 在主线程渲染并解除运行态（不会先停
//     running 后写输出）；
//   - 在途切语言 / 完成后切语言都按当前语言重建输出与错误。
func TestGhSpeedAndHostsRenderCurrentLanguageAtomically(t *testing.T) {
	t.Run("speed", func(t *testing.T) {
		setupTempGhAppData(t)
		oldHook := postUIHook
		callbacks := make(chan func(), 8)
		postUIHook = func(fn func()) { callbacks <- fn }
		oldProbe := ghSpeedProbe
		defer func() {
			postUIHook = oldHook
			ghSpeedProbe = oldProbe
		}()
		started := make(chan struct{}, 1)
		release := make(chan struct{})
		ghSpeedProbe = func() []ghSpeedResult {
			started <- struct{}{}
			<-release
			return []ghSpeedResult{
				{Name: "slow.example", MS: 40},
				{Name: "fast.example", MS: 12},
				{Name: "dead.example", Failed: true},
			}
		}

		a := newGhTestApp()
		a.runGhSpeed()
		waitFixSignal(t, started, "speed probe start")
		if !a.ghSpeedRunning.Peek() || !a.ghRunning.Peek() || a.ghSpeedOut.Peek() != "" || a.ghSpeedErr.Peek() != "" {
			t.Fatalf("speed running setup: running=%v/%v out=%q err=%q", a.ghSpeedRunning.Peek(), a.ghRunning.Peek(), a.ghSpeedOut.Peek(), a.ghSpeedErr.Peek())
		}

		// 在途切英文并刷新：不得生成中文残留输出，也不得取消运行态。
		a.lang.Set(i18n.En)
		a.refreshOutputs()
		if !a.ghSpeedRunning.Peek() || a.ghSpeedOut.Peek() != "" || a.ghSpeedErr.Peek() != "" {
			t.Fatalf("language switch while speed running: running=%v out=%q err=%q", a.ghSpeedRunning.Peek(), a.ghSpeedOut.Peek(), a.ghSpeedErr.Peek())
		}

		close(release)
		cb := waitFixCallback(t, callbacks)
		cb()
		enOut := a.ghSpeedOut.Peek()
		if a.ghSpeedRunning.Peek() || a.ghRunning.Peek() {
			t.Fatalf("speed running flags not cleared with output: running=%v/%v out=%q", a.ghSpeedRunning.Peek(), a.ghRunning.Peek(), enOut)
		}
		if enOut == "" || a.ghSpeedErr.Peek() != "" {
			t.Fatalf("speed en completion: out=%q err=%q", enOut, a.ghSpeedErr.Peek())
		}
		for _, want := range []string{"fast.example: 12 ms", "slow.example: 40 ms", "dead.example: failed", "Fastest: fast.example", "Latency is indicative"} {
			if !strings.Contains(enOut, want) {
				t.Fatalf("speed en output missing %q: %q", want, enOut)
			}
		}
		if strings.Contains(enOut, "最快") || strings.Contains(enOut, "失败") {
			t.Fatalf("speed en output leaked zh: %q", enOut)
		}
		// 单一 postUI 回调：完成后队列里不应再有延迟写入输出的第二个回调。
		select {
		case extra := <-callbacks:
			t.Fatalf("speed completion queued a second postUI callback (old two-step empty-window bug): %v", extra != nil)
		default:
		}

		// 完成后切回中文：refreshOutputs 按当前语言重建输出，不重新测速。
		a.lang.Set(i18n.ZhHans)
		a.refreshOutputs()
		zhOut := a.ghSpeedOut.Peek()
		for _, want := range []string{"fast.example：12 ms", "slow.example：40 ms", "dead.example：失败", "最快：fast.example"} {
			if !strings.Contains(zhOut, want) {
				t.Fatalf("speed zh output missing %q: %q", want, zhOut)
			}
		}
		if strings.Contains(zhOut, "Fastest") || a.ghSpeedRunning.Peek() {
			t.Fatalf("speed zh output leaked en / running: %q running=%v", zhOut, a.ghSpeedRunning.Peek())
		}
	})

	t.Run("speed-all-fail-error-localized", func(t *testing.T) {
		setupTempGhAppData(t)
		oldHook := postUIHook
		done := make(chan struct{}, 2)
		postUIHook = func(fn func()) {
			fn()
			done <- struct{}{}
		}
		oldProbe := ghSpeedProbe
		defer func() {
			postUIHook = oldHook
			ghSpeedProbe = oldProbe
		}()
		ghSpeedProbe = func() []ghSpeedResult {
			return []ghSpeedResult{{Name: "dead.example", Failed: true}}
		}
		a := newGhTestApp()
		a.runGhSpeed()
		select {
		case <-done:
		case <-time.After(4 * time.Second):
			t.Fatal("speed all-fail completion did not arrive within 4s")
		}
		zhErr := a.ghSpeedErr.Peek()
		if zhErr != i18n.T(i18n.ZhHans, "err.ghx.speed_all_fail") || a.ghSpeedErrRaw == nil || a.ghSpeedOut.Peek() != "" || a.ghSpeedRunning.Peek() || a.ghRunning.Peek() {
			t.Fatalf("speed all fail zh: err=%q raw=%v out=%q running=%v/%v", zhErr, a.ghSpeedErrRaw, a.ghSpeedOut.Peek(), a.ghSpeedRunning.Peek(), a.ghRunning.Peek())
		}
		a.lang.Set(i18n.En)
		a.refreshOutputs()
		enErr := a.ghSpeedErr.Peek()
		if enErr == zhErr || enErr != i18n.T(i18n.En, "err.ghx.speed_all_fail") || a.ghSpeedOut.Peek() != "" {
			t.Fatalf("speed all fail en refresh: zh=%q en=%q out=%q", zhErr, enErr, a.ghSpeedOut.Peek())
		}
	})

	t.Run("hosts", func(t *testing.T) {
		setupTempGhAppData(t)
		oldHook := postUIHook
		callbacks := make(chan func(), 8)
		postUIHook = func(fn func()) { callbacks <- fn }
		oldProbe := ghHostsProbe
		defer func() {
			postUIHook = oldHook
			ghHostsProbe = oldProbe
		}()
		started := make(chan struct{}, 1)
		release := make(chan struct{})
		ghHostsProbe = func() (string, []string, bool) {
			started <- struct{}{}
			<-release
			return "stub-src", []string{"# comment", "140.82.112.3 github.com"}, true
		}
		a := newGhTestApp()
		a.runGhHosts()
		waitFixSignal(t, started, "hosts probe start")
		if !a.ghHostsRunning.Peek() || !a.ghRunning.Peek() || a.ghHostsOut.Peek() != "" {
			t.Fatalf("hosts running setup: running=%v/%v out=%q", a.ghHostsRunning.Peek(), a.ghRunning.Peek(), a.ghHostsOut.Peek())
		}
		a.lang.Set(i18n.En)
		a.refreshOutputs()
		if !a.ghHostsRunning.Peek() || a.ghHostsOut.Peek() != "" {
			t.Fatalf("language switch while hosts running: running=%v out=%q", a.ghHostsRunning.Peek(), a.ghHostsOut.Peek())
		}
		close(release)
		waitFixCallback(t, callbacks)()
		enOut := a.ghHostsOut.Peek()
		if a.ghHostsRunning.Peek() || a.ghRunning.Peek() || a.ghHostsErr.Peek() != "" {
			t.Fatalf("hosts completion: running=%v/%v err=%q", a.ghHostsRunning.Peek(), a.ghRunning.Peek(), a.ghHostsErr.Peek())
		}
		if !strings.HasPrefix(enOut, "Source: stub-src\n\n# comment\n140.82.112.3 github.com") {
			t.Fatalf("hosts en output = %q", enOut)
		}
		select {
		case extra := <-callbacks:
			t.Fatalf("hosts completion queued a second postUI callback: %v", extra != nil)
		default:
		}
		a.lang.Set(i18n.ZhHans)
		a.refreshOutputs()
		zhOut := a.ghHostsOut.Peek()
		if !strings.HasPrefix(zhOut, "来源：stub-src\n\n# comment\n140.82.112.3 github.com") || strings.Contains(zhOut, "Source:") {
			t.Fatalf("hosts zh refresh output = %q", zhOut)
		}
	})

	t.Run("hosts-all-fail-error-localized", func(t *testing.T) {
		setupTempGhAppData(t)
		oldHook := postUIHook
		done := make(chan struct{}, 2)
		postUIHook = func(fn func()) {
			fn()
			done <- struct{}{}
		}
		oldProbe := ghHostsProbe
		defer func() {
			postUIHook = oldHook
			ghHostsProbe = oldProbe
		}()
		ghHostsProbe = func() (string, []string, bool) { return "", nil, false }
		a := newGhTestApp()
		a.runGhHosts()
		select {
		case <-done:
		case <-time.After(4 * time.Second):
			t.Fatal("hosts all-fail completion did not arrive within 4s")
		}
		zhErr := a.ghHostsErr.Peek()
		if zhErr != i18n.T(i18n.ZhHans, "err.ghx.hosts_fetch_fail") || a.ghHostsErrRaw == nil || a.ghHostsOut.Peek() != "" || a.ghHostsRunning.Peek() || a.ghRunning.Peek() {
			t.Fatalf("hosts all fail zh: err=%q raw=%v out=%q running=%v/%v", zhErr, a.ghHostsErrRaw, a.ghHostsOut.Peek(), a.ghHostsRunning.Peek(), a.ghRunning.Peek())
		}
		a.lang.Set(i18n.En)
		a.refreshOutputs()
		enErr := a.ghHostsErr.Peek()
		if enErr == zhErr || enErr != i18n.T(i18n.En, "err.ghx.hosts_fetch_fail") || a.ghHostsOut.Peek() != "" {
			t.Fatalf("hosts all fail en refresh: zh=%q en=%q out=%q", zhErr, enErr, a.ghHostsOut.Peek())
		}
	})
}

// TestGhSaveDialogTitleLocalized 覆盖：附件保存对话框标题走 i18n，不再是硬编码中文。
func TestGhSaveDialogTitleLocalized(t *testing.T) {
	oldSave := ghSaveDialog
	defer func() { ghSaveDialog = oldSave }()
	var gotTitle, gotDefault string
	ghSaveDialog = func(opts mygo.SaveDialogOptions) (string, error) {
		gotTitle, gotDefault = opts.Title, opts.DefaultPath
		return "", errors.New("stub cancel")
	}

	a := newGhTestApp()
	a.lang.Set(i18n.En)
	if _, canceled := a.ghPickSavePath("app.zip"); !canceled {
		t.Fatal("dialog error should be treated as cancel")
	}
	if gotTitle != i18n.T(i18n.En, "gh.save_attachment") || gotTitle != "Save attachment" || gotDefault != "app.zip" {
		t.Fatalf("save dialog en opts: title=%q default=%q", gotTitle, gotDefault)
	}
	a.lang.Set(i18n.ZhHans)
	_, _ = a.ghPickSavePath("app.zip")
	if gotTitle != i18n.T(i18n.ZhHans, "gh.save_attachment") || gotTitle != "保存附件" {
		t.Fatalf("save dialog zh title = %q", gotTitle)
	}
}

// TestGhTreeReleaseErrorReLocalizesOnLanguageSwitch 覆盖 Round 2：只有展开仓库的
// Releases 节点错误（无其它 gh 状态）时，切语言 refreshOutputs 也必须重译树节点错误。
func TestGhTreeReleaseErrorReLocalizesOnLanguageSwitch(t *testing.T) {
	setupTempGhAppData(t)
	oldHook := postUIHook
	done := make(chan struct{}, 32)
	postUIHook = func(fn func()) {
		fn()
		done <- struct{}{}
	}
	defer func() { postUIHook = oldHook }()

	origSearch := ghSearchAPI
	origReleases := ghReleasesAPI
	defer func() {
		ghSearchAPI = origSearch
		ghReleasesAPI = origReleases
	}()
	ghSearchAPI = func(url string) ([]byte, error) { return ghSearchBody("lang", 1), nil }
	ghReleasesAPI = func(url string) ([]byte, error) {
		// Releases API 期望 JSON 数组；对象会让 ParseReleases 返回
		// err.ghx.releases_parse 的原始 i18n 错误（含具体解析细节参数）。
		return []byte(`{"message":"not an array"}`), nil
	}

	a := newGhTestApp()
	a.ghQuery.Set("lang")
	a.runGhSearch()
	waitGh(t, done, func() bool { return len(a.ghTree) == 1 && a.ghBrowseMsg.Peek() == "" })
	a.ghToggleRepo(0, false)
	waitGh(t, done, func() bool {
		return len(a.ghTree) == 1 && !a.ghTree[0].Loading && a.ghTree[0].Err != ""
	})
	zhErr := a.ghTree[0].Err
	if a.ghTree[0].ErrRaw == nil || !strings.Contains(zhErr, "Release 数据解析失败") {
		t.Fatalf("release error setup: err=%q raw=%v", zhErr, a.ghTree[0].ErrRaw)
	}

	// 此时 gh 链接转换 / 搜索 / 测速 / hosts 均无输出或错误，仅树节点错误存在。
	a.lang.Set(i18n.En)
	a.refreshOutputs()
	enErr := a.ghTree[0].Err
	if enErr == zhErr || !strings.Contains(enErr, "Failed to parse release data") || a.ghTree[0].ErrRaw == nil {
		t.Fatalf("tree release error not re-localized: zh=%q en=%q raw=%v", zhErr, enErr, a.ghTree[0].ErrRaw)
	}
	a.lang.Set(i18n.ZhHans)
	a.refreshOutputs()
	if got := a.ghTree[0].Err; got != zhErr {
		t.Fatalf("tree release error zh roundtrip = %q, want %q", got, zhErr)
	}
}

// TestGhAPIGetOneResponseSizeLimit 覆盖 Round 2：ghAPIGetOne 用整体 LimitReader
// 限制总响应大小，多行超大响应返回可重译的 err.ghx.api_too_large；正常多行响应原样返回。
func TestGhAPIGetOneResponseSizeLimit(t *testing.T) {
	normalBody := "{\n  \"items\": [\n    {\"full_name\": \"owner/repo\"}\n  ]\n}\n"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(normalBody))
	}))
	defer srv.Close()
	body, err := ghAPIGetOne(context.Background(), srv.Client(), srv.URL)
	if err != nil || string(body) != normalBody {
		t.Fatalf("normal multi-line API response: err=%v body=%q", err, string(body))
	}

	// 每行都很短，但总大小超过 4 MiB 上限：旧的 Scanner 逐行上限无法拦住整体膨胀。
	const line = "{\"id\": \"abcdefghij\"}\n"
	bigLines := maxGhAPIResponseBytes/len(line) + 100
	srvBig := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		chunk := []byte(line)
		for i := 0; i < bigLines; i++ {
			if _, werr := w.Write(chunk); werr != nil {
				return
			}
		}
	}))
	defer srvBig.Close()
	_, err = ghAPIGetOne(context.Background(), srvBig.Client(), srvBig.URL)
	if err == nil {
		t.Fatal("oversized multi-line API response must fail")
	}
	var ie *i18n.Error
	if !errors.As(err, &ie) || ie.Key != "err.ghx.api_too_large" {
		t.Fatalf("oversized response error = %v, want err.ghx.api_too_large", err)
	}
	zh := i18n.FormatError(i18n.ZhHans, err)
	en := i18n.FormatError(i18n.En, err)
	wantZh := i18n.T(i18n.ZhHans, "err.ghx.api_too_large", maxGhAPIResponseBytes>>20)
	wantEn := i18n.T(i18n.En, "err.ghx.api_too_large", maxGhAPIResponseBytes>>20)
	if zh != wantZh || en != wantEn || zh == en {
		t.Fatalf("too-large error localization: zh=%q want=%q en=%q want=%q", zh, wantZh, en, wantEn)
	}
}

func runGhQueuedCallbacksUntil(t *testing.T, callbacks <-chan func(), what string, cond func() bool) {
	t.Helper()
	deadline := time.After(4 * time.Second)
	for !cond() {
		select {
		case cb := <-callbacks:
			cb()
		case <-deadline:
			t.Fatalf("%s: condition not reached within 4s", what)
		}
	}
}

// TestGhStaleReleasesAcrossNewSearchDoNotOverwrite 覆盖 Round 3 Important：
// 搜索 A → 展开 A 节点 0（慢 Releases 请求，RefreshGen=1）→ 新搜索 B → 展开 B 节点 0
// （RefreshGen 同样为 1）→ B 响应先回、A 响应晚到。旧树响应（成功或错误）必须被全局
// 树代次丢弃，不能覆盖 B 节点 Releases，也不能把旧错误写到 B 节点。
func TestGhStaleReleasesAcrossNewSearchDoNotOverwrite(t *testing.T) {
	cases := []struct {
		name     string
		lateBody []byte
		lateErr  error
	}{
		{
			name:     "late-success",
			lateBody: []byte(`[{"tag_name":"A-v1","name":"A release","assets":[{"name":"a.zip","size":1,"browser_download_url":"https://github.com/repoA-0/repo/releases/download/A-v1/a.zip"}]}]`),
		},
		{
			name:    "late-error",
			lateErr: i18n.E("err.ghx.api_rate"),
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			setupTempGhAppData(t)
			oldHook := postUIHook
			callbacks := make(chan func(), 32)
			postUIHook = func(fn func()) { callbacks <- fn }
			origSearch, origReleases := ghSearchAPI, ghReleasesAPI
			defer func() {
				postUIHook = oldHook
				ghSearchAPI = origSearch
				ghReleasesAPI = origReleases
			}()

			ghSearchAPI = func(url string) ([]byte, error) {
				switch {
				case strings.Contains(url, "q=repoA"):
					return ghSearchBody("repoA", 1), nil
				case strings.Contains(url, "q=repoB"):
					return ghSearchBody("repoB", 1), nil
				default:
					return []byte(`{"items":[]}`), nil
				}
			}
			startedA := make(chan struct{}, 1)
			startedB := make(chan struct{}, 1)
			releaseA := make(chan struct{})
			releaseB := make(chan struct{})
			ghReleasesAPI = func(url string) ([]byte, error) {
				switch {
				case strings.Contains(url, "repoA-0/repo"):
					startedA <- struct{}{}
					<-releaseA
					return tc.lateBody, tc.lateErr
				case strings.Contains(url, "repoB-0/repo"):
					startedB <- struct{}{}
					<-releaseB
					return []byte(`[{"tag_name":"B-v1","name":"B release","assets":[{"name":"b.zip","size":2,"browser_download_url":"https://github.com/repoB-0/repo/releases/download/B-v1/b.zip"}]}]`), nil
				}
				return nil, errors.New("unexpected releases url: " + url)
			}

			a := newGhTestApp()
			// 搜索 A 并展开 A 节点 0：慢请求挂起，RefreshGen=1。
			a.ghQuery.Set("repoA")
			a.runGhSearch()
			runGhQueuedCallbacksUntil(t, callbacks, "search A loaded", func() bool {
				return len(a.ghTree) == 1 && a.ghQueryText == "repoA" &&
					a.ghTree[0].Repo.FullName == "repoA-0/repo" && a.ghBrowseMsg.Peek() == ""
			})
			a.ghToggleRepo(0, false)
			waitFixSignal(t, startedA, "A releases request start")
			if a.ghTree[0].RefreshGen != 1 || !a.ghTree[0].Loading {
				t.Fatalf("A node setup: refreshGen=%d loading=%v", a.ghTree[0].RefreshGen, a.ghTree[0].Loading)
			}

			// 新搜索 B 替换树并展开 B 节点 0：RefreshGen 同样从 1 开始（仅靠节点代次不够）。
			a.ghQuery.Set("repoB")
			a.runGhSearch()
			runGhQueuedCallbacksUntil(t, callbacks, "search B loaded", func() bool {
				return len(a.ghTree) == 1 && a.ghQueryText == "repoB" &&
					a.ghTree[0].Repo.FullName == "repoB-0/repo" && a.ghBrowseMsg.Peek() == ""
			})
			a.ghToggleRepo(0, false)
			waitFixSignal(t, startedB, "B releases request start")
			if a.ghTree[0].RefreshGen != 1 || !a.ghTree[0].Loading {
				t.Fatalf("B node setup: refreshGen=%d loading=%v", a.ghTree[0].RefreshGen, a.ghTree[0].Loading)
			}

			// B 响应先回：B 节点拿到 B releases。
			close(releaseB)
			runGhQueuedCallbacksUntil(t, callbacks, "B releases applied", func() bool {
				return len(a.ghTree) == 1 && !a.ghTree[0].Loading && a.ghTree[0].Releases != nil
			})
			if got := a.ghTree[0].Releases; len(got) != 1 || got[0].TagName != "B-v1" || got[0].Assets[0].Name != "b.zip" {
				t.Fatalf("B releases setup: %+v", got)
			}

			// A 的慢响应后到：必须被全局树代次丢弃。
			close(releaseA)
			select {
			case cb := <-callbacks:
				cb()
			case <-time.After(4 * time.Second):
				t.Fatal("stale A releases callback did not arrive within 4s")
			}

			n := a.ghTree[0]
			if n.Repo.FullName != "repoB-0/repo" || n.Loading {
				t.Fatalf("B node identity/loading changed by stale response: repo=%q loading=%v", n.Repo.FullName, n.Loading)
			}
			if len(n.Releases) != 1 || n.Releases[0].TagName != "B-v1" || n.Releases[0].Assets[0].Name != "b.zip" {
				t.Fatalf("stale A releases overwrote B node: %+v", n.Releases)
			}
			if n.Err != "" || n.ErrRaw != nil {
				t.Fatalf("stale A response leaked error onto B node: err=%q raw=%v", n.Err, n.ErrRaw)
			}
			if a.ghBrowseErr.Peek() != "" || a.ghBrowseErrR != nil {
				t.Fatalf("stale A response leaked browse error: err=%q raw=%v", a.ghBrowseErr.Peek(), a.ghBrowseErrR)
			}
		})
	}
}
