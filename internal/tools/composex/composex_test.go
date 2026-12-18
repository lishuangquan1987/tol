package composex

import (
	"strings"
	"testing"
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
