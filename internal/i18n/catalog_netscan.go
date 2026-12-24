package i18n

// catalog_netscan 收录网络扫描页（局域网存活扫描 / 端口扫描）的界面文案与错误。
// 键集合需与英文一一对应（见 catalog_test）。
var extraNetscanZh = map[string]string{
	"tool.netscan.name":    "网络扫描",
	"tool.netscan.summary": "并发 ping 扫描局域网内存活主机，再对指定 IP 并发扫描开放端口（TCP 连接，实时出结果，可随时取消）",

	"netscan.title":       "网络扫描",
	"netscan.desc":        "并发 ping 一段网段找出存活主机（每台 1 秒超时、最多 256 并发；Windows 走原生 ICMP，Linux / macOS 用系统 ping）→ 点结果行的「扫描端口」对它并发 TCP 扫描开放端口（最多 512 并发）。结果实时显示，随时可取消。",
	"netscan.web_degrade": "网络扫描需要桌面端：Web 端无法执行系统 ping，也不能建立 TCP 连接。",

	"netscan.alive.title":            "存活主机",
	"netscan.alive.placeholder":      "网段 / IP / IP 范围，例如 192.168.1.0/24、10.0.0.1-10.0.0.50、192.168.1.1-254",
	"netscan.alive.aria":             "存活扫描目标",
	"netscan.run":                    "开始扫描",
	"netscan.running":                "正在扫描…（已扫 %d / 共 %d）",
	"netscan.cancel":                 "取消扫描",
	"netscan.alive.summary":          "发现 %d 台存活 · 已扫 %d/%d · 耗时 %s",
	"netscan.alive.done":             "扫描完成：发现 %d 台存活主机，耗时 %s。",
	"netscan.canceled":               "扫描已取消。",
	"netscan.alive.none":             "没有发现存活主机。部分设备禁 ping，可直接用下面的端口扫描。",
	"netscan.alive.empty_hint":       "输入网段后点「开始扫描」，存活主机会实时出现在下方。",
	"netscan.alive.scan_ports":       "扫描端口",
	"netscan.rows_more":              "只显示前 %d 行，其余见「复制」结果。",
	"netscan.copy":                   "复制结果",
	"netscan.ports.title":            "端口扫描",
	"netscan.ports.ip_placeholder":   "目标 IP，例如 192.168.1.1",
	"netscan.ports.ip_aria":          "端口扫描目标 IP",
	"netscan.ports.spec_placeholder": "端口，例如 80,443 或 1-1024；留空用常用端口",
	"netscan.ports.spec_aria":        "要扫描的端口列表",
	"netscan.ports.fill_common":      "常用端口",
	"netscan.ports.summary":          "开放 %d · 关闭 %d · 过滤 %d · 已扫 %d/%d · 耗时 %s",
	"netscan.ports.summary_live":     "开放 %d · 已扫 %d/%d · 耗时 %s",
	"netscan.ports.done":             "扫描完成：开放 %d 个端口，耗时 %s。",
	"netscan.ports.none":             "没有发现开放端口。",
	"netscan.ports.empty_hint":       "输入 IP 与端口后点「开始扫描」；端口留空将扫描常用端口。",
	"netscan.ports.big":              "本次要扫 %d 个端口，可能需要几分钟，可随时取消。",

	"err.netscan.targets_empty":    "请输入要扫描的网段 / IP / IP 范围。",
	"err.netscan.bad_token":        "无法识别的目标：%s（示例：192.168.1.0/24、10.0.0.1-10.0.0.50、192.168.1.1-254）",
	"err.netscan.range_order":      "范围起止颠倒：%s",
	"err.netscan.v6_prefix":        "暂不支持展开 IPv6 网段：%s（可以输入单个 IPv6 地址）",
	"err.netscan.too_many_hosts":   "目标数超过上限 %d，请缩小网段或范围。",
	"err.netscan.bad_ip":           "IP 地址不合法：%s",
	"err.netscan.ports_empty":      "请输入要扫描的端口（1–65535，示例：80,443 或 1-1024）。",
	"err.netscan.bad_port":         "端口或端口范围不合法：%s（1–65535，示例：80,443 或 1-1024）",
	"err.netscan.port_range_order": "端口范围起止颠倒：%s",
	"err.netscan.too_many_ports":   "端口数超过上限 %d。",
	"err.netscan.run_failed":       "扫描失败：%v",
}

var extraNetscanEn = map[string]string{
	"tool.netscan.name":    "Network scanner",
	"tool.netscan.summary": "Ping-sweep a subnet for live hosts concurrently, then port-scan a chosen IP with concurrent TCP connects (live results, cancel anytime)",

	"netscan.title":       "Network scanner",
	"netscan.desc":        "Concurrently ping a subnet to find live hosts (1 s timeout each, up to 256 workers; native ICMP on Windows, system ping on Linux / macOS) → click “Scan ports” on a result row to TCP-scan that IP concurrently (up to 512 workers). Results appear live; cancel anytime.",
	"netscan.web_degrade": "Network scanning requires the desktop app: the Web build cannot run system ping or open TCP connections.",

	"netscan.alive.title":            "Alive hosts",
	"netscan.alive.placeholder":      "CIDR / IP / IP range, e.g. 192.168.1.0/24, 10.0.0.1-10.0.0.50, 192.168.1.1-254",
	"netscan.alive.aria":             "Alive scan targets",
	"netscan.run":                    "Start scan",
	"netscan.running":                "Scanning… (%d of %d scanned)",
	"netscan.cancel":                 "Cancel scan",
	"netscan.alive.summary":          "%d alive · %d/%d scanned · took %s",
	"netscan.alive.done":             "Done: %d hosts alive, took %s.",
	"netscan.canceled":               "Scan canceled.",
	"netscan.alive.none":             "No live hosts found. Some devices block ping; try the port scan below directly.",
	"netscan.alive.empty_hint":       "Enter a subnet and click “Start scan”; live hosts appear below in real time.",
	"netscan.alive.scan_ports":       "Scan ports",
	"netscan.rows_more":              "Showing the first %d rows; use Copy for the rest.",
	"netscan.copy":                   "Copy results",
	"netscan.ports.title":            "Port scan",
	"netscan.ports.ip_placeholder":   "Target IP, e.g. 192.168.1.1",
	"netscan.ports.ip_aria":          "Port scan target IP",
	"netscan.ports.spec_placeholder": "Ports, e.g. 80,443 or 1-1024; empty for common ports",
	"netscan.ports.spec_aria":        "Ports to scan",
	"netscan.ports.fill_common":      "Common ports",
	"netscan.ports.summary":          "%d open · %d closed · %d filtered · %d/%d scanned · took %s",
	"netscan.ports.summary_live":     "%d open · %d/%d scanned · took %s",
	"netscan.ports.done":             "Done: %d ports open, took %s.",
	"netscan.ports.none":             "No open ports found.",
	"netscan.ports.empty_hint":       "Enter an IP and ports, then click “Start scan”; empty ports scan the common port list.",
	"netscan.ports.big":              "This scans %d ports and may take minutes; cancel anytime.",

	"err.netscan.targets_empty":    "Enter a subnet / IP / IP range to scan.",
	"err.netscan.bad_token":        "Unrecognized target: %s (examples: 192.168.1.0/24, 10.0.0.1-10.0.0.50, 192.168.1.1-254)",
	"err.netscan.range_order":      "Range endpoints are reversed: %s",
	"err.netscan.v6_prefix":        "Expanding IPv6 prefixes is not supported: %s (enter a single IPv6 address instead)",
	"err.netscan.too_many_hosts":   "More than %d targets; narrow the subnet or range.",
	"err.netscan.bad_ip":           "Invalid IP address: %s",
	"err.netscan.ports_empty":      "Enter ports to scan (1–65535, e.g. 80,443 or 1-1024).",
	"err.netscan.bad_port":         "Invalid port or port range: %s (1–65535, e.g. 80,443 or 1-1024)",
	"err.netscan.port_range_order": "Port range endpoints are reversed: %s",
	"err.netscan.too_many_ports":   "More than %d ports.",
	"err.netscan.run_failed":       "Scan failed: %v",
}

func init() {
	for k, v := range extraNetscanZh {
		zhHans[k] = v
	}
	for k, v := range extraNetscanEn {
		english[k] = v
	}
}
