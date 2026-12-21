//go:build !js

package ui

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"

	mgo "github.com/egoist/mygo/ui"

	"github.com/lishuangquan1987/tol/internal/i18n"
	"github.com/lishuangquan1987/tol/internal/tools/ghx"
)

// ghAPI 与镜像探测 / 下载共用超时配置。
const (
	ghAPITimeout    = 10 * time.Second
	ghProbeTimeout  = 3 * time.Second
	ghMirrorTimeout = 30 * time.Second // 竞速下载的响应头等待上限（覆盖慢镜像）
	// maxGhAPIResponseBytes 是单个 GitHub API 响应体的总量上限（4 MiB）：按整体
	// 限流读取，防止多行 / 超大 JSON 突破逐行扫描的 4 MiB 单行上限后无界占用内存。
	maxGhAPIResponseBytes = 4 << 20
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

// ghAvatarCache 缓存已下载的头像位图（键 = avatar URL），仅主线程读写。
// 头像 40px 级别，一次搜索约 15 张，内存可忽略。

// ghFetchAvatar 下载并解码头像 URL，返回可渲染的 ImageSource（带会话缓存）。
// 失败返回 nil（调用方显示字母占位头像）。纯网络工作，可在后台调用。
func (a *App) ghFetchAvatar(url string) mgo.ImageSource {
	a.ghAvatarMu.Lock()
	if src, ok := a.ghAvatars[url]; ok {
		a.ghAvatarMu.Unlock()
		return src
	}
	a.ghAvatarMu.Unlock()

	client := &http.Client{Timeout: 5 * time.Second}
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return nil
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 512*1024))
	if err != nil {
		return nil
	}
	src, derr := mgo.DecodeImage(data)
	if derr != nil {
		return nil
	}
	a.ghAvatarMu.Lock()
	a.ghAvatars[url] = src
	a.ghAvatarMu.Unlock()
	return src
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

// downloadViaMirrors 竞速下载附件：向全部镜像候选**同时**发起请求，
// 第一个返回 200 并持续吐出数据的镜像胜出，其余取消；全部失败才报错
// （错误信息含各镜像结局）。下载进度通过 progress 回调汇报百分比。
// outPath 为空时落到系统下载目录、文件名取附件名。
func (a *App) downloadViaMirrors(asset ghx.Asset, fallbacks []string, outPath string, progress func(percent int)) (string, error) {
	if outPath == "" {
		dir, err := os.UserHomeDir()
		if err != nil {
			dir = "."
		}
		outPath = filepath.Join(dir, "Downloads", asset.Name)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return "", err
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	type outcome struct {
		stream *ghAssetStream
		err    error
	}
	ch := make(chan outcome, len(fallbacks))
	// 禁用 client 总超时：Timeout 覆盖整个响应体读取，大文件会被中途掐断。
	// 响应头等待用 ghOpenStream 内的 per-request context 超时控制；
	// 连接是否可用由 ctx（调用方取消）与传输自身控制。
	client := &http.Client{}
	// 竞速阶段：每个镜像只等到「响应头 200 + 开始流式读取」，谁先到谁赢
	for _, base := range fallbacks {
		go func(base string) {
			stream, err := ghOpenStream(ctx, client, base+asset.DownloadURL)
			select {
			case ch <- outcome{stream: stream, err: err}:
			case <-ctx.Done():
				if stream != nil {
					stream.Close()
				}
			}
		}(base)
	}
	var lastErr error
	remaining := len(fallbacks)
	for remaining > 0 {
		select {
		case <-ctx.Done():
			return "", lastErr
		case out := <-ch:
			remaining--
			if out.err != nil {
				lastErr = out.err
				continue
			}
			// 胜者：落盘写文件；失败则关闭它并继续等其它镜像
			path, werr := ghWriteStream(out.stream, outPath, asset.Size, progress)
			if werr == nil {
				cancel() // 其余镜像停止
				return path, nil
			}
			lastErr = werr
		}
	}
	if lastErr == nil {
		lastErr = i18n.E("err.ghx.dl_fail")
	}
	return "", lastErr
}

// ghAssetStream 是一个已就绪的下载流（200 响应体）。
type ghAssetStream struct {
	Body io.ReadCloser
}

// Close 关闭流。
func (s *ghAssetStream) Close() { s.Body.Close() }

// ghOpenStream 发起下载请求并确认 200。响应头等待有独立超时（防止死镜像
// 挂住竞速）；**响应体读取不受该超时限制**——此前用 WithTimeout + defer
// cancel 会在返回后取消 context，把胜出流的响应体读取一起掐断，导致
// 大文件下载必然失败。现改为 timer 竞速：超时只是放弃该镜像，已就绪的
// 响应体只受外层 ctx 与传输错误控制。
func ghOpenStream(ctx context.Context, client *http.Client, url string) (*ghAssetStream, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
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
		// 响应头超时：放弃该镜像（在途连接由 client 内部回收）。
		return nil, fmt.Errorf("response header timeout")
	case res := <-ch:
		if res.err != nil {
			return nil, res.err
		}
		if res.resp.StatusCode != http.StatusOK {
			res.resp.Body.Close()
			return nil, fmt.Errorf("status %d", res.resp.StatusCode)
		}
		return &ghAssetStream{Body: res.resp.Body}, nil
	}
}

// ghWriteStream 把胜出流写到临时文件并原子改名；progress 按已写字节百分比回调。
func ghWriteStream(stream *ghAssetStream, path string, total int64, progress func(percent int)) (string, error) {
	defer stream.Close()
	tmp := path + ".part"
	f, err := os.Create(tmp)
	if err != nil {
		return "", err
	}
	written := int64(0)
	buf := make([]byte, 256*1024)
	lastPct := -1
	for {
		n, rerr := stream.Body.Read(buf)
		if n > 0 {
			if _, werr := f.Write(buf[:n]); werr != nil {
				f.Close()
				os.Remove(tmp)
				return "", werr
			}
			written += int64(n)
			if progress != nil && total > 0 {
				pct := int(written * 100 / total)
				if pct != lastPct {
					lastPct = pct
					progress(pct)
				}
			}
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			f.Close()
			os.Remove(tmp)
			return "", rerr
		}
	}
	if err := f.Close(); err != nil {
		os.Remove(tmp)
		return "", err
	}
	if err := os.Rename(tmp, path); err != nil {
		os.Remove(tmp)
		return "", err
	}
	return path, nil
}
