// Package detect 根据粘贴内容猜测它是什么，并给出可执行动作。
package detect

import (
	"encoding/base64"
	"encoding/json"
	"net/url"
	"strings"
	"unicode"

	"github.com/lishuangquan1987/tol/internal/tools/ghx"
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
// LabelKey 是 i18n 文案 key，由界面按当前语言渲染。
type Action struct {
	LabelKey string
	ToolID   string
}

// Result 是识别结果。LabelKey / HintKey 是 i18n 文案 key（不是最终文案）。
type Result struct {
	Kind     Kind
	LabelKey string
	HintKey  string
	Actions  []Action
}

// Detect 识别粘贴的文本。识别顺序：JSON → JWT → URL → 时间戳 → Base64 → 转义字符串 → 纯文本。
func Detect(s string) Result {
	t := strings.TrimSpace(s)
	if t == "" {
		return Result{Kind: KindText, LabelKey: "detect.empty.label", HintKey: "detect.empty.hint"}
	}

	if (strings.HasPrefix(t, "{") || strings.HasPrefix(t, "[")) && jsonx.Validate(t) == nil {
		return Result{
			Kind:     KindJSON,
			LabelKey: "detect.json.label",
			HintKey:  "detect.json.hint",
			Actions:  []Action{{LabelKey: "detect.json.action", ToolID: "json"}},
		}
	}

	if isJWT(t) {
		return Result{
			Kind:     KindJWT,
			LabelKey: "detect.jwt.label",
			HintKey:  "detect.jwt.hint",
			Actions:  []Action{{LabelKey: "detect.jwt.action", ToolID: "jwt"}},
		}
	}

	if isURL(t) {
		actions := []Action{{LabelKey: "detect.url.action", ToolID: "net"}}
		if isGitHubURL(t) {
			actions = append(actions, Action{LabelKey: "detect.github.action", ToolID: "github"})
		}
		return Result{
			Kind:     KindURL,
			LabelKey: "detect.url.label",
			HintKey:  "detect.url.hint",
			Actions:  actions,
		}
	}

	// SSH / owner-repo 简写的 GitHub 链接不是 http(s) URL，单独识别。
	if isGitHubSSHOrgShort(t) {
		return Result{
			Kind:     KindURL,
			LabelKey: "detect.github.label",
			HintKey:  "detect.url.hint",
			Actions:  []Action{{LabelKey: "detect.github.action", ToolID: "github"}},
		}
	}

	if isTimestamp(t) {
		return Result{
			Kind:     KindTimestamp,
			LabelKey: "detect.timestamp.label",
			HintKey:  "detect.timestamp.hint",
			Actions:  []Action{{LabelKey: "detect.timestamp.action", ToolID: "time"}},
		}
	}

	if looksBase64(t) {
		hintKey := "detect.base64.hint"
		if decoded, err := decodeB64(t); err == nil {
			d := strings.TrimSpace(decoded)
			if (strings.HasPrefix(d, "{") || strings.HasPrefix(d, "[")) && jsonx.Validate(d) == nil {
				hintKey = "detect.base64.hint_json"
			}
		}
		return Result{
			Kind:     KindBase64,
			LabelKey: "detect.base64.label",
			HintKey:  hintKey,
			Actions:  []Action{{LabelKey: "detect.base64.action", ToolID: "escape"}},
		}
	}

	if looksEscaped(t) {
		return Result{
			Kind:     KindEscaped,
			LabelKey: "detect.escaped.label",
			HintKey:  "detect.escaped.hint",
			Actions:  []Action{{LabelKey: "detect.escaped.action", ToolID: "escape"}},
		}
	}

	return Result{
		Kind:     KindText,
		LabelKey: "detect.text.label",
		HintKey:  "detect.text.hint",
		Actions: []Action{
			{LabelKey: "detect.text.action_text", ToolID: "text"},
			{LabelKey: "detect.text.action_regex", ToolID: "regex"},
			{LabelKey: "detect.text.action_diff", ToolID: "diff"},
			{LabelKey: "detect.text.action_hash", ToolID: "hash"},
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

// isGitHubURL 报告链接是否指向 GitHub 系站点（域名表复用 ghx，避免双份清单）。
func isGitHubURL(s string) bool {
	u, err := url.Parse(s)
	if err != nil {
		return false
	}
	return ghx.IsGitHubHost(strings.ToLower(u.Hostname()))
}

// isGitHubSSHOrgShort 识别 git@github.com:o/r、ssh://git@github.com/o/r 与
// owner/repo 简写三种非 URL 形态（gh 页同样支持它们）。
func isGitHubSSHOrgShort(s string) bool {
	if strings.HasPrefix(s, "git@github.com:") || strings.HasPrefix(s, "ssh://git@github.com/") {
		return true
	}
	// owner/repo 简写：恰好一段斜杠、两段均非空且无空白
	parts := strings.Split(s, "/")
	if len(parts) != 2 {
		return false
	}
	for _, p := range parts {
		if p == "" || strings.ContainsAny(p, " \t\n?#") {
			return false
		}
	}
	return true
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
