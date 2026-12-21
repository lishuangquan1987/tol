package composex

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"testing"

	"github.com/lishuangquan1987/tol/internal/i18n"
)

func TestFixBComposeToRunNetworkAttachments(t *testing.T) {
	// 单网络 map 的常见配置不再静默丢失：aliases / ipv4 / ipv6 / link_local_ips 映射为
	// docker run 的 --network-alias / --ip / --ip6 / --link-local-ip。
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
`
	out, err := ComposeToRun(src)
	if err != nil {
		t.Fatalf("single network with options should convert: %v", err)
	}
	if strings.Contains(out, "map[") {
		t.Fatalf("map[...] leaked:\n%s", out)
	}
	for _, want := range []string{
		"--network frontend",
		"--network-alias web", "--network-alias www",
		"--ip 172.18.0.5",
		"--ip6 2001:db8::5",
		"--link-local-ip 169.254.1.1", "--link-local-ip fe80::1",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
	if strings.Count(out, "--network-alias") != 2 {
		t.Fatalf("expected exactly 2 --network-alias flags:\n%s", out)
	}

	// 仅网络名（空配置 / nil）仍只输出 --network，不产生 alias / IP 参数。
	for _, src := range []string{
		"services:\n  web:\n    image: nginx:alpine\n    networks:\n      frontend: {}\n",
		"services:\n  web:\n    image: nginx:alpine\n    networks:\n      frontend:\n",
		"services:\n  web:\n    image: nginx:alpine\n    networks: [frontend]\n",
	} {
		out, err := ComposeToRun(src)
		if err != nil {
			t.Fatalf("%q: %v", src, err)
		}
		if !strings.Contains(out, "--network frontend") || strings.Contains(out, "--network-alias") ||
			strings.Contains(out, "--ip ") || strings.Contains(out, "map[") {
			t.Fatalf("plain single network output unexpected:\n%s", out)
		}
	}

	// priority / gw_priority 是合法 Compose 网络选项（只影响多网络连接顺序，对 docker run
	// 单网络参数无影响），应放行忽略；空值的未知键也可忽略。
	out, err = ComposeToRun(`
services:
  web:
    image: nginx:alpine
    networks:
      frontend:
        driver_opts: {}
        priority: 100
        gw_priority: 2
`)
	if err != nil || !strings.Contains(out, "--network frontend") || strings.Contains(out, "map[") {
		t.Fatalf("priority/gw_priority/empty options should be ignored: out=%q err=%v", out, err)
	}

	// 多网络（带配置）仍报本地化 networks_multi，并列出双方网络名。
	multi := `
services:
  web:
    image: nginx:alpine
    networks:
      frontend:
        aliases: [web]
      backend:
        ipv4_address: 172.19.0.5
`
	_, err = ComposeToRun(multi)
	fixBComposeKey(t, err, "err.compose.networks_multi")
	var ie *i18n.Error
	if errors.As(err, &ie) {
		zh, en := ie.Localize(i18n.ZhHans), ie.Localize(i18n.En)
		if !strings.Contains(zh, "frontend") || !strings.Contains(zh, "backend") || strings.Contains(zh, "map[") {
			t.Fatalf("zh multi error = %q", zh)
		}
		if !strings.Contains(en, "frontend") || !strings.Contains(en, "backend") || strings.Contains(en, "map[") {
			t.Fatalf("en multi error = %q", en)
		}
	}

	// 非法静态 IP / alias / link-local / 未知非空键均报本地化 err.compose.field，错误文案不泄漏 map[。
	badCases := map[string]string{
		"ipv4-invalid": `
services:
  web:
    image: nginx:alpine
    networks:
      frontend:
        ipv4_address: not-an-ip
`,
		"ipv4-is-v6": `
services:
  web:
    image: nginx:alpine
    networks:
      frontend:
        ipv4_address: "2001:db8::1"
`,
		"ipv4-nested": `
services:
  web:
    image: nginx:alpine
    networks:
      frontend:
        ipv4_address:
          value: 172.18.0.5
`,
		"ipv6-invalid": `
services:
  web:
    image: nginx:alpine
    networks:
      frontend:
        ipv6_address: nope
`,
		"ipv6-is-v4": `
services:
  web:
    image: nginx:alpine
    networks:
      frontend:
        ipv6_address: 172.18.0.5
`,
		"aliases-map": `
services:
  web:
    image: nginx:alpine
    networks:
      frontend:
        aliases:
          web: true
`,
		"link-local-invalid": `
services:
  web:
    image: nginx:alpine
    networks:
      frontend:
        link_local_ips:
          - not-an-ip
`,
		"link-local-map": `
services:
  web:
    image: nginx:alpine
    networks:
      frontend:
        link_local_ips:
          ip: 169.254.1.1
`,
		"unknown-driver-opts": `
services:
  web:
    image: nginx:alpine
    networks:
      frontend:
        driver_opts:
          foo: bar
`,
		"unknown-custom-option": `
services:
  web:
    image: nginx:alpine
    networks:
      frontend:
        some_future_option: enabled
`,
	}
	for name, src := range badCases {
		out, err := ComposeToRun(src)
		if err == nil {
			t.Errorf("%s: expected error, got output:\n%s", name, out)
			continue
		}
		if out != "" {
			t.Errorf("%s: expected empty output on error, got %q", name, out)
		}
		fixBComposeKey(t, err, "err.compose.field")
		if errors.As(err, &ie) {
			for _, msg := range []string{ie.Localize(i18n.ZhHans), ie.Localize(i18n.En)} {
				if strings.Contains(msg, "map[") || strings.Contains(msg, "err.compose") {
					t.Errorf("%s: bad localized error %q", name, msg)
				}
				if !strings.Contains(msg, "frontend") || !strings.Contains(msg, "web") {
					t.Errorf("%s: error should mention service + network: %q", name, msg)
				}
			}
		}
	}
}

func TestFixBComposeToRunRejectsMapForScalarFields(t *testing.T) {
	cases := map[string]string{
		"stop_grace_period": `
services:
  app:
    image: nginx:alpine
    stop_grace_period:
      seconds: 30
`,
		"network_mode": `
services:
  app:
    image: nginx:alpine
    network_mode:
      a: b
`,
		"image": `
services:
  app:
    image:
      name: nginx:alpine
`,
		"container_name": `
services:
  app:
    image: nginx:alpine
    container_name:
      name: web
`,
		"hostname": `
services:
  app:
    image: nginx:alpine
    hostname:
      - a
      - b
`,
		"restart": `
services:
  app:
    image: nginx:alpine
    restart:
      policy: always
`,
		"mem_limit": `
services:
  app:
    image: nginx:alpine
    mem_limit:
      value: 1g
`,
	}
	for field, src := range cases {
		out, err := ComposeToRun(src)
		if err == nil {
			t.Errorf("%s map value: expected localized field error, got output:\n%s", field, out)
			continue
		}
		if out != "" {
			t.Errorf("%s: expected empty output on error, got %q", field, out)
		}
		fixBComposeKey(t, err, "err.compose.field")
		var ie *i18n.Error
		if errors.As(err, &ie) {
			for _, msg := range []string{ie.Localize(i18n.ZhHans), ie.Localize(i18n.En)} {
				if strings.Contains(msg, "map[") || strings.Contains(msg, "err.compose") {
					t.Errorf("%s: error leaks map[...] or raw key: %q", field, msg)
				}
				if !strings.Contains(msg, field) || !strings.Contains(msg, "app") {
					t.Errorf("%s: error should mention service and field: %q", field, msg)
				}
			}
		}
	}

	// asString 本身不再把 map / slice 经 fmt.Sprint 变成 map[...]。
	if got := asString(map[string]any{"a": "b"}); got != "" || strings.Contains(got, "map[") {
		t.Fatalf("asString(map) = %q, want empty", got)
	}
	if got := asString([]any{1, 2}); got != "" {
		t.Fatalf("asString(slice) = %q, want empty", got)
	}

	// 合法的标量字段仍全部正常输出。
	out, err := ComposeToRun(`
services:
  app:
    image: nginx:alpine
    container_name: my-app
    hostname: host1
    user: "1000:1000"
    working_dir: /app
    restart: unless-stopped
    stop_grace_period: 30s
    mem_limit: 512m
    cpus: "1.5"
    network_mode: bridge
`)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"--name my-app", "--hostname host1", "-u 1000:1000", "-w /app",
		"--restart unless-stopped", "--stop-timeout 30", "-m 512m", "--cpus 1.5", "--network bridge",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
	if strings.Contains(out, "map[") {
		t.Fatalf("map[...] leaked:\n%s", out)
	}
}

func TestFixBStopTimeoutValidationAndRoundtrip(t *testing.T) {
	// 0 / 30 / time.Duration 可表示的最大整秒数都能正向 → 反向回环。
	for _, secs := range []int64{0, 30, maxStopTimeoutSeconds} {
		src := fmt.Sprintf("docker run --stop-timeout %d --name app nginx:alpine", secs)
		y, err := RunToCompose(src)
		if err != nil {
			t.Fatalf("--stop-timeout %d should be accepted: %v", secs, err)
		}
		wantYAML := fmt.Sprintf("stop_grace_period: %ds", secs)
		if !strings.Contains(y, wantYAML) {
			t.Fatalf("--stop-timeout %d: missing %q in:\n%s", secs, wantYAML, y)
		}
		back, err := ComposeToRun(y)
		if err != nil {
			t.Fatalf("roundtrip --stop-timeout %d: %v", secs, err)
		}
		wantFlag := fmt.Sprintf("--stop-timeout %d", secs)
		if !strings.Contains(back, wantFlag) {
			t.Fatalf("roundtrip --stop-timeout %d: missing %q in:\n%s", secs, wantFlag, back)
		}
	}

	// 负秒数 / 超出可回环范围 / 非整数 / int64 溢出：正向本地化 err.compose.value，
	// 中英文都包含选项名与参数值，不暴露裸 key。
	badForward := []string{
		"-5",
		strconv.FormatInt(maxStopTimeoutSeconds+1, 10),
		"9223372036854775807",
		"soon",
		"1.5",
	}
	for _, bad := range badForward {
		_, err := RunToCompose("docker run --stop-timeout " + bad + " nginx:alpine")
		fixBComposeKey(t, err, "err.compose.value")
		var ie *i18n.Error
		if errors.As(err, &ie) {
			zh, en := ie.Localize(i18n.ZhHans), ie.Localize(i18n.En)
			if !strings.Contains(zh, bad) || !strings.Contains(zh, "--stop-timeout") || strings.Contains(zh, "err.compose") {
				t.Errorf("--stop-timeout %s: bad zh error %q", bad, zh)
			}
			if !strings.Contains(en, bad) || !strings.Contains(en, "--stop-timeout") || strings.Contains(en, "err.compose") {
				t.Errorf("--stop-timeout %s: bad en error %q", bad, en)
			}
		}
	}

	// 反向：负数 / 超出范围（整数秒或带 s 的 duration）同样本地化报错（err.compose.field），
	// 错误文案包含参数值，不泄漏 map[ 或裸 key。
	badReverse := []string{
		strconv.FormatInt(maxStopTimeoutSeconds+1, 10),
		strconv.FormatInt(maxStopTimeoutSeconds+1, 10) + "s",
		"-5",
		"-5s",
	}
	for _, bad := range badReverse {
		src := "services:\n  app:\n    image: nginx:alpine\n    stop_grace_period: " + bad + "\n"
		out, err := ComposeToRun(src)
		if err == nil {
			t.Errorf("reverse stop_grace_period %s: expected error, got:\n%s", bad, out)
			continue
		}
		fixBComposeKey(t, err, "err.compose.field")
		var ie *i18n.Error
		if errors.As(err, &ie) {
			for _, msg := range []string{ie.Localize(i18n.ZhHans), ie.Localize(i18n.En)} {
				if !strings.Contains(msg, bad) || strings.Contains(msg, "map[") || strings.Contains(msg, "err.compose") {
					t.Errorf("reverse %s: bad localized error %q", bad, msg)
				}
			}
		}
	}

	// 最大可回环秒数用 duration 写法（maxs）也能反向接受。
	maxSrc := fmt.Sprintf("services:\n  app:\n    image: nginx:alpine\n    stop_grace_period: %ds\n", maxStopTimeoutSeconds)
	out, err := ComposeToRun(maxSrc)
	if err != nil || !strings.Contains(out, fmt.Sprintf("--stop-timeout %d", maxStopTimeoutSeconds)) {
		t.Fatalf("max duration reverse: out=%q err=%v", out, err)
	}
}
