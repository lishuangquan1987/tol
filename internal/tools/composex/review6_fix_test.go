package composex

import (
	"strings"
	"testing"
)

func TestComposeExtraRoundTripPreservesRunFlags(t *testing.T) {
	cmd := `docker run --name t --pull always --security-opt no-new-privileges --device /dev/snd --sysctl net.core.somaxconn=1024 --platform linux/amd64 --shm-size 64m --stop-signal SIGINT --ipc host --pid host --read-only alpine`
	yml, err := RunToCompose(cmd)
	if err != nil {
		t.Fatalf("RunToCompose: %v", err)
	}
	for _, want := range []string{"pull_policy", "security_opt", "devices", "sysctls", "platform", "shm_size", "stop_signal", "ipc", "pid", "read_only"} {
		if !strings.Contains(yml, want) {
			t.Fatalf("RunToCompose missing %s in:\n%s", want, yml)
		}
	}
	got, err := ComposeToRun(yml)
	if err != nil {
		t.Fatalf("ComposeToRun roundtrip: %v\n%s", err, yml)
	}
	for _, want := range []string{
		"--pull always",
		"--security-opt no-new-privileges",
		"--device /dev/snd",
		"--sysctl net.core.somaxconn=1024",
		"--platform linux/amd64",
		"--shm-size 64m",
		"--stop-signal SIGINT",
		"--ipc host",
		"--pid host",
		"--read-only",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("ComposeToRun lost %q in:\n%s", want, got)
		}
	}
	// 再往返一次输出稳定，不逐步丢字段。
	yml2, err := RunToCompose(got)
	if err != nil {
		t.Fatalf("second RunToCompose: %v", err)
	}
	got2, err := ComposeToRun(yml2)
	if err != nil {
		t.Fatalf("second ComposeToRun: %v", err)
	}
	if got2 != got {
		t.Fatalf("roundtrip not stable:\nfirst:\n%s\nsecond:\n%s", got, got2)
	}
}

func TestComposeDirectFieldsAndTypeErrors(t *testing.T) {
	src := `
services:
  t:
    image: alpine
    read_only: true
    pull_policy: always
    platform: linux/arm64
    shm_size: 128m
    stop_signal: SIGTERM
    ipc: private
    pid: host
    security_opt:
      - no-new-privileges
      - label:disable
    devices:
      - /dev/snd
    sysctls:
      net.core.somaxconn: 1024
      vm.max_map_count: 65530
`
	got, err := ComposeToRun(src)
	if err != nil {
		t.Fatalf("ComposeToRun direct: %v", err)
	}
	for _, want := range []string{
		"--pull always", "--platform linux/arm64", "--shm-size 128m", "--stop-signal SIGTERM",
		"--ipc private", "--pid host", "--read-only",
		"--security-opt no-new-privileges", "--security-opt label:disable",
		"--device /dev/snd", "--sysctl net.core.somaxconn=1024", "--sysctl vm.max_map_count=65530",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("direct Compose missing %q in:\n%s", want, got)
		}
	}
	for _, bad := range []string{
		"services:\n  t:\n    image: alpine\n    read_only: 'yes'\n",
		"services:\n  t:\n    image: alpine\n    security_opt:\n      key: value\n",
		"services:\n  t:\n    image: alpine\n    devices:\n      - source: /dev/snd\n",
		"services:\n  t:\n    image: alpine\n    sysctls:\n      - nested:\n          a: b\n",
	} {
		if _, err := ComposeToRun(bad); err == nil {
			t.Errorf("invalid field type should error:\n%s", bad)
		}
	}
}
