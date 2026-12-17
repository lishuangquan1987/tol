# 03 技术选型与架构

## 3.1 结论

| 项 | 选择 |
| --- | --- |
| 语言 | **Go 1.27.3+**（版本下限由 MyGo v1.x 决定） |
| UI 框架 | **MyGo v1.x**：`github.com/egoist/mygo v1.0.0-beta.13`（保留模式 + 信号） |
| 控件库 | **mygo-antdesign v2**：`github.com/lishuangquan1987/mygo-antdesign/v2/ant`（当前 `v2.0.0-rc.1`） |
| 桌面形态 | 同一份代码交叉编译到 Windows / macOS / Linux（amd64、arm64） |
| Web 形态 | `mygo build -platform web` 产出 WebAssembly，部署到 GitHub Pages |
| 分发 | GitHub Releases（桌面安装包）+ GitHub Pages（Web 预览） |
| 包管理 | 后续接 Homebrew tap / Scoop bucket（与 mygo-antdesign 同套做法） |

### 与最初讨论的差异（重要）

第一轮讨论时按“Go 语言 + `syscall/js` 手写 wasm 桥 + Wails 桌面壳 + 前端框架”规划过。确认 MyGo 之后**该方案作废**，因为：

- MyGo 本身就是**纯 Go、无 cgo 的桌面 UI 框架**，UI 用 Go 写，不需要 Web 前端技术栈；
- 它同时提供 `-platform web` 的 WASM 目标，**一套源码直接出桌面三端 + 浏览器**，不需要 Wails 这层壳；
- mygo-antdesign v2 已经把 144 个 Ant Design 风格控件（Table / Tabs / Modal / Form / QRCode / Upload 等）、主题 Token、亮暗切换、双密度、中文 Locale 都做好了。

所以架构里**没有 JS 桥、没有前端工程、没有 cgo**。本文件与 [AGENTS.md](../AGENTS.md) 是技术结论的唯一真源。

### 版本线约束（不能混）

| 版本线 | import 路径 | MyGo 依赖 | 模型 |
| --- | --- | --- | --- |
| v1.x（legacy） | `.../mygo-antdesign/ant` | v0.11.1 | 立即模式，`func(c *ui.Context)`，指针绑定 |
| **v2.x（本项目）** | `.../mygo-antdesign/v2/ant` | v1.x | **保留模式 + 信号**，`func()`，`*ui.Signal[T]` |

两条线是独立 Go 模块，**不能混进同一个二进制**。本项目固定 v2，`go.mod` 里写：

```
require (
    github.com/egoist/mygo v1.0.0-beta.13
    github.com/lishuangquan1987/mygo-antdesign/v2 v2.0.0-rc.1
)
```

### v2 的心智模型（写代码前必须记住）

- 视图函数**只运行一次**；状态放 `ui.NewSignal(初值)` 创建，读 `Peek()`、写 `Set()`。
- 主题只设一次：`ant.Apply(ant.Light())`（或 `ant.Dark()`、`ant.WithDensity(ant.Compact)`）；运行时切换在事件回调里重新 `ant.Apply`。
- 事件是回调：`ant.OnClick(func() { ... })`、`ant.OnChange(...)`。
- 依赖信号的动态区域用 `ui.Show(func() bool, func() {...})`、`ui.For(...)`、`ui.Dynamic(func() {...})`。

```go
func view() {
    name := ui.NewSignal("")
    ant.Apply(ant.Light())
    ui.Column().Style(s.Padding(16), s.Gap(8)).Children(func() {
        ant.TextInput(name, ant.Placeholder("粘贴要处理的内容"))
        ant.Button("处理", ant.Primary(), ant.OnClick(func() {
            handle(name.Peek())
        }))
    })
}
```

## 3.2 分层架构

```
cmd/tol/main.go            入口：注册全部工具、开窗口
ui/                        视图层：侧栏、工具页、命令面板、主题切换
  ├─ 只依赖 ant（mygo-antdesign/v2）+ ui（mygo），不写业务解析
internal/registry/         工具元信息：ID / 名称 / 分类 / 参数 schema / 是否仅桌面
internal/tools/<id>/       纯函数工具实现：Run(input []byte, opts Opts) ([]byte, error)
internal/platform/         平台差异（web / desktop，build tag 隔离）
```

三条边界：

1. **`internal/tools` 零 UI 依赖**：不 import `ui` / `ant` / `mygo`，只吃 `[]byte` 吐 `[]byte`（或带结构的 Result），方便单测、CLI 复用、批量跑。
2. **`registry` 元信息驱动**：每个工具登记 ID、名称、分类、参数定义、是否桌面专属；UI 侧据此生成工具页与表单，**新建工具 = 写一个包 + 注册一行**。
3. **平台差异隔离**：`//go:build js && wasm` 与 `//go:build !js` 分文件（gallery 的 `webhash_wasm.go` / `webhash_other.go` 就是先例），web 端把不可用能力置灰并标注“需桌面端”。

## 3.3 平台能力差异（前端要提前处理的降级）

| 能力 | 桌面端 | Web 端 |
| --- | --- | --- |
| 格式化 / 编码 / 正则 / 时间 / 哈希 | ✅ | ✅ |
| 大文件（> 2MB 输入） | ✅ 流式 | ⚠ WASM 单线程，需分段 + 进度，或给出大小提示 |
| 读本地文件 / 拖拽 | ✅ 系统对话框 | ⚠ 只能用浏览器文件选择 |
| 系统剪贴板监听 | ✅ | ⚠ 需用户手势 / 权限 |
| 全局快捷键、托盘、系统通知 | ✅ | ✗ |
| 发起任意网络请求 | ✅ | ⚠ 受 CORS 限制 |
| 安装 / 启动速度 | 需下载安装包 | 零安装，首次加载 wasm 需数秒（gzip 分发） |

参考数据：mygo-antdesign Gallery 的 wasm 以 gzip 分发、浏览器端解压，首次下载约 5.3 MB。TOL 的工具页面比 Gallery 轻，**首包预算 gzip ≤ 6 MB**，超过就要查依赖。

## 3.4 构建、打包与发布

**本地开发**

```bash
go run ./cmd/tol                                             # 桌面窗口
mygo build -platform web -o dist ./cmd/tol                   # Web 静态站点，产物在 cmd/tol/dist/web
go test ./... && go vet ./... && mygo vet .                  # 自测
```

`mygo` CLI 安装（版本与 go.mod 一致）：`go install github.com/egoist/mygo/cmd/mygo@v1.0.0-beta.13`。

**桌面分发（Release 工作流）**

- 矩阵：`linux/darwin/windows × amd64/arm64`，`go build -trimpath -ldflags "-s -w -X main.version=<tag>"`，打包 `tar.gz` / `zip`。
- macOS 未签名会被 Gatekeeper 拦，README 里说明 `xattr -dr com.apple.quarantine` 或“隐私与安全性里允许”。
- 后续按 mygo-antdesign 的做法自动渲染 Homebrew / Scoop 清单。

**Web 分发（Pages 工作流）**

- 步骤：装 Go → 装 `mygo` CLI → `mygo build -platform web -o dist ./cmd/tol` → `go run ./tools/pages`（gzip 压缩 wasm、生成带下载进度的加载页、校验 6 MiB 预算）→ `actions/upload-pages-artifact` + `actions/deploy-pages`。
- 入口：`.github/workflows/release.yml`，与桌面安装包同一个工作流，保证每次 Release 在线 Web 与安装包来自同一 tag。
- 仓库设置：Pages 的 `github-pages` 环境需允许 `main` 分支与 `v*` tag 部署（默认只允许 `main`，会让 Release 事件里的部署被环境规则直接拒绝）。
- 触发：打 tag 发布时构建，或在 Actions 手动触发；`main` 合并只跑 CI 不发布。

**CI 门禁**

`gofmt -l`（必须为空）→ `go vet ./...` → `mygo vet .` → `go test ./...` → 构建 web（确保 wasm 编译通过）。

## 3.5 性能与体积预算

| 指标 | 预算 |
| --- | --- |
| 桌面窗口可见 | < 500 ms |
| 粘贴 → 识别结果 | < 80 ms（小输入） |
| 1 MB JSON 格式化 | < 300 ms |
| 10 MB 文本 diff | < 1.5 s（超时保护） |
| wasm 首包（gzip） | ≤ 6 MB |
| 桌面二进制 | ≤ 40 MB（含内嵌资源） |

超出预算的改动不进主分支，先查依赖体积或算法。

## 3.6 风险与对策

| 风险 | 对策 |
| --- | --- |
| MyGo v1.x 仍是 beta（`v1.0.0-beta.13`），API 可能变 | 锁定 `go.mod` 版本；升级单独提交并重跑视觉检查；不追最新 |
| wasm 单线程，大输入冻结页面 | 设输入大小阈值 + 分段处理 + 进度提示；重任务避开每次输入都实时算（防抖/手动触发） |
| 体积膨胀（时区表、编码表、第三方库） | 只嵌入常用时区；编码表按需引入；新增依赖必须评估 wasm 体积 |
| 浏览器沙箱限制（CORS、剪贴板） | 能力差异表（3.3）驱动 UI 降级，不做假装可用的按钮 |
| 功能贪多导致每个都浅 | 严格按 2.2 的取舍原则与 04 的验收标准；不达标的功能不上首屏 |
