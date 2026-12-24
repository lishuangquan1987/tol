//go:build !js

package platform

import (
	"context"
	"net/netip"
	"os/exec"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/lishuangquan1987/tol/internal/tools/netscan"
)

// PingSweepOptions 控制一次存活扫描（ping sweep）。
type PingSweepOptions struct {
	// Timeout 是单个 ping 的等待超时（<=0 取默认 1 秒，上限 5 秒）。
	Timeout time.Duration
	// Workers 是并发 worker 数（<=0 取默认 256，范围 1–1024）。
	Workers int
	// Probe 注入单机探测（测试桩）；nil 时用系统 ping。
	Probe func(ctx context.Context, ip netip.Addr, timeout time.Duration) (time.Duration, bool)
}

const (
	netscanDefaultPingTimeout = time.Second
	netscanMaxPingTimeout     = 5 * time.Second
	netscanDefaultSweepWorks  = 256
	netscanMaxSweepWorkers    = 1024
)

// netscanPingOne 是 PingSweep 的默认单机探测：跑一条系统 ping（变量便于测试替换）。
var netscanPingOne = pingOneHost

// PingSweep 用固定 worker 池并发 ping 一批目标：每目标独立超时，发现一台存活
// 主机就串行回调一次 onHost（内部已串行化，回调里可安全写共享状态），每完成
// 一个目标回调一次 onProgress(scanned, total)。ctx 取消后尽快返回（返回已完成的
// 计数与 context 错误）。PingSweep 阻塞到全部目标处理完或取消，调用方应放在
// 后台 goroutine 里执行。
func PingSweep(ctx context.Context, targets []netip.Addr, opt PingSweepOptions, onHost func(netscan.Host), onProgress func(scanned, total int)) (netscan.SweepStats, error) {
	timeout, workers, probe := normSweepOptions(opt)
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	stats := netscan.SweepStats{Total: len(targets)}
	if len(targets) == 0 {
		return stats, nil
	}
	// 本机地址直接标记为存活（Windows 防火墙默认拦 ICMP，本机 ping 不通自己的
	// 局域网地址；对标 Angry IP Scanner 把自己显示为在线）。
	localAlive := map[netip.Addr]struct{}{}
	for _, a := range netscan.LocalIPv4Addrs() {
		localAlive[a] = struct{}{}
	}
	type sweepResult struct {
		host netscan.Host
		ok   bool
	}
	jobs := make(chan netip.Addr)
	results := make(chan sweepResult)
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for ip := range jobs {
				var rtt time.Duration
				var ok bool
				if _, self := localAlive[ip]; self {
					rtt, ok = 0, true
				} else {
					rtt, ok = probe(ctx, ip, timeout)
				}
				select {
				case results <- sweepResult{host: netscan.Host{IP: ip, RTT: rtt}, ok: ok}:
				case <-ctx.Done():
					return
				}
			}
		}()
	}
	go func() {
		defer close(jobs)
		for _, ip := range targets {
			select {
			case jobs <- ip:
			case <-ctx.Done():
				return
			}
		}
	}()
	go func() {
		wg.Wait()
		close(results)
	}()
	scanned := 0
	for r := range results {
		scanned++
		if r.ok {
			stats.Alive++
			if onHost != nil {
				onHost(r.host)
			}
		}
		if onProgress != nil {
			onProgress(scanned, stats.Total)
		}
	}
	if err := ctx.Err(); err != nil {
		return stats, err
	}
	return stats, nil
}

func normSweepOptions(opt PingSweepOptions) (time.Duration, int, func(context.Context, netip.Addr, time.Duration) (time.Duration, bool)) {
	timeout := opt.Timeout
	if timeout <= 0 {
		timeout = netscanDefaultPingTimeout
	}
	if timeout > netscanMaxPingTimeout {
		timeout = netscanMaxPingTimeout
	}
	workers := opt.Workers
	if workers <= 0 {
		workers = netscanDefaultSweepWorks
	}
	if workers > netscanMaxSweepWorkers {
		workers = netscanMaxSweepWorkers
	}
	probe := opt.Probe
	if probe == nil {
		probe = netscanPingOne
	}
	return timeout, workers, probe
}

// pingOneHost 对单台主机执行一次存活探测：Windows 优先原生 ICMP（不起子进程，
// 企业安全软件下也不会退化），失败回退系统 ping；Linux / macOS 直接系统 ping。
func pingOneHost(ctx context.Context, ip netip.Addr, timeout time.Duration) (time.Duration, bool) {
	timeoutMS := int(timeout / time.Millisecond)
	if timeoutMS < 100 {
		timeoutMS = 100
	}
	if runtime.GOOS == "windows" && ip.Is4() {
		if rtt, alive, err := icmpPing(ip, timeoutMS); err == nil {
			return rtt, alive
		}
		// 原生 ICMP 不可用（DLL 缺失等），回退系统 ping。
	}
	// 子进程整体超时比 ping 自身超时多 500ms 缓冲，避免命令僵死拖住 worker。
	cctx, cancel := context.WithTimeout(ctx, timeout+500*time.Millisecond)
	defer cancel()
	args := pingArgs(runtime.GOOS, ip.String(), timeoutMS)
	cmd := exec.CommandContext(cctx, args[0], args[1:]...)
	configureOCRCommand(cmd)
	start := time.Now()
	out, _ := cmd.CombinedOutput()
	wall := time.Since(start)
	if cctx.Err() != nil {
		return wall, false
	}
	// 退出码不作为存活判定：Windows 对「无法访问目标主机」也可能退出 0，
	// Linux 失败时退出非 0；统一看输出关键词。
	rtt, hasRTT, alive := parsePingOutput(string(out))
	switch {
	case alive && hasRTT:
		return rtt, true
	case alive:
		return wall, true
	default:
		return wall, false
	}
}

// pingArgs 返回在给定平台上对 ip 发一次 ping 的命令与参数（timeoutMS 毫秒）。
// 参数构造是纯字符串函数，任何平台都可编译与测试。
func pingArgs(goos, ip string, timeoutMS int) []string {
	switch goos {
	case "windows":
		return pingArgsWindows(ip, timeoutMS)
	default:
		return pingArgsUnix(goos, ip, timeoutMS)
	}
}

// pingArgsWindows：`ping -n 1 -w <毫秒> <ip>`（-w 为每次回复的等待毫秒数）。
func pingArgsWindows(ip string, timeoutMS int) []string {
	return []string{"ping", "-n", "1", "-w", strconv.Itoa(timeoutMS), ip}
}

// pingArgsUnix：Linux `-W` 单位是秒（向上取整，最小 1 秒）；macOS `-W` 单位是
// 毫秒——这正是 ping 探测要放平台层的原因之一。
func pingArgsUnix(goos, ip string, timeoutMS int) []string {
	if goos == "darwin" {
		return []string{"ping", "-n", "-c", "1", "-W", strconv.Itoa(timeoutMS), ip}
	}
	sec := (timeoutMS + 999) / 1000
	if sec < 1 {
		sec = 1
	}
	return []string{"ping", "-n", "-c", "1", "-W", strconv.Itoa(sec), ip}
}

// netscanPingRTTRe 匹配 ping 回复里的往返耗时：英文 time= / time<，中文 Windows
// 时间= / 时间<，均带 ms 单位（time=0.045 ms、时间=3ms、time<1ms 等）。
var netscanPingRTTRe = regexp.MustCompile(`(?i)(?:time|时间)\s*[=<]\s*([0-9]+(?:\.[0-9]+)?)\s*ms`)

// parsePingOutput 从 ping 输出判定主机是否存活并尽量解析往返耗时。成功回复
// 一定带 TTL=（Windows，任意语言都输出 ASCII 的 TTL=）或 ttl= / time=
// （Linux / macOS），因此不依赖退出码。
func parsePingOutput(out string) (rtt time.Duration, hasRTT bool, alive bool) {
	alive = strings.Contains(out, "TTL=") || strings.Contains(out, "ttl=") || strings.Contains(out, "time=")
	m := netscanPingRTTRe.FindStringSubmatch(out)
	if m == nil {
		return 0, false, alive
	}
	v, err := strconv.ParseFloat(m[1], 64)
	if err != nil || v < 0 {
		return 0, false, alive
	}
	return time.Duration(v * float64(time.Millisecond)), true, alive
}
