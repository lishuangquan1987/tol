//go:build !js

package ui

import (
	"bufio"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/lishuangquan1987/tol/internal/i18n"
	"github.com/lishuangquan1987/tol/internal/tools/ghx"
)

// speedTimeout / hostsTimeout 是测速与 hosts 拉取的单请求上限。
const (
	speedTimeout = 3 * time.Second
	hostsTimeout = 5 * time.Second
)

// runGhSpeed 并发对内置镜像发 HEAD 请求，按延迟排序输出（桌面端专属）。
// 后台执行避免冻结 UI；非 2xx 视为失败，防止僵尸镜像被推荐为最快。
func (a *App) runGhSpeed() {
	if a.ghRunning.Peek() {
		return
	}
	a.ghRunning.Set(true)
	a.ghSpeedErr.Set("")
	a.ghSpeedOut.Set("")
	lang := a.lang.Peek()
	tr := func(key string, args ...any) string { return i18n.T(lang, key, args...) }
	mirrors := ghx.Mirrors()
	type result struct {
		name string
		ms   int
		err  bool
	}
	results := make([]result, len(mirrors))
	var wg sync.WaitGroup
	client := &http.Client{Timeout: speedTimeout}
	for i, m := range mirrors {
		wg.Add(1)
		go func(i int, m string) {
			defer wg.Done()
			start := time.Now()
			req, err := http.NewRequest(http.MethodHead, m+"https://github.com/golang/go", nil)
			if err != nil {
				results[i] = result{name: m, err: true}
				return
			}
			resp, err := client.Do(req)
			if err != nil {
				results[i] = result{name: m, err: true}
				return
			}
			resp.Body.Close()
			if resp.StatusCode < 200 || resp.StatusCode >= 400 {
				results[i] = result{name: m, err: true}
				return
			}
			results[i] = result{name: m, ms: int(time.Since(start).Milliseconds())}
		}(i, m)
	}
	// 信号只能在主线程写：探测在后台并发，完成后经 postUI 回主线程渲染。
	go func() {
		wg.Wait()
		a.postUI(func() { a.ghRunning.Set(false) })

		sort.Slice(results, func(i, j int) bool {
			if results[i].err != results[j].err {
				return !results[i].err
			}
			if results[i].ms != results[j].ms {
				return results[i].ms < results[j].ms
			}
			return results[i].name < results[j].name
		})
		var b strings.Builder
		best := ""
		for _, r := range results {
			if r.err {
				fmt.Fprintf(&b, tr("gh.speed_fail")+"\n", r.name)
				continue
			}
			fmt.Fprintf(&b, tr("gh.speed_line")+"\n", r.name, r.ms)
			if best == "" {
				best = r.name
			}
		}
		a.postUI(func() {
			if best != "" {
				fmt.Fprintf(&b, "\n%s\n", fmt.Sprintf(tr("gh.speed_best"), best))
				b.WriteString(tr("gh.speed_hint") + "\n")
				a.ghSpeedOut.Set(strings.TrimRight(b.String(), "\n"))
			} else {
				a.ghSpeedErr.Set(tr("err.ghx.speed_all_fail"))
			}
		})
	}()
}

// runGhHosts 拉取社区 hosts 内容（多源回退，桌面端专属），后台执行。
func (a *App) runGhHosts() {
	if a.ghRunning.Peek() {
		return
	}
	a.ghRunning.Set(true)
	a.ghHostsErr.Set("")
	a.ghHostsOut.Set("")
	lang := a.lang.Peek()
	go func() {
		client := &http.Client{Timeout: hostsTimeout}
		var content, srcName string
		for _, src := range ghx.HostsSources() {
			body, err := httpGetBody(client, src.Via)
			if err == nil && strings.TrimSpace(body) != "" {
				content, srcName = body, src.Name
				break
			}
		}
		if content == "" {
			a.postUI(func() {
				a.ghRunning.Set(false)
				a.ghHostsErr.Set(i18n.T(lang, "err.ghx.hosts_fetch_fail"))
			})
			return
		}
		// 只保留 GitHub 相关条目，减少无关内容
		var kept []string
		sc := bufio.NewScanner(strings.NewReader(content))
		sc.Buffer(make([]byte, 64*1024), 1<<20)
		for sc.Scan() {
			line := sc.Text()
			if strings.HasPrefix(line, "#") || line == "" || strings.Contains(line, "github") || strings.Contains(line, "githubusercontent") {
				kept = append(kept, line)
			}
		}
		out := i18n.T(lang, "gh.hosts_source", srcName) + "\n\n" + strings.Join(kept, "\n")
		a.postUI(func() {
			a.ghRunning.Set(false)
			a.ghHostsOut.Set(out)
		})
	}()
}

// httpGetBody 读取 URL 响应体（上限 1 MiB）。
func httpGetBody(client *http.Client, url string) (string, error) {
	resp, err := client.Get(url)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("status %d", resp.StatusCode)
	}
	var b strings.Builder
	sc := bufio.NewScanner(resp.Body)
	sc.Buffer(make([]byte, 64*1024), 1<<20)
	for sc.Scan() {
		b.WriteString(sc.Text())
		b.WriteString("\n")
	}
	return b.String(), sc.Err()
}
