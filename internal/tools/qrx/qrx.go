// Package qrx 封装二维码生成：把内容编码为模块矩阵并输出 SVG。
// 编码器来自 MIT 许可的 go-qrcode（见 internal/tools/qrcodegen/LICENSE）。
package qrx

import (
	"fmt"
	"strings"

	"github.com/lishuangquan1987/tol/internal/i18n"
	qrcodegen "github.com/lishuangquan1987/tol/internal/tools/qrcodegen"
)

// Levels 是支持的纠错级别（L / M / Q / H）。
var Levels = []string{"L", "M", "Q", "H"}

func levelOf(s string) qrcodegen.RecoveryLevel {
	switch strings.ToUpper(strings.TrimSpace(s)) {
	case "L":
		return qrcodegen.Low
	case "H":
		return qrcodegen.Highest
	case "Q":
		return qrcodegen.High
	default:
		return qrcodegen.Medium
	}
}

// Matrix 返回二维码模块矩阵（含静区），true 表示黑点。
func Matrix(content, level string) ([][]bool, error) {
	if content == "" {
		return nil, i18n.E("err.qr.empty")
	}
	q, err := qrcodegen.New(content, levelOf(level))
	if err != nil {
		if strings.Contains(err.Error(), "too long") {
			return nil, i18n.E("err.qr.too_long")
		}
		return nil, i18n.E("err.qr.encode", err)
	}
	return q.Bitmap(), nil
}

// SVG 生成二维码的 SVG 源码（纯黑码点 + 白底，按 8 像素/模块输出）。
func SVG(content, level string) (string, error) {
	m, err := Matrix(content, level)
	if err != nil {
		return "", err
	}
	size := len(m)
	scale := 8
	px := size * scale
	var b strings.Builder
	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" width="%d" height="%d" viewBox="0 0 %d %d" shape-rendering="crispEdges">`, px, px, size, size)
	fmt.Fprintf(&b, `<rect width="%d" height="%d" fill="#ffffff"/>`, size, size)
	b.WriteString(`<path fill="#000000" d="`)
	for y, row := range m {
		for x, on := range row {
			if on {
				fmt.Fprintf(&b, "M%d %dh1v1h-1z", x, y)
			}
		}
	}
	b.WriteString(`"/></svg>`)
	return b.String(), nil
}
