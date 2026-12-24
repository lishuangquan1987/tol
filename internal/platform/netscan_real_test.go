//go:build !js

package platform

import (
	"context"
	"net/netip"
	"os"
	"runtime"
	"testing"

	"github.com/lishuangquan1987/tol/internal/tools/netscan"
)

// 真实环境冒烟（不进常规 CI / 全量测试）：
//
//	TOL_NETSCAN_REAL_TEST=1 go test ./internal/platform -run TestNetscanReal
//
// 覆盖：真实系统 ping 回环地址、对真实监听 / 已关闭端口做 TCP 扫描。
// 只探测本机 127.0.0.1，不触碰局域网其它设备。
func TestNetscanRealPingLoopback(t *testing.T) {
	if os.Getenv("TOL_NETSCAN_REAL_TEST") != "1" {
		t.Skip("需要 TOL_NETSCAN_REAL_TEST=1 才跑真实 ping")
	}
	ip := netip.MustParseAddr("127.0.0.1")
	var host netscan.Host
	found := false
	stats, err := PingSweep(context.Background(), []netip.Addr{ip}, PingSweepOptions{Timeout: netscanDefaultPingTimeout},
		func(h netscan.Host) { host, found = h, true }, nil)
	if err != nil {
		t.Fatalf("PingSweep error: %v", err)
	}
	if stats.Alive != 1 || !found {
		t.Fatalf("loopback should be alive: stats=%+v found=%v", stats, found)
	}
	if host.IP != ip {
		t.Fatalf("host ip = %v", host.IP)
	}
	t.Logf("loopback rtt = %v", host.RTT)
}

// TestNetscanRealNativeICMPWindow 仅 Windows：验证原生 IcmpSendEcho 路径能
// ping 通回环地址（无需管理员、不起子进程）。
func TestNetscanRealNativeICMPWindow(t *testing.T) {
	if os.Getenv("TOL_NETSCAN_REAL_TEST") != "1" {
		t.Skip("需要 TOL_NETSCAN_REAL_TEST=1 才跑真实原生 ICMP")
	}
	if runtime.GOOS != "windows" {
		t.Skip("仅 Windows 有原生 ICMP 路径")
	}
	rtt, alive, err := icmpPing(netip.MustParseAddr("127.0.0.1"), 1000)
	if err != nil {
		t.Fatalf("native ICMP error: %v", err)
	}
	if !alive {
		t.Fatalf("loopback should be alive via native ICMP (rtt=%v)", rtt)
	}
	if rtt < 0 {
		t.Errorf("negative rtt %v", rtt)
	}
	t.Logf("native ICMP loopback rtt = %v", rtt)
}

func TestNetscanRealScanLocalPorts(t *testing.T) {
	if os.Getenv("TOL_NETSCAN_REAL_TEST") != "1" {
		t.Skip("需要 TOL_NETSCAN_REAL_TEST=1 才跑真实端口扫描")
	}
	openPort, closeL := listenLoopbackPort(t)
	defer closeL()
	// 127.0.0.42 是回环段内确定无监听的地址：连接会被 RST（Closed），不受
	// 「先监听后关闭」端口的残留状态影响。
	ghost := netip.MustParseAddr("127.0.0.42")
	self := netip.MustParseAddr("127.0.0.1")
	openStats, err := ScanPorts(context.Background(), self, []uint16{openPort}, PortScanOptions{}, nil, nil)
	if err != nil {
		t.Fatalf("ScanPorts(open) error: %v", err)
	}
	if openStats.Open != 1 {
		t.Fatalf("open stats = %+v, want open=1", openStats)
	}
	closedStats, err := ScanPorts(context.Background(), ghost, []uint16{openPort}, PortScanOptions{}, nil, nil)
	if err != nil {
		t.Fatalf("ScanPorts(closed) error: %v", err)
	}
	// 本机企业安全软件可能对测试二进制的端口扫描静默丢 SYN（拒绝 → Filtered
	// 而非 Closed），两种「不开放」都接受；拒绝路径的精确分类由
	// TestScanPortsDialStubThreeStatesAndClamp 用 ECONNREFUSED 桩确定性覆盖。
	if closedStats.Open != 0 || closedStats.Closed+closedStats.Filtered != 1 {
		t.Fatalf("closed stats = %+v, want one not-open", closedStats)
	}
	t.Logf("ghost addr classified: closed=%d filtered=%d", closedStats.Closed, closedStats.Filtered)
}
