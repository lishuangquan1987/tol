//go:build !js

package platform

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"strconv"
	"sync"
	"syscall"
	"time"

	"github.com/lishuangquan1987/tol/internal/tools/netscan"
)

// PortScanOptions 控制一次 TCP 端口扫描。
type PortScanOptions struct {
	// Timeout 是单个端口的拨号超时（<=0 取默认 1.5 秒，上限 5 秒）。
	Timeout time.Duration
	// Workers 是并发 worker 数（<=0 取默认 512，范围 1–2048）。
	Workers int
	// Dial 注入单端口探测（测试桩）；nil 时用 net.Dialer 直接拨号。
	Dial func(ctx context.Context, ip netip.Addr, port uint16, timeout time.Duration) (time.Duration, error)
}

const (
	netscanDefaultPortTimeout = 1500 * time.Millisecond
	netscanMaxPortTimeout     = 5 * time.Second
	netscanDefaultPortWorkers = 512
	netscanMaxPortWorkers     = 2048
)

// netscanDialProbe 是端口扫描的默认探测（变量便于测试替换）。
var netscanDialProbe = defaultDialProbe

// defaultDialProbe 用 TCP 连接探测端口：连接成功立即关闭，返回往返耗时。
func defaultDialProbe(ctx context.Context, ip netip.Addr, port uint16, timeout time.Duration) (time.Duration, error) {
	addr := net.JoinHostPort(ip.String(), strconv.FormatUint(uint64(port), 10))
	start := time.Now()
	d := net.Dialer{Timeout: timeout}
	conn, err := d.DialContext(ctx, "tcp", addr)
	rtt := time.Since(start)
	if err != nil {
		return rtt, err
	}
	_ = conn.Close()
	return rtt, nil
}

// ScanPorts 用固定 worker 池并发拨号一批端口：连接成功 = Open（立即回调
// onPort），连接被拒绝 = Closed（主机可达、无服务监听），超时 / 其余错误 =
// Filtered（通常是被防火墙过滤）。Closed / Filtered 只累计数，逐条回调仅限
// Open，避免全段扫描刷屏。每完成一个端口回调一次 onProgress(scanned, total)。
// ctx 取消后尽快返回（返回已完成计数与 context 错误）。阻塞到全部端口处理完
// 或取消，调用方应放在后台 goroutine 里执行。
func ScanPorts(ctx context.Context, ip netip.Addr, ports []uint16, opt PortScanOptions, onPort func(netscan.Port), onProgress func(scanned, total int)) (netscan.PortStats, error) {
	timeout, workers, dial := normPortOptions(opt)
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	stats := netscan.PortStats{Total: len(ports)}
	if len(ports) == 0 {
		return stats, nil
	}
	type portResult struct {
		port  netscan.Port
		state netscan.PortState
	}
	jobs := make(chan uint16)
	results := make(chan portResult)
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for port := range jobs {
				rtt, err := dial(ctx, ip, port, timeout)
				state := classifyPortResult(err)
				select {
				case results <- portResult{
					port:  netscan.Port{Port: port, RTT: rtt},
					state: state,
				}:
				case <-ctx.Done():
					return
				}
			}
		}()
	}
	go func() {
		defer close(jobs)
		for _, port := range ports {
			select {
			case jobs <- port:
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
		switch r.state {
		case netscan.StateOpen:
			stats.Open++
			if onPort != nil {
				p := r.port
				p.State = netscan.StateOpen
				onPort(p)
			}
		case netscan.StateClosed:
			stats.Closed++
		default:
			stats.Filtered++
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

// classifyPortResult 把拨号结果映射成端口状态：成功 = Open；连接被拒绝 =
// Closed（对端明确回了 RST，说明主机可达）；超时 / 其余错误 = Filtered。
func classifyPortResult(err error) netscan.PortState {
	switch {
	case err == nil:
		return netscan.StateOpen
	case errors.Is(err, syscall.ECONNREFUSED):
		return netscan.StateClosed
	default:
		return netscan.StateFiltered
	}
}

func normPortOptions(opt PortScanOptions) (time.Duration, int, func(context.Context, netip.Addr, uint16, time.Duration) (time.Duration, error)) {
	timeout := opt.Timeout
	if timeout <= 0 {
		timeout = netscanDefaultPortTimeout
	}
	if timeout > netscanMaxPortTimeout {
		timeout = netscanMaxPortTimeout
	}
	workers := opt.Workers
	if workers <= 0 {
		workers = netscanDefaultPortWorkers
	}
	if workers > netscanMaxPortWorkers {
		workers = netscanMaxPortWorkers
	}
	dial := opt.Dial
	if dial == nil {
		dial = netscanDialProbe
	}
	return timeout, workers, dial
}
