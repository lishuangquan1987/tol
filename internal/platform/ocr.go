//go:build !js

package platform

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"
)

var (
	// ErrOCRNoEngine：未找到 Tesseract。
	ErrOCRNoEngine = errors.New("platform: tesseract not found")
	// ErrOCRVersionUnsupported：找到的 Tesseract 不是受支持的 5.x。
	ErrOCRVersionUnsupported = errors.New("platform: unsupported tesseract version")
	// ErrOCRRunFailed：Tesseract 非零退出或无法启动。
	ErrOCRRunFailed = errors.New("platform: tesseract run failed")
	// ErrOCRModelsMissing：Tesseract 报告语言模型缺失 / 加载失败。
	ErrOCRModelsMissing = errors.New("platform: tesseract language data unavailable")
	// ErrOCROutputTooLarge：TSV 输出超过上限。
	ErrOCROutputTooLarge = errors.New("platform: tesseract output too large")
	// ErrOCRInstallerStillRunning：静默安装超过等待时间，安装器仍在后台运行（不会被强杀）。
	ErrOCRInstallerStillRunning = errors.New("platform: tesseract installer still running")
)

const (
	// OCRRunTimeout 是单次图片识别的墙钟上限。
	OCRRunTimeout = 15 * time.Second
	// OCRInstallerWait 是等待静默安装器结束的上限；超过后只停止等待，不杀安装器。
	OCRInstallerWait = 3 * time.Minute
	ocrStdoutLimit   = 4 << 20
	ocrStderrLimit   = 64 << 10
)

// ocrCommandContext 仅在本包内部使用；测试可替换为测试 helper 进程，避免真实启动
// tesseract / 安装包。
var ocrCommandContext = exec.CommandContext
var ocrLookPath = exec.LookPath

// ocrInstallerArgs 是 Tesseract 5.5.6 NSIS 安装包的静默、当前用户安装参数。
// 不传 /D（NSIS 要求最后且不能加引号，Go 的默认参数引用会与带空格路径冲突）；
// 安装完成后按候选路径重新探测实际目录。
var ocrInstallerArgs = []string{"/S", "/CurrentUser"}

var tesseractVersionRe = regexp.MustCompile(`(?mi)^tesseract\s+v?(\d+)\.(\d+)(?:\.(\d+))?`)

// OCRSupported 报告本平台是否开放 Tesseract OCR 入口。首期仅 Windows 桌面。
func OCRSupported() bool { return runtime.GOOS == "windows" }

// ParseTesseractVersion 解析 `tesseract --version` 首行，返回主版本与规范版本号。
func ParseTesseractVersion(out string) (major int, version string, err error) {
	m := tesseractVersionRe.FindStringSubmatch(out)
	if len(m) < 3 {
		return 0, "", errors.New("platform: 无法解析 tesseract 版本")
	}
	major, err = strconv.Atoi(m[1])
	if err != nil {
		return 0, "", err
	}
	if m[3] != "" {
		version = m[1] + "." + m[2] + "." + m[3]
	} else {
		version = m[1] + "." + m[2]
	}
	return major, version, nil
}

// TesseractProbe 是一次 Tesseract 探测结果。
type TesseractProbe struct {
	Found   bool
	Path    string
	Version string
	Err     error
}

func tesseractCandidates(override string) []string {
	if strings.TrimSpace(override) != "" {
		return []string{strings.TrimSpace(override)}
	}
	var out []string
	if p, err := ocrLookPath("tesseract"); err == nil && p != "" {
		out = append(out, p)
	}
	addBase := func(base string) {
		if base != "" {
			out = append(out, filepath.Join(base, "tesseract.exe"))
		}
	}
	if runtime.GOOS == "windows" {
		addBase(filepath.Join(os.Getenv("ProgramFiles"), "Tesseract-OCR"))
		addBase(filepath.Join(os.Getenv("ProgramFiles(x86)"), "Tesseract-OCR"))
		local := os.Getenv("LOCALAPPDATA")
		if local != "" {
			out = append(out, filepath.Join(local, "Programs", "Tesseract-OCR", "tesseract.exe"))
			out = append(out, filepath.Join(local, "Tesseract-OCR", "tesseract.exe"))
		}
	} else {
		out = append(out, "/usr/bin/tesseract", "/usr/local/bin/tesseract", "/opt/homebrew/bin/tesseract")
	}
	// 去重，保持顺序。
	seen := make(map[string]bool, len(out))
	uniq := out[:0]
	for _, p := range out {
		key := strings.ToLower(filepath.Clean(p))
		if seen[key] {
			continue
		}
		seen[key] = true
		uniq = append(uniq, p)
	}
	return uniq
}

// probeCandidate 运行 `tesseract --version` 并解析。
func probeCandidate(path string) (major int, version string, err error) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	cmd := ocrCommandContext(ctx, path, "--version")
	configureOCRCommand(cmd)
	out, err := cmd.CombinedOutput()
	if err != nil {
		if ctx.Err() != nil {
			return 0, "", ctx.Err()
		}
		return 0, "", fmt.Errorf("%w: %v", ErrOCRRunFailed, err)
	}
	major, version, err = ParseTesseractVersion(string(out))
	if err != nil {
		return 0, "", err
	}
	return major, version, nil
}

// ProbeTesseract 查找 Tesseract。override 非空时只检查该路径（设置里手选的程序）；
// 否则依次检查 PATH、各平台常见安装目录，返回第一个受支持的 5.x。
func ProbeTesseract(override string) TesseractProbe {
	var lastPath, lastVersion string
	var lastErr error
	for _, p := range tesseractCandidates(override) {
		if st, err := os.Stat(p); err != nil || st.IsDir() {
			if override != "" {
				lastErr = fmt.Errorf("%w: %s", ErrOCRNoEngine, p)
			}
			continue
		}
		major, version, err := probeCandidate(p)
		if err != nil {
			lastPath, lastErr = p, err
			continue
		}
		if major != 5 {
			lastPath, lastVersion = p, version
			lastErr = fmt.Errorf("%w: %s（需 5.x）", ErrOCRVersionUnsupported, version)
			continue
		}
		return TesseractProbe{Found: true, Path: p, Version: version}
	}
	if lastErr == nil {
		lastErr = ErrOCRNoEngine
	}
	return TesseractProbe{Path: lastPath, Version: lastVersion, Err: lastErr}
}

type limitBuffer struct {
	buf   bytes.Buffer
	limit int
	over  bool
	soft  bool // soft=true：超出只截断不报错
}

func (w *limitBuffer) Write(p []byte) (int, error) {
	remain := w.limit - w.buf.Len()
	if remain <= 0 {
		if w.soft {
			w.over = true
			return len(p), nil
		}
		w.over = true
		return 0, ErrOCROutputTooLarge
	}
	if len(p) > remain {
		if w.soft {
			_, _ = w.buf.Write(p[:remain])
			w.over = true
			return len(p), nil
		}
		_, _ = w.buf.Write(p[:remain])
		w.over = true
		return remain, ErrOCROutputTooLarge
	}
	return w.buf.Write(p)
}

func tesseractArgs(input, modelDir string) []string {
	// 选项须在输出配置（tsv）之前；input 为 stdin 或私有临时 PNG 路径。
	return []string{
		input, "stdout",
		"--tessdata-dir", modelDir,
		"-l", "chi_sim+eng",
		"--oem", "1",
		"--psm", "11",
		"--dpi", "96",
	}
}

func runTesseractOne(ctx context.Context, exe, inputPath, modelDir string, in []byte, useStdin bool) ([]byte, error) {
	args := append(tesseractArgs(inputPath, modelDir), "tsv")
	cmd := ocrCommandContext(ctx, exe, args...)
	configureOCRCommand(cmd)
	if useStdin {
		cmd.Stdin = bytes.NewReader(in)
	}
	if cmd.Env == nil {
		cmd.Env = os.Environ()
	}
	cmd.Env = append(cmd.Env, "OMP_THREAD_LIMIT=2", "OMP_NUM_THREADS=2")
	stdout := &limitBuffer{limit: ocrStdoutLimit}
	stderr := &limitBuffer{limit: ocrStderrLimit, soft: true}
	cmd.Stdout = stdout
	cmd.Stderr = stderr
	err := cmd.Run()
	if stdout.over {
		return nil, ErrOCROutputTooLarge
	}
	if err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return nil, fmt.Errorf("%w: %v", ctxErr, err)
		}
		se := strings.TrimSpace(stderr.buf.String())
		if strings.Contains(se, "Failed loading language") || strings.Contains(se, "Error opening data file") ||
			strings.Contains(strings.ToLower(se), "could not initialize tesseract") {
			return nil, fmt.Errorf("%w: %s", ErrOCRModelsMissing, truncateForError(se))
		}
		return nil, fmt.Errorf("%w: %v: %s", ErrOCRRunFailed, err, truncateForError(se))
	}
	return stdout.buf.Bytes(), nil
}

func truncateForError(s string) string {
	const max = 600
	if len(s) <= max {
		return s
	}
	return s[:max] + "…"
}

// RunTesseract 用 Tesseract 识别 PNG：stdin 传图、stdout 收 TSV，超时 15 秒，
// 取消立即杀进程。优先 stdin；若在 Windows 上 stdin 路径失败且上下文仍有效，
// 则退回私有临时 PNG（0600，结束即删）再试一次。
func RunTesseract(ctx context.Context, exe, modelDir string, png []byte) ([]byte, error) {
	if strings.TrimSpace(exe) == "" {
		return nil, ErrOCRNoEngine
	}
	if len(png) == 0 {
		return nil, errors.New("platform: empty image")
	}
	runCtx, cancel := context.WithTimeout(ctx, OCRRunTimeout)
	defer cancel()
	out, err := runTesseractOne(runCtx, exe, "stdin", modelDir, png, true)
	if err == nil {
		return out, nil
	}
	if runCtx.Err() != nil || errors.Is(err, ErrOCROutputTooLarge) || errors.Is(err, ErrOCRModelsMissing) {
		return nil, err
	}
	// 旧 / 特殊 Windows 构建对二进制 stdin 不可靠时的兜底；临时文件名只用 ASCII。
	f, ferr := os.CreateTemp("", "tol-ocr-*.png")
	if ferr != nil {
		return nil, err
	}
	tmp := f.Name()
	defer os.Remove(tmp)
	if err := f.Chmod(0o600); err != nil {
		_ = f.Close()
		return nil, err
	}
	if _, werr := f.Write(png); werr != nil {
		_ = f.Close()
		return nil, err
	}
	if cerr := f.Close(); cerr != nil {
		return nil, err
	}
	out2, err2 := runTesseractOne(runCtx, exe, tmp, modelDir, nil, false)
	if err2 == nil {
		return out2, nil
	}
	return nil, err2
}

// RunTesseractInstaller 启动已校验的 Tesseract 安装包并静默安装；不等待超过 wait。
// 超时返回 running=true 与 ErrOCRInstallerStillRunning，但**不杀安装器**：
// 后台 goroutine 会继续等待并在其退出后删除临时安装包。安装是否成功由调用方
// 随后 ProbeTesseract 判断，不能只看退出码。
func RunTesseractInstaller(path string, wait time.Duration) (exitCode int, running bool, err error) {
	if wait <= 0 {
		wait = OCRInstallerWait
	}
	cmd := ocrCommandContext(context.Background(), path, ocrInstallerArgs...)
	configureOCRCommand(cmd)
	if cmd.Env == nil {
		cmd.Env = os.Environ()
	}
	if err := cmd.Start(); err != nil {
		_ = os.Remove(path)
		return -1, false, err
	}
	done := make(chan error, 1)
	go func() {
		werr := cmd.Wait()
		_ = os.Remove(path)
		done <- werr
	}()
	timer := time.NewTimer(wait)
	defer timer.Stop()
	select {
	case werr := <-done:
		code := 0
		if werr != nil {
			var ee *exec.ExitError
			if errors.As(werr, &ee) {
				code = ee.ExitCode()
			} else {
				code = -1
			}
		}
		return code, false, werr
	case <-timer.C:
		return 0, true, ErrOCRInstallerStillRunning
	}
}
