//go:build !js

package ui

import (
	"os"
	"path/filepath"
	"runtime"
	"sync"

	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
)

// 截图文字标注的字体加载属于平台 / UI 层：internal/tools/shotx 只做纯绘制，
// 由本文件定位并读取系统中文字体，再通过 shotx.FaceProvider 注入 face。
// 找不到字体、字体解析失败或 face 缺字形时，shotx 回退内置 5×7 点阵字形。

var (
	shotFontOnce sync.Once
	shotFontMain *opentype.Font
)

// shotFontFace 为指定像素字号返回字体 face；系统没有可用中文字体时返回 nil，
// 由 shotx 的 5×7 回退字形接管。
func shotFontFace(size float64) font.Face {
	shotFontOnce.Do(loadShotFont)
	f := shotFontMain
	if f == nil || size <= 0 {
		return nil
	}
	face, err := opentype.NewFace(f, &opentype.FaceOptions{
		Size:    size,
		DPI:     72,
		Hinting: font.HintingFull,
	})
	if err != nil {
		return nil
	}
	return face
}

// loadShotFont 懒加载系统中文字体（找不到时 shotFontMain 保持 nil）。
func loadShotFont() {
	for _, p := range shotFontCandidates() {
		data, err := os.ReadFile(p)
		if err != nil || len(data) == 0 {
			continue
		}
		if f, err := opentype.Parse(data); err == nil && f != nil {
			shotFontMain = f
			return
		}
		coll, err := opentype.ParseCollection(data)
		if err != nil || coll == nil || coll.NumFonts() == 0 {
			continue
		}
		if f, err := coll.Font(0); err == nil && f != nil {
			shotFontMain = f
			return
		}
	}
}

// shotFontCandidates 按优先级列出各平台常见的中文字体（同时兼容无中文字体的系统；
// 只有拉丁字体的系统也能工作：shotx 会按字形覆盖逐字符回退 5×7）。
func shotFontCandidates() []string {
	var out []string
	add := func(paths ...string) {
		for _, p := range paths {
			if p != "" {
				out = append(out, p)
			}
		}
	}
	switch runtime.GOOS {
	case "windows":
		dir := os.Getenv("WINDIR")
		if dir == "" {
			dir = os.Getenv("SystemRoot")
		}
		if dir == "" {
			dir = `C:\Windows`
		}
		f := filepath.Join(dir, "Fonts")
		add(
			filepath.Join(f, "msyh.ttc"),
			filepath.Join(f, "msyh.ttf"),
			filepath.Join(f, "msyhbd.ttc"),
			filepath.Join(f, "simhei.ttf"),
			filepath.Join(f, "simsun.ttc"),
			filepath.Join(f, "Deng.ttf"),
			filepath.Join(f, "arial.ttf"),
		)
	case "darwin":
		add(
			"/System/Library/Fonts/PingFang.ttc",
			"/System/Library/Fonts/STHeiti Light.ttc",
			"/System/Library/Fonts/STHeiti Medium.ttc",
			"/System/Library/Fonts/Hiragino Sans GB.ttc",
			"/Library/Fonts/Arial Unicode.ttf",
			"/System/Library/Fonts/Supplemental/Arial Unicode.ttf",
			"/System/Library/Fonts/Helvetica.ttc",
		)
	default:
		add(
			"/usr/share/fonts/opentype/noto/NotoSansCJK-Regular.ttc",
			"/usr/share/fonts/noto-cjk/NotoSansCJK-Regular.ttc",
			"/usr/share/fonts/truetype/noto/NotoSansCJK-Regular.ttc",
			"/usr/share/fonts/google-noto-cjk/NotoSansCJK-Regular.ttc",
			"/usr/share/fonts/truetype/wqy/wqy-microhei.ttc",
			"/usr/share/fonts/truetype/wqy/wqy-zenhei.ttc",
			"/usr/share/fonts/wenquanyi/wqy-microhei/wqy-microhei.ttc",
			"/usr/share/fonts/truetype/arphic/uming.ttc",
			"/usr/share/fonts/truetype/dejavu/DejaVuSans.ttf",
			"/usr/share/fonts/TTF/DejaVuSans.ttf",
		)
	}
	return out
}
