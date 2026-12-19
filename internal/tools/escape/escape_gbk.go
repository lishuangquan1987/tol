package escape

import (
	"encoding/base64"
	"encoding/hex"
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

// DecodeGBKInput 从界面输入还原 GBK 字节并解码为 UTF-8：依次尝试十六进制
// （如 c4e3bac3 或 c4 e3 ba c3）、明确的 Base64，最后把输入本身当作 GBK 字节串。
// 纯 ASCII 文本本身就是合法 GBK 字节，优先原样返回，避免 "test" 这类普通词被
// 误当成 Base64 解码成乱码。
func DecodeGBKInput(src string) (string, error) {
	trimmed := strings.TrimSpace(src)
	if trimmed == "" {
		return "", i18n.E("err.escape.empty")
	}
	if raw, ok := parseHexBytes(trimmed); ok && hexLooksExplicit(trimmed) {
		if !gbk.ValidGBK(raw) {
			return "", i18n.E("err.escape.utf8_invalid")
		}
		return string(gbk.Decode(raw)), nil
	}
	if raw, ok := parseHexBytes(trimmed); ok && hexAutoAcceptable(trimmed, raw) {
		if !gbk.ValidGBK(raw) {
			return "", i18n.E("err.escape.utf8_invalid")
		}
		return string(gbk.Decode(raw)), nil
	}
	clean := strings.Map(func(r rune) rune {
		if r == ' ' || r == '\n' || r == '\r' || r == '\t' {
			return -1
		}
		return r
	}, trimmed)
	if isExplicitBase64(clean) {
		for _, enc := range []*base64.Encoding{base64.StdEncoding, base64.RawStdEncoding, base64.URLEncoding, base64.RawURLEncoding} {
			if raw, err := enc.DecodeString(clean); err == nil && len(raw) > 0 && gbk.ValidGBK(raw) {
				return string(gbk.Decode(raw)), nil
			}
		}
	}
	if isASCII(trimmed) {
		return trimmed, nil
	}
	return GBKToUTF8(src)
}

// hexLooksExplicit 判断十六进制输入是否带明确标记（0x 前缀或分组空白）。
func hexLooksExplicit(trimmed string) bool {
	if strings.HasPrefix(trimmed, "0x") || strings.HasPrefix(trimmed, "0X") {
		return true
	}
	return strings.ContainsAny(trimmed, " \t\r\n")
}

// hexAutoAcceptable 处理无前缀无分隔的连续十六进制：要求至少 4 字节且解码后
// 不含替换字符，避免 "abcd" 这类普通英文词被当成 2 字节 GBK 乱码。
func hexAutoAcceptable(_ string, raw []byte) bool {
	if len(raw) < 4 {
		return false
	}
	return !strings.ContainsRune(string(gbk.Decode(raw)), utf8.RuneError)
}

func isASCII(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] >= utf8.RuneSelf {
			return false
		}
	}
	return true
}

// isExplicitBase64 判断纯 ASCII 字符串是否明显是 Base64（含填充 / URL 安全字符，
// 或同时包含大小写 / 数字等多种字符类别），避免把普通英文单词误判成 Base64。
func isExplicitBase64(s string) bool {
	if !isBase64Chars(s) {
		return false
	}
	if strings.ContainsAny(s, "+/=-_") {
		return true
	}
	classes := 0
	var upper, lower, digit bool
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c >= 'A' && c <= 'Z':
			upper = true
		case c >= 'a' && c <= 'z':
			lower = true
		case c >= '0' && c <= '9':
			digit = true
		}
	}
	for _, b := range []bool{upper, lower, digit} {
		if b {
			classes++
		}
	}
	return classes >= 2
}

func parseHexBytes(s string) ([]byte, bool) {
	if strings.HasPrefix(s, "0x") || strings.HasPrefix(s, "0X") {
		s = s[2:]
	}
	noSpace := strings.Map(func(r rune) rune {
		if r == ' ' || r == '\n' || r == '\r' || r == '\t' {
			return -1
		}
		return r
	}, s)
	clean := strings.Map(func(r rune) rune {
		if (r >= '0' && r <= '9') || (r >= 'a' && r <= 'f') || (r >= 'A' && r <= 'F') {
			return r
		}
		return -1
	}, noSpace)
	if len(clean) < 2 || len(clean)%2 != 0 || len(clean) != len(noSpace) {
		return nil, false
	}
	b, err := hex.DecodeString(clean)
	if err != nil {
		return nil, false
	}
	return b, true
}

func isBase64Chars(s string) bool {
	if len(s) < 4 {
		return false
	}
	for _, r := range s {
		switch {
		case r >= 'A' && r <= 'Z', r >= 'a' && r <= 'z', r >= '0' && r <= '9':
		case r == '+', r == '/', r == '=', r == '-', r == '_':
		default:
			return false
		}
	}
	return true
}
