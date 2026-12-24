//go:build !js

package platform

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

// ErrDockerUnsupported 表示当前平台不支持该 Docker 安装 / 启动操作。
var ErrDockerUnsupported = errors.New("platform: docker operation unsupported on this OS")

const (
	// WSL 首次启动（冷启动）可能要数秒，探测超时放宽以免误报「未安装 Docker」。
	dockerProbeListTimeout = 10 * time.Second
	dockerProbeExecTimeout = 25 * time.Second
)

var wslExe = "wsl.exe"

// ProbeDockerEnv 同步探测 Docker 环境（调用方应放在后台 goroutine，避免阻塞 UI）。
// Windows：检查 wsl.exe 与发行版，再在发行版内检查 docker CLI 与守护进程；
// Linux / macOS：只检查本机 docker 与守护进程，不涉及 WSL。
func ProbeDockerEnv() DockerEnv {
	env := DockerEnv{OS: runtime.GOOS}
	if runtime.GOOS == "windows" {
		if _, err := exec.LookPath(wslExe); err != nil {
			// wsl.exe 不存在：WSL 功能尚未安装（或为很旧的 Windows）。
			return env
		}
		out, err := probeCommandOutput(dockerProbeListTimeout, wslExe, "-l", "-q")
		if err != nil && len(out) == 0 {
			// wsl.exe 存在但子系统未启用 / 没有发行版：仍算「WSL 未就绪」，
			// UI 给出安装入口。
			env.WSLInstalled = false
			return env
		}
		env.WSLInstalled = true
		distros := OrderedWSLDistros(ParseWSLDistroList(out))
		if len(distros) == 0 {
			return env
		}
		env.WSLDistro = distros[0]
		// 逐个探测所有非辅助发行版：Docker 可能装在 Debian 等而非 Ubuntu；优先返回
		// 守护进程已运行的那个，其次返回第一个 Docker 已安装的（守护进程未启动），
		// 都没有时保留第一个可用发行版供「一键安装 Docker」使用。
		bestInstalled := DockerEnv{}
		haveInstalled := false
		for _, distro := range distros {
			cand := DockerEnv{OS: runtime.GOOS, WSLInstalled: true, WSLDistro: distro}
			// 先问守护进程：WSL 冷启动时这一步会唤醒发行版，后面的 docker --version
			// 随之变快；若先 --version 冷启动超时，再 info 成功就白等两段超时。
			if infoOut, ierr := probeCommandStdout(dockerProbeExecTimeout,
				wslExe, "-d", distro, "-u", "root", "-e", "docker", "info", "--format", "{{.ServerVersion}}"); ierr == nil {
				if v := strings.TrimSpace(string(infoOut)); v != "" && v != "<no value>" {
					cand.DaemonRunning = true
					cand.ServerVersion = v
					// docker info 成功说明 docker CLI 必然存在；前面 --version 可能只是冷启动超时，
					// 不能把已运行的 Docker 误报为未安装。
					cand.DockerInstalled = true
				}
			}
			if verOut, verr := probeCommandOutput(dockerProbeExecTimeout,
				wslExe, "-d", distro, "-u", "root", "-e", "docker", "--version"); verr == nil {
				cand.DockerInstalled = true
				cand.ClientVersion = ParseDockerVersion(string(verOut))
			}
			if cand.DaemonRunning {
				return cand
			}
			if cand.DockerInstalled && !haveInstalled {
				bestInstalled, haveInstalled = cand, true
			}
		}
		if haveInstalled {
			return bestInstalled
		}
		return env
	}

	if _, err := exec.LookPath("docker"); err != nil {
		return env
	}
	env.DockerInstalled = true
	if infoOut, ierr := probeCommandStdout(dockerProbeExecTimeout,
		"docker", "info", "--format", "{{.ServerVersion}}"); ierr == nil {
		if v := strings.TrimSpace(string(infoOut)); v != "" && v != "<no value>" {
			env.DaemonRunning = true
			env.ServerVersion = v
		}
	}
	if verOut, verr := probeCommandOutput(dockerProbeExecTimeout, "docker", "--version"); verr == nil {
		env.ClientVersion = ParseDockerVersion(string(verOut))
	}
	return env
}

func probeCommandOutput(timeout time.Duration, name string, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	configureOCRCommand(cmd)
	out, err := cmd.CombinedOutput()
	if ctx.Err() != nil {
		return out, ctx.Err()
	}
	return out, err
}

// probeCommandStdout 只取 stdout（docker info 的警告在 stderr，混进版本号会误判 /
// 显示成多行）；失败时忽略 stderr 细节，调用方只关心是否成功与干净的版本值。
func probeCommandStdout(timeout time.Duration, name string, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	configureOCRCommand(cmd)
	out, err := cmd.Output()
	if ctx.Err() != nil {
		return out, ctx.Err()
	}
	return out, err
}

// RunDocker 执行一条 docker 命令并逐行流式回调输出（stdout + stderr）。
// Windows 在 WSL 发行版内以 root 运行 docker（避免默认用户尚未创建 / 未加入
// docker 组）；Linux / macOS 直接运行本机 docker。返回退出码与错误；
// 非零退出时 err 为 *exec.ExitError（调用方主要看退出码与日志）。
func RunDocker(ctx context.Context, env DockerEnv, args []string, onLine func(string)) (int, error) {
	var name string
	var argv []string
	if runtime.GOOS == "windows" {
		if strings.TrimSpace(env.WSLDistro) == "" {
			return -1, errors.New("platform: no WSL distribution available")
		}
		name = wslExe
		argv = append([]string{"-d", env.WSLDistro, "-u", "root", "-e", "docker"}, args...)
	} else {
		name = "docker"
		argv = args
	}
	cmd := exec.CommandContext(ctx, name, argv...)
	return streamDockerCommand(ctx, cmd, onLine)
}

// DockerInstallWSL 通过 UAC 提权运行 `wsl --install -d <distro> --no-launch`。
// 需要用户在弹出的 UAC 对话框确认；安装包下载与发行版注册由 wsl.exe 完成。
// 提权子进程的输出重定向到临时日志，运行过程中边写边通过 onLine 流式返回，
// 解决「一键安装看不到详细输出」的问题（临时文件用完即删）。
func DockerInstallWSL(ctx context.Context, distro string, onLine func(string)) (int, error) {
	if runtime.GOOS != "windows" {
		return -1, ErrDockerUnsupported
	}
	distro = strings.TrimSpace(distro)
	if !dockerUserRe.MatchString(distro) {
		distro = DefaultWSLDistro
	}
	dir, err := os.MkdirTemp("", "tol-wsl-install-*")
	if err != nil {
		return -1, err
	}
	defer os.RemoveAll(dir)
	logPath := filepath.Join(dir, "install.log")
	scriptPath := filepath.Join(dir, "install.ps1")
	psq := func(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }
	args := dockerWSLInstallArgs(distro)
	psArgs := make([]string, 0, len(args))
	for _, a := range args {
		psArgs = append(psArgs, psq(a))
	}
	// PowerShell 5.1 的 Out-File -Encoding utf8 带 BOM；日志尾部读取器会去掉首行 BOM。
	// 用 2>&1 | ForEach-Object 把 wsl.exe 的 stderr 一并写入日志，退出码仍取
	// 原生命令的 $LASTEXITCODE。
	script := "$ErrorActionPreference = 'Continue'\r\n" +
		"& wsl.exe " + strings.Join(psArgs, " ") + " 2>&1 | ForEach-Object { $_.ToString() } | Out-File -FilePath " + psq(logPath) + " -Encoding utf8 -Append\r\n" +
		"exit $LASTEXITCODE\r\n"
	// 脚本内容可能含非 ASCII 的临时目录路径；Windows PowerShell 5.1 需要 UTF-8 BOM
	// 才能正确读脚本。
	scriptBytes := append([]byte{0xEF, 0xBB, 0xBF}, []byte(script)...)
	if err := os.WriteFile(scriptPath, scriptBytes, 0o600); err != nil {
		return -1, err
	}
	outer := dockerInstallWSLElevationCommand(scriptPath)
	cmd := exec.CommandContext(ctx, "powershell.exe", "-NoProfile", "-NonInteractive", "-Command", outer)
	configureOCRCommand(cmd)
	tailer := &dockerFileTailer{path: logPath, onLine: onLine}
	stopTail := make(chan struct{})
	tailDone := make(chan struct{})
	go func() {
		defer close(tailDone)
		ticker := time.NewTicker(200 * time.Millisecond)
		defer ticker.Stop()
		for {
			tailer.Poll()
			select {
			case <-stopTail:
				return
			case <-ticker.C:
			}
		}
	}()
	runErr := cmd.Run()
	close(stopTail)
	<-tailDone
	tailer.Poll()
	tailer.Flush()
	if ctx.Err() != nil {
		return -1, ctx.Err()
	}
	if runErr == nil {
		return 0, nil
	}
	var ee *exec.ExitError
	if errors.As(runErr, &ee) {
		return ee.ExitCode(), runErr
	}
	return -1, runErr
}

// DockerInstallEngine 在 WSL 发行版里以 root 安装并尝试启动 Docker Engine
// （官方 get.docker.com 脚本，失败回退 apt 的 docker.io）。流式输出安装日志。
func DockerInstallEngine(ctx context.Context, env DockerEnv, onLine func(string)) (int, error) {
	if runtime.GOOS != "windows" {
		return -1, ErrDockerUnsupported
	}
	if strings.TrimSpace(env.WSLDistro) == "" {
		return -1, errors.New("platform: no WSL distribution available")
	}
	cmd := exec.CommandContext(ctx, wslExe, "-d", env.WSLDistro, "-u", "root", "-e", "sh", "-c", DockerInstallScript())
	return streamDockerCommand(ctx, cmd, onLine)
}

// DockerStartDaemon 尝试在 WSL 发行版里启动 Docker 守护进程（systemd 或
// SysV service）。仅 Windows 有意义；Linux / macOS 由 Docker Desktop / 系统
// 服务自行管理，不在本工具里改系统服务。
func DockerStartDaemon(ctx context.Context, env DockerEnv, onLine func(string)) (int, error) {
	if runtime.GOOS != "windows" {
		return -1, ErrDockerUnsupported
	}
	if strings.TrimSpace(env.WSLDistro) == "" {
		return -1, errors.New("platform: no WSL distribution available")
	}
	cmd := exec.CommandContext(ctx, wslExe, "-d", env.WSLDistro, "-u", "root", "-e", "sh", "-c", dockerStartDaemonScript)
	return streamDockerCommand(ctx, cmd, onLine)
}

const dockerStartDaemonScript = "if command -v systemctl >/dev/null 2>&1 && [ -d /run/systemd/system ]; then systemctl start docker; else service docker start; fi"

// DockerDisplayCommand 把一次 docker 调用渲染成用户可见的完整命令（Windows
// 会带上实际使用的 wsl.exe -d <distro> -u root -e 前缀），供「详细运行命令
// 输出」在命令输出顶部展示。仅用于展示，不参与实际执行。
func DockerDisplayCommand(env DockerEnv, args []string) string {
	parts := make([]string, 0, len(args)+6)
	if runtime.GOOS == "windows" {
		parts = append(parts, "wsl.exe", "-d", env.WSLDistro, "-u", "root", "-e", "docker")
	} else {
		parts = append(parts, "docker")
	}
	for _, a := range args {
		parts = append(parts, dockerQuoteArg(a))
	}
	return strings.Join(parts, " ")
}

// DockerInstallEngineDisplayCommand 返回 WSL 内安装 Docker 的完整展示命令。
func DockerInstallEngineDisplayCommand(env DockerEnv) string {
	return strings.Join([]string{
		"wsl.exe", "-d", env.WSLDistro, "-u", "root", "-e", "sh", "-c",
		dockerQuoteArg(DockerInstallScript()),
	}, " ")
}

// DockerStartDaemonDisplayCommand 返回 WSL 内启动 Docker 守护进程的展示命令。
func DockerStartDaemonDisplayCommand(env DockerEnv) string {
	return strings.Join([]string{
		"wsl.exe", "-d", env.WSLDistro, "-u", "root", "-e", "sh", "-c",
		dockerQuoteArg(dockerStartDaemonScript),
	}, " ")
}

func dockerQuoteArg(s string) string {
	if s == "" {
		return `""`
	}
	safe := true
	for _, r := range s {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || strings.ContainsRune("._-/:@=+,", r)) {
			safe = false
			break
		}
	}
	if safe {
		return s
	}
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(s) + `"`
}

// DockerWSLInstallArgs 暴露给测试：生成提权安装时传给 PowerShell 的 wsl 参数。
func dockerWSLInstallArgs(distro string) []string {
	return []string{"--install", "-d", distro, "--no-launch"}
}

// dockerInstallWSLElevationCommand 生成提权 PowerShell 命令：用 Start-Process
// 以 RunAs 运行一个带 BOM 的安装脚本。Start-Process 的 -ArgumentList 数组
// 只是用空格拼接、不会自动给含空格的元素加引号，所以脚本路径必须自己再包一层
// 双引号（Windows 用户名 / TEMP 路径常含空格），否则 -File 会被拆成多个参数。
func dockerInstallWSLElevationCommand(scriptPath string) string {
	quotedPath := `"` + scriptPath + `"`
	psLiteral := "'" + strings.ReplaceAll(quotedPath, "'", "''") + "'"
	return fmt.Sprintf(
		"$p = Start-Process -FilePath 'powershell.exe' -ArgumentList @('-NoProfile','-ExecutionPolicy','Bypass','-File',%s) -Verb RunAs -PassThru -Wait -WindowStyle Hidden; if ($null -eq $p) { exit 1 }; exit $p.ExitCode",
		psLiteral)
}

func streamDockerCommand(ctx context.Context, cmd *exec.Cmd, onLine func(string)) (int, error) {
	configureOCRCommand(cmd)
	w := &dockerLineWriter{fn: onLine}
	cmd.Stdout = w
	cmd.Stderr = w
	if err := cmd.Start(); err != nil {
		return -1, err
	}
	waitCh := make(chan error, 1)
	go func() { waitCh <- cmd.Wait() }()
	var err error
	select {
	case err = <-waitCh:
	case <-ctx.Done():
		_ = cmd.Process.Kill()
		<-waitCh
		w.Flush()
		return -1, ctx.Err()
	}
	w.Flush()
	if ctx.Err() != nil {
		return -1, ctx.Err()
	}
	if err == nil {
		return 0, nil
	}
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		return ee.ExitCode(), err
	}
	return -1, err
}

// dockerLineWriter 把 stdout / stderr 的字节流切成行并串行回调；curl / docker
// 的进度行会用 \r 刷新，同样按行切分。输出可被取消的进程持续写入，互斥锁
// 保证并发 Write（stdout 与 stderr 两个 goroutine）不会交错。
type dockerLineWriter struct {
	mu  sync.Mutex
	buf []byte
	fn  func(string)
}

const dockerMaxLineBytes = 16 << 10

func (w *dockerLineWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	for _, b := range p {
		if b == '\n' || b == '\r' {
			w.emitLocked()
			continue
		}
		if len(w.buf) < dockerMaxLineBytes {
			w.buf = append(w.buf, b)
		}
	}
	return len(p), nil
}

func (w *dockerLineWriter) Flush() {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.emitLocked()
}

func (w *dockerLineWriter) emitLocked() {
	if len(w.buf) == 0 {
		return
	}
	line := strings.TrimSpace(string(w.buf))
	w.buf = w.buf[:0]
	if line != "" && w.fn != nil {
		w.fn(line)
	}
}

// dockerFileTailer 增量读取被 PowerShell 重定向的安装日志：保留跨读取的残行，
// 去掉行尾 \r、空行与 UTF-8 BOM；与 dockerLineWriter 同一行上限，避免异常输出
// 让内存无界增长。只在安装作业的单个尾部 goroutine 内使用，结束后由调用方再
// 同步 Poll/Flush 一次。
type dockerFileTailer struct {
	path    string
	onLine  func(string)
	offset  int64
	carry   string
	started bool
}

func (t *dockerFileTailer) Poll() {
	data, err := os.ReadFile(t.path)
	if err != nil || int64(len(data)) <= t.offset {
		return
	}
	chunk := string(data[t.offset:])
	t.offset = int64(len(data))
	if !t.started {
		chunk = strings.TrimPrefix(chunk, "\ufeff")
		t.started = true
	}
	t.carry += chunk
	for {
		i := strings.IndexAny(t.carry, "\r\n")
		if i < 0 {
			break
		}
		line := strings.TrimSpace(t.carry[:i])
		t.carry = t.carry[i+1:]
		if line != "" && t.onLine != nil {
			t.onLine(line)
		}
	}
	if len(t.carry) > dockerMaxLineBytes {
		t.carry = t.carry[len(t.carry)-dockerMaxLineBytes:]
	}
}

func (t *dockerFileTailer) Flush() {
	line := strings.TrimSpace(t.carry)
	t.carry = ""
	if line != "" && t.onLine != nil {
		t.onLine(line)
	}
}
