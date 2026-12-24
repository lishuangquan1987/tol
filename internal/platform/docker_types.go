package platform

import (
	"bytes"
	"regexp"
	"strings"
	"unicode/utf16"
)

// DockerEnv 是一次 Docker 环境探测的结构化结果（不携带本地化文案）。
// Windows 上 Docker 运行在 WSL 发行版内；Linux / macOS 直接检查本机 docker。
type DockerEnv struct {
	OS              string
	WSLInstalled    bool
	WSLDistro       string
	DockerInstalled bool
	ClientVersion   string
	DaemonRunning   bool
	ServerVersion   string
}

// Ready 报告 Docker CLI 与守护进程都已就绪（可以直接执行 docker pull）。
func (e DockerEnv) Ready() bool { return e.DockerInstalled && e.DaemonRunning }

// DefaultWSLDistro 是一键安装时使用的 Ubuntu 发行版名（与 WSL 官方安装器的
// 可用名称一致；WSL 已存在但还没有任何发行版时也会安装它）。
const DefaultWSLDistro = "Ubuntu-24.04"

// ParseDockerVersion 从 `docker --version` 输出里提取版本号（去掉前缀 v）。
func ParseDockerVersion(out string) string {
	m := dockerVersionRe.FindStringSubmatch(out)
	if len(m) < 2 {
		return ""
	}
	return m[1]
}

var dockerVersionRe = regexp.MustCompile(`(?i)docker\s+version\s+v?([0-9][0-9A-Za-z.+\-]*)`)

// decodeWSLOutput 解码 wsl.exe 的输出：`wsl -l -q` 按 UTF-16LE 写出（旧版本会
// 带 BOM），某些版本 / 重定向场景又可能是 UTF-8。这里按 BOM 或「奇数位大量
// NUL」判断 UTF-16LE，否则按 UTF-8 原样返回。
func decodeWSLOutput(b []byte) string {
	b = bytes.TrimPrefix(b, []byte{0xEF, 0xBB, 0xBF})
	if bytes.HasPrefix(b, []byte{0xFF, 0xFE}) {
		return decodeUTF16LE(b[2:])
	}
	zeros := 0
	odd := len(b) / 2
	for i := 1; i < len(b); i += 2 {
		if b[i] == 0 {
			zeros++
		}
	}
	if odd > 0 && zeros*2 >= odd {
		return decodeUTF16LE(b)
	}
	return string(b)
}

func decodeUTF16LE(b []byte) string {
	u := make([]uint16, 0, len(b)/2)
	for i := 0; i+1 < len(b); i += 2 {
		u = append(u, uint16(b[i])|uint16(b[i+1])<<8)
	}
	return string(utf16.Decode(u))
}

// ParseWSLDistroList 解析 `wsl.exe -l -q` 的输出去重后的发行版名列表。
// 纯错误提示行（带空格的句子）会被忽略；真实发行版名不含空白。
func ParseWSLDistroList(out []byte) []string {
	text := decodeWSLOutput(out)
	seen := map[string]bool{}
	var list []string
	for _, line := range strings.Split(text, "\n") {
		name := strings.TrimSpace(strings.TrimPrefix(line, "\ufeff"))
		if name == "" || strings.ContainsAny(name, " \t") {
			continue
		}
		if seen[name] {
			continue
		}
		seen[name] = true
		list = append(list, name)
	}
	return list
}

// OrderedWSLDistros 返回可用于执行 docker 的发行版顺序：优先 Ubuntu（本工具
// 一键安装的默认发行版），其余按 wsl -l -q 的顺序；跳过 Docker Desktop 自带的
// docker-desktop 辅助发行版（其中通常没有可用的 docker CLI）。只有辅助发行版
// 时返回空切片——不能把它们当作安装 Docker 的目标。
func OrderedWSLDistros(list []string) []string {
	var ubuntu, rest []string
	seen := map[string]bool{}
	for _, raw := range list {
		name := strings.TrimSpace(raw)
		if name == "" || seen[name] || strings.HasPrefix(strings.ToLower(name), "docker-desktop") {
			continue
		}
		seen[name] = true
		if strings.Contains(strings.ToLower(name), "ubuntu") {
			ubuntu = append(ubuntu, name)
		} else {
			rest = append(rest, name)
		}
	}
	return append(ubuntu, rest...)
}

// ChooseWSLDistro 返回 OrderedWSLDistros 的第一个候选；没有可用发行版时为空串。
func ChooseWSLDistro(list []string) string {
	if ordered := OrderedWSLDistros(list); len(ordered) > 0 {
		return ordered[0]
	}
	return ""
}

// DockerInstallScript 生成在 WSL 里以 root 运行的 Docker 安装 / 启动脚本。
// 顺序：已有 docker → 直接复用；否则官方 get.docker.com 脚本；下载器缺失或
// 失败时回退 apt 的 docker.io；最后尝试启动（systemd 或 service）。TOL 始终
// 以 `wsl -u root -e docker` 执行后续命令，因此不需要改日常用户的 docker 组。
func DockerInstallScript() string {
	var b strings.Builder
	b.WriteString("set -u\n")
	b.WriteString("if ! command -v docker >/dev/null 2>&1; then\n")
	b.WriteString("  ok=0\n")
	b.WriteString("  if command -v curl >/dev/null 2>&1; then\n")
	b.WriteString("    if curl -fsSL --connect-timeout 15 --max-time 180 https://get.docker.com -o /tmp/tol-get-docker.sh; then\n")
	b.WriteString("      sh /tmp/tol-get-docker.sh && ok=1\n")
	b.WriteString("    fi\n")
	b.WriteString("  elif command -v wget >/dev/null 2>&1; then\n")
	b.WriteString("    if wget -q -T 15 -O /tmp/tol-get-docker.sh https://get.docker.com; then\n")
	b.WriteString("      sh /tmp/tol-get-docker.sh && ok=1\n")
	b.WriteString("    fi\n")
	b.WriteString("  fi\n")
	b.WriteString("  if [ \"$ok\" != 1 ] && command -v apt-get >/dev/null 2>&1; then\n")
	b.WriteString("    echo 'get.docker.com failed, trying apt-get install docker.io'\n")
	b.WriteString("    apt-get update && DEBIAN_FRONTEND=noninteractive apt-get install -y docker.io && ok=1\n")
	b.WriteString("  fi\n")
	b.WriteString("  if ! command -v docker >/dev/null 2>&1; then\n")
	b.WriteString("    echo 'Docker engine installation failed' >&2; exit 1\n")
	b.WriteString("  fi\n")
	b.WriteString("fi\n")
	b.WriteString("if command -v systemctl >/dev/null 2>&1 && [ -d /run/systemd/system ]; then\n")
	b.WriteString("  systemctl enable --now docker >/dev/null 2>&1 || true\n")
	b.WriteString("fi\n")
	b.WriteString("if command -v service >/dev/null 2>&1; then\n")
	b.WriteString("  service docker start || true\n")
	b.WriteString("fi\n")
	b.WriteString("echo 'Docker installation step finished'\n")
	return b.String()
}

var dockerUserRe = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)
