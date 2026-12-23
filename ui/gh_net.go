//go:build !js

package ui

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"sync"
	"time"

	mgo "github.com/egoist/mygo/ui"

	"github.com/lishuangquan1987/tol/internal/i18n"
	"github.com/lishuangquan1987/tol/internal/tools/ghx"
)

// ghAPI 与镜像探测 / 下载共用超时配置。
const (
	ghAPITimeout   = 10 * time.Second
	ghProbeTimeout = 3 * time.Second
	// maxGhAPIResponseBytes 是单个 GitHub API 响应体的总量上限（4 MiB）：按整体
	// 限流读取，防止多行 / 超大 JSON 突破逐行扫描的 4 MiB 单行上限后无界占用内存。
	maxGhAPIResponseBytes = 4 << 20
)

var (
	// ghMirrorTimeout 是竞速下载的响应头等待上限（覆盖慢镜像）；变量便于测试缩短。
	ghMirrorTimeout = 30 * time.Second
	// ghStreamHTTPClient 供单测注入记录 Body.Close 的 Transport。
	ghStreamHTTPClient = func() *http.Client { return &http.Client{} }
)

// postUI 把 fn 调度到主线程执行（信号只能在主线程写）。后台 goroutine 完成
// 后统一通过它更新信号。参考 mygo Window.Update：主线程执行、批量提交、
// 随后触发重绘。实现在 postui_desktop.go / postui_js.go（build tag 隔离）。

// probeMirrors 并发探测全部内置镜像，返回探测结果（延迟 / 失败）。
// 纯网络工作，可在后台 goroutine 调用；结果写回信号由调用方在主线程完成。
func probeMirrors() []ghx.MirrorProbe {
	mirrors := ghx.Mirrors()
	probes := make([]ghx.MirrorProbe, len(mirrors))
	var wg sync.WaitGroup
	client := &http.Client{Timeout: ghProbeTimeout}
	for i, m := range mirrors {
		wg.Add(1)
		go func(i int, base string) {
			defer wg.Done()
			start := time.Now()
			req, err := http.NewRequest(http.MethodHead, base+"https://github.com/golang/go", nil)
			if err != nil {
				probes[i] = ghx.MirrorProbe{Base: base, MS: -1}
				return
			}
			resp, err := client.Do(req)
			if err != nil {
				probes[i] = ghx.MirrorProbe{Base: base, MS: -1}
				return
			}
			resp.Body.Close()
			if resp.StatusCode < 200 || resp.StatusCode >= 400 {
				probes[i] = ghx.MirrorProbe{Base: base, MS: -1}
				return
			}
			probes[i] = ghx.MirrorProbe{Base: base, MS: int(time.Since(start).Milliseconds())}
		}(i, m)
	}
	wg.Wait()
	return probes
}

// ghFetchAvatar 只查会话缓存；未命中时在后台下载，本次返回 nil（调用方先显示
// 字母占位），完成后回到主线程写入缓存并递增 ghTreeRev 触发重绘。绝不能在视图
// 构建 / 渲染回调里同步发 HTTP 请求，否则慢头像会逐个冻结整个界面。
// 失败也记入已请求集合作为负缓存，避免每次重建都重复请求。
func (a *App) ghFetchAvatar(url string) mgo.ImageSource {
	if url == "" {
		return nil
	}
	a.ghAvatarMu.Lock()
	if a.ghAvatars == nil {
		a.ghAvatars = map[string]mgo.ImageSource{}
	}
	if a.ghAvatarTried == nil {
		a.ghAvatarTried = map[string]bool{}
	}
	if src, ok := a.ghAvatars[url]; ok {
		a.ghAvatarMu.Unlock()
		return src
	}
	if a.ghAvatarTried[url] {
		a.ghAvatarMu.Unlock()
		return nil
	}
	a.ghAvatarTried[url] = true
	a.ghAvatarMu.Unlock()
	go func() {
		data, err := ghDownloadAvatar(url)
		a.postUI(func() {
			if err == nil {
				if src, derr := mgo.DecodeImage(data); derr == nil {
					a.ghAvatarMu.Lock()
					a.ghAvatars[url] = src
					a.ghAvatarMu.Unlock()
				}
			}
			if a.ghTreeRev != nil {
				a.ghTreeRev.Set(a.ghTreeRev.Peek() + 1)
			}
		})
	}()
	return nil
}

// ghDownloadAvatar 在后台 goroutine 下载头像字节（5 秒超时、512 KiB 上限）。
func ghDownloadAvatar(url string) ([]byte, error) {
	client := &http.Client{Timeout: 5 * time.Second}
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("avatar status %d", resp.StatusCode)
	}
	const maxAvatarBytes = 512 << 10
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxAvatarBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxAvatarBytes {
		return nil, fmt.Errorf("avatar exceeds %d bytes", maxAvatarBytes)
	}
	return data, nil
}

// ghAPIGet 通过 GitHub API 取 JSON：**竞速模式**——直连与全部镜像包装地址
// 同时请求，第一个返回 200 的胜出，其余请求被取消；全部失败才报错（错误
// 信息包含各通道结局）。可在后台 goroutine 调用。
func ghAPIGet(url string) ([]byte, error) {
	variants := ghx.APIURLVariants(url)
	type outcome struct {
		body []byte
		err  error
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	ch := make(chan outcome, len(variants))
	client := &http.Client{Timeout: ghAPITimeout}
	for _, u := range variants {
		go func(u string) {
			body, err := ghAPIGetOne(ctx, client, u)
			// 竞速已有胜者后，落后通道的结果直接丢弃
			select {
			case ch <- outcome{body: body, err: err}:
			case <-ctx.Done():
			}
		}(u)
	}
	var lastErr error
	for range variants {
		select {
		case <-ctx.Done():
			return nil, lastErr
		case out := <-ch:
			if out.err == nil {
				cancel() // 通知其余通道停止
				return out.body, nil
			}
			lastErr = out.err
		}
	}
	if lastErr == nil {
		lastErr = i18n.E("err.ghx.api_all_fail")
	}
	return nil, lastErr
}

// ghAPIGetOne 请求单个 API 地址（直连或镜像包装），200 返回响应体；
// 403/429 报限流，其余非 2xx 报状态错误。响应体总量超过 maxGhAPIResponseBytes
// 时报本地化的 err.ghx.api_too_large（多源 / 镜像竞速里该通道按失败处理，其余
// 通道仍可胜出；全部过大时 ghAPIGet 返回该错误）。ctx 取消时中止。
func ghAPIGetOne(ctx context.Context, client *http.Client, url string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusTooManyRequests {
		return nil, i18n.E("err.ghx.api_rate")
	}
	if resp.StatusCode != http.StatusOK {
		return nil, i18n.E("err.ghx.api_status", resp.StatusCode)
	}
	// 读取到 limit+1 字节即可判断是否超限；LimitReader 保证不会把整个超大响应读进内存。
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxGhAPIResponseBytes+1))
	if err != nil {
		return nil, err
	}
	if len(body) > maxGhAPIResponseBytes {
		return nil, i18n.E("err.ghx.api_too_large", maxGhAPIResponseBytes>>20)
	}
	return body, nil
}

// downloadViaMirrors 的竞速采样实现见 gh_net_race.go：按实际吞吐选通道、可取消、
// 进度带实时速度与剩余时间。

// ghAssetStream 是一个已就绪的下载流（200 响应体）。
type ghAssetStream struct {
	Body    io.ReadCloser
	release context.CancelFunc
	once    sync.Once
}

// Close 幂等关闭响应体并释放该请求的上下文；重复关闭（胜出后 cleanup 与
// 写文件结束）安全。
func (s *ghAssetStream) Close() {
	if s == nil {
		return
	}
	s.once.Do(func() {
		if s.Body != nil {
			_ = s.Body.Close()
		}
		if s.release != nil {
			s.release()
		}
	})
}

// ghOpenStream 发起下载请求并确认 200。响应头等待有独立超时（防止死镜像
// 挂住竞速）；**响应体读取不受该超时限制**——此前用 WithTimeout + defer
// cancel 会在返回后取消 context，把胜出流的响应体读取一起掐断，导致
// 大文件下载必然失败。现改为 timer 竞速：超时只是放弃该镜像，已就绪的
// 响应体只受外层 ctx 与传输错误控制。
func ghOpenStream(ctx context.Context, client *http.Client, url string) (*ghAssetStream, error) {
	reqCtx, cancelReq := context.WithCancel(ctx)
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, url, nil)
	if err != nil {
		cancelReq()
		return nil, err
	}
	type headRes struct {
		resp *http.Response
		err  error
	}
	ch := make(chan headRes, 1)
	go func() {
		resp, derr := client.Do(req)
		ch <- headRes{resp: resp, err: derr}
	}()
	timer := time.NewTimer(ghMirrorTimeout)
	defer timer.Stop()
	select {
	case <-timer.C:
		// 响应头超时：取消该请求并等内部 goroutine 返回，回收竞态下已经到达
		// 但尚未被 select 取走的响应体，避免只留一个无人关闭的 Body 在 channel。
		cancelReq()
		res := <-ch
		if res.resp != nil && res.resp.Body != nil {
			res.resp.Body.Close()
		}
		return nil, fmt.Errorf("response header timeout")
	case res := <-ch:
		if res.err != nil {
			cancelReq()
			return nil, res.err
		}
		if res.resp.StatusCode != http.StatusOK {
			res.resp.Body.Close()
			cancelReq()
			return nil, fmt.Errorf("status %d", res.resp.StatusCode)
		}
		return &ghAssetStream{Body: res.resp.Body, release: cancelReq}, nil
	}
}
