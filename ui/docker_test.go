//go:build !js

package ui

import (
	"context"
	"errors"
	"fmt"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	mgo "github.com/egoist/mygo/ui"

	"github.com/lishuangquan1987/tol/internal/i18n"
	"github.com/lishuangquan1987/tol/internal/platform"
	"github.com/lishuangquan1987/tol/internal/tools/dockerx"
)

func stubDockerPostUI(t *testing.T) (chan struct{}, func()) {
	t.Helper()
	old := postUIHook
	done := make(chan struct{}, 4096)
	postUIHook = func(fn func()) {
		fn()
		select {
		case done <- struct{}{}:
		default:
		}
	}
	return done, func() { postUIHook = old }
}

type dockerEnvStub struct {
	mu    sync.Mutex
	env   platform.DockerEnv
	calls int
}

func (s *dockerEnvStub) probe() platform.DockerEnv {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.calls++
	return s.env
}

func (s *dockerEnvStub) set(e platform.DockerEnv) {
	s.mu.Lock()
	s.env = e
	s.mu.Unlock()
}

func (s *dockerEnvStub) get() platform.DockerEnv {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.env
}

func (s *dockerEnvStub) probeCalls() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.calls
}

func TestDockerEnvProbeAndOneClickInstallFlow(t *testing.T) {
	setupTempGhAppData(t)
	done, restorePost := stubDockerPostUI(t)
	defer restorePost()
	oldProbe, oldWSL, oldEngine, oldDaemon := dockerProbeFn, dockerInstallWSLFn, dockerInstallEngineFn, dockerStartDaemonFn
	defer func() {
		dockerProbeFn, dockerInstallWSLFn, dockerInstallEngineFn, dockerStartDaemonFn = oldProbe, oldWSL, oldEngine, oldDaemon
	}()

	stub := &dockerEnvStub{env: platform.DockerEnv{OS: "windows"}}
	dockerProbeFn = stub.probe
	var wslCalls, engineCalls, daemonCalls int
	dockerInstallWSLFn = func(ctx context.Context, distro string, onLine func(string)) (int, error) {
		wslCalls++
		if distro != platform.DefaultWSLDistro {
			t.Errorf("install WSL distro = %q, want %q", distro, platform.DefaultWSLDistro)
		}
		onLine("Installing WSL and Ubuntu-24.04...")
		stub.set(platform.DockerEnv{OS: "windows", WSLInstalled: true, WSLDistro: "Ubuntu-24.04"})
		return 0, nil
	}
	dockerInstallEngineFn = func(ctx context.Context, env platform.DockerEnv, onLine func(string)) (int, error) {
		engineCalls++
		onLine("Installing Docker Engine...")
		stub.set(platform.DockerEnv{OS: "windows", WSLInstalled: true, WSLDistro: "Ubuntu-24.04", DockerInstalled: true, ClientVersion: "29.4.1"})
		return 0, nil
	}
	dockerStartDaemonFn = func(ctx context.Context, env platform.DockerEnv, onLine func(string)) (int, error) {
		daemonCalls++
		onLine("Starting docker service...")
		stub.set(platform.DockerEnv{OS: "windows", WSLInstalled: true, WSLDistro: "Ubuntu-24.04", DockerInstalled: true, ClientVersion: "29.4.1", DaemonRunning: true, ServerVersion: "29.4.1"})
		return 0, nil
	}

	a := newGhTestApp()
	a.ensureDockerEnv(false)
	waitGh(t, done, func() bool { return a.docker.envChecked && !a.docker.envChecking })
	if a.docker.env.WSLInstalled || a.docker.env.DockerInstalled {
		t.Fatalf("initial env = %+v", a.docker.env)
	}
	if stub.probeCalls() != 1 {
		t.Fatalf("probe calls = %d", stub.probeCalls())
	}

	a.dockerInstallWSL()
	if !a.docker.jobRunning || a.docker.jobKind != dockerJobInstallWSL {
		t.Fatalf("install WSL job not started: running=%v kind=%q", a.docker.jobRunning, a.docker.jobKind)
	}
	waitGh(t, done, func() bool {
		return !a.docker.jobRunning && a.docker.jobStatus == "success" && a.docker.env.WSLInstalled && a.docker.env.WSLDistro != ""
	})
	if wslCalls != 1 {
		t.Errorf("install WSL calls = %d", wslCalls)
	}
	if !strings.Contains(a.docker.log, "$ wsl.exe --install -d Ubuntu-24.04 --no-launch") {
		t.Errorf("WSL install log missing command: %q", a.docker.log)
	}
	if !strings.Contains(a.docker.log, "Installing WSL and Ubuntu-24.04...") {
		t.Errorf("WSL install log missing streamed command output: %q", a.docker.log)
	}

	a.dockerInstallEngine()
	waitGh(t, done, func() bool {
		// 等最终状态落定：postUIHook 同步回调下 jobRunning 与 jobStatus 分两步写，
		// 只看 jobRunning 可能在 jobStatus 还没写完时提前返回，读到旧的 running。
		return !a.docker.jobRunning && a.docker.jobStatus == "failed" && a.docker.env.DockerInstalled && !a.docker.env.DaemonRunning
	})
	if engineCalls != 1 {
		t.Errorf("install Docker calls = %d", engineCalls)
	}
	// 安装命令结束但守护进程仍未启动：明确提示未就绪，随后由「启动 Docker 服务」接手。
	if a.docker.jobStatus != "failed" || a.docker.jobErr == nil ||
		!strings.Contains(a.errText(a.docker.jobErr), "Docker 环境仍未就绪") {
		t.Errorf("install-not-ready state: status=%q err=%v", a.docker.jobStatus, a.docker.jobErr)
	}
	if !strings.Contains(a.docker.log, "get.docker.com") || !strings.Contains(a.docker.log, "Installing Docker Engine...") {
		t.Errorf("install Docker log = %q", a.docker.log)
	}
	if !strings.Contains(a.docker.log, "$ wsl.exe -d Ubuntu-24.04 -u root -e sh -c") {
		t.Errorf("install Docker log missing actual command: %q", a.docker.log)
	}

	a.dockerStartDaemon()
	waitGh(t, done, func() bool {
		return !a.docker.jobRunning && a.docker.jobStatus == "success" && a.docker.env.Ready()
	})
	if daemonCalls != 1 {
		t.Errorf("start daemon calls = %d", daemonCalls)
	}
	if !strings.Contains(a.docker.log, "systemctl start docker") || !strings.Contains(a.docker.log, "Starting docker service...") {
		t.Errorf("start daemon log = %q", a.docker.log)
	}
	if a.docker.jobTarget != "Ubuntu-24.04" {
		t.Errorf("jobTarget = %q", a.docker.jobTarget)
	}
}

func TestDockerEnvRecheckInvalidatesStaleProbe(t *testing.T) {
	setupTempGhAppData(t)
	done, restorePost := stubDockerPostUI(t)
	defer restorePost()
	oldProbe := dockerProbeFn
	defer func() { dockerProbeFn = oldProbe }()

	firstStarted := make(chan struct{})
	releaseFirst := make(chan struct{})
	var mu sync.Mutex
	calls := 0
	dockerProbeFn = func() platform.DockerEnv {
		mu.Lock()
		calls++
		n := calls
		mu.Unlock()
		if n == 1 {
			close(firstStarted)
			<-releaseFirst
			return platform.DockerEnv{OS: "linux", DockerInstalled: true, DaemonRunning: true}
		}
		return platform.DockerEnv{OS: "linux"}
	}
	a := newGhTestApp()
	a.ensureDockerEnv(false)
	<-firstStarted
	a.ensureDockerEnv(true) // 第二次探测：应使第一次迟到结果失效
	waitGh(t, done, func() bool {
		return a.docker.envChecked && !a.docker.envChecking && a.docker.env.OS == "linux" && !a.docker.env.DockerInstalled
	})
	close(releaseFirst)
	time.Sleep(80 * time.Millisecond)
	if a.docker.env.DockerInstalled || a.docker.env.DaemonRunning {
		t.Fatalf("stale probe overwrote newer env: %+v", a.docker.env)
	}
}

func TestDockerSearchPaginationSelectionAndTags(t *testing.T) {
	setupTempGhAppData(t)
	done, restorePost := stubDockerPostUI(t)
	defer restorePost()
	oldSearch, oldTags := dockerSearchFn, dockerTagsFn
	defer func() { dockerSearchFn, dockerTagsFn = oldSearch, oldTags }()

	var mu sync.Mutex
	var searchCalls []struct {
		q    string
		page int
	}
	var tagsCalls []string
	makeImg := func(i int) dockerx.Image {
		return dockerx.Image{Registry: "docker.io", Namespace: "library", Name: fmt.Sprintf("img%02d", i), Official: true, PullCount: int64(i + 1), Stars: i}
	}
	dockerSearchFn = func(q string, page int) (dockerx.SearchPage, error) {
		mu.Lock()
		searchCalls = append(searchCalls, struct {
			q    string
			page int
		}{q, page})
		mu.Unlock()
		if page == 1 {
			items := make([]dockerx.Image, 0, 15)
			for i := 0; i < 15; i++ {
				items = append(items, makeImg(i))
			}
			return dockerx.SearchPage{Total: 16, Items: items}, nil
		}
		return dockerx.SearchPage{Total: 16, Items: []dockerx.Image{makeImg(15)}}, nil
	}
	dockerTagsFn = func(img dockerx.Image, page int) (dockerx.TagPage, error) {
		mu.Lock()
		tagsCalls = append(tagsCalls, img.Repository())
		mu.Unlock()
		return dockerx.TagPage{Total: 3, Tags: []dockerx.Tag{
			{Name: "1.27", Size: 1000, LastUpdated: "2026-12-20T00:00:00Z"},
			{Name: "latest", Size: 2000, LastUpdated: "2026-12-21T00:00:00Z"},
			{Name: "alpine", Size: 500, LastUpdated: "2026-12-19T00:00:00Z"},
		}}, nil
	}

	a := newGhTestApp()
	a.docker.query.Set("nginx")
	a.runDockerSearch()
	waitGh(t, done, func() bool {
		return !a.docker.searching && len(a.docker.results) == 15 && a.docker.total == 16 && a.docker.hasMore
	})
	if a.docker.page != 1 || a.docker.searchQuery != "nginx" {
		t.Fatalf("search state page=%d query=%q", a.docker.page, a.docker.searchQuery)
	}
	if a.docker.selected != -1 || len(a.docker.tags) != 0 {
		t.Fatalf("new search should reset selection: selected=%d tags=%d", a.docker.selected, len(a.docker.tags))
	}

	a.dockerSearchMore()
	waitGh(t, done, func() bool {
		return !a.docker.searching && len(a.docker.results) == 16 && a.docker.page == 2 && !a.docker.hasMore
	})
	mu.Lock()
	if len(searchCalls) != 2 || searchCalls[0].q != "nginx" || searchCalls[0].page != 1 || searchCalls[1].page != 2 {
		t.Fatalf("search calls = %+v", searchCalls)
	}
	mu.Unlock()

	a.dockerSelectImage(0)
	waitGh(t, done, func() bool {
		return !a.docker.tagsLoading && len(a.docker.tags) == 3 && a.docker.tagsFor == "library/img00"
	})
	if a.docker.selected != 0 || a.docker.tag != "latest" {
		t.Fatalf("selection selected=%d tag=%q", a.docker.selected, a.docker.tag)
	}
	a.dockerSelectTag("1.27")
	if a.docker.tag != "1.27" {
		t.Fatalf("tag = %q", a.docker.tag)
	}
	a.dockerSelectImage(1)
	waitGh(t, done, func() bool {
		return !a.docker.tagsLoading && a.docker.tagsFor == "library/img01" && a.docker.selected == 1 && a.docker.tag == "latest"
	})
	mu.Lock()
	if len(tagsCalls) != 2 || tagsCalls[0] != "library/img00" || tagsCalls[1] != "library/img01" {
		t.Fatalf("tags calls = %+v", tagsCalls)
	}
	mu.Unlock()

	// 空关键字：本地化错误 + 清空结果 / 选择。
	a.docker.query.Set("   ")
	a.runDockerSearch()
	if a.docker.searchErr == nil || a.docker.results != nil || a.docker.selected != -1 || a.docker.searching || a.docker.hasMore {
		t.Fatalf("empty query state err=%v results=%d selected=%d searching=%v hasMore=%v", a.docker.searchErr, len(a.docker.results), a.docker.selected, a.docker.searching, a.docker.hasMore)
	}
	if got := a.errText(a.docker.searchErr); got != i18n.T(i18n.ZhHans, "err.docker.empty_query") {
		t.Errorf("empty query err = %q", got)
	}

	// 搜索失败：保留错误且不保留旧结果。
	dockerSearchFn = func(q string, page int) (dockerx.SearchPage, error) {
		return dockerx.SearchPage{}, i18n.E("err.docker.search_all_fail")
	}
	a.docker.query.Set("fail")
	a.runDockerSearch()
	waitGh(t, done, func() bool { return !a.docker.searching && a.docker.searchErr != nil })
	if len(a.docker.results) != 0 || a.docker.total != 0 || a.docker.hasMore {
		t.Fatalf("failed search kept old state: results=%d total=%d hasMore=%v", len(a.docker.results), a.docker.total, a.docker.hasMore)
	}
}

func TestDockerStaleSearchAndTagsDropped(t *testing.T) {
	setupTempGhAppData(t)
	done, restorePost := stubDockerPostUI(t)
	defer restorePost()
	oldSearch, oldTags := dockerSearchFn, dockerTagsFn
	defer func() { dockerSearchFn, dockerTagsFn = oldSearch, oldTags }()

	// 慢搜索先开始，快搜索后开始；慢响应迟到不能覆盖新结果。
	started := make(chan struct{})
	release := make(chan struct{})
	var once sync.Once
	dockerSearchFn = func(q string, page int) (dockerx.SearchPage, error) {
		if q == "slow" {
			once.Do(func() { close(started) })
			<-release
			return dockerx.SearchPage{Total: 1, Items: []dockerx.Image{{Namespace: "library", Name: "slow"}}}, nil
		}
		return dockerx.SearchPage{Total: 1, Items: []dockerx.Image{{Namespace: "library", Name: "fast"}}}, nil
	}
	a := newGhTestApp()
	a.docker.query.Set("slow")
	a.runDockerSearch()
	<-started
	a.docker.query.Set("fast")
	a.runDockerSearch()
	waitGh(t, done, func() bool {
		return !a.docker.searching && len(a.docker.results) == 1 && a.docker.results[0].Name == "fast"
	})
	close(release)
	time.Sleep(80 * time.Millisecond)
	if len(a.docker.results) != 1 || a.docker.results[0].Name != "fast" || a.docker.searchQuery != "fast" {
		t.Fatalf("stale search overwrote new results: %+v query=%q", a.docker.results, a.docker.searchQuery)
	}

	// 慢标签先请求，切换镜像后快标签返回；慢标签迟到不能覆盖当前镜像的标签。
	dockerSearchFn = func(q string, page int) (dockerx.SearchPage, error) {
		return dockerx.SearchPage{Total: 2, Items: []dockerx.Image{{Namespace: "library", Name: "slow"}, {Namespace: "library", Name: "fast"}}}, nil
	}
	tagStarted := make(chan struct{})
	tagRelease := make(chan struct{})
	var tagOnce sync.Once
	dockerTagsFn = func(img dockerx.Image, page int) (dockerx.TagPage, error) {
		if img.Name == "slow" {
			tagOnce.Do(func() { close(tagStarted) })
			<-tagRelease
			return dockerx.TagPage{Total: 1, Tags: []dockerx.Tag{{Name: "slowtag"}}}, nil
		}
		return dockerx.TagPage{Total: 1, Tags: []dockerx.Tag{{Name: "fasttag"}}}, nil
	}
	a.docker.query.Set("images")
	a.runDockerSearch()
	waitGh(t, done, func() bool { return len(a.docker.results) == 2 && !a.docker.searching })
	a.dockerSelectImage(0)
	<-tagStarted
	a.dockerSelectImage(1)
	waitGh(t, done, func() bool {
		return !a.docker.tagsLoading && a.docker.tagsFor == "library/fast" && len(a.docker.tags) == 1 && a.docker.tags[0].Name == "fasttag" && a.docker.selected == 1
	})
	close(tagRelease)
	time.Sleep(80 * time.Millisecond)
	if a.docker.selected != 1 || a.docker.tagsFor != "library/fast" || len(a.docker.tags) != 1 || a.docker.tags[0].Name != "fasttag" {
		t.Fatalf("stale tags overwrote selection: selected=%d tagsFor=%q tags=%+v", a.docker.selected, a.docker.tagsFor, a.docker.tags)
	}
}

func newDockerReadyApp(t *testing.T) *App {
	t.Helper()
	a := newGhTestApp()
	a.docker.env = platform.DockerEnv{OS: "windows", WSLInstalled: true, WSLDistro: "Ubuntu-24.04", DockerInstalled: true, ClientVersion: "29.4.1", DaemonRunning: true, ServerVersion: "29.4.1"}
	a.docker.envChecked = true
	a.docker.results = []dockerx.Image{{Registry: "docker.io", Namespace: "library", Name: "nginx", Official: true}}
	a.docker.searchQuery = "nginx"
	a.docker.page = 1
	a.docker.total = 1
	a.docker.selected = 0
	a.docker.tag = "1.27"
	return a
}

func TestDockerPullDirectSuccessFailureAndGuard(t *testing.T) {
	setupTempGhAppData(t)
	done, restorePost := stubDockerPostUI(t)
	defer restorePost()
	oldRun := dockerRunFn
	defer func() { dockerRunFn = oldRun }()

	var mu sync.Mutex
	var calls [][]string
	var mode string
	dockerRunFn = func(ctx context.Context, env platform.DockerEnv, args []string, onLine func(string)) (int, error) {
		mu.Lock()
		calls = append(calls, append([]string(nil), args...))
		m := mode
		mu.Unlock()
		if m == "fail" {
			onLine("Error response from daemon: pull access denied")
			return 1, errors.New("exit status 1")
		}
		onLine("pulling layers...")
		onLine("Pull complete")
		return 0, nil
	}
	a := newDockerReadyApp(t)
	a.dockerPull()
	if !a.docker.jobRunning || a.docker.jobKind != dockerJobPull || a.docker.jobTarget != "nginx:1.27" {
		t.Fatalf("pull job: running=%v kind=%q target=%q", a.docker.jobRunning, a.docker.jobKind, a.docker.jobTarget)
	}
	waitGh(t, done, func() bool { return !a.docker.jobRunning && a.docker.jobStatus == "success" })
	mu.Lock()
	if len(calls) != 1 || strings.Join(calls[0], " ") != "pull nginx:1.27" {
		t.Fatalf("pull calls = %+v", calls)
	}
	mu.Unlock()
	pullCmd := "$ docker pull nginx:1.27"
	if runtime.GOOS == "windows" {
		pullCmd = "$ wsl.exe -d Ubuntu-24.04 -u root -e docker pull nginx:1.27"
	}
	for _, want := range []string{pullCmd, "pulling layers...", "Pull complete"} {
		if !strings.Contains(a.docker.log, want) {
			t.Errorf("pull log missing %q: %q", want, a.docker.log)
		}
	}

	// 拉取失败：保留完整输出并给出本地化错误。
	mode = "fail"
	a.dockerPull()
	waitGh(t, done, func() bool { return !a.docker.jobRunning && a.docker.jobStatus == "failed" })
	if a.docker.jobErr == nil || !strings.Contains(a.errText(a.docker.jobErr), "拉取 nginx:1.27 失败") {
		t.Errorf("pull failure err = %v", a.docker.jobErr)
	}
	if !strings.Contains(a.docker.log, "pull access denied") {
		t.Errorf("failed pull lost output: %q", a.docker.log)
	}

	// 环境未就绪时入口直接拒绝（不会偷偷执行命令）。
	mode = ""
	mu.Lock()
	calls = nil
	mu.Unlock()
	a.docker.env.DaemonRunning = false
	a.docker.jobStatus = ""
	a.dockerPull()
	if a.docker.jobRunning {
		t.Fatal("pull must not start when env is not ready")
	}
	mu.Lock()
	if len(calls) != 0 {
		t.Fatalf("commands ran while env not ready: %+v", calls)
	}
	mu.Unlock()
}

func TestDockerPullTolMirrorFallbackTagAndAllFail(t *testing.T) {
	setupTempGhAppData(t)
	done, restorePost := stubDockerPostUI(t)
	defer restorePost()
	oldRun := dockerRunFn
	defer func() { dockerRunFn = oldRun }()
	oldSpeeds := dockerMirrorSpeedsFn
	defer func() { dockerMirrorSpeedsFn = oldSpeeds }()
	mirrors := dockerx.Mirrors()
	// 本测试只验证镜像站拉取失败后的回退顺序；测速用确定性桩保持原清单顺序。
	dockerMirrorSpeedsFn = func(ctx context.Context, img dockerx.Image, tag string) []dockerMirrorSpeed {
		out := make([]dockerMirrorSpeed, 0, len(mirrors))
		for i, host := range mirrors {
			out = append(out, dockerMirrorSpeed{Host: host, BPS: float64(len(mirrors)-i) * 1024, OK: true})
		}
		return out
	}

	var mu sync.Mutex
	var calls [][]string
	var output []string
	dockerRunFn = func(ctx context.Context, env platform.DockerEnv, args []string, onLine func(string)) (int, error) {
		mu.Lock()
		calls = append(calls, append([]string(nil), args...))
		n := len(calls)
		mu.Unlock()
		output = append(output, "out"+fmt.Sprint(n))
		if n == 1 {
			onLine("first mirror failed")
			return 1, errors.New("exit status 1")
		}
		onLine("pull ok " + fmt.Sprint(n))
		return 0, nil
	}
	a := newDockerReadyApp(t)
	a.dockerPullTol()
	waitGh(t, done, func() bool { return !a.docker.jobRunning && a.docker.jobStatus == "success" })
	mu.Lock()
	got := calls
	mu.Unlock()
	if len(got) != 3 {
		t.Fatalf("tol pull calls = %+v", got)
	}
	want0 := strings.Join([]string{"pull", "docker.1ms.run/library/nginx:1.27"}, " ")
	want1 := strings.Join([]string{"pull", mirrors[1] + "/library/nginx:1.27"}, " ")
	want2 := strings.Join([]string{"tag", mirrors[1] + "/library/nginx:1.27", "nginx:1.27"}, " ")
	for i, want := range []string{want0, want1, want2} {
		if got := strings.Join(got[i], " "); got != want {
			t.Errorf("tol call[%d] = %q want %q", i, got, want)
		}
	}
	for _, want := range []string{
		"docker pull docker.1ms.run/library/nginx:1.27",
		"docker pull " + mirrors[1] + "/library/nginx:1.27",
		"docker tag " + mirrors[1] + "/library/nginx:1.27 nginx:1.27",
		"first mirror failed", "pull ok 2",
	} {
		if !strings.Contains(a.docker.log, want) {
			t.Errorf("tol log missing %q: %q", want, a.docker.log)
		}
	}
	if a.docker.jobKind != dockerJobTolPull || a.docker.jobTarget != "nginx:1.27" {
		t.Errorf("tol job kind=%q target=%q", a.docker.jobKind, a.docker.jobTarget)
	}

	// 所有镜像站失败 → 官方直连兜底；直连也失败 → 汇总错误并保留全部输出。
	dockerRunFn = func(ctx context.Context, env platform.DockerEnv, args []string, onLine func(string)) (int, error) {
		mu.Lock()
		calls = append(calls, append([]string(nil), args...))
		mu.Unlock()
		onLine("mirror error: " + strings.Join(args, " "))
		return 1, errors.New("exit status 1")
	}
	mu.Lock()
	calls = nil
	mu.Unlock()
	a.dockerPullTol()
	waitGh(t, done, func() bool { return !a.docker.jobRunning && a.docker.jobStatus == "failed" })
	mu.Lock()
	got = calls
	mu.Unlock()
	if len(got) != len(mirrors)+1 {
		t.Fatalf("all-fail tol calls = %d want %d: %+v", len(got), len(mirrors)+1, got)
	}
	last := strings.Join(got[len(got)-1], " ")
	if last != "pull nginx:1.27" {
		t.Errorf("last fallback = %q", last)
	}
	if a.docker.jobErr == nil || !strings.Contains(a.errText(a.docker.jobErr), "镜像站与官方直连都未能拉取 nginx:1.27") {
		t.Errorf("all-fail err = %v", a.docker.jobErr)
	}
	if strings.Count(a.docker.log, "$ ") != len(mirrors)+1 {
		t.Errorf("expected %d command headers in log: %q", len(mirrors)+1, a.docker.log)
	}
}

func TestDockerPullCancelReallyCancelsJob(t *testing.T) {
	setupTempGhAppData(t)
	done, restorePost := stubDockerPostUI(t)
	defer restorePost()
	oldRun := dockerRunFn
	defer func() { dockerRunFn = oldRun }()
	started := make(chan struct{})
	dockerRunFn = func(ctx context.Context, env platform.DockerEnv, args []string, onLine func(string)) (int, error) {
		close(started)
		<-ctx.Done()
		return -1, ctx.Err()
	}
	a := newDockerReadyApp(t)
	a.dockerPull()
	<-started
	waitGh(t, done, func() bool { return a.docker.jobRunning })
	a.dockerCancelJob()
	waitGh(t, done, func() bool { return !a.docker.jobRunning && a.docker.jobStatus == "canceled" })
	if a.docker.jobErr != nil {
		t.Errorf("canceled job should not keep error: %v", a.docker.jobErr)
	}
}

func TestDockerRenameValidationCommandsAndRmiFailure(t *testing.T) {
	setupTempGhAppData(t)
	done, restorePost := stubDockerPostUI(t)
	defer restorePost()
	oldRun := dockerRunFn
	defer func() { dockerRunFn = oldRun }()

	var mu sync.Mutex
	var calls [][]string
	failRmi := false
	dockerRunFn = func(ctx context.Context, env platform.DockerEnv, args []string, onLine func(string)) (int, error) {
		mu.Lock()
		calls = append(calls, append([]string(nil), args...))
		mu.Unlock()
		if args[0] == "rmi" && failRmi {
			onLine("Error response from daemon: conflict: unable to delete image (must be forced) - image is being used by stopped container")
			return 1, errors.New("exit status 1")
		}
		onLine("ok: " + strings.Join(args, " "))
		return 0, nil
	}
	a := newDockerReadyApp(t)

	// 非法目标：本地化错误、不执行命令。
	a.docker.rename.Set("Bad Name")
	a.dockerRename()
	if a.docker.renameErr == nil || a.docker.jobRunning {
		t.Fatalf("bad target: renameErr=%v running=%v", a.docker.renameErr, a.docker.jobRunning)
	}
	mu.Lock()
	if len(calls) != 0 {
		t.Fatalf("invalid target executed commands: %+v", calls)
	}
	mu.Unlock()

	// 与原引用相同：不执行命令。
	a.docker.rename.Set("nginx:1.27")
	a.dockerRename()
	if a.docker.renameErr == nil || a.docker.jobRunning {
		t.Fatalf("same ref: renameErr=%v running=%v", a.docker.renameErr, a.docker.jobRunning)
	}

	// 合法目标（省略标签补 :latest）：tag → rmi，成功后清空输入。
	a.docker.rename.Set("myorg/web")
	a.dockerRename()
	if !a.docker.jobRunning || a.docker.jobKind != dockerJobRename || a.docker.jobTarget != "nginx:1.27 → myorg/web:latest" {
		t.Fatalf("rename job: running=%v kind=%q target=%q", a.docker.jobRunning, a.docker.jobKind, a.docker.jobTarget)
	}
	waitGh(t, done, func() bool { return !a.docker.jobRunning && a.docker.jobStatus == "success" })
	mu.Lock()
	got := append([][]string(nil), calls...)
	mu.Unlock()
	if len(got) != 2 || strings.Join(got[0], " ") != "tag nginx:1.27 myorg/web:latest" || strings.Join(got[1], " ") != "rmi nginx:1.27" {
		t.Fatalf("rename calls = %+v", got)
	}
	for _, want := range []string{"docker tag nginx:1.27 myorg/web:latest", "docker rmi nginx:1.27", "ok: tag nginx:1.27 myorg/web:latest"} {
		if !strings.Contains(a.docker.log, want) {
			t.Errorf("rename log missing %q: %q", want, a.docker.log)
		}
	}
	if a.docker.rename.Peek() != "" {
		t.Errorf("rename input should clear after success: %q", a.docker.rename.Peek())
	}

	// rmi 失败：新标签已创建但旧标签仍在，需要明确说明而不是笼统失败。
	mu.Lock()
	calls = nil
	mu.Unlock()
	failRmi = true
	a.docker.rename.Set("myorg/web2:1.0")
	a.dockerRename()
	waitGh(t, done, func() bool { return !a.docker.jobRunning && a.docker.jobStatus == "failed" })
	if a.docker.jobErr == nil || !strings.Contains(a.errText(a.docker.jobErr), "删除旧标签 nginx:1.27 失败") {
		t.Errorf("rmi failure err = %v", a.docker.jobErr)
	}
	if a.docker.rename.Peek() == "" {
		t.Error("rename input should stay after failure")
	}
	if !strings.Contains(a.docker.log, "being used by stopped container") {
		t.Errorf("rmi failure lost output: %q", a.docker.log)
	}
}

func TestDockerViewRendersEnvironmentSearchResultsAndActions(t *testing.T) {
	setupTempGhAppData(t)
	a := newDockerReadyApp(t)
	a.docker.results = []dockerx.Image{
		{Registry: "docker.io", Namespace: "library", Name: "nginx", Description: "Official build of Nginx.", Official: true, PullCount: 13764024560, Stars: 21450},
		{Registry: "docker.io", Namespace: "bitnami", Name: "redis", Description: "Bitnami Redis", PullCount: 123456, Stars: 77},
	}
	a.docker.total = 2
	a.docker.tags = []dockerx.Tag{{Name: "latest", Size: 180 << 20, LastUpdated: "2026-12-21T12:00:00Z"}, {Name: "1.27", Size: 175 << 20}}
	a.docker.tagsFor = "library/nginx"
	a.docker.tag = "latest"
	a.docker.hasMore = false
	a.selected.Set("docker")

	tt := mgo.NewTester(a.View, 1184, 1000)
	tt.Frame()
	texts := strings.Join(tt.Texts(), " | ")
	for _, want := range []string{
		"Docker 镜像", "Docker 环境", "Docker 环境已就绪", "搜索 Docker Hub 镜像",
		"已显示 2 / 共 2 个镜像", "nginx", "bitnami/redis", "Official build of Nginx.",
		"官方", "已选中", "标签", "当前引用：nginx:latest",
		"拉取镜像", "TOL 加速拉取", "重命名镜像",
	} {
		if !strings.Contains(texts, want) {
			t.Errorf("docker view missing %q: %s", want, texts)
		}
	}
	if !tt.HasExactText("拉取镜像") || !tt.HasExactText("TOL 加速拉取") || !tt.HasExactText("重命名镜像") {
		t.Errorf("docker action buttons should be rendered")
	}
	tt.Close()

	// 手机视口也能完整渲染（不要求所有内容同屏）。
	tm := mgo.NewTester(a.View, 390, 844)
	tm.Frame()
	mtexts := strings.Join(tm.Texts(), " | ")
	if !strings.Contains(mtexts, "搜索 Docker Hub 镜像") {
		t.Errorf("mobile docker view missing search title: %s", mtexts)
	}
	for _, label := range []string{"搜索 Docker Hub 镜像", "拉取镜像", "TOL 加速拉取", "重命名镜像"} {
		if r, ok := tm.Find(label); ok && (r.X < 0 || r.X+r.W > 390.5) {
			t.Errorf("mobile docker view %q overflows viewport: x=%.0f w=%.0f", label, r.X, r.W)
		}
	}
	tm.Close()

	// 环境缺失（Windows 未安装 WSL）时给出安装入口与说明。
	a2 := newGhTestApp()
	a2.docker.env = platform.DockerEnv{OS: "windows"}
	a2.docker.envChecked = true
	a2.selected.Set("docker")
	te := mgo.NewTester(a2.View, 1184, 1000)
	te.Frame()
	etexts := strings.Join(te.Texts(), " | ")
	for _, want := range []string{"未检测到 WSL", "安装 WSL", "重新检测", "未安装"} {
		if !strings.Contains(etexts, want) {
			t.Errorf("missing-WSL view missing %q: %s", want, etexts)
		}
	}
	te.Close()

	// Linux：只显示 Docker CLI / 守护进程检测，不出现 WSL 安装入口。
	a3 := newGhTestApp()
	a3.docker.env = platform.DockerEnv{OS: "linux"}
	a3.docker.envChecked = true
	a3.selected.Set("docker")
	tl := mgo.NewTester(a3.View, 1184, 1000)
	tl.Frame()
	ltexts := strings.Join(tl.Texts(), " | ")
	for _, want := range []string{"未检测到 Docker。请先安装 Docker Desktop（macOS）或 Docker Engine（Linux）", "重新检测"} {
		if !strings.Contains(ltexts, want) {
			t.Errorf("linux view missing %q: %s", want, ltexts)
		}
	}
	if strings.Contains(ltexts, "安装 WSL") || strings.Contains(ltexts, "一键安装 Docker") {
		t.Errorf("linux view must not offer WSL / Docker install buttons: %s", ltexts)
	}
	tl.Close()
}
