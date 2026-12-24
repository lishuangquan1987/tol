// Package netscan 提供网络扫描的纯函数：扫描目标解析（CIDR / IP 范围 / 单 IP）、
// 端口表解析、内置常用端口表与服务名，以及扫描结果结构体。实际的并发执行
// （系统 ping 子进程与 TCP 拨号）在 internal/platform（桌面专属），UI 与将来的
// CLI 都只复用本包的解析与数据结构。
package netscan

import (
	"net"
	"net/netip"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/lishuangquan1987/tol/internal/i18n"
)

// MaxTargets 是一次存活扫描允许的目标数上限（一个 /16）；MaxPorts 是一次端口
// 扫描允许的端口数上限（全部端口）。超过直接报错，避免无界展开拖垮内存。
const (
	MaxTargets = 65536
	MaxPorts   = 65535
)

// PortState 是一个端口的扫描结论：Open = 有服务在监听（TCP 连接成功），
// Closed = 主机可达但端口拒绝连接（连接被 RST），Filtered = 超时或被防火墙
// 过滤，无法判断。
type PortState int

const (
	StateOpen PortState = iota
	StateClosed
	StateFiltered
)

// Host 是一台存活主机（ping 成功）。
type Host struct {
	IP  netip.Addr
	RTT time.Duration
}

// Port 是一个端口的扫描结果（只保留 Open 的逐条结果；Closed / Filtered 汇总计数）。
type Port struct {
	Port  uint16
	State PortState
	RTT   time.Duration
}

// SweepStats 是存活扫描的汇总。
type SweepStats struct {
	Total int
	Alive int
}

// PortStats 是端口扫描的汇总。
type PortStats struct {
	Total    int
	Open     int
	Closed   int
	Filtered int
}

// scanFields 把输入按空白 / 逗号 / 分号拆成 token（忽略空段）。
func scanFields(s string) []string {
	return strings.FieldsFunc(s, func(r rune) bool {
		switch r {
		case ' ', '\t', '\n', '\r', ',', ';':
			return true
		}
		return false
	})
}

// PlanTargets 把用户输入解析成去重升序的扫描目标列表。支持：
//   - CIDR：192.168.1.0/24（展开全部地址，含网络 / 广播地址；IPv6 前缀不支持展开）
//   - 完整 IP 范围：10.0.0.1-10.0.0.50（同族 IP）
//   - 末段范围：192.168.1.1-254
//   - 单个 IP：192.168.1.1 或 IPv6 地址
//
// token 之间用空白 / 逗号 / 分号分隔，可以混合多种写法。
func PlanTargets(input string) ([]netip.Addr, error) {
	fields := scanFields(input)
	if len(fields) == 0 {
		return nil, i18n.E("err.netscan.targets_empty")
	}
	if len(fields) > MaxTargets {
		return nil, i18n.E("err.netscan.too_many_hosts", MaxTargets)
	}
	out := make([]netip.Addr, 0, len(fields))
	seen := make(map[netip.Addr]struct{}, len(fields))
	add := func(a netip.Addr) error {
		if _, dup := seen[a]; dup {
			return nil
		}
		if len(out) >= MaxTargets {
			return i18n.E("err.netscan.too_many_hosts", MaxTargets)
		}
		seen[a] = struct{}{}
		out = append(out, a)
		return nil
	}
	for _, tok := range fields {
		if err := addTargetToken(tok, add); err != nil {
			return nil, err
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Compare(out[j]) < 0 })
	return out, nil
}

// addTargetToken 解析单个目标 token 并逐个地址调用 add。
func addTargetToken(tok string, add func(netip.Addr) error) error {
	switch {
	case strings.Contains(tok, "/"):
		return addTargetPrefix(tok, add)
	case strings.Contains(tok, "-"):
		return addTargetRange(tok, add)
	default:
		ip, err := netip.ParseAddr(tok)
		if err != nil {
			return i18n.E("err.netscan.bad_token", tok)
		}
		return add(ip)
	}
}

// addTargetPrefix 展开 CIDR。IPv6 前缀的地址空间从 /64 起就远超上限，一律拒绝
// 展开，只允许单个 IPv6 地址；IPv4 前缀展开全部地址（含网络 / 广播地址，个别
// 设备确实占用它们，由用户自行取舍）。
func addTargetPrefix(tok string, add func(netip.Addr) error) error {
	pfx, err := netip.ParsePrefix(tok)
	if err != nil {
		return i18n.E("err.netscan.bad_token", tok)
	}
	if !pfx.Addr().Is4() {
		return i18n.E("err.netscan.v6_prefix", tok)
	}
	hostBits := 32 - pfx.Bits()
	count := uint64(1) << uint(hostBits)
	if count > MaxTargets {
		return i18n.E("err.netscan.too_many_hosts", MaxTargets)
	}
	cur := pfx.Masked().Addr()
	for i := uint64(0); i < count; i++ {
		if err := add(cur); err != nil {
			return err
		}
		cur = cur.Next()
	}
	return nil
}

// addTargetRange 解析「完整 IP 范围」或「末段范围」。IPv6 与超大范围同样用
// 逐个 Next() 的方式枚举，最多走到上限就报错，避免为算地址数引入大数运算。
func addTargetRange(tok string, add func(netip.Addr) error) error {
	lo, hi, _ := strings.Cut(tok, "-")
	lo, hi = strings.TrimSpace(lo), strings.TrimSpace(hi)
	// 完整 IP 范围 a.b.c.d-e.f.g.h
	ia, errLo := netip.ParseAddr(lo)
	ib, errHi := netip.ParseAddr(hi)
	if errLo == nil && errHi == nil {
		if ia.Is4() != ib.Is4() {
			return i18n.E("err.netscan.bad_token", tok)
		}
		if ib.Less(ia) {
			return i18n.E("err.netscan.range_order", tok)
		}
		cur := ia
		for i := uint64(0); i < MaxTargets; i++ {
			if err := add(cur); err != nil {
				return err
			}
			if cur == ib {
				return nil
			}
			cur = cur.Next()
		}
		return i18n.E("err.netscan.too_many_hosts", MaxTargets)
	}
	// 末段范围 a.b.c.x-n（x、n 都是 0–255 的十进制数）
	if idx := strings.LastIndexByte(lo, '.'); idx >= 0 {
		base := lo[:idx+1]
		lastLo, errA := strconv.ParseUint(lo[idx+1:], 10, 8)
		lastHi, errB := strconv.ParseUint(hi, 10, 8)
		if errA == nil && errB == nil {
			if lastHi < lastLo {
				return i18n.E("err.netscan.range_order", tok)
			}
			start, serr := netip.ParseAddr(base + strconv.FormatUint(lastLo, 10))
			if serr != nil {
				return i18n.E("err.netscan.bad_token", tok)
			}
			cur := start
			for o := lastLo; o <= lastHi; o++ {
				if err := add(cur); err != nil {
					return err
				}
				if o < lastHi {
					cur = cur.Next()
				}
			}
			return nil
		}
	}
	return i18n.E("err.netscan.bad_token", tok)
}

// LocalIPv4Addrs 返回本机当前配置的单播 IPv4 地址（含回环）。存活扫描用它把
// 「目标里包含本机」直接标记为存活：Windows 防火墙默认拦截 ICMP echo 回复，
// 本机 ping 本机的局域网地址经常不通，不特判会出现「自己都不在线」的怪象。
func LocalIPv4Addrs() []netip.Addr {
	ifaces, err := net.Interfaces()
	if err != nil {
		return nil
	}
	var out []netip.Addr
	for _, ifc := range ifaces {
		addrs, err := ifc.Addrs()
		if err != nil {
			continue
		}
		for _, a := range addrs {
			ipn, ok := a.(*net.IPNet)
			if !ok {
				continue
			}
			ip, err := netip.ParseAddr(ipn.IP.String())
			if err != nil || !ip.IsValid() {
				continue
			}
			if ip.Is4() {
				out = append(out, ip)
			} else if ip.Is4In6() {
				out = append(out, ip.Unmap())
			}
		}
	}
	return out
}

// ParsePortSpec 把端口描述解析成去重升序的端口表：单个端口（80）、逗号 / 空格
// 分隔的列表（80,443）、范围（1-1024），三者可混合。端口必须落在 1–65535。
func ParsePortSpec(spec string) ([]uint16, error) {
	fields := scanFields(spec)
	if len(fields) == 0 {
		return nil, i18n.E("err.netscan.ports_empty")
	}
	var out []uint16
	seen := make(map[uint16]struct{}, len(fields))
	add := func(v uint16) error {
		if _, dup := seen[v]; dup {
			return nil
		}
		if len(out) >= MaxPorts {
			return i18n.E("err.netscan.too_many_ports", MaxPorts)
		}
		seen[v] = struct{}{}
		out = append(out, v)
		return nil
	}
	for _, tok := range fields {
		if lo, hi, ok := strings.Cut(tok, "-"); ok {
			a, errA := strconv.ParseUint(lo, 10, 16)
			b, errB := strconv.ParseUint(hi, 10, 16)
			if errA != nil || errB != nil || a == 0 || b == 0 {
				return nil, i18n.E("err.netscan.bad_port", tok)
			}
			if b < a {
				return nil, i18n.E("err.netscan.port_range_order", tok)
			}
			for p := a; p <= b; p++ {
				if err := add(uint16(p)); err != nil {
					return nil, err
				}
			}
			continue
		}
		v, err := strconv.ParseUint(tok, 10, 16)
		if err != nil || v == 0 {
			return nil, i18n.E("err.netscan.bad_port", tok)
		}
		if err := add(uint16(v)); err != nil {
			return nil, err
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out, nil
}

// FormatMS 把往返耗时渲染成毫秒文案（数据输出，语言无关）。
func FormatMS(d time.Duration) string {
	ms := d.Milliseconds()
	if ms < 1 {
		return "<1 ms"
	}
	return strconv.FormatInt(ms, 10) + " ms"
}
