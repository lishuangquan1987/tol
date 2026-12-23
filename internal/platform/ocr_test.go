//go:build !js

package platform

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestOCRManifestPinned(t *testing.T) {
	if OCRInstaller.Name != "tesseract-ocr-w64-setup-5.5.6.20261219.exe" || OCRInstaller.Size != 20531742 ||
		len(OCRInstaller.SHA256) != 64 || !strings.Contains(OCRInstaller.URL, "/releases/download/5.5.6/") {
		t.Fatalf("unexpected installer manifest: %+v", OCRInstaller)
	}
	ms := OCRModels()
	if len(ms) != 2 || ms[0].Lang != "chi_sim" || ms[1].Lang != "eng" {
		t.Fatalf("unexpected models: %+v", ms)
	}
	for _, m := range ms {
		if m.Size <= 0 || len(m.SHA256) != 64 || !strings.Contains(m.URL, ocrTessdataFastCommit) {
			t.Fatalf("unexpected model manifest: %+v", m)
		}
	}
	if ms[0].Size+ms[1].Size != 6582244 {
		t.Fatalf("model total size changed: %d", ms[0].Size+ms[1].Size)
	}
}

func TestVerifyOCRDownload(t *testing.T) {
	data := []byte("hello ocr")
	sum := sha256.Sum256(data)
	spec := OCRDownload{Name: "x.bin", Size: int64(len(data)), SHA256: hex.EncodeToString(sum[:])}
	p := filepath.Join(t.TempDir(), "x.bin")
	if err := os.WriteFile(p, data, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := VerifyOCRDownload(p, spec); err != nil {
		t.Fatalf("valid file rejected: %v", err)
	}
	bad := spec
	bad.Size++
	if err := VerifyOCRDownload(p, bad); !errors.Is(err, ErrOCRSizeMismatch) {
		t.Fatalf("size mismatch err = %v", err)
	}
	bad = spec
	bad.SHA256 = strings.Repeat("0", 64)
	if err := VerifyOCRDownload(p, bad); !errors.Is(err, ErrOCRChecksumMismatch) {
		t.Fatalf("checksum mismatch err = %v", err)
	}
	if err := VerifyOCRDownload(filepath.Join(t.TempDir(), "missing"), spec); err == nil {
		t.Fatal("missing file should fail")
	}
}

func TestMissingOCRModels(t *testing.T) {
	dir := t.TempDir()
	missing := MissingOCRModels(dir)
	if len(missing) != 2 || OCRModelsIntact(dir) {
		t.Fatalf("empty dir missing=%v intact=%v", missing, OCRModelsIntact(dir))
	}
	// 伪造同名文件也不算就绪：必须过大小 + SHA 校验。
	for _, m := range OCRModels() {
		if err := os.WriteFile(filepath.Join(dir, m.Name), []byte("fake"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if got := MissingOCRModels(dir); len(got) != 2 {
		t.Fatalf("fake models counted as intact: %v", got)
	}
}

func TestParseTesseractVersion(t *testing.T) {
	cases := []struct {
		in      string
		major   int
		version string
		wantErr bool
	}{
		{"tesseract 5.5.6\n leptonica-1.85.0\n", 5, "5.5.6", false},
		{"tesseract v4.1.1\n", 4, "4.1.1", false},
		{"Tesseract 5.3\n", 5, "5.3", false},
		{"not tesseract", 0, "", true},
		{"", 0, "", true},
	}
	for _, c := range cases {
		major, ver, err := ParseTesseractVersion(c.in)
		if (err != nil) != c.wantErr || major != c.major || ver != c.version {
			t.Fatalf("ParseTesseractVersion(%q) = %d,%q,%v; want %d,%q,err=%v", c.in, major, ver, err, c.major, c.version, c.wantErr)
		}
	}
}

func withOCRHelper(t *testing.T) {
	t.Helper()
	prevCmd, prevLook := ocrCommandContext, ocrLookPath
	ocrCommandContext = func(ctx context.Context, name string, args ...string) *exec.Cmd {
		a := append([]string{"-test.run=TestOCRPlatformHelperProcess", "--", name}, args...)
		c := exec.CommandContext(ctx, os.Args[0], a...)
		c.Env = append(os.Environ(), "GO_WANT_OCR_HELPER=1")
		return c
	}
	ocrLookPath = func(string) (string, error) { return "", exec.ErrNotFound }
	t.Cleanup(func() { ocrCommandContext, ocrLookPath = prevCmd, prevLook })
}

func ocrHelperExecutable(t *testing.T) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "fake-tesseract.exe")
	if err := os.WriteFile(p, []byte("fake"), 0o700); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestProbeTesseractWithHelper(t *testing.T) {
	withOCRHelper(t)
	exe := ocrHelperExecutable(t)
	t.Setenv("TOL_OCR_HELPER_MODE", "version")
	t.Setenv("TOL_OCR_HELPER_VERSION", "tesseract 5.5.6\n leptonica-1.85.0\n")
	p := ProbeTesseract(exe)
	if !p.Found || p.Path != exe || p.Version != "5.5.6" || p.Err != nil {
		t.Fatalf("probe = %+v", p)
	}
	t.Setenv("TOL_OCR_HELPER_VERSION", "tesseract 4.1.1\n")
	p = ProbeTesseract(exe)
	if p.Found || !errors.Is(p.Err, ErrOCRVersionUnsupported) || p.Version != "4.1.1" {
		t.Fatalf("old version probe = %+v", p)
	}
	p = ProbeTesseract(filepath.Join(t.TempDir(), "nope.exe"))
	if p.Found || !errors.Is(p.Err, ErrOCRNoEngine) {
		t.Fatalf("missing override probe = %+v", p)
	}
}

func TestRunTesseractWithHelper(t *testing.T) {
	withOCRHelper(t)
	exe := ocrHelperExecutable(t)
	dir := t.TempDir()
	argsFile := filepath.Join(dir, "args.txt")
	t.Setenv("TOL_OCR_HELPER_MODE", "run")
	t.Setenv("TOL_OCR_HELPER_TSV", "level\tpage_num\tblock_num\tpar_num\tline_num\tword_num\tleft\ttop\twidth\theight\tconf\ttext\n5\t1\t1\t1\t1\t1\t0\t0\t10\t10\t90\thi\n")
	t.Setenv("TOL_OCR_HELPER_ARGS_FILE", argsFile)
	out, err := RunTesseract(context.Background(), exe, dir, []byte("PNGDATA"))
	if err != nil {
		t.Fatalf("RunTesseract: %v", err)
	}
	if !strings.Contains(string(out), "\thi\n") {
		t.Fatalf("unexpected TSV: %q", out)
	}
	raw, _ := os.ReadFile(argsFile)
	got := string(raw)
	for _, want := range []string{"stdin", "stdout", "--tessdata-dir", dir, "-l", "chi_sim+eng", "tsv"} {
		if !strings.Contains(got, want) {
			t.Fatalf("args missing %q: %s", want, got)
		}
	}

	// 语言包缺失：不能当普通失败去重试文件模式，且要能被 errors.Is 识别。
	os.Remove(argsFile)
	t.Setenv("TOL_OCR_HELPER_MODE", "fail_lang")
	_, err = RunTesseract(context.Background(), exe, dir, []byte("PNGDATA"))
	if !errors.Is(err, ErrOCRModelsMissing) {
		t.Fatalf("missing-language err = %v", err)
	}
	if _, statErr := os.Stat(argsFile); statErr == nil {
		// helper 每次运行都会写 args；语言缺失只应跑一次 stdin（不应再跑文件 fallback）。
		b, _ := os.ReadFile(argsFile)
		if strings.Count(string(b), "\n") > 1 {
			t.Fatalf("missing language retried unexpectedly: %q", b)
		}
	}
}

func TestRunTesseractCancelAndOutputLimit(t *testing.T) {
	withOCRHelper(t)
	exe := ocrHelperExecutable(t)
	dir := t.TempDir()
	t.Setenv("TOL_OCR_HELPER_MODE", "sleep")
	t.Setenv("TOL_OCR_HELPER_SLEEP_MS", "4000")
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()
	start := time.Now()
	_, err := RunTesseract(ctx, exe, dir, []byte("PNG"))
	// 取消应杀掉 4 秒的假识别进程；给并行测试机的调度抖动留足余量。
	if err == nil || time.Since(start) > 2500*time.Millisecond {
		t.Fatalf("cancel err=%v elapsed=%v", err, time.Since(start))
	}

	t.Setenv("TOL_OCR_HELPER_MODE", "big")
	_, err = RunTesseract(context.Background(), exe, dir, []byte("PNG"))
	if !errors.Is(err, ErrOCROutputTooLarge) {
		t.Fatalf("big output err = %v", err)
	}
}

func TestRunTesseractInstaller(t *testing.T) {
	withOCRHelper(t)
	fake := filepath.Join(t.TempDir(), "setup.exe")
	if err := os.WriteFile(fake, []byte("installer"), 0o700); err != nil {
		t.Fatal(err)
	}
	argsFile := filepath.Join(t.TempDir(), "installer-args.txt")
	t.Setenv("TOL_OCR_HELPER_MODE", "installer")
	t.Setenv("TOL_OCR_HELPER_SLEEP_MS", "10")
	t.Setenv("TOL_OCR_HELPER_ARGS_FILE", argsFile)
	t.Setenv("TOL_OCR_HELPER_EXIT", "0")
	code, running, err := RunTesseractInstaller(fake, time.Second)
	if err != nil || running || code != 0 {
		t.Fatalf("installer = code %d running %v err %v", code, running, err)
	}
	b, _ := os.ReadFile(argsFile)
	last := strings.TrimSpace(string(b))
	if !strings.HasSuffix(filepath.ToSlash(last), "/S /CurrentUser") && !strings.HasSuffix(last, "/S /CurrentUser") {
		t.Fatalf("installer args = %q, want /S /CurrentUser at end", b)
	}
	if _, err := os.Stat(fake); !os.IsNotExist(err) {
		t.Fatalf("installer temp file not removed: %v", err)
	}

	// 超时：不杀进程、返回 running；后台完成后清理安装包。
	fake2 := filepath.Join(t.TempDir(), "setup2.exe")
	_ = os.WriteFile(fake2, []byte("installer"), 0o700)
	t.Setenv("TOL_OCR_HELPER_SLEEP_MS", "120")
	code, running, err = RunTesseractInstaller(fake2, 10*time.Millisecond)
	if !running || !errors.Is(err, ErrOCRInstallerStillRunning) || code != 0 {
		t.Fatalf("slow installer = code %d running %v err %v", code, running, err)
	}
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if _, statErr := os.Stat(fake2); os.IsNotExist(statErr) {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("timed-out installer temp file was not cleaned after exit")
}

// TestOCRPlatformHelperProcess 是 tesseract / 安装器的假子进程入口；真实测试
// 通过 ocrCommandContext 把可执行文件指向测试进程自身。
func TestOCRPlatformHelperProcess(t *testing.T) {
	if os.Getenv("GO_WANT_OCR_HELPER") != "1" {
		return
	}
	mode := os.Getenv("TOL_OCR_HELPER_MODE")
	argsIdx := -1
	for i, a := range os.Args {
		if a == "--" {
			argsIdx = i
			break
		}
	}
	var rest []string
	if argsIdx >= 0 {
		rest = os.Args[argsIdx+1:]
	}
	if af := os.Getenv("TOL_OCR_HELPER_ARGS_FILE"); af != "" {
		if f, err := os.OpenFile(af, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600); err == nil {
			_, _ = f.WriteString(strings.Join(rest, " ") + "\n")
			_ = f.Close()
		}
	}
	switch mode {
	case "version":
		fmt.Fprint(os.Stdout, os.Getenv("TOL_OCR_HELPER_VERSION"))
	case "run":
		_, _ = os.Stdout.WriteString(os.Getenv("TOL_OCR_HELPER_TSV"))
	case "fail_lang":
		fmt.Fprintln(os.Stderr, "Failed loading language 'chi_sim'")
		os.Exit(1)
	case "big":
		_, _ = os.Stdout.Write(bytes.Repeat([]byte("x"), ocrStdoutLimit+1024))
	case "sleep":
		ms, _ := strconv.Atoi(os.Getenv("TOL_OCR_HELPER_SLEEP_MS"))
		time.Sleep(time.Duration(ms) * time.Millisecond)
	case "installer":
		ms, _ := strconv.Atoi(os.Getenv("TOL_OCR_HELPER_SLEEP_MS"))
		time.Sleep(time.Duration(ms) * time.Millisecond)
		code, _ := strconv.Atoi(os.Getenv("TOL_OCR_HELPER_EXIT"))
		os.Exit(code)
	}
	os.Exit(0)
}
