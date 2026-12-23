//go:build !js

package ui

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/lishuangquan1987/tol/internal/i18n"
	"github.com/lishuangquan1987/tol/internal/tools/ghx"
)

// ghDlProgress 是一次下载进度：百分比、最近约 2 秒的平均速度（字节 / 秒）与预计剩余
// 秒数（速度未知或为 0 时 ETASeconds < 0）。
type ghDlProgress struct {
	Percent    int
	BPS        float64
	ETASeconds int
}

// 竞速采样参数：每个通道最多读这么多字节、最多等这么久来判断吞吐；文件比采样上限
// 还小时不需要比速度，谁先下完谁赢。
const (
	ghSampleBytes  = 512 * 1024
	ghSampleWindow = 1500 * time.Millisecond
)

// downloadViaMirrors 是旧签名（无取消、只报百分比）的兼容入口，供既有测试与 Web 桩使用。
func (a *App) downloadViaMirrors(asset ghx.Asset, fallbacks []string, outPath string, progress func(percent int)) (string, error) {
	return a.downloadViaMirrorsCtx(context.Background(), asset, fallbacks, outPath, func(p ghDlProgress) {
		if progress != nil {
			progress(p.Percent)
		}
	})
}

// downloadViaMirrorsCtx 竞速下载附件：向全部镜像候选**同时**发起请求，每个返回 200 的
// 通道先读一段样本（≤ ghSampleBytes、≤ ghSampleWindow）测出实际吞吐，**吞吐最高的通道
// 胜出**并继续下载（样本段直接写入文件，不浪费），其余通道关闭。此前「谁先返回响应头
// 谁赢」会让握手快但吞吐差的镜像拖慢整个下载。小文件（采样期内读完）谁先下完谁赢；
// 全部失败才报错。ctx 取消（用户点「取消」/ 新搜索）会中止全部请求并删除未完成的
// .part 文件。outPath 为空时落到系统下载目录、文件名取附件名。
func (a *App) downloadViaMirrorsCtx(ctx context.Context, asset ghx.Asset, fallbacks []string, outPath string, progress func(ghDlProgress)) (string, error) {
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

	ctx, cancel := context.WithCancel(ctx)
	var wg sync.WaitGroup
	// ready 是一个已返回 200（或失败）的通道；sampled 是它读完样本后的吞吐。
	type ready struct {
		stream *ghAssetStream
		err    error
	}
	type sampled struct {
		stream *ghAssetStream
		prefix []byte
		bps    float64
		done   bool // 采样期间已读到 EOF：小文件整段都在 prefix 里
	}
	ch := make(chan ready, len(fallbacks))
	samples := make(chan sampled, len(fallbacks))
	cleanup := func() {
		cancel()
		wg.Wait()
		// 取消时有的 goroutine 可能已把流写入 channel（send 与 ctx.Done 同时就绪时
		// select 随机选发送）。统一回收未被消费的响应体，保证每次竞速只保留胜出流。
		for {
			select {
			case r := <-ch:
				if r.stream != nil {
					r.stream.Close()
				}
			case sm := <-samples:
				if sm.stream != nil {
					sm.stream.Close()
				}
			default:
				return
			}
		}
	}
	defer cleanup()
	// 禁用 client 总超时：Timeout 覆盖整个响应体读取，大文件会被中途掐断。
	// 响应头等待用 ghOpenStream 内的 per-request context 超时控制。
	client := ghStreamHTTPClient()
	// 第一阶段：每个镜像等到「响应头 200」，就绪的交给采样 goroutine 测吞吐。
	for _, base := range fallbacks {
		wg.Add(1)
		go func(base string) {
			defer wg.Done()
			stream, err := ghOpenStream(ctx, client, base+asset.DownloadURL)
			select {
			case ch <- ready{stream: stream, err: err}:
			case <-ctx.Done():
				if stream != nil {
					stream.Close()
				}
			}
		}(base)
	}
	sample := func(stream *ghAssetStream) {
		defer wg.Done()
		prefix, n, elapsed, eof, err := ghReadSample(stream, asset.Size)
		if err != nil {
			stream.Close()
			select {
			case samples <- sampled{}:
			case <-ctx.Done():
			}
			return
		}
		bps := 0.0
		if elapsed > 0 {
			bps = float64(n) / elapsed.Seconds()
		}
		select {
		case samples <- sampled{stream: stream, prefix: prefix, bps: bps, done: eof}:
		case <-ctx.Done():
			stream.Close()
		}
	}
	// 第二阶段：收集样本。小文件（采样期内读完）谁先下完谁赢；否则等所有就绪通道都
	// 交出样本（或采样窗口过去）后选吞吐最高的。
	var lastErr error
	remaining := len(fallbacks)
	pending := 0 // 已就绪、正在采样的通道数
	var best *sampled
	deadline := time.NewTimer(time.Hour)
	defer deadline.Stop()
loop:
	for {
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case r := <-ch:
			remaining--
			if r.err != nil {
				lastErr = r.err
			} else {
				pending++
				wg.Add(1)
				go sample(r.stream)
				if pending == 1 {
					// 第一个通道就绪后给其它通道最多一个采样窗口的时间交样本。
					deadline.Reset(ghSampleWindow + 300*time.Millisecond)
				}
			}
		case sm := <-samples:
			pending--
			if sm.stream == nil {
				continue
			}
			if sm.done {
				path, werr := ghWritePrefix(sm.prefix, nil, outPath, asset.Size, progress)
				sm.stream.Close()
				if werr == nil {
					cancel()
					return path, nil
				}
				lastErr = werr
				continue
			}
			if best == nil || sm.bps > best.bps {
				if best != nil {
					best.stream.Close()
				}
				b := sm
				best = &b
			} else {
				sm.stream.Close()
			}
		case <-deadline.C:
			// 采样窗口过去：不再等还没就绪的通道，用已有样本里最快的。
			remaining = 0
		}
		if remaining == 0 && pending == 0 {
			break loop
		}
	}
	if best != nil {
		path, werr := ghWritePrefix(best.prefix, best.stream, outPath, asset.Size, progress)
		best.stream.Close()
		if werr == nil {
			cancel()
			return path, nil
		}
		lastErr = werr
	}
	if lastErr == nil {
		lastErr = i18n.E("err.ghx.dl_fail")
	}
	return "", lastErr
}

// ghReadSample 从流里读一段样本：最多 limit 字节或 window 时长；返回读到的内容、
// 有效读取耗时（从首字节起算，不含握手等待）、是否已到 EOF。文件总大小不超过采样
// 上限时直接读到 EOF（小文件不需要比速度）。
func ghReadSample(stream *ghAssetStream, total int64) (prefix []byte, n int64, elapsed time.Duration, eof bool, err error) {
	limit := int64(ghSampleBytes)
	if total > 0 && total <= limit {
		limit = total
	}
	buf := make([]byte, 64*1024)
	prefix = make([]byte, 0, limit)
	var started time.Time
	deadline := time.Time{}
	for int64(len(prefix)) < limit {
		if !started.IsZero() && time.Now().After(deadline) {
			break
		}
		rn, rerr := stream.Body.Read(buf)
		if rn > 0 {
			if started.IsZero() {
				started = time.Now()
				deadline = started.Add(ghSampleWindow)
			}
			prefix = append(prefix, buf[:rn]...)
			n += int64(rn)
		}
		if rerr == io.EOF {
			eof = true
			break
		}
		if rerr != nil {
			return nil, 0, 0, false, rerr
		}
	}
	if !started.IsZero() {
		elapsed = time.Since(started)
	}
	return prefix, n, elapsed, eof, nil
}

// ghWritePrefix 把采样段（可能为空）与后续流写到临时文件并原子改名；progress 收到
// 百分比、最近约 2 秒的滑动速度与预计剩余时间。stream 为 nil 表示内容已全部在 prefix 里。
func ghWritePrefix(prefix []byte, stream *ghAssetStream, path string, total int64, progress func(ghDlProgress)) (string, error) {
	if stream != nil {
		defer stream.Close()
	}
	tmp := path + ".part"
	f, err := os.Create(tmp)
	if err != nil {
		return "", err
	}
	fail := func(err error) (string, error) {
		_ = f.Close()
		os.Remove(tmp)
		return "", err
	}
	type mark struct {
		at    time.Time
		total int64
	}
	written := int64(0)
	var window []mark
	write := func(p []byte) error {
		if len(p) == 0 {
			return nil
		}
		if _, werr := f.Write(p); werr != nil {
			return werr
		}
		written += int64(len(p))
		now := time.Now()
		window = append(window, mark{at: now, total: written})
		for len(window) > 2 && now.Sub(window[0].at) > 2*time.Second {
			window = window[1:]
		}
		if progress != nil && total > 0 {
			bps := 0.0
			if len(window) > 1 {
				dt := window[len(window)-1].at.Sub(window[0].at).Seconds()
				if dt > 0.2 {
					bps = float64(window[len(window)-1].total-window[0].total) / dt
				}
			}
			eta := -1
			if bps > 0 {
				eta = int(float64(total-written) / bps)
			}
			progress(ghDlProgress{Percent: int(written * 100 / total), BPS: bps, ETASeconds: eta})
		}
		return nil
	}
	if err := write(prefix); err != nil {
		return fail(err)
	}
	if stream != nil {
		buf := make([]byte, 256*1024)
		for {
			rn, rerr := stream.Body.Read(buf)
			if rn > 0 {
				if err := write(buf[:rn]); err != nil {
					return fail(err)
				}
			}
			if rerr == io.EOF {
				break
			}
			if rerr != nil {
				return fail(rerr) // 含 ctx 取消：删除 .part
			}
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
