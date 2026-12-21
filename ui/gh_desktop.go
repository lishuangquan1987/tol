//go:build !js

package ui

import (
	"bufio"
	"fmt"
	"io"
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

// ghSpeedResult 是一次镜像测速的结构化结果（不携带本地化文案）。
type ghSpeedResult struct {
	Name   string
	MS     int
	Failed bool
}

// ghSpeedProbe / ghHostsProbe 是测速与 hosts 拉取的网络入口；默认走真实网络，
// 测试可替换为桩以确定性覆盖后台执行、语言切换与回调顺序。
var (
	ghSpeedProbe = probeGhMirrorSpeeds
	ghHostsProbe = fetchGhHosts
)

// probeGhMirrorSpeeds 并发对内置镜像发 HEAD 请求，返回每个镜像的延迟 / 失败结果。
// 非 2xx 视为失败，防止僵尸镜像被推荐为最快。纯网络工作，可在后台 goroutine 调用。
func probeGhMirrorSpeeds() []ghSpeedResult {
	mirrors := ghx.Mirrors()
	results := make([]ghSpeedResult, len(mirrors))
	var wg sync.WaitGroup
	client := &http.Client{Timeout: speedTimeout}
	for i, m := range mirrors {
		wg.Add(1)
		go func(i int, m string) {
			defer wg.Done()
			start := time.Now()
			req, err := http.NewRequest(http.MethodHead, m+"https://github.com/golang/go", nil)
			if err != nil {
				results[i] = ghSpeedResult{Name: m, Failed: true}
				return
			}
			resp, err := client.Do(req)
			if err != nil {
				results[i] = ghSpeedResult{Name: m, Failed: true}
				return
			}
			resp.Body.Close()
			if resp.StatusCode < 200 || resp.StatusCode >= 400 {
				results[i] = ghSpeedResult{Name: m, Failed: true}
				return
			}
			results[i] = ghSpeedResult{Name: m, MS: int(time.Since(start).Milliseconds())}
		}(i, m)
	}
	wg.Wait()
	return results
}

// fetchGhHosts 拉取社区 hosts 内容（多源回退）：返回来源名与只保留 GitHub 相关
// 条目的行列表。纯网络 / 解析工作，不生成任何本地化文案。
func fetchGhHosts() (source string, kept []string, ok bool) {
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
		return "", nil, false
	}
	sc := bufio.NewScanner(strings.NewReader(content))
	sc.Buffer(make([]byte, 64*1024), 1<<20)
	for sc.Scan() {
		line := sc.Text()
		if strings.HasPrefix(line, "#") || line == "" || strings.Contains(line, "github") || strings.Contains(line, "githubusercontent") {
			kept = append(kept, line)
		}
	}
	return srcName, kept, true
}

// runGhSpeed 并发对内置镜像发 HEAD 请求测速（桌面端专属）。后台只计算结构化
// 结果；单一 postUI 回到主线程后按当前语言渲染输出 / 错误并解除运行态，避免
// 「先停 running、后写输出」的空白窗口以及切换语言后仍显示旧语言的问题。
func (a *App) runGhSpeed() {
	if a.ghSpeedRunning.Peek() {
		return
	}
	a.ghSpeedRunning.Set(true)
	a.ghRunning.Set(true)
	a.ghSpeedErr.Set("")
	a.ghSpeedOut.Set("")
	a.ghSpeedErrRaw = nil
	a.ghSpeedReady = false
	a.ghSpeedResults = nil
	go func() {
		results := ghSpeedProbe()
		// 失败垫底、可用按延迟升序、同延迟按名称稳定排序。
		sort.SliceStable(results, func(i, j int) bool {
			if results[i].Failed != results[j].Failed {
				return !results[i].Failed
			}
			if results[i].MS != results[j].MS {
				return results[i].MS < results[j].MS
			}
			return results[i].Name < results[j].Name
		})
		a.postUI(func() {
			best := ""
			for _, r := range results {
				if !r.Failed {
					best = r.Name
					break
				}
			}
			a.ghSpeedResults = results
			if best == "" {
				a.ghSpeedReady = false
				a.ghSpeedErrRaw = i18n.E("err.ghx.speed_all_fail")
			} else {
				a.ghSpeedReady = true
				a.ghSpeedErrRaw = nil
			}
			a.renderGhSpeed()
			a.ghSpeedRunning.Set(false)
			a.ghRunning.Set(a.ghSpeedRunning.Peek() || a.ghHostsRunning.Peek())
		})
	}()
}

// renderGhSpeed 按当前界面语言重建测速输出 / 错误（完成后与语言切换时调用）。
func (a *App) renderGhSpeed() {
	if a.ghSpeedErrRaw != nil {
		a.ghSpeedOut.Set("")
		a.ghSpeedErr.Set(a.errText(a.ghSpeedErrRaw))
		return
	}
	if !a.ghSpeedReady {
		return
	}
	var b strings.Builder
	best := ""
	for _, r := range a.ghSpeedResults {
		if r.Failed {
			b.WriteString(a.t("gh.speed_fail", r.Name) + "\n")
			continue
		}
		b.WriteString(a.t("gh.speed_line", r.Name, r.MS) + "\n")
		if best == "" {
			best = r.Name
		}
	}
	if best == "" {
		a.ghSpeedOut.Set("")
		return
	}
	b.WriteString("\n" + a.t("gh.speed_best", best) + "\n")
	b.WriteString(a.t("gh.speed_hint"))
	a.ghSpeedErr.Set("")
	a.ghSpeedOut.Set(strings.TrimRight(b.String(), "\n"))
}

// runGhHosts 拉取社区 hosts 内容（多源回退，桌面端专属），后台执行。与测速相同，
// 后台只收集结构化数据，由主线程单一回调按当前语言渲染并解除运行态。
func (a *App) runGhHosts() {
	if a.ghHostsRunning.Peek() {
		return
	}
	a.ghHostsRunning.Set(true)
	a.ghRunning.Set(true)
	a.ghHostsErr.Set("")
	a.ghHostsOut.Set("")
	a.ghHostsErrRaw = nil
	a.ghHostsReady = false
	a.ghHostsSource = ""
	a.ghHostsLines = nil
	go func() {
		srcName, kept, ok := ghHostsProbe()
		a.postUI(func() {
			if !ok {
				a.ghHostsReady = false
				a.ghHostsErrRaw = i18n.E("err.ghx.hosts_fetch_fail")
			} else {
				a.ghHostsReady = true
				a.ghHostsSource = srcName
				a.ghHostsLines = kept
				a.ghHostsErrRaw = nil
			}
			a.renderGhHosts()
			a.ghHostsRunning.Set(false)
			a.ghRunning.Set(a.ghSpeedRunning.Peek() || a.ghHostsRunning.Peek())
		})
	}()
}

// renderGhHosts 按当前界面语言重建 hosts 输出 / 错误。
func (a *App) renderGhHosts() {
	if a.ghHostsErrRaw != nil {
		a.ghHostsOut.Set("")
		a.ghHostsErr.Set(a.errText(a.ghHostsErrRaw))
		return
	}
	if !a.ghHostsReady {
		return
	}
	out := a.t("gh.hosts_source", a.ghHostsSource) + "\n\n" + strings.Join(a.ghHostsLines, "\n")
	a.ghHostsErr.Set("")
	a.ghHostsOut.Set(out)
}

// refreshGhActionTexts 在语言切换后按当前语言重建测速 / hosts 的输出与错误。
func (a *App) refreshGhActionTexts() {
	a.renderGhSpeed()
	a.renderGhHosts()
}

const maxGhResponseBytes = 1 << 20

// httpGetBody 读取 URL 响应体（总字节上限 1 MiB；不是仅单行上限）。
func httpGetBody(client *http.Client, url string) (string, error) {
	resp, err := client.Get(url)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("status %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxGhResponseBytes+1))
	if err != nil {
		return "", err
	}
	if len(data) > maxGhResponseBytes {
		return "", fmt.Errorf("response exceeds %d bytes", maxGhResponseBytes)
	}
	return string(data), nil
}
