// Package netx 提供 URL 拆解与 CIDR / 子网计算。
package netx

import (
	"fmt"
	"math/big"
	"net/netip"
	"net/url"
	"strings"

	"github.com/lishuangquan1987/tol/internal/i18n"
)

// QueryParam 是一个 query 参数（保留原始顺序，值为解码后的文本）。
type QueryParam struct {
	Key   string
	Value string
}

// URLParts 是 URL 的拆解结果。
type URLParts struct {
	Scheme   string
	User     string
	Host     string
	Port     string
	Path     string
	Fragment string
	Query    []QueryParam
}

// ParseURL 拆解 URL。
func ParseURL(raw string) (URLParts, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return URLParts{}, i18n.E("err.net.url_empty")
	}
	u, err := url.Parse(raw)
	if err != nil {
		return URLParts{}, i18n.E("err.net.url_parse", err)
	}
	p := URLParts{
		Scheme:   u.Scheme,
		Host:     u.Hostname(),
		Port:     u.Port(),
		Path:     u.Path,
		Fragment: u.Fragment,
	}
	if u.User != nil {
		p.User = u.User.String()
	}
	if u.RawQuery != "" {
		for _, part := range strings.Split(u.RawQuery, "&") {
			if part == "" {
				continue
			}
			k, v, _ := strings.Cut(part, "=")
			dk, err1 := url.QueryUnescape(k)
			if err1 != nil {
				dk = k
			}
			dv, err2 := url.QueryUnescape(v)
			if err2 != nil {
				dv = v
			}
			p.Query = append(p.Query, QueryParam{Key: dk, Value: dv})
		}
	}
	return p, nil
}

// CIDRInfo 是子网计算结果。
type CIDRInfo struct {
	Input     string
	Prefix    string
	Network   string
	Broadcast string
	Mask      string
	Hosts     string
	RangeFrom string
	RangeTo   string
	Version   int
	Contains  *bool
	CheckIP   string
}

// ParseCIDR 解析 CIDR（或单个 IP）并计算子网信息；输入第二段可作为包含检查的 IP。
func ParseCIDR(input string) (CIDRInfo, error) {
	fields := strings.Fields(strings.TrimSpace(input))
	if len(fields) == 0 {
		return CIDRInfo{}, i18n.E("err.net.cidr_invalid", input)
	}
	first := fields[0]
	var pfx netip.Prefix
	if strings.Contains(first, "/") {
		p, err := netip.ParsePrefix(first)
		if err != nil {
			return CIDRInfo{}, i18n.E("err.net.cidr_invalid", first)
		}
		pfx = p.Masked()
	} else {
		ip, err := netip.ParseAddr(first)
		if err != nil {
			return CIDRInfo{}, i18n.E("err.net.cidr_invalid", first)
		}
		pfx = netip.PrefixFrom(ip, ip.BitLen())
	}
	info := CIDRInfo{
		Input:   first,
		Prefix:  pfx.String(),
		Version: pfx.Addr().BitLen(),
	}
	bits := pfx.Addr().BitLen()
	network := pfx.Masked().Addr()
	bcast := lastAddr(pfx)
	info.Network = network.String()
	info.Broadcast = bcast.String()
	info.Mask = maskString(pfx)
	hosts, from, to := hostInfo(pfx)
	info.Hosts = hosts
	info.RangeFrom = from
	info.RangeTo = to
	if len(fields) > 1 {
		check, err := netip.ParseAddr(fields[1])
		if err != nil {
			return CIDRInfo{}, i18n.E("err.net.ip_invalid", fields[1])
		}
		ok := pfx.Contains(check)
		info.Contains = &ok
		info.CheckIP = check.String()
	}
	_ = bits
	return info, nil
}

func lastAddr(p netip.Prefix) netip.Addr {
	addr := p.Masked().Addr()
	bits := addr.BitLen()
	raw := addr.AsSlice()
	hostBits := bits - p.Bits()
	for i := 0; i < hostBits; i++ {
		byteIdx := len(raw) - 1 - i/8
		raw[byteIdx] |= 1 << uint(i%8)
	}
	last, _ := netip.AddrFromSlice(raw)
	return last
}

func maskString(p netip.Prefix) string {
	bits := p.Addr().BitLen()
	raw := make([]byte, bits/8)
	for i := 0; i < bits; i++ {
		if i < p.Bits() {
			raw[i/8] |= 1 << uint(7-i%8)
		}
	}
	if bits == 32 {
		ip := netip.AddrFrom4([4]byte(raw))
		return ip.String()
	}
	ip := netip.AddrFrom16([16]byte(raw))
	return ip.String()
}

func hostInfo(p netip.Prefix) (hosts, from, to string) {
	bits := p.Addr().BitLen()
	hostBits := bits - p.Bits()
	total := new(big.Int).Lsh(big.NewInt(1), uint(hostBits))
	netAddr := p.Masked().Addr()
	last := lastAddr(p)
	if bits == 32 {
		if p.Bits() >= 31 {
			// /31 点对点 2 个地址，/32 单主机 1 个地址
			hosts = total.String()
			return hosts, netAddr.String(), last.String()
		}
		h := new(big.Int).Sub(total, big.NewInt(2))
		first4 := netAddr.As4()
		first4[3]++
		last4 := last.As4()
		last4[3]--
		return h.String(), netip.AddrFrom4(first4).String(), netip.AddrFrom4(last4).String()
	}
	// IPv6：给总地址数（/128 是单主机；/127 两个地址；其余从网络地址 +1 到末地址）
	hosts = total.String()
	if p.Bits() >= 127 {
		first := netAddr.String()
		if p.Bits() == 127 {
			first16 := netAddr.As16()
			first16[15]++
			first = netip.AddrFrom16(first16).String()
		}
		return hosts, first, last.String()
	}
	first16 := netAddr.As16()
	first16[15]++
	return hosts, netip.AddrFrom16(first16).String(), last.String()
}

// Contains 检查 ip 是否在给定 CIDR 内（供测试与外部调用）。
func Contains(cidr, ip string) (bool, error) {
	p, err := netip.ParsePrefix(cidr)
	if err != nil {
		return false, i18n.E("err.net.cidr_invalid", cidr)
	}
	a, err := netip.ParseAddr(ip)
	if err != nil {
		return false, i18n.E("err.net.ip_invalid", ip)
	}
	return p.Contains(a), nil
}

var _ = fmt.Sprint
