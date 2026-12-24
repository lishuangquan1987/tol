package netscan

import (
	"errors"
	"net/netip"
	"testing"
	"time"

	"github.com/lishuangquan1987/tol/internal/i18n"
)

func mustAddrs(t *testing.T, in string) []netip.Addr {
	t.Helper()
	addrs, err := PlanTargets(in)
	if err != nil {
		t.Fatalf("PlanTargets(%q) error: %v", in, err)
	}
	return addrs
}

func TestPlanTargetsCIDRAndSingles(t *testing.T) {
	addrs := mustAddrs(t, "192.168.1.0/30")
	if len(addrs) != 4 {
		t.Fatalf("want 4 addresses for /30, got %d: %v", len(addrs), addrs)
	}
	want := []string{"192.168.1.0", "192.168.1.1", "192.168.1.2", "192.168.1.3"}
	for i, w := range want {
		if addrs[i].String() != w {
			t.Errorf("addrs[%d] = %s, want %s", i, addrs[i], w)
		}
	}

	addrs = mustAddrs(t, "192.168.1.9 , 192.168.1.2;10.0.0.1\n192.168.1.2")
	if len(addrs) != 3 {
		t.Fatalf("want 3 deduped addresses, got %d: %v", len(addrs), addrs)
	}
	if addrs[0].String() != "10.0.0.1" || addrs[1].String() != "192.168.1.2" || addrs[2].String() != "192.168.1.9" {
		t.Errorf("unexpected sort/dedup result: %v", addrs)
	}

	// 非掩码起始地址的 CIDR 按掩码后的网络展开
	addrs = mustAddrs(t, "192.168.1.77/31")
	if len(addrs) != 2 || addrs[0].String() != "192.168.1.76" || addrs[1].String() != "192.168.1.77" {
		t.Errorf("masked /31 expansion wrong: %v", addrs)
	}
}

func TestPlanTargetsRanges(t *testing.T) {
	addrs := mustAddrs(t, "192.168.1.1-254")
	if len(addrs) != 254 || addrs[0].String() != "192.168.1.1" || addrs[253].String() != "192.168.1.254" {
		t.Fatalf("tail range wrong: n=%d first=%v last=%v", len(addrs), addrs[0], addrs[len(addrs)-1])
	}

	addrs = mustAddrs(t, "10.0.0.5-10.0.0.8")
	if len(addrs) != 4 || addrs[0].String() != "10.0.0.5" || addrs[3].String() != "10.0.0.8" {
		t.Fatalf("full range wrong: %v", addrs)
	}

	// 混合写法 + IPv6 单地址
	addrs = mustAddrs(t, "192.168.0.1-192.168.0.3, 2001:db8::1")
	if len(addrs) != 4 {
		t.Fatalf("mixed input wrong: %v", addrs)
	}
	if addrs[3].String() != "2001:db8::1" {
		t.Errorf("IPv6 single address lost: %v", addrs)
	}
}

// wantI18nKey 断言 err 是带 key 的结构化错误且 key 匹配。
func wantI18nKey(t *testing.T, err error, key string) {
	t.Helper()
	if err == nil {
		t.Fatalf("want error %s, got nil", key)
	}
	var ie *i18n.Error
	if !errors.As(err, &ie) || ie.Key != key {
		t.Fatalf("error = %v (%T), want i18n key %s", err, err, key)
	}
}

func TestPlanTargetsErrors(t *testing.T) {
	cases := []struct {
		in      string
		wantKey string
	}{
		{"", "err.netscan.targets_empty"},
		{"   \n\t ", "err.netscan.targets_empty"},
		{"192.168.1.999", "err.netscan.bad_token"},
		{"not-an-ip", "err.netscan.bad_token"},
		{"192.168.1.0/33", "err.netscan.bad_token"},
		{"10.0.0.5-10.0.0.1", "err.netscan.range_order"},
		{"192.168.1.9-2", "err.netscan.range_order"},
		{"2001:db8::/64", "err.netscan.v6_prefix"},
		{"10.0.0.0/8", "err.netscan.too_many_hosts"},
		{"0.0.0.0-255.255.255.255", "err.netscan.too_many_hosts"},
	}
	for _, c := range cases {
		_, err := PlanTargets(c.in)
		if err == nil {
			t.Errorf("PlanTargets(%q): want error %s, got nil", c.in, c.wantKey)
			continue
		}
		wantI18nKey(t, err, c.wantKey)
	}

	// 上限：MaxTargets 个地址合法，多一个报错
	big := "192.168.0.0/16"
	addrs, err := PlanTargets(big)
	if err != nil || len(addrs) != 65536 {
		t.Fatalf("/16 should expand to %d addresses, got n=%d err=%v", MaxTargets, len(addrs), err)
	}
}

func TestParsePortSpec(t *testing.T) {
	ports, err := ParsePortSpec("443, 80 8080;22")
	if err != nil {
		t.Fatalf("ParsePortSpec error: %v", err)
	}
	if len(ports) != 4 || ports[0] != 22 || ports[1] != 80 || ports[2] != 443 || ports[3] != 8080 {
		t.Fatalf("ports wrong: %v", ports)
	}

	ports, err = ParsePortSpec("1-3, 3-5")
	if err != nil {
		t.Fatalf("range parse error: %v", err)
	}
	if len(ports) != 5 || ports[0] != 1 || ports[4] != 5 {
		t.Fatalf("overlapping ranges should dedupe: %v", ports)
	}

	ports, err = ParsePortSpec("65535")
	if err != nil || len(ports) != 1 || ports[0] != 65535 {
		t.Fatalf("65535 should be valid: %v %v", ports, err)
	}

	if _, err := ParsePortSpec("1-65535"); err != nil {
		t.Fatalf("full range should be valid: %v", err)
	}
}

func TestParsePortSpecErrors(t *testing.T) {
	cases := map[string]string{
		"":        "err.netscan.ports_empty",
		"  ":      "err.netscan.ports_empty",
		"0":       "err.netscan.bad_port",
		"65536":   "err.netscan.bad_port",
		"80,x":    "err.netscan.bad_port",
		"0-10":    "err.netscan.bad_port",
		"10-0":    "err.netscan.bad_port",
		"80-70":   "err.netscan.port_range_order",
		"65535-1": "err.netscan.port_range_order",
		"1-65536": "err.netscan.bad_port",
	}
	for in, want := range cases {
		_, err := ParsePortSpec(in)
		if err == nil {
			t.Errorf("ParsePortSpec(%q): want error, got nil", in)
			continue
		}
		wantI18nKey(t, err, want)
	}
}

func TestCommonPortsPreset(t *testing.T) {
	ports := CommonPorts()
	if len(ports) < 50 {
		t.Fatalf("common ports preset too small: %d", len(ports))
	}
	for i := 1; i < len(ports); i++ {
		if ports[i] <= ports[i-1] {
			t.Fatalf("common ports not strictly ascending at %d: %v", i, ports)
		}
	}
	found := map[uint16]bool{}
	for _, p := range ports {
		found[p] = true
		if p == 0 || p > 65535 {
			t.Errorf("invalid common port %d", p)
		}
	}
	for _, want := range []uint16{22, 80, 443, 445, 3306, 3389, 6379, 8080} {
		if !found[want] {
			t.Errorf("common ports missing %d", want)
		}
	}
}

func TestServiceName(t *testing.T) {
	cases := map[uint16]string{
		22:    "ssh",
		80:    "http",
		443:   "https",
		445:   "smb",
		3306:  "mysql",
		3389:  "rdp",
		6379:  "redis",
		27017: "mongodb",
	}
	for port, want := range cases {
		if got := ServiceName(port); got != want {
			t.Errorf("ServiceName(%d) = %q, want %q", port, got, want)
		}
	}
	for _, p := range CommonPorts() {
		if ServiceName(p) == "" {
			t.Errorf("common port %d has no service name", p)
		}
	}
	if ServiceName(1) != "" {
		t.Errorf("port 1 should be unknown, got %q", ServiceName(1))
	}
}

func TestFormatMS(t *testing.T) {
	cases := []struct {
		d    time.Duration
		want string
	}{
		{time.Duration(0), "<1 ms"},
		{300 * time.Microsecond, "<1 ms"},
		{3 * time.Millisecond, "3 ms"},
		{1500 * time.Millisecond, "1500 ms"},
	}
	for _, c := range cases {
		if got := FormatMS(c.d); got != c.want {
			t.Errorf("FormatMS(%v) = %q, want %q", c.d, got, c.want)
		}
	}
}
