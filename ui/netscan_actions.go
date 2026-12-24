//go:build !js

package ui

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"sort"
	"strings"
	"time"

	"github.com/lishuangquan1987/tol/internal/i18n"
	"github.com/lishuangquan1987/tol/internal/platform"
	"github.com/lishuangquan1987/tol/internal/tools/netscan"
)

// 测试注入点：默认走真实 platform 执行器。各入口在页面生命周期内只启动一次，
// 结果统一由 postUI 回到主线程写入状态；gen 丢弃过期回调。
var (
	netscanSweepFn = platform.PingSweep
	netscanPortsFn = platform.ScanPorts
)

// refreshNetscanOutputs 在语言切换后触发网络扫描页重建（错误 / 状态文案按新
// 语言重新渲染；IP / 端口 / 耗时是数据输出不需要翻译）。
func (a *App) refreshNetscanOutputs() {
	if a.netscan.rev != nil {
		a.netscan.touch()
	}
}

// startNetscanSweep 解析目标输入并启动并发 ping 存活扫描（单飞：运行中忽略新请求）。
func (a *App) startNetscanSweep() {
	d := &a.netscan
	if d.sweepStatus == "running" {
		return
	}
	targets, err := netscan.PlanTargets(d.targets.Peek())
	if err != nil {
		d.sweepStatus = ""
		d.sweepHosts = nil
		d.sweepScanned = 0
		d.sweepTotal = 0
		d.sweepStats = netscan.SweepStats{}
		d.sweepErrRaw = err
		d.touch()
		return
	}
	d.sweepErrRaw = nil
	d.sweepHosts = nil
	d.sweepScanned = 0
	d.sweepTotal = len(targets)
	d.sweepStats = netscan.SweepStats{}
	d.sweepElapsed = 0
	d.sweepStatus = "running"
	d.sweepGen++
	gen := d.sweepGen
	ctx, cancel := context.WithCancel(context.Background())
	d.sweepCancel = cancel
	d.sweepStart = time.Now()
	d.touch()
	go func() {
		stats, runErr := netscanSweepFn(ctx, targets, platform.PingSweepOptions{},
			func(h netscan.Host) {
				a.postUI(func() {
					if gen != d.sweepGen {
						return
					}
					d.sweepHosts = append(d.sweepHosts, h)
					d.touch()
				})
			},
			func(scanned, total int) {
				a.postUI(func() {
					if gen != d.sweepGen {
						return
					}
					d.sweepScanned = scanned
					d.touch()
				})
			})
		a.postUI(func() {
			if gen != d.sweepGen {
				return
			}
			d.sweepCancel = nil
			d.sweepStats = stats
			d.sweepElapsed = time.Since(d.sweepStart)
			switch {
			case runErr != nil && errors.Is(runErr, context.Canceled):
				d.sweepStatus = "canceled"
			case runErr != nil:
				d.sweepStatus = ""
				d.sweepErrRaw = i18n.E("err.netscan.run_failed", runErr)
			default:
				d.sweepStatus = "done"
			}
			d.touch()
		})
	}()
}

// cancelNetscanSweep 取消进行中的存活扫描（未运行时为空操作）。
func (a *App) cancelNetscanSweep() {
	d := &a.netscan
	if d.sweepStatus != "running" {
		return
	}
	if d.sweepCancel != nil {
		d.sweepCancel()
	}
}

// startNetscanPorts 解析目标 IP 与端口输入并启动并发 TCP 端口扫描（单飞）。
// 端口留空用内置常用端口表。
func (a *App) startNetscanPorts() {
	d := &a.netscan
	if d.portStatus == "running" {
		return
	}
	ipStr := strings.TrimSpace(d.portIP.Peek())
	ip, err := netip.ParseAddr(ipStr)
	if err != nil {
		d.portStatus = ""
		d.portOpen = nil
		d.portScanned = 0
		d.portTotal = 0
		d.portStats = netscan.PortStats{}
		d.portErrRaw = i18n.E("err.netscan.bad_ip", ipStr)
		d.touch()
		return
	}
	spec := strings.TrimSpace(d.portSpec.Peek())
	var ports []uint16
	if spec == "" {
		ports = netscan.CommonPorts()
	} else {
		ports, err = netscan.ParsePortSpec(spec)
		if err != nil {
			d.portStatus = ""
			d.portOpen = nil
			d.portScanned = 0
			d.portTotal = 0
			d.portStats = netscan.PortStats{}
			d.portErrRaw = err
			d.touch()
			return
		}
	}
	d.portErrRaw = nil
	d.portOpen = nil
	d.portStats = netscan.PortStats{}
	d.portTarget = ip.String()
	d.portScanned = 0
	d.portTotal = len(ports)
	d.portElapsed = 0
	d.portStatus = "running"
	d.portGen++
	gen := d.portGen
	ctx, cancel := context.WithCancel(context.Background())
	d.portCancel = cancel
	d.portStart = time.Now()
	d.touch()
	go func() {
		stats, runErr := netscanPortsFn(ctx, ip, ports, platform.PortScanOptions{},
			func(p netscan.Port) {
				a.postUI(func() {
					if gen != d.portGen {
						return
					}
					d.portOpen = append(d.portOpen, p)
					d.touch()
				})
			},
			func(scanned, total int) {
				a.postUI(func() {
					if gen != d.portGen {
						return
					}
					d.portScanned = scanned
					d.touch()
				})
			})
		a.postUI(func() {
			if gen != d.portGen {
				return
			}
			d.portCancel = nil
			d.portStats = stats
			d.portElapsed = time.Since(d.portStart)
			switch {
			case runErr != nil && errors.Is(runErr, context.Canceled):
				d.portStatus = "canceled"
			case runErr != nil:
				d.portStatus = ""
				d.portErrRaw = i18n.E("err.netscan.run_failed", runErr)
			default:
				d.portStatus = "done"
			}
			d.touch()
		})
	}()
}

// cancelNetscanPorts 取消进行中的端口扫描（未运行时为空操作）。
func (a *App) cancelNetscanPorts() {
	d := &a.netscan
	if d.portStatus != "running" {
		return
	}
	if d.portCancel != nil {
		d.portCancel()
	}
}

// netscanScanPortsFor 是存活结果行「扫描端口」按钮的动作：把 IP 带入端口扫描
// 卡并立即开始扫描（沿用当前端口设置；端口为空时扫常用端口）。
func (a *App) netscanScanPortsFor(ip string) {
	a.netscan.portIP.Set(ip)
	a.startNetscanPorts()
}

// fillNetscanCommonPorts 把内置常用端口表填进端口输入（格式与 ParsePortSpec 一致）。
func (a *App) fillNetscanCommonPorts() {
	ports := netscan.CommonPorts()
	parts := make([]string, len(ports))
	for i, p := range ports {
		parts[i] = fmt.Sprintf("%d", p)
	}
	a.netscan.portSpec.Set(strings.Join(parts, ","))
}

// netscanSweepCopyText 生成存活结果的复制文本：每行「IP\t往返耗时」。
func netscanSweepCopyText(hosts []netscan.Host) string {
	var b strings.Builder
	for _, h := range hosts {
		b.WriteString(h.IP.String())
		b.WriteByte('\t')
		b.WriteString(netscan.FormatMS(h.RTT))
		b.WriteByte('\n')
	}
	return b.String()
}

// netscanPortsCopyText 生成端口结果的复制文本：每行「端口\t服务名\t往返耗时」，
// 末尾附 Closed / Filtered 汇总（如有的话）。
func netscanPortsCopyText(ip string, open []netscan.Port, stats netscan.PortStats) string {
	var b strings.Builder
	for _, p := range open {
		b.WriteString(ip)
		b.WriteByte(':')
		fmt.Fprintf(&b, "%d", p.Port)
		b.WriteByte('\t')
		if name := netscan.ServiceName(p.Port); name != "" {
			b.WriteString(name)
		}
		b.WriteByte('\t')
		b.WriteString(netscan.FormatMS(p.RTT))
		b.WriteByte('\n')
	}
	if stats.Closed > 0 || stats.Filtered > 0 {
		fmt.Fprintf(&b, "closed=%d filtered=%d\n", stats.Closed, stats.Filtered)
	}
	return b.String()
}

// netscanSortedHosts 返回按 IP 升序、最多 netscanMaxRows 行的存活结果视图。
func netscanSortedHosts(hosts []netscan.Host) []netscan.Host {
	out := make([]netscan.Host, len(hosts))
	copy(out, hosts)
	sort.Slice(out, func(i, j int) bool { return out[i].IP.Compare(out[j].IP) < 0 })
	if len(out) > netscanMaxRows {
		out = out[:netscanMaxRows]
	}
	return out
}

// netscanSortedPorts 返回按端口升序、最多 netscanMaxRows 行的开放端口视图。
func netscanSortedPorts(open []netscan.Port) []netscan.Port {
	out := make([]netscan.Port, len(open))
	copy(out, open)
	sort.Slice(out, func(i, j int) bool { return out[i].Port < out[j].Port })
	if len(out) > netscanMaxRows {
		out = out[:netscanMaxRows]
	}
	return out
}
