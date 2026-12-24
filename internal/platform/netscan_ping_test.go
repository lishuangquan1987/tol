//go:build !js

package platform

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/lishuangquan1987/tol/internal/tools/netscan"
)

func ipOf(t *testing.T, s string) netip.Addr {
	t.Helper()
	a, err := netip.ParseAddr(s)
	if err != nil {
		t.Fatalf("bad ip %q: %v", s, err)
	}
	return a
}

func TestPingArgsTable(t *testing.T) {
	cases := []struct {
		goos      string
		ip        string
		timeoutMS int
		want      string
	}{
		{"windows", "192.168.1.1", 1000, "ping -n 1 -w 1000 192.168.1.1"},
		{"windows", "::1", 500, "ping -n 1 -w 500 ::1"},
		{"linux", "192.168.1.1", 1000, "ping -n -c 1 -W 1 192.168.1.1"},
		{"linux", "192.168.1.1", 100, "ping -n -c 1 -W 1 192.168.1.1"},
		{"darwin", "192.168.1.1", 1000, "ping -n -c 1 -W 1000 192.168.1.1"},
		{"darwin", "192.168.1.1", 80, "ping -n -c 1 -W 80 192.168.1.1"},
	}
	for _, c := range cases {
		got := strings.Join(pingArgs(c.goos, c.ip, c.timeoutMS), " ")
		if got != c.want {
			t.Errorf("pingArgs(%s, %s, %d) = %q, want %q", c.goos, c.ip, c.timeoutMS, got, c.want)
		}
	}
}

func TestParsePingOutputTable(t *testing.T) {
	cases := []struct {
		name   string
		out    string
		alive  bool
		hasRTT bool
		minRTT time.Duration
		maxRTT time.Duration
	}{
		{"windows-en", "Reply from 192.168.1.1: bytes=32 time=12ms TTL=64", true, true, 12 * time.Millisecond, 12 * time.Millisecond},
		{"windows-en-sub", "Reply from 127.0.0.1: bytes=32 time<1ms TTL=128", true, true, 0, time.Millisecond},
		{"windows-zh", "来自 192.168.1.1 的回复: 字节=32 时间=3ms TTL=64", true, true, 3 * time.Millisecond, 3 * time.Millisecond},
		{"windows-zh-sub", "来自 127.0.0.1 的回复: 字节=32 时间<1ms TTL=128", true, true, 0, time.Millisecond},
		{"windows-unreachable-zh", "来自 192.168.1.2 的回复: 无法访问目标主机。", false, false, 0, 0},
		{"windows-unreachable-en", "Reply from 192.168.1.2: Destination host unreachable.", false, false, 0, 0},
		{"windows-timeout", "Request timed out.", false, false, 0, 0},
		{"linux", "64 bytes from 192.168.1.1: icmp_seq=1 ttl=64 time=0.045 ms", true, true, 45 * time.Microsecond, 1 * time.Millisecond},
		{"linux-unreachable", "From 192.168.1.2 icmp_seq=1 Destination Host Unreachable", false, false, 0, 0},
		{"linux-loss", "\n--- 192.168.1.99 ping statistics ---\n1 packets transmitted, 0 received, 100% packet loss, time 0ms\n", false, false, 0, 0},
		{"macos", "64 bytes from 192.168.1.1: icmp_seq=0 ttl=64 time=1.234 ms", true, true, 1 * time.Millisecond, 2 * time.Millisecond},
		{"macos-timeout", "Request timeout for icmp_seq 0", false, false, 0, 0},
	}
	for _, c := range cases {
		rtt, hasRTT, alive := parsePingOutput(c.out)
		if alive != c.alive {
			t.Errorf("%s: alive = %v, want %v", c.name, alive, c.alive)
		}
		if hasRTT != c.hasRTT {
			t.Errorf("%s: hasRTT = %v, want %v", c.name, hasRTT, c.hasRTT)
		}
		if c.hasRTT && (rtt < c.minRTT || rtt > c.maxRTT) {
			t.Errorf("%s: rtt = %v, want in [%v, %v]", c.name, rtt, c.minRTT, c.maxRTT)
		}
	}
}

func TestPingSweepConcurrencyProgressAndResults(t *testing.T) {
	const (
		total   = 32
		workers = 8
	)
	var cur, max int32
	var mu sync.Mutex
	probe := func(ctx context.Context, ip netip.Addr, timeout time.Duration) (time.Duration, bool) {
		n := atomic.AddInt32(&cur, 1)
		mu.Lock()
		if n > max {
			max = n
		}
		mu.Unlock()
		time.Sleep(20 * time.Millisecond)
		atomic.AddInt32(&cur, -1)
		return 20 * time.Millisecond, true
	}
	var aliveIPs []string
	var mu2 sync.Mutex
	hosts := make([]netip.Addr, 0, total)
	for i := 0; i < total; i++ {
		// TEST-NET-1 地址（非本机），probe 桩不会真正联网。
		hosts = append(hosts, ipOf(t, fmt.Sprintf("192.0.2.%d", i+1)))
	}
	progressCalls := 0
	var progressMu sync.Mutex
	lastScanned, lastTotal := 0, 0
	stats, err := PingSweep(context.Background(), hosts, PingSweepOptions{Workers: workers, Probe: probe},
		func(h netscan.Host) {
			mu2.Lock()
			aliveIPs = append(aliveIPs, h.IP.String())
			mu2.Unlock()
		},
		func(scanned, total int) {
			progressMu.Lock()
			progressCalls++
			lastScanned, lastTotal = scanned, total
			progressMu.Unlock()
		})
	if err != nil {
		t.Fatalf("PingSweep error: %v", err)
	}
	if stats.Total != total || stats.Alive != total {
		t.Fatalf("stats = %+v, want all %d alive", stats, total)
	}
	if len(aliveIPs) != total {
		t.Fatalf("onHost called %d times, want %d", len(aliveIPs), total)
	}
	if progressCalls != total || lastScanned != total || lastTotal != total {
		t.Fatalf("progress calls=%d last=%d/%d, want %d calls ending at %d/%d", progressCalls, lastScanned, lastTotal, total, total, total)
	}
	if got := atomic.LoadInt32(&max); got > workers {
		t.Errorf("max concurrency %d exceeded workers %d", got, workers)
	}
}

func TestPingSweepCancelStopsEarly(t *testing.T) {
	hosts := make([]netip.Addr, 0, 200)
	for i := 0; i < 200; i++ {
		hosts = append(hosts, ipOf(t, fmt.Sprintf("192.0.2.%d", i+1)))
	}
	probe := func(ctx context.Context, ip netip.Addr, timeout time.Duration) (time.Duration, bool) {
		time.Sleep(50 * time.Millisecond)
		return 50 * time.Millisecond, true
	}
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		time.Sleep(30 * time.Millisecond)
		cancel()
	}()
	var scanned int
	var scanMu sync.Mutex
	stats, err := PingSweep(ctx, hosts, PingSweepOptions{Workers: 4, Probe: probe}, nil, func(done, total int) {
		scanMu.Lock()
		scanned = done
		scanMu.Unlock()
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("want context.Canceled, got %v", err)
	}
	if scanned >= stats.Total {
		t.Errorf("cancel did not stop early: scanned=%d total=%d", scanned, stats.Total)
	}
}

func TestPingSweepEmptyTargets(t *testing.T) {
	stats, err := PingSweep(context.Background(), nil, PingSweepOptions{}, nil, nil)
	if err != nil {
		t.Fatalf("empty sweep error: %v", err)
	}
	if stats.Total != 0 || stats.Alive != 0 {
		t.Errorf("empty sweep stats = %+v", stats)
	}
}

// TestPingSweepMarksLocalAlive 本机地址必须直接标记为存活（不走 probe）：
// Windows 防火墙默认拦 ICMP，本机 ping 不通自己的局域网地址。
func TestPingSweepMarksLocalAlive(t *testing.T) {
	probe := func(ctx context.Context, ip netip.Addr, timeout time.Duration) (time.Duration, bool) {
		t.Errorf("probe should not be called for local address %v", ip)
		return 0, false
	}
	var local netip.Addr
	found := false
	for _, a := range netscan.LocalIPv4Addrs() {
		local, found = a, true
		break
	}
	if !found {
		t.Skip("本机没有任何 IPv4 地址，跳过")
	}
	var alive netscan.Host
	stats, err := PingSweep(context.Background(), []netip.Addr{local}, PingSweepOptions{Probe: probe},
		func(h netscan.Host) { alive = h }, nil)
	if err != nil {
		t.Fatalf("PingSweep error: %v", err)
	}
	if stats.Alive != 1 || alive.IP != local {
		t.Fatalf("local addr not marked alive: stats=%+v host=%v", stats, alive)
	}
	if alive.RTT != 0 {
		t.Errorf("local rtt = %v, want 0", alive.RTT)
	}
}

func TestNormSweepOptionsClamp(t *testing.T) {
	timeout, workers, probe := normSweepOptions(PingSweepOptions{})
	if timeout != netscanDefaultPingTimeout || workers != netscanDefaultSweepWorks || probe == nil {
		t.Fatalf("defaults wrong: timeout=%v workers=%d probeNil=%v", timeout, workers, probe == nil)
	}
	timeout, workers, _ = normSweepOptions(PingSweepOptions{Timeout: 99 * time.Hour, Workers: 99999})
	if timeout != netscanMaxPingTimeout || workers != netscanMaxSweepWorkers {
		t.Fatalf("clamp wrong: timeout=%v workers=%d", timeout, workers)
	}
}
