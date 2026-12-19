// Package ghx 解析 GitHub 各类链接并生成国内加速镜像 URL、git 配置片段与
// hosts 源清单。纯函数、无网络：HTTP 请求由 UI / CLI 层完成。
package ghx

import (
	"net/url"
	"strings"

	"github.com/lishuangquan1987/tol/internal/i18n"
)

// Kind 是识别出的 GitHub 链接类型。
type Kind string

const (
	KindRepo    Kind = "repo"    // 仓库主页 / 树页（blob / tree / commits）
	KindRaw     Kind = "raw"     // raw.githubusercontent.com 文件
	KindGist    Kind = "gist"    // gist（页面或 raw）
	KindArchive Kind = "archive" // codeload 打包下载
	KindRelease Kind = "release" // /releases/download/ 附件
	KindClone   Kind = "clone"   // .git clone 地址（https 或 ssh）
)

// githubHosts 是需要加速的 GitHub 站点域名。
var githubHosts = map[string]bool{
	"github.com":                    true,
	"raw.githubusercontent.com":     true,
	"gist.github.com":               true,
	"gist.githubusercontent.com":    true,
	"codeload.github.com":           true,
	"objects.githubusercontent.com": true,
	"avatars.githubusercontent.com": true,
}

// Mirrors 返回内置加速镜像清单（前缀代理型，见 hunshcn/gh-proxy 系）。
// 镜像站可能随时间失效，UI 层提供测速与自定义前缀兜底。
func Mirrors() []string {
	return []string{
		"https://ghfast.top/",
		"https://gh-proxy.com/",
		"https://ghproxy.net/",
		"https://hub.gitmirror.com/",
	}
}

// HostsSources 返回社区维护的 GitHub hosts 文件原始内容地址。
// 这些地址经镜像代理包装，避免"拉取源本身打不开"的矛盾。
func HostsSources() []HostsSource {
	proxy := Mirrors()[0]
	wrap := func(raw string) string {
		return proxy + raw
	}
	return []HostsSource{
		{
			Name:   "GitHub520",
			Repo:   "https://github.com/521xueweihan/GitHub520",
			Raw:    "https://raw.githubusercontent.com/521xueweihan/GitHub520/main/hosts",
			Via:    wrap("https://raw.githubusercontent.com/521xueweihan/GitHub520/main/hosts"),
			Update: "每天自动更新",
		},
		{
			Name:   "ineo6/hosts",
			Repo:   "https://github.com/ineo6/hosts",
			Raw:    "https://gitlab.com/ineo6/hosts/-/raw/master/hosts",
			Via:    "https://gitlab.com/ineo6/hosts/-/raw/master/hosts",
			Update: "每天自动更新",
		},
	}
}

// HostsSource 是一个社区 hosts 源：原始地址与镜像包装地址。
type HostsSource struct {
	Name   string
	Repo   string
	Raw    string // 原始内容地址
	Via    string // 建议实际请求的地址（可能已包装镜像前缀）
	Update string // 更新频率说明 key 不翻译，此处为字面量说明
}

// Link 是识别结果。
type Link struct {
	Kind     Kind
	Original string // 规范化后的原始 https 地址（ssh 已转 https）
	Owner    string
	Repo     string
	Path     string // 除 owner/repo 外的路径（可空）
	IsSSH    bool
}

// Parse 识别 GitHub 链接：支持 https / ssh / .git 形态。
func Parse(raw string) (Link, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return Link{}, i18n.E("err.ghx.empty")
	}
	if len(s) > 2048 {
		return Link{}, i18n.E("err.ghx.too_long")
	}
	isSSH := false
	if strings.HasPrefix(s, "git@github.com:") {
		isSSH = true
		s = "https://github.com/" + strings.TrimPrefix(s, "git@github.com:")
	} else if strings.HasPrefix(s, "ssh://git@github.com/") {
		isSSH = true
		s = "https://github.com/" + strings.TrimPrefix(s, "ssh://git@github.com/")
	}
	s = strings.TrimSuffix(s, ".git")
	if !strings.Contains(s, "://") {
		// 容错：owner/repo 简写
		if isShortRepo(s) {
			s = "https://github.com/" + s
		} else {
			return Link{}, i18n.E("err.ghx.not_github")
		}
	}
	u, err := url.Parse(s)
	if err != nil {
		return Link{}, i18n.E("err.ghx.parse", err)
	}
	host := strings.ToLower(u.Hostname())
	if !githubHosts[host] {
		return Link{}, i18n.E("err.ghx.not_github")
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return Link{}, i18n.E("err.ghx.not_github")
	}
	path := strings.Trim(u.Path, "/")
	segs := strings.Split(path, "/")
	l := Link{Original: s, IsSSH: isSSH}
	switch host {
	case "raw.githubusercontent.com":
		if len(segs) < 3 {
			return Link{}, i18n.E("err.ghx.not_github")
		}
		l.Kind = KindRaw
		l.Owner, l.Repo, l.Path = segs[0], segs[1], strings.Join(segs[2:], "/")
	case "gist.github.com", "gist.githubusercontent.com":
		l.Kind = KindGist
		l.Owner = segs[0]
		if len(segs) > 1 {
			l.Repo = segs[1]
			l.Path = strings.Join(segs[2:], "/")
		}
	case "codeload.github.com":
		if len(segs) < 3 {
			return Link{}, i18n.E("err.ghx.not_github")
		}
		l.Kind = KindArchive
		l.Owner, l.Repo, l.Path = segs[0], segs[1], strings.Join(segs[2:], "/")
	default: // github.com
		if len(segs) < 2 {
			return Link{}, i18n.E("err.ghx.need_repo")
		}
		l.Owner, l.Repo = segs[0], segs[1]
		rest := strings.Join(segs[2:], "/")
		if strings.Contains(rest, "releases/download/") {
			l.Kind = KindRelease
			l.Path = rest
		} else if rest == "" {
			l.Kind = KindRepo
		} else {
			l.Kind = KindRepo
			l.Path = rest
		}
	}
	return l, nil
}

func isShortRepo(s string) bool {
	parts := strings.Split(s, "/")
	if len(parts) != 2 {
		return false
	}
	for _, p := range parts {
		if p == "" || strings.ContainsAny(p, " \t?#") {
			return false
		}
	}
	return true
}

// MirrorLink 是一个镜像加速结果。
type MirrorLink struct {
	Name string // 镜像名（域名）
	URL  string // 完整加速 URL
}

// Accelerate 为链接生成各镜像的加速 URL；customPrefix 非空时追加为最后一项。
// gh-proxy 系镜像统一规则：镜像前缀 + 原始完整 URL。
func Accelerate(raw, customPrefix string) ([]MirrorLink, error) {
	l, err := Parse(raw)
	if err != nil {
		return nil, err
	}
	var out []MirrorLink
	for _, m := range Mirrors() {
		out = append(out, MirrorLink{Name: strings.Trim(strings.TrimPrefix(m, "https://"), "/"), URL: m + l.Original})
	}
	if cp := strings.TrimSpace(customPrefix); cp != "" {
		if !strings.HasSuffix(cp, "/") {
			cp += "/"
		}
		out = append(out, MirrorLink{Name: strings.Trim(strings.TrimPrefix(strings.TrimPrefix(cp, "https://"), "http://"), "/") + "（自定义）", URL: cp + l.Original})
	}
	return out, nil
}

// GitConfigSnippet 生成把 github.com 永久重定向到镜像的 git 配置片段与
// 对应 clone 命令。返回多行纯文本（代码块内容，不翻译）。
func GitConfigSnippet(mirror string) string {
	m := strings.TrimSuffix(strings.TrimSpace(mirror), "/")
	var b strings.Builder
	b.WriteString("# 对 https clone 生效（push 请换回官方地址或 ssh）\n")
	b.WriteString("git config --global url.\"" + m + "/https://github.com/\".insteadOf \"https://github.com/\"\n\n")
	b.WriteString("# 恢复直连\n")
	b.WriteString("git config --global --unset url.\"" + m + "/https://github.com/\".insteadOf\n\n")
	b.WriteString("# 或单次 clone 时使用\n")
	b.WriteString("git clone " + m + "/https://github.com/<owner>/<repo>.git\n")
	return b.String()
}

// KindLabel 返回链接类型的文案 key（由 UI / CLI 翻译）。
func (k Kind) Label() string {
	switch k {
	case KindRepo:
		return "gh.kind_repo"
	case KindRaw:
		return "gh.kind_raw"
	case KindGist:
		return "gh.kind_gist"
	case KindArchive:
		return "gh.kind_archive"
	case KindRelease:
		return "gh.kind_release"
	case KindClone:
		return "gh.kind_clone"
	}
	return "gh.kind_repo"
}
