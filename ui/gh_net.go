//go:build !js

package ui

import (
	"bufio"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/lishuangquan1987/tol/internal/i18n"
	"github.com/lishuangquan1987/tol/internal/tools/ghx"
)

// ghAPI 与镜像探测 / 下载共用超时配置。
const (
	ghAPITimeout    = 10 * time.Second
	ghProbeTimeout  = 3 * time.Second
	ghMirrorTimeout = 15 * time.Second // 单镜像下载响应头等待上限
)

// probeMirrors 并发探测全部内置镜像，返回探测结果（延迟 / 失败）。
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

// ghAPIGet 通过 GitHub API（api.github.com，国内一般可直连）取 JSON。
func ghAPIGet(url string) ([]byte, error) {
	client := &http.Client{Timeout: ghAPITimeout}
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	// API 未认证限流较低，带上可接受的 UA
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
	var buf strings.Builder
	sc := bufio.NewScanner(resp.Body)
	sc.Buffer(make([]byte, 64*1024), 4<<20)
	for sc.Scan() {
		buf.WriteString(sc.Text())
		buf.WriteString("\n")
	}
	return []byte(buf.String()), sc.Err()
}

// downloadViaMirrors 按镜像优先级顺序下载附件（自动后台切换）：
// 逐个镜像尝试，当前镜像失败（网络错误 / 超时 / 非 2xx）自动换下一个；
// 任一镜像成功即落盘并返回保存路径。下载过程通过 progress 回调汇报百分比。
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
	var lastErr error
	for _, base := range fallbacks {
		path, err := ghDownloadOne(base+asset.DownloadURL, outPath, asset.Size, progress)
		if err == nil {
			return path, nil
		}
		lastErr = err
	}
	if lastErr == nil {
		lastErr = i18n.E("err.ghx.dl_fail")
	}
	return "", lastErr
}

// ghDownloadOne 从单个 URL 下载到 path（写临时文件，成功后改名）。
func ghDownloadOne(url, path string, total int64, progress func(percent int)) (string, error) {
	client := &http.Client{Timeout: ghMirrorTimeout}
	resp, err := client.Get(url)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("status %d", resp.StatusCode)
	}
	tmp := path + ".part"
	f, err := os.Create(tmp)
	if err != nil {
		return "", err
	}
	written := int64(0)
	buf := make([]byte, 256*1024)
	lastPct := -1
	for {
		n, rerr := resp.Body.Read(buf)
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

// ensureProbes 返回缓存的镜像探测结果；缓存为空时同步探测一次。
func (a *App) ensureProbes() []ghx.MirrorProbe {
	if len(a.ghProbes) == 0 {
		a.ghProbes = probeMirrors()
	}
	return a.ghProbes
}
