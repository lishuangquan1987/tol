// Package composex 提供 Docker Compose（YAML）与 docker run 命令之间的互转。
package composex

import (
	"fmt"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/lishuangquan1987/tol/internal/i18n"
)

type composeService struct {
	Image         string         `yaml:"image"`
	ContainerName string         `yaml:"container_name,omitempty"`
	Hostname      string         `yaml:"hostname,omitempty"`
	Restart       string         `yaml:"restart,omitempty"`
	MemLimit      string         `yaml:"mem_limit,omitempty"`
	CPUs          string         `yaml:"cpus,omitempty"`
	NetworkMode   string         `yaml:"network_mode,omitempty"`
	User          string         `yaml:"user,omitempty"`
	WorkingDir    string         `yaml:"working_dir,omitempty"`
	Ports         []string       `yaml:"ports,omitempty"`
	Volumes       []string       `yaml:"volumes,omitempty"`
	Environment   []string       `yaml:"environment,omitempty"`
	EnvFile       []string       `yaml:"env_file,omitempty"`
	Labels        []string       `yaml:"labels,omitempty"`
	ExtraHosts    []string       `yaml:"extra_hosts,omitempty"`
	DNS           []string       `yaml:"dns,omitempty"`
	Tmpfs         []string       `yaml:"tmpfs,omitempty"`
	CapAdd        []string       `yaml:"cap_add,omitempty"`
	CapDrop       []string       `yaml:"cap_drop,omitempty"`
	Privileged    bool           `yaml:"privileged,omitempty"`
	Entrypoint    []string       `yaml:"entrypoint,omitempty"`
	Command       []string       `yaml:"command,omitempty"`
	DependsOn     []string       `yaml:"depends_on,omitempty"`
	Extra         map[string]any `yaml:",inline"`
}

type composeFile struct {
	Services map[string]composeService `yaml:"services"`
}

func asString(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return x
	case int:
		return fmt.Sprint(x)
	case int64:
		return fmt.Sprint(x)
	case float64:
		return fmt.Sprint(x)
	case bool:
		if x {
			return "true"
		}
		return "false"
	default:
		return fmt.Sprint(x)
	}
}

func asStringList(v any) []string {
	switch x := v.(type) {
	case nil:
		return nil
	case string:
		return []string{x}
	case []any:
		out := make([]string, 0, len(x))
		for _, it := range x {
			out = append(out, asString(it))
		}
		return out
	case []string:
		return append([]string(nil), x...)
	default:
		return []string{asString(x)}
	}
}

func mapToKVs(v any) []string {
	m, ok := v.(map[string]any)
	if !ok {
		return asStringList(v)
	}
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := make([]string, 0, len(keys))
	for _, k := range keys {
		if m[k] == nil {
			out = append(out, k)
		} else {
			out = append(out, k+"="+asString(m[k]))
		}
	}
	return out
}

func shellQuote(s string) string {
	if s == "" {
		return "''"
	}
	safe := true
	for _, r := range s {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' ||
			strings.ContainsRune("_@%+=:,./-", r)) {
			safe = false
			break
		}
	}
	if safe {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// ComposeToRun 把 Docker Compose YAML 转成每个服务一条 docker run 命令。
func ComposeToRun(src string) (string, error) {
	if strings.TrimSpace(src) == "" {
		return "", i18n.E("err.compose.empty")
	}
	var doc map[string]any
	if err := yaml.Unmarshal([]byte(src), &doc); err != nil {
		return "", i18n.E("err.compose.yaml", err)
	}
	rawServices, ok := doc["services"].(map[string]any)
	if !ok || len(rawServices) == 0 {
		return "", i18n.E("err.compose.no_services")
	}
	names := make([]string, 0, len(rawServices))
	for name := range rawServices {
		names = append(names, name)
	}
	sort.Strings(names)
	var out strings.Builder
	for i, name := range names {
		svcRaw, ok := rawServices[name].(map[string]any)
		if !ok {
			return "", i18n.E("err.compose.service", name)
		}
		image := asString(svcRaw["image"])
		if image == "" {
			return "", i18n.E("err.compose.image", name)
		}
		args := []string{"docker", "run"}
		add := func(flag, val string) {
			if val != "" {
				args = append(args, flag, shellQuote(val))
			}
		}
		addMany := func(flag string, vals []string) {
			for _, v := range vals {
				add(flag, v)
			}
		}
		containerName := asString(svcRaw["container_name"])
		if containerName == "" {
			containerName = name
		}
		add("--name", containerName)
		add("--hostname", asString(svcRaw["hostname"]))
		add("-u", asString(svcRaw["user"]))
		add("-w", asString(svcRaw["working_dir"]))
		add("--restart", asString(svcRaw["restart"]))
		add("-m", asString(svcRaw["mem_limit"]))
		add("--cpus", asString(svcRaw["cpus"]))
		netMode := asString(svcRaw["network_mode"])
		if netMode == "" {
			if nets := asStringList(svcRaw["networks"]); len(nets) > 0 {
				netMode = nets[0]
			} else if nm, ok := svcRaw["networks"].(map[string]any); ok && len(nm) > 0 {
				names := make([]string, 0, len(nm))
				for k := range nm {
					names = append(names, k)
				}
				sort.Strings(names)
				netMode = names[0]
			}
		}
		add("--network", netMode)
		addMany("-p", asStringList(svcRaw["ports"]))
		addMany("-v", asStringList(svcRaw["volumes"]))
		addMany("--env-file", asStringList(svcRaw["env_file"]))
		addMany("-e", mapToKVs(svcRaw["environment"]))
		addMany("-l", mapToKVs(svcRaw["labels"]))
		addMany("--add-host", asStringList(svcRaw["extra_hosts"]))
		addMany("--dns", asStringList(svcRaw["dns"]))
		addMany("--tmpfs", asStringList(svcRaw["tmpfs"]))
		if b, ok := svcRaw["privileged"].(bool); ok && b {
			args = append(args, "--privileged")
		}
		addMany("--cap-add", asStringList(svcRaw["cap_add"]))
		addMany("--cap-drop", asStringList(svcRaw["cap_drop"]))
		if ep := asStringList(svcRaw["entrypoint"]); len(ep) > 0 {
			add("--entrypoint", ep[0])
			if len(ep) > 1 {
				// 多段 entrypoint 只能用 shell 形式包一层
				args = append(args, "--")
			}
		}
		args = append(args, shellQuote(image))
		cmd := asStringList(svcRaw["command"])
		if len(cmd) > 0 {
			if ep := asStringList(svcRaw["entrypoint"]); len(ep) > 1 {
				cmd = append(ep[1:], cmd...)
			}
			for _, c := range cmd {
				args = append(args, shellQuote(c))
			}
		}
		if i > 0 {
			out.WriteString("\n\n")
		}
		fmt.Fprintf(&out, "# %s\n", name)
		out.WriteString(strings.Join(args, " "))
	}
	return out.String(), nil
}

// splitShell 按 shell 规则拆分参数字符串（支持单双引号与反斜杠转义）。
func splitShell(s string) ([]string, error) {
	var args []string
	var cur strings.Builder
	has := false
	inSingle, inDouble := false, false
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case inSingle:
			if c == '\'' {
				inSingle = false
			} else {
				cur.WriteByte(c)
			}
		case inDouble:
			if c == '"' {
				inDouble = false
			} else if c == '\\' && i+1 < len(s) {
				i++
				switch s[i] {
				case 'n':
					cur.WriteByte('\n')
				case 't':
					cur.WriteByte('\t')
				case '"', '\\', '$', '`':
					cur.WriteByte(s[i])
				default:
					cur.WriteByte('\\')
					cur.WriteByte(s[i])
				}
			} else {
				cur.WriteByte(c)
			}
		case c == '\'':
			inSingle, has = true, true
		case c == '"':
			inDouble, has = true, true
		case c == '\\':
			has = true
			if i+1 < len(s) {
				i++
				if s[i] == '\n' {
					continue
				}
				cur.WriteByte(s[i])
			} else {
				cur.WriteByte('\\')
			}
		case c == ' ' || c == '\t' || c == '\r' || c == '\n':
			if has {
				args = append(args, cur.String())
				cur.Reset()
				has = false
			}
		default:
			cur.WriteByte(c)
			has = true
		}
	}
	if inSingle || inDouble {
		return nil, i18n.E("err.compose.quote")
	}
	if has {
		args = append(args, cur.String())
	}
	return args, nil
}

func extraKey(flag string) string {
	switch flag {
	case "--pull":
		return "pull_policy"
	case "--mac-address":
		return "mac_address"
	case "--log-driver", "--log-opt":
		return "logging"
	case "--security-opt":
		return "security_opt"
	case "--device":
		return "devices"
	case "--sysctl":
		return "sysctls"
	}
	return strings.ReplaceAll(strings.TrimLeft(flag, "-"), "-", "_")
}

func sanitizeServiceName(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9', r == '_', r == '-':
			b.WriteRune(r)
		case r >= 'A' && r <= 'Z':
			b.WriteRune(r + 32)
		default:
			b.WriteByte('_')
		}
	}
	out := strings.Trim(b.String(), "_")
	if out == "" {
		out = "svc"
	}
	return out
}

// RunToCompose 把一行或多行 docker run 命令转换成 Compose YAML。
func RunToCompose(src string) (string, error) {
	if strings.TrimSpace(src) == "" {
		return "", i18n.E("err.compose.empty")
	}
	// 去掉行尾续行符，把每条命令拼成一行；空行 / 下一条 docker 命令开始前结算上一条。
	var cmds []string
	var cur strings.Builder
	flush := func() {
		if s := strings.TrimSpace(cur.String()); s != "" {
			cmds = append(cmds, s)
		}
		cur.Reset()
	}
	for _, line := range strings.Split(strings.ReplaceAll(src, "\r\n", "\n"), "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			flush()
			continue
		}
		if strings.HasPrefix(trimmed, "#") {
			continue
		}
		if cur.Len() > 0 && (strings.HasPrefix(trimmed, "docker ") || strings.HasPrefix(trimmed, "docker\t")) {
			flush()
		}
		if strings.HasSuffix(trimmed, "\\") {
			cur.WriteString(strings.TrimSuffix(trimmed, "\\") + " ")
			continue
		}
		cur.WriteString(trimmed)
		flush()
	}
	flush()
	services := map[string]composeService{}
	for _, cmd := range cmds {
		args, err := splitShell(cmd)
		if err != nil {
			return "", err
		}
		// 找到 docker [container] run 之后的部分
		start := -1
		for i := 0; i < len(args); i++ {
			if args[i] == "run" && i > 0 && (args[i-1] == "docker" || args[i-1] == "container") {
				start = i + 1
				break
			}
		}
		if start < 0 || start >= len(args) {
			return "", i18n.E("err.compose.not_run")
		}
		rest := args[start:]
		var svc composeService
		svc.Extra = map[string]any{}
		privileged := false
		i := 0
		needValue := func(flag string) (string, error) {
			if i+1 >= len(rest) {
				return "", i18n.E("err.compose.flag_value", flag)
			}
			i++
			return rest[i], nil
		}
		for i < len(rest) {
			a := rest[i]
			if a == "--" {
				i++
				break
			}
			if !strings.HasPrefix(a, "-") || a == "-" {
				break
			}
			// 处理 --flag=value
			flag, inlineVal, hasInline := a, "", false
			if strings.HasPrefix(a, "--") {
				if eq := strings.IndexByte(a, '='); eq > 0 {
					flag, inlineVal, hasInline = a[:eq], a[eq+1:], true
				}
			}
			val := func() (string, error) {
				if hasInline {
					return inlineVal, nil
				}
				return needValue(flag)
			}
			switch flag {
			case "-d", "--detach", "-i", "-t", "-it", "-ti", "--init", "--rm":
				// 忽略
			case "--privileged":
				privileged = true
			case "-p", "--publish":
				v, err := val()
				if err != nil {
					return "", err
				}
				svc.Ports = append(svc.Ports, v)
			case "-v", "--volume":
				v, err := val()
				if err != nil {
					return "", err
				}
				svc.Volumes = append(svc.Volumes, v)
			case "--name":
				v, err := val()
				if err != nil {
					return "", err
				}
				svc.ContainerName = v
			case "-h", "--hostname":
				v, err := val()
				if err != nil {
					return "", err
				}
				svc.Hostname = v
			case "-u", "--user":
				v, err := val()
				if err != nil {
					return "", err
				}
				svc.User = v
			case "-w", "--workdir":
				v, err := val()
				if err != nil {
					return "", err
				}
				svc.WorkingDir = v
			case "--restart":
				v, err := val()
				if err != nil {
					return "", err
				}
				svc.Restart = v
			case "--network", "--net":
				v, err := val()
				if err != nil {
					return "", err
				}
				svc.NetworkMode = v
			case "-e", "--env":
				v, err := val()
				if err != nil {
					return "", err
				}
				svc.Environment = append(svc.Environment, v)
			case "--env-file":
				v, err := val()
				if err != nil {
					return "", err
				}
				svc.EnvFile = append(svc.EnvFile, v)
			case "-l", "--label":
				v, err := val()
				if err != nil {
					return "", err
				}
				svc.Labels = append(svc.Labels, v)
			case "--add-host":
				v, err := val()
				if err != nil {
					return "", err
				}
				svc.ExtraHosts = append(svc.ExtraHosts, v)
			case "--dns":
				v, err := val()
				if err != nil {
					return "", err
				}
				svc.DNS = append(svc.DNS, v)
			case "--tmpfs":
				v, err := val()
				if err != nil {
					return "", err
				}
				svc.Tmpfs = append(svc.Tmpfs, v)
			case "--cap-add":
				v, err := val()
				if err != nil {
					return "", err
				}
				svc.CapAdd = append(svc.CapAdd, v)
			case "--cap-drop":
				v, err := val()
				if err != nil {
					return "", err
				}
				svc.CapDrop = append(svc.CapDrop, v)
			case "--entrypoint":
				v, err := val()
				if err != nil {
					return "", err
				}
				svc.Entrypoint = []string{v}
			case "-m", "--memory":
				v, err := val()
				if err != nil {
					return "", err
				}
				svc.MemLimit = v
			case "--cpus":
				v, err := val()
				if err != nil {
					return "", err
				}
				svc.CPUs = v
			case "--publish-all", "-P":
				// 布尔开关，无值
			case "--platform", "--ip", "--mac-address", "--log-driver", "--log-opt", "--pull", "--shm-size", "--stop-signal", "--stop-timeout", "--ipc", "--pid":
				v, err := val()
				if err != nil {
					return "", err
				}
				key := extraKey(flag)
				svc.Extra[key] = v
			case "--security-opt", "--device", "--sysctl", "--ulimit":
				v, err := val()
				if err != nil {
					return "", err
				}
				key := extraKey(flag)
				svc.Extra[key] = append(asStringList(svc.Extra[key]), v)
			case "--read-only":
				svc.Extra["read_only"] = true
			default:
				// 未知带值选项：尽量跳过下一个参数，未知布尔选项忽略
				if !strings.HasPrefix(flag, "--") && len(flag) > 2 && !hasInline {
					// 组合短选项（如 -dp 8080:80）：拆开处理太复杂，按未知处理
					return "", i18n.E("err.compose.flag_unknown", flag)
				}
				if !hasInline {
					// 可能是 --flag=value 以外的未知开关；保守忽略
				}
			}
			i++
		}
		if i >= len(rest) {
			return "", i18n.E("err.compose.image_missing")
		}
		svc.Image = rest[i]
		if i+1 < len(rest) {
			svc.Command = append([]string(nil), rest[i+1:]...)
		}
		svc.Privileged = privileged
		if len(svc.Extra) == 0 {
			svc.Extra = nil
		}
		name := svc.ContainerName
		if name == "" {
			img := svc.Image
			if slash := strings.LastIndexByte(img, '/'); slash >= 0 {
				img = img[slash+1:]
			}
			if colon := strings.IndexByte(img, ':'); colon >= 0 {
				img = img[:colon]
			}
			name = sanitizeServiceName(img)
		} else {
			name = sanitizeServiceName(name)
		}
		base := name
		for k := 2; ; k++ {
			if _, exists := services[name]; !exists {
				break
			}
			name = fmt.Sprintf("%s_%d", base, k)
		}
		services[name] = svc
	}
	if len(services) == 0 {
		return "", i18n.E("err.compose.not_run")
	}
	doc := composeFile{Services: services}
	b, err := yaml.Marshal(&doc)
	if err != nil {
		return "", i18n.E("err.compose.yaml", err)
	}
	return strings.TrimRight(string(b), "\n"), nil
}
