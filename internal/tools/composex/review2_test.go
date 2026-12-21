package composex

import (
	"errors"
	"strings"
	"testing"

	"github.com/lishuangquan1987/tol/internal/i18n"
)

func TestFixBComposeToRunMapNetworks(t *testing.T) {
	src := `
services:
  web:
    image: nginx:alpine
    networks:
      frontend:
        aliases:
          - web
`
	out, err := ComposeToRun(src)
	if err != nil {
		t.Fatalf("single map network should convert: %v", err)
	}
	if strings.Contains(out, "map[") {
		t.Fatalf("map networks leaked as map[...]:\n%s", out)
	}
	if !strings.Contains(out, "--network frontend") || !strings.Contains(out, "--network-alias web") || !strings.Contains(out, "nginx:alpine") {
		t.Fatalf("map network output:\n%s", out)
	}

	// 多网络（map 形式）：本地化报错并列出网络名，不能只取第一个或输出 map[...]。
	multi := `
services:
  web:
    image: nginx:alpine
    networks:
      frontend:
        aliases: [web]
      backend: {}
`
	_, err = ComposeToRun(multi)
	fixBComposeKey(t, err, "err.compose.networks_multi")
	var ie *i18n.Error
	if errors.As(err, &ie) {
		zh := ie.Localize(i18n.ZhHans)
		en := ie.Localize(i18n.En)
		if !strings.Contains(zh, "frontend") || !strings.Contains(zh, "backend") || strings.Contains(zh, "err.compose") {
			t.Fatalf("zh multi-network error = %q", zh)
		}
		if !strings.Contains(en, "frontend") || !strings.Contains(en, "backend") || !strings.Contains(en, "networks") {
			t.Fatalf("en multi-network error = %q", en)
		}
	}
	// 多网络（list 形式）同样报本地化错误。
	_, err = ComposeToRun(`
services:
  web:
    image: nginx:alpine
    networks:
      - frontend
      - backend
`)
	fixBComposeKey(t, err, "err.compose.networks_multi")

	// 单元素列表仍正常。
	out, err = ComposeToRun(`
services:
  web:
    image: nginx:alpine
    networks:
      - frontend
`)
	if err != nil || !strings.Contains(out, "--network frontend") {
		t.Fatalf("single list network: out=%q err=%v", out, err)
	}
	// 空列表 / 空映射不输出 --network，也不输出 map[...]。
	for _, empty := range []string{"networks: []", "networks: {}"} {
		out, err = ComposeToRun("services:\n  web:\n    image: nginx:alpine\n    " + empty + "\n")
		if err != nil {
			t.Fatalf("%s: %v", empty, err)
		}
		if strings.Contains(out, "--network") || strings.Contains(out, "map[") {
			t.Fatalf("%s leaked network output:\n%s", empty, out)
		}
	}
	// 非法类型给出本地化字段错误，而不是 map[...] 或静默忽略。
	for _, bad := range []string{
		"services:\n  web:\n    image: nginx:alpine\n    networks: 123\n",
		"services:\n  web:\n    image: nginx:alpine\n    networks:\n      frontend: not-a-map\n",
		"services:\n  web:\n    image: nginx:alpine\n    networks:\n      - 42\n",
	} {
		_, err = ComposeToRun(bad)
		fixBComposeKey(t, err, "err.compose.field")
	}
}

func TestFixBComposeToRunPortIPv6HostIP(t *testing.T) {
	src := `
services:
  web:
    image: nginx:alpine
    ports:
      - target: 80
        published: 8080
        host_ip: "::1"
      - target: 443
        published: 8443
        host_ip: 127.0.0.1
      - target: 53
        published: 5353
        protocol: udp
        host_ip: "2001:db8::1"
`
	out, err := ComposeToRun(src)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"[::1]:8080:80", "-p 127.0.0.1:8443:443", "[2001:db8::1]:5353:53/udp"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
	if strings.Contains(out, "-p ::1:8080:80") || strings.Contains(out, "-p 2001:db8::1:") {
		t.Fatalf("IPv6 host_ip must be bracketed:\n%s", out)
	}
	if strings.Contains(out, "map[") {
		t.Fatalf("unexpected map output:\n%s", out)
	}

	// 非法 host_ip 本地化报错（err.compose.port）。
	for _, badIP := range []string{"not-an-ip", "999.1.1.1", "127.0.0.1:80", "localhost", "::1%eth0"} {
		src := "services:\n  web:\n    image: nginx:alpine\n    ports:\n      - target: 80\n        published: 8080\n        host_ip: \"" + badIP + "\"\n"
		_, err := ComposeToRun(src)
		fixBComposeKey(t, err, "err.compose.port")
	}
}

func TestFixBRunToComposeLongBoolFlags(t *testing.T) {
	out, err := RunToCompose(`docker run --detach --interactive --tty --init --rm --sig-proxy --name app nginx:alpine`)
	if err != nil {
		t.Fatalf("common long boolean options should be accepted: %v", err)
	}
	svc := fixBDecodeComposeService(t, out)
	if got := asString(svc["image"]); got != "nginx:alpine" {
		t.Fatalf("image = %q\n%s", got, out)
	}
	if got := asString(svc["container_name"]); got != "app" {
		t.Fatalf("container_name = %q", got)
	}
	// 与短选项等价：-dit 仍正常，且不产生额外字段。
	out2, err := RunToCompose(`docker run -dit nginx:alpine`)
	if err != nil {
		t.Fatal(err)
	}
	if svc2 := fixBDecodeComposeService(t, out2); asString(svc2["image"]) != "nginx:alpine" {
		t.Fatalf("short bool flags image = %q", asString(svc2["image"]))
	}
}

func TestFixBStopGracePeriodRoundTrip(t *testing.T) {
	// 正向：--stop-timeout 30 → stop_grace_period: 30s。
	y, err := RunToCompose(`docker run --stop-timeout 30 --name app nginx:alpine`)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(y, "stop_grace_period: 30s") || strings.Contains(y, "stop_timeout") {
		t.Fatalf("forward stop timeout:\n%s", y)
	}
	// 反向：stop_grace_period: 30s → --stop-timeout 30（不再回环丢失）。
	back, err := ComposeToRun(y)
	if err != nil {
		t.Fatalf("reverse stop_grace_period: %v", err)
	}
	if !strings.Contains(back, "--stop-timeout 30") || strings.Contains(back, "stop_grace_period") {
		t.Fatalf("roundtrip stop timeout:\n%s", back)
	}

	// 复合 duration：1m30s → 90 秒；整数秒兼容；1h2m3s → 3723。
	cases := []struct {
		val  string
		want string
	}{
		{"30s", "--stop-timeout 30"},
		{"1m30s", "--stop-timeout 90"},
		{"1h2m3s", "--stop-timeout 3723"},
		{"45", "--stop-timeout 45"},
		{"0s", "--stop-timeout 0"},
	}
	for _, c := range cases {
		src := "services:\n  app:\n    image: nginx:alpine\n    stop_grace_period: " + c.val + "\n"
		out, err := ComposeToRun(src)
		if err != nil {
			t.Fatalf("stop_grace_period %q: %v", c.val, err)
		}
		if !strings.Contains(out, c.want) {
			t.Fatalf("stop_grace_period %q: missing %q in:\n%s", c.val, c.want, out)
		}
	}

	// 非法 duration 给出本地化字段错误，不静默丢弃或输出非法值。
	for _, bad := range []string{"soon", "1.5s", "-5s", `""`} {
		src := "services:\n  app:\n    image: nginx:alpine\n    stop_grace_period: " + bad + "\n"
		_, err := ComposeToRun(src)
		fixBComposeKey(t, err, "err.compose.field")
		var ie *i18n.Error
		if errors.As(err, &ie) {
			if zh := ie.Localize(i18n.ZhHans); !strings.Contains(zh, "stop_grace_period") || strings.Contains(zh, "err.compose") {
				t.Fatalf("zh stop_grace_period error = %q", zh)
			}
			if en := ie.Localize(i18n.En); !strings.Contains(en, "stop_grace_period") || strings.Contains(en, "err.compose") {
				t.Fatalf("en stop_grace_period error = %q", en)
			}
		}
	}
}

func TestFixBEntrypointEmptyRoundTrip(t *testing.T) {
	// 正向：--entrypoint "" → entrypoint 列表含一个空串（清除镜像默认 ENTRYPOINT）。
	y, err := RunToCompose(`docker run --entrypoint "" --name app nginx:alpine`)
	if err != nil {
		t.Fatalf("forward empty entrypoint: %v", err)
	}
	svc := fixBDecodeComposeService(t, y)
	ep := asStringList(svc["entrypoint"])
	if len(ep) != 1 || ep[0] != "" {
		t.Fatalf("forward entrypoint = %#v, want one empty string\n%s", svc["entrypoint"], y)
	}
	// 反向：entrypoint: [""] 必须保留“清除 entrypoint”语义（--entrypoint ""），不能报错。
	back, err := ComposeToRun(y)
	if err != nil {
		t.Fatalf("reverse empty entrypoint: %v\n%s", err, y)
	}
	if !strings.Contains(back, "--entrypoint ''") || !strings.Contains(back, "nginx:alpine") {
		t.Fatalf("reverse empty entrypoint output:\n%s", back)
	}

	// 正向带 command 再回环：命令参数保留。
	y2, err := RunToCompose(`docker run --entrypoint "" nginx:alpine echo hi`)
	if err != nil {
		t.Fatal(err)
	}
	back2, err := ComposeToRun(y2)
	if err != nil {
		t.Fatalf("reverse empty entrypoint with command: %v\n%s", err, y2)
	}
	if !strings.Contains(back2, "--entrypoint '' nginx:alpine echo hi") {
		t.Fatalf("empty entrypoint + command roundtrip:\n%s", back2)
	}

	// 直接书写空 entrypoint 的三种形式（空列表 / 空串 / 单元素空串）都应清除 entrypoint。
	for name, epYAML := range map[string]string{
		"empty-list":   "entrypoint: []",
		"empty-string": `entrypoint: ""`,
		"blank-list":   `entrypoint: [""]`,
	} {
		src := "services:\n  app:\n    image: alpine\n    " + epYAML + "\n    command: [\"echo\", \"hi\"]\n"
		out, err := ComposeToRun(src)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if !strings.Contains(out, "--entrypoint '' alpine echo hi") {
			t.Fatalf("%s output:\n%s", name, out)
		}
	}
	// 空首元素 + 其它参数仍是非法 argv。
	_, err = ComposeToRun("services:\n  app:\n    image: alpine\n    entrypoint: [\"\", \"-c\"]\n")
	fixBComposeKey(t, err, "err.compose.argv")
}

func TestFixBComposeToRunAuditMapFields(t *testing.T) {
	src := `
services:
  app:
    image: alpine
    env_file:
      - path: ./a.env
      - path: ./b.env
        required: true
    environment:
      KEY: value
      FLAG: true
    labels:
      - "com.example.role=web"
    extra_hosts:
      host.docker.internal: host-gateway
    dns:
      - 8.8.8.8
    tmpfs:
      - /tmp
    cap_add: [NET_ADMIN]
    cap_drop: [ALL]
    depends_on:
      db:
        condition: service_healthy
`
	out, err := ComposeToRun(src)
	if err != nil {
		t.Fatalf("long-syntax / map fields should convert: %v", err)
	}
	if strings.Contains(out, "map[") {
		t.Fatalf("map[...] leaked into command:\n%s", out)
	}
	for _, want := range []string{
		"--env-file ./a.env", "--env-file ./b.env",
		"-e KEY=value", "-e FLAG=true",
		"-l com.example.role=web",
		"--add-host host.docker.internal:host-gateway",
		"--dns 8.8.8.8", "--tmpfs /tmp",
		"--cap-add NET_ADMIN", "--cap-drop ALL",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
	if strings.Contains(out, "depends_on") || strings.Contains(out, "condition") {
		t.Fatalf("depends_on must not become a docker run flag:\n%s", out)
	}

	// env_file 单映射长语法。
	out, err = ComposeToRun("services:\n  app:\n    image: alpine\n    env_file:\n      path: ./one.env\n")
	if err != nil || !strings.Contains(out, "--env-file ./one.env") || strings.Contains(out, "map[") {
		t.Fatalf("single env_file map: out=%q err=%v", out, err)
	}

	// 不支持的映射 / 长语法必须给出本地化字段错误（err.compose.field），不能静默 fmt.Sprint。
	badCases := map[string]string{
		"env_file-required-false": `
services:
  app:
    image: alpine
    env_file:
      - path: ./optional.env
        required: false
`,
		"env_file-missing-path": `
services:
  app:
    image: alpine
    env_file:
      - required: true
`,
		"env_file-unknown-field": `
services:
  app:
    image: alpine
    env_file:
      - path: ./x.env
        format: raw
`,
		"env_file-map-no-path": `
services:
  app:
    image: alpine
    env_file:
      foo: bar
`,
		"environment-nested": `
services:
  app:
    image: alpine
    environment:
      A:
        B: C
`,
		"labels-list-map": `
services:
  app:
    image: alpine
    labels:
      - a: b
`,
		"dns-map": `
services:
  app:
    image: alpine
    dns:
      8.8.8.8: 1
`,
		"tmpfs-map": `
services:
  app:
    image: alpine
    tmpfs:
      /tmp: size=1m
`,
		"extra_hosts-nested": `
services:
  app:
    image: alpine
    extra_hosts:
      host:
        ip: 1.2.3.4
`,
		"logging-string": `
services:
  app:
    image: alpine
    logging: json-file
`,
		"logging-options-list": `
services:
  app:
    image: alpine
    logging:
      driver: json-file
      options:
        - max-size=10m
`,
		"logging-driver-map": `
services:
  app:
    image: alpine
    logging:
      driver:
        name: json-file
`,
		"env_file-path-map": `
services:
  app:
    image: alpine
    env_file:
      - path:
          name: ./x.env
`,
		"ulimits-list": `
services:
  app:
    image: alpine
    ulimits:
      - nofile=1024
`,
		"ulimits-nested": `
services:
  app:
    image: alpine
    ulimits:
      nofile:
        soft:
          value: 1024
`,
	}
	for name, bad := range badCases {
		_, err := ComposeToRun(bad)
		if err == nil {
			t.Errorf("%s: expected localized field error, got nil", name)
			continue
		}
		var ie *i18n.Error
		if !errors.As(err, &ie) || ie.Key != "err.compose.field" {
			t.Errorf("%s: error = %v (%T), want err.compose.field", name, err, err)
			continue
		}
		if zh := ie.Localize(i18n.ZhHans); strings.Contains(zh, "map[") || strings.Contains(zh, "err.compose") {
			t.Errorf("%s: bad zh error %q", name, zh)
		}
		if en := ie.Localize(i18n.En); strings.Contains(en, "map[") || strings.Contains(en, "err.compose") {
			t.Errorf("%s: bad en error %q", name, en)
		}
	}
}
