//go:build !js

package ui

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"runtime"
	"sort"
	"strings"
	"time"

	"github.com/lishuangquan1987/tol/internal/i18n"
	"github.com/lishuangquan1987/tol/internal/tools/dockerx"
)

const (
	dockerMirrorSampleBytes      = 256 << 10
	dockerMirrorMaxManifestBytes = 4 << 20
	dockerMirrorMaxTokenBytes    = 64 << 10
	dockerMirrorProbeUserAgent   = "TOL-DockerMirrorProbe/1.0"
	dockerRegistryAccept         = "application/vnd.oci.image.index.v1+json, application/vnd.docker.distribution.manifest.list.v2+json, application/vnd.oci.image.manifest.v1+json, application/vnd.docker.distribution.manifest.v2+json"
)

var (
	// 每个镜像的测速上限：真实镜像站的 manifest / token 往返可能各需 1–3 秒；
	// 16 个 GitHub 镜像曾因 2 秒总超时全部误判，这里给单个 Docker 镜像 10 秒。
	dockerMirrorProbeTimeout = 10 * time.Second
	// 首个有效测速结果返回后再等其它镜像 2 秒；更慢的探测不再阻塞开始拉取，
	// 尚未返回的镜像按失败排在末尾兜底（仍会被真实 docker pull 依次尝试）。
	dockerMirrorSpeedGrace = 2 * time.Second
	dockerMirrorSpeedsFn   = probeDockerMirrorSpeeds
)

// dockerMirrorSpeed 是一个 Docker Hub 镜像站的测速结果：BPS>0 表示成功下载
// 层样本并测得吞吐；失败（限流、404、超时、HTML 响应等）的 OK=false。
type dockerMirrorSpeed struct {
	Host string
	BPS  float64
	OK   bool
}

// probeDockerMirrorSpeeds 并发测速所有内置 Docker 镜像站。每个镜像站读取同一
// 镜像的 manifest / 子 manifest，再 Range 下载最大层的 256 KiB 样本，按实际
// 样本吞吐排序；失败站保留在末尾作为兜底，不因测速接口不可用就完全放弃拉取。
func probeDockerMirrorSpeeds(ctx context.Context, img dockerx.Image, tag string) []dockerMirrorSpeed {
	hosts := dockerx.Mirrors()
	out := make([]dockerMirrorSpeed, len(hosts))
	for i, host := range hosts {
		out[i] = dockerMirrorSpeed{Host: host}
	}
	repo := img.Repository()
	arch := runtime.GOARCH
	probeCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	type result struct {
		index int
		speed dockerMirrorSpeed
	}
	results := make(chan result, len(hosts))
	for i, host := range hosts {
		go func(i int, host string) {
			bps, err := probeDockerMirrorSpeed(probeCtx, host, repo, tag, arch)
			results <- result{i, dockerMirrorSpeed{Host: host, BPS: bps, OK: err == nil && bps > 0}}
		}(i, host)
	}
	// 收集器只在这里写 out；超时退出后未完成的 goroutine 只向带缓冲的 results
	// 发送，不再触碰 out，因此 cancel 后立即返回不会与 order/日志读取竞态。
	var graceC <-chan time.Time
	for received := 0; received < len(hosts); {
		select {
		case res := <-results:
			out[res.index] = res.speed
			received++
			if res.speed.OK && graceC == nil {
				timer := time.NewTimer(dockerMirrorSpeedGrace)
				defer timer.Stop()
				graceC = timer.C
			}
		case <-graceC:
			cancel()
			return out
		case <-ctx.Done():
			cancel()
			return out
		}
	}
	return out
}

// probeDockerMirrorSpeed 实测单个镜像站下载当前镜像层的吞吐（字节/秒）。
func probeDockerMirrorSpeed(ctx context.Context, host, repo, tag, arch string) (float64, error) {
	base := dockerMirrorBaseURL(host)
	if base == "" {
		return 0, fmt.Errorf("invalid Docker mirror host %q", host)
	}
	ctx, cancel := context.WithTimeout(ctx, dockerMirrorProbeTimeout)
	defer cancel()
	p := &dockerRegistryProbe{baseURL: base, repo: repo, arch: arch, client: http.DefaultClient}
	manifest, err := p.resolveManifest(ctx, tag)
	if err != nil {
		return 0, err
	}
	layer, ok := dockerx.PickRegistryLayer(manifest)
	if !ok {
		return 0, fmt.Errorf("Docker mirror %s manifest has no usable layer", host)
	}
	return p.sampleLayer(ctx, layer.Digest)
}

// dockerMirrorBaseURL 支持正式镜像站主机名（默认 HTTPS）与测试用带 scheme 的
// 本地 httptest 地址；其余带路径 / 凭据 / 查询的输入拒绝，避免被写成任意 URL。
func dockerMirrorBaseURL(host string) string {
	host = strings.TrimSpace(host)
	if host == "" {
		return ""
	}
	if strings.HasPrefix(host, "https://") || strings.HasPrefix(host, "http://") {
		return strings.TrimRight(host, "/")
	}
	if strings.ContainsAny(host, "/?#@") {
		return ""
	}
	return "https://" + strings.TrimRight(host, "/")
}

func escapeDockerRepository(repo string) string {
	parts := strings.Split(repo, "/")
	for i, part := range parts {
		parts[i] = url.PathEscape(part)
	}
	return strings.Join(parts, "/")
}

// dockerRegistryProbe 是单个镜像站的 Registry v2 测速客户端；镜像是 Docker Hub
// 仓库经镜像站代理，因此仓库路径是 <namespace>/<name>（官方含 library/）。
type dockerRegistryProbe struct {
	baseURL string
	repo    string
	arch    string
	client  *http.Client
	token   string
}

func (p *dockerRegistryProbe) manifestURL(reference string) string {
	return p.baseURL + "/v2/" + escapeDockerRepository(p.repo) + "/manifests/" + url.PathEscape(reference)
}

func (p *dockerRegistryProbe) blobURL(digest string) string {
	return p.baseURL + "/v2/" + escapeDockerRepository(p.repo) + "/blobs/" + url.PathEscape(digest)
}

// resolveManifest 取 tag 对应 manifest；遇到 OCI index / Docker manifest list
// 时选择本机架构的子 manifest 再取一次。最多嵌套 3 层防止异常响应死循环。
func (p *dockerRegistryProbe) resolveManifest(ctx context.Context, tag string) (dockerx.RegistryManifest, error) {
	reference := tag
	for depth := 0; depth < 3; depth++ {
		body, _, err := p.get(ctx, p.manifestURL(reference), dockerRegistryAccept, "", dockerMirrorMaxManifestBytes)
		if err != nil {
			return dockerx.RegistryManifest{}, err
		}
		manifest, err := dockerx.ParseRegistryManifest(body)
		if err != nil {
			return dockerx.RegistryManifest{}, err
		}
		if len(manifest.Layers) > 0 {
			return manifest, nil
		}
		desc, ok := dockerx.PickRegistryManifest(manifest, p.arch)
		if !ok {
			return dockerx.RegistryManifest{}, fmt.Errorf("Docker mirror manifest index has no usable platform")
		}
		reference = desc.Digest
	}
	return dockerx.RegistryManifest{}, fmt.Errorf("Docker mirror manifest nesting exceeds 3 levels")
}

// get 执行一次 GET；镜像站要求 Bearer token 时按 401 挑战换 token 后重试一次
// （缓存 token 失效也会刷新一次）。支持 Registry 307 到 CDN；Authorization 随
// Go http.Client 的跨域重定向规则自动去除，不会把 token 泄漏给 CDN。
func (p *dockerRegistryProbe) get(ctx context.Context, rawURL, accept, rangeHeader string, maxBytes int64) ([]byte, http.Header, error) {
	for attempt := 0; attempt < 2; attempt++ {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
		if err != nil {
			return nil, nil, err
		}
		req.Header.Set("User-Agent", dockerMirrorProbeUserAgent)
		req.Header.Set("Accept-Encoding", "identity")
		if accept != "" {
			req.Header.Set("Accept", accept)
		}
		if rangeHeader != "" {
			req.Header.Set("Range", rangeHeader)
		}
		if p.token != "" {
			req.Header.Set("Authorization", "Bearer "+p.token)
		}
		resp, err := p.client.Do(req)
		if err != nil {
			return nil, nil, err
		}
		if resp.StatusCode == http.StatusUnauthorized && attempt == 0 {
			challenge := resp.Header.Get("Www-Authenticate")
			_ = resp.Body.Close()
			token, terr := p.fetchToken(ctx, challenge)
			if terr != nil {
				return nil, nil, terr
			}
			p.token = token
			continue
		}
		if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusPartialContent {
			_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
			_ = resp.Body.Close()
			return nil, resp.Header, fmt.Errorf("Docker mirror returned HTTP %d", resp.StatusCode)
		}
		body, rerr := io.ReadAll(io.LimitReader(resp.Body, maxBytes))
		_ = resp.Body.Close()
		if rerr != nil {
			return nil, resp.Header, rerr
		}
		return body, resp.Header, nil
	}
	return nil, nil, fmt.Errorf("Docker mirror still rejected the token after refresh")
}

// fetchToken 按 WWW-Authenticate 的 realm / service / scope 换取匿名 pull token。
func (p *dockerRegistryProbe) fetchToken(ctx context.Context, challenge string) (string, error) {
	bearer, ok := dockerx.ParseBearerChallenge(challenge)
	if !ok {
		return "", fmt.Errorf("Docker mirror sent an unsupported auth challenge")
	}
	u, err := url.Parse(bearer.Realm)
	if err != nil || u.Host == "" {
		return "", fmt.Errorf("Docker mirror auth realm is not an HTTP(S) URL")
	}
	// 生产镜像站必须用 HTTPS 换取 token；只有本机回环测试地址允许明文 HTTP。
	loopback := u.Hostname() == "127.0.0.1" || u.Hostname() == "localhost" || u.Hostname() == "::1"
	if u.Scheme != "https" && !(u.Scheme == "http" && loopback) {
		return "", fmt.Errorf("Docker mirror auth realm is not HTTPS")
	}
	q := u.Query()
	if bearer.Service != "" {
		q.Set("service", bearer.Service)
	}
	if bearer.Scope != "" {
		q.Set("scope", bearer.Scope)
	}
	u.RawQuery = q.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", dockerMirrorProbeUserAgent)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Accept-Encoding", "identity")
	resp, err := p.client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("Docker mirror token endpoint returned HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, dockerMirrorMaxTokenBytes))
	if err != nil {
		return "", err
	}
	return dockerx.ParseRegistryToken(body)
}

// sampleLayer 通过 Range 只取层开头最多 256 KiB 来测真实吞吐；镜像忽略 Range
// 返回 200 时也只读样本大小后关闭响应，不下载整个层。若镜像站/网关返回 HTML
// 错误页（部分站点用 200 + HTML 伪装失败）则判定测速失败。
func (p *dockerRegistryProbe) sampleLayer(ctx context.Context, digest string) (float64, error) {
	rangeHeader := fmt.Sprintf("bytes=0-%d", dockerMirrorSampleBytes-1)
	start := time.Now()
	body, header, err := p.get(ctx, p.blobURL(digest), "", rangeHeader, dockerMirrorSampleBytes)
	elapsed := time.Since(start)
	if err != nil {
		return 0, err
	}
	if len(body) == 0 {
		return 0, fmt.Errorf("Docker mirror returned an empty layer sample")
	}
	if strings.Contains(strings.ToLower(header.Get("Content-Type")), "text/html") {
		return 0, fmt.Errorf("Docker mirror returned HTML for a layer blob")
	}
	head := bytes.TrimSpace(body[:min(len(body), 64)])
	lower := strings.ToLower(string(head))
	if strings.HasPrefix(lower, "<!doctype html") || strings.HasPrefix(lower, "<html") {
		return 0, fmt.Errorf("Docker mirror returned HTML for a layer blob")
	}
	if elapsed <= 0 {
		elapsed = time.Nanosecond
	}
	return float64(len(body)) / elapsed.Seconds(), nil
}

// orderDockerMirrorSpeeds 把有吞吐结果的镜像按 BPS 从高到低排序；失败或没有
// 测速结果的镜像按 Mirrors() 原顺序附加在最后，保证它们仍会被尝试。只保留
// Mirrors() 中列出的站点各一次，重复 / 未知结果不会产生重复拉取命令。
func orderDockerMirrorSpeeds(hosts []string, results []dockerMirrorSpeed) []dockerMirrorSpeed {
	byHost := make(map[string]dockerMirrorSpeed, len(results))
	for _, result := range results {
		host := strings.TrimSpace(result.Host)
		if host == "" {
			continue
		}
		if _, exists := byHost[host]; exists {
			continue
		}
		result.Host = host
		byHost[host] = result
	}
	fast := make([]dockerMirrorSpeed, 0, len(hosts))
	failed := make([]dockerMirrorSpeed, 0, len(hosts))
	seen := make(map[string]bool, len(hosts))
	for _, rawHost := range hosts {
		host := strings.TrimSpace(rawHost)
		if host == "" || seen[host] {
			continue
		}
		seen[host] = true
		result, ok := byHost[host]
		if !ok {
			result = dockerMirrorSpeed{Host: host}
		}
		if result.OK && result.BPS > 0 {
			fast = append(fast, result)
		} else {
			result.OK = false
			failed = append(failed, result)
		}
	}
	sort.SliceStable(fast, func(i, j int) bool { return fast[i].BPS > fast[j].BPS })
	return append(fast, failed...)
}

// formatDockerMirrorRate 把字节/秒格式化为紧凑的 KiB/s / MiB/s，写入日志。
func formatDockerMirrorRate(bps float64) string {
	switch {
	case bps >= 1024*1024:
		return fmt.Sprintf("%.1f MiB/s", bps/(1024*1024))
	case bps >= 10*1024:
		return fmt.Sprintf("%.0f KiB/s", bps/1024)
	case bps >= 1024:
		return fmt.Sprintf("%.1f KiB/s", bps/1024)
	default:
		return fmt.Sprintf("%.0f B/s", bps)
	}
}

// logDockerMirrorSpeeds 把测速结果（快→慢）写入本次作业的命令日志，让用户能
// 看到每个镜像站的实测速度以及为何选择某个镜像。lang 由主线程在启动作业前
// 捕获：后台 goroutine 不能读 a.lang 信号，这里只用纯函数 i18n.T 翻译。
func (a *App) logDockerMirrorSpeeds(gen int, speeds []dockerMirrorSpeed, lang i18n.Lang) {
	anyOK := false
	for _, speed := range speeds {
		if speed.OK && speed.BPS > 0 {
			anyOK = true
			break
		}
	}
	if !anyOK {
		a.dockerLogLine(gen, i18n.T(lang, "docker.speed.none"))
		return
	}
	a.dockerLogLine(gen, i18n.T(lang, "docker.speed.ranked"))
	for _, speed := range speeds {
		if speed.OK && speed.BPS > 0 {
			a.dockerLogLine(gen, "  "+i18n.T(lang, "docker.speed.ok", speed.Host, formatDockerMirrorRate(speed.BPS)))
		} else {
			a.dockerLogLine(gen, "  "+i18n.T(lang, "docker.speed.failed", speed.Host))
		}
	}
}
