// Package dockerx 是 Docker Hub 镜像搜索 / 标签列表的纯函数解析、镜像引用
// 构造与校验，以及经第三方镜像站拉取 Docker Hub 镜像的地址规则。
//
// 本包不碰网络 / 不执行命令：HTTP 请求与 docker CLI 在 ui / internal/platform。
// 目的是让搜索结果解析、镜像站回退顺序与重命名目标校验都能离线单测，并被
// Web（仅展示降级）与 CLI 复用。
package dockerx

import (
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"strings"

	"github.com/lishuangquan1987/tol/internal/i18n"
)

// DefaultRegistry 是 Docker Hub 的规范 registry 名。
const DefaultRegistry = "docker.io"

// Image 是 Docker Hub 搜索结果里的一个镜像仓库。
type Image struct {
	Registry    string // 通常为 docker.io
	Namespace   string // library（官方镜像）或组织名
	Name        string // 仓库名
	Description string
	PullCount   int64
	Stars       int
	Official    bool
}

// Repository 返回仓库路径（namespace/name）；Namespace 为空时按官方 library 处理。
func (i Image) Repository() string {
	ns := i.Namespace
	if ns == "" {
		ns = "library"
	}
	return ns + "/" + i.Name
}

// DisplayName 是列表里展示的名字：官方镜像只显示仓库名，其余显示组织/仓库。
func (i Image) DisplayName() string {
	if i.Official || i.Namespace == "" || i.Namespace == "library" {
		return i.Name
	}
	return i.Namespace + "/" + i.Name
}

// CanonicalRef 返回本机 docker pull 使用的规范引用（不含 docker.io 前缀）：
// 官方 library/nginx → nginx:tag，其余 → org/name:tag。
func (i Image) CanonicalRef(tag string) string {
	repo := i.DisplayName()
	if i.Registry != "" && i.Registry != DefaultRegistry {
		repo = i.Registry + "/" + i.Repository()
	}
	return repo + ":" + tag
}

// MirrorRef 返回经 Docker Hub 镜像站拉取的引用：<host>/<namespace>/<name>:<tag>。
// 官方镜像必须保留 library/ 前缀（各镜像站不替我们补全）。
func (i Image) MirrorRef(host, tag string) string {
	return strings.TrimSuffix(strings.TrimSpace(host), "/") + "/" + i.Repository() + ":" + tag
}

// Tag 是镜像仓库下的一个标签。
type Tag struct {
	Name        string
	Size        int64    // linux/amd64 的压缩层总大小；缺失时回退 full_size
	LastUpdated string   // 上游发布的时间（RFC3339，原样展示）
	Archs       []string // 去重后的架构列表（用于可选说明）
}

// SearchPage 是一页搜索结果。
type SearchPage struct {
	Total int
	Items []Image
}

// TagPage 是一页标签结果。
type TagPage struct {
	Total int
	Tags  []Tag
}

// Mirrors 返回 2026-12-24 实测可用（已在 WSL Docker 29.4.1 中逐个
// docker pull library/hello-world:latest 成功、随后删除测试镜像）的
// Docker Hub 镜像站主机名。清单按尝试顺序排列，TOL 加速拉取逐个回退。
// 镜像站可能随时间变化；确认不可用后再从清单移除。
func Mirrors() []string {
	return []string{
		"docker.1ms.run",
		"docker.m.daocloud.io",
		"docker.1panel.live",
		"hub.rat.dev",
		"proxy.vvvv.ee",
	}
}

// Search1msURL 构造 1ms.run 的镜像搜索地址（registry 固定 docker.io）。
func Search1msURL(query string, page, pageSize int) string {
	page, pageSize = normPage(page, pageSize)
	q := url.Values{}
	q.Set("query", query)
	q.Set("page", fmt.Sprintf("%d", page))
	q.Set("page_size", fmt.Sprintf("%d", pageSize))
	q.Set("registry", DefaultRegistry)
	return "https://1ms.run/api/v1/registry/search?" + q.Encode()
}

// SearchHubURL 构造 Docker Hub 官方搜索 API 地址。
func SearchHubURL(query string, page, pageSize int) string {
	page, pageSize = normPage(page, pageSize)
	q := url.Values{}
	q.Set("query", query)
	q.Set("page", fmt.Sprintf("%d", page))
	q.Set("page_size", fmt.Sprintf("%d", pageSize))
	return "https://hub.docker.com/v2/search/repositories/?" + q.Encode()
}

// Tags1msURL 构造 1ms.run 的标签列表地址；repository 形如 library/nginx。
func Tags1msURL(repository string, page, pageSize int) string {
	page, pageSize = normPage(page, pageSize)
	q := url.Values{}
	q.Set("registry", DefaultRegistry)
	q.Set("repositories", strings.TrimSpace(repository))
	q.Set("page", fmt.Sprintf("%d", page))
	q.Set("page_size", fmt.Sprintf("%d", pageSize))
	q.Set("sort_by", "last_updated")
	q.Set("sort_order", "DESC")
	return "https://1ms.run/api/v1/registry/get_tags?" + q.Encode()
}

// TagsHubURL 构造 Docker Hub 官方标签 API 地址。
func TagsHubURL(repository string, page, pageSize int) string {
	page, pageSize = normPage(page, pageSize)
	q := url.Values{}
	q.Set("page", fmt.Sprintf("%d", page))
	q.Set("page_size", fmt.Sprintf("%d", pageSize))
	q.Set("ordering", "last_updated")
	return "https://hub.docker.com/v2/repositories/" + escapePath(repository) + "/tags/?" + q.Encode()
}

func normPage(page, pageSize int) (int, int) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = 15
	}
	if pageSize > 100 {
		pageSize = 100
	}
	return page, pageSize
}

// escapePath 按路径段编码仓库名（保留 /）。
func escapePath(repo string) string {
	parts := strings.Split(repo, "/")
	for i, p := range parts {
		parts[i] = url.PathEscape(p)
	}
	return strings.Join(parts, "/")
}

type msSearchResponse struct {
	Code int    `json:"code"`
	Msg  string `json:"msg"`
	Data struct {
		Total    int `json:"total"`
		Page     int `json:"page"`
		PageSize int `json:"page_size"`
		List     []struct {
			Registry    string `json:"registry"`
			Namespace   string `json:"namespace"`
			Name        string `json:"name"`
			Description string `json:"description"`
			PullCount   int64  `json:"pull_count"`
			StarCount   int    `json:"star_count"`
			IsOfficial  bool   `json:"is_official"`
		} `json:"list"`
	} `json:"data"`
}

// Parse1msSearch 解析 1ms.run 搜索 API 的 JSON。
func Parse1msSearch(body []byte) (SearchPage, error) {
	var resp msSearchResponse
	if err := json.Unmarshal(body, &resp); err != nil {
		return SearchPage{}, i18n.E("err.dockerx.search_parse")
	}
	if resp.Code != 0 {
		return SearchPage{}, i18n.E("err.dockerx.api_code", resp.Code)
	}
	out := SearchPage{Total: resp.Data.Total}
	for _, it := range resp.Data.List {
		if strings.TrimSpace(it.Name) == "" {
			continue
		}
		reg := it.Registry
		if reg == "" {
			reg = DefaultRegistry
		}
		ns := it.Namespace
		if ns == "" {
			ns = "library"
		}
		out.Items = append(out.Items, Image{
			Registry:    reg,
			Namespace:   ns,
			Name:        it.Name,
			Description: it.Description,
			PullCount:   it.PullCount,
			Stars:       it.StarCount,
			Official:    it.IsOfficial,
		})
	}
	if out.Total < len(out.Items) {
		out.Total = len(out.Items)
	}
	return out, nil
}

type hubSearchResponse struct {
	Count   int `json:"count"`
	Total   int `json:"total"`
	Results []struct {
		RepoName         string `json:"repo_name"`
		ShortDescription string `json:"short_description"`
		PullCount        int64  `json:"pull_count"`
		StarCount        int    `json:"star_count"`
		IsOfficial       bool   `json:"is_official"`
	} `json:"results"`
}

// ParseHubSearch 解析 Docker Hub 官方搜索 API（GET /v2/search/repositories/）的 JSON。
func ParseHubSearch(body []byte) (SearchPage, error) {
	var resp hubSearchResponse
	if err := json.Unmarshal(body, &resp); err != nil {
		return SearchPage{}, i18n.E("err.dockerx.search_parse")
	}
	total := resp.Count
	if total == 0 {
		total = resp.Total
	}
	out := SearchPage{Total: total}
	for _, it := range resp.Results {
		name := strings.TrimSpace(it.RepoName)
		if name == "" {
			continue
		}
		ns, repoName := "library", name
		if i := strings.LastIndex(name, "/"); i >= 0 {
			ns, repoName = name[:i], name[i+1:]
		}
		if ns == "" || repoName == "" {
			continue
		}
		out.Items = append(out.Items, Image{
			Registry:    DefaultRegistry,
			Namespace:   ns,
			Name:        repoName,
			Description: it.ShortDescription,
			PullCount:   it.PullCount,
			Stars:       it.StarCount,
			Official:    it.IsOfficial,
		})
	}
	if out.Total < len(out.Items) {
		out.Total = len(out.Items)
	}
	return out, nil
}

type tagImage struct {
	Architecture string `json:"architecture"`
	OS           string `json:"os"`
	Size         int64  `json:"size"`
}

type msTagsResponse struct {
	Code int    `json:"code"`
	Msg  string `json:"msg"`
	Data struct {
		Total int `json:"total"`
		List  []struct {
			TagName     string     `json:"tag_name"`
			FullSize    int64      `json:"full_size"`
			LastUpdated string     `json:"last_updated"`
			LastPushed  string     `json:"tag_last_pushed"`
			Images      []tagImage `json:"images"`
		} `json:"list"`
	} `json:"data"`
}

// Parse1msTags 解析 1ms.run 标签列表 API 的 JSON。
func Parse1msTags(body []byte) (TagPage, error) {
	var resp msTagsResponse
	if err := json.Unmarshal(body, &resp); err != nil {
		return TagPage{}, i18n.E("err.dockerx.tags_parse")
	}
	if resp.Code != 0 {
		return TagPage{}, i18n.E("err.dockerx.api_code", resp.Code)
	}
	out := TagPage{Total: resp.Data.Total}
	for _, it := range resp.Data.List {
		if strings.TrimSpace(it.TagName) == "" {
			continue
		}
		updated := it.LastUpdated
		if updated == "" {
			updated = it.LastPushed
		}
		out.Tags = append(out.Tags, Tag{
			Name:        it.TagName,
			Size:        pickTagSize(it.FullSize, it.Images),
			LastUpdated: updated,
			Archs:       tagArchs(it.Images),
		})
	}
	if out.Total < len(out.Tags) {
		out.Total = len(out.Tags)
	}
	return out, nil
}

type hubTagsResponse struct {
	Count   int `json:"count"`
	Results []struct {
		Name        string     `json:"name"`
		FullSize    int64      `json:"full_size"`
		LastUpdated string     `json:"last_updated"`
		Images      []tagImage `json:"images"`
	} `json:"results"`
}

// ParseHubTags 解析 Docker Hub 官方标签 API 的 JSON。
func ParseHubTags(body []byte) (TagPage, error) {
	var resp hubTagsResponse
	if err := json.Unmarshal(body, &resp); err != nil {
		return TagPage{}, i18n.E("err.dockerx.tags_parse")
	}
	out := TagPage{Total: resp.Count}
	for _, it := range resp.Results {
		if strings.TrimSpace(it.Name) == "" {
			continue
		}
		out.Tags = append(out.Tags, Tag{
			Name:        it.Name,
			Size:        pickTagSize(it.FullSize, it.Images),
			LastUpdated: it.LastUpdated,
			Archs:       tagArchs(it.Images),
		})
	}
	if out.Total < len(out.Tags) {
		out.Total = len(out.Tags)
	}
	return out, nil
}

// pickTagSize 优先取 linux/amd64 镜像的大小（用户实际拉取的平台），否则回退
// 上游 full_size；两者都没有时返回 0（界面不显示大小）。
func pickTagSize(fullSize int64, images []tagImage) int64 {
	for _, im := range images {
		if im.OS == "linux" && im.Architecture == "amd64" && im.Size > 0 {
			return im.Size
		}
	}
	if fullSize > 0 {
		return fullSize
	}
	for _, im := range images {
		if im.Size > 0 {
			return im.Size
		}
	}
	return 0
}

// tagArchs 返回去重后的 "os/架构" 列表（最多 6 个），避免标签行被十几条架构撑开。
func tagArchs(images []tagImage) []string {
	seen := map[string]bool{}
	var out []string
	for _, im := range images {
		if im.Architecture == "" {
			continue
		}
		key := im.Architecture
		if im.OS != "" {
			key = im.OS + "/" + im.Architecture
		}
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, key)
		if len(out) >= 6 {
			break
		}
	}
	return out
}

// HumanCount 把拉取量 / star 数格式化为 13.7B / 2.1M / 12.3K 的紧凑形式。
func HumanCount(n int64) string {
	switch {
	case n >= 1_000_000_000:
		return fmt.Sprintf("%.1fB", float64(n)/1_000_000_000)
	case n >= 1_000_000:
		return fmt.Sprintf("%.1fM", float64(n)/1_000_000)
	case n >= 1_000:
		return fmt.Sprintf("%.1fK", float64(n)/1_000)
	}
	return fmt.Sprintf("%d", n)
}

var (
	refPartRe = regexp.MustCompile(`^[a-z0-9]+(?:(?:[._]|__|[-]+)[a-z0-9]+)*$`)
	refTagRe  = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.-]{0,127}$`)
	refPortRe = regexp.MustCompile(`^[0-9]{1,5}$`)
)

// NormalizeRef 校验并规范化用户输入的镜像引用（用于重命名目标）：
//   - 省略标签时补 :latest；
//   - 仓库各段必须是小写字母 / 数字（可带 . _ - 分隔），与 docker 的仓库名规则一致；
//   - 可选第一段为 registry 主机（含 . 或 : 或为 localhost），端口须为数字；
//   - 标签 1–128 字符，可含大写、_ . -，不接受空白 / 控制字符 / digest。
func NormalizeRef(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" || len(s) > 300 {
		return "", i18n.E("err.dockerx.bad_ref")
	}
	for _, r := range s {
		if r <= 0x20 || r == 0x7f || strings.ContainsRune("\"'`\\$;&|<>", r) {
			return "", i18n.E("err.dockerx.bad_ref")
		}
	}
	if strings.Contains(s, "@") || strings.Contains(s, "://") {
		return "", i18n.E("err.dockerx.bad_ref")
	}
	repo, tag := s, ""
	if i := strings.LastIndex(s, ":"); i > strings.LastIndex(s, "/") {
		repo, tag = s[:i], s[i+1:]
	}
	if repo == "" {
		return "", i18n.E("err.dockerx.bad_ref")
	}
	parts := strings.Split(repo, "/")
	for pi, part := range parts {
		if part == "" {
			return "", i18n.E("err.dockerx.bad_ref")
		}
		// 第一段可能是 registry（带 . / : 或 localhost）；若是，允许端口。
		if pi == 0 && (strings.Contains(part, ".") || strings.Contains(part, ":") || part == "localhost") {
			host, port, hasPort := part, "", false
			if j := strings.LastIndex(part, ":"); j >= 0 {
				host, port, hasPort = part[:j], part[j+1:], true
			}
			if host == "" || len(host) > 255 {
				return "", i18n.E("err.dockerx.bad_ref")
			}
			for _, hp := range strings.Split(host, ".") {
				if hp == "" || !refPartRe.MatchString(hp) {
					return "", i18n.E("err.dockerx.bad_ref")
				}
			}
			if hasPort && (port == "" || !refPortRe.MatchString(port)) {
				return "", i18n.E("err.dockerx.bad_ref")
			}
			continue
		}
		if !refPartRe.MatchString(part) {
			return "", i18n.E("err.dockerx.bad_ref")
		}
	}
	if tag == "" {
		if strings.HasSuffix(s, ":") {
			return "", i18n.E("err.dockerx.bad_ref")
		}
		tag = "latest"
	}
	if !refTagRe.MatchString(tag) {
		return "", i18n.E("err.dockerx.bad_ref")
	}
	return repo + ":" + tag, nil
}
