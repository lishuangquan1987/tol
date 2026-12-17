// Package detect 根据粘贴内容猜测它是什么，并给出可执行动作。
package detect

import (
	"encoding/base64"
	"encoding/json"
	"net/url"
	"strings"
	"unicode"

	"github.com/lishuangquan1987/tol/internal/tools/jsonx"
)

// Kind 是识别出的内容类型。
type Kind string

const (
	KindJSON      Kind = "json"
	KindJWT       Kind = "jwt"
	KindURL       Kind = "url"
	KindTimestamp Kind = "timestamp"
	KindBase64    Kind = "base64"
	KindEscaped   Kind = "escaped"
	KindText      Kind = "text"
)

// Action 是首页给出的跳转动作：把当前内容带到对应工具页。
type Action struct {
	Label  string
	ToolID string
}

// Result 是识别结果。
type Result struct {
	Kind    Kind
	Label   string
	Hint    string
	Actions []Action
}

// Detect 识别粘贴的文本。识别顺序：JSON → JWT → URL → 时间戳 → Base64 → 转义字符串 → 纯文本。
func Detect(s string) Result {
	t := strings.TrimSpace(s)
	if t == "" {
		return Result{Kind: KindText, Label: "等待输入", Hint: "粘贴任意文本，自动识别它是什么"}
	}

	if (strings.HasPrefix(t, "{") || strings.HasPrefix(t, "[")) && jsonx.Validate(t) == nil {
		return Result{
			Kind:    KindJSON,
			Label:   "JSON",
			Hint:    "看起来是合法的 JSON，可以直接格式化、压缩或用 jq 查询",
			Actions: []Action{{Label: "在 JSON 工作台打开", ToolID: "json"}},
		}
	}

	if isJWT(t) {
		return Result{
			Kind:    KindJWT,
			Label:   "JWT",
			Hint:    "看起来是 JWT 令牌（header.payload.signature）；载荷可以用 Base64 解码查看",
			Actions: []Action{{Label: "Base64 解码（去掉头部）", ToolID: "escape"}},
		}
	}

	if isURL(t) {
		return Result{
			Kind:    KindURL,
			Label:   "URL",
			Hint:    "看起来是一个链接，可以拆解 query 参数或做 URL 编解码",
			Actions: []Action{{Label: "去转义 / URL 解码", ToolID: "escape"}},
		}
	}

	if isTimestamp(t) {
		return Result{
			Kind:    KindTimestamp,
			Label:   "时间戳",
			Hint:    "看起来是 Unix 时间戳，可以直接转换",
			Actions: []Action{{Label: "在时间工具中转换", ToolID: "time"}},
		}
	}

	if looksBase64(t) {
		hint := "看起来是 Base64，可以解码"
		if decoded, err := decodeB64(t); err == nil {
			d := strings.TrimSpace(decoded)
			if (strings.HasPrefix(d, "{") || strings.HasPrefix(d, "[")) && jsonx.Validate(d) == nil {
				hint = "Base64 解码后是一段 JSON，可以解码后直接格式化"
			}
		}
		return Result{
			Kind:    KindBase64,
			Label:   "Base64",
			Hint:    hint,
			Actions: []Action{{Label: "Base64 解码", ToolID: "escape"}},
		}
	}

	if looksEscaped(t) {
		return Result{
			Kind:    KindEscaped,
			Label:   "转义字符串",
			Hint:    "看起来包含转义字符（\\n、\\\" 等），可以一键解除",
			Actions: []Action{{Label: "一键去转义", ToolID: "escape"}},
		}
	}

	return Result{
		Kind:  KindText,
		Label: "纯文本",
		Hint:  "普通文本，可以用正则、diff 或哈希工具处理",
		Actions: []Action{
			{Label: "正则测试", ToolID: "regex"},
			{Label: "文本对比", ToolID: "diff"},
			{Label: "算哈希", ToolID: "hash"},
		},
	}
}

func isJWT(s string) bool {
	if strings.Count(s, ".") != 2 || len(s) < 20 {
		return false
	}
	parts := strings.Split(s, ".")
	h, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return false
	}
	var obj map[string]any
	if err := json.Unmarshal(h, &obj); err != nil {
		return false
	}
	_, ok := obj["alg"]
	return ok
}

func isURL(s string) bool {
	if len(s) < 8 || strings.ContainsAny(s, " \n\t") {
		return false
	}
	if !strings.HasPrefix(s, "http://") && !strings.HasPrefix(s, "https://") {
		return false
	}
	u, err := url.Parse(s)
	return err == nil && u.Host != ""
}

func isTimestamp(s string) bool {
	if len(s) != 10 && len(s) != 13 && len(s) != 16 && len(s) != 19 {
		return false
	}
	for _, r := range s {
		if !unicode.IsDigit(r) {
			return false
		}
	}
	return true
}

func decodeB64(s string) (string, error) {
	clean := strings.Map(func(r rune) rune {
		if r == '\n' || r == '\r' || r == ' ' || r == '\t' {
			return -1
		}
		return r
	}, s)
	for _, enc := range []*base64.Encoding{
		base64.StdEncoding, base64.RawStdEncoding, base64.URLEncoding, base64.RawURLEncoding,
	} {
		if out, err := enc.DecodeString(clean); err == nil {
			return string(out), nil
		}
	}
	return "", errNotB64
}

var errNotB64 = errBase64("not base64")

type errBase64 string

func (e errBase64) Error() string { return string(e) }

func looksBase64(s string) bool {
	if len(s) < 12 || len(s) > 1<<20 {
		return false
	}
	if strings.ContainsAny(s, " \t\n") {
		// 允许换行分行的 Base64（如证书），但纯文本里的空格多半不是
		s = strings.NewReplacer("\n", "", "\r", "").Replace(s)
		if strings.ContainsAny(s, " \t") {
			return false
		}
	}
	for _, r := range s {
		switch {
		case r >= 'A' && r <= 'Z', r >= 'a' && r <= 'z', r >= '0' && r <= '9':
		case r == '+', r == '/', r == '=', r == '-', r == '_':
		default:
			return false
		}
	}
	if !strings.ContainsAny(s, "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789") {
		return false
	}
	out, err := decodeB64(s)
	if err != nil || len(out) == 0 {
		return false
	}
	printable, total := 0, 0
	for _, r := range out {
		total++
		if r == '\n' || r == '\r' || r == '\t' || (r >= 0x20 && r != 0x7f) {
			printable++
		}
	}
	return total > 0 && float64(printable)/float64(total) > 0.9
}

func looksEscaped(s string) bool {
	if len(s) < 2 {
		return false
	}
	if s[0] == '"' && s[len(s)-1] == '"' {
		return true
	}
	return strings.Contains(s, `\n`) || strings.Contains(s, `\t`) || strings.Contains(s, `\"`) || strings.Contains(s, `\\u`)
}
