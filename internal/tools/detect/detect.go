// Package detect 根据粘贴内容猜测它是什么，并给出可执行动作。
package detect

import (
	"encoding/base64"
	"encoding/json"
	"net"
	"net/url"
	"strings"

	"github.com/lishuangquan1987/tol/internal/tools/ghx"
	"github.com/lishuangquan1987/tol/internal/tools/jsonx"
	"github.com/lishuangquan1987/tol/internal/tools/timex"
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
	KindCIDR      Kind = "cidr"
	KindCron      Kind = "cron"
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

// Detect 识别粘贴的文本。识别顺序：JSON → JWT → URL → 时间戳 → Base64 → 转义字符串
// → CIDR 网段 → Cron 表达式 → 纯文本。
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

	// SSH / owner/repo.git 等无歧义的 GitHub 引用不是 http(s) URL，单独识别。
	if isGitHubUnambiguousRef(t) {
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

	if isCIDR(t) {
		return Result{
			Kind:     KindCIDR,
			LabelKey: "detect.cidr.label",
			HintKey:  "detect.cidr.hint",
			Actions:  []Action{{LabelKey: "detect.cidr.action", ToolID: "cidr"}},
		}
	}

	if isCron(t) {
		return Result{
			Kind:     KindCron,
			LabelKey: "detect.cron.label",
			HintKey:  "detect.cron.hint",
			Actions:  []Action{{LabelKey: "detect.cron.action", ToolID: "cron"}},
		}
	}

	actions := []Action{
		{LabelKey: "detect.text.action_text", ToolID: "text"},
		{LabelKey: "detect.text.action_regex", ToolID: "regex"},
		{LabelKey: "detect.text.action_diff", ToolID: "diff"},
		{LabelKey: "detect.text.action_hash", ToolID: "hash"},
	}
	// 裸 owner/repo 有歧义（and/or、src/main.go 等）：只降级为可选的 GitHub
	// 候选动作，仍按纯文本识别，不把普通路径 / 日期 / 分数误标为 GitHub 链接。
	if isGitHubBareShorthand(t) {
		actions = append(actions, Action{LabelKey: "detect.github.action", ToolID: "github"})
	}
	return Result{
		Kind:     KindText,
		LabelKey: "detect.text.label",
		HintKey:  "detect.text.hint",
		Actions:  actions,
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

// isCIDR 报告是否是单个 IPv4 / IPv6 CIDR 网段（如 10.0.0.0/24、2001:db8::/32）。
func isCIDR(s string) bool {
	if strings.ContainsAny(s, " \n\t") {
		return false
	}
	_, _, err := net.ParseCIDR(s)
	return err == nil
}

// isCron 报告是否是单个 cron 表达式（5 / 6 段或 @宏），以工具层解析器为准。
func isCron(s string) bool {
	if strings.ContainsAny(s, "\n\t") {
		return false
	}
	fields := strings.Fields(s)
	if !((len(fields) == 5 || len(fields) == 6) || strings.HasPrefix(s, "@")) {
		return false
	}
	_, err := timex.ParseCron(s)
	return err == nil
}

// isGitHubURL 报告链接是否指向 GitHub 系站点（域名表复用 ghx，避免双份清单）。
func isGitHubURL(s string) bool {
	u, err := url.Parse(s)
	if err != nil {
		return false
	}
	return ghx.IsGitHubHost(strings.ToLower(u.Hostname()))
}

// isGitHubUnambiguousRef 识别无歧义的 SSH / owner/repo.git 引用；裸 owner/repo
// 留给纯文本结果中的候选动作（见 isGitHubBareShorthand），避免误标常见文本。
func isGitHubUnambiguousRef(s string) bool {
	if rest, ok := strings.CutPrefix(s, "git@github.com:"); ok {
		return validRepoShorthand(rest, true)
	}
	if rest, ok := strings.CutPrefix(s, "ssh://git@github.com/"); ok {
		return validRepoShorthand(rest, true)
	}
	if rest, ok := strings.CutSuffix(s, ".git"); ok {
		return validRepoShorthand(rest, false) && strings.Contains(rest, "/")
	}
	return false
}

// isGitHubBareShorthand 判断裸 owner/repo 是否值得作为 GitHub 候选。排除
// 文件路径形、常见源码扩展名、数字对（2026/12）与常见目录名，其余保留候选。
func isGitHubBareShorthand(s string) bool {
	if !validRepoShorthand(s, false) {
		return false
	}
	low := strings.ToLower(s)
	if strings.HasPrefix(low, "./") || strings.HasPrefix(low, "../") ||
		strings.HasPrefix(low, "/") || strings.HasPrefix(low, "~/") || strings.HasPrefix(low, `\`) {
		return false
	}
	parts := strings.Split(s, "/")
	owner, repo := parts[0], parts[1]
	allDigits := func(v string) bool {
		if v == "" {
			return false
		}
		for _, r := range v {
			if r < '0' || r > '9' {
				return false
			}
		}
		return true
	}
	if allDigits(owner) && allDigits(repo) {
		return false
	}
	if commonPathSegments[strings.ToLower(owner)] {
		return false
	}
	repoLow := strings.ToLower(repo)
	for _, ext := range commonFileExtensions {
		if strings.HasSuffix(repoLow, ext) {
			return false
		}
	}
	return true
}

// validRepoShorthand 校验 owner/repo 结构：恰好两段、允许字符为 GitHub 常见
// 名称字符，且不含空白 / query / fragment；allowGitSuffix 时允许末尾 .git。
func validRepoShorthand(s string, allowGitSuffix bool) bool {
	if allowGitSuffix {
		s = strings.TrimSuffix(s, ".git")
	}
	parts := strings.Split(s, "/")
	if len(parts) != 2 {
		return false
	}
	for _, p := range parts {
		if p == "" || p == "." || p == ".." || strings.ContainsAny(p, " \t\r\n?#\\") {
			return false
		}
		for _, r := range p {
			ok := (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') ||
				(r >= '0' && r <= '9') || r == '-' || r == '_' || r == '.'
			if !ok {
				return false
			}
		}
	}
	return true
}

// commonPathSegments 是裸 owner/repo 误报高发的常见目录名（不区分大小写）。
var commonPathSegments = map[string]bool{
	"src": true, "cmd": true, "internal": true, "pkg": true, "docs": true, "doc": true,
	"test": true, "tests": true, "scripts": true, "script": true, "assets": true,
	"dist": true, "build": true, "out": true, "bin": true, "lib": true, "app": true,
	"api": true, "config": true, "vendor": true, "node_modules": true, "tmp": true,
	"temp": true, "home": true, "users": true, "var": true, "etc": true, "opt": true,
	"usr": true, "mnt": true, "media": true, "root": true,
}

// commonFileExtensions 是裸 owner/repo 中常见“路径文件”后缀；带这些后缀仍然
// 可以在 GitHub 页手动输入，但首页识别不把它当仓库候选。
var commonFileExtensions = []string{
	".go", ".js", ".jsx", ".ts", ".tsx", ".py", ".rb", ".php", ".java", ".kt", ".cs",
	".c", ".h", ".cpp", ".hpp", ".cc", ".rs", ".swift", ".m", ".mm", ".sh", ".bash",
	".zsh", ".ps1", ".bat", ".cmd", ".sql", ".md", ".markdown", ".txt", ".json", ".yaml",
	".yml", ".toml", ".ini", ".cfg", ".conf", ".xml", ".html", ".htm", ".css", ".scss",
	".less", ".vue", ".svelte", ".lock", ".log", ".csv", ".tsv", ".png", ".jpg", ".jpeg",
	".gif", ".webp", ".svg", ".ico", ".pdf", ".zip", ".gz", ".tar", ".exe", ".dll",
	".so", ".dylib", ".pyc", ".class", ".jar", ".map", ".env",
}

func isTimestamp(s string) bool {
	if len(s) != 10 && len(s) != 13 && len(s) != 16 && len(s) != 19 {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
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
