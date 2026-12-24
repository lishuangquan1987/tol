// Package ghx 解析 GitHub 各类链接并生成国内加速镜像 URL、git 配置片段与
// hosts 源清单。纯函数、无网络：HTTP 请求由 UI / CLI 层完成。
package ghx

import (
	"net/url"
	"strings"
	"unicode"

	"github.com/lishuangquan1987/tol/internal/i18n"
)

// Kind 是识别出的 GitHub 链接类型。
type Kind string

const (
	KindRepo    Kind = "repo"    // 仓库主页 / 树页（blob / tree / commits / .git clone 地址）
	KindRaw     Kind = "raw"     // raw.githubusercontent.com 文件
	KindGist    Kind = "gist"    // gist（页面或 raw）
	KindArchive Kind = "archive" // codeload 打包下载
	KindRelease Kind = "release" // /releases/download/ 附件
	KindAsset   Kind = "asset"   // avatars / objects 等非仓库资源（仅支持前缀镜像加速）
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

// IsGitHubHost 报告域名是否为 GitHub 系站点（detect 与本包共用一份清单）。
func IsGitHubHost(host string) bool { return githubHosts[strings.ToLower(host)] }

// Mirrors 返回内置加速镜像清单（前缀代理型，见 hunshcn/gh-proxy 系）。
// 清单来自 2026-12-24 的本地实测报告（GitHub镜像探测报告.md）：以下 16 个
// 前缀的 raw 与 release 附件均在同一轮复测中通过内容级校验（非 HTML、正文
// 匹配），按报告里的平均耗时从快到慢排列。镜像站可能随时间失效，UI 层提供
// 测速与自定义前缀兜底；失效时不要删除这里的候选，先复测再更新清单。
func Mirrors() []string {
	return []string{
		"https://gh-proxy.com/",
		"https://github.chenc.dev/",
		"https://rapidgit.jjda.de5.net/",
		"https://jiashu.1win.eu.org/",
		"https://fastgit.cc/",
		"https://github.tbap.top/",
		"https://github.dpik.top/",
		"https://ghproxy.net/",
		"https://v6.gh-proxy.org/",
		"https://gh.monlor.com/",
		"https://gh-proxy.org/",
		"https://gh.dpik.top/",
		"https://gh.sixyin.com/",
		"https://git.669966.xyz/",
		"https://cdn.gh-proxy.com/",
		"https://pull.bhop.si/",
	}
}

// APIMirrors 返回实测可以代理 api.github.com 的镜像前缀（2026-12-24 逐个
// 请求 /repos/cli/cli 核对：返回 200 且正文是含 full_name=cli/cli 的 JSON）。
// GitHub 搜索 / Releases 的竞速请求只走这份清单：其余前缀只支持 raw /
// release，包装 API 地址后会返回 403 / 404 或门户 HTML，混进竞速会误选中
// 无法解析的响应。它们仍保留在 Mirrors() 中供附件下载、OCR 与链接转换使用。
func APIMirrors() []string {
	return []string{
		"https://gh-proxy.com/",
		"https://rapidgit.jjda.de5.net/",
		"https://v6.gh-proxy.org/",
		"https://gh-proxy.org/",
		"https://cdn.gh-proxy.com/",
		"https://pull.bhop.si/",
	}
}

// HostsSources 返回社区维护的 GitHub hosts 文件原始内容地址。
// GitHub520 托管在 raw.githubusercontent.com（本身可能打不开），经镜像
// 代理包装；ineo6 托管在 gitlab.com，直连即可，不需要 GitHub 镜像包装。
// 镜像失效时 UI 层按清单顺序做多源回退。
func HostsSources() []HostsSource {
	wrap := func(raw string) string { return Mirrors()[0] + raw }
	return []HostsSource{
		{
			Name: "GitHub520",
			Repo: "https://github.com/521xueweihan/GitHub520",
			Raw:  "https://raw.githubusercontent.com/521xueweihan/GitHub520/main/hosts",
			Via:  wrap("https://raw.githubusercontent.com/521xueweihan/GitHub520/main/hosts"),
		},
		{
			Name: "ineo6/hosts",
			Repo: "https://github.com/ineo6/hosts",
			Raw:  "https://gitlab.com/ineo6/hosts/-/raw/master/hosts",
			Via:  "https://gitlab.com/ineo6/hosts/-/raw/master/hosts",
		},
	}
}

// HostsSource 是一个社区 hosts 源：原始地址与建议实际请求的地址。
type HostsSource struct {
	Name string
	Repo string
	Raw  string // 原始内容地址
	Via  string // 建议实际请求的地址（可能已包装镜像前缀）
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
	if !strings.Contains(s, "://") {
		// 容错：owner/repo 简写（允许带 .git 后缀）
		if short, ok := strings.CutSuffix(s, ".git"); ok && isShortRepo(short) {
			s = "https://github.com/" + short
		} else if isShortRepo(s) {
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
	// 仅 owner/repo 两段的链接，末段 .git 是 clone 后缀：剥离并把 Original
	// 规范化为去 .git 的地址；有更深的路径时仓库段的 .git 可能是仓库名本身，
	// 保留原样（避免破坏 …/raw/repo.git/config 这类地址）。
	if len(segs) == 2 {
		if repo, changed := strings.CutSuffix(segs[1], ".git"); changed {
			segs[1] = repo
			s = strings.TrimSuffix(s, ".git")
		}
	}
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
	case "avatars.githubusercontent.com", "objects.githubusercontent.com":
		// 头像 / 发布对象等非仓库资源没有 owner/repo 结构：不能套用默认解析
		// （否则 /u/123 会被误判为 owner=u、repo=123）。保留原始 URL（含查询串），
		// 仅做前缀镜像加速。
		if path == "" {
			return Link{}, i18n.E("err.ghx.not_github")
		}
		l.Kind = KindAsset
		l.Path = path
	default: // github.com
		if len(segs) < 2 {
			return Link{}, i18n.E("err.ghx.need_repo")
		}
		l.Owner, l.Repo = segs[0], segs[1]
		rest := strings.Join(segs[2:], "/")
		if hasReleaseDownload(segs[2:]) {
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

// hasReleaseDownload 用路径段匹配判断是否为 release 附件下载地址
// （避免子串匹配误伤文件名里恰好含该串的普通路径）。
func hasReleaseDownload(segs []string) bool {
	for i, seg := range segs {
		if seg == "releases" && i+1 < len(segs) && segs[i+1] == "download" {
			return true
		}
	}
	return false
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
	Name   string // 镜像名（域名）
	Base   string // 镜像前缀（生成 git 配置用）
	URL    string // 完整加速 URL
	Custom bool   // 用户自定义镜像
}

// Accelerate 为链接生成各镜像的加速 URL；customPrefix 非空时追加为最后一项。
// gh-proxy 系镜像统一规则：镜像前缀 + 原始完整 URL。自定义前缀必须是合法的
// http(s) URL（不允许空格、引号、控制字符、查询串 / 片段等），否则返回
// err.ghx.custom_prefix，避免把非法内容带进 git 配置片段。
func Accelerate(raw, customPrefix string) ([]MirrorLink, error) {
	l, err := Parse(raw)
	if err != nil {
		return nil, err
	}
	var out []MirrorLink
	for _, m := range Mirrors() {
		out = append(out, MirrorLink{
			Name: strings.Trim(strings.TrimPrefix(m, "https://"), "/"),
			Base: m,
			URL:  m + l.Original,
		})
	}
	if rawCP := strings.TrimSpace(customPrefix); rawCP != "" {
		cp, err := NormalizeMirrorPrefix(rawCP)
		if err != nil {
			return nil, err
		}
		out = append(out, MirrorLink{
			Name:   strings.Trim(strings.TrimPrefix(strings.TrimPrefix(cp, "https://"), "http://"), "/"),
			Base:   cp,
			URL:    cp + l.Original,
			Custom: true,
		})
	}
	return out, nil
}

// NormalizeMirrorPrefix 校验并规范化自定义镜像前缀（去空白并保证尾部 /）。
// 供 CLI 的 links / config 两种模式共用，避免 config 绕过校验把非法内容带进
// shell 命令片段。
func NormalizeMirrorPrefix(cp string) (string, error) {
	cp = strings.TrimSpace(cp)
	if cp == "" {
		return "", i18n.E("err.ghx.custom_prefix")
	}
	// 前缀会直接拼接进镜像 URL 与 git 配置的双引号字符串；拒绝空白、控制字符
	// 以及会破坏引号 / shell 上下文的字符。
	for _, r := range cp {
		if unicode.IsSpace(r) || unicode.IsControl(r) || strings.ContainsRune("\"'`\\$<>|;&", r) {
			return "", i18n.E("err.ghx.custom_prefix")
		}
	}
	u, err := url.Parse(cp)
	if err != nil {
		return "", i18n.E("err.ghx.custom_prefix")
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return "", i18n.E("err.ghx.custom_prefix")
	}
	if u.Host == "" || u.Hostname() == "" || u.Opaque != "" || u.User != nil ||
		u.RawQuery != "" || u.Fragment != "" {
		return "", i18n.E("err.ghx.custom_prefix")
	}
	if !strings.HasSuffix(cp, "/") {
		cp += "/"
	}
	return cp, nil
}

// GitConfigSnippet 生成把 github.com 重定向到镜像的 git 配置片段与对应
// clone 命令。注释说明是给用户看的指引性文字，由调用方（UI/CLI）先翻译
// 注释 key 再与本数据拼装；此处只返回命令数据行（无自然语言）。
func GitConfigCommands(mirror string) []string {
	m := strings.TrimSuffix(strings.TrimSpace(mirror), "/")
	return []string{
		"git config --global url.\"" + m + "/https://github.com/\".insteadOf \"https://github.com/\"",
		"git config --global --unset url.\"" + m + "/https://github.com/\".insteadOf",
		"git clone " + m + "/https://github.com/<owner>/<repo>.git",
	}
}

// GitConfigSnippet 用默认中文注释拼装完整片段（CLI 用，CLI 输出即中文）。
func GitConfigSnippet(mirror string) string {
	cmds := GitConfigCommands(mirror)
	notes := []string{
		i18n.T(i18n.ZhHans, "gh.git_note_1"),
		i18n.T(i18n.ZhHans, "gh.git_note_2"),
		i18n.T(i18n.ZhHans, "gh.git_note_3"),
	}
	var b strings.Builder
	for i, cmd := range cmds {
		b.WriteString("# " + notes[i] + "\n")
		b.WriteString(cmd + "\n\n")
	}
	return strings.TrimRight(b.String(), "\n")
}

// KindLabel 返回链接类型的文案 key（由 UI / CLI 翻译）。
func (k Kind) Label() string {
	switch k {
	case KindRaw:
		return "gh.kind_raw"
	case KindGist:
		return "gh.kind_gist"
	case KindArchive:
		return "gh.kind_archive"
	case KindRelease:
		return "gh.kind_release"
	case KindAsset:
		return "gh.kind_asset"
	}
	return "gh.kind_repo"
}
