//go:build !js

package ui

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/lishuangquan1987/tol/internal/platform"
	"github.com/lishuangquan1987/tol/internal/tools/ghx"
)

// ocrDownloadMirrorBases 返回内置 GitHub 前缀镜像；测试替换为本地服务。
var ocrDownloadMirrorBases = ghx.Mirrors

// ocrCapReadCloser 把响应体读取限制在预期大小 + 1 字节，防止不可信镜像无限写入；
// 超过时返回 ErrOCROutputTooLarge，随后由校验（字节数不符）淘汰该候选。
type ocrCapReadCloser struct {
	rc     io.ReadCloser
	remain int64
}

func (c *ocrCapReadCloser) Read(p []byte) (int, error) {
	if c.remain <= 0 {
		return 0, platform.ErrOCROutputTooLarge
	}
	if int64(len(p)) > c.remain {
		p = p[:c.remain]
	}
	n, err := c.rc.Read(p)
	c.remain -= int64(n)
	return n, err
}

func (c *ocrCapReadCloser) Close() error { return c.rc.Close() }

// ocrVerifyError 表示某个下载候选已完整写入但大小 / SHA-256 不匹配；base 用于
// 排除该候选后重试其余镜像。
type ocrVerifyError struct {
	url string
	err error
}

func (e *ocrVerifyError) Error() string { return e.err.Error() }
func (e *ocrVerifyError) Unwrap() error { return e.err }

// downloadVerifiedOCRFile 用与 GitHub 加速相同的「并发请求 + 实际吞吐采样」竞速
// 下载一个固定版本文件：内置镜像前缀包装后的 URL 与官方直连同时参赛，先完成的小
// 文件 / 采样吞吐最高的流胜出；写盘后必须通过 platform.VerifyOCRDownload。
// 某个候选文件损坏 / 大小不对 / SHA-256 不符时删除临时文件并排除该候选重试，
// 全部校验通过才保留 outPath。取消会中止全部请求并清理 .part。
func (a *App) downloadVerifiedOCRFile(ctx context.Context, spec platform.OCRDownload, outPath string, progress func(ghDlProgress)) error {
	urls := make([]string, 0, len(ocrDownloadMirrorBases())+1)
	for _, base := range ocrDownloadMirrorBases() {
		urls = append(urls, base+spec.URL)
	}
	urls = append(urls, spec.URL) // 官方直连兜底
	verify := func(path string) error { return platform.VerifyOCRDownload(path, spec) }
	for len(urls) > 0 {
		err := ghVerifiedRace(ctx, spec.Size, urls, outPath, verify, progress)
		var ve *ocrVerifyError
		if err == nil {
			return nil
		}
		if errors.As(err, &ve) {
			_ = os.Remove(outPath)
			next := make([]string, 0, len(urls)-1)
			dropped := false
			for _, u := range urls {
				if !dropped && u == ve.url {
					dropped = true
					continue
				}
				next = append(next, u)
			}
			if !dropped {
				return err
			}
			urls = next
			continue
		}
		return err
	}
	return errors.New("ocr download: no usable mirror")
}

// ghVerifiedRace 是带完整性校验回调的吞吐竞速下载核心。与 gh_net_race.go 的
// 现有循环同口径：每个候选先读样本（≤512 KiB / ≤1.5 s）测真实吞吐；小文件在
// 采样内读完则先完成者胜出；否则等采样窗口结束选吞吐最高者续传。返回的
// *ocrVerifyError.url 是校验失败的候选 URL，调用方可排除后重试。
func ghVerifiedRace(ctx context.Context, size int64, urls []string, outPath string, verify func(string) error, progress func(ghDlProgress)) error {
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return err
	}
	ctx, cancel := context.WithCancel(ctx)
	var wg sync.WaitGroup
	type ready struct {
		url    string
		stream *ghAssetStream
		err    error
	}
	type sampled struct {
		url    string
		stream *ghAssetStream
		prefix []byte
		bps    float64
		done   bool
	}
	ch := make(chan ready, len(urls))
	samples := make(chan sampled, len(urls))
	cleanup := func() {
		cancel()
		wg.Wait()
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

	client := ghStreamHTTPClient()
	for _, u := range urls {
		wg.Add(1)
		go func(u string) {
			defer wg.Done()
			stream, err := ghOpenStream(ctx, client, u)
			if stream != nil && size > 0 {
				stream.Body = &ocrCapReadCloser{rc: stream.Body, remain: size + 1}
			}
			select {
			case ch <- ready{url: u, stream: stream, err: err}:
			case <-ctx.Done():
				if stream != nil {
					stream.Close()
				}
			}
		}(u)
	}
	sample := func(u string, stream *ghAssetStream) {
		defer wg.Done()
		prefix, n, elapsed, eof, err := ghReadSample(stream, size)
		if err != nil {
			stream.Close()
			select {
			case samples <- sampled{url: u}:
			case <-ctx.Done():
			}
			return
		}
		bps := 0.0
		if elapsed > 0 {
			bps = float64(n) / elapsed.Seconds()
		}
		select {
		case samples <- sampled{url: u, stream: stream, prefix: prefix, bps: bps, done: eof}:
		case <-ctx.Done():
			stream.Close()
		}
	}
	finish := func(u string, prefix []byte, stream *ghAssetStream) error {
		var wrStream *ghAssetStream
		if stream != nil {
			wrStream = stream
		}
		_, werr := ghWritePrefix(prefix, wrStream, outPath, size, progress)
		if stream != nil {
			stream.Close()
		}
		if werr != nil {
			return werr
		}
		if verify != nil {
			if verr := verify(outPath); verr != nil {
				_ = os.Remove(outPath)
				return &ocrVerifyError{url: u, err: verr}
			}
		}
		return nil
	}

	remaining := len(urls)
	pending := 0
	var lastErr error
	var best *sampled
	deadline := time.NewTimer(time.Hour)
	defer deadline.Stop()
loop:
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case r := <-ch:
			remaining--
			if r.err != nil {
				lastErr = r.err
			} else {
				pending++
				wg.Add(1)
				go sample(r.url, r.stream)
				if pending == 1 {
					deadline.Reset(ghSampleWindow + 300*time.Millisecond)
				}
			}
		case sm := <-samples:
			pending--
			if sm.stream == nil {
				continue
			}
			if sm.done {
				err := finish(sm.url, sm.prefix, nil)
				sm.stream.Close()
				if err == nil {
					cancel()
					return nil
				}
				lastErr = err
				var ve *ocrVerifyError
				if errors.As(err, &ve) {
					cancel()
					return err
				}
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
			remaining = 0
		}
		if remaining == 0 && pending == 0 {
			break loop
		}
	}
	if best != nil {
		err := finish(best.url, best.prefix, best.stream)
		if err == nil {
			return nil
		}
		lastErr = err
	}
	if lastErr == nil {
		lastErr = errors.New("ocr download failed")
	}
	return fmt.Errorf("ocr download: %w", lastErr)
}
