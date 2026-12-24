//go:build !js

package ui

import (
	"context"
	"fmt"
	"net/netip"
	"strings"
	"testing"
	"time"

	mgo "github.com/egoist/mygo/ui"

	"github.com/lishuangquan1987/tol/internal/i18n"
	"github.com/lishuangquan1987/tol/internal/platform"
	"github.com/lishuangquan1987/tol/internal/tools/netscan"
)

// 与 docker 页测试同一套约定：作业流程测试只操作状态（不挂 Tester，避免后台
// 作业与界面重建并发）；渲染断言在预置状态的 Tester 里做，测试期间不跑作业。
// postUIHook 让 postUI 同步执行，waitGh 轮询状态收敛。

func stubNetscanPostUI(t *testing.T) (chan struct{}, func()) {
	t.Helper()
	old := postUIHook
	done := make(chan struct{}, 4096)
	postUIHook = func(fn func()) {
		fn()
		select {
		case done <- struct{}{}:
		default:
		}
	}
	return done, func() { postUIHook = old }
}

// restoreNetscanFns 注册恢复钩子：测试里替换 netscanSweepFn / netscanPortsFn，
// 结束后自动还原。
func restoreNetscanFns(t *testing.T) {
	t.Helper()
	oldSweep, oldPorts := netscanSweepFn, netscanPortsFn
	t.Cleanup(func() { netscanSweepFn, netscanPortsFn = oldSweep, oldPorts })
}

// sweepStub 记录调用参数并同步回调全部存活主机。
type sweepStub struct {
	calls   int
	targets []netip.Addr
}

func (s *sweepStub) run(ctx context.Context, targets []netip.Addr, opt platform.PingSweepOptions, onHost func(netscan.Host), onProgress func(scanned, total int)) (netscan.SweepStats, error) {
	s.calls++
	s.targets = append([]netip.Addr(nil), targets...)
	for i, ip := range targets {
		onHost(netscan.Host{IP: ip, RTT: time.Duration(i+1) * time.Millisecond})
		onProgress(i+1, len(targets))
	}
	return netscan.SweepStats{Total: len(targets), Alive: len(targets)}, nil
}

// blockingSweepStub 阻塞在探测里，直到 ctx 取消或释放。
type blockingSweepStub struct {
	release chan struct{}
	calls   int
}

func (s *blockingSweepStub) run(ctx context.Context, targets []netip.Addr, opt platform.PingSweepOptions, onHost func(netscan.Host), onProgress func(scanned, total int)) (netscan.SweepStats, error) {
	s.calls++
	select {
	case <-ctx.Done():
		return netscan.SweepStats{Total: len(targets)}, ctx.Err()
	case <-s.release:
	}
	return netscan.SweepStats{Total: len(targets), Alive: len(targets)}, nil
}

// portsStub 记录调用参数；open 列表里出现的端口按序回调 onPort（开放），
// 其余端口按 Closed 汇总。
type portsStub struct {
	calls int
	ip    netip.Addr
	ports []uint16
	open  []uint16
}

func (s *portsStub) run(ctx context.Context, ip netip.Addr, ports []uint16, opt platform.PortScanOptions, onPort func(netscan.Port), onProgress func(scanned, total int)) (netscan.PortStats, error) {
	s.calls++
	s.ip = ip
	s.ports = append([]uint16(nil), ports...)
	stats := netscan.PortStats{Total: len(ports)}
	openIdx := map[uint16]int{}
	for i, p := range s.open {
		openIdx[p] = i
	}
	for i, p := range ports {
		if idx, ok := openIdx[p]; ok {
			stats.Open++
			onPort(netscan.Port{Port: p, RTT: time.Duration(idx+1) * time.Millisecond})
		} else {
			stats.Closed++
		}
		onProgress(i+1, len(ports))
	}
	return stats, nil
}

func TestNetscanPageRenderEmptyAndValidation(t *testing.T) {
	setupTempGhAppData(t)
	a := newGhTestApp()
	restoreNetscanFns(t)
	a.selected.Set("netscan")

	tt := mgo.NewTester(a.View, 1184, 900)
	defer tt.Close()
	tt.Frame()
	texts := strings.Join(tt.Texts(), " | ")
	for _, want := range []string{
		"网络扫描", "存活主机", "端口扫描", "开始扫描", "常用端口",
		i18n.T(i18n.ZhHans, "netscan.alive.empty_hint"),
		i18n.T(i18n.ZhHans, "netscan.ports.empty_hint"),
	} {
		if !strings.Contains(texts, want) {
			t.Errorf("netscan view missing %q: %s", want, texts)
		}
	}

	// 空目标输入给出本地化错误，扫描函数不被调用（校验失败没有后台作业）。
	stub := &sweepStub{}
	netscanSweepFn = stub.run
	if err := tt.Click("开始扫描"); err != nil {
		t.Fatalf("click sweep run: %v", err)
	}
	tt.Frame()
	if stub.calls != 0 {
		t.Errorf("sweep stub called %d times on invalid input", stub.calls)
	}
	if !strings.Contains(strings.Join(tt.Texts(), " | "), i18n.T(i18n.ZhHans, "err.netscan.targets_empty")) {
		t.Errorf("missing targets_empty error alert")
	}

	// 手机视口：两个输入框与按钮都落在视口内。
	tm := mgo.NewTester(a.View, 390, 844)
	defer tm.Close()
	tm.Frame()
	for _, label := range []string{i18n.T(i18n.ZhHans, "netscan.alive.aria"), i18n.T(i18n.ZhHans, "netscan.ports.ip_aria")} {
		if r, ok := tm.Find(label); ok && (r.X < 0 || r.X+r.W > 390.5) {
			t.Errorf("mobile netscan input %q overflows viewport: x=%.0f w=%.0f", label, r.X, r.W)
		}
	}
	if !tm.HasExactText("开始扫描") {
		t.Errorf("mobile netscan missing run button")
	}

	// 英文界面同样完整渲染。
	a2 := newGhTestApp()
	a2.lang.Set(i18n.En)
	a2.selected.Set("netscan")
	te := mgo.NewTester(a2.View, 1184, 900)
	defer te.Close()
	te.Frame()
	etexts := strings.Join(te.Texts(), " | ")
	for _, want := range []string{"Network scanner", "Alive hosts", "Port scan", "Start scan"} {
		if !strings.Contains(etexts, want) {
			t.Errorf("netscan en view missing %q: %s", want, etexts)
		}
	}
}

func TestNetscanSweepFlowAndCopyText(t *testing.T) {
	setupTempGhAppData(t)
	done, restorePost := stubNetscanPostUI(t)
	defer restorePost()
	restoreNetscanFns(t)
	stub := &sweepStub{}
	netscanSweepFn = stub.run

	a := newGhTestApp()
	a.netscan.targets.Set("192.168.1.2, 192.168.1.1\n192.168.1.3")
	a.startNetscanSweep()
	waitGh(t, done, func() bool { return a.netscan.sweepStatus == "done" && len(a.netscan.sweepHosts) == 3 })

	if stub.calls != 1 {
		t.Fatalf("sweep calls = %d", stub.calls)
	}
	if len(stub.targets) != 3 || stub.targets[0].String() != "192.168.1.1" {
		t.Fatalf("targets = %v (want sorted, deduped)", stub.targets)
	}
	if a.netscan.sweepStats.Alive != 3 || a.netscan.sweepScanned != 3 {
		t.Fatalf("stats/scanned = %+v / %d", a.netscan.sweepStats, a.netscan.sweepScanned)
	}
	if got := netscanSweepCopyText(a.netscan.sweepHosts); !strings.Contains(got, "192.168.1.1\t1 ms") {
		t.Errorf("copy text = %q", got)
	}
}

func TestNetscanSweepCancelStopsJob(t *testing.T) {
	setupTempGhAppData(t)
	done, restorePost := stubNetscanPostUI(t)
	defer restorePost()
	restoreNetscanFns(t)
	stub := &blockingSweepStub{release: make(chan struct{})}
	netscanSweepFn = stub.run

	a := newGhTestApp()
	a.netscan.targets.Set("192.168.1.0/30")
	a.startNetscanSweep()
	waitGh(t, done, func() bool { return a.netscan.sweepStatus == "running" && stub.calls == 1 })
	a.cancelNetscanSweep()
	waitGh(t, done, func() bool { return a.netscan.sweepStatus == "canceled" })
	// 取消后重新开始（stub 释放后成功结束）。
	close(stub.release)
	a.startNetscanSweep()
	waitGh(t, done, func() bool { return a.netscan.sweepStatus == "done" })
	if stub.calls != 2 {
		t.Fatalf("sweep calls = %d, want 2", stub.calls)
	}
}

func TestNetscanStaleSweepCallbacksDropped(t *testing.T) {
	setupTempGhAppData(t)
	done, restorePost := stubNetscanPostUI(t)
	defer restorePost()
	restoreNetscanFns(t)

	a := newGhTestApp()
	// 第一次作业：阻塞到取消，但 100ms 后旧回调仍会迟到。
	late := make(chan struct{})
	netscanSweepFn = func(ctx context.Context, targets []netip.Addr, opt platform.PingSweepOptions, onHost func(netscan.Host), onProgress func(scanned, total int)) (netscan.SweepStats, error) {
		go func() {
			time.Sleep(100 * time.Millisecond)
			onHost(netscan.Host{IP: netip.MustParseAddr("10.9.9.9"), RTT: time.Millisecond})
			close(late)
		}()
		<-ctx.Done()
		return netscan.SweepStats{Total: len(targets)}, ctx.Err()
	}
	a.netscan.targets.Set("192.168.1.1")
	a.startNetscanSweep()
	waitGh(t, done, func() bool { return a.netscan.sweepStatus == "running" })
	a.cancelNetscanSweep()
	waitGh(t, done, func() bool { return a.netscan.sweepStatus == "canceled" })

	// 迟到回调到来之前启动第二次作业（gen 递增），旧回调必须被丢弃。
	stub := &sweepStub{}
	netscanSweepFn = stub.run
	a.startNetscanSweep()
	waitGh(t, done, func() bool { return a.netscan.sweepStatus == "done" })
	select {
	case <-late:
	case <-time.After(2 * time.Second):
		t.Fatal("late callback never fired; test setup broken")
	}
	time.Sleep(50 * time.Millisecond) // 给迟到回调一点时间落空
	for _, h := range a.netscan.sweepHosts {
		if h.IP.String() == "10.9.9.9" {
			t.Fatalf("stale callback leaked into new job results: %v", a.netscan.sweepHosts)
		}
	}
}

func TestNetscanPortsFlowRowLinkValidationAndCommonDefault(t *testing.T) {
	setupTempGhAppData(t)
	done, restorePost := stubNetscanPostUI(t)
	defer restorePost()
	restoreNetscanFns(t)

	a := newGhTestApp()
	stub := &portsStub{}
	netscanPortsFn = stub.run

	// 非法 IP：报错且不调用。
	a.netscan.portIP.Set("not-an-ip")
	a.startNetscanPorts()
	if stub.calls != 0 || a.netscan.portErrRaw == nil {
		t.Fatalf("bad ip not rejected: calls=%d err=%v", stub.calls, a.netscan.portErrRaw)
	}
	if got := i18n.T(i18n.ZhHans, "err.netscan.bad_ip", "not-an-ip"); a.netscan.portErrRaw.Error() != got {
		t.Errorf("bad ip error = %q, want %q", a.netscan.portErrRaw.Error(), got)
	}

	// 存活结果行「扫描端口」的动作：带入 IP 并自动开始（端口留空 → 常用端口）。
	a.netscanScanPortsFor("192.168.1.5")
	waitGh(t, done, func() bool { return a.netscan.portStatus == "done" && stub.calls == 1 })
	if a.netscan.portIP.Peek() != "192.168.1.5" || a.netscan.portTarget != "192.168.1.5" {
		t.Fatalf("portIP=%q target=%q", a.netscan.portIP.Peek(), a.netscan.portTarget)
	}
	if stub.ip.String() != "192.168.1.5" {
		t.Fatalf("stub ip = %v", stub.ip)
	}
	if len(stub.ports) != len(netscan.CommonPorts()) {
		t.Fatalf("empty spec should use common ports, got %d ports", len(stub.ports))
	}

	// 自定义端口表：解析去重排序，开放端口经 onPort 实时回调。
	stub2 := &portsStub{open: []uint16{80, 443}}
	netscanPortsFn = stub2.run
	a.netscan.portSpec.Set("80,443, 8080")
	a.startNetscanPorts()
	waitGh(t, done, func() bool { return a.netscan.portStatus == "done" && stub2.calls == 1 })
	if len(stub2.ports) != 3 || stub2.ports[0] != 80 || stub2.ports[2] != 8080 {
		t.Fatalf("ports = %v", stub2.ports)
	}
	if a.netscan.portStats.Open != 2 || a.netscan.portStats.Closed != 1 || len(a.netscan.portOpen) != 2 {
		t.Fatalf("stats = %+v open=%d, want open=2 closed=1", a.netscan.portStats, len(a.netscan.portOpen))
	}
	if got := netscanPortsCopyText(a.netscan.portTarget, a.netscan.portOpen, a.netscan.portStats); !strings.Contains(got, "192.168.1.5:443\thttps\t2 ms") {
		t.Errorf("ports copy text = %q", got)
	}

	// 非法端口描述报错且不调用。
	a.netscan.portSpec.Set("99999")
	a.startNetscanPorts()
	if stub2.calls != 1 || a.netscan.portErrRaw == nil {
		t.Fatalf("bad port spec not rejected: calls=%d err=%v", stub2.calls, a.netscan.portErrRaw)
	}
	wantErr := i18n.T(i18n.ZhHans, "err.netscan.bad_port", "99999")
	if a.netscan.portErrRaw.Error() != wantErr {
		t.Errorf("bad port error = %q, want %q", a.netscan.portErrRaw.Error(), wantErr)
	}
}

func TestNetscanRunFailedLocalized(t *testing.T) {
	setupTempGhAppData(t)
	done, restorePost := stubNetscanPostUI(t)
	defer restorePost()
	restoreNetscanFns(t)

	a := newGhTestApp()
	netscanSweepFn = func(ctx context.Context, targets []netip.Addr, opt platform.PingSweepOptions, onHost func(netscan.Host), onProgress func(scanned, total int)) (netscan.SweepStats, error) {
		return netscan.SweepStats{Total: len(targets)}, fmt.Errorf("boom")
	}
	a.netscan.targets.Set("192.168.1.1")
	a.startNetscanSweep()
	waitGh(t, done, func() bool { return a.netscan.sweepErrRaw != nil })
	if a.netscan.sweepStatus != "" {
		t.Errorf("status = %q, want empty on failure", a.netscan.sweepStatus)
	}
	want := i18n.T(i18n.ZhHans, "err.netscan.run_failed", fmt.Errorf("boom"))
	if a.netscan.sweepErrRaw.Error() != want {
		t.Errorf("run failed error = %q, want %q", a.netscan.sweepErrRaw.Error(), want)
	}
}

func TestNetscanResultsRender(t *testing.T) {
	setupTempGhAppData(t)
	a := newGhTestApp()
	a.selected.Set("netscan")
	// 预置两个作业的最终状态（不跑作业，避免与界面重建并发）。
	a.netscan.sweepStatus = "done"
	a.netscan.sweepHosts = []netscan.Host{
		{IP: netip.MustParseAddr("192.168.1.3"), RTT: 3 * time.Millisecond},
		{IP: netip.MustParseAddr("192.168.1.1"), RTT: time.Millisecond},
	}
	a.netscan.sweepScanned, a.netscan.sweepTotal = 254, 254
	a.netscan.sweepStats = netscan.SweepStats{Total: 254, Alive: 2}
	a.netscan.sweepElapsed = 1500 * time.Millisecond
	a.netscan.portStatus = "done"
	a.netscan.portTarget = "192.168.1.5"
	a.netscan.portOpen = []netscan.Port{
		{Port: 443, RTT: 2 * time.Millisecond},
		{Port: 80, RTT: time.Millisecond},
	}
	a.netscan.portStats = netscan.PortStats{Total: 100, Open: 2, Closed: 98}
	a.netscan.portScanned, a.netscan.portTotal = 100, 100
	a.netscan.portElapsed = 800 * time.Millisecond

	tt := mgo.NewTester(a.View, 1184, 900)
	defer tt.Close()
	tt.Frame()
	texts := strings.Join(tt.Texts(), " | ")
	for _, want := range []string{
		"192.168.1.1", "192.168.1.3", "发现 2 台存活", "扫描完成：发现 2 台存活主机，耗时 1.5s。",
		"扫描端口",
		"192.168.1.5:443", "192.168.1.5:80", "https", "开放 2 · 关闭 98 · 过滤 0",
		"扫描完成：开放 2 个端口，耗时 800ms。",
	} {
		if !strings.Contains(texts, want) {
			t.Errorf("netscan results render missing %q: %s", want, texts)
		}
	}
	if !tt.HasExactText("扫描端口") {
		t.Errorf("row scan-ports button not rendered")
	}
}
