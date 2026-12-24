# handoff.md — TOL 任务进度与交接

> 本文件记录当前任务进度、已知问题、历史审查结论与下一步；行为约束、工作流程和命令只写在 [`AGENTS.md`](AGENTS.md)。最后更新：2026-12-25。

## 当前状态

- **Round 37 全站多智能体 UI/UX 审核与收尾已完成**：11 个只读审查代理按页组检查 37 页（首页 / 35 个工具 / 设置），覆盖 zh-Hans / English、亮 / 暗、常规 / compact、1440×900 / 390×844 / 1440×2000 等 8 变体无头渲染；逐条修复后由原代理多轮复审。规格与结论见 `docs/04-feature-specs.md` §4.86，回归测试见 `ui/ux_audit_fixes_test.go`。
- **最近已推送提交**：`25e6e9a fix(ui): 全站多智能体 UX 审核与收尾`；`cf4c0ec fix(ui): 回退 ant 占位符绕过并补充上游反馈规范`。之后仅做了 `AGENTS.md` / `handoff.md` 文档整理，最新提交以 `git log -1` 为准。
- **最近验证（回退 placeholder 样式绕过之后）**：`gofmt -l .` 为空、`go vet ./...` 通过、`mygo vet .` 通过、`go test -count=1 ./...` 全绿；Web 构建与 `go run ./tools/pages` 通过（当时 wasm gzip 7.31 MB）。
- **本地测试环境**：WSL 自带的 `go` 仍是 1.10.8，不能构建本仓库；Windows 侧 Go 1.27.5（`/mnt/d/Install/go1.27.3/bin/go.exe`）可跑测试，但 `./ui` 一轮约 8 分钟且有两个时序用例受环境影响。推荐用 Docker 的 Go 1.27.4 镜像跑无头 Tester，见下节。

## 活跃问题与上游依赖

### 本地测试环境（Docker 中的 Go 1.27.4 镜像）

- 镜像：`golang:1.27.4-bookworm`。注意仓库 `go.mod` 要求 `go >= 1.27.5`，而镜像内只有 1.27.4；容器里要显式 `-e GOTOOLCHAIN=go1.27.5 -e GOPROXY=https://goproxy.cn,direct`，让 Go 自动下载 1.27.5 工具链（不要用默认 `proxy.golang.org`，本机网络会超时）。
- 推荐命令（模块与 build cache 挂命名卷，避免每次重下）：

```bash
docker run --rm \
  -e GOTOOLCHAIN=go1.27.5 -e GOPROXY=https://goproxy.cn,direct \
  -v /mnt/e/Project2026/tol:/src -w /src \
  -v tol-go-mod:/go/pkg/mod -v tol-go-cache:/root/.cache/go-build \
  golang:1.27.4-bookworm \
  sh -c 'go test -count=1 ./ui'
```

- 仅跑部分用例时把 `./ui` 换成 `./ui -run 'TestName'`；全仓编译检查用 `go test ./... -run '^$'`。
- 原先 Linux 编译失败于 `internal/platform/netscan_ping.go` 引用只在 Windows 定义的 `icmpPing`；已新增 `internal/platform/netscan_icmp_other.go`（`!windows && !js`）提供同签名回退桩。Windows 原生 ICMP 行为不变。

### mygo-antdesign issue #17（open）

- 链接：https://github.com/lishuangquan1987/mygo-antdesign/issues/17
- 标题：`TextInput 等输入框默认 placeholder 对比度仅约 1.84:1（默认 Light/Dark 的 TextQuaternary = Ink 25%）`
- 影响版本：`github.com/lishuangquan1987/mygo-antdesign/v2@v2.0.0-rc.1.0.20261217120221-530d8e200fc1`（commit `530d8e200fc1`），`mygo v1.0.0-beta.13`，Go 1.27.3 / Windows amd64。
- 现象：`ant.Light()` 默认主题下 `ant.TextInput` 的 placeholder 为 `Ink.Alpha(0.25)`（白底像素 `#BFBFBF`，实测最深像素 `[191,191,191]`、对比度 **1.84:1**）；`PasswordInput`、`SearchInput`、`TextArea`、`NumberInput` 共用同一 token。`HighContrast` 预设已提高到 0.6，但默认主题仍是 0.25，且没有公开 ControlOption 可只改 placeholder 颜色。
- Issue 内含最小可运行 Mygo Tester 复现、对比度计算、版本 / commit、源码定位与期望。
- **TOL 当前处置**：为遵守“组件问题先提上游 issue，不自行改样式绕过”的新规则，提交 `cf4c0ec` 已撤回 `25e6e9a` 中的 `mutedTextInput` / `mutedPasswordInput` / `mutedSearchInput` 本地自绘替代（恢复 ant 原生输入，也删除专用 `common.search` key）。`docs/04-feature-specs.md` §4.86 将该 placeholder 对比度 P2 记为 **已知依赖限制**，不再是本地已修复项。
- **下一步**：跟进 issue #17；上游修复并升级依赖后，更新 `docs/04` 的已知限制、重新验证 placeholder 对比度，再考虑关闭。期间不要重新引入本地样式绕过；若用户明确同意临时兼容，必须关联 issue。

### 已接受的 P3 / 非阻断观察

- 英文桌面 SHA 指纹值偶尔在字节组内换行（标签列 144 DIP；完整值可复制）。
- 带 tab 的桌面工作台左标题与右栏 tab 首行同高，标题到编辑器之间留白略大；结果出现时输入框整体下移一行（左右标题已同顶且不再移动）。
- 本轮无障碍复核用可访问树 role/name 与像素实测，未用真实读屏器手听；未对回退后的页面做新全量截图验收。

## 最近完成的工作（Round 37 摘要）

- 共享布局：`fillToolbar` / `resultHeader` 手机与 960 DIP 窄桌面分组换行；工作台桌面栏头改顶部对齐；桌面侧栏固定宽度、移动导航缩进修复；`codeBlock` 单行超长折叠；`hintParagraph` / 自绘输入 placeholder 对比度提升。
- 异步状态与无障碍：`liveAlert` / `liveSpinner` / `liveHintParagraph` / `liveStatusParagraph` / `liveHintErrorParagraph` 的 RoleStatus / RoleAlert；GitHub Disclosure / 复制 AriaLabel、截图工具栏 / 极窄钉图 a11y。
- 语义与交互：JWT 验签状态前置与文案；cert 错误 / 暂停面板；text 查找替换模式同步；JSON jq 自动执行模式同步与手机无重复项；URL 参数手机整行；QR 原生 224 DIP 预览与 PNG/SVG 保存状态；单位英文标签；颜色 / MD5 操作分组；无密码箱时从 TOL 备份首屏恢复与表单互斥；录制态 signal 刷新；MD5 取消等待回调。
- Web：加载页按 `localStorage["mygo:locale"]` / 浏览器语言中英双语，进度 / 失败 / 桌面下载文案、`<html lang>`、title、meta / og 同步。
- 回归：`ui/ux_audit_fixes_test.go`、`json_ux_test.go`、`mobile_overflow_test.go`、`tools/pages/main_test.go` 等更新；本轮完整 `go test ./...` 已通过。
- 规则：`AGENTS.md` 现在只写约束；历史进度 / 问题移动到本文件。旧快照可用 `git show cf4c0ec:AGENTS.md` 查看（仍然包含整理前的 Round 6–37 日志；`docs/04` §4.51–§4.86 是更详细的规格归档）。

## 下一步 / 留给下一位

1. 等待并跟进 mygo-antdesign issue #17；如上游提供修复版本，先确认其修复方式能覆盖默认 Light / Dark（不是只有 HighContrast），再升级依赖并复测 placeholder 对比度。
2. 清理 `docs/04` §4.86 中“已知依赖限制”与 `handoff.md` 此处状态后再关闭问题；不要再本地复制输入控件绕过。
3. 新发现的问题、进度、未完成事项写进本文件；不要写进 `AGENTS.md`。
