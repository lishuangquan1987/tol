package composex

import (
	"errors"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"

	"github.com/lishuangquan1987/tol/internal/i18n"
)

func TestComposeToRun(t *testing.T) {
	src := `
services:
  web:
    image: nginx:alpine
    container_name: my-web
    ports:
      - "8080:80"
    volumes:
      - ./html:/usr/share/nginx/html:ro
    environment:
      - KEY=value
      - "MSG=hello world"
    command: ["nginx", "-g", "daemon off;"]
    restart: unless-stopped
    privileged: true
  db:
    image: postgres:16
    environment:
      POSTGRES_PASSWORD: secret
`
	out, err := ComposeToRun(src)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "docker run --name my-web") || !strings.Contains(out, "-p 8080:80") ||
		!strings.Contains(out, `-e 'MSG=hello world'`) || !strings.Contains(out, `'daemon off;'`) ||
		!strings.Contains(out, "--privileged") || !strings.Contains(out, "postgres:16") ||
		!strings.Contains(out, "-e POSTGRES_PASSWORD=secret") {
		t.Fatalf("run:\n%s", out)
	}
	if _, err := ComposeToRun(""); err == nil {
		t.Fatal("empty should error")
	}
	if _, err := ComposeToRun("services: {}"); err == nil {
		t.Fatal("no services should error")
	}
	if _, err := ComposeToRun("services:\n  a:\n    ports: ['80']\n"); err == nil {
		t.Fatal("missing image should error")
	}
}

func TestRunToCompose(t *testing.T) {
	src := `docker run -d --name my-web \
  -p 8080:80 -p 443:443 \
  -v ./html:/usr/share/nginx/html:ro \
  -e KEY=value -e "MSG=hello world" \
  --restart unless-stopped --network bridge --privileged \
  nginx:alpine nginx -g 'daemon off;'

docker run --name db -e POSTGRES_PASSWORD=secret postgres:16`
	y, err := RunToCompose(src)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(y, "services:") || !strings.Contains(y, "container_name: my-web") ||
		!strings.Contains(y, "image: nginx:alpine") || !strings.Contains(y, "privileged: true") ||
		!strings.Contains(y, "network_mode: bridge") || !strings.Contains(y, "- daemon off;") ||
		!strings.Contains(y, "image: postgres:16") {
		t.Fatalf("compose:\n%s", y)
	}
	// 再转回去应保留关键参数
	back, err := ComposeToRun(y)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(back, "--name my-web") || !strings.Contains(back, "-p 443:443") || !strings.Contains(back, "--privileged") {
		t.Fatalf("roundtrip:\n%s", back)
	}
	if _, err := RunToCompose("docker run -p"); err == nil {
		t.Fatal("missing value should error")
	}
	if _, err := RunToCompose("docker run"); err == nil {
		t.Fatal("missing image should error")
	}
	if _, err := RunToCompose(`echo hi`); err == nil {
		t.Fatal("not docker run should error")
	}
	if _, err := RunToCompose(`docker run "unterminated`); err == nil {
		t.Fatal("unterminated quote should error")
	}
}

func TestRunToComposeMultilineAndFlags(t *testing.T) {
	src := `docker run -d --name app -m 512m --cpus 1.5 --pull always \
  -e NOTE='docker run inside' --platform linux/amd64 -p 8080:80 \
  nginx:alpine

docker run --read-only --security-opt no-new-privileges redis:7`
	out, err := RunToCompose(src)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"container_name: app", "image: nginx:alpine", "mem_limit: 512m",
		"pull_policy: always", "platform: linux/amd64", "read_only: true",
		"no-new-privileges", "NOTE=docker run inside", "image: redis:7",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q in:\n%s", want, out)
		}
	}
	if strings.Contains(out, "docker run inside'") || strings.Count(out, "image:") != 2 {
		t.Fatalf("unexpected split:\n%s", out)
	}
}

func fixBComposeKey(t *testing.T, err error, key string) {
	t.Helper()
	if err == nil {
		t.Fatalf("expected error with key %s, got nil", key)
	}
	var ie *i18n.Error
	if !errors.As(err, &ie) || ie.Key != key {
		t.Fatalf("error = %v (%T), want key %s", err, err, key)
	}
}

func fixBDecodeComposeService(t *testing.T, src string) map[string]any {
	t.Helper()
	var doc map[string]any
	if err := yaml.Unmarshal([]byte(src), &doc); err != nil {
		t.Fatalf("unmarshal generated compose: %v\n%s", err, src)
	}
	services, ok := doc["services"].(map[string]any)
	if !ok || len(services) != 1 {
		t.Fatalf("services = %#v\n%s", doc["services"], src)
	}
	for _, v := range services {
		svc, ok := v.(map[string]any)
		if !ok {
			t.Fatalf("service = %#v", v)
		}
		return svc
	}
	return nil
}

func TestFixBRunToComposeLoggingUlimitsGpus(t *testing.T) {
	src := `docker run -d --name app --gpus all \
  --log-driver json-file --log-opt max-size=10m --log-opt=max-file=3 \
  --ulimit nofile=1024:2048 --ulimit nproc=65535 --stop-timeout 10 \
  nvidia/cuda:12.0 python app.py`
	out, err := RunToCompose(src)
	if err != nil {
		t.Fatal(err)
	}
	svc := fixBDecodeComposeService(t, out)
	if got := asString(svc["image"]); got != "nvidia/cuda:12.0" {
		t.Fatalf("image = %q, want nvidia/cuda:12.0\n%s", got, out)
	}
	if got := asStringList(svc["command"]); len(got) != 2 || got[0] != "python" || got[1] != "app.py" {
		t.Fatalf("command = %#v", svc["command"])
	}
	logging, ok := svc["logging"].(map[string]any)
	if !ok {
		t.Fatalf("logging is not a mapping: %#v\n%s", svc["logging"], out)
	}
	if got := asString(logging["driver"]); got != "json-file" {
		t.Fatalf("logging.driver = %q", got)
	}
	opts, ok := logging["options"].(map[string]any)
	if !ok || asString(opts["max-size"]) != "10m" || asString(opts["max-file"]) != "3" {
		t.Fatalf("logging.options = %#v\n%s", logging["options"], out)
	}
	ulimits, ok := svc["ulimits"].(map[string]any)
	if !ok {
		t.Fatalf("ulimits is not a mapping: %#v\n%s", svc["ulimits"], out)
	}
	nofile, ok := ulimits["nofile"].(map[string]any)
	if !ok || asString(nofile["soft"]) != "1024" || asString(nofile["hard"]) != "2048" {
		t.Fatalf("ulimits.nofile = %#v", ulimits["nofile"])
	}
	if got := asString(ulimits["nproc"]); got != "65535" {
		t.Fatalf("ulimits.nproc = %q", got)
	}
	if strings.Contains(out, "stop_timeout") {
		t.Fatalf("stop_timeout is not a valid Compose field:\n%s", out)
	}
	if got := asString(svc["stop_grace_period"]); got != "10s" {
		t.Fatalf("stop_grace_period = %q\n%s", got, out)
	}
	deploy, ok := svc["deploy"].(map[string]any)
	if !ok {
		t.Fatalf("deploy missing: %#v\n%s", svc["deploy"], out)
	}
	resources, _ := deploy["resources"].(map[string]any)
	reservations, _ := resources["reservations"].(map[string]any)
	devices, _ := reservations["devices"].([]any)
	if len(devices) != 1 {
		t.Fatalf("gpu devices = %#v\n%s", reservations["devices"], out)
	}
	dev, _ := devices[0].(map[string]any)
	if asString(dev["driver"]) != "nvidia" || asString(dev["count"]) != "all" {
		t.Fatalf("gpu device = %#v", dev)
	}

	// 再转回 docker run，关键结构应保留。
	back, err := ComposeToRun(out)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"--log-driver json-file", "--log-opt max-file=3", "--log-opt max-size=10m",
		"--ulimit nofile=1024:2048", "--ulimit nproc=65535", "--gpus all",
	} {
		if !strings.Contains(back, want) {
			t.Errorf("roundtrip missing %q:\n%s", want, back)
		}
	}

	// 正整数数量也支持。
	out2, err := RunToCompose(`docker run --gpus 2 nginx:alpine`)
	if err != nil {
		t.Fatal(err)
	}
	svc2 := fixBDecodeComposeService(t, out2)
	res2, _ := svc2["deploy"].(map[string]any)["resources"].(map[string]any)
	resv2, _ := res2["reservations"].(map[string]any)
	devs2, _ := resv2["devices"].([]any)
	if len(devs2) != 1 || asString(devs2[0].(map[string]any)["count"]) != "2" {
		t.Fatalf("gpus 2 = %#v\n%s", resv2, out2)
	}
	back2, err := ComposeToRun(out2)
	if err != nil || !strings.Contains(back2, "--gpus 2") {
		t.Fatalf("gpus roundtrip: %v\n%s", err, back2)
	}
}

func TestFixBRunToComposeRejectsUnknownAndUnsupportedFlags(t *testing.T) {
	// 未知长选项不能吞掉 / 猜测参数，也不能把值当成镜像名。
	_, err := RunToCompose(`docker run --foo bar nginx:alpine`)
	fixBComposeKey(t, err, "err.compose.flag_unknown")
	_, err = RunToCompose(`docker run --unknown-flag nginx:alpine`)
	fixBComposeKey(t, err, "err.compose.flag_unknown")
	_, err = RunToCompose(`docker run -x nginx:alpine`)
	fixBComposeKey(t, err, "err.compose.flag_unknown")

	// --cidfile 无法映射为 Compose 字段：消费其值并明确拒绝。
	_, err = RunToCompose(`docker run --cidfile /tmp/cid nginx:alpine`)
	fixBComposeKey(t, err, "err.compose.flag_unsupported")
	_, err = RunToCompose(`docker run --cidfile=/tmp/cid nginx:alpine`)
	fixBComposeKey(t, err, "err.compose.flag_unsupported")

	// 网络附件（--network-alias / --ip / --ip6 / --link-local-ip）需要普通 --network 名称：
	// 有 --network 时回环到 networks.<name>，无 --network 报 err.compose.network_attachment。
	out, err := RunToCompose(`docker run --network mynet --ip 172.18.0.5 --ip6 2001:db8::5 --link-local-ip 169.254.1.1 --network-alias web nginx:alpine`)
	if err != nil {
		t.Fatalf("network attachments with plain --network should convert: %v", err)
	}
	svcNet := fixBDecodeComposeService(t, out)
	netMap, ok := svcNet["networks"].(map[string]any)
	if !ok {
		t.Fatalf("networks missing in YAML:\n%s", out)
	}
	att, ok := netMap["mynet"].(map[string]any)
	if !ok {
		t.Fatalf("networks.mynet missing: %#v\n%s", netMap, out)
	}
	if got := asStringList(att["aliases"]); len(got) != 1 || got[0] != "web" {
		t.Fatalf("aliases = %#v", att["aliases"])
	}
	if asString(att["ipv4_address"]) != "172.18.0.5" || asString(att["ipv6_address"]) != "2001:db8::5" {
		t.Fatalf("static IPs = %#v", att)
	}
	if got := asStringList(att["link_local_ips"]); len(got) != 1 || got[0] != "169.254.1.1" {
		t.Fatalf("link_local_ips = %#v", att["link_local_ips"])
	}
	if _, hasMode := svcNet["network_mode"]; hasMode {
		t.Fatalf("network_mode should be cleared when networks.<name> attachments are emitted:\n%s", out)
	}
	backNet, err := ComposeToRun(out)
	if err != nil {
		t.Fatalf("network attachments roundtrip: %v", err)
	}
	for _, want := range []string{"--network mynet", "--network-alias web", "--ip 172.18.0.5", "--ip6 2001:db8::5", "--link-local-ip 169.254.1.1"} {
		if !strings.Contains(backNet, want) {
			t.Errorf("network attachment roundtrip missing %q in:\n%s", want, backNet)
		}
	}
	// 没有 --network 或 --network 为特殊模式时，附件必须报新错误（不能静默丢）。
	for _, orphan := range []string{
		`docker run --ip 172.18.0.5 nginx:alpine`,
		`docker run --ip6 2001:db8::5 nginx:alpine`,
		`docker run --link-local-ip 169.254.1.1 nginx:alpine`,
		`docker run --network-alias web nginx:alpine`,
		`docker run --network host --ip 172.18.0.5 nginx:alpine`,
		`docker run --network none --network-alias web nginx:alpine`,
	} {
		out, err := RunToCompose(orphan)
		fixBComposeKey(t, err, "err.compose.network_attachment")
		if out != "" {
			t.Fatalf("orphan attachments should produce no output: %q", out)
		}
	}
	// 参数缺失仍按缺少参数报错。
	_, err = RunToCompose(`docker run --cidfile`)
	fixBComposeKey(t, err, "err.compose.flag_value")

	// 复杂 / 非法的 --gpus 值明确拒绝。
	_, err = RunToCompose(`docker run --gpus '"device=0,1"' nginx:alpine`)
	fixBComposeKey(t, err, "err.compose.gpus")
	_, err = RunToCompose(`docker run --gpus 0 nginx:alpine`)
	fixBComposeKey(t, err, "err.compose.gpus")
	// 缺少 --gpus 的值：报缺少参数。
	_, err = RunToCompose(`docker run --gpus`)
	fixBComposeKey(t, err, "err.compose.flag_value")

	// logging / ulimit 参数校验。
	_, err = RunToCompose(`docker run --log-opt badopt nginx:alpine`)
	fixBComposeKey(t, err, "err.compose.log_opt")
	_, err = RunToCompose(`docker run --ulimit nofile=abc nginx:alpine`)
	fixBComposeKey(t, err, "err.compose.ulimit")
	_, err = RunToCompose(`docker run --ulimit nofile nginx:alpine`)
	fixBComposeKey(t, err, "err.compose.ulimit")
	_, err = RunToCompose(`docker run --stop-timeout soon nginx:alpine`)
	fixBComposeKey(t, err, "err.compose.value")
}

func TestFixBRunToComposeShortFlags(t *testing.T) {
	out, err := RunToCompose(`docker run -dit -p8080:80 -eFOO=bar -m512m --rm nginx:alpine`)
	if err != nil {
		t.Fatal(err)
	}
	svc := fixBDecodeComposeService(t, out)
	if got := asString(svc["image"]); got != "nginx:alpine" {
		t.Fatalf("image = %q\n%s", got, out)
	}
	if got := asStringList(svc["ports"]); len(got) != 1 || got[0] != "8080:80" {
		t.Fatalf("ports = %#v", svc["ports"])
	}
	if got := asStringList(svc["environment"]); len(got) != 1 || got[0] != "FOO=bar" {
		t.Fatalf("environment = %#v", svc["environment"])
	}
	if got := asString(svc["mem_limit"]); got != "512m" {
		t.Fatalf("mem_limit = %q", got)
	}
}

func TestFixBComposeToRunLongSyntax(t *testing.T) {
	src := `
services:
  web:
    image: nginx:alpine
    ports:
      - target: 80
        published: 8080
        protocol: tcp
      - target: 53
        published: 5353
        protocol: udp
        host_ip: 127.0.0.1
      - target: 9000
    volumes:
      - type: bind
        source: ./html
        target: /usr/share/nginx/html
      - type: bind
        source: ./conf
        target: /etc/nginx/conf.d
        read_only: true
      - type: volume
        source: data
        target: /data
    extra_hosts:
      host.docker.internal: host-gateway
`
	out, err := ComposeToRun(src)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"-p 8080:80", "-p 127.0.0.1:5353:53/udp", "-p 9000",
		"-v ./html:/usr/share/nginx/html", "-v ./conf:/etc/nginx/conf.d:ro", "-v data:/data",
		"--add-host host.docker.internal:host-gateway",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
	if strings.Contains(out, "map[") {
		t.Fatalf("long syntax leaked as map in:\n%s", out)
	}

	// 不支持的卷类型 / 选项明确报错，而不是输出 map 或静默丢字段。
	for name, bad := range map[string]string{
		"tmpfs": `services:
  a:
    image: alpine
    volumes:
      - type: tmpfs
        target: /tmp`,
		"bind-no-source": `services:
  a:
    image: alpine
    volumes:
      - type: bind
        target: /x`,
		"bind-propagation": `services:
  a:
    image: alpine
    volumes:
      - type: bind
        source: ./x
        target: /x
        bind:
          propagation: rshared`,
	} {
		_, err := ComposeToRun(bad)
		fixBComposeKey(t, err, "err.compose.volume")
		_ = name
	}
	for _, bad := range []string{
		`services:
  a:
    image: alpine
    ports:
      - target: 80
        mode: host`,
		`services:
  a:
    image: alpine
    ports:
      - published: 8080`,
		`services:
  a:
    image: alpine
    ports:
      - target: 80
        protocol: icmp`,
	} {
		_, err := ComposeToRun(bad)
		fixBComposeKey(t, err, "err.compose.port")
	}
}

func TestFixBComposeToRunEntrypointAndCommand(t *testing.T) {
	// 多段 entrypoint 且没有 command：其余元素不能丢。
	out, err := ComposeToRun(`
services:
  a:
    image: alpine
    entrypoint: ["/bin/sh", "-c", "sleep 5"]
`)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "docker run --name a --entrypoint /bin/sh alpine -c 'sleep 5'") {
		t.Fatalf("entrypoint-only output:\n%s", out)
	}
	if strings.Contains(out, "alpine --") {
		t.Fatalf("unexpected option terminator after image:\n%s", out)
	}

	// entrypoint 其余元素 + command 按 Compose 的 argv 语义拼接在镜像名之后。
	out, err = ComposeToRun(`
services:
  a:
    image: alpine
    entrypoint: ["/bin/sh", "-c", "sleep 5"]
    command: ["echo", "hi"]
`)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "--entrypoint /bin/sh alpine -c 'sleep 5' echo hi") {
		t.Fatalf("entrypoint+command output:\n%s", out)
	}

	// 常见模式：entrypoint 只固定解释器，command 提供脚本。
	out, err = ComposeToRun(`
services:
  a:
    image: alpine
    entrypoint: ["/bin/sh", "-c"]
    command: ["echo hi"]
`)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "--entrypoint /bin/sh alpine -c 'echo hi'") {
		t.Fatalf("shell pattern output:\n%s", out)
	}

	// 字符串形式按 shell 规则拆分（Compose 支持字符串 command / entrypoint）。
	out, err = ComposeToRun(`
services:
  a:
    image: nginx:alpine
    command: "nginx -g 'daemon off;'"
`)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "nginx:alpine nginx -g 'daemon off;'") {
		t.Fatalf("string command output:\n%s", out)
	}

	// 非法 argv 类型 / 未闭合引号给本地化错误。
	_, err = ComposeToRun(`
services:
  a:
    image: alpine
    command:
      nested: value
`)
	fixBComposeKey(t, err, "err.compose.argv")
	_, err = ComposeToRun(`
services:
  a:
    image: alpine
    command: "echo 'unterminated"
`)
	fixBComposeKey(t, err, "err.compose.quote")
}
