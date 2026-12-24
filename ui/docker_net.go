//go:build !js

package ui

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/lishuangquan1987/tol/internal/i18n"
	"github.com/lishuangquan1987/tol/internal/tools/dockerx"
)

// 网络入口做成变量：单测可替换为确定性桩，真实运行时先查 1ms.run 的镜像
// 搜索代理（Docker Hub 官方 API 在部分网络不可达），不可用或空结果时回退
// Docker Hub 官方 API。
var (
	dockerSearchFn = searchDockerImages
	dockerTagsFn   = fetchDockerTags
)

const (
	dockerSearchTimeout1ms = 8 * time.Second
	dockerSearchTimeoutHub = 12 * time.Second
	dockerTagsTimeout1ms   = 8 * time.Second
	dockerTagsTimeoutHub   = 12 * time.Second
	dockerAPIMaxBytes      = 4 << 20
)

func dockerHTTPGet(rawURL string, timeout time.Duration) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("status %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, dockerAPIMaxBytes+1))
	if err != nil {
		return nil, err
	}
	if len(body) > dockerAPIMaxBytes {
		return nil, fmt.Errorf("response exceeds %d bytes", dockerAPIMaxBytes)
	}
	return body, nil
}

// searchDockerImages 搜索 Docker Hub 镜像：先 1ms.run 的公开搜索 API，失败 / 空
// 结果时回退 Docker Hub 官方 v2 搜索。两边都能用但结果为空才算「无结果」；
// 所有来源失败时返回本地化的统一错误（不把第三方错误文本直接展示）。
func searchDockerImages(query string, page int) (dockerx.SearchPage, error) {
	var first dockerx.SearchPage
	firstOK := false
	body, err := dockerHTTPGet(dockerx.Search1msURL(query, page, dockerSearchPageSize), dockerSearchTimeout1ms)
	if err == nil {
		if p, perr := dockerx.Parse1msSearch(body); perr == nil {
			first, firstOK = p, true
			if p.Total > 0 || len(p.Items) > 0 {
				return p, nil
			}
		}
	}
	body, err = dockerHTTPGet(dockerx.SearchHubURL(query, page, dockerSearchPageSize), dockerSearchTimeoutHub)
	if err == nil {
		if p, perr := dockerx.ParseHubSearch(body); perr == nil {
			return p, nil
		}
	}
	if firstOK {
		return first, nil
	}
	return dockerx.SearchPage{}, i18n.E("err.docker.search_all_fail")
}

// fetchDockerTags 取某镜像的标签列表：优先 1ms.run 的 get_tags，失败 / 空结果
// 回退 Docker Hub 官方 tags API。
func fetchDockerTags(img dockerx.Image, page int) (dockerx.TagPage, error) {
	first := dockerx.TagPage{}
	firstOK := false
	body, err := dockerHTTPGet(dockerx.Tags1msURL(img.Repository(), page, dockerTagsPageSize), dockerTagsTimeout1ms)
	if err == nil {
		if p, perr := dockerx.Parse1msTags(body); perr == nil {
			first, firstOK = p, true
			if len(p.Tags) > 0 || p.Total > 0 {
				return p, nil
			}
		}
	}
	body, err = dockerHTTPGet(dockerx.TagsHubURL(img.Repository(), page, dockerTagsPageSize), dockerTagsTimeoutHub)
	if err == nil {
		if p, perr := dockerx.ParseHubTags(body); perr == nil {
			return p, nil
		}
	}
	if firstOK {
		return first, nil
	}
	return dockerx.TagPage{}, i18n.E("err.docker.tags_fail")
}
