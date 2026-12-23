//go:build !js

package ui

import (
	"strings"
	"testing"

	mgo "github.com/egoist/mygo/ui"

	"github.com/lishuangquan1987/tol/internal/i18n"
	"github.com/lishuangquan1987/tol/internal/platform"
)

func TestSettingsOCRCardsRenderReadyAndPrerequisites(t *testing.T) {
	if !platform.OCRSupported() {
		t.Skip("OCR settings card is Windows desktop only")
	}
	setupTempHomeAppData(t)
	a := NewApp("ux-test")
	a.lang.Set(i18n.ZhHans)
	c := a.ocrCtl()
	c.checked = true
	c.engine = TesseractProbeView{Found: true, Path: `C:\fake\tesseract.exe`, Version: "5.5.6"}
	c.modelDir = `C:\fake\models`
	c.missing = nil
	tt := mgo.NewTester(a.View, 1440, 2400)
	defer tt.Close()
	a.selected.Set("settings")
	tt.Frame()
	texts := strings.Join(tt.Texts(), " | ")
	for _, want := range []string{
		"文字识别（Tesseract）",
		"已安装 Tesseract 5.5.6",
		"识别模型已就绪（简体中文 + 英文）",
		"文字识别已就绪",
		"查看 Tesseract 5.5.6 发布页",
	} {
		if !strings.Contains(texts, want) {
			t.Fatalf("settings OCR card missing %q: %s", want, texts)
		}
	}

	// 缺模型时展示下载按钮；缺引擎时展示安装按钮。
	a2 := NewApp("ux-test-2")
	a2.lang.Set(i18n.ZhHans)
	c2 := a2.ocrCtl()
	c2.checked = true
	c2.engine = TesseractProbeView{Found: true, Path: `C:\fake\tesseract.exe`, Version: "5.5.6"}
	c2.modelDir = `C:\fake\models`
	c2.missing = []string{"chi_sim.traineddata", "eng.traineddata"}
	tt2 := mgo.NewTester(a2.View, 1440, 2400)
	defer tt2.Close()
	a2.selected.Set("settings")
	tt2.Frame()
	texts2 := strings.Join(tt2.Texts(), " | ")
	for _, want := range []string{"下载模型（约 6.6 MB）", "识别模型未下载"} {
		if !strings.Contains(texts2, want) {
			t.Fatalf("settings OCR missing-model state lacks %q: %s", want, texts2)
		}
	}
	a3 := NewApp("ux-test-3")
	a3.lang.Set(i18n.ZhHans)
	c3 := a3.ocrCtl()
	c3.checked = true
	c3.engine = TesseractProbeView{}
	c3.engineErr = platform.ErrOCRNoEngine
	c3.modelDir = `C:\fake\models`
	c3.missing = []string{"chi_sim.traineddata", "eng.traineddata"}
	tt3 := mgo.NewTester(a3.View, 1440, 2400)
	defer tt3.Close()
	a3.selected.Set("settings")
	tt3.Frame()
	texts3 := strings.Join(tt3.Texts(), " | ")
	for _, want := range []string{"未检测到 Tesseract", "安装 Tesseract（约 20.5 MB）"} {
		if !strings.Contains(texts3, want) {
			t.Fatalf("settings OCR missing-engine state lacks %q: %s", want, texts3)
		}
	}
}
