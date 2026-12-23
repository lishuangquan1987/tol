//go:build !js

package platform

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// OCRDownload 描述一个从 GitHub 下载的固定版本文件。大小与 SHA-256 必须随版本
// 一同更新；下载内容只有通过校验才能被安装 / 启用。
type OCRDownload struct {
	Name    string
	URL     string
	Size    int64
	SHA256  string
	License string
	Source  string
}

// OCRModelSpec 是一个 Tesseract 语言模型。
type OCRModelSpec struct {
	OCRDownload
	Lang string
}

const (
	ocrTessdataFastCommit = "87416418657359cb625c412a48b6e1d6d41c29bd"
	ocrReleaseTag         = "5.5.6"
)

// OCRInstaller 是 Tesseract 5.5.6 官方 Windows 安装包（未签名，约 20.5 MB）。
// 大小与 SHA-256 来自 GitHub Release API 的资产元数据。
var OCRInstaller = OCRDownload{
	Name:    "tesseract-ocr-w64-setup-5.5.6.20261219.exe",
	URL:     "https://github.com/tesseract-ocr/tesseract/releases/download/" + ocrReleaseTag + "/tesseract-ocr-w64-setup-5.5.6.20261219.exe",
	Size:    20531742,
	SHA256:  "094084a2c183be3b2d834ae5e15a942ebb85695ea164b1364e50d650c931d7e8",
	License: "Apache-2.0",
	Source:  "https://github.com/tesseract-ocr/tesseract/releases/tag/" + ocrReleaseTag,
}

// OCRModels 返回 TOL 托管的中文 / 英文模型（tessdata_fast，固定 commit）。
// 顺序固定：chi_sim、eng；两个都完整才视为模型就绪。
func OCRModels() []OCRModelSpec {
	base := "https://raw.githubusercontent.com/tesseract-ocr/tessdata_fast/" + ocrTessdataFastCommit + "/"
	return []OCRModelSpec{
		{
			OCRDownload: OCRDownload{
				Name:    "chi_sim.traineddata",
				URL:     base + "chi_sim.traineddata",
				Size:    2469156,
				SHA256:  "a5fcb6f0db1e1d6d8522f39db4e848f05984669172e584e8d76b6b3141e1f730",
				License: "Apache-2.0",
				Source:  "https://github.com/tesseract-ocr/tessdata_fast/tree/" + ocrTessdataFastCommit,
			},
			Lang: "chi_sim",
		},
		{
			OCRDownload: OCRDownload{
				Name:    "eng.traineddata",
				URL:     base + "eng.traineddata",
				Size:    4113088,
				SHA256:  "7d4322bd2a7749724879683fc3912cb542f19906c83bcc1a52132556427170b2",
				License: "Apache-2.0",
				Source:  "https://github.com/tesseract-ocr/tessdata_fast/tree/" + ocrTessdataFastCommit,
			},
			Lang: "eng",
		},
	}
}

var (
	// ErrOCRSizeMismatch / ErrOCRChecksumMismatch 是下载校验失败的两类明确原因。
	ErrOCRSizeMismatch     = errors.New("platform: ocr file size mismatch")
	ErrOCRChecksumMismatch = errors.New("platform: ocr file checksum mismatch")
)

// OCRModelDir 返回 TOL 托管模型目录（用户配置目录 / tol / ocr / tessdata）。
// 环境变量 TOL_OCR_MODEL_DIR 可覆盖，供测试与离线部署隔离真实目录。
func OCRModelDir() (string, error) {
	if v := strings.TrimSpace(os.Getenv("TOL_OCR_MODEL_DIR")); v != "" {
		return v, nil
	}
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "tol", "ocr", "tessdata"), nil
}

// VerifyOCRDownload 校验文件字节数与 SHA-256；任何不匹配返回对应错误。
func VerifyOCRDownload(path string, spec OCRDownload) error {
	st, err := os.Stat(path)
	if err != nil {
		return err
	}
	if st.IsDir() {
		return fmt.Errorf("platform: %s 是目录", path)
	}
	if spec.Size > 0 && st.Size() != spec.Size {
		return fmt.Errorf("%w: got %d want %d", ErrOCRSizeMismatch, st.Size(), spec.Size)
	}
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return err
	}
	got := hex.EncodeToString(h.Sum(nil))
	if !strings.EqualFold(got, spec.SHA256) {
		return fmt.Errorf("%w: got %s", ErrOCRChecksumMismatch, got)
	}
	return nil
}

// MissingOCRModels 返回托管目录中缺失或校验失败的模型文件名。
func MissingOCRModels(dir string) []string {
	var missing []string
	for _, spec := range OCRModels() {
		if err := VerifyOCRDownload(filepath.Join(dir, spec.Name), spec.OCRDownload); err != nil {
			missing = append(missing, spec.Name)
		}
	}
	return missing
}

// OCRModelsIntact 报告托管目录内全部模型是否完整且校验通过。
func OCRModelsIntact(dir string) bool {
	return len(MissingOCRModels(dir)) == 0
}
