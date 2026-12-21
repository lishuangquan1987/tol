// Package escape 提供字符串转义、Base64、URL、HTML 实体的编码与解码。
package escape

import (
	"bytes"
	"encoding/base32"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"html"
	"net/url"
	"strconv"
	"strings"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/lishuangquan1987/tol/internal/i18n"
)

// UnescapeLayers 逐层解除转义，返回每一层的结果；最后一层即最终结果。
// 例如 "\"{\\\"a\\\":1}\"" 会依次得到 {\"a\":1} 与 {"a":1}。
func UnescapeLayers(src string) []string {
	var layers []string
	cur := src
	for i := 0; i < 8; i++ {
		next, ok := unescapeOnce(cur)
		if !ok || next == cur {
			break
		}
		layers = append(layers, next)
		cur = next
	}
	return layers
}

func unescapeOnce(s string) (string, bool) {
	t := strings.TrimSpace(s)
	if len(t) >= 2 && t[0] == '"' && t[len(t)-1] == '"' {
		var out string
		if err := json.Unmarshal([]byte(t), &out); err == nil {
			return out, true
		}
	}
	if strings.Contains(t, "\\") {
		if out, ok := unescapeLoose(t); ok {
			return out, true
		}
	}
	return s, false
}

// unescapeLoose 处理非引号包裹但含转义的文本：\n \r \t \" \\ \uXXXX。
func unescapeLoose(s string) (string, bool) {
	var b strings.Builder
	changed := false
	for i := 0; i < len(s); {
		c := s[i]
		if c != '\\' || i+1 >= len(s) {
			b.WriteByte(c)
			i++
			continue
		}
		n := s[i+1]
		switch n {
		case 'n':
			b.WriteByte('\n')
			i += 2
			changed = true
		case 'r':
			b.WriteByte('\r')
			i += 2
			changed = true
		case 't':
			b.WriteByte('\t')
			i += 2
			changed = true
		case '"':
			b.WriteByte('"')
			i += 2
			changed = true
		case '\\':
			b.WriteByte('\\')
			i += 2
			changed = true
		case '/':
			b.WriteByte('/')
			i += 2
			changed = true
		case 'u':
			if i+6 <= len(s) {
				if v, err := strconv.ParseUint(s[i+2:i+6], 16, 32); err == nil {
					r := rune(v)
					// UTF-16 代理对
					if utf16.IsSurrogate(r) && i+12 <= len(s) && s[i+6] == '\\' && s[i+7] == 'u' {
						if v2, err2 := strconv.ParseUint(s[i+8:i+12], 16, 32); err2 == nil {
							if dec := utf16.DecodeRune(r, rune(v2)); dec != utf8.RuneError {
								b.WriteRune(dec)
								i += 12
								changed = true
								continue
							}
						}
					}
					b.WriteRune(r)
					i += 6
					changed = true
					continue
				}
			}
			b.WriteByte(c)
			i++
		default:
			b.WriteByte(c)
			i++
		}
	}
	if !changed {
		return s, false
	}
	return b.String(), true
}

// EscapeJSON 把字符串转成 JSON 字符串字面量（含两端引号）。
func EscapeJSON(s string) string {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(s)
	return strings.TrimRight(buf.String(), "\n")
}

// URLEncode 用 query 组件编码（空格转成 +）。
func URLEncode(s string) string { return url.QueryEscape(s) }

// URLDecode 解码 query 组件（+ 视为空格；%XX 解码）。
func URLDecode(s string) (string, error) {
	out, err := url.QueryUnescape(s)
	if err != nil {
		return "", i18n.E("err.escape.url", err)
	}
	return out, nil
}

// URLDecodePath 解码路径组件（+ 保留为加号）。
func URLDecodePath(s string) (string, error) {
	out, err := url.PathUnescape(s)
	if err != nil {
		return "", i18n.E("err.escape.url", err)
	}
	return out, nil
}

// URLEncodeComponent 按组件编码：空格编码为 %20（而非 +）。
func URLEncodeComponent(s string) string {
	return strings.ReplaceAll(url.QueryEscape(s), "+", "%20")
}

// URLDecodeComponent 解码组件编码：+ 保留为加号，仅解码 %XX。
func URLDecodeComponent(s string) (string, error) {
	out, err := url.PathUnescape(s)
	if err != nil {
		return "", i18n.E("err.escape.url", err)
	}
	return out, nil
}

// Base64URLEncode 使用 URL 安全字母表编码（无填充，- 与 _）。
func Base64URLEncode(s string) string {
	return base64.RawURLEncoding.EncodeToString([]byte(s))
}

// HexEncode 把字节编码为小写十六进制。
func HexEncode(s string) string { return hex.EncodeToString([]byte(s)) }

// HexDecode 解码十六进制文本（容忍空白与 0x 前缀）。
func HexDecode(s string) (string, error) {
	clean := strings.Map(func(r rune) rune {
		if r == ' ' || r == '\n' || r == '\r' || r == '\t' {
			return -1
		}
		return r
	}, strings.TrimSpace(s))
	clean = strings.TrimPrefix(strings.TrimPrefix(clean, "0x"), "0X")
	if clean == "" {
		return "", i18n.E("err.escape.hex_empty")
	}
	b, err := hex.DecodeString(clean)
	if err != nil {
		return "", i18n.E("err.escape.hex", err)
	}
	return string(b), nil
}

// Base32Encode 使用 RFC 4648 Base32 标准字母表编码（带 = 填充）。
func Base32Encode(s string) string {
	return base32.StdEncoding.EncodeToString([]byte(s))
}

// Base32Decode 解码 Base32 文本（容忍空白、大小写与缺少填充）。
func Base32Decode(s string) (string, error) {
	clean := strings.ToUpper(strings.Map(func(r rune) rune {
		if r == ' ' || r == '\n' || r == '\r' || r == '\t' {
			return -1
		}
		return r
	}, strings.TrimSpace(s)))
	clean = strings.TrimRight(clean, "=")
	if clean == "" {
		return "", i18n.E("err.escape.b32_empty")
	}
	b, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(clean)
	if err != nil {
		return "", i18n.E("err.escape.b32", err)
	}
	return string(b), nil
}

// Base64Encode 编码为 Base64：urlSafe 用 URL 安全字母表，无填充。
func Base64Encode(s string, urlSafe bool) string {
	data := []byte(s)
	if urlSafe {
		return base64.RawURLEncoding.EncodeToString(data)
	}
	return base64.StdEncoding.EncodeToString(data)
}

// Base64Decode 解码 Base64，自动兼容标准 / URL 安全、带填充 / 无填充与空白换行。
func Base64Decode(s string) (string, error) {
	s = strings.TrimSpace(s)
	if i := strings.Index(s, ","); strings.HasPrefix(strings.ToLower(s), "data:") && i >= 0 {
		s = s[i+1:]
	}
	clean := strings.Map(func(r rune) rune {
		if r == ' ' || r == '\n' || r == '\r' || r == '\t' {
			return -1
		}
		return r
	}, s)
	if clean == "" {
		return "", i18n.E("err.escape.b64_empty")
	}
	for _, enc := range []*base64.Encoding{
		base64.StdEncoding, base64.RawStdEncoding, base64.URLEncoding, base64.RawURLEncoding,
	} {
		if out, err := enc.DecodeString(clean); err == nil {
			return string(out), nil
		}
	}
	return "", i18n.E("err.escape.b64_invalid")
}

// LooksBase64 粗略判断文本是否像 Base64（长度为 4 的倍数或去掉填充后合法，且能解出可打印内容）。
func LooksBase64(s string) bool {
	t := strings.TrimSpace(s)
	if len(t) < 8 || len(t) > 1<<20 {
		return false
	}
	for _, r := range t {
		switch {
		case r >= 'A' && r <= 'Z', r >= 'a' && r <= 'z', r >= '0' && r <= '9':
		case r == '+', r == '/', r == '=', r == '-', r == '_':
		case r == '\n', r == '\r':
		default:
			return false
		}
	}
	if !strings.ContainsAny(t, "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789") {
		return false
	}
	out, err := Base64Decode(t)
	if err != nil {
		return false
	}
	return printableRatio(out) > 0.9
}

func printableRatio(s string) float64 {
	if len(s) == 0 {
		return 0
	}
	ok := 0
	total := 0
	for _, r := range s {
		total++
		if r == '\n' || r == '\r' || r == '\t' || (r >= 0x20 && r != 0x7f) {
			ok++
		}
	}
	if total == 0 {
		return 0
	}
	return float64(ok) / float64(total)
}

// HTMLEscape / HTMLUnescape 转义与还原 HTML 实体。
func HTMLEscape(s string) string   { return html.EscapeString(s) }
func HTMLUnescape(s string) string { return html.UnescapeString(s) }
