package platform

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf16"
)

func encodeUTF16LE(s string) []byte {
	u := utf16.Encode([]rune(s))
	out := []byte{0xFF, 0xFE}
	for _, v := range u {
		out = append(out, byte(v), byte(v>>8))
	}
	return out
}

func TestParseWSLDistroList(t *testing.T) {
	raw := encodeUTF16LE("Ubuntu-24.04\r\nUbuntu-24.04\r\ndocker-desktop\r\nDebian\r\n")
	got := ParseWSLDistroList(raw)
	want := []string{"Ubuntu-24.04", "docker-desktop", "Debian"}
	if len(got) != len(want) {
		t.Fatalf("got %v want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got %v want %v", got, want)
		}
	}
	// 没有 BOM 的 UTF-16LE（奇数位 NUL）也能解码。
	noBOM := encodeUTF16LE("Ubuntu-22.04\r\n")[2:]
	if got := ParseWSLDistroList(noBOM); len(got) != 1 || got[0] != "Ubuntu-22.04" {
		t.Errorf("noBOM decoded %v", got)
	}
	// 错误提示行含空格，不应被当作发行版名。
	errMsg := encodeUTF16LE("Windows Subsystem for Linux has no installed distributions.\r\n")
	if got := ParseWSLDistroList(errMsg); len(got) != 0 {
		t.Errorf("error text became distros: %v", got)
	}
	// 已是 UTF-8 时原样处理。
	if got := ParseWSLDistroList([]byte("Ubuntu\nDebian\n")); len(got) != 2 || got[1] != "Debian" {
		t.Errorf("utf8 list = %v", got)
	}
}

func TestChooseWSLDistro(t *testing.T) {
	if got := ChooseWSLDistro([]string{"docker-desktop", "Debian", "Ubuntu-24.04"}); got != "Ubuntu-24.04" {
		t.Errorf("prefer Ubuntu, got %q", got)
	}
	if got := ChooseWSLDistro([]string{"docker-desktop", "Debian"}); got != "Debian" {
		t.Errorf("skip docker-desktop, got %q", got)
	}
	if got := ChooseWSLDistro(nil); got != "" {
		t.Errorf("empty list = %q", got)
	}
	// 只有 Docker Desktop 的辅助发行版时不能当作可安装 Docker 的 WSL 发行版。
	if got := ChooseWSLDistro([]string{"docker-desktop", "docker-desktop-data"}); got != "" {
		t.Errorf("helper-only list should choose nothing, got %q", got)
	}
	ordered := OrderedWSLDistros([]string{"docker-desktop", "Debian", "Ubuntu-24.04", "Ubuntu-24.04", "docker-desktop-data"})
	if len(ordered) != 2 || ordered[0] != "Ubuntu-24.04" || ordered[1] != "Debian" {
		t.Errorf("ordered distros = %v", ordered)
	}
}

func TestDockerFileTailer(t *testing.T) {
	path := filepath.Join(t.TempDir(), "install.log")
	// PowerShell 5.1 的 Out-File -Encoding utf8 带 BOM，写入过程可能分多次落盘。
	first := append([]byte{0xEF, 0xBB, 0xBF}, []byte("Installing WSL...\r\nProgress 50")...)
	if err := os.WriteFile(path, first, 0o600); err != nil {
		t.Fatal(err)
	}
	var lines []string
	tail := &dockerFileTailer{path: path, onLine: func(s string) { lines = append(lines, s) }}
	tail.Poll()
	if len(lines) != 1 || lines[0] != "Installing WSL..." {
		t.Fatalf("after first poll lines = %q", lines)
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString("%\r\nDone\r\nno newline tail"); err != nil {
		t.Fatal(err)
	}
	_ = f.Close()
	tail.Poll()
	tail.Flush()
	want := []string{"Installing WSL...", "Progress 50%", "Done", "no newline tail"}
	if len(lines) != len(want) {
		t.Fatalf("lines = %q want %q", lines, want)
	}
	for i := range want {
		if lines[i] != want[i] {
			t.Fatalf("lines = %q want %q", lines, want)
		}
	}
}

func TestParseDockerVersion(t *testing.T) {
	cases := map[string]string{
		"Docker version 29.4.1, build 055a478":                "29.4.1",
		"Docker version 27.3.1+azure-1, build abc":            "27.3.1+azure-1",
		" Client:\n Version: 26.1.0\n Server:\n  Version: 26": "",
		"not a version": "",
	}
	for in, want := range cases {
		if got := ParseDockerVersion(in); got != want {
			t.Errorf("ParseDockerVersion(%q) = %q want %q", in, got, want)
		}
	}
}

func TestDockerInstallScript(t *testing.T) {
	s := DockerInstallScript()
	for _, want := range []string{"get.docker.com", "apt-get install -y docker.io", "systemctl enable --now docker", "service docker start", "exit 1"} {
		if !strings.Contains(s, want) {
			t.Errorf("install script missing %q", want)
		}
	}
	// TOL 以 root 运行 docker，不再改日常用户的 docker 组（避免无用的死分支）。
	if strings.Contains(s, "usermod") {
		t.Error("install script should not add usermod for the root-executed docker workflow")
	}
}

func TestDockerLineWriter(t *testing.T) {
	var lines []string
	w := &dockerLineWriter{fn: func(s string) { lines = append(lines, s) }}
	_, _ = w.Write([]byte("layer 1\r\nlayer 2\rdownloading"))
	w.Write([]byte(" 50%\n\n"))
	w.Flush()
	want := []string{"layer 1", "layer 2", "downloading 50%"}
	if len(lines) != len(want) {
		t.Fatalf("lines = %q", lines)
	}
	for i := range want {
		if lines[i] != want[i] {
			t.Fatalf("lines = %q want %q", lines, want)
		}
	}
	// 超长行被截断但仍会回调，不会无限缓冲。
	lines = nil
	_, _ = w.Write([]byte(strings.Repeat("x", dockerMaxLineBytes+100)))
	w.Flush()
	if len(lines) != 1 || len(lines[0]) != dockerMaxLineBytes {
		t.Errorf("long line truncated len=%d", len(lines[0]))
	}
}

func TestDockerWSLElevationCommandQuotesScriptPath(t *testing.T) {
	path := `C:\Users\John Doe\AppData\Local\Temp\tol-wsl-install-1\install.ps1`
	cmd := dockerInstallWSLElevationCommand(path)
	if !strings.Contains(cmd, `'"C:\Users\John Doe\AppData\Local\Temp\tol-wsl-install-1\install.ps1"'`) {
		t.Errorf("script path with spaces must be quoted inside the Start-Process argument list: %s", cmd)
	}
	// 路径含单引号时 PowerShell 单引号字面量需要双写；双引号包裹仍保留。
	cmd = dockerInstallWSLElevationCommand(`C:\Users\O'Brien\AppData\Local\Temp\install.ps1`)
	if !strings.Contains(cmd, `'"C:\Users\O''Brien\AppData\Local\Temp\install.ps1"'`) {
		t.Errorf("single quote in script path not escaped: %s", cmd)
	}
}

// TestDockerRealEnvironment 需要本机安装并启动 Docker / WSL；用环境变量显式开启，
// 避免 CI 或普通单测依赖环境。真实运行时会探测环境并执行一次 docker version。
func TestDockerRealEnvironment(t *testing.T) {
	if os.Getenv("TOL_DOCKER_REAL_TEST") != "1" {
		t.Skip("set TOL_DOCKER_REAL_TEST=1 to test against the real Docker environment")
	}
	env := ProbeDockerEnv()
	t.Logf("env: %+v", env)
	if !env.Ready() {
		t.Fatalf("docker environment not ready: %+v", env)
	}
	var lines []string
	code, err := RunDocker(context.Background(), env, []string{"version", "--format", "{{.Server.Version}}"}, func(s string) { lines = append(lines, s) })
	if err != nil || code != 0 {
		t.Fatalf("docker version exit=%d err=%v lines=%v", code, err, lines)
	}
	if len(lines) == 0 || lines[0] == "" {
		t.Errorf("no streamed output: %v", lines)
	}
}
