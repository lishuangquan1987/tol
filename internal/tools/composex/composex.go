// Package composex 提供 Docker Compose（YAML）与 docker run 命令之间的互转。
package composex

import (
	"errors"
	"fmt"
	"sort"
	"strconv"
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

// ensureMap 返回 m[key] 的子 map；不存在或类型不符时创建并写回。
func ensureMap(m map[string]any, key string) map[string]any {
	if child, ok := m[key].(map[string]any); ok {
		return child
	}
	child := map[string]any{}
	m[key] = child
	return child
}

// argvField 解析 Compose 的 entrypoint / command：列表按元素取用，字符串按 shell 规则拆分。
func argvField(v any) ([]string, error) {
	switch x := v.(type) {
	case nil:
		return nil, nil
	case string:
		if strings.TrimSpace(x) == "" {
			return nil, nil
		}
		return splitShell(x)
	case []string:
		return append([]string(nil), x...), nil
	case []any:
		out := make([]string, 0, len(x))
		for _, it := range x {
			s, ok := it.(string)
			if !ok {
				return nil, fmt.Errorf("expected string elements, got %T", it)
			}
			out = append(out, s)
		}
		return out, nil
	default:
		return nil, fmt.Errorf("expected string or list, got %T", v)
	}
}

func argvError(name, field string, err error) error {
	var ie *i18n.Error
	if errors.As(err, &ie) && ie.Key == "err.compose.quote" {
		return err
	}
	return i18n.E("err.compose.argv", name, field, err)
}

func isDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

// isPortSpec 允许单个端口或范围（如 8080-8085）。
func isPortSpec(s string) bool {
	lo, hi, hasRange := strings.Cut(s, "-")
	if !isDigits(lo) {
		return false
	}
	if !hasRange {
		return true
	}
	return isDigits(hi)
}

func portsFromCompose(v any) ([]string, error) {
	switch x := v.(type) {
	case nil:
		return nil, nil
	case string:
		if strings.TrimSpace(x) == "" {
			return nil, nil
		}
		return []string{x}, nil
	case []string:
		return append([]string(nil), x...), nil
	case []any:
		out := make([]string, 0, len(x))
		for _, it := range x {
			s, err := portEntryToRun(it)
			if err != nil {
				return nil, err
			}
			out = append(out, s)
		}
		return out, nil
	case map[string]any:
		s, err := portLongToRun(x)
		if err != nil {
			return nil, err
		}
		return []string{s}, nil
	default:
		return nil, i18n.E("err.compose.port", fmt.Sprint(x), fmt.Sprintf("unsupported type %T", x))
	}
}

func portEntryToRun(v any) (string, error) {
	switch x := v.(type) {
	case string:
		return x, nil
	case map[string]any:
		return portLongToRun(x)
	default:
		return "", i18n.E("err.compose.port", fmt.Sprint(v), fmt.Sprintf("unsupported type %T", v))
	}
}

// portLongToRun 把 Compose 端口长语法转成 docker run -p 的
// [host_ip:]published:target[/protocol] 形式。
func portLongToRun(m map[string]any) (string, error) {
	bad := func(detail string) error { return i18n.E("err.compose.port", fmt.Sprint(m), detail) }
	for k, val := range m {
		switch k {
		case "target", "published", "protocol", "host_ip", "mode":
		default:
			if val != nil {
				return "", bad("unsupported field " + k)
			}
		}
	}
	target := strings.TrimSpace(asString(m["target"]))
	published := strings.TrimSpace(asString(m["published"]))
	proto := strings.ToLower(strings.TrimSpace(asString(m["protocol"])))
	hostIP := strings.TrimSpace(asString(m["host_ip"]))
	mode := strings.ToLower(strings.TrimSpace(asString(m["mode"])))
	if target == "" {
		return "", bad("missing target")
	}
	if !isDigits(target) {
		return "", bad("invalid target port")
	}
	if published != "" && !isPortSpec(published) {
		return "", bad("invalid published port")
	}
	if mode != "" && mode != "ingress" {
		return "", bad("mode " + mode + " is not supported by docker run -p")
	}
	if proto == "" {
		proto = "tcp"
	}
	if proto != "tcp" && proto != "udp" && proto != "sctp" {
		return "", bad("unsupported protocol " + proto)
	}
	var b strings.Builder
	if hostIP != "" {
		b.WriteString(hostIP)
		b.WriteByte(':')
	}
	if published != "" {
		b.WriteString(published)
		b.WriteByte(':')
	}
	b.WriteString(target)
	if proto != "tcp" {
		b.WriteByte('/')
		b.WriteString(proto)
	}
	return b.String(), nil
}

func volumesFromCompose(v any) ([]string, error) {
	switch x := v.(type) {
	case nil:
		return nil, nil
	case string:
		if strings.TrimSpace(x) == "" {
			return nil, nil
		}
		return []string{x}, nil
	case []string:
		return append([]string(nil), x...), nil
	case []any:
		out := make([]string, 0, len(x))
		for _, it := range x {
			s, err := volumeEntryToRun(it)
			if err != nil {
				return nil, err
			}
			out = append(out, s)
		}
		return out, nil
	case map[string]any:
		s, err := volumeLongToRun(x)
		if err != nil {
			return nil, err
		}
		return []string{s}, nil
	default:
		return nil, i18n.E("err.compose.volume", fmt.Sprint(x), fmt.Sprintf("unsupported type %T", x))
	}
}

func volumeEntryToRun(v any) (string, error) {
	switch x := v.(type) {
	case string:
		return x, nil
	case map[string]any:
		return volumeLongToRun(x)
	default:
		return "", i18n.E("err.compose.volume", fmt.Sprint(v), fmt.Sprintf("unsupported type %T", v))
	}
}

func unsupportedVolumeOptions(m map[string]any, typ string) string {
	for k, val := range m {
		switch k {
		case "type", "source", "target", "read_only", "consistency":
			continue
		case "bind":
			if typ != "bind" {
				return "bind options on a non-bind volume"
			}
			opts, ok := val.(map[string]any)
			if !ok || len(opts) == 0 {
				continue
			}
			for okKey, ov := range opts {
				if okKey == "create_host_path" {
					if b, isBool := ov.(bool); isBool && b {
						continue
					}
					return "bind.create_host_path=false is not supported"
				}
				return "bind." + okKey + " is not supported"
			}
		case "volume":
			if typ != "volume" {
				return "volume options on a non-volume mount"
			}
			opts, ok := val.(map[string]any)
			if !ok || len(opts) == 0 {
				continue
			}
			for okKey := range opts {
				return "volume." + okKey + " is not supported"
			}
		default:
			if val != nil {
				return "unsupported field " + k
			}
		}
	}
	return ""
}

// volumeLongToRun 把 Compose 卷长语法转成 docker run -v 短语法：
// bind / volume → source:target[:ro]；tmpfs / npipe / cluster 等类型明确报错。
func volumeLongToRun(m map[string]any) (string, error) {
	bad := func(detail string) error { return i18n.E("err.compose.volume", fmt.Sprint(m), detail) }
	typ := strings.ToLower(strings.TrimSpace(asString(m["type"])))
	source := asString(m["source"])
	target := asString(m["target"])
	readOnly, _ := m["read_only"].(bool)
	if target == "" {
		return "", bad("missing target")
	}
	switch typ {
	case "bind":
		if source == "" {
			return "", bad("bind source is required")
		}
		if detail := unsupportedVolumeOptions(m, "bind"); detail != "" {
			return "", bad(detail)
		}
		out := source + ":" + target
		if readOnly {
			out += ":ro"
		}
		return out, nil
	case "volume":
		if detail := unsupportedVolumeOptions(m, "volume"); detail != "" {
			return "", bad(detail)
		}
		if source == "" {
			if readOnly {
				return "", bad("anonymous volume cannot be read-only in docker run -v short syntax")
			}
			return target, nil
		}
		out := source + ":" + target
		if readOnly {
			out += ":ro"
		}
		return out, nil
	default:
		if typ == "" {
			return "", bad("missing type (use bind or volume)")
		}
		return "", bad("unsupported volume type " + typ)
	}
}

// extraHostsFromCompose 同时支持列表（host:ip）与映射（host: ip）两种写法。
func extraHostsFromCompose(v any) []string {
	if m, ok := v.(map[string]any); ok {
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
				out = append(out, k+":"+asString(m[k]))
			}
		}
		return out
	}
	return asStringList(v)
}

// gpusFromDeploy 从 deploy.resources.reservations.devices 还原简单的 --gpus 参数。
func gpusFromDeploy(v any) []string {
	deploy, ok := v.(map[string]any)
	if !ok {
		return nil
	}
	resources, ok := deploy["resources"].(map[string]any)
	if !ok {
		return nil
	}
	reservations, ok := resources["reservations"].(map[string]any)
	if !ok {
		return nil
	}
	devices, ok := reservations["devices"].([]any)
	if !ok {
		return nil
	}
	var out []string
	for _, d := range devices {
		m, ok := d.(map[string]any)
		if !ok {
			continue
		}
		count := strings.TrimSpace(asString(m["count"]))
		if count == "all" {
			out = append(out, "all")
			continue
		}
		if count != "" {
			out = append(out, count)
			continue
		}
		if ids := asStringList(m["device_ids"]); len(ids) > 0 {
			out = append(out, "device="+strings.Join(ids, ","))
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
		ports, err := portsFromCompose(svcRaw["ports"])
		if err != nil {
			return "", err
		}
		addMany("-p", ports)
		volumes, err := volumesFromCompose(svcRaw["volumes"])
		if err != nil {
			return "", err
		}
		addMany("-v", volumes)
		addMany("--env-file", asStringList(svcRaw["env_file"]))
		addMany("-e", mapToKVs(svcRaw["environment"]))
		addMany("-l", mapToKVs(svcRaw["labels"]))
		addMany("--add-host", extraHostsFromCompose(svcRaw["extra_hosts"]))
		addMany("--dns", asStringList(svcRaw["dns"]))
		addMany("--tmpfs", asStringList(svcRaw["tmpfs"]))
		if b, ok := svcRaw["privileged"].(bool); ok && b {
			args = append(args, "--privileged")
		}
		addMany("--cap-add", asStringList(svcRaw["cap_add"]))
		addMany("--cap-drop", asStringList(svcRaw["cap_drop"]))
		addMany("--gpus", gpusFromDeploy(svcRaw["deploy"]))
		if lg, ok := svcRaw["logging"].(map[string]any); ok {
			add("--log-driver", asString(lg["driver"]))
			addMany("--log-opt", mapToKVs(lg["options"]))
		}
		if ul, ok := svcRaw["ulimits"].(map[string]any); ok {
			keys := make([]string, 0, len(ul))
			for k := range ul {
				keys = append(keys, k)
			}
			sort.Strings(keys)
			for _, k := range keys {
				switch u := ul[k].(type) {
				case map[string]any:
					soft := strings.TrimSpace(asString(u["soft"]))
					hard := strings.TrimSpace(asString(u["hard"]))
					switch {
					case soft != "" && hard != "":
						add("--ulimit", k+"="+soft+":"+hard)
					case soft != "":
						add("--ulimit", k+"="+soft+":"+soft)
					case hard != "":
						add("--ulimit", k+"="+hard+":"+hard)
					}
				default:
					if v := strings.TrimSpace(asString(ul[k])); v != "" {
						add("--ulimit", k+"="+v)
					}
				}
			}
		}
		ep, err := argvField(svcRaw["entrypoint"])
		if err != nil {
			return "", argvError(name, "entrypoint", err)
		}
		cmd, err := argvField(svcRaw["command"])
		if err != nil {
			return "", argvError(name, "command", err)
		}
		if len(ep) > 0 {
			if ep[0] == "" {
				return "", argvError(name, "entrypoint", errors.New("first entrypoint element is empty"))
			}
			add("--entrypoint", ep[0])
		}
		args = append(args, shellQuote(image))
		// docker run 的 --entrypoint 只接受可执行文件；多段 entrypoint 的其余元素
		// 与 command 一并放在镜像名之后，运行时 argv 与 Compose 的 entrypoint + command 一致。
		argv := make([]string, 0, len(ep)+len(cmd))
		if len(ep) > 1 {
			argv = append(argv, ep[1:]...)
		}
		argv = append(argv, cmd...)
		for _, c := range argv {
			args = append(args, shellQuote(c))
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
	case "--security-opt":
		return "security_opt"
	case "--device":
		return "devices"
	case "--sysctl":
		return "sysctls"
	}
	return strings.ReplaceAll(strings.TrimLeft(flag, "-"), "-", "_")
}

// onlyBoolShort 报告字符串是否只由无值短选项 d / i / t / P 组成（如 -dit）。
func onlyBoolShort(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if !strings.ContainsRune("ditP", rune(s[i])) {
			return false
		}
	}
	return true
}

// setLogging 把 --log-driver / --log-opt 写入 Compose 的 logging.driver 与
// logging.options 映射（而不是把它们都塞进一个标量字段）。
func setLogging(svc *composeService, flag, val string) error {
	logging, ok := svc.Extra["logging"].(map[string]any)
	if !ok {
		logging = map[string]any{}
		svc.Extra["logging"] = logging
	}
	switch flag {
	case "--log-driver":
		v := strings.TrimSpace(val)
		if v == "" {
			return i18n.E("err.compose.value", flag, val)
		}
		logging["driver"] = v
	case "--log-opt":
		k, v, ok := strings.Cut(val, "=")
		k = strings.TrimSpace(k)
		if !ok || k == "" {
			return i18n.E("err.compose.log_opt", val)
		}
		opts, ok := logging["options"].(map[string]any)
		if !ok {
			opts = map[string]any{}
			logging["options"] = opts
		}
		opts[k] = v
	}
	return nil
}

// addUlimit 把 --ulimit name=soft[:hard] 写入 Compose 的 ulimits 映射。
func addUlimit(svc *composeService, val string) error {
	name, spec, ok := strings.Cut(val, "=")
	name, spec = strings.TrimSpace(name), strings.TrimSpace(spec)
	if !ok || name == "" || spec == "" {
		return i18n.E("err.compose.ulimit", val)
	}
	parse := func(s string) (int64, error) {
		n, err := strconv.ParseInt(strings.TrimSpace(s), 10, 64)
		if err != nil {
			return 0, i18n.E("err.compose.ulimit", val)
		}
		return n, nil
	}
	var limit any
	if soft, hard, hasHard := strings.Cut(spec, ":"); hasHard {
		sv, err := parse(soft)
		if err != nil {
			return err
		}
		hv, err := parse(hard)
		if err != nil {
			return err
		}
		limit = map[string]any{"soft": sv, "hard": hv}
	} else {
		n, err := parse(spec)
		if err != nil {
			return err
		}
		limit = n
	}
	ulimits, ok := svc.Extra["ulimits"].(map[string]any)
	if !ok {
		ulimits = map[string]any{}
		svc.Extra["ulimits"] = ulimits
	}
	ulimits[name] = limit
	return nil
}

// addGpus 把常见 --gpus all / --gpus N 转成标准 Compose GPU 预留结构。
func addGpus(svc *composeService, val string) error {
	v := strings.TrimSpace(val)
	device := map[string]any{"driver": "nvidia", "capabilities": []string{"gpu"}}
	if strings.EqualFold(v, "all") {
		device["count"] = "all"
	} else if n, err := strconv.Atoi(v); err == nil && n > 0 {
		device["count"] = n
	} else {
		return i18n.E("err.compose.gpus", val)
	}
	deploy := ensureMap(svc.Extra, "deploy")
	resources := ensureMap(deploy, "resources")
	reservations := ensureMap(resources, "reservations")
	devices, _ := reservations["devices"].([]any)
	reservations["devices"] = append(devices, device)
	return nil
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
			} else if len(a) > 2 {
				// 短选项粘连写法：-p8080:80 / -m512m / -eKEY=VAL 等；或 -dit 这类组合布尔开关。
				if strings.ContainsRune("pvelmuwh", rune(a[1])) {
					flag, inlineVal, hasInline = a[:2], a[2:], true
				} else if onlyBoolShort(a[1:]) {
					i++
					continue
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
			case "--gpus":
				v, err := val()
				if err != nil {
					return "", err
				}
				if err := addGpus(&svc, v); err != nil {
					return "", err
				}
			case "--log-driver", "--log-opt":
				v, err := val()
				if err != nil {
					return "", err
				}
				if err := setLogging(&svc, flag, v); err != nil {
					return "", err
				}
			case "--ulimit":
				v, err := val()
				if err != nil {
					return "", err
				}
				if err := addUlimit(&svc, v); err != nil {
					return "", err
				}
			case "--ip":
				if _, err := val(); err != nil {
					return "", err
				}
				// Compose 服务没有顶层 ip 字段；静态 IP 必须挂在 networks.<name>.ipv4_address 下。
				return "", i18n.E("err.compose.ip_unsupported")
			case "--cidfile":
				if _, err := val(); err != nil {
					return "", err
				}
				return "", i18n.E("err.compose.flag_unsupported", flag)
			case "--stop-timeout":
				v, err := val()
				if err != nil {
					return "", err
				}
				if _, convErr := strconv.ParseInt(v, 10, 64); convErr != nil {
					return "", i18n.E("err.compose.value", flag, v)
				}
				// Compose 用 stop_grace_period（时长字符串）而不是 stop_timeout。
				svc.Extra["stop_grace_period"] = v + "s"
			case "--platform", "--mac-address", "--pull", "--shm-size", "--stop-signal", "--ipc", "--pid":
				v, err := val()
				if err != nil {
					return "", err
				}
				key := extraKey(flag)
				svc.Extra[key] = v
			case "--security-opt", "--device", "--sysctl":
				v, err := val()
				if err != nil {
					return "", err
				}
				key := extraKey(flag)
				svc.Extra[key] = append(asStringList(svc.Extra[key]), v)
			case "--read-only":
				svc.Extra["read_only"] = true
			default:
				// 不再猜测未知选项是否带值：直接返回本地化的未知选项错误，
				// 避免把选项值误当成镜像名或命令。
				return "", i18n.E("err.compose.flag_unknown", a)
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
