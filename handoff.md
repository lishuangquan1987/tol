# handoff.md — TOL 任务进度与交接

> 本文件记录当前任务进度、已知问题、历史审查结论与下一步；行为约束、工作流程和命令只写在 [`AGENTS.md`](AGENTS.md)。最后更新：2026-12-25。

## 当前状态

- **Round 38 首批主任务优先简化（进行中）**：8 个只读代理分页组检查 37 页，主代理筛选后已落地 JSON / 二维码 / GitHub / 文本处理 / 时间戳五个最拥挤页面 + 共享「高级选项」与「更多只展开不执行」交互；完整结论、未采纳意见和后续批次见 [`docs/superpowers/specs/2026-12-25-primary-task-disclosure-design.md`](docs/superpowers/specs/2026-12-25-primary-task-disclosure-design.md) 与 `docs/04-feature-specs.md` §4.87。其余页仍按待办推进，不视为已完成。
- **Round 37 全站多智能体 UI/UX 审核与收尾已完成**：11 个只读审查代理按页组检查 37 页（首页 / 35 个工具 / 设置），覆盖 zh-Hans / English、亮 / 暗、常规 / compact、1440×900 / 390×844 / 1440×2000 等 8 变体无头渲染；逐条修复后由原代理多轮复审。规格与结论见 `docs/04-feature-specs.md` §4.86，回归测试见 `ui/ux_audit_fixes_test.go`。
- **最近已推送提交**：`09f1b12 feat(ui): Round 38 主任务优先分层简化（JSON/二维码/GitHub/时间/文本）`；`8917c62 fix(platform): 补齐非 Windows 的 ICMP 回退并记录 Docker 测试方式`。推送通道见「推送方式」。
- **最近验证（Round 37 之后）**：Round 37 当时的 `gofmt -l .` / `go vet ./...` / `mygo vet .` / `go test -count=1 ./...` 全绿与 Web 构建（wasm gzip 7.31 MB）见 `docs/04` §4.86；Round 38 的 Docker 验证见本节与 §4.87。新增平台回退后 Linux 编译恢复。
- **本地测试环境**：WSL 自带的 `go` 仍是 1.10.8，不能构建本仓库；Windows 侧 Go 1.27.5（`/mnt/d/Install/go1.27.3/bin/go.exe`）可跑测试，但 `./ui` 一轮约 8 分钟且有两个时序用例受环境影响。推荐用 Docker 的 Go 1.27.4 镜像跑无头 Tester，见下节。

## 活跃问题与上游依赖

### 推送方式（2026-12-25）

- WSL 的 `git push origin main` 在本机可能报 `could not read Username` / GnuTLS 连接中断；Windows 侧 Git（`/mnt/d/Install/Git/bin/git.exe -C 'E:/Project2026/tol' push origin main`）可用，已成功推送 `fdcc8e4..09f1b12`。后续优先用 Windows Git 推送，失败再排查凭据 / 网络；推送后以 `git log` 与 `git status` 复核。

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

- 仅跑部分用例时把 `./ui` 换成 `./ui -run 'TestName'`；全仓编译检查用 `go test ./... -run '^$'`。Linux Docker 的 `./ui` 全量已通过（约 69 秒）；Windows 侧 Go 1.27.5 的两个时序抖动（GitHub 下载取消、OCR 镜像竞速）在 Docker 中稳定通过。
- 原先 Linux 编译失败于 `internal/platform/netscan_ping.go` 引用只在 Windows 定义的 `icmpPing`；已新增 `internal/platform/netscan_icmp_other.go`（`!windows && !js`）提供同签名回退桩。Windows 原生 ICMP 行为不变。
- 固定版本 CLI 可用 `go run github.com/egoist/mygo/cmd/mygo@v1.0.0-beta.13 <命令>`；容器内需再加 `-e GOFLAGS=-buildvcs=false`，否则挂载目录属主不同会让 Go 报 `error obtaining VCS status: exit status 128`。`mygo build -platform web -o /tmp/tol-web ./cmd/tol` 的产物在 `/tmp/tol-web/web/`，`tools/pages -dir` 要指向这个子目录（本轮 wasm gzip 约 7.32 MB）。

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

## Round 38 首批摘要

- **共享**：`advancedSignal` / `advancedDisclosure` 单层折叠（会话内保持、换页复位）；JSON 单一 `jsonOp` 当前操作；文本 / 转义 / 转换的「更多」只展开，选中才执行；`Ctrl/Cmd+Enter` 与可见运行对齐；首页结果只保留首颗主按钮。
- **JSON**：默认只露格式化选择器、示例 / 清空 / 运行；其他操作收进下拉；格式选项收进高级并显示当前值；jq 条件显示；结果启用只读折叠。
- **二维码**：生成 / 模板 / 解码三模式；默认生成；保存 PNG / SVG 紧跟预览；Logo / 配色 / 纠错 / 批量收进高级；移除常驻 SVG 源码块。
- **GitHub**：桌面端链接转换 / 仓库下载 / 更多加速；默认链接；Web 只留链接 + 一句桌面说明。
- **文本 / 时间**：查找替换默认收起；时间戳逐格式复制前移，多时区折叠且只保留 `转换全部` 主按钮。
- **验证**：Docker Linux 中 `gofmt -l .` 无输出、`go vet ./...` 通过、`go test -count=1 ./...` 全绿（`ui` 约 69 秒）；固定版本 `mygo 1.0.0-beta.13` 的 `mygo vet .` 与 Web 构建通过，`tools/pages` 输出 wasm gzip 约 7.32 MB；新测试文件 `ui/simplify_round4_test.go`。平台/字体相关的测试条件化见 `docs/04` §4.87。

## 下一步 / 留给下一位

1. **Round 38 后续批次**：按设计文档待办表推进其余页（转义智能候选默认、正则替换模式、JWT 验签折叠、HMAC/AES 页级模式、网络扫描单主操作、图片结果前移、Docker 环境收拢、证书链折叠、Recipe 分享折叠、Mock 种子折叠、MD5 说明/枚举折叠、ID 条件字段、日期计算模式、设置/首页/截图/密码箱收拢等）。不要给本来简单的页面硬加折叠；完整任务不要塞进高级选项。
2. **安全跟进（独立任务）**：URL 解析页把含 `userinfo` 的原始 URL 写入本地历史，应脱敏或禁止写历史；本轮只记录未改。
3. 等待并跟进 mygo-antdesign issue #17；如上游提供修复版本，先确认其修复方式能覆盖默认 Light / Dark（不是只有 HighContrast），再升级依赖并复测 placeholder 对比度。
4. 清理 `docs/04` §4.86 中“已知依赖限制”与 `handoff.md` 此处状态后再关闭问题；不要再本地复制输入控件绕过。
5. 后续每批用 Windows Git 推送（WSL Git 在本机可能 TLS 失败）；成功后把最新提交状态同步回本文件；新发现的问题、进度、未完成事项写进本文件，不要写进 `AGENTS.md`。
