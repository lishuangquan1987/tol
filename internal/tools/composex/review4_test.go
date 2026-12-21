package composex

import (
	"errors"
	"strings"
	"testing"

	"github.com/lishuangquan1987/tol/internal/i18n"
)

func TestFixBNetworkAttachmentRoundTrip(t *testing.T) {
	// 全组合：多 alias + IPv4 + IPv6 + 多 link-local + 合法优先级的网络级 mac_address。
	src := `
services:
  web:
    image: nginx:alpine
    networks:
      frontend:
        aliases:
          - web
          - www
        ipv4_address: 172.18.0.5
        ipv6_address: "2001:db8::5"
        link_local_ips:
          - 169.254.1.1
          - "fe80::1"
        priority: 100
        gw_priority: 2
        mac_address: "02:42:ac:11:00:02"
`
	run1, err := ComposeToRun(src)
	if err != nil {
		t.Fatalf("network attachment compose should convert: %v", err)
	}
	if strings.Contains(run1, "map[") {
		t.Fatalf("map[...] leaked:\n%s", run1)
	}
	wants := []string{
		"--network frontend",
		"--network-alias web",
		"--network-alias www",
		"--ip 172.18.0.5",
		"--ip6 2001:db8::5",
		"--link-local-ip 169.254.1.1",
		"--link-local-ip fe80::1",
		"--mac-address 02:42:ac:11:00:02",
	}
	for _, want := range wants {
		if !strings.Contains(run1, want) {
			t.Errorf("run1 missing %q in:\n%s", want, run1)
		}
	}
	for _, notWant := range []string{"priority", "gw_priority"} {
		if strings.Contains(run1, notWant) {
			t.Errorf("priority/gw_priority should not become docker run flags:\n%s", run1)
		}
	}
	for _, flag := range []string{"--network-alias", "--link-local-ip", "--ip ", "--ip6 ", "--mac-address"} {
		wantCount := 1
		if flag == "--network-alias" || flag == "--link-local-ip" {
			wantCount = 2
		}
		if got := strings.Count(run1, flag); got != wantCount {
			t.Errorf("count(%q) = %d, want %d in:\n%s", flag, got, wantCount, run1)
		}
	}

	// 回环 1：docker run → Compose。网络附件写入 networks.frontend 并清空 network_mode。
	yaml2, err := RunToCompose(run1)
	if err != nil {
		t.Fatalf("RunToCompose(attachment run) failed: %v\n%s", err, run1)
	}
	if strings.Contains(yaml2, "map[") {
		t.Fatalf("map[...] leaked into YAML:\n%s", yaml2)
	}
	if strings.Contains(yaml2, "network_mode:") {
		t.Fatalf("network_mode should be cleared when networks.<name> attachments are emitted:\n%s", yaml2)
	}
	svc2 := fixBDecodeComposeService(t, yaml2)
	nets, ok := svc2["networks"].(map[string]any)
	if !ok {
		t.Fatalf("yaml networks missing:\n%s", yaml2)
	}
	att, ok := nets["frontend"].(map[string]any)
	if !ok || len(nets) != 1 {
		t.Fatalf("yaml networks.frontend missing: %#v\n%s", nets, yaml2)
	}
	aliases := asStringList(att["aliases"])
	if len(aliases) != 2 || aliases[0] != "web" || aliases[1] != "www" {
		t.Fatalf("aliases roundtrip = %#v", att["aliases"])
	}
	if asString(att["ipv4_address"]) != "172.18.0.5" || asString(att["ipv6_address"]) != "2001:db8::5" {
		t.Fatalf("IPs roundtrip = %#v", att)
	}
	ll := asStringList(att["link_local_ips"])
	if len(ll) != 2 || ll[0] != "169.254.1.1" || ll[1] != "fe80::1" {
		t.Fatalf("link_local_ips roundtrip = %#v", att["link_local_ips"])
	}
	// 网络级 mac_address 反向落到顶层 mac_address（docker run --mac-address 是全局参数）。
	if got := asString(svc2["mac_address"]); got != "02:42:ac:11:00:02" {
		t.Fatalf("mac_address roundtrip = %q\n%s", got, yaml2)
	}

	// 回环 2：Compose → docker run，参数与第一次完全一致（两次往返稳定）。
	run2, err := ComposeToRun(yaml2)
	if err != nil {
		t.Fatalf("second ComposeToRun failed: %v\n%s", err, yaml2)
	}
	if run2 != run1 {
		t.Fatalf("second roundtrip run changed:\n--- first ---\n%s\n--- second ---\n%s", run1, run2)
	}

	// 单 alias 场景。
	singleSrc := `
services:
  app:
    image: alpine
    networks:
      frontend:
        aliases:
          - only
`
	singleRun, err := ComposeToRun(singleSrc)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(singleRun, "--network frontend") || !strings.Contains(singleRun, "--network-alias only") || strings.Count(singleRun, "--network-alias") != 1 {
		t.Fatalf("single alias run:\n%s", singleRun)
	}
	singleYAML, err := RunToCompose(singleRun)
	if err != nil {
		t.Fatalf("single alias RunToCompose: %v\n%s", err, singleRun)
	}
	singleSvc := fixBDecodeComposeService(t, singleYAML)
	singleAtt := singleSvc["networks"].(map[string]any)["frontend"].(map[string]any)
	if got := asStringList(singleAtt["aliases"]); len(got) != 1 || got[0] != "only" {
		t.Fatalf("single alias roundtrip = %#v", singleAtt["aliases"])
	}
	singleRun2, err := ComposeToRun(singleYAML)
	if err != nil || singleRun2 != singleRun {
		t.Fatalf("single alias second roundtrip: err=%v\n%s\n---\n%s", err, singleRun, singleRun2)
	}

	// 附件选项出现在 --network 之前（pending 顺序无关），且 --net 别名同样有效。
	for _, cmd := range []string{
		`docker run --network-alias web --ip 172.18.0.5 --network frontend nginx:alpine`,
		`docker run --link-local-ip 169.254.1.1 --ip6 2001:db8::5 --net frontend nginx:alpine`,
	} {
		out, err := RunToCompose(cmd)
		if err != nil {
			t.Fatalf("%q: %v", cmd, err)
		}
		svc := fixBDecodeComposeService(t, out)
		if _, ok := svc["networks"].(map[string]any)["frontend"]; !ok || svc["network_mode"] != nil {
			t.Fatalf("%q should set networks.frontend without network_mode:\n%s", cmd, out)
		}
		back, err := ComposeToRun(out)
		if err != nil {
			t.Fatalf("%q roundtrip: %v", cmd, err)
		}
		if !strings.Contains(back, "--network frontend") {
			t.Fatalf("%q roundtrip missing --network frontend:\n%s", cmd, back)
		}
	}
}

func TestFixBNetworkAttachmentErrors(t *testing.T) {
	// 无 --network 或 --network 为特殊模式时，任何附件参数都必须报本地化新错误，不能静默丢。
	orphans := []string{
		`docker run --ip 172.18.0.5 nginx:alpine`,
		`docker run --ip6 2001:db8::5 nginx:alpine`,
		`docker run --link-local-ip 169.254.1.1 nginx:alpine`,
		`docker run --network-alias web nginx:alpine`,
		`docker run --network-alias web --ip 172.18.0.5 nginx:alpine`,
		`docker run --network host --ip 172.18.0.5 nginx:alpine`,
		`docker run --network host --network-alias web nginx:alpine`,
		`docker run --network none --ip 172.18.0.5 nginx:alpine`,
		`docker run --network bridge --ip 172.18.0.5 nginx:alpine`,
		`docker run --network default --ip6 2001:db8::5 nginx:alpine`,
		`docker run --network container:db --link-local-ip 169.254.1.1 nginx:alpine`,
		`docker run --network service:api --ip 172.18.0.5 nginx:alpine`,
	}
	for _, cmd := range orphans {
		out, err := RunToCompose(cmd)
		if out != "" {
			t.Errorf("%q: expected empty output on error, got %q", cmd, out)
		}
		fixBComposeKey(t, err, "err.compose.network_attachment")
		var ie *i18n.Error
		if errors.As(err, &ie) {
			for _, msg := range []string{ie.Localize(i18n.ZhHans), ie.Localize(i18n.En)} {
				if strings.Contains(msg, "err.compose") || strings.Contains(msg, "map[") {
					t.Errorf("%q: bad localized error %q", cmd, msg)
				}
				if !strings.Contains(msg, "--network") {
					t.Errorf("%q: error should mention --network: %q", cmd, msg)
				}
			}
			zh, en := ie.Localize(i18n.ZhHans), ie.Localize(i18n.En)
			if !strings.Contains(zh, "普通") || !strings.Contains(en, "user-defined") {
				t.Errorf("new key should explain ordinary network name: zh=%q en=%q", zh, en)
			}
		}
	}

	// 非法 IP / 空 alias 本地化报错（err.compose.value，中英文含选项与参数值，不裸 key）。
	invalidIPs := []struct {
		cmd  string
		flag string
		val  string
	}{
		{`docker run --network mynet --ip 2001:db8::1 nginx:alpine`, "--ip", "2001:db8::1"},
		{`docker run --network mynet --ip not-an-ip nginx:alpine`, "--ip", "not-an-ip"},
		{`docker run --network mynet --ip 999.1.1.1 nginx:alpine`, "--ip", "999.1.1.1"},
		{`docker run --network mynet --ip6 172.18.0.5 nginx:alpine`, "--ip6", "172.18.0.5"},
		{`docker run --network mynet --ip6 nope nginx:alpine`, "--ip6", "nope"},
		{`docker run --network mynet --link-local-ip not-an-ip nginx:alpine`, "--link-local-ip", "not-an-ip"},
		{`docker run --network mynet --network-alias "" nginx:alpine`, "--network-alias", ""},
		{`docker run --mac-address zz:zz nginx:alpine`, "--mac-address", "zz:zz"},
	}
	for _, tc := range invalidIPs {
		out, err := RunToCompose(tc.cmd)
		if out != "" {
			t.Errorf("%q: expected empty output, got %q", tc.cmd, out)
		}
		fixBComposeKey(t, err, "err.compose.value")
		var ie *i18n.Error
		if errors.As(err, &ie) {
			zh, en := ie.Localize(i18n.ZhHans), ie.Localize(i18n.En)
			for _, msg := range []string{zh, en} {
				if !strings.Contains(msg, tc.flag) || strings.Contains(msg, "err.compose") || strings.Contains(msg, "map[") {
					t.Errorf("%q: bad localized error %q", tc.cmd, msg)
				}
				if tc.val != "" && !strings.Contains(msg, tc.val) {
					t.Errorf("%q: error should include value %q: %q", tc.cmd, tc.val, msg)
				}
			}
		}
	}

	// 无附件的普通 --network 保持 network_mode 兼容输出。
	for _, netName := range []string{"mynet", "host", "none", "bridge"} {
		out, err := RunToCompose("docker run --network " + netName + " nginx:alpine")
		if err != nil {
			t.Fatalf("plain --network %s: %v", netName, err)
		}
		svc := fixBDecodeComposeService(t, out)
		if got := asString(svc["network_mode"]); got != netName {
			t.Fatalf("plain --network %s: network_mode = %q\n%s", netName, got, out)
		}
		if _, hasNets := svc["networks"]; hasNets {
			t.Fatalf("plain --network %s should not emit networks map:\n%s", netName, out)
		}
	}
}

func TestFixBMACAddressAndPriorityOptions(t *testing.T) {
	// 顶层 mac_address 读取并规范化，正向 --mac-address 回环不丢。
	for _, topMAC := range []string{`"02:42:AC:11:00:02"`, `"02-42-ac-11-00-02"`} {
		src := "services:\n  app:\n    image: alpine\n    mac_address: " + topMAC + "\n"
		out, err := ComposeToRun(src)
		if err != nil {
			t.Fatalf("top-level mac %s: %v", topMAC, err)
		}
		if !strings.Contains(out, "--mac-address 02:42:ac:11:00:02") || strings.Count(out, "--mac-address") != 1 {
			t.Fatalf("top-level mac %s output:\n%s", topMAC, out)
		}
		yaml2, err := RunToCompose(out)
		if err != nil {
			t.Fatalf("RunToCompose --mac-address: %v\n%s", err, out)
		}
		svc := fixBDecodeComposeService(t, yaml2)
		if got := asString(svc["mac_address"]); got != "02:42:ac:11:00:02" {
			t.Fatalf("mac_address roundtrip = %q\n%s", got, yaml2)
		}
		out2, err := ComposeToRun(yaml2)
		if err != nil || out2 != out {
			t.Fatalf("mac roundtrip changed: err=%v\n%s\n---\n%s", err, out, out2)
		}
	}

	// 顶层与网络级 mac_address 相同（规范化后）：只输出一次，不冲突。
	same := `
services:
  app:
    image: alpine
    mac_address: "02:42:AC:11:00:02"
    networks:
      frontend:
        mac_address: "02-42-ac-11-00-02"
        priority: 100
        gw_priority: 2
`
	out, err := ComposeToRun(same)
	if err != nil {
		t.Fatalf("same top/network MAC should be accepted: %v", err)
	}
	if strings.Count(out, "--mac-address") != 1 || !strings.Contains(out, "--mac-address 02:42:ac:11:00:02") {
		t.Fatalf("same MAC should emit one --mac-address:\n%s", out)
	}
	// 只有网络级 mac_address 时同样输出 --mac-address，并反向落到顶层 mac_address。
	netOnly := `
services:
  app:
    image: alpine
    networks:
      frontend:
        mac_address: "02:42:ac:11:00:09"
`
	out, err = ComposeToRun(netOnly)
	if err != nil || !strings.Contains(out, "--mac-address 02:42:ac:11:00:09") {
		t.Fatalf("network-only MAC: out=%q err=%v", out, err)
	}
	yaml2, err := RunToCompose(out)
	if err != nil {
		t.Fatal(err)
	}
	if got := asString(fixBDecodeComposeService(t, yaml2)["mac_address"]); got != "02:42:ac:11:00:09" {
		t.Fatalf("network-only MAC reverse mac_address = %q\n%s", got, yaml2)
	}
	if out2, err := ComposeToRun(yaml2); err != nil || out2 != out {
		t.Fatalf("network-only MAC roundtrip changed: err=%v\n%s\n---\n%s", err, out, out2)
	}

	// 顶层与网络级 mac_address 不同：明确本地化冲突错误。
	conflict := `
services:
  app:
    image: alpine
    mac_address: "02:42:ac:11:00:02"
    networks:
      frontend:
        mac_address: "02:42:ac:11:00:03"
`
	_, err = ComposeToRun(conflict)
	fixBComposeKey(t, err, "err.compose.field")
	var ie *i18n.Error
	if errors.As(err, &ie) {
		for _, msg := range []string{ie.Localize(i18n.ZhHans), ie.Localize(i18n.En)} {
			if !strings.Contains(msg, "mac_address") || !strings.Contains(msg, "app") || !strings.Contains(msg, "frontend") ||
				strings.Contains(msg, "map[") || strings.Contains(msg, "err.compose") {
				t.Errorf("MAC conflict error bad: %q", msg)
			}
		}
	}

	// 非法 MAC（顶层 / 网络级 / 非标量）本地化 err.compose.field，含字段名、不泄漏 map[。
	badMACs := map[string]string{
		"top-invalid": `
services:
  app:
    image: alpine
    mac_address: "zz:zz"
`,
		"network-invalid": `
services:
  app:
    image: alpine
    networks:
      frontend:
        mac_address: "not-a-mac"
`,
		"top-nested": `
services:
  app:
    image: alpine
    mac_address:
      addr: "02:42:ac:11:00:02"
`,
	}
	for name, src := range badMACs {
		out, err := ComposeToRun(src)
		if err == nil || out != "" {
			t.Errorf("%s: expected error with empty output, got out=%q err=%v", name, out, err)
			continue
		}
		fixBComposeKey(t, err, "err.compose.field")
		if errors.As(err, &ie) {
			for _, msg := range []string{ie.Localize(i18n.ZhHans), ie.Localize(i18n.En)} {
				if !strings.Contains(msg, "mac_address") || strings.Contains(msg, "map[") || strings.Contains(msg, "err.compose") {
					t.Errorf("%s: bad localized error %q", name, msg)
				}
			}
		}
	}

	// priority/gw_priority 为合法 Compose 选项：放行忽略，不产生 docker run 参数；
	// driver_opts 仍明确报错（边界由 docs 说明）。
	priorityOnly := `
services:
  app:
    image: alpine
    networks:
      frontend:
        priority: 100
        gw_priority: 2
`
	out, err = ComposeToRun(priorityOnly)
	if err != nil || !strings.Contains(out, "--network frontend") || strings.Contains(out, "map[") {
		t.Fatalf("priority/gw_priority should be ignored: out=%q err=%v", out, err)
	}
	driverOpts := `
services:
  app:
    image: alpine
    networks:
      frontend:
        driver_opts:
          com.example.opt: value
`
	_, err = ComposeToRun(driverOpts)
	fixBComposeKey(t, err, "err.compose.field")
}
