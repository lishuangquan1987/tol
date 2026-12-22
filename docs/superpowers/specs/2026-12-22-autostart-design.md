# 开机启动（可配置）设计规格

日期：2026-12-22
状态：已确认方案 A，已实现并验证（2026-12-22）

## 目标

在桌面端 TOL 设置页提供「开机启动」开关，让用户无需管理员权限即可在登录系统后自动启动 TOL；按用户确认，启动后**正常显示主窗口**（进入托盘隐藏等其他启动模式不在本规格内）。默认关闭，桌面端可配置，Web 端不提供该能力。

## 方案取舍

- **方案 A（采用）**：直接使用各平台原生的用户级登录项，应用内开关即时写入 / 移除；启动时按已保存偏好做幂等同步，修复程序移动目录后的路径。
- **方案 B（不采用）**：统一写一个 shell / 批处理启动脚本。脚本路径引用、终端黑窗、执行权限与平台差异更脆弱，多一层宿主。
- **方案 C（不采用）**：只保存偏好、不写系统登录项。无法真正开机启动，不满足需求。

## 平台行为

仅在 `!js` 的桌面构建提供；不改 CLI、不改 Web 设置页（Web 继续只显示桌面专属提示）。全部写入当前用户范围，**不申请管理员权限 / UAC**。

| 平台 | 启用 | 禁用 | 说明 |
| --- | --- | --- | --- |
| Windows | 写 `HKCU\Software\Microsoft\Windows\CurrentVersion\Run` 的值 `TOL`，数据为带双引号的当前可执行文件绝对路径 | 删除该值（不存在视为成功） | 使用 `golang.org/x/sys/windows/registry`（已在 `go.mod`，纯 Go、无 cgo）；只动 `TOL` 值 |
| macOS | 写 `~/Library/LaunchAgents/com.tol.app.plist`，`Label` 固定、`ProgramArguments` 指向当前程序（若可执行文件位于 `.app/Contents/MacOS/` 内，用 `/usr/bin/open -a <bundle>` 以正常应用方式启动），`RunAtLoad=true` | 移除 plist，并尽力 `launchctl bootout gui/<uid> <plist>` | 只写当前用户 LaunchAgents；无需 sudo |
| Linux | 写 `$XDG_CONFIG_HOME/autostart/tol.desktop`（`os.UserConfigDir()` 返回的配置目录下 `autostart/tol.desktop`），`Type=Application`、`Name=TOL`、`Exec=<正确转义的当前可执行文件路径>`、`X-GNOME-Autostart-enabled=true`、`Terminal=false` | 删除该 `.desktop` 文件（不存在视为成功） | 遵循 XDG autostart；不依赖 systemd 用户单元或 root |

- 可执行文件路径由 `os.Executable()` 获得；测试允许注入假路径与假的用户主目录 / 配置目录 / 注册表根路径，绝不改真实用户登录项。
- 路径必须正确引用：Windows 双引号包裹；Linux `.desktop` `Exec` 按 Desktop Entry 规则转义空格、引号、反斜杠、`%` 等特殊字符；macOS plist XML 正确转义。
- 写入文件采用同目录临时文件 + 原子替换（保留用户私有权限）；失败返回错误，不留下半截文件。

## 偏好与状态

- 新增本地偏好键 `autostart.enabled`，值为 `"true"` / `"false"`，默认关闭（未保存即 false）。
- 启动时（桌面 `initDesktop`）读取偏好：
  - 为 true 时调用平台同步，重新写入当前可执行文件路径（幂等，修复路径失效）；失败时把实际开关重置为 false、写回偏好 `false` 并记录可重译错误，不假装已开启。
  - 为 false 时不创建登录项（不做全局清理，避免误删用户自行创建的其他启动项）。
- 用户切换开关：
  - 勾选：调用平台启用；成功后写偏好 `"true"`、清除错误；失败则恢复复选框为未勾选、保持偏好为 `"false"`、显示本地化错误。
  - 取消勾选：调用平台禁用；成功后写偏好 `"false"`、清除错误；失败则恢复复选框为已勾选、保持偏好为 `"true"`、显示本地化错误。
- 「一键恢复默认设置」应把开机启动恢复到默认关闭（并调用平台禁用）；只有禁用成功且原有快捷键 / 托盘 / 截图设置恢复成功时才提示完成，否则沿用现有错误展示，不报成功。已保存的 MD5 key、历史等数据不受影响。

## 设置页

桌面设置页新增独立「开机启动」卡片（放在托盘 / 截图行为卡片旁），包含：

- 一个复选框：`登录系统后自动启动 TOL`（英文 `Start TOL automatically after you sign in`）。
- 说明：默认关闭；启动后正常打开主窗口；不需要管理员权限。提示按平台可略有差异，但至少中英两份完整本地化。
- 写入失败时的 `ant.Alert` 错误区，随界面语言切换重译（保存原始错误 `autostartErrRaw`，在 `refreshDesktopUI` 中重译）。
- Web 端不渲染该卡片，仍沿用现有「仅桌面端」提示。

## 代码边界

- `internal/platform` 增加桌面专属开机启动实现：公共构建函数（转义、plist / desktop / Windows 命令字符串）+ `autostart_windows.go` / `autostart_darwin.go` / `autostart_linux.go`；`autostart_js.go` 提供 `ErrUnsupported` 占位（保持跨端编译）。
- 平台 API 建议为 `SetAutostart(enabled bool) error`，内部取 `os.Executable()`；纯函数与可注入的路径 / 目录 / 注册表根 / 运行命令便于测试，不在生产代码暴露调试接口。
- `ui/settings_desktop.go` 负责状态与交互（新增 `autostart` / `autostartErr` 信号及 `autostartErrRaw`，`applyAutostart`、启动同步、重置接入）；`ui/app.go` 初始化信号并读取偏好；`ui/settings_desktop.go` 的 `refreshDesktopUI` 刷新重译错误。
- `ui` 中提供包级可替换函数（如 `setAutostart = platform.SetAutostart`）供单测注入成功 / 失败，不在测试中操作真实系统登录项。
- 不新增第三方模块：复用 `golang.org/x/sys`（把现有间接依赖提升为直接依赖仅因为导入 `windows/registry`）。

## 测试与验收

1. 纯函数测试：Windows 命令引用、Linux `.desktop` 特殊字符转义、macOS plist 转义 / `.app` 检测与非 bundle 路径。
2. Windows 原生测试：在 `HKCU\Software\TOL\tests\...` 临时键上验证启用、读到正确带引号路径、重复启用幂等、禁用删除、禁用不存在值成功；结束后清理临时键，绝不触碰真实 `Run` 键。
3. 文件后端测试：使用临时 HOME / XDG 配置目录验证 write / disable / 缺文件幂等 / 权限失败；Linux 测试可在 WSL 实跑或由跨平台函数验证。
4. UI 测试：默认关闭；切换开启 / 关闭调用平台并持久化；平台失败时开关恢复原值并显示可重译错误；启动时偏好为 true 会同步；重置默认关闭开机启动并把失败纳入成功判定。
5. 文档：`docs/02` 功能地图、`docs/03` 平台能力、`docs/04` 新 §4.53 验收记录、`docs/05` 路线图、README、AGENTS 同步更新。
6. 完成门槛：`gofmt -l .` 为空、`git diff --check`、`go vet ./...`、`go test -count=1 ./...`、`mygo vet .` 全绿；六端交叉编译（linux/amd64、linux/arm64、windows/amd64、darwin/amd64、darwin/arm64、js/wasm）与 Web 构建通过；提交并推送。

## 非目标

- 不提供「静默进托盘 / 最小化启动」模式；本轮按用户选择正常显示主窗口。
- 不支持 Windows 计划任务、macOS Login Items 系统设置界面写入、Linux systemd 用户服务 / 系统服务。
- 不改 CLI、不新增命令行参数、不改安装器 / 发布流水线。
- 不在本规格中顺带修改其他设置或截图行为。
