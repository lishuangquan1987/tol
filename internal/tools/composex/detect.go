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
	if strings.HasPrefix(first, "docker ") || strings.HasPrefix(first, "docker\t") ||
		strings.HasPrefix(first, "docker container ") || strings.HasPrefix(first, "docker container\t") {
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
	if strings.Contains(trimmed, "docker run ") || strings.Contains(trimmed, "docker container run ") {
		return "from_run"
	}
	return ""
}
