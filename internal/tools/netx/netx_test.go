package netx

import (
	"strings"
	"testing"
)

func TestParseURL(t *testing.T) {
	p, err := ParseURL("https://u:p@example.com:8080/a/b?x=1&y=%E4%B8%AD&flag#frag")
	if err != nil {
		t.Fatal(err)
	}
	if p.Scheme != "https" || p.Host != "example.com" || p.Port != "8080" || p.Path != "/a/b" || p.Fragment != "frag" {
		t.Fatalf("parts: %+v", p)
	}
	if len(p.Query) != 3 || p.Query[1].Value != "中" || p.Query[2].Value != "" {
		t.Fatalf("query: %+v", p.Query)
	}
	if _, err := ParseURL("   "); err == nil {
		t.Fatal("empty should error")
	}
	if _, err := ParseURL("http://[::1"); err == nil {
		t.Fatal("bad url should error")
	}
}

func TestCIDR(t *testing.T) {
	info, err := ParseCIDR("192.168.1.10/24 192.168.1.200")
	if err != nil {
		t.Fatal(err)
	}
	if info.Network != "192.168.1.0" || info.Broadcast != "192.168.1.255" || info.Mask != "255.255.255.0" {
		t.Fatalf("info: %+v", info)
	}
	if info.Hosts != "254" || info.RangeFrom != "192.168.1.1" || info.RangeTo != "192.168.1.254" {
		t.Fatalf("hosts: %+v", info)
	}
	if info.Contains == nil || !*info.Contains {
		t.Fatalf("contains: %+v", info.Contains)
	}
	info6, err := ParseCIDR("2001:db8::/32")
	if err != nil {
		t.Fatal(err)
	}
	if info6.Version != 128 || !strings.HasPrefix(info6.Network, "2001:db8:") {
		t.Fatalf("v6: %+v", info6)
	}
	if _, err := ParseCIDR("nope"); err == nil {
		t.Fatal("bad cidr should error")
	}
	if _, err := ParseCIDR("10.0.0.0/8 not-an-ip"); err == nil {
		t.Fatal("bad check ip should error")
	}
}

func TestCIDRIPv6Edge(t *testing.T) {
	info, err := ParseCIDR("2001:db8::1/128")
	if err != nil {
		t.Fatal(err)
	}
	if info.RangeFrom != "2001:db8::1" || info.RangeTo != "2001:db8::1" || info.Hosts != "1" {
		t.Fatalf("/128: %+v", info)
	}
	info2, err := ParseCIDR("2001:db8::/127")
	if err != nil {
		t.Fatal(err)
	}
	if info2.RangeFrom != "2001:db8::1" || info2.RangeTo != "2001:db8::1" || info2.Hosts != "2" {
		t.Fatalf("/127: %+v", info2)
	}
}
