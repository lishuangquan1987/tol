// Package composex 提供 Docker Compose（YAML）与 docker run 命令之间的互转。
package composex

import (
	"errors"
	"fmt"
	"math"
	"net"
	"sort"
	"strconv"
	"strings"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/lishuangquan1987/tol/internal/i18n"
)

type composeService struct {
	Image         string                              `yaml:"image"`
	ContainerName string                              `yaml:"container_name,omitempty"`
	Hostname      string                              `yaml:"hostname,omitempty"`
	Restart       string                              `yaml:"restart,omitempty"`
	MemLimit      string                              `yaml:"mem_limit,omitempty"`
	CPUs          string                              `yaml:"cpus,omitempty"`
	NetworkMode   string                              `yaml:"network_mode,omitempty"`
	Networks      map[string]composeNetworkAttachment `yaml:"networks,omitempty"`
	User          string                              `yaml:"user,omitempty"`
	WorkingDir    string                              `yaml:"working_dir,omitempty"`
	Ports         []string                            `yaml:"ports,omitempty"`
	Volumes       []string                            `yaml:"volumes,omitempty"`
	Environment   []string                            `yaml:"environment,omitempty"`
	EnvFile       []string                            `yaml:"env_file,omitempty"`
	Labels        []string                            `yaml:"labels,omitempty"`
	ExtraHosts    []string                            `yaml:"extra_hosts,omitempty"`
	DNS           []string                            `yaml:"dns,omitempty"`
	Tmpfs         []string                            `yaml:"tmpfs,omitempty"`
	CapAdd        []string                            `yaml:"cap_add,omitempty"`
	CapDrop       []string                            `yaml:"cap_drop,omitempty"`
	Privileged    bool                                `yaml:"privileged,omitempty"`
	Entrypoint    []string                            `yaml:"entrypoint,omitempty"`
	Command       []string                            `yaml:"command,omitempty"`
	DependsOn     []string                            `yaml:"depends_on,omitempty"`
	Extra         map[string]any                      `yaml:",inline"`
}

// composeNetworkAttachment 是 RunToCompose 反向输出的 Compose 单网络附件配置；
// 字段顺序即 YAML 输出顺序，全部 omitempty（无附件时不会输出空映射 / 空字段）。
type composeNetworkAttachment struct {
	Aliases      []string `yaml:"aliases,omitempty"`
	IPv4Address  string   `yaml:"ipv4_address,omitempty"`
	IPv6Address  string   `yaml:"ipv6_address,omitempty"`
	LinkLocalIPs []string `yaml:"link_local_ips,omitempty"`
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
	case map[string]any, []any, []string:
		// 映射 / 列表不是标量字符串：返回空串，由调用方按字段错误 / 缺失处理；
		// 不能把 fmt.Sprint 的 `map[...]` 泄漏到输出命令或错误文案里。
		return ""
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
				return nil, errors.New("list elements must be strings")
			}
			out = append(out, s)
		}
		return out, nil
	default:
		return nil, errors.New("expected a string or list of strings")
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
		return nil, i18n.E("err.compose.port", safeSummary(x), "expected a string, list, or mapping")
	}
}

func portEntryToRun(v any) (string, error) {
	switch x := v.(type) {
	case string:
		return x, nil
	case map[string]any:
		return portLongToRun(x)
	default:
		return "", i18n.E("err.compose.port", safeSummary(v), "expected a string or mapping")
	}
}

// portLongToRun 把 Compose 端口长语法转成 docker run -p 的
// [host_ip:]published:target[/protocol] 形式。
func portLongToRun(m map[string]any) (string, error) {
	bad := func(detail string) error { return i18n.E("err.compose.port", mapSummary(m), detail) }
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
	if hostIP != "" {
		// Compose 的 host_ip 必须合法；IPv6 字面量在 docker run -p 中需加方括号。
		if net.ParseIP(hostIP) == nil {
			return "", bad("invalid host_ip " + hostIP)
		}
	}
	var b strings.Builder
	if hostIP != "" {
		if strings.Contains(hostIP, ":") {
			b.WriteByte('[')
			b.WriteString(hostIP)
			b.WriteByte(']')
		} else {
			b.WriteString(hostIP)
		}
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
		return nil, i18n.E("err.compose.volume", safeSummary(x), "expected a string, list, or mapping")
	}
}

func volumeEntryToRun(v any) (string, error) {
	switch x := v.(type) {
	case string:
		return x, nil
	case map[string]any:
		return volumeLongToRun(x)
	default:
		return "", i18n.E("err.compose.volume", safeSummary(v), "expected a string or mapping")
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
	bad := func(detail string) error { return i18n.E("err.compose.volume", mapSummary(m), detail) }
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

// fieldError 包装 Compose 字段级错误：带服务名与字段名，避免把 map[...] 之类
// 的 fmt.Sprint 结果静默传给 docker run。
func fieldError(name, field string, err error) error {
	return i18n.E("err.compose.field", name, field, err)
}

// safeSummary 为错误文案生成不含 map[...] / Go 类型名的简短摘要。
func safeSummary(v any) string {
	switch x := v.(type) {
	case nil:
		return "null"
	case map[string]any:
		return fmt.Sprintf("mapping(%d fields)", len(x))
	case []any:
		return fmt.Sprintf("list(%d items)", len(x))
	case []string:
		return fmt.Sprintf("list(%d items)", len(x))
	default:
		return asString(v)
	}
}

// mapSummary 把配置映射渲染成 {k=v, ...} 摘要（嵌套值不展开），避免 fmt.Sprint(map)
// 的 `map[...]` 出现在错误文案中。
func mapSummary(m map[string]any) string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		val := m[k]
		switch val.(type) {
		case map[string]any, []any, []string:
			parts = append(parts, k+"=<...>")
		default:
			parts = append(parts, k+"="+asString(val))
		}
	}
	return "{" + strings.Join(parts, ", ") + "}"
}

func isScalarValue(v any) bool {
	switch v.(type) {
	case string, int, int8, int16, int32, int64, uint, uint8, uint16, uint32, uint64, float32, float64, bool:
		return true
	}
	return false
}

// scalarList 解析 Compose 的字符串列表字段（nil / 字符串 / 标量列表）；遇到映射或
// 嵌套列表时返回错误，而不是把 map[...] 当成参数值传给 docker run。
func scalarList(v any) ([]string, error) {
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
			if _, ok := it.(map[string]any); ok {
				return nil, errors.New("nested mapping is not supported in a string list")
			}
			if !isScalarValue(it) {
				return nil, errors.New("list elements must be strings")
			}
			out = append(out, asString(it))
		}
		return out, nil
	default:
		return nil, errors.New("expected a string or list of strings")
	}
}

// pairsFromCompose 解析 Compose 的键值列表字段（environment / labels / logging.options）：
// 支持映射与字符串列表；嵌套映射 / 列表值明确报错，不再静默 fmt.Sprint 成 map[...]。
func pairsFromCompose(v any) ([]string, error) {
	switch x := v.(type) {
	case nil:
		return nil, nil
	case map[string]any:
		keys := make([]string, 0, len(x))
		for k := range x {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		out := make([]string, 0, len(keys))
		for _, k := range keys {
			val := x[k]
			if val == nil {
				out = append(out, k)
				continue
			}
			if !isScalarValue(val) {
				return nil, fmt.Errorf("nested value for key %q is not supported", k)
			}
			out = append(out, k+"="+asString(val))
		}
		return out, nil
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
			if !isScalarValue(it) {
				return nil, errors.New("list elements must be strings")
			}
			out = append(out, asString(it))
		}
		return out, nil
	default:
		return nil, errors.New("expected a mapping or list of strings")
	}
}

// envFileEntry 解析 env_file 长语法项 {path, required}。docker run --env-file 不支持
// 可选文件（缺失会失败），required: false 需明确拒绝，不能静默当必填或输出 map[...]。
func envFileEntry(m map[string]any) (string, error) {
	for k, val := range m {
		switch k {
		case "path", "required":
		default:
			if val != nil {
				return "", fmt.Errorf("unsupported field %s", k)
			}
		}
	}
	if rawPath, ok := m["path"]; ok && rawPath != nil && !isScalarValue(rawPath) {
		return "", errors.New("path must be a string")
	}
	path := strings.TrimSpace(asString(m["path"]))
	if path == "" {
		return "", errors.New("missing path")
	}
	if rawReq, ok := m["required"]; ok && rawReq != nil {
		req, isBool := rawReq.(bool)
		if !isBool {
			return "", errors.New("required must be a boolean")
		}
		if !req {
			return "", errors.New("required: false is not supported by docker run --env-file")
		}
	}
	return path, nil
}

// envFilesFromCompose 支持 env_file 的字符串 / 字符串列表 / 长语法映射（path）。
func envFilesFromCompose(v any) ([]string, error) {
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
	case map[string]any:
		p, err := envFileEntry(x)
		if err != nil {
			return nil, err
		}
		return []string{p}, nil
	case []any:
		out := make([]string, 0, len(x))
		for _, it := range x {
			switch e := it.(type) {
			case string:
				if strings.TrimSpace(e) != "" {
					out = append(out, e)
				}
			case map[string]any:
				p, err := envFileEntry(e)
				if err != nil {
					return nil, err
				}
				out = append(out, p)
			default:
				return nil, errors.New("env_file entries must be strings or path mappings")
			}
		}
		return out, nil
	default:
		return nil, errors.New("expected a string, list, or mapping")
	}
}

// networkAttachment 是 Compose 单网络挂载配置中可映射到 docker run 的部分：
// 网络名、aliases → --network-alias、ipv4_address → --ip、ipv6_address → --ip6、
// link_local_ips → --link-local-ip、mac_address → --mac-address。
type networkAttachment struct {
	name         string
	aliases      []string
	ipv4         string
	ipv6         string
	linkLocalIPs []string
	macAddress   string
}

// hasNetworkAttachmentOptions 报告网络配置是否包含挂在该网络上的附件选项（aliases /
// 静态 IPv4 / IPv6 / link-local IP / 网络级 mac_address）。这些选项只能与普通用户
// 自定义网络名一起使用；顶层 mac_address 是服务级字段，不在此列（特殊网络仍可用）。
func (a networkAttachment) hasNetworkAttachmentOptions() bool {
	return len(a.aliases) > 0 || a.ipv4 != "" || a.ipv6 != "" || len(a.linkLocalIPs) > 0 || a.macAddress != ""
}

func isNetworkOptionEmpty(v any) bool {
	switch x := v.(type) {
	case nil:
		return true
	case string:
		return strings.TrimSpace(x) == ""
	case []any:
		return len(x) == 0
	case map[string]any:
		return len(x) == 0
	default:
		return false
	}
}

func networkScalarValue(field string, v any) (string, error) {
	if !isScalarValue(v) {
		return "", fmt.Errorf("%s must be a string", field)
	}
	return strings.TrimSpace(asString(v)), nil
}

// parseNetworkAttachment 解析 map 形式 networks 的单个网络配置。常见配置项映射为
// docker run 参数；无法表达的非空未知键明确报错，不再静默丢弃。
func parseNetworkAttachment(name string, v any) (networkAttachment, error) {
	att := networkAttachment{name: name}
	if v == nil {
		return att, nil
	}
	cfg, ok := v.(map[string]any)
	if !ok {
		return att, fmt.Errorf("network %q configuration must be a mapping", name)
	}
	keys := make([]string, 0, len(cfg))
	for k := range cfg {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		val := cfg[k]
		switch k {
		case "aliases":
			aliases, err := scalarList(val)
			if err != nil {
				return att, fmt.Errorf("invalid aliases for network %q: %v", name, err)
			}
			for _, a := range aliases {
				if a = strings.TrimSpace(a); a != "" {
					att.aliases = append(att.aliases, a)
				}
			}
		case "ipv4_address":
			if isNetworkOptionEmpty(val) {
				continue
			}
			s, err := networkScalarValue(k, val)
			if err != nil {
				return att, fmt.Errorf("network %q: %v", name, err)
			}
			ip := net.ParseIP(s)
			if ip == nil || ip.To4() == nil {
				return att, fmt.Errorf("invalid ipv4_address %q for network %q", s, name)
			}
			att.ipv4 = ip.String()
		case "ipv6_address":
			if isNetworkOptionEmpty(val) {
				continue
			}
			s, err := networkScalarValue(k, val)
			if err != nil {
				return att, fmt.Errorf("network %q: %v", name, err)
			}
			ip := net.ParseIP(s)
			if ip == nil || ip.To4() != nil {
				return att, fmt.Errorf("invalid ipv6_address %q for network %q", s, name)
			}
			att.ipv6 = ip.String()
		case "mac_address":
			if isNetworkOptionEmpty(val) {
				continue
			}
			s, err := networkScalarValue(k, val)
			if err != nil {
				return att, fmt.Errorf("network %q: %v", name, err)
			}
			hw, err := net.ParseMAC(s)
			if err != nil {
				return att, fmt.Errorf("invalid mac_address %q for network %q", s, name)
			}
			att.macAddress = hw.String()
		case "priority", "gw_priority":
			// Compose 的网络连接优先级 / 网关优先级只影响多网络连接顺序；
			// docker run 单 --network 无对应参数，合法输入直接忽略。
			continue
		case "link_local_ips":
			ips, err := scalarList(val)
			if err != nil {
				return att, fmt.Errorf("invalid link_local_ips for network %q: %v", name, err)
			}
			for _, s := range ips {
				if s = strings.TrimSpace(s); s == "" {
					continue
				}
				ip := net.ParseIP(s)
				if ip == nil {
					return att, fmt.Errorf("invalid link_local_ip %q for network %q", s, name)
				}
				att.linkLocalIPs = append(att.linkLocalIPs, ip.String())
			}
		default:
			if !isNetworkOptionEmpty(val) {
				return att, fmt.Errorf("unsupported network option %q for network %q", k, name)
			}
		}
	}
	return att, nil
}

// networkAttachmentsFromCompose 解析 Compose 的 networks：字符串、名称列表或映射
// （网络名 → 配置映射）。单网络由调用方转成 --network + alias / 静态 IP 参数；
// 多网络由调用方给出本地化错误。
func networkAttachmentsFromCompose(v any) ([]networkAttachment, error) {
	switch x := v.(type) {
	case nil:
		return nil, nil
	case string:
		if s := strings.TrimSpace(x); s != "" {
			return []networkAttachment{{name: s}}, nil
		}
		return nil, nil
	case []string:
		out := make([]networkAttachment, 0, len(x))
		for _, s := range x {
			if s = strings.TrimSpace(s); s != "" {
				out = append(out, networkAttachment{name: s})
			}
		}
		return out, nil
	case []any:
		out := make([]networkAttachment, 0, len(x))
		for _, it := range x {
			s, ok := it.(string)
			if !ok {
				return nil, errors.New("network list entries must be names")
			}
			if s = strings.TrimSpace(s); s != "" {
				out = append(out, networkAttachment{name: s})
			}
		}
		return out, nil
	case map[string]any:
		keys := make([]string, 0, len(x))
		for k := range x {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		out := make([]networkAttachment, 0, len(keys))
		for _, k := range keys {
			if strings.TrimSpace(k) == "" {
				return nil, errors.New("empty network name")
			}
			att, err := parseNetworkAttachment(k, x[k])
			if err != nil {
				return nil, err
			}
			out = append(out, att)
		}
		return out, nil
	default:
		return nil, errors.New("expected a network name, list, or mapping")
	}
}

// networksFromCompose 保留旧签名（仅返回网络名），供兼容调用。
func networksFromCompose(v any) ([]string, error) {
	atts, err := networkAttachmentsFromCompose(v)
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(atts))
	for _, a := range atts {
		names = append(names, a.name)
	}
	return names, nil
}

// extraHostsFromCompose 同时支持列表（host:ip）与映射（host: ip）两种写法。
func extraHostsFromCompose(v any) ([]string, error) {
	if m, ok := v.(map[string]any); ok {
		keys := make([]string, 0, len(m))
		for k := range m {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		out := make([]string, 0, len(keys))
		for _, k := range keys {
			if strings.TrimSpace(k) == "" {
				return nil, errors.New("empty host name")
			}
			val := m[k]
			if val == nil {
				out = append(out, k)
				continue
			}
			if !isScalarValue(val) {
				return nil, fmt.Errorf("nested value for host %q is not supported", k)
			}
			out = append(out, k+":"+asString(val))
		}
		return out, nil
	}
	return scalarList(v)
}

// maxStopTimeoutSeconds 是 time.Duration 能表示的最大整秒数（约 292 年），
// 也是 stop_grace_period 可回环到 time.ParseDuration 的上限。
const maxStopTimeoutSeconds = int64(math.MaxInt64) / int64(time.Second)

// stopTimeoutSeconds 把 Compose 的 stop_grace_period（Go duration 字符串，如 30s /
// 1m30s，或整数秒）转成 docker run --stop-timeout 需要的整数秒；负数与超出
// time.Duration 可表示范围的秒数返回错误（避免正反向回环丢失 / 溢出）。
func stopTimeoutSeconds(v string) (int64, error) {
	s := strings.TrimSpace(v)
	if s == "" {
		return 0, errors.New("empty duration")
	}
	if secs, err := strconv.ParseInt(s, 10, 64); err == nil {
		if secs < 0 {
			return 0, fmt.Errorf("negative duration %q", v)
		}
		if secs > maxStopTimeoutSeconds {
			return 0, fmt.Errorf("duration %q exceeds the maximum of %d seconds", v, maxStopTimeoutSeconds)
		}
		return secs, nil
	}
	d, err := time.ParseDuration(s)
	if err != nil {
		return 0, fmt.Errorf("invalid duration %q", v)
	}
	if d < 0 {
		return 0, fmt.Errorf("negative duration %q", v)
	}
	if d%time.Second != 0 {
		return 0, fmt.Errorf("duration %q is not a whole number of seconds", v)
	}
	return int64(d / time.Second), nil
}

// isPlainNetworkName 报告 --network 值是否为可承载网络附件（alias / 静态 IP /
// link-local IP）的普通用户自定义网络名。host / none / bridge / default 与
// container:* / service:* 等特殊模式无法承载这些附件，必须报错而不是静默丢弃。
func isPlainNetworkName(n string) bool {
	if n == "" || n == "host" || n == "none" || n == "bridge" || n == "default" {
		return false
	}
	if strings.HasPrefix(n, "container:") || strings.HasPrefix(n, "service:") {
		return false
	}
	return true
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
		if ids, err := scalarList(m["device_ids"]); err == nil && len(ids) > 0 {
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
		// scalarField 取出标量字符串字段；map / 列表等非标量值不再经 asString 的
		// fmt.Sprint 变成 `map[...]`，而是返回本地化字段错误。
		scalarField := func(field string) (string, error) {
			raw, exists := svcRaw[field]
			if !exists || raw == nil {
				return "", nil
			}
			if !isScalarValue(raw) {
				return "", fieldError(name, field, errors.New("expected a scalar value"))
			}
			return asString(raw), nil
		}
		if rawImage, exists := svcRaw["image"]; exists && rawImage != nil && !isScalarValue(rawImage) {
			return "", fieldError(name, "image", errors.New("expected a string"))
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
		containerName, err := scalarField("container_name")
		if err != nil {
			return "", err
		}
		if containerName == "" {
			containerName = name
		}
		add("--name", containerName)
		hostname, err := scalarField("hostname")
		if err != nil {
			return "", err
		}
		add("--hostname", hostname)
		user, err := scalarField("user")
		if err != nil {
			return "", err
		}
		add("-u", user)
		workingDir, err := scalarField("working_dir")
		if err != nil {
			return "", err
		}
		add("-w", workingDir)
		restart, err := scalarField("restart")
		if err != nil {
			return "", err
		}
		add("--restart", restart)
		if raw, ok := svcRaw["stop_grace_period"]; ok && raw != nil {
			if !isScalarValue(raw) {
				return "", fieldError(name, "stop_grace_period", errors.New("expected a duration string or integer seconds"))
			}
			secs, err := stopTimeoutSeconds(asString(raw))
			if err != nil {
				return "", fieldError(name, "stop_grace_period", err)
			}
			add("--stop-timeout", strconv.FormatInt(secs, 10))
		}
		memLimit, err := scalarField("mem_limit")
		if err != nil {
			return "", err
		}
		add("-m", memLimit)
		cpus, err := scalarField("cpus")
		if err != nil {
			return "", err
		}
		add("--cpus", cpus)
		// 与 RunToCompose 的输出对称：命令行支持并写入 Extra 的常见运行选项
		// 必须在这里回映射，否则双向转换一轮就静默丢失安全 / 运行配置。
		pullPolicy, err := scalarField("pull_policy")
		if err != nil {
			return "", err
		}
		add("--pull", pullPolicy)
		platform, err := scalarField("platform")
		if err != nil {
			return "", err
		}
		add("--platform", platform)
		shmSize, err := scalarField("shm_size")
		if err != nil {
			return "", err
		}
		add("--shm-size", shmSize)
		stopSignal, err := scalarField("stop_signal")
		if err != nil {
			return "", err
		}
		add("--stop-signal", stopSignal)
		ipcMode, err := scalarField("ipc")
		if err != nil {
			return "", err
		}
		add("--ipc", ipcMode)
		pidMode, err := scalarField("pid")
		if err != nil {
			return "", err
		}
		add("--pid", pidMode)
		if raw, exists := svcRaw["read_only"]; exists && raw != nil {
			ro, ok := raw.(bool)
			if !ok {
				return "", fieldError(name, "read_only", errors.New("expected a boolean"))
			}
			if ro {
				args = append(args, "--read-only")
			}
		}
		securityOpts, err := scalarList(svcRaw["security_opt"])
		if err != nil {
			return "", fieldError(name, "security_opt", err)
		}
		addMany("--security-opt", securityOpts)
		deviceVals, err := scalarList(svcRaw["devices"])
		if err != nil {
			return "", fieldError(name, "devices", err)
		}
		addMany("--device", deviceVals)
		sysctlVals, err := pairsFromCompose(svcRaw["sysctls"])
		if err != nil {
			return "", fieldError(name, "sysctls", err)
		}
		addMany("--sysctl", sysctlVals)
		netModeField, err := scalarField("network_mode")
		if err != nil {
			return "", err
		}
		netMode := netModeField
		var netAttach *networkAttachment
		if netMode == "" && svcRaw["networks"] != nil {
			atts, err := networkAttachmentsFromCompose(svcRaw["networks"])
			if err != nil {
				return "", fieldError(name, "networks", err)
			}
			if len(atts) > 1 {
				// docker run 一次只能指定一个 --network，无法表达多网络；明确报错，
				// 不能只取第一个网络或输出 map[...]。
				names := make([]string, 0, len(atts))
				for _, a := range atts {
					names = append(names, a.name)
				}
				return "", i18n.E("err.compose.networks_multi", name, strings.Join(names, ", "))
			}
			if len(atts) == 1 {
				netMode = atts[0].name
				netAttach = &atts[0]
			}
		}
		add("--network", netMode)
		if netAttach != nil {
			// 与 RunToCompose 对称：host / none / bridge / default / container:* / service:*
			// 等特殊网络不能承载 alias / 静态 IP / link-local IP / 网络级 mac_address 附件
			// （反向会报 err.compose.network_attachment）；这里也明确拒绝，不输出反向自身会
			// 拒绝的 --network + 附件组合。无附件选项的特殊网络（空配置 / 仅 priority 等）
			// 仍只输出 --network，保持 network_mode 兼容；顶层 mac_address 是服务级字段，
			// 仍可与特殊网络一起输出并回环。
			if netAttach.hasNetworkAttachmentOptions() && !isPlainNetworkName(netMode) {
				return "", i18n.E("err.compose.network_attachment")
			}
			// 单网络 map 常见配置映射：aliases / 静态 IPv4 / IPv6 / link-local IP。
			addMany("--network-alias", netAttach.aliases)
			add("--ip", netAttach.ipv4)
			add("--ip6", netAttach.ipv6)
			addMany("--link-local-ip", netAttach.linkLocalIPs)
		}
		// 顶层 mac_address 与网络级 mac_address 都映射到 docker run 的全局 --mac-address；
		// 两者同时存在且不同则明确报冲突（相同时只输出一次），不让其中一个静默失效。
		topMAC := ""
		if raw, exists := svcRaw["mac_address"]; exists && raw != nil {
			if !isScalarValue(raw) {
				return "", fieldError(name, "mac_address", errors.New("expected a MAC address string"))
			}
			if s := strings.TrimSpace(asString(raw)); s != "" {
				hw, err := net.ParseMAC(s)
				if err != nil {
					return "", fieldError(name, "mac_address", fmt.Errorf("invalid MAC address %q", s))
				}
				topMAC = hw.String()
			}
		}
		mac := topMAC
		if netAttach != nil && netAttach.macAddress != "" {
			if mac != "" && !strings.EqualFold(mac, netAttach.macAddress) {
				return "", fieldError(name, "mac_address", fmt.Errorf("conflicts with networks.%s.mac_address %q", netAttach.name, netAttach.macAddress))
			}
			if mac == "" {
				mac = netAttach.macAddress
			}
		}
		add("--mac-address", mac)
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
		envFiles, err := envFilesFromCompose(svcRaw["env_file"])
		if err != nil {
			return "", fieldError(name, "env_file", err)
		}
		addMany("--env-file", envFiles)
		envVals, err := pairsFromCompose(svcRaw["environment"])
		if err != nil {
			return "", fieldError(name, "environment", err)
		}
		addMany("-e", envVals)
		labelVals, err := pairsFromCompose(svcRaw["labels"])
		if err != nil {
			return "", fieldError(name, "labels", err)
		}
		addMany("-l", labelVals)
		hostVals, err := extraHostsFromCompose(svcRaw["extra_hosts"])
		if err != nil {
			return "", fieldError(name, "extra_hosts", err)
		}
		addMany("--add-host", hostVals)
		dnsVals, err := scalarList(svcRaw["dns"])
		if err != nil {
			return "", fieldError(name, "dns", err)
		}
		addMany("--dns", dnsVals)
		tmpfsVals, err := scalarList(svcRaw["tmpfs"])
		if err != nil {
			return "", fieldError(name, "tmpfs", err)
		}
		addMany("--tmpfs", tmpfsVals)
		if b, ok := svcRaw["privileged"].(bool); ok && b {
			args = append(args, "--privileged")
		}
		capAddVals, err := scalarList(svcRaw["cap_add"])
		if err != nil {
			return "", fieldError(name, "cap_add", err)
		}
		addMany("--cap-add", capAddVals)
		capDropVals, err := scalarList(svcRaw["cap_drop"])
		if err != nil {
			return "", fieldError(name, "cap_drop", err)
		}
		addMany("--cap-drop", capDropVals)
		addMany("--gpus", gpusFromDeploy(svcRaw["deploy"]))
		if lg, ok := svcRaw["logging"].(map[string]any); ok {
			if drv, exists := lg["driver"]; exists && drv != nil && !isScalarValue(drv) {
				return "", fieldError(name, "logging.driver", errors.New("expected a string"))
			}
			add("--log-driver", asString(lg["driver"]))
			if optsVal, exists := lg["options"]; exists && optsVal != nil {
				if _, isMap := optsVal.(map[string]any); !isMap {
					return "", fieldError(name, "logging.options", errors.New("expected a mapping"))
				}
				opts, err := pairsFromCompose(optsVal)
				if err != nil {
					return "", fieldError(name, "logging.options", err)
				}
				addMany("--log-opt", opts)
			}
		} else if lgVal := svcRaw["logging"]; lgVal != nil {
			return "", fieldError(name, "logging", errors.New("expected a mapping"))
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
					softVal, softExists := u["soft"]
					hardVal, hardExists := u["hard"]
					if softExists && softVal != nil && !isScalarValue(softVal) {
						return "", fieldError(name, "ulimits", fmt.Errorf("nested soft value for %q is not supported", k))
					}
					if hardExists && hardVal != nil && !isScalarValue(hardVal) {
						return "", fieldError(name, "ulimits", fmt.Errorf("nested hard value for %q is not supported", k))
					}
					soft := strings.TrimSpace(asString(softVal))
					hard := strings.TrimSpace(asString(hardVal))
					switch {
					case soft != "" && hard != "":
						add("--ulimit", k+"="+soft+":"+hard)
					case soft != "":
						add("--ulimit", k+"="+soft+":"+soft)
					case hard != "":
						add("--ulimit", k+"="+hard+":"+hard)
					}
				default:
					if ul[k] != nil && !isScalarValue(ul[k]) {
						return "", fieldError(name, "ulimits", fmt.Errorf("unsupported value for %q", k))
					}
					if v := strings.TrimSpace(asString(ul[k])); v != "" {
						add("--ulimit", k+"="+v)
					}
				}
			}
		} else if ulRaw := svcRaw["ulimits"]; ulRaw != nil {
			return "", fieldError(name, "ulimits", errors.New("expected a mapping"))
		}
		epRaw, epPresent := svcRaw["entrypoint"]
		ep, err := argvField(epRaw)
		if err != nil {
			return "", argvError(name, "entrypoint", err)
		}
		cmd, err := argvField(svcRaw["command"])
		if err != nil {
			return "", argvError(name, "command", err)
		}
		if epPresent && epRaw != nil && len(ep) == 0 {
			// 空字符串 / 空列表 entrypoint 在 Compose 中用于清除镜像默认 ENTRYPOINT；
			// docker run 的等价写法是 --entrypoint ""（直接省略会保留镜像默认 entrypoint）。
			args = append(args, "--entrypoint", shellQuote(""))
		} else if len(ep) > 0 {
			if ep[0] == "" {
				if len(ep) > 1 {
					return "", argvError(name, "entrypoint", errors.New("empty first entrypoint element with additional arguments"))
				}
				// 与 RunToCompose 对 --entrypoint "" 的正向输出对齐：保留 "清除 entrypoint" 语义。
				args = append(args, "--entrypoint", shellQuote(""))
			} else {
				add("--entrypoint", ep[0])
			}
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
		// 网络附件参数（可重复 / 可多值）先存 pending，解析完选项后统一写入
		// networks.<name>；这样 --network-alias / --ip / --ip6 / --link-local-ip
		// 能在 --network 之前或之后任意顺序出现。
		var pendingAliases, pendingLinkLocalIPs []string
		var pendingIPv4, pendingIPv6 string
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
			case "-d", "--detach", "-i", "--interactive", "-t", "--tty", "-it", "-ti", "--init", "--rm", "--sig-proxy":
				// 常见布尔开关（长短形式等价）：docker run 的前台 / 交互 / TTY / init 等
				// 选项在 Compose 中由服务运行方式决定，不生成额外字段。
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
			case "--network-alias":
				v, err := val()
				if err != nil {
					return "", err
				}
				if v = strings.TrimSpace(v); v == "" {
					return "", i18n.E("err.compose.value", flag, v)
				}
				pendingAliases = append(pendingAliases, v)
			case "--link-local-ip":
				v, err := val()
				if err != nil {
					return "", err
				}
				ip := net.ParseIP(strings.TrimSpace(v))
				if ip == nil {
					return "", i18n.E("err.compose.value", flag, v)
				}
				pendingLinkLocalIPs = append(pendingLinkLocalIPs, ip.String())
			case "--ip":
				v, err := val()
				if err != nil {
					return "", err
				}
				ip := net.ParseIP(strings.TrimSpace(v))
				if ip == nil || ip.To4() == nil {
					return "", i18n.E("err.compose.value", flag, v)
				}
				pendingIPv4 = ip.String()
			case "--ip6":
				v, err := val()
				if err != nil {
					return "", err
				}
				ip := net.ParseIP(strings.TrimSpace(v))
				if ip == nil || ip.To4() != nil {
					return "", i18n.E("err.compose.value", flag, v)
				}
				pendingIPv6 = ip.String()
			case "--mac-address":
				v, err := val()
				if err != nil {
					return "", err
				}
				hw, macErr := net.ParseMAC(strings.TrimSpace(v))
				if macErr != nil {
					return "", i18n.E("err.compose.value", flag, v)
				}
				svc.Extra["mac_address"] = hw.String()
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
				secs, convErr := strconv.ParseInt(v, 10, 64)
				// 非负且不超过 time.Duration 可表示的最大整秒数：否则负数会产出
				// 无法回环的 stop_grace_period，超大数会令反向 ParseDuration 溢出。
				if convErr != nil || secs < 0 || secs > maxStopTimeoutSeconds {
					return "", i18n.E("err.compose.value", flag, v)
				}
				// Compose 用 stop_grace_period（时长字符串）而不是 stop_timeout。
				svc.Extra["stop_grace_period"] = strconv.FormatInt(secs, 10) + "s"
			case "--platform", "--pull", "--shm-size", "--stop-signal", "--ipc", "--pid":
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
		// 网络附件回环：有 alias / 静态 IP / link-local IP 时，必须配合普通用户自定义
		// --network 名称写入 networks.<name>，并清空 network_mode（避免两边同时输出）。
		// 没有 --network 或 --network 为 host/none/bridge/default/container:*/service:*
		// 等无法承载附件的模式时明确报本地化错误，不能静默丢弃附件。
		hasNetAttach := len(pendingAliases) > 0 || len(pendingLinkLocalIPs) > 0 || pendingIPv4 != "" || pendingIPv6 != ""
		if hasNetAttach {
			netName := strings.TrimSpace(svc.NetworkMode)
			if !isPlainNetworkName(netName) {
				return "", i18n.E("err.compose.network_attachment")
			}
			svc.Networks = map[string]composeNetworkAttachment{
				netName: {
					Aliases:      append([]string(nil), pendingAliases...),
					IPv4Address:  pendingIPv4,
					IPv6Address:  pendingIPv6,
					LinkLocalIPs: append([]string(nil), pendingLinkLocalIPs...),
				},
			}
			svc.NetworkMode = ""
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
