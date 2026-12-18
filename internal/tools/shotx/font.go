package shotx

import (
	"os"
	"path/filepath"
	"runtime"
	"sync"

	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
)

var (
	fontOnce sync.Once
	fontMain *opentype.Font
)

// systemFont 懒加载系统中文字体（找不到时返回 nil，回退内置 5×7 点阵字体）。
func systemFont() *opentype.Font {
	fontOnce.Do(func() {
		for _, p := range fontCandidates() {
			data, err := os.ReadFile(p)
			if err != nil || len(data) == 0 {
				continue
			}
			if f, err := opentype.Parse(data); err == nil && f != nil {
				fontMain = f
				return
			}
			coll, err := opentype.ParseCollection(data)
			if err != nil || coll == nil || coll.NumFonts() == 0 {
				continue
			}
			if f, err := coll.Font(0); err == nil && f != nil {
				fontMain = f
				return
			}
		}
	})
	return fontMain
}

func newFace(f *opentype.Font, size float64) (font.Face, error) {
	return opentype.NewFace(f, &opentype.FaceOptions{
		Size:    size,
		DPI:     72,
		Hinting: font.HintingFull,
	})
}

// fontCandidates 按优先级列出各平台常见的中文字体（同时兼容无中文字体的系统）。
func fontCandidates() []string {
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
			filepath.Join(f, "msyh.ttf"),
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
