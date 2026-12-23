package ui

import (
	"context"

	mgo "github.com/egoist/mygo/ui"
)

// OCR 准备任务类型。
const (
	ocrJobNone = iota
	ocrJobInstallerDownload
	ocrJobInstalling
	ocrJobModelsDownload
)

// ocrController 保存桌面 OCR 的 App 级状态（设置页与钉图浮窗共用）。字段只在
// UI 线程读写；后台任务通过 postUI 提交结果。类型放在无 build tag 文件里，让
// App 结构在 Web 构建中也能引用，真正的平台实现见 ocr.go / ocr_download.go。
type ocrController struct {
	rev *mgo.Signal[int]

	checked   bool
	checking  bool
	gen       uint64
	engine    TesseractProbeView
	engineErr error
	modelDir  string
	missing   []string
	statusErr error

	jobKind     int
	jobGen      uint64
	jobPercent  int
	jobBPS      float64
	jobETA      int
	jobErr      error
	jobCancel   context.CancelFunc
	installExit int

	gate chan struct{} // 全局同时只允许一个 Tesseract 识别进程
}

// TesseractProbeView 是 platform.ProbeTesseract 结果中 UI 需要的字段（不引用
// 平台专属类型，方便 Web 构建编译 App 结构）。
type TesseractProbeView struct {
	Found   bool
	Path    string
	Version string
}

func newOCRController() *ocrController {
	return &ocrController{
		rev:  mgo.NewSignal(0),
		gate: make(chan struct{}, 1),
	}
}

func (a *App) ocrCtl() *ocrController {
	if a.ocr == nil {
		a.ocr = newOCRController()
	}
	return a.ocr
}
