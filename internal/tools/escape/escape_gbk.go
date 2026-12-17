package escape

import (
	"strings"
	"unicode/utf8"

	"github.com/lishuangquan1987/tol/internal/gbk"
	"github.com/lishuangquan1987/tol/internal/i18n"
)

// GBKToUTF8 把按 GBK 编码的字节串解码为 UTF-8 文本（src 的每个字节视为 GBK 字节）。
func GBKToUTF8(src string) (string, error) {
	if src == "" {
		return "", i18n.E("err.escape.empty")
	}
	if !gbk.ValidGBK([]byte(src)) {
		return "", i18n.E("err.escape.utf8_invalid")
	}
	return string(gbk.Decode([]byte(src))), nil
}

// UTF8ToGBK 把 UTF-8 文本编码为 GBK 字节串（返回值按字节保存在 Go 字符串中，
// 可能不是合法 UTF-8；用于下载或继续交给 GBK 解码）。
func UTF8ToGBK(src string) (string, error) {
	if src == "" {
		return "", i18n.E("err.escape.empty")
	}
	if !utf8.ValidString(src) {
		return "", i18n.E("err.escape.utf8_invalid")
	}
	out, err := gbk.Encode(src)
	if err != nil {
		return "", i18n.E("err.escape.gbk", err)
	}
	return string(out), nil
}

// FixMojibake 尝试还原常见乱码：
//   - UTF-8 字节被当成 GBK 解码（如「浣犲ソ」）
//   - UTF-8 字节被当成 Latin-1 / Windows-1252 解码（如「ä½ å¥½」）
//   - 原始 GBK 字节直接显示出来的情况
//
// 返回修复结果与是否发生变化；无法判断时原样返回。
func FixMojibake(src string) (string, bool) {
	if src == "" {
		return src, false
	}
	if !utf8.ValidString(src) {
		if out := gbk.DecodeString(src); utf8.ValidString(out) {
			return out, true
		}
		return src, false
	}
	// 1) UTF-8 字节被当作 GBK 解码：把当前 rune 按 GBK 编码回去，看字节是否是合法 UTF-8。
	if enc, err := gbk.Encode(src); err == nil && utf8.Valid(enc) && !strings.EqualFold(string(enc), src) && looksChinese(string(enc)) {
		return string(enc), true
	}
	// 2) UTF-8 字节被当作 Latin-1：每个 rune <= 0xFF 时还原成字节。
	if allLatin1(src) {
		b := make([]byte, 0, len(src))
		for _, r := range src {
			b = append(b, byte(r))
		}
		if utf8.Valid(b) && looksChinese(string(b)) {
			return string(b), true
		}
	}
	return src, false
}

func allLatin1(s string) bool {
	nonASCII := 0
	for _, r := range s {
		if r > 0xFF {
			return false
		}
		if r > 0x7F {
			nonASCII++
		}
	}
	return nonASCII > 0
}

// looksChinese 判断文本里是否含有常见中文/日文/韩文或全角标点，用来避免把普通
// 拉丁文本误判成乱码。
func looksChinese(s string) bool {
	for _, r := range s {
		if r >= 0x2E80 { // CJK 部首、假名、CJK 统一表意文字、全角符号等
			return true
		}
	}
	return false
}
