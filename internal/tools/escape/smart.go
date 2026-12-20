package escape

import (
	"strings"
	"unicode/utf8"
)

// SmartMaxBytes 是智能识别愿意尝试的最大输入字节数；超过后直接不猜，
// 避免对超大文本反复做多次解码。显式按钮仍可处理更大的输入。
const SmartMaxBytes = 256 << 10

// 智能解码候选的操作标识，与 UI 的 runEscape 操作名保持一致。
const (
	DecodeUnescape = "unescape"
	DecodeURL      = "urldec"
	DecodeBase64   = "b64dec"
	DecodeHex      = "hexdec"
	DecodeBase32   = "b32dec"
	DecodeHTML     = "htmldec"
)

// DecodeCandidate 是智能识别给出的一个可能解码结果。Operation 是操作标识，
// Output 是完整解码数据（界面可截断预览，复制时仍复制完整值）。
type DecodeCandidate struct {
	Operation string
	Output    string
}

// SmartOptions 控制影响解码结果的开关。目前只有 URL 组件 / 表单空格口径。
type SmartOptions struct {
	URLComponent bool
}

// SmartDecodeCandidates 根据输入形态给出可能的解码操作，只做有把握的候选：
// 必须解码成功、结果可打印、且与输入不同。它从不改动输入，也不猜测函数链。
// 顺序大致为：转义 → URL → Hex → Base64 → Base32 → HTML 实体。
func SmartDecodeCandidates(src string, opt SmartOptions) []DecodeCandidate {
	t := strings.TrimSpace(src)
	if t == "" || len(t) > SmartMaxBytes {
		return nil
	}
	out := make([]DecodeCandidate, 0, 2)
	add := func(op, decoded string) {
		if decoded == "" || decoded == t || !smartPrintable(decoded) {
			return
		}
		for _, c := range out {
			if c.Operation == op {
				return
			}
		}
		out = append(out, DecodeCandidate{Operation: op, Output: decoded})
	}

	if !looksWindowsPath(t) {
		if layers := UnescapeLayers(t); len(layers) > 0 {
			add(DecodeUnescape, layers[len(layers)-1])
		}
	}
	if hasPercentEscape(t) {
		var decoded string
		var err error
		if opt.URLComponent {
			decoded, err = URLDecodeComponent(t)
		} else {
			decoded, err = URLDecode(t)
		}
		if err == nil {
			add(DecodeURL, decoded)
		}
	}
	if decoded, ok := smartHexDecode(t); ok {
		add(DecodeHex, decoded)
	}
	if decoded, ok := smartBase64Decode(t); ok {
		add(DecodeBase64, decoded)
	}
	if decoded, ok := smartBase32Decode(t); ok {
		add(DecodeBase32, decoded)
	}
	if strings.Contains(t, "&") {
		add(DecodeHTML, HTMLUnescape(t))
	}
	return out
}

// smartPrintable 要求结果是合法 UTF-8 且绝大多数码点为可打印字符。仅用
// printableRatio 会把无法解码的任意字节计成 RuneError 而误当可打印。
func smartPrintable(s string) bool {
	return s != "" && utf8.ValidString(s) && printableRatio(s) > 0.9
}

func looksWindowsPath(s string) bool {
	if len(s) >= 3 {
		c := s[0]
		if (c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z') && s[1] == ':' && (s[2] == '\\' || s[2] == '/') {
			return true
		}
	}
	return strings.HasPrefix(s, `\\`)
}

func hasPercentEscape(s string) bool {
	for i := 0; i+2 < len(s); i++ {
		if s[i] == '%' && isHexDigit(s[i+1]) && isHexDigit(s[i+2]) {
			return true
		}
	}
	return false
}

func isHexDigit(b byte) bool {
	return b >= '0' && b <= '9' || b >= 'a' && b <= 'f' || b >= 'A' && b <= 'F'
}

// smartHexDecode 只接受偶数长度（去空白、可带 0x）的十六进制，并成功解码到
// 可打印 UTF-8。普通英文单词即使只含 a-f 也通常解不出可打印文本。
func smartHexDecode(s string) (string, bool) {
	clean := strings.Map(func(r rune) rune {
		switch r {
		case ' ', '\n', '\r', '\t':
			return -1
		}
		return r
	}, s)
	clean = strings.TrimPrefix(strings.TrimPrefix(clean, "0x"), "0X")
	if len(clean) < 4 || len(clean)%2 != 0 {
		return "", false
	}
	for i := 0; i < len(clean); i++ {
		if !isHexDigit(clean[i]) {
			return "", false
		}
	}
	out, err := HexDecode(s)
	if err != nil || out == s || !smartPrintable(out) {
		return "", false
	}
	return out, true
}

// smartBase64Decode 自动兼容标准 / URL-safe / 缺少填充与 data URI 的 base64
// 负载。至少 4 个有效字符；解出结果必须是可打印 UTF-8 才算数。
func smartBase64Decode(s string) (string, bool) {
	payload := s
	lower := strings.ToLower(s)
	if strings.HasPrefix(lower, "data:") {
		comma := strings.Index(s, ",")
		if comma < 0 || !strings.Contains(strings.ToLower(s[:comma]), "base64") {
			return "", false
		}
		payload = s[comma+1:]
	}
	clean := strings.Map(func(r rune) rune {
		switch r {
		case ' ', '\n', '\r', '\t':
			return -1
		}
		return r
	}, strings.TrimSpace(payload))
	if len(clean) < 4 {
		return "", false
	}
	hasCore := false
	for _, r := range clean {
		switch {
		case r >= 'A' && r <= 'Z', r >= 'a' && r <= 'z', r >= '0' && r <= '9', r == '+', r == '/', r == '-', r == '_', r == '=':
			if r != '=' {
				hasCore = true
			}
		default:
			return "", false
		}
	}
	if !hasCore {
		return "", false
	}
	out, err := Base64Decode(s)
	if err != nil || out == s || !smartPrintable(out) {
		return "", false
	}
	return out, true
}

// smartBase32Decode 只认大写（或被空白 / 填充隔开的）Base32 字母表文本；小写
// 普通单词不会被强行当成 Base32。至少 5 个有效字符。
func smartBase32Decode(s string) (string, bool) {
	clean := strings.Map(func(r rune) rune {
		switch r {
		case ' ', '\n', '\r', '\t':
			return -1
		}
		return r
	}, strings.TrimSpace(s))
	unpadded := strings.TrimRight(strings.ToUpper(clean), "=")
	if len(unpadded) < 5 {
		return "", false
	}
	if clean != strings.ToUpper(clean) {
		return "", false
	}
	for _, r := range unpadded {
		if !(r >= 'A' && r <= 'Z' || r >= '2' && r <= '7') {
			return "", false
		}
	}
	out, err := Base32Decode(s)
	if err != nil || out == s || !smartPrintable(out) {
		return "", false
	}
	return out, true
}
