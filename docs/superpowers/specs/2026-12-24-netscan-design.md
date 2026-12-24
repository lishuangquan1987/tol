# 网络扫描（netscan）设计规格

日期：2026-12-24 · 状态：已确认（用户确认：存活探测用 ping；只做界面，不做 CLI）

## 1. 背景与目标

用户需求：在局域网内看有哪些 IP 存活；针对具体 IP 做端口扫描看哪些端口可用；**必须用并发加快扫描**。

新工具 `netscan`（第 35 个入口，「网络与开发」组，`DesktopOnly`）：网段存活扫描（ping sweep）→ 点存活主机一键带入端口扫描（TCP connect），全程并发、结果实时显示。

对标（AGENTS §2.7.1）：Angry IP Scanner、Advanced Port Scanner、`nmap -sn` + `-p`。结论：覆盖「选网段 → ping sweep → 点 IP 扫端口」主流工作流，并发模型（worker 池）与实时结果对齐标杆；故意不做 OS 指纹 / 服务版本识别 / UDP 扫描（保持轻量、无第三方依赖、默认离线，符合本项目边界）。

## 2. 非目标

- 不做 CLI 子命令（用户明确只要界面）。
- 不做首页粘贴即识别（目标串与 CIDR 工具歧义，入口走侧栏 / 命令面板）。
- 不做 ARP / UDP 探测、OS 指纹、主机名反查、保存历史（结果区一键复制已够用）。

## 3. 架构分层（AGENTS §2.4）

```
internal/tools/netscan   纯函数：目标解析、端口表解析、常用端口表、服务名、结果结构体、耗时格式化
internal/platform        桌面专属执行器（!js）：PingSweep（系统 ping + worker 池）、ScanPorts（并发 TCP dial）
ui/                      桌面专属页面（!js）+ Web 降级页（js）：状态 / 动作 / 视图 / web 四件套
```

- `internal/tools` 不 import ui / platform，不用 os/exec；TCP 拨号与 ping 子进程都放 platform（Web 无 socket 与进程能力，页面整体降级）。
- 测试注入：`ui` 里 `netscanSweepFn` / `netscanPortsFn` 变量指向 platform 函数，单测可替换。

## 4. internal/tools/netscan

- `MaxTargets = 65536`、`MaxPorts = 65535`。
- `PlanTargets(input string) ([]netip.Addr, error)`：按空白 / 逗号 / 分号拆分 token；`a.b.c.d/nn`（CIDR，展开全部地址含网络 / 广播地址；IPv6 前缀一律拒绝——/64 起就是天文数字）；`ip-ip`（完整 IP 范围）或 `a.b.c.x-n`（末段范围）；单个 IP（v4 / v6）。去重（`netip.Addr.Compare` 排序）、超上限报 `err.netscan.too_many_hosts`、非法 token 报 `err.netscan.bad_token`。
- `ParsePortSpec(spec string) ([]uint16, error)`：`80` / `80,443` / `1-1024` / 混合；1–65535 校验、去重排序；超上限报错。
- `CommonPorts []uint16`：内置常用约 100 端口（排序、去重、纯数据）。
- `ServiceName(port uint16) string`：常见端口服务名（未知返回空串）。
- 结果结构体：`Host{IP netip.Addr, RTT time.Duration}`、`Port{Port uint16, State PortState, RTT time.Duration}`、`PortState`（Open / Closed / Filtered）。
- `FormatMS(d time.Duration) string`：统一毫秒文案（语言无关数据输出）。

## 5. internal/platform：并发执行器

### 5.1 PingSweep

```go
PingSweepOptions{ Timeout time.Duration（默认 1s）, Workers int（默认 256，clamp 1..1024）, Probe func(...)（测试注入） }
PingSweep(ctx, targets []netip.Addr, opt, onHost func(Host), onProgress func(scanned, total int)) (SweepStats, error)
```

- 固定 worker 池消费目标队列；每个 ping 独立超时；结果与进度经单一 collector 串行回调（回调内部由 UI 用 postUI 回主线程）。
- **本机地址直接标记为存活**（RTT 0）：Windows 防火墙默认拦 ICMP，本机 ping 不通自己的局域网地址；对标 Angry IP Scanner 把自己显示为在线。本机地址来自 `netscan.LocalIPv4Addrs()`。
- 每 worker 串行执行探测：
  - **Windows：优先原生 ICMP**（`internal/platform/netscan_icmp_windows.go` 调 iphlpapi `IcmpCreateFile` / `IcmpSendEcho` / `IcmpCloseHandle`，无需管理员、不起子进程；企业安全软件下 256 个 ping.exe 会被拖到 5–10 秒，原生路径 /24 实测 1.05 秒）。DLL 不可用时回退系统 `ping -n 1 -w <ms>`；
  - **Linux：`ping -n -c 1 -W <sec> <ip>`**（-W 整秒，向上取整）；**macOS：`ping -n -c 1 -W <ms>`**（-W 毫秒）——正是需要平台隔离的原因之一。
- 成功判定不依赖退出码：Windows 看输出 `TTL=`（中文系统的「时间=」也能解析 RTT）；Linux / macOS 看 `time=`。RTT 解析不出时回退子进程实测墙钟耗时。原生路径看 `ICMP_ECHO_REPLY.Status == IP_SUCCESS` 并直接取 RTT 字段。
- 子进程超时 = Timeout + 500ms 缓冲（`exec.CommandContext`）。取消 ctx 立即终止未完成 ping（原生调用阻塞上限为单次超时）。
- 循环内每步检查 ctx；统计返回成功 / 失败数。

### 5.2 ScanPorts

```go
PortScanOptions{ Timeout time.Duration（默认 1.5s）, Workers int（默认 512，clamp 1..2048）, Dial func(...)（测试注入） }
ScanPorts(ctx, ip netip.Addr, ports []uint16, opt, onPort func(Port), onProgress func(scanned, total int)) (PortStats, error)
```

- worker 池并发 `net.Dialer.DialContext`（同时受 ctx 与单端口超时约束）；连接成功立即 `Close()`，记 RTT。
- 三态：成功 → Open；`errors.Is(err, syscall.ECONNREFUSED)` → Closed；超时 / 其余错误 → Filtered。只对 Open 实时回调；Closed / Filtered 计数进 `PortStats`。

## 6. UI（ui/netscan*.go）

- `netscanState`：信号 `rev` + 输入信号（目标、端口 IP、端口表）+ 作业状态（单飞：同一时刻只有一个存活或端口扫描作业；gen 丢弃过期回调；`context.CancelFunc` 取消）。
- 存活扫描卡：目标输入（示例 `192.168.1.0/24`）→「开始扫描」/「取消」；进度「已扫 x / 共 y · 耗时」；结果按 IP 排序逐条显示（IP · RTT），汇总「发现 n 台」+「复制」；每行「扫描端口」按钮把 IP 带入端口扫描卡。显示上限 1000 行（超出给汇总说明）。
- 端口扫描卡：IP 输入 + 端口输入（留空 = 常用端口；「填入常用端口」快捷按钮）→「开始扫描」/「取消」；进度同上；结果开放端口行（端口 · 服务名 · RTT）+ 汇总「开放 x · 关闭 y · 过滤 z」+「复制」。显示上限 1000 行。
- 主操作（Ctrl/Cmd+Enter）：执行存活扫描（`hasPrimaryAction` / `runPrimary` 接入）。
- 语言切换：错误原文存 raw，渲染时 `errText` 翻译；`refreshNetscanOutputs` touch rev 强制重译。
- Web 端：`netscanPageView`（js）只渲染标题 + 桌面专属 Alert；无任何可点按钮。
- 作业结束状态：成功 / 已取消 / 失败 Alert（复用 docker 页的三态文案模式）。

## 7. i18n 与入口

- `internal/i18n/catalog_netscan.go`：`tool.netscan.name/summary`、`netscan.*` 与 `err.netscan.*` 全量 zh-Hans + en；`catalog_test.go` 的前缀清单加 `netscan`。
- `registry`：`{ID: "netscan", Group: "group.dev", DesktopOnly: true}`（net、cidr 之后）。
- 命令面板关键词：`netscan 网络扫描 局域网 存活 主机 端口扫描 ping 扫描 在线设备 saomiao duankou wangluo scan port`。
- `ui/app.go`：App 字段 + 初始化、`page()` 分支、`toolKeywords`、`hasPrimaryAction` / `runPrimary`、`refreshOutputs`。

## 8. 并发与预算

| 项 | 默认 | 上限 |
|---|---|---|
| 存活扫描 worker | 256 | 1024 |
| ping 超时 | 1s | 5s |
| 端口扫描 worker | 512 | 2048 |
| 单端口超时 | 1.5s | 5s |
| 目标数 | — | 65536（/16） |
| 端口数 | 常用 100 | 65535 |

/24（254 主机）预期 1–3 秒；1-65535 全端口单 IP 约 2 分钟（页面提示耗时，可取消）。

## 9. 测试计划

- `internal/tools/netscan`：CIDR / 范围 / 单 IP / 混合 / 去重排序 / IPv6 单地址 / IPv6 前缀拒绝 / 非法 token / 超上限 / 空输入；端口表单值 / 列表 / 范围 / 越界 / 去重排序 / 超上限；常用端口表有序无重复；ServiceName。
- `internal/platform`：`pingArgs` 各 GOOS 参数快照；`parsePingOutput` 三平台样例（英文 / 中文 Windows / unreachable / 超时）；PingSweep 用注入 prober 验证并发上限、实时回调、取消、进度计数；ScanPorts 用本机 loopback `net.Listen` 验证 Open / Closed / Filtered、取消。
- `ui`：桩注入渲染（发现列表 / 端口结果 / 汇总 / 复制 / 行按钮带入 IP）、作业取消、gen 丢弃过期回调、错误分支、手机 390×844 视口无溢出、Web 降级页渲染。
- 真实环境（`TOL_NETSCAN_REAL_TEST=1` 门控）：ping 本机回环 / 网关、扫临时本地监听端口；另跑一次本机网段 sweep 人工核对（不进 CI）。

## 10. 验收标准

1. 输入 `192.168.1.0/24` 点开始，进度实时增长，结果实时逐条出现，/24 在数秒内完成。
2. 点存活行的「扫描端口」，IP 自动带入端口卡；扫 `80,443` 类列表立即出结果。
3. 运行中「取消」立即停止（无残留子进程 / 挂起 dial）。
4. 非法输入给出中文 / 英文本地化错误并停留卡片内；两语言 key 集合一致。
5. Web 端显示降级说明；手机 390×844 无横向溢出。
6. 全量 `gofmt` / `go vet` / `mygo vet` / `go test ./...` / 六端交叉编译通过。
