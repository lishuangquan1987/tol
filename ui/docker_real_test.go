//go:build !js

package ui

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/lishuangquan1987/tol/internal/platform"
	"github.com/lishuangquan1987/tol/internal/tools/dockerx"
)

// TestDockerRealPullRenameInWSL 真实执行一次 hello-world 的 TOL 加速拉取与
// 重命名，再把镜像清掉。默认跳过；仅当显式设置 TOL_DOCKER_REAL_TEST=1 且本机
// Docker / WSL 已就绪时运行。
func TestDockerRealPullRenameInWSL(t *testing.T) {
	if os.Getenv("TOL_DOCKER_REAL_TEST") != "1" {
		t.Skip("set TOL_DOCKER_REAL_TEST=1 to run a real docker pull / rename")
	}
	env := platform.ProbeDockerEnv()
	if !env.Ready() {
		t.Skipf("docker environment not ready: %+v", env)
	}
	setupTempGhAppData(t)
	oldHook := postUIHook
	postUIHook = func(fn func()) { fn() }
	defer func() { postUIHook = oldHook }()

	a := newGhTestApp()
	a.docker.env = env
	a.docker.envChecked = true
	a.docker.results = []dockerx.Image{{Registry: "docker.io", Namespace: "library", Name: "hello-world", Official: true}}
	a.docker.searchQuery = "hello-world"
	a.docker.page, a.docker.total = 1, 1
	a.docker.selected, a.docker.tag = 0, "latest"
	wait := func(cond func() bool, what string) {
		deadline := time.Now().Add(3 * time.Minute)
		for time.Now().Before(deadline) {
			if cond() {
				return
			}
			time.Sleep(50 * time.Millisecond)
		}
		t.Fatalf("timed out waiting for %s; status=%q err=%v log=%s", what, a.docker.jobStatus, a.docker.jobErr, a.docker.log)
	}

	cleanup := func() {
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		for _, ref := range []string{"tol-real-test/hello-world:renamed", "hello-world:latest"} {
			_, _ = platform.RunDocker(ctx, env, []string{"rmi", "-f", ref}, nil)
		}
		for _, host := range dockerx.Mirrors() {
			_, _ = platform.RunDocker(ctx, env, []string{"rmi", "-f", host + "/library/hello-world:latest"}, nil)
		}
	}
	defer cleanup()

	a.dockerPullTol()
	wait(func() bool { return !a.docker.jobRunning && a.docker.jobStatus != "" }, "TOL pull")
	if a.docker.jobStatus != "success" {
		t.Fatalf("real TOL pull failed: status=%q err=%v\nlog:\n%s", a.docker.jobStatus, a.docker.jobErr, a.docker.log)
	}
	mirrorAttempted := false
	for _, host := range dockerx.Mirrors() {
		if strings.Contains(a.docker.log, "docker pull "+host+"/library/hello-world:latest") {
			mirrorAttempted = true
			break
		}
	}
	if !mirrorAttempted {
		t.Errorf("real pull log is missing every built-in mirror command: %s", a.docker.log)
	}
	if speeds := a.t("docker.speed.ranked"); !strings.Contains(a.docker.log, speeds) && !strings.Contains(a.docker.log, a.t("docker.speed.none")) {
		t.Errorf("real pull log missing speed probe summary: %s", a.docker.log)
	}
	if !strings.Contains(a.docker.log, "Pull complete") && !strings.Contains(a.docker.log, "Download complete") {
		t.Logf("pull log: %s", a.docker.log)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	var inspect []string
	if code, err := platform.RunDocker(ctx, env, []string{"image", "inspect", "--format", "{{.Id}}", "hello-world:latest"}, func(s string) { inspect = append(inspect, s) }); err != nil || code != 0 {
		t.Fatalf("canonical image not present after TOL pull: code=%d err=%v out=%v", code, err, inspect)
	}

	a.docker.rename.Set("tol-real-test/hello-world:renamed")
	a.dockerRename()
	wait(func() bool { return !a.docker.jobRunning && a.docker.jobStatus != "" }, "rename")
	if a.docker.jobStatus != "success" {
		t.Fatalf("real rename failed: status=%q err=%v\nlog:\n%s", a.docker.jobStatus, a.docker.jobErr, a.docker.log)
	}
	var out []string
	if code, err := platform.RunDocker(ctx, env, []string{"image", "inspect", "--format", "{{.Id}}", "tol-real-test/hello-world:renamed"}, func(s string) { out = append(out, s) }); err != nil || code != 0 {
		t.Fatalf("renamed image not present: code=%d err=%v out=%v", code, err, out)
	}
	var oldOut []string
	if oldCode, _ := platform.RunDocker(ctx, env, []string{"image", "inspect", "--format", "{{.Id}}", "hello-world:latest"}, func(s string) { oldOut = append(oldOut, s) }); oldCode == 0 {
		t.Errorf("old tag should be removed after rename: %v", oldOut)
	}
}
