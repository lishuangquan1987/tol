//go:build !js

package ui

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/lishuangquan1987/tol/internal/platform"
)

func waitOCR(t *testing.T, cond func() bool, msg string) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal(msg)
}

// withOCRTestHooks 安装同步 postUI 与可控的引擎 / 模型 / 安装器桩；返回可观察的状态。
func withOCRTestHooks(t *testing.T) (modelDir string, installed *atomic.Bool) {
	t.Helper()
	prevPost := postUIHook
	postUIHook = func(fn func()) { fn() }
	t.Cleanup(func() { postUIHook = prevPost })

	prevProbe, prevDir, prevMissing := ocrProbeFn, ocrModelDirFn, ocrMissingModelsFn
	prevDownload, prevInstaller, prevWait := ocrDownloadFileFn, ocrRunInstallerFn, ocrInstallerWait
	t.Cleanup(func() {
		ocrProbeFn, ocrModelDirFn, ocrMissingModelsFn = prevProbe, prevDir, prevMissing
		ocrDownloadFileFn, ocrRunInstallerFn, ocrInstallerWait = prevDownload, prevInstaller, prevWait
	})

	modelDir = t.TempDir()
	installed = &atomic.Bool{}
	ocrProbeFn = func(string) platform.TesseractProbe {
		if installed.Load() {
			return platform.TesseractProbe{Found: true, Path: "C:/fake/tesseract.exe", Version: "5.5.6"}
		}
		return platform.TesseractProbe{Err: platform.ErrOCRNoEngine}
	}
	ocrModelDirFn = func() (string, error) { return modelDir, nil }
	ocrMissingModelsFn = func(dir string) []string {
		var missing []string
		for _, m := range platform.OCRModels() {
			st, err := os.Stat(filepath.Join(dir, m.Name))
			if err != nil || st.Size() == 0 {
				missing = append(missing, m.Name)
			}
		}
		return missing
	}
	ocrDownloadFileFn = func(_ *App, _ context.Context, spec platform.OCRDownload, outPath string, progress func(ghDlProgress)) error {
		if progress != nil {
			progress(ghDlProgress{Percent: 35, BPS: 1024 * 1024})
		}
		if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(outPath, []byte("fake:"+spec.Name), 0o600); err != nil {
			return err
		}
		if progress != nil {
			progress(ghDlProgress{Percent: 100, BPS: 2 * 1024 * 1024})
		}
		return nil
	}
	ocrRunInstallerFn = func(path string, _ time.Duration) (int, bool, error) {
		installed.Store(true)
		_ = os.Remove(path)
		return 0, false, nil
	}
	ocrInstallerWait = time.Second
	return modelDir, installed
}

func TestOCRControllerInstallThenDownloadModels(t *testing.T) {
	dir, _ := withOCRTestHooks(t)
	a := &App{ocr: newOCRController()}
	c := a.ocrCtl()

	a.ensureOCRStatus(true)
	waitOCR(t, func() bool { return c.checked && !c.checking }, "initial status check did not finish")
	if a.ocrReady() || c.engine.Found {
		t.Fatalf("expected not-ready without engine: engine=%+v missing=%v", c.engine, c.missing)
	}
	if got := len(c.missing); got != 2 {
		t.Fatalf("missing models = %d, want 2", got)
	}

	a.startOCRInstall()
	waitOCR(t, func() bool { return c.jobKind == ocrJobNone && c.engine.Found && c.checked && !c.checking }, "install flow did not finish")
	if c.jobErr != nil {
		t.Fatalf("install jobErr = %v", c.jobErr)
	}
	if c.engine.Version != "5.5.6" || c.jobPercent != 0 {
		t.Fatalf("engine=%+v jobPercent=%d", c.engine, c.jobPercent)
	}
	if a.ocrReady() {
		t.Fatal("should still need models after engine install")
	}

	a.startOCRModelDownload()
	waitOCR(t, func() bool { return c.jobKind == ocrJobNone && c.checked && !c.checking && len(c.missing) == 0 }, "model download did not finish")
	if c.jobErr != nil {
		t.Fatalf("model jobErr = %v", c.jobErr)
	}
	if !a.ocrReady() {
		t.Fatalf("expected ready, missing=%v engine=%+v", c.missing, c.engine)
	}
	for _, m := range platform.OCRModels() {
		if _, err := os.Stat(filepath.Join(dir, m.Name)); err != nil {
			t.Fatalf("model file %s missing: %v", m.Name, err)
		}
		if _, err := os.Stat(filepath.Join(dir, m.Name+".download")); !os.IsNotExist(err) {
			t.Fatalf("temp model file left behind: %s", m.Name)
		}
	}
}

func TestOCRControllerModelChecksumErrorAndRetry(t *testing.T) {
	_, _ = withOCRTestHooks(t)
	dir := t.TempDir()
	ocrModelDirFn = func() (string, error) { return dir, nil }
	a := &App{ocr: newOCRController()}
	c := a.ocrCtl()
	c.checked = true
	c.engine = TesseractProbeView{Found: true, Path: "x", Version: "5.5.6"}
	c.missing = []string{"chi_sim.traineddata", "eng.traineddata"}
	ocrDownloadFileFn = func(*App, context.Context, platform.OCRDownload, string, func(ghDlProgress)) error {
		return platform.ErrOCRChecksumMismatch
	}
	a.startOCRModelDownload()
	waitOCR(t, func() bool { return c.jobKind == ocrJobNone }, "checksum failure job did not end")
	if !errors.Is(c.jobErr, platform.ErrOCRChecksumMismatch) {
		t.Fatalf("jobErr = %v, want checksum mismatch", c.jobErr)
	}
	tr := func(key string, _ ...any) string { return key }
	if got := ocrErrText(tr, c.jobErr); got != "ocr.err_checksum" {
		t.Fatalf("error text key = %q", got)
	}
	if a.ocrJobBusy() {
		t.Fatal("job should not stay busy after failure")
	}
	if got := filepath.Dir(filepath.Join(dir, "chi_sim.traineddata.download")); got != dir {
		t.Fatalf("unexpected dir %q", got)
	}
}

func TestOCRControllerInstallCancelledAndStillRunning(t *testing.T) {
	_, installed := withOCRTestHooks(t)
	ocrRunInstallerFn = func(path string, _ time.Duration) (int, bool, error) {
		return 1223, false, errors.New("exit status 1223")
	}
	a := &App{ocr: newOCRController()}
	c := a.ocrCtl()
	c.checked = true
	c.engine = TesseractProbeView{}
	c.missing = []string{"chi_sim.traineddata", "eng.traineddata"}
	a.startOCRInstall()
	waitOCR(t, func() bool { return c.jobKind == ocrJobNone }, "cancelled install job did not end")
	if !errors.Is(c.jobErr, errOCRInstallCancelled) {
		t.Fatalf("jobErr = %v, want errOCRInstallCancelled", c.jobErr)
	}
	if installed.Load() {
		t.Fatal("cancelled install should not report engine")
	}
	if got := ocrErrText(func(key string, _ ...any) string { return key }, c.jobErr); got != "ocr.err_install_cancelled" {
		t.Fatalf("error text key = %q", got)
	}

	ocrRunInstallerFn = func(path string, _ time.Duration) (int, bool, error) {
		return 0, true, platform.ErrOCRInstallerStillRunning
	}
	c.jobErr = nil
	a.startOCRInstall()
	waitOCR(t, func() bool {
		return c.jobKind == ocrJobNone && errors.Is(c.jobErr, platform.ErrOCRInstallerStillRunning)
	}, "still-running install state not recorded")
	gen := c.jobGen
	a.startOCRInstall() // 应被 still-running 守卫拦住
	time.Sleep(20 * time.Millisecond)
	if c.jobGen != gen || c.jobKind != ocrJobNone {
		t.Fatalf("still-running guard failed: gen %d->%d kind=%d", gen, c.jobGen, c.jobKind)
	}
	a.redetectOCR()
	waitOCR(t, func() bool { return c.jobErr == nil && !c.checking && c.checked }, "redetect did not clear still-running")
}

func TestOCRControllerInstallNotInstalledAndEngineErrors(t *testing.T) {
	_, _ = withOCRTestHooks(t)
	ocrRunInstallerFn = func(path string, _ time.Duration) (int, bool, error) { return 0, false, nil }
	a := &App{ocr: newOCRController()}
	c := a.ocrCtl()
	c.checked = true
	a.startOCRInstall()
	waitOCR(t, func() bool { return c.jobKind == ocrJobNone }, "not-installed job did not end")
	if !errors.Is(c.jobErr, errOCRInstallNotInstalled) {
		t.Fatalf("jobErr = %v", c.jobErr)
	}
	if got := ocrErrText(func(key string, _ ...any) string { return key }, c.jobErr); got != "ocr.err_install_not_installed" {
		t.Fatalf("error text key = %q", got)
	}
	for _, tc := range []struct {
		err  error
		want string
	}{
		{platform.ErrOCRNoEngine, "ocr.err_engine_missing"},
		{platform.ErrOCRVersionUnsupported, "ocr.err_version"},
		{platform.ErrOCRModelsMissing, "ocr.err_models_missing"},
		{platform.ErrOCRRunFailed, "ocr.err_recognize_failed"},
		{context.DeadlineExceeded, "ocr.err_timeout"},
		{errors.New("other"), "ocr.err_generic"},
	} {
		if got := ocrErrText(func(key string, _ ...any) string { return key }, tc.err); got != tc.want {
			t.Fatalf("ocrErrText(%v) = %q, want %q", tc.err, got, tc.want)
		}
	}
	if ocrSpeedText(0) != "—" || !strings.Contains(ocrSpeedText(2*1024*1024), "MB") {
		t.Fatalf("speed text wrong: %q %q", ocrSpeedText(0), ocrSpeedText(2*1024*1024))
	}
}
