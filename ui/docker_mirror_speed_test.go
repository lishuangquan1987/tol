//go:build !js

package ui

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/lishuangquan1987/tol/internal/i18n"
	"github.com/lishuangquan1987/tol/internal/platform"
	"github.com/lishuangquan1987/tol/internal/tools/dockerx"
)

type dockerProbeFixture struct {
	tokenHits atomic.Int32
	blobHits  atomic.Int32
	sawRange  atomic.Bool
	layer     string
}

// newDockerProbeFixture 模拟一个要求 Bearer token 的 Registry v2 镜像站：
// /token 换票 → index（先放错误架构，再放本机架构）→ 子 manifest（先放坏层）→
// 层 blob（校验 Range）。blobMode 可测 ok / rate(429) / html(200 + HTML)。
func newDockerProbeFixture(t *testing.T, blobMode string) (*httptest.Server, *dockerProbeFixture) {
	t.Helper()
	f := &dockerProbeFixture{layer: "sha256:" + strings.Repeat("d", 64)}
	child := "sha256:" + strings.Repeat("b", 64)
	other := "sha256:" + strings.Repeat("e", 64)
	sample := bytes.Repeat([]byte{0x1f, 0x8b, 0x08, 0x00}, 16*1024) // 64 KiB
	var srv *httptest.Server
	requireToken := func(w http.ResponseWriter, r *http.Request) bool {
		if r.Header.Get("Authorization") == "Bearer probe-token" {
			return true
		}
		w.Header().Set("WWW-Authenticate", fmt.Sprintf(`Bearer realm="%s/token",service="test-mirror",scope="repository:library/demo:pull"`, srv.URL))
		w.WriteHeader(http.StatusUnauthorized)
		return false
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/token", func(w http.ResponseWriter, r *http.Request) {
		f.tokenHits.Add(1)
		if r.URL.Query().Get("service") != "test-mirror" || r.URL.Query().Get("scope") != "repository:library/demo:pull" {
			http.Error(w, "bad token query", http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"token":"probe-token"}`)
	})
	mux.HandleFunc("/v2/library/demo/manifests/latest", func(w http.ResponseWriter, r *http.Request) {
		if !requireToken(w, r) {
			return
		}
		if !strings.Contains(r.Header.Get("Accept"), "application/vnd.oci.image.index.v1+json") {
			http.Error(w, "missing index accept", http.StatusNotAcceptable)
			return
		}
		w.Header().Set("Content-Type", "application/vnd.oci.image.index.v1+json")
		_, _ = fmt.Fprintf(w, `{"mediaType":"application/vnd.oci.image.index.v1+json","manifests":[`+
			`{"digest":%q,"platform":{"os":"linux","architecture":"not-this-arch"}},`+
			`{"digest":%q,"platform":{"os":"linux","architecture":%q}}]}`, other, child, runtime.GOARCH)
	})
	mux.HandleFunc("/v2/library/demo/manifests/"+child, func(w http.ResponseWriter, r *http.Request) {
		if !requireToken(w, r) {
			return
		}
		if !strings.Contains(r.Header.Get("Accept"), "application/vnd.oci.image.manifest.v1+json") {
			http.Error(w, "missing manifest accept", http.StatusNotAcceptable)
			return
		}
		w.Header().Set("Content-Type", "application/vnd.oci.image.manifest.v1+json")
		_, _ = fmt.Fprintf(w, `{"mediaType":"application/vnd.oci.image.manifest.v1+json","layers":[`+
			`{"digest":"sha256:bad","size":999999999},`+
			`{"digest":%q,"size":4194304}]}`, f.layer)
	})
	mux.HandleFunc("/v2/library/demo/blobs/"+f.layer, func(w http.ResponseWriter, r *http.Request) {
		f.blobHits.Add(1)
		if !requireToken(w, r) {
			return
		}
		switch blobMode {
		case "rate":
			w.WriteHeader(http.StatusTooManyRequests)
			_, _ = io.WriteString(w, `{"errors":[{"code":"TOOMANYREQUESTS"}]}`)
			return
		case "html":
			w.Header().Set("Content-Type", "text/html")
			_, _ = io.WriteString(w, "<html><body>gateway error</body></html>")
			return
		}
		if r.Header.Get("Range") != fmt.Sprintf("bytes=0-%d", dockerMirrorSampleBytes-1) {
			http.Error(w, "bad range", http.StatusBadRequest)
			return
		}
		f.sawRange.Store(true)
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("Content-Range", fmt.Sprintf("bytes 0-%d/%d", len(sample)-1, len(sample)))
		w.WriteHeader(http.StatusPartialContent)
		_, _ = w.Write(sample)
	})
	srv = httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv, f
}

func TestProbeDockerMirrorRegistrySpeed(t *testing.T) {
	srv, f := newDockerProbeFixture(t, "ok")
	bps, err := probeDockerMirrorSpeed(context.Background(), srv.URL, "library/demo", "latest", runtime.GOARCH)
	if err != nil {
		t.Fatalf("probe Docker registry: %v", err)
	}
	if bps <= 0 {
		t.Fatalf("probe bps = %v, want > 0", bps)
	}
	if f.tokenHits.Load() != 1 || f.blobHits.Load() != 1 || !f.sawRange.Load() {
		t.Fatalf("probe requests: tokens=%d blobs=%d range=%v, want 1 / 1 / true", f.tokenHits.Load(), f.blobHits.Load(), f.sawRange.Load())
	}
}

func TestProbeDockerMirrorRejectsBadBlob(t *testing.T) {
	for _, mode := range []string{"rate", "html"} {
		t.Run(mode, func(t *testing.T) {
			srv, f := newDockerProbeFixture(t, mode)
			bps, err := probeDockerMirrorSpeed(context.Background(), srv.URL, "library/demo", "latest", runtime.GOARCH)
			if err == nil || bps != 0 {
				t.Fatalf("probe mode %s = %v, %v; want failure", mode, bps, err)
			}
			if f.blobHits.Load() != 1 {
				t.Fatalf("blob hits = %d, want 1", f.blobHits.Load())
			}
		})
	}
}

func TestProbeDockerMirrorRejectsUnsupportedAuth(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("WWW-Authenticate", `Basic realm="registry"`)
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer srv.Close()
	if bps, err := probeDockerMirrorSpeed(context.Background(), srv.URL, "library/demo", "latest", "amd64"); err == nil || bps != 0 {
		t.Fatalf("probe unsupported auth = %v, %v; want failure", bps, err)
	}
}

func TestOrderDockerMirrorSpeeds(t *testing.T) {
	hosts := []string{"a", "b", "c", "d"}
	got := orderDockerMirrorSpeeds(hosts, []dockerMirrorSpeed{
		{Host: "a", BPS: 100, OK: true},
		{Host: "b", BPS: 900, OK: true},
		{Host: "d", BPS: 50, OK: true},
		{Host: "d", BPS: 99999, OK: true}, // 重复结果只取第一个
		{Host: "extra", BPS: 999999, OK: true},
		{Host: "c", BPS: 10, OK: false},
	})
	want := []dockerMirrorSpeed{
		{Host: "b", BPS: 900, OK: true},
		{Host: "a", BPS: 100, OK: true},
		{Host: "d", BPS: 50, OK: true},
		{Host: "c", BPS: 10, OK: false},
	}
	if len(got) != len(want) {
		t.Fatalf("ordered speeds = %+v, want %+v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("ordered speeds = %+v, want %+v", got, want)
		}
	}
	// 没有测速结果（比如所有探测调用异常返回 nil）仍按镜像站原顺序全部保留，
	// 让后续拉取可以兜底，不丢镜像站。
	fallback := orderDockerMirrorSpeeds(hosts, nil)
	if len(fallback) != len(hosts) {
		t.Fatalf("fallback speeds = %+v, want %d mirrors", fallback, len(hosts))
	}
	for i, host := range hosts {
		if fallback[i].Host != host || fallback[i].OK || fallback[i].BPS != 0 {
			t.Fatalf("fallback[%d] = %+v, want failed %s", i, fallback[i], host)
		}
	}
}

func TestFormatDockerMirrorRate(t *testing.T) {
	for _, tc := range []struct {
		bps  float64
		want string
	}{
		{bps: 500, want: "500 B/s"},
		{bps: 1536, want: "1.5 KiB/s"},
		{bps: 143 * 1024, want: "143 KiB/s"},
		{bps: 1.5 * 1024 * 1024, want: "1.5 MiB/s"},
	} {
		if got := formatDockerMirrorRate(tc.bps); got != tc.want {
			t.Errorf("formatDockerMirrorRate(%v) = %q, want %q", tc.bps, got, tc.want)
		}
	}
}

func TestDockerPullTolUsesFastestMirror(t *testing.T) {
	setupTempGhAppData(t)
	done, restorePost := stubDockerPostUI(t)
	defer restorePost()
	oldRun := dockerRunFn
	defer func() { dockerRunFn = oldRun }()
	oldSpeeds := dockerMirrorSpeedsFn
	defer func() { dockerMirrorSpeedsFn = oldSpeeds }()

	mirrors := dockerx.Mirrors()
	rates := map[string]float64{
		mirrors[0]: 100 * 1024,
		mirrors[1]: 300 * 1024,
		mirrors[2]: 2 * 1024 * 1024,
		mirrors[4]: 50 * 1024,
	}
	dockerMirrorSpeedsFn = func(ctx context.Context, img dockerx.Image, tag string) []dockerMirrorSpeed {
		return []dockerMirrorSpeed{
			{Host: mirrors[4], BPS: rates[mirrors[4]], OK: true},
			{Host: mirrors[0], BPS: rates[mirrors[0]], OK: true},
			{Host: mirrors[3]},
			{Host: mirrors[2], BPS: rates[mirrors[2]], OK: true},
			{Host: mirrors[1], BPS: rates[mirrors[1]], OK: true},
		}
	}
	var mu sync.Mutex
	var calls [][]string
	dockerRunFn = func(ctx context.Context, env platform.DockerEnv, args []string, onLine func(string)) (int, error) {
		mu.Lock()
		calls = append(calls, append([]string(nil), args...))
		mu.Unlock()
		onLine("Pull complete")
		return 0, nil
	}
	a := newDockerReadyApp(t)
	a.dockerPullTol()
	waitGh(t, done, func() bool { return !a.docker.jobRunning && a.docker.jobStatus != "" })
	if a.docker.jobStatus != "success" {
		t.Fatalf("TOL pull status=%q err=%v log:\n%s", a.docker.jobStatus, a.docker.jobErr, a.docker.log)
	}
	mu.Lock()
	got := append([][]string(nil), calls...)
	mu.Unlock()
	fastest := mirrors[2]
	wantPull := "pull " + fastest + "/library/nginx:1.27"
	wantTag := "tag " + fastest + "/library/nginx:1.27 nginx:1.27"
	if len(got) != 2 || strings.Join(got[0], " ") != wantPull || strings.Join(got[1], " ") != wantTag {
		t.Fatalf("fastest mirror calls = %+v, want [%q %q]", got, wantPull, wantTag)
	}
	for _, want := range []string{
		a.t("docker.speed.ranked"),
		"  " + fastest + " · 2.0 MiB/s",
		"  " + a.t("docker.speed.failed", mirrors[3]),
	} {
		if !strings.Contains(a.docker.log, want) {
			t.Errorf("TOL log missing %q:\n%s", want, a.docker.log)
		}
	}
}

func TestDockerPullTolCancelDuringSpeedProbe(t *testing.T) {
	setupTempGhAppData(t)
	done, restorePost := stubDockerPostUI(t)
	defer restorePost()
	oldRun := dockerRunFn
	defer func() { dockerRunFn = oldRun }()
	oldSpeeds := dockerMirrorSpeedsFn
	defer func() { dockerMirrorSpeedsFn = oldSpeeds }()

	started := make(chan struct{})
	dockerMirrorSpeedsFn = func(ctx context.Context, img dockerx.Image, tag string) []dockerMirrorSpeed {
		close(started)
		<-ctx.Done()
		return nil
	}
	var runs atomic.Int32
	dockerRunFn = func(ctx context.Context, env platform.DockerEnv, args []string, onLine func(string)) (int, error) {
		runs.Add(1)
		return 1, errors.New("must not run")
	}
	a := newDockerReadyApp(t)
	a.dockerPullTol()
	<-started
	a.dockerCancelJob()
	waitGh(t, done, func() bool { return !a.docker.jobRunning && a.docker.jobStatus != "" })
	if a.docker.jobStatus != "canceled" || a.docker.jobErr != nil {
		t.Fatalf("cancel during probe: status=%q err=%v", a.docker.jobStatus, a.docker.jobErr)
	}
	if runs.Load() != 0 {
		t.Fatalf("docker pull ran %d times after cancel during speed probe", runs.Load())
	}
}

func TestDockerPullTolSpeedLogUsesLanguageCapturedAtStart(t *testing.T) {
	setupTempGhAppData(t)
	done, restorePost := stubDockerPostUI(t)
	defer restorePost()
	oldRun := dockerRunFn
	defer func() { dockerRunFn = oldRun }()
	oldSpeeds := dockerMirrorSpeedsFn
	defer func() { dockerMirrorSpeedsFn = oldSpeeds }()

	started := make(chan struct{})
	release := make(chan struct{})
	dockerMirrorSpeedsFn = func(ctx context.Context, img dockerx.Image, tag string) []dockerMirrorSpeed {
		close(started)
		<-release
		return []dockerMirrorSpeed{{Host: dockerx.Mirrors()[0], BPS: 1024 * 1024, OK: true}}
	}
	dockerRunFn = func(ctx context.Context, env platform.DockerEnv, args []string, onLine func(string)) (int, error) {
		return 0, nil
	}
	a := newDockerReadyApp(t)
	a.lang.Set(i18n.ZhHans)
	a.dockerPullTol()
	<-started
	// 测速进行中用户切到英文：后台日志必须仍使用启动时捕获的 zh-Hans，
	// 不能在 goroutine 里读取 UI 语言信号。
	a.lang.Set(i18n.En)
	close(release)
	waitGh(t, done, func() bool { return !a.docker.jobRunning && a.docker.jobStatus != "" })
	if a.docker.jobStatus != "success" {
		t.Fatalf("TOL pull status=%q err=%v log:\n%s", a.docker.jobStatus, a.docker.jobErr, a.docker.log)
	}
	zhHeader := i18n.T(i18n.ZhHans, "docker.speed.ranked")
	enHeader := i18n.T(i18n.En, "docker.speed.ranked")
	if zhHeader == enHeader {
		t.Fatal("test requires distinct zh-Hans and en speed headers")
	}
	if !strings.Contains(a.docker.log, zhHeader) || strings.Contains(a.docker.log, enHeader) {
		t.Fatalf("speed log did not keep captured zh-Hans language:\n%s", a.docker.log)
	}
}
