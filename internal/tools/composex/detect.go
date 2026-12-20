package composex

import "strings"

// DetectDirection 猜测输入方向：以 docker run / docker container run 开头（可带
// 注释或续行）返回 from_run；Compose YAML（services: / version: / name: 开头）返回
// to_run；空输入或无法判断返回 ""。仅用于自动选择的默认方向，用户仍可显式指定。
func DetectDirection(src string) string {
	trimmed := strings.TrimSpace(strings.ReplaceAll(src, "\r\n", "\n"))
	if trimmed == "" {
		return ""
	}
	first := ""
	for _, line := range strings.Split(trimmed, "\n") {
		t := strings.TrimSpace(line)
		if t == "" || strings.HasPrefix(t, "#") {
			continue
		}
		first = t
		break
	}
	if first == "" {
		return ""
	}
	if dockerRunCommand(first) {
		return "from_run"
	}
	for _, key := range []string{"services:", "version:", "name:"} {
		if strings.HasPrefix(first, key) {
			return "to_run"
		}
	}
	if strings.Contains(trimmed, "\nservices:") || strings.Contains(trimmed, "\nversion:") {
		return "to_run"
	}
	for _, line := range strings.Split(trimmed, "\n") {
		t := strings.TrimSpace(line)
		if t != "" && !strings.HasPrefix(t, "#") && dockerRunCommand(t) {
			return "from_run"
		}
	}
	return ""
}

// dockerRunCommand 仅把以 docker run / docker container run 开头的行识别为
// Docker run 命令；docker compose up / docker build / docker ps 等不算，
// 避免自动方向误判后把用户输入送进不支持的转换并报错。
func dockerRunCommand(line string) bool {
	f := strings.Fields(line)
	if len(f) >= 2 && f[0] == "docker" && f[1] == "run" {
		return true
	}
	if len(f) >= 3 && f[0] == "docker" && f[1] == "container" && f[2] == "run" {
		return true
	}
	return false
}
