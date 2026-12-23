//go:build !js

package ui

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/lishuangquan1987/tol/internal/platform"
	"github.com/lishuangquan1987/tol/internal/tools/tessx"
)

var (
	errOCRInstallCancelled    = errors.New("ui: ocr install cancelled")
	errOCRInstallFailed       = errors.New("ui: ocr install failed")
	errOCRInstallNotInstalled = errors.New("ui: ocr install finished without engine")
)

// 测试注入点：默认都调用平台实现。
var (
	ocrProbeFn         = platform.ProbeTesseract
	ocrModelDirFn      = platform.OCRModelDir
	ocrMissingModelsFn = platform.MissingOCRModels
	ocrDownloadFileFn  = func(a *App, ctx context.Context, spec platform.OCRDownload, outPath string, progress func(ghDlProgress)) error {
		return a.downloadVerifiedOCRFile(ctx, spec, outPath, progress)
	}
	ocrRunInstallerFn = platform.RunTesseractInstaller
	ocrRunTesseractFn = platform.RunTesseract
	ocrPreprocessFn   = tessx.PreprocessPNG
	ocrParseTSVFn     = tessx.ParseTSV
	ocrInstallerWait  = platform.OCRInstallerWait
	ocrCopyTextFn     = platform.WriteClipboardText
)

func (a *App) ocrReady() bool {
	c := a.ocrCtl()
	return c.checked && c.engine.Found && c.statusErr == nil && len(c.missing) == 0
}

// ensureOCRStatus 异步探测 Tesseract 版本、校验托管模型文件。force 会在已有探测
// 在途时作废旧代次并重新开始；普通调用在已探测过且无在途请求时直接返回。
func (a *App) ensureOCRStatus(force bool) {
	c := a.ocrCtl()
	if c.checking {
		if !force {
			return
		}
	}
	if c.checked && !force && !c.checking {
		return
	}
	c.checking = true
	c.gen++
	gen := c.gen
	override, _ := platform.StoreGet("ocr.tesseractPath")
	override = strings.TrimSpace(override)
	go func() {
		probe := ocrProbeFn(override)
		dir, derr := ocrModelDirFn()
		var missing []string
		if derr == nil {
			missing = ocrMissingModelsFn(dir)
		}
		a.postUI(func() {
			c := a.ocrCtl()
			if c.gen != gen {
				return
			}
			c.checking = false
			c.checked = true
			c.engine = TesseractProbeView{Found: probe.Found, Path: probe.Path, Version: probe.Version}
			c.engineErr = probe.Err
			c.modelDir = dir
			c.missing = missing
			c.statusErr = derr
			c.rev.Set(c.rev.Peek() + 1)
			a.afterOCRStatusChange()
		})
	}()
}

// redetectOCR 清掉「安装仍在后台」的提示并重新探测（设置页 / 浮窗的「重新检测」）。
func (a *App) redetectOCR() {
	c := a.ocrCtl()
	if c.jobKind == ocrJobNone && c.jobErr != nil && errors.Is(c.jobErr, platform.ErrOCRInstallerStillRunning) {
		c.jobErr = nil
		c.rev.Set(c.rev.Peek() + 1)
	}
	a.ensureOCRStatus(true)
}

// startOCRInstall 启动 App 级单飞准备任务：经最快镜像下载官方安装包 → 校验 →
// 静默安装 → 重新探测。任何阶段都不允许并发第二个准备任务。
func (a *App) startOCRInstall() {
	c := a.ocrCtl()
	if c.jobKind != ocrJobNone || errors.Is(c.jobErr, platform.ErrOCRInstallerStillRunning) {
		return
	}
	c.jobGen++
	gen := c.jobGen
	c.jobKind = ocrJobInstallerDownload
	c.jobPercent = 0
	c.jobBPS = 0
	c.jobETA = -1
	c.jobErr = nil
	c.installExit = 0
	ctx, cancel := context.WithCancel(context.Background())
	c.jobCancel = cancel
	c.rev.Set(c.rev.Peek() + 1)
	override, _ := platform.StoreGet("ocr.tesseractPath")
	go a.runOCRInstallJob(ctx, gen, strings.TrimSpace(override))
}

func (a *App) startOCRModelDownload() {
	c := a.ocrCtl()
	if c.jobKind != ocrJobNone {
		return
	}
	c.jobGen++
	gen := c.jobGen
	c.jobKind = ocrJobModelsDownload
	c.jobPercent = 0
	c.jobBPS = 0
	c.jobETA = -1
	c.jobErr = nil
	ctx, cancel := context.WithCancel(context.Background())
	c.jobCancel = cancel
	c.rev.Set(c.rev.Peek() + 1)
	go a.runOCRModelDownloadJob(ctx, gen)
}

// cancelOCRJob 只取消仍在下载阶段的准备任务；正在运行的 NSIS 安装器不可取消
// （强行终止可能留下半装状态），此时 cancel 函数为 nil / 界面不显示取消按钮。
func (a *App) cancelOCRJob() {
	c := a.ocrCtl()
	if c.jobKind != ocrJobInstallerDownload && c.jobKind != ocrJobModelsDownload {
		return
	}
	if c.jobCancel != nil {
		c.jobCancel()
	}
}

func (a *App) completeOCRJobError(gen uint64, err error) {
	a.postUI(func() {
		c := a.ocrCtl()
		if c.jobGen != gen {
			return
		}
		c.jobKind = ocrJobNone
		c.jobCancel = nil
		c.jobPercent = 0
		c.jobBPS = 0
		c.jobETA = -1
		if errors.Is(err, context.Canceled) {
			err = nil
		}
		c.jobErr = err
		c.rev.Set(c.rev.Peek() + 1)
	})
}

func (a *App) runOCRInstallJob(ctx context.Context, gen uint64, override string) {
	f, err := os.CreateTemp("", "tol-ocr-setup-*.exe")
	if err != nil {
		a.completeOCRJobError(gen, err)
		return
	}
	installerPath := f.Name()
	_ = f.Close()
	_ = os.Remove(installerPath)
	handedToInstaller := false
	defer func() {
		if !handedToInstaller {
			_ = os.Remove(installerPath)
		}
	}()
	progress := func(p ghDlProgress) {
		a.postUI(func() {
			c := a.ocrCtl()
			if c.jobGen != gen || c.jobKind != ocrJobInstallerDownload {
				return
			}
			c.jobPercent = clampInt(p.Percent, 0, 100)
			c.jobBPS = p.BPS
			c.jobETA = p.ETASeconds
			c.rev.Set(c.rev.Peek() + 1)
		})
	}
	if err := ocrDownloadFileFn(a, ctx, platform.OCRInstaller, installerPath, progress); err != nil {
		a.completeOCRJobError(gen, err)
		return
	}
	if ctx.Err() != nil {
		a.completeOCRJobError(gen, ctx.Err())
		return
	}
	a.postUI(func() {
		c := a.ocrCtl()
		if c.jobGen != gen {
			return
		}
		c.jobKind = ocrJobInstalling
		c.jobPercent = 100
		c.jobBPS = 0
		c.jobETA = -1
		c.rev.Set(c.rev.Peek() + 1)
	})
	handedToInstaller = true
	code, running, ierr := ocrRunInstallerFn(installerPath, ocrInstallerWait)
	if running || errors.Is(ierr, platform.ErrOCRInstallerStillRunning) {
		a.postUI(func() {
			c := a.ocrCtl()
			if c.jobGen != gen {
				return
			}
			c.jobKind = ocrJobNone
			c.jobCancel = nil
			c.jobPercent = 0
			c.jobBPS = 0
			c.jobETA = -1
			c.jobErr = platform.ErrOCRInstallerStillRunning
			c.rev.Set(c.rev.Peek() + 1)
		})
		return
	}
	// 安装器退出不等于成功：重新探测到受支持的 5.x 才算装好。
	probe := ocrProbeFn(override)
	a.postUI(func() {
		c := a.ocrCtl()
		if c.jobGen != gen {
			return
		}
		c.jobKind = ocrJobNone
		c.jobCancel = nil
		c.jobPercent = 0
		c.jobBPS = 0
		c.jobETA = -1
		c.installExit = code
		if probe.Found {
			c.engine = TesseractProbeView{Found: true, Path: probe.Path, Version: probe.Version}
			c.engineErr = nil
			c.jobErr = nil
			c.rev.Set(c.rev.Peek() + 1)
			a.afterOCRStatusChange()
			a.ensureOCRStatus(true)
			return
		}
		c.engine = TesseractProbeView{Found: false, Path: probe.Path, Version: probe.Version}
		c.engineErr = probe.Err
		switch {
		case code == 1223:
			c.jobErr = errOCRInstallCancelled
		case ierr != nil:
			c.jobErr = fmt.Errorf("%w: %v", errOCRInstallFailed, ierr)
		default:
			c.jobErr = errOCRInstallNotInstalled
		}
		c.rev.Set(c.rev.Peek() + 1)
		a.afterOCRStatusChange()
	})
}

func (a *App) runOCRModelDownloadJob(ctx context.Context, gen uint64) {
	dir, err := ocrModelDirFn()
	if err != nil {
		a.completeOCRJobError(gen, err)
		return
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		a.completeOCRJobError(gen, err)
		return
	}
	specs := platform.OCRModels()
	if len(specs) == 0 {
		a.completeOCRJobError(gen, errors.New("ui: empty OCR model manifest"))
		return
	}
	var total int64
	for _, s := range specs {
		total += s.Size
	}
	if total <= 0 {
		total = 1
	}
	var tmps []string
	cleanup := func() {
		for _, p := range tmps {
			_ = os.Remove(p)
		}
	}
	var doneBytes int64
	for _, spec := range specs {
		tmp := filepath.Join(dir, spec.Name+".download")
		_ = os.Remove(tmp)
		tmps = append(tmps, tmp)
		spec := spec
		doneBefore := doneBytes
		progress := func(p ghDlProgress) {
			a.postUI(func() {
				c := a.ocrCtl()
				if c.jobGen != gen || c.jobKind != ocrJobModelsDownload {
					return
				}
				done := doneBefore + spec.Size*int64(clampInt(p.Percent, 0, 100))/100
				c.jobPercent = int(done * 100 / total)
				c.jobBPS = p.BPS
				c.jobETA = p.ETASeconds
				c.rev.Set(c.rev.Peek() + 1)
			})
		}
		if err := ocrDownloadFileFn(a, ctx, spec.OCRDownload, tmp, progress); err != nil {
			cleanup()
			a.completeOCRJobError(gen, err)
			return
		}
		if ctx.Err() != nil {
			cleanup()
			a.completeOCRJobError(gen, ctx.Err())
			return
		}
		doneBytes += spec.Size
	}
	// 全部下载并校验通过后才替换正式文件；Windows 的 os.Rename 不能覆盖已存在
	// 文件，先删除旧文件再改名（就绪检查始终校验大小 + SHA-256，不会把半成品当可用）。
	for i, spec := range specs {
		final := filepath.Join(dir, spec.Name)
		if err := os.Remove(final); err != nil && !os.IsNotExist(err) {
			cleanup()
			a.completeOCRJobError(gen, err)
			return
		}
		if err := os.Rename(tmps[i], final); err != nil {
			cleanup()
			a.completeOCRJobError(gen, err)
			return
		}
	}
	if bad := ocrMissingModelsFn(dir); len(bad) > 0 {
		a.completeOCRJobError(gen, fmt.Errorf("%w: %s", platform.ErrOCRModelsMissing, strings.Join(bad, ",")))
		return
	}
	a.postUI(func() {
		c := a.ocrCtl()
		if c.jobGen != gen {
			return
		}
		c.jobKind = ocrJobNone
		c.jobCancel = nil
		c.jobPercent = 100
		c.jobBPS = 0
		c.jobETA = -1
		c.jobErr = nil
		c.rev.Set(c.rev.Peek() + 1)
		a.afterOCRStatusChange()
		a.ensureOCRStatus(true)
	})
}

// selectOCRTesseract 让用户手动选择 tesseract.exe，保存到偏好后重新探测。
func (a *App) selectOCRTesseract() {
	p, err := platform.PickFile(a.t("ocr.choose_program"), []platform.FileFilter{{Name: "Tesseract", Exts: []string{"exe"}}})
	if err != nil || strings.TrimSpace(p) == "" {
		return
	}
	_ = platform.StoreSet("ocr.tesseractPath", p)
	a.redetectOCR()
}

// ocrErrText 把 OCR 准备 / 识别错误按当前语言渲染为可行动文案。
func ocrErrText(tr func(string, ...any) string, err error) string {
	switch {
	case err == nil:
		return ""
	case errors.Is(err, context.Canceled):
		return tr("ocr.err_cancelled")
	case errors.Is(err, context.DeadlineExceeded):
		return tr("ocr.err_timeout")
	case errors.Is(err, errOCRInstallCancelled):
		return tr("ocr.err_install_cancelled")
	case errors.Is(err, errOCRInstallNotInstalled):
		return tr("ocr.err_install_not_installed")
	case errors.Is(err, errOCRInstallFailed):
		return tr("ocr.err_install_failed")
	case errors.Is(err, platform.ErrOCRInstallerStillRunning):
		return tr("ocr.err_still_running")
	case errors.Is(err, platform.ErrOCRSizeMismatch), errors.Is(err, platform.ErrOCRChecksumMismatch):
		return tr("ocr.err_checksum")
	case errors.Is(err, platform.ErrOCRModelsMissing):
		return tr("ocr.err_models_missing")
	case errors.Is(err, platform.ErrOCRVersionUnsupported):
		return tr("ocr.err_version")
	case errors.Is(err, platform.ErrOCRNoEngine):
		return tr("ocr.err_engine_missing")
	case errors.Is(err, platform.ErrOCRRunFailed), errors.Is(err, platform.ErrOCROutputTooLarge):
		return tr("ocr.err_recognize_failed")
	default:
		return tr("ocr.err_generic")
	}
}

// ocrSpeedText 把字节每秒格式化为简短文本；0 时返回 "—"。
func ocrSpeedText(bps float64) string {
	if bps <= 0 {
		return "—"
	}
	if bps >= 1024*1024 {
		return fmt.Sprintf("%.1f MB", bps/(1024*1024))
	}
	return fmt.Sprintf("%.0f KB", bps/1024)
}

// ocrJobBusy 报告是否有准备任务在进行。
func (a *App) ocrJobBusy() bool {
	return a.ocrCtl().jobKind != ocrJobNone
}
