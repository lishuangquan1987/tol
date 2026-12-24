// search.go 扩展 ghx：GitHub 仓库搜索、release 列表与附件列表的结构化解析。
// 解析为纯函数（JSON 字节 → 结构体），网络请求由 UI / CLI 平台层完成；
// 镜像自动选优（延迟最小的镜像）也在这里给出纯策略，便于单测。
package ghx

import (
	"encoding/json"
	"fmt"
	"math"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/lishuangquan1987/tol/internal/i18n"
)

// RepoSummary 是搜索结果里的一个仓库。
type RepoSummary struct {
	FullName    string   // owner/name
	Description string   // 描述
	Stars       int      // star 数
	Language    string   // 主语言
	HTMLURL     string   // 仓库主页
	AvatarURL   string   // owner 头像
	Topics      []string // 话题标签
	UpdatedAt   string   // 最后更新时间（RFC3339）
	Fork        bool     // 是否 fork
}

// Release 一次 release：标签、名称与附件清单。
type Release struct {
	TagName    string
	Name       string
	Published  string
	Assets     []Asset
	Prerelease bool
}

// Asset 是 release 下的一个附件。
type Asset struct {
	Name        string
	Size        int64  // 字节
	DownloadURL string // 官方直链（github.com/...releases/download/...）
}

// apiRepo / apiRelease 是 GitHub REST API 的响应子集（只取需要的字段）。
type apiRepo struct {
	FullName    string   `json:"full_name"`
	Description string   `json:"description"`
	Stars       int      `json:"stargazers_count"`
	Language    string   `json:"language"`
	HTMLURL     string   `json:"html_url"`
	AvatarURL   string   `json:"owner.avatar_url"`
	Topics      []string `json:"topics"`
	UpdatedAt   string   `json:"updated_at"`
	Fork        bool     `json:"fork"`
}

type apiRelease struct {
	TagName    string `json:"tag_name"`
	Name       string `json:"name"`
	Published  string `json:"published_at"`
	Prerelease bool   `json:"prerelease"`
	Assets     []struct {
		Name               string `json:"name"`
		Size               int64  `json:"size"`
		BrowserDownloadURL string `json:"browser_download_url"`
	} `json:"assets"`
}

// ParseRepoSearch 解析 GitHub 搜索 API（GET /search/repositories）的 JSON 响应。
func ParseRepoSearch(body []byte) ([]RepoSummary, error) {
	var resp struct {
		Items []struct {
			apiRepo
			Owner struct {
				AvatarURL string `json:"avatar_url"`
			} `json:"owner"`
		} `json:"items"`
	}
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, i18n.E("err.ghx.search_parse", err)
	}
	out := make([]RepoSummary, 0, len(resp.Items))
	for _, it := range resp.Items {
		topics := it.Topics
		if len(topics) > 6 {
			topics = topics[:6]
		}
		out = append(out, RepoSummary{
			FullName:    it.FullName,
			Description: it.Description,
			Stars:       it.Stars,
			Language:    it.Language,
			HTMLURL:     it.HTMLURL,
			AvatarURL:   it.Owner.AvatarURL,
			Topics:      topics,
			UpdatedAt:   it.UpdatedAt,
			Fork:        it.Fork,
		})
	}
	return out, nil
}

// RelativeAge 是距今的相对时间（用于「x 天前更新」展示）。
type RelativeAge struct {
	Hours int // 距今小时数（向上取整）
	Days  int // 距今天数（向上取整）
}

// ComputeRelativeAge 计算 RFC3339 时间距今的相对时间。
func ComputeRelativeAge(rfc3339 string, now time.Time) (RelativeAge, bool) {
	ts, err := time.Parse(time.RFC3339, rfc3339)
	if err != nil {
		return RelativeAge{}, false
	}
	d := now.Sub(ts)
	if d < 0 {
		d = 0
	}
	return RelativeAge{
		Hours: int(math.Ceil(d.Hours())),
		Days:  int(math.Ceil(d.Hours() / 24)),
	}, true
}

// ParseReleases 解析 GET /repos/{owner}/{repo}/releases 的 JSON 响应。
func ParseReleases(body []byte) ([]Release, error) {
	var items []apiRelease
	if err := json.Unmarshal(body, &items); err != nil {
		return nil, i18n.E("err.ghx.releases_parse", err)
	}
	out := make([]Release, 0, len(items))
	for _, it := range items {
		r := Release{
			TagName:    it.TagName,
			Name:       it.Name,
			Published:  it.Published,
			Prerelease: it.Prerelease,
		}
		for _, a := range it.Assets {
			r.Assets = append(r.Assets, Asset{
				Name:        a.Name,
				Size:        a.Size,
				DownloadURL: a.BrowserDownloadURL,
			})
		}
		out = append(out, r)
	}
	return out, nil
}

// APIHost 是 GitHub API 直连地址。
const APIHost = "https://api.github.com"

// SearchAPIURL 构造仓库搜索 API 地址（q、每页条数与页码由调用方给出；
// page 从 1 开始）。
func SearchAPIURL(query string, perPage, page int) string {
	if page < 1 {
		page = 1
	}
	return fmt.Sprintf("https://api.github.com/search/repositories?q=%s&per_page=%d&page=%d&sort=stars&order=desc",
		strings.ReplaceAll(urlQueryEscape(query), "+", "%20"), perPage, page)
}

// ReleasesAPIURL 构造某仓库的 release 列表 API 地址。
func ReleasesAPIURL(fullName string) string {
	return fmt.Sprintf("https://api.github.com/repos/%s/releases?per_page=30", strings.TrimSpace(fullName))
}

// APIPaths 从完整 API URL 提取 path+query（用于镜像包装）。
func APIPaths(apiURL string) string {
	u, err := url.Parse(apiURL)
	if err != nil {
		return apiURL
	}
	return u.Path + "?" + u.RawQuery
}

// APIURLVariants 返回一个 API 请求的全部候选地址：直连优先，其余为实测可
// 代理 API 的镜像包装（镜像前缀 + 完整原始 URL，见 APIMirrors）。不能代理
// API 的前缀会返回门户 HTML / 403，既拉低竞速速度也可能先返回无法解析的
// 200 正文，因此不在这里使用完整的 Mirrors() 清单。
func APIURLVariants(apiURL string) []string {
	out := []string{apiURL}
	for _, m := range APIMirrors() {
		out = append(out, m+apiURL)
	}
	return out
}

func urlQueryEscape(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9',
			r == '-', r == '_', r == '.', r == '~':
			b.WriteRune(r)
		case r == ' ':
			b.WriteByte('+')
		default:
			for _, by := range []byte(string(r)) {
				fmt.Fprintf(&b, "%%%02X", by)
			}
		}
	}
	return b.String()
}

// MirrorProbe 记录一次镜像探测结果。
type MirrorProbe struct {
	Base string // 镜像前缀
	MS   int    // 延迟毫秒；-1 表示失败
}

// BestMirror 从探测结果里挑延迟最小的可用镜像；全部失败返回空串。
// 稳定排序保证同延迟时保持传入顺序（清单顺序即优先级）。
func BestMirror(probes []MirrorProbe) string {
	avail := make([]MirrorProbe, 0, len(probes))
	for _, p := range probes {
		if p.MS >= 0 {
			avail = append(avail, p)
		}
	}
	if len(avail) == 0 {
		return ""
	}
	sort.SliceStable(avail, func(i, j int) bool { return avail[i].MS < avail[j].MS })
	return avail[0].Base
}

// MirrorFallbacks 按「探测延迟升序、失败垫底、清单顺序兜底」返回镜像前缀
// 顺序。下载器按此顺序逐个尝试，即自动后台切换。
func MirrorFallbacks(probes []MirrorProbe) []string {
	type entry struct {
		base string
		ms   int
	}
	var ok, failed []entry
	for _, p := range probes {
		if p.MS >= 0 {
			ok = append(ok, entry{p.Base, p.MS})
		} else {
			failed = append(failed, entry{p.Base, -1})
		}
	}
	sort.SliceStable(ok, func(i, j int) bool { return ok[i].ms < ok[j].ms })
	out := make([]string, 0, len(probes))
	for _, e := range ok {
		out = append(out, e.base)
	}
	// 失败的镜像排到可用镜像之后、内置清单剩余之前——它们可能只是此刻慢，
	// 下载失败时仍值得重试一次。
	for _, e := range failed {
		out = append(out, e.base)
	}
	// 没出现在探测结果里的镜像（例如探测清单为空）按清单顺序补齐。
	seen := map[string]bool{}
	for _, p := range probes {
		seen[p.Base] = true
	}
	for _, m := range Mirrors() {
		if !seen[m] {
			out = append(out, m)
		}
	}
	return out
}

// AssetLine 把附件渲染为一行文本（名称 + 人类可读大小）。
func (a Asset) Line() string {
	return fmt.Sprintf("%s (%s)", a.Name, HumanSize(a.Size))
}

// HumanSize 把字节数转为人类可读大小。
func HumanSize(n int64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	div, exp := int64(unit), 0
	for x := n / unit; x >= unit; x /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(n)/float64(div), "KMGTPE"[exp])
}
