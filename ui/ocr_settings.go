//go:build !js

package ui

import (
	"errors"
	"os"

	s "github.com/egoist/mygo/style"
	mgo "github.com/egoist/mygo/ui"
	"github.com/lishuangquan1987/mygo-antdesign/v2/ant"

	"github.com/lishuangquan1987/tol/internal/platform"
)

// ocrEngineStatusText 是引擎状态的一行本地化文案。
func ocrEngineStatusText(tr func(string, ...any) string, c *ocrController) string {
	switch {
	case !c.checked:
		return tr("ocr.checking")
	case c.engine.Found:
		return tr("ocr.engine_found", c.engine.Version, c.engine.Path)
	case errors.Is(c.engineErr, platform.ErrOCRVersionUnsupported):
		return tr("ocr.engine_version_unsupported")
	default:
		return tr("ocr.engine_missing")
	}
}

// ocrModelStatusText 是托管模型状态的一行本地化文案。
func ocrModelStatusText(tr func(string, ...any) string, c *ocrController) string {
	if !c.checked && c.modelDir == "" && len(c.missing) == 0 {
		// 引擎与模型两队探测同时未完成时，用不同措辞区分，避免设置页出现
		// 两遍一模一样的「正在检测 Tesseract…」。
		return tr("ocr.checking_models")
	}
	if c.statusErr != nil {
		return tr("ocr.model_dir_failed")
	}
	if len(c.missing) > 0 {
		// 两个都缺时是“未下载”；只有部分缺失 / 已有文件校验失败时是“损坏”。
		if len(c.missing) == len(platform.OCRModels()) && !ocrAnyModelFileExists(c.modelDir) {
			return tr("ocr.models_missing")
		}
		return tr("ocr.models_corrupt")
	}
	return tr("ocr.models_ready")
}

// ocrAnyModelFileExists 报告托管目录里是否存在任意一个模型文件（仅用于区分
// “未下载”与“损坏”，不会据此放行）。
func ocrAnyModelFileExists(dir string) bool {
	if dir == "" {
		return false
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return false
	}
	names := map[string]bool{}
	for _, e := range entries {
		if !e.IsDir() {
			names[e.Name()] = true
		}
	}
	for _, m := range platform.OCRModels() {
		if names[m.Name] {
			return true
		}
	}
	return false
}

func (a *App) ocrSettingsCard(t *mgo.Theme, tr func(string, ...any) string) {
	c := a.ocrCtl()
	ant.Card(tr("settings.ocr_card"), func() {
		mgo.Column().Style(s.Width(s.Fill), s.Gap(t.Space(3))).Children(func() {
			hintParagraph(tr("settings.ocr_desc"), ant.TextSecondary())
			mgo.Dynamic(func() {
				_ = c.rev.Get()
				busy := c.jobKind != ocrJobNone
				stillRunning := errors.Is(c.jobErr, platform.ErrOCRInstallerStillRunning)

				// 引擎
				liveStatusParagraph(ocrEngineStatusText(tr, c), ant.TextStrong())
				mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Wrap(true), s.Align(s.Center)).Children(func() {
					if !c.checked || !c.engine.Found {
						ant.Button(tr("ocr.install"), ant.Primary(), ant.Disabled(busy || stillRunning), ant.OnClick(a.startOCRInstall))
					}
					ant.Button(tr("ocr.choose_program"), ant.ButtonText(), ant.Disabled(busy), ant.OnClick(a.selectOCRTesseract))
					ant.Button(tr("ocr.redetect"), ant.ButtonText(), ant.Disabled(busy), ant.OnClick(a.redetectOCR))
				})

				// 模型
				liveStatusParagraph(ocrModelStatusText(tr, c), ant.TextStrong())
				mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(2)), s.Wrap(true), s.Align(s.Center)).Children(func() {
					if len(c.missing) > 0 || c.statusErr != nil {
						ant.Button(tr("ocr.download_models"), ant.Primary(), ant.Disabled(busy), ant.OnClick(a.startOCRModelDownload))
					} else if c.checked {
						ant.Button(tr("ocr.redownload_models"), ant.ButtonText(), ant.Disabled(busy), ant.OnClick(a.startOCRModelDownload))
					}
				})
				if c.modelDir != "" {
					hintParagraph(tr("ocr.model_dir", c.modelDir), ant.TextSecondary())
				}

				// 当前准备任务
				switch c.jobKind {
				case ocrJobInstallerDownload:
					liveStatusParagraph(tr("ocr.downloading_installer"))
					liveHintParagraph(tr("ocr.progress", c.jobPercent, ocrSpeedText(c.jobBPS)), ant.TextSecondary())
					ant.Button(tr("ocr.cancel"), ant.ButtonText(), ant.OnClick(a.cancelOCRJob))
				case ocrJobInstalling:
					liveStatusParagraph(tr("ocr.installing"))
				case ocrJobModelsDownload:
					liveStatusParagraph(tr("ocr.downloading_models"))
					liveHintParagraph(tr("ocr.progress", c.jobPercent, ocrSpeedText(c.jobBPS)), ant.TextSecondary())
					ant.Button(tr("ocr.cancel"), ant.ButtonText(), ant.OnClick(a.cancelOCRJob))
				}
				if c.jobErr != nil {
					liveAlert(ocrErrText(tr, c.jobErr), ant.AlertType(ant.StatusError))
				}
				if c.engine.Found && len(c.missing) == 0 && c.checked && c.statusErr == nil {
					liveAlert(tr("ocr.ready"), ant.AlertType(ant.StatusSuccess))
				}

				hintParagraph(tr("ocr.install_notice"), ant.TextSecondary())
				hintParagraph(tr("ocr.license_tip"), ant.TextSecondary())
				mgo.Row().Style(s.Width(s.Fill), s.Gap(t.Space(3)), s.Wrap(true), s.Align(s.Center)).Children(func() {
					ant.Link(tr("ocr.open_release"), platform.OCRInstaller.Source)
					ant.Link(tr("ocr.model_source"), platform.OCRModels()[0].Source)
				})
			})
		})
	})
}
