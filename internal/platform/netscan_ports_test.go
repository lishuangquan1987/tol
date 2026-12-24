//go:build !js

package platform

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/lishuangquan1987/tol/internal/tools/netscan"
)

// freeLoopbackPort 监听后立即关闭，拿到一个当前空闲的回环端口（连接会被 RST → Closed）。
func freeLoopbackPort(t *testing.T) uint16 {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	port := uint16(l.Addr().(*net.TCPAddr).Port)
	if err := l.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}
	return port
}

// listenLoopbackPort 建立一个真实监听（连接成功 → Open），调用方负责关闭。
func listenLoopbackPort(t *testing.T) (uint16, func()) {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	// 接受并立即关闭所有连接，避免 backlog 堆积影响后续测试。
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			_ = c.Close()
		}
	}()
	return uint16(l.Addr().(*net.TCPAddr).Port), func() { _ = l.Close() }
}

// TestScanPortsRealThreeStates 用本机回环验证 Open / Closed 三态中的前两态与
// 汇总计数、逐条回调内容（真实 socket，无注入）。
func TestScanPortsRealThreeStates(t *testing.T) {
	openA, closeA := listenLoopbackPort(t)
	defer closeA()
	openB, closeB := listenLoopbackPort(t)
	defer closeB()
	closed := freeLoopbackPort(t)
	ip := ipOf(t, "127.0.0.1")
	ports := []uint16{openA, closed, openB}

	var open []netscan.Port
	progress := 0
	stats, err := ScanPorts(context.Background(), ip, ports, PortScanOptions{},
		func(p netscan.Port) { open = append(open, p) },
		func(scanned, total int) { progress = scanned })
	if err != nil {
		t.Fatalf("ScanPorts error: %v", err)
	}
	if stats.Total != 3 || stats.Open != 2 || stats.Closed+stats.Filtered != 1 {
		// 已关闭端口在本机（安全软件 / 先监听后关闭的残留状态）可能表现为
		// Closed（RST 拒绝）或 Filtered（静默丢弃），两者都算「不开放」。
		t.Fatalf("stats = %+v, want open=2 and one not-open", stats)
	}
	t.Logf("not-open port classified: closed=%d filtered=%d", stats.Closed, stats.Filtered)
	if len(open) != 2 {
		t.Fatalf("onPort called %d times, want 2", len(open))
	}
	portsOpen := map[uint16]bool{openA: true, openB: true}
	for _, p := range open {
		if !portsOpen[p.Port] {
			t.Errorf("unexpected open port %d", p.Port)
		}
		if p.State != netscan.StateOpen {
			t.Errorf("port %d state = %v, want open", p.Port, p.State)
		}
		if p.RTT < 0 {
			t.Errorf("port %d negative RTT %v", p.Port, p.RTT)
		}
	}
	if progress != 3 {
		t.Errorf("progress = %d, want 3", progress)
	}
}

// TestScanPortsDialStubThreeStatesAndClamp 用注入桩覆盖三态分类与参数钳制：
// nil → Open、syscall.ECONNREFUSED → Closed、其余错误 → Filtered。
func TestScanPortsDialStubThreeStatesAndClamp(t *testing.T) {
	ip := ipOf(t, "192.0.2.10") // TEST-NET-1，拨号桩不会真的连网
	dial := func(ctx context.Context, ip netip.Addr, port uint16, timeout time.Duration) (time.Duration, error) {
		switch port {
		case 80:
			return 3 * time.Millisecond, nil
		case 443:
			return 4 * time.Millisecond, syscall.ECONNREFUSED
		default:
			return 10 * time.Millisecond, fmt.Errorf("i/o timeout")
		}
	}
	timeout, workers, dial2 := normPortOptions(PortScanOptions{Timeout: 99 * time.Hour, Workers: 99999, Dial: dial})
	if timeout != netscanMaxPortTimeout || workers != netscanMaxPortWorkers {
		t.Fatalf("clamp wrong: timeout=%v workers=%d", timeout, workers)
	}
	ports := []uint16{80, 443, 8080}
	stats, err := ScanPorts(context.Background(), ip, ports, PortScanOptions{Timeout: 99 * time.Hour, Workers: 99999, Dial: dial2}, nil, nil)
	if err != nil {
		t.Fatalf("ScanPorts error: %v", err)
	}
	if stats.Open != 1 || stats.Closed != 1 || stats.Filtered != 1 {
		t.Errorf("stats = %+v, want open=1 closed=1 filtered=1", stats)
	}
}

func TestScanPortsCancel(t *testing.T) {
	ip := ipOf(t, "127.0.0.1")
	ports := make([]uint16, 0, 2000)
	for p := 20000; p < 22000; p++ {
		ports = append(ports, uint16(p))
	}
	dial := func(ctx context.Context, ip netip.Addr, port uint16, timeout time.Duration) (time.Duration, error) {
		time.Sleep(50 * time.Millisecond)
		return 50 * time.Millisecond, fmt.Errorf("i/o timeout")
	}
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		time.Sleep(40 * time.Millisecond)
		cancel()
	}()
	var scanned int32
	stats, err := ScanPorts(ctx, ip, ports, PortScanOptions{Workers: 8, Dial: dial}, nil,
		func(done, total int) { atomic.StoreInt32(&scanned, int32(done)) })
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("want context.Canceled, got %v", err)
	}
	if int(atomic.LoadInt32(&scanned)) >= stats.Total {
		t.Errorf("cancel did not stop early: scanned=%d total=%d", scanned, stats.Total)
	}
}

func TestScanPortsEmpty(t *testing.T) {
	stats, err := ScanPorts(context.Background(), ipOf(t, "127.0.0.1"), nil, PortScanOptions{}, nil, nil)
	if err != nil {
		t.Fatalf("empty scan error: %v", err)
	}
	if stats.Total != 0 {
		t.Errorf("empty scan stats = %+v", stats)
	}
}
