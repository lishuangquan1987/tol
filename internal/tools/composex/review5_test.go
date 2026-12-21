package composex

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"testing"

	"github.com/lishuangquan1987/tol/internal/i18n"
)

func TestFixBSpecialNetworkAttachmentsRejected(t *testing.T) {
	// 特殊网络名（default/host/none/bridge/container:*/service:*）不能承载网络附件：
	// ComposeToRun 必须与 RunToCompose 对称地返回 err.compose.network_attachment 且无输出，
	// 不能输出反向自身会拒绝的 `--network host --network-alias web` 之类组合。
	cases := []struct {
		network string
		options string
	}{
		{"default", "aliases: [web]"},
		{"host", "aliases: [web]"},
		{"host", "ipv4_address: 172.18.0.5"},
		{"none", "ipv6_address: \"2001:db8::1\""},
		{"none", "aliases: [web]"},
		{"bridge", "link_local_ips: [169.254.1.1]"},
		{"bridge", "aliases: [web]\n        ipv4_address: 172.18.0.5"},
		{"container:db", "aliases: [web]"},
		{"container:db", "ipv4_address: 172.18.0.5"},
		{"service:api", "link_local_ips: [\"fe80::1\"]"},
		{"service:api", "aliases: [web]\n        ipv6_address: \"2001:db8::1\"\n        ipv4_address: 172.18.0.5\n        link_local_ips: [169.254.1.1]"},
		{"default", "mac_address: \"02:42:ac:11:00:02\""},
		{"host", "mac_address: \"02:42:ac:11:00:03\"\n        aliases: [web]"},
	}
	for _, tc := range cases {
		src := fmt.Sprintf("services:\n  app:\n    image: nginx:alpine\n    networks:\n      %q:\n        %s\n", tc.network, tc.options)
		out, err := ComposeToRun(src)
		if out != "" {
			t.Errorf("%s [%s]: expected empty output on error, got %q", tc.network, tc.options, out)
		}
		fixBComposeKey(t, err, "err.compose.network_attachment")
		var ie *i18n.Error
		if !errors.As(err, &ie) {
			t.Errorf("%s [%s]: expected *i18n.Error, got %T", tc.network, tc.options, err)
			continue
		}
		zh, en := ie.Localize(i18n.ZhHans), ie.Localize(i18n.En)
		for _, msg := range []string{zh, en} {
			if !strings.Contains(msg, "--network") || strings.Contains(msg, "map[") || strings.Contains(msg, "err.compose") {
				t.Errorf("%s [%s]: bad localized error %q", tc.network, tc.options, msg)
			}
		}
	}

	// 反向对称：等价的 docker run（特殊网络 + 附件）同样被 RunToCompose 拒绝为同一 key，
	// 不会出现正向输出反向拒的断链。
	for _, special := range []string{"default", "host", "none", "bridge", "container:db", "service:api"} {
		_, err := RunToCompose("docker run --network " + special + " --network-alias web nginx:alpine")
		fixBComposeKey(t, err, "err.compose.network_attachment")
	}

	// 纯无附件特殊网络仍保持兼容：network_mode 写法、networks 空映射 / 仅 priority 写法、
	// 以及 networks 列表写法都只输出 --network，不报附件错误；回环为 network_mode 后仍稳定。
	for _, netName := range []string{"default", "host", "none", "bridge", "container:db", "service:api"} {
		modeSrc := "services:\n  app:\n    image: nginx:alpine\n    network_mode: " + strconv.Quote(netName) + "\n"
		out, err := ComposeToRun(modeSrc)
		if err != nil {
			t.Fatalf("network_mode %q without attachments should work: %v", netName, err)
		}
		if !strings.Contains(out, "--network "+netName) || strings.Contains(out, "--network-alias") || strings.Contains(out, "map[") {
			t.Fatalf("network_mode %q output:\n%s", netName, out)
		}

		listSrc := "services:\n  app:\n    image: nginx:alpine\n    networks:\n      - " + strconv.Quote(netName) + "\n"
		out, err = ComposeToRun(listSrc)
		if err != nil {
			t.Fatalf("networks list [%q] without attachments should work: %v", netName, err)
		}
		if !strings.Contains(out, "--network "+netName) || strings.Contains(out, "--network-alias") || strings.Contains(out, "map[") {
			t.Fatalf("networks list [%q] output:\n%s", netName, out)
		}

		for _, entry := range []string{
			fmt.Sprintf("      %q: {}\n", netName),
			fmt.Sprintf("      %q: {priority: 100, gw_priority: 2}\n", netName),
		} {
			src := "services:\n  app:\n    image: nginx:alpine\n    networks:\n" + entry
			out, err := ComposeToRun(src)
			if err != nil {
				t.Fatalf("%s no-options map should work: %v\n%s", netName, err, src)
			}
			if !strings.Contains(out, "--network "+netName) || strings.Contains(out, "--network-alias") || strings.Contains(out, "--ip ") || strings.Contains(out, "map[") {
				t.Fatalf("%s no-options map output:\n%s", netName, out)
			}
			yaml2, err := RunToCompose(out)
			if err != nil {
				t.Fatalf("%s no-options map reverse: %v\n%s", netName, err, out)
			}
			svc := fixBDecodeComposeService(t, yaml2)
			if got := asString(svc["network_mode"]); got != netName {
				t.Fatalf("%s no-options map reverse network_mode = %q\n%s", netName, got, yaml2)
			}
			back, err := ComposeToRun(yaml2)
			if err != nil || back != out {
				t.Fatalf("%s no-options map second roundtrip changed: err=%v\n--- first ---\n%s\n--- second ---\n%s", netName, err, out, back)
			}
		}
	}

	// 边界：顶层 mac_address 是服务级字段（不属于网络附件），特殊网络无网络级附件时仍可
	// 输出 --network + --mac-address 并稳定回环（反向为 network_mode + 顶层 mac_address）。
	topMacSrc := "services:\n  app:\n    image: nginx:alpine\n    network_mode: default\n    mac_address: \"02:42:ac:11:00:02\"\n"
	out, err := ComposeToRun(topMacSrc)
	if err != nil {
		t.Fatalf("special network + top-level MAC should work: %v", err)
	}
	if !strings.Contains(out, "--network default") || !strings.Contains(out, "--mac-address 02:42:ac:11:00:02") || strings.Contains(out, "--network-alias") {
		t.Fatalf("special network + top-level MAC output:\n%s", out)
	}
	yaml2, err := RunToCompose(out)
	if err != nil {
		t.Fatalf("special network + top-level MAC reverse: %v\n%s", err, out)
	}
	back, err := ComposeToRun(yaml2)
	if err != nil || back != out {
		t.Fatalf("special network + top-level MAC second roundtrip changed: err=%v\n--- first ---\n%s\n--- second ---\n%s", err, out, back)
	}

	// 合法用户自定义网络附件回环保持（回归）。
	legal := `
services:
  app:
    image: nginx:alpine
    networks:
      frontend:
        aliases: [web, www]
        ipv4_address: 172.18.0.5
        ipv6_address: "2001:db8::5"
        link_local_ips: [169.254.1.1]
`
	run1, err := ComposeToRun(legal)
	if err != nil {
		t.Fatalf("legal custom network attachment: %v", err)
	}
	for _, want := range []string{"--network frontend", "--network-alias web", "--network-alias www", "--ip 172.18.0.5", "--ip6 2001:db8::5", "--link-local-ip 169.254.1.1"} {
		if !strings.Contains(run1, want) {
			t.Fatalf("legal custom run missing %q:\n%s", want, run1)
		}
	}
	legalYAML, err := RunToCompose(run1)
	if err != nil {
		t.Fatalf("legal reverse: %v\n%s", err, run1)
	}
	run2, err := ComposeToRun(legalYAML)
	if err != nil || run2 != run1 {
		t.Fatalf("legal custom second roundtrip changed: err=%v\n--- first ---\n%s\n--- second ---\n%s", err, run1, run2)
	}
}
