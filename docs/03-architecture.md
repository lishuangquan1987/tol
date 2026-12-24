# 03 技术选型与架构

## 3.1 结论

| 项 | 选择 |
| --- | --- |
| 语言 | **Go 1.27.3+**（版本下限由 MyGo v1.x 决定） |
| UI 框架 | **MyGo v1.x**：`github.com/egoist/mygo v1.0.0-beta.13`（保留模式 + 信号） |
| 控件库 | **mygo-antdesign v2**：`github.com/lishuangquan1987/mygo-antdesign/v2/ant`（当前 `v2.0.0-rc.1`） |
| 桌面形态 | 同一份代码交叉编译到 Windows / macOS / Linux（amd64、arm64） |
| Web 形态 | `mygo build -platform web` 产出 WebAssembly，部署到 GitHub Pages；当前工具同步到地址栏 `?tool=<id>`（`platform.SetURLParam`，保留其它参数与 hash），`?recipe=` 分享串自动打开 Recipe |
| 分发 | GitHub Releases（桌面安装包）+ GitHub Pages（Web 预览） |
| 包管理 | Homebrew tap / Scoop bucket 清单由 `tools/packaging` 自动渲染（与 mygo-antdesign 同套做法） |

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

> Round 6 分层收口：`internal/tools/vaultx` 只保留条目校验 / 搜索 / 增删与 PBKDF2 + AES-256-GCM 信封纯函数（`Encode` / `Decode`），不再直接调用 `os` / `path/filepath`；密码箱文件路径、存在性、原子保存与旧格式迁移下沉到 `internal/platform`（`vault_other.go` 桌面实现、`vault_js.go` Web 降级），UI 只调用平台入口。`internal/tools/shotx` 字体加载同样保持在 `ui` 层，工具层可被 Web / 单测无文件系统复用。

> Round 7 平台边界补充（桌面截图窗口识别）：Windows 上 `WindowFromPoint` 在截图覆盖层打开时会命中本进程 `MyGoSurface` 子窗口，不能直接当目标应用；`windowUnderSkipping` 必须先 `GetAncestor(GA_ROOT)` 到覆盖层顶层根，再按顶层 z 序跳过 self / DWM cloaked / disabled / layered+transparent / `Progman` / `WorkerW`，与 `WindowFromPoint` 的可见性命中口径一致。`internal/platform` 的输出仍是屏幕物理像素 `Rect`，图像内坐标 ↔ 平台坐标统一走 `ProbeControlAtImagePoint` / `ProbeWindowAtImagePoint`；UIA 只负责控件筛选，不改变目标窗口归属。UI 侧 `detectWindowAt` 是异步单飞队列（只保留最新指针位置、结果回主线程提交），真实覆盖层的回归必须在原生测试夹具里模拟「本进程顶层子窗口覆盖外部进程窗口」，只调裸 `ControlRectAtPoint` 的旧 live 测试不足以覆盖此路径（见 `docs/04` §4.52）。

> Round 8 平台能力补充（可配置开机启动）：仅桌面 `!js` 构建提供，Web 不显示入口；`internal/platform/autostart*.go` 负责系统登录项，`ui` 只经 `platform.SetAutostart` 写入 / 删除并保存 `autostart.enabled` 偏好。Windows 使用当前用户 `HKCU\...\Run` 的 `TOL` 值（`golang.org/x/sys/windows/registry`，不申请管理员权限），macOS 写当前用户 `LaunchAgents/com.tol.app.plist`（`.app` bundle 用 `/usr/bin/open -a` 启动并保持正常窗口行为，启用时不 bootstrap 以免重复启动），Linux 写 `$XDG_CONFIG_HOME/autostart/tol.desktop`；文件用原子写入，失败返回错误由 UI 回滚开关并本地化显示。桌面启动 `initDesktop` 按偏好幂等同步当前可执行文件路径；平台路径 / 注册表根 / 可执行文件在测试中可替换，不触碰真实登录项（见 `docs/04` §4.53）。

> Round 9 平台边界补充（截图流畅度与工具栏）：`internal/platform/window_capture_windows.go` 提供 `SetWindowCloaked`（DWM `DWMWA_CLOAK`）与 `FlushWindowComposition`（`DwmFlush`）；`ui/startShot` 在 Windows 上先 cloak 再隐藏主窗口，覆盖层关闭或抓屏失败前用 `App.cloakedMain` 句柄 uncloak，其他桌面 / Web 保持原等待或空操作。`detect_fast_*.go` 的 `FastWindowProbe()` 仅 Windows 为 true：`shotEditor.move` 每次无选区移动同步 GDI `previewWindowAt`（实测 53–381µs），停顿 85ms 后才用原 UIA 异步调度细化控件；`detectGen` / `controlGen` 丢弃迟到结果，macOS / Linux 因探测走外部命令保持原异步路径。截图工具栏仍属 `ui` 视图层，仅用主题 token 与既有 `shot.*` i18n key，无新增依赖或 cgo（见 `docs/04` §4.54）。

## 3.3 平台能力差异（前端要提前处理的降级）

| 能力 | 桌面端 | Web 端 |
| --- | --- | --- |
| 格式化 / 编码 / 正则 / 时间 / 哈希 | ✅ | ✅ |
| 大文件（> 2MB 输入） | ✅ 流式 | ⚠ WASM 单线程，需分段 + 进度，或给出大小提示 |
| 读本地文件 / 拖拽 | ✅ 系统对话框 | ⚠ 只能用浏览器文件选择 |
| 系统剪贴板监听 | ✅ | ⚠ 需用户手势 / 权限 |
| 全局快捷键、托盘、系统通知 | ✅ 设置页可录制截图 / 唤醒快捷键；托盘左键恢复、右键菜单；关闭 / 最小化可隐藏到托盘 | ✗ |
| 桌面截图（微信式：热键 + 覆盖层 + 放大镜取色 + 标注 + 钉图浮窗；钉图选字 OCR 仅 Windows 可选） | ✅ 按平台适配，支持度 Windows 高 / macOS 中 / Linux X11 中 / Wayland 低（见 3.3.1） | ✗ 浏览器无全局热键与覆盖层，入口置灰标“需桌面端” |
| 发起任意网络请求 | ✅ | ⚠ 受 CORS 限制 |
| 安装 / 启动速度 | 需下载安装包 | 零安装，首次加载 wasm 需数秒（gzip 分发） |
| 手机 / 窄屏浏览 | 桌面窗口最小 960 DIP，保持双栏布局 | ✅ 响应式：宽度 < 900 DIP 时为单栏 + 顶部栏（菜单 / 语言 / 主题），导航整屏展开，页面内边距与间距收紧 |

参考数据：mygo-antdesign Gallery 的 wasm 以 gzip 分发、浏览器端解压，首次下载约 5.3 MB。TOL 的工具页面比 Gallery 轻；**已解除 6 MiB 硬性上限**，构建仍打印 wasm gzip 体积，新增重依赖时评估首屏下载与解压耗时（加载页提供下载进度）。

**Web 响应式（手机适配）**：断点 `ui/responsive.go` 的 `mobileBreakpoint = 900`（CSS 像素 / DIP）。`App.root()` 用 `mgo.DynamicOn` 监听 `Context.Size()` 宽度，跨过断点才重建外壳（拖动窗口不反复销毁页面）；首帧宽度未就绪时用 `internal/platform.ViewportWidth()`（Web 读 `window.innerWidth`，桌面返回 0）推算初始布局，避免闪一下桌面版。`shell()` 渲染桌面双栏（左侧固定侧栏 + 右侧顶栏与内容）或移动单栏（顶部栏 + 可滚动内容）；`sidebar()` / `topbar()` 同时服务两种形态：移动端侧栏即整屏菜单（头部关闭按钮 + 可折叠分组导航 + 命令面板按钮），选中工具后自动收起；桌面端侧栏导航区独立滚动，工具增多后底部条目不会被裁掉。顶栏只有四个控件（★ 收藏当前工具 / 命令面板 / 语言 / 主题），密度与版本号在设置页「外观」卡片（做减法第二轮，见 `docs/04` §4.56）。侧栏内容 = 首页 + 收藏置顶 + 按 `registry.Groups()` 顺序的可折叠分组（默认只展开当前工具所在分组，显式展开 / 折叠以 `nav_groups.v1` 持久化，`ui/favorites.go`），不显示「最近使用」（只进命令面板排序与首页快捷入口）；收藏入口是顶栏 ★ / ☆「收藏当前工具」与命令面板动作（Round 10 减法，见 `docs/04` §4.55）。`navigate()` 统一处理切页并重置内容滚动位置；`responsive.go` 的 `textArea(sig, rows, …)` 按行数给 `ant.TextArea` 设固定 `Height`（与 ant 自身的 `Space(2) + 1.7rem × 行数` MinHeight 公式一致，不会跳动），内容超出后在框内滚动而不是把页面越撑越长（ant 只给 MinHeight，内层 `ui.TextArea` 没有上界时会按段落数长高）；外层 `Align(Stretch)` 让内层文本域撑满容器高度，点击多行输入框下方空白处也能聚焦（Round 10 减法，见 `docs/04` §4.55）。各页面用 `pageColumn()` 收紧内边距，输入框 + 按钮行用 `inlineFieldRow()` 在窄屏上下堆叠，文本对比左右输入区在窄屏纵向排列，命名风格下拉在窄屏改用 Select。8 个「单输入 + 单结果」页（JSON / 转义 / 格式转换 / 文本处理 / 证书 / Compose / JWT / 正则）用 `toolPanes(t, left, right)` 分栏：≥1800 DIP 左输入右结果，低于它与手机回落上下堆叠（做减法第二轮见 `docs/04` §4.58，阈值调整见 §4.60）；工具页的一级小节用 `a.section(title, body)` 而不是 `ant.Card`，让标题 / 输入框 / 代码块共用同一条列网格线（§4.60）；工具页按一事一页拆分，侧栏 5 个可折叠分组共 34 个工具（`internal/registry`）。

### 3.3.1 桌面截图：跨平台可行性评估

> 对应功能规格见 `docs/04-feature-specs.md` §4.9。结论：**桌面端可以实现“够用的微信式截图”，但三个系统没有统一的纯 Go 截屏 API，必须按平台写薄适配层；Web 端不可行。**

**交互架构：先冻结、后覆盖**。热键触发瞬间先把目标屏幕整屏捕获成 `image.RGBA` 冻结图，再在每块屏幕上弹无边框透明置顶窗显示冻结图并叠加选区 / 标注。这样覆盖层不会被截进结果，拖动与标注都发生在静态图上，不需要实时抓屏，也避免了“覆盖层遮挡导致黑屏”的时序问题。标注编辑器直接用 MyGo 的 `ui.Image`（显示冻结图）+ `Element.Draw` / `ui.Painter`（画矩形、箭头、画笔、马赛克）实现。

**能力矩阵**（✅ 可行 / ⚠ 受限或需额外工作 / ✗ 不可行）：

| 能力 | Windows | macOS | Linux X11 | Linux Wayland | Web (WASM) |
| --- | --- | --- | --- | --- | --- |
| 整屏捕获 | ✅ GDI `BitBlt` + `CreateDIBSection`（纯 `syscall`/`unsafe`）；HDR / 独占全屏需再评估 Windows Graphics Capture | ⚠ 无 cgo 约束下调用系统 `/usr/sbin/screencapture -R`，先用 `CGPreflightScreenCaptureAccess` 预检“屏幕录制”权限（TCC） | ⚠ 调系统工具 `import` / `scrot` / `maim` / `gnome-screenshot` 抓取（纯 Go 无 X11 协议依赖） | ⚠ `grim` / `grim -g`；其余协议不支持静默抓屏 | ✗ 只有 `getDisplayMedia`（用户手势 + 浏览器共享选择器） |
| 全局热键 | ✅ MyGo `GlobalShortcut.RegisterWith` | ✅ 系统热键，无需辅助功能权限 | ✅ XGrabKey | ⚠ 仅 `xdg-desktop-portal` GlobalShortcuts（KDE Plasma 6 / GNOME 48+），需已安装桌面条目，用户确认且可改键 | ✗ |
| 覆盖层：置顶 / 透明 / 任意定位 | ✅ MyGo `WindowOptions{Frameless, Transparent, AlwaysOnTop}` | ✅ 每屏一个覆盖窗；全屏独立 Space 与 Dock 行为需实机调 | ✅ 依赖合成器（无合成器时透明失效） | ⚠ Wayland 不允许应用设置绝对坐标或跨输出摆放，MyGo 也没有 layer-shell，最多当前输出全屏 | ✗ |
| 图片剪贴板 | ✅ MyGo `Clipboard.Write`（PNG） | ✅ | ✅ | ⚠ 依赖合成器实现 | ⚠ 需用户手势 |
| 标注绘制 | ✅ MyGo `Element.Draw` + `ui.Painter` + `ui.Image` | ✅ | ✅ | ➖ 用不上 | ➖ |
| 整体可行性 | **高**（建议首发） | **中** | **中** | **低**（明确降级） | **不可行** |

**关键约束与对策**

- **不直接引入现成截屏库**：`kbinani/screenshot` 在 Windows / Linux（X11 与 portal）是纯 Go，但 `darwin.go` 使用 cgo（`#cgo ... -framework ScreenCaptureKit`），违反 2.2.3；因此自写 `internal/platform/capture_*.go`（build tag 隔离），只允许这一层用系统调用 / `purego` / `os/exec` 兜底，`internal/tools` 仍保持纯函数可单测（裁剪、缩放、马赛克、合成、PNG 编码）。
- **macOS 权限与分发**：截屏需“屏幕录制”权限（TCC），可用 MyGo 自带的 `plugins/permissionflow`（`ScreenRecording`）检测并引导到系统设置；未签名 / 临时签名包每次更新二进制都可能需重新授权，正式分发前要评估稳定签名。
- **多屏与 HiDPI**：要分清物理像素、逻辑像素与虚拟桌面坐标（Windows 允许负坐标、macOS Retina 2x）；MyGo `Screen.Displays()` 提供逻辑坐标与 `ScaleFactor`。**启动截图时**按光标选定目标显示器（`DisplayTarget`，含物理原点 / DIP / 缩放），抓取严格按该目标执行，不在 220 ms 隐藏等待后重读光标；覆盖层用无边框 `WindowOptions.Position`（非 `FullScreen`）。Windows 在 Per-Monitor DPI Aware 前提下用纯 Go GDI `BitBlt` + `CreateDIBSection` 抓目标显示器物理像素；macOS 先预检屏幕录制权限再 `screencapture -R`；Wayland 用 `grim -g`，X11 整屏后裁剪。**窗口探测坐标统一**：选区 / 标注 / 返回矩形都以“图像局部物理像素”为准；`internal/platform/coords.go` 负责与平台探测坐标互转（Windows 虚拟桌面全局物理像素含负原点与混合 DPI；macOS 全局 DIP 按显示器原点 + 2x 换算；X11 root 物理像素按显示器 origin + scale），返回后夹取到图像范围，空选区 / 过小选区回退整屏选区而不是伪造 0px 已选区域。纯函数测试覆盖负原点副屏 @150%、Retina 2x、X11 150%；真实混合 DPI 多屏硬件仍需实机复验。
- **Wayland 的现实边界**：全局坐标、任意定位、静默抓屏都被协议禁止。当前实现优先用 `grim -g` / `grim` 抓取，不可用时提示安装 grim 并说明限制；不承诺与 Windows / macOS 同等体验。全局快捷键经 `GlobalShortcut.RegisterWith` 走门户注册。
- **性能与内存**：4K 屏单帧 RGBA 约 33 MB；冻结原图只保留一份（标注画在显示层，确认时一次合成并同步编码 PNG；当前未放后台协程，大图确认时会有短暂 UI 停顿）。

**建议节奏**：Windows MVP（热键 → 冻结 → 框选 → 矩形/椭圆/箭头/画笔/马赛克/序号/文字 → 复制/保存）→ macOS → Linux X11 → 放大镜取色 / 工具栏跟随选区 / 钉图浮窗（独立置顶无边框小窗，`ui/shot_pin.go`，可拖动并通过覆盖层快捷键复制 / 保存 / 关闭）已完成；**吸图（窗口自动识别吸附）与就地文字输入 / 标注拖动已完成**：Windows 用纯 Go COM 调 UI Automation（`uiautomationcore.dll` vtable 直调，无 cgo；IID `30cbe57d-d9d0-452a-ab13-7ac5ac4825ee` 与槽位按系统类型库核对，实测可从窗口下钻到控件级，深度上限 32、最小控件 12px，返回 `RECT` 而非 `UiaRect`）实现控件级吸附，回退用 `ChildWindowFromPoint`（先 `ScreenToClient`）+ `DWM` 可见边框矩形 + `WindowFromPoint` 自进程排除 + Win32 `SetCursor` 光标随悬停变缩放 / 移动形状；macOS 经 `osascript` / System Events 探测窗口，Linux X11 经 `xdotool search --onlyvisible --maxdepth 1 --name/class ".*"` 只枚举 root 直接子窗口（顶层 client），另用 `search --maxdepth 0 --name ".*"` 识别并排除 X11 root（空桌面/仅自身覆盖层返回 false，不会把整屏 root 当窗口），按其 bottom→top stacking 反向取第一个包含探测点的非自身顶层窗口（`detect_desktop.go`；**不能用无 `--maxdepth` 的 BFS search 输出**推导全局 stacking，否则会误选下层应用子窗口；整次探测共享 900ms 总预算；需要 X11 `DISPLAY` 且安装 xdotool；自身覆盖层优先按 PID / 自身窗口 ID 集排除，标题兜底仅在 PID 未知时启用——覆盖层 `TOL Screenshot` / `TOL Pin` 精确匹配，主窗口需完整标题前缀+单版本 token，已知非自身的浏览器标题即使含 `TOL · ` 也不会被排除；缺 `_NET_WM_PID` 的合法顶层窗口保留候选；`WAYLAND_DISPLAY` 或 `XDG_SESSION_TYPE=wayland` 即使有 XWayland `DISPLAY` 也整体禁用、回退整窗），Wayland 无全局坐标不可行；Windows GDI 回退会命中叶子子窗口（按钮 / 面板）而不再退回整窗；跨屏框选后续再做；Wayland 仅做门户降级，长截图仍单独立项（钉图选字 OCR 见下）。COM 生命周期、UIA 控制器与空选区回退均有单测 / 独立子进程原生测试覆盖；macOS / Linux 真机窗口探测与 Retina / 多屏硬件仍未在本机实机复验。

**钉图选字（OCR，2026-12；首期仅 Windows 桌面）**：TOL 不捆绑 Tesseract 或语言模型。`ui/ocr.go` 的 App 级单飞准备任务通过 `ui/ocr_download.go` 的校验竞速下载器获取文件：候选为 `ghx.Mirrors()` 内置前缀镜像（2026-12-24 复测可用的 16 个前缀，如 `gh-proxy.com` / `github.chenc.dev` / `rapidgit.jjda.de5.net`，与 GitHub 加速页同源）包装后的 URL + 官方直连，按现有 GitHub 下载同口径的实际吞吐采样（≤512 KiB / ≤1.5 s，小文件先完成者胜）选最快；下载写入目标目录的临时文件，只有字节数与 SHA-256 都匹配（`platform.VerifyOCRDownload`）才原子改名；某个候选文件损坏 / 校验失败则删除并排除该候选，在其余候选内重试。安装包固定为官方 5.5.6 `tesseract-ocr-w64-setup-5.5.6.20261219.exe`（20,531,742 B，SHA-256 内置在 `internal/platform/ocr_manifest.go`），校验通过后由 `platform.RunTesseractInstaller` 用 `/S /CurrentUser` 静默安装（不传 `/D` / `/LANGUAGES`；不自动提权，不杀运行中的安装器；超时只停止等待）；退出后重新 `ProbeTesseract` 检测到 5.x 才算成功。模型固定为 `tessdata_fast` commit `87416418657359cb625c412a48b6e1d6d41c29bd` 的 `chi_sim.traineddata`（2,469,156 B）与 `eng.traineddata`（4,113,088 B），合计约 6.6 MB，SHA-256 固化在清单；落盘到 `os.UserConfigDir()/tol/ocr/tessdata/`（可用 `TOL_OCR_MODEL_DIR` 覆盖，供测试 / 离线部署），两件都校验通过才替换正式文件，就绪检查每次都复验大小与哈希。官方 5.5.6 NSIS 脚本自身还会在安装时从 `raw.githubusercontent.com` 下载它自带的 `eng` / `osd`（静默模式无法由 TOL 改写到镜像，且失败不阻断引擎安装）；识别始终传 `--tessdata-dir <托管目录>`，不依赖这两件系统数据。自动化测试用可控桩覆盖下载 / 安装 / 识别流程；**真实 Tesseract 5.5.6、官方安装器静默安装、镜像下载与准确率 / 耗时基准仍待 Windows 实机验收**。

识别由 `platform.RunTesseract` 启动本机 `tesseract` 子进程：`tesseract stdin stdout --tessdata-dir <dir> -l chi_sim+eng --oem 1 --psm 11 --dpi 96 tsv`，`OMP_THREAD_LIMIT=2`，无 shell，stdin 传 PNG、stdout 收 TSV（≤4 MiB），15 s 超时，取消即杀进程；Windows 上 stdin 失败且上下文仍有效时退回私有临时 PNG（0600，结束即删）。图片先由 `tessx.PreprocessPNG` 转灰度、深底反色、小图等比放大（长边 ≤4096，归一化坐标不受影响），再由 `tessx.ParseTSV` 按表头列名解析 level 5 词行并按 block/par/line 聚合成行、以 level 1 页面宽高归一化；`ocrx` 提供引擎无关的行 / 词框、字符边界、跨行选区、高亮矩形与文本拼接（CJK 邻接不插空格，英文按几何间隙补空格）。识别工作不改 `internal/tools` 的纯函数 / 无 UI 依赖边界：TSV 解析与选区在 `internal/tools/{tessx,ocrx}`，进程 / 文件 / 下载校验在 `internal/platform`，视图与任务调度在 `ui`。Web 无入口（相关文件均 `!js`）；macOS / Linux 代码可编译但入口未开放，须真实机器验证后再开。真实镜像下载已实测（安装包与两个模型的大小 / SHA-256 全部与清单一致）；真实 Tesseract 5.5.6、官方安装器静默安装与准确率基准仍待实机验收。

**Docker 镜像（2026-12-24，工具 ID `docker`，仅桌面）**：与 GitHub 下载附件同型的使用路径——搜索 Docker Hub 镜像 → 点结果展开标签 → 对选中的 `<repository>:<tag>` 执行「拉取镜像 / TOL 加速拉取 / 重命名镜像」，并在操作附近显示实际执行的完整命令（含 Windows 的 `wsl.exe -d <distro> -u root -e docker …` 前缀）与 stdout + stderr 流式输出。搜索与标签是纯网络（`ui/docker_net.go`）：优先 1ms.run 的公开镜像搜索 / 标签 API（JSON），失败或空结果时回退 Docker Hub 官方 v2 API；本地实测 Docker Hub API 超时、1ms.run 可用（nginx 搜索 4521 条、标签 1466 个）。镜像站清单 `dockerx.Mirrors()` 为 2026-12-24 在本机 WSL Docker 中逐个 `docker pull library/hello-world:latest` 成功（随后删除测试镜像）的 5 个：`docker.1ms.run` / `docker.m.daocloud.io` / `docker.1panel.live` / `hub.rat.dev` / `proxy.vvvv.ee`；TOL 加速拉取先并发测速这些镜像站（`ui/docker_mirror_speed.go`）：走 Registry v2 Bearer 换票 → index 选本机架构子 manifest → 最大层的 `Range` 256 KiB 样本，按实测字节 / 秒从快到慢排序（单站探测上限 10 秒；首个有效结果后最多再等 2 秒开始拉取，未完成 / 失败站按原顺序排末尾兜底），并在命令日志显示各站速度或「未测出速度」；然后按排序逐个尝试 `docker pull <mirror>/<namespace>/<name>:<tag>`（官方镜像保留 `library/`），首个成功后 `docker tag` 回规范名，全部失败再回退官方直连。Registry 挑战 / token / manifest 解析在 `internal/tools/dockerx/registry.go`。重命名 = `docker tag <old> <new>` + `docker rmi <old>`（旧标签被容器占用时保留旧标签并明确提示）；目标经 `dockerx.NormalizeRef` 校验（省略标签补 `:latest`，禁止空白 / 注入字符 / digest）。Windows 在 `internal/platform/docker_exec.go` 中经 WSL 以 root 运行 docker：探测 `wsl.exe -l -q`（UTF-16LE 解码）、发行版内 `docker --version` / `docker info`；缺 WSL 时「安装 WSL」经 PowerShell `Start-Process -Verb RunAs` 运行 `wsl --install -d Ubuntu-24.04 --no-launch`（UAC，提权）；缺 Docker 时「一键安装 Docker」在 WSL 内以 root 运行 `get.docker.com` 脚本，失败回退 `apt-get install -y docker.io` 并尝试 `systemctl` / `service` 启动；守护进程未运行时可点「启动 Docker 服务」。Linux / macOS 仅用 `exec.LookPath("docker")` + `docker --version` / `docker info` 检测，不涉及 WSL，缺 Docker 时只给安装提示不自动装。Web 无入口（只渲染桌面专属说明）。单飞作业状态 + 命令日志（上限 192 KiB，保留最新并标「已截断」）、generation 丢弃过期搜索 / 标签响应、异步探测 generation、取消作业等都在 `ui/docker_state.go` / `ui/docker_actions.go` / `ui/docker.go`；纯函数解析 / 镜像引用 / 校验在 `internal/tools/dockerx`。**验证边界**：WSL + Docker 环境检测、真实 `docker search / tags`、真实 TOL 加速拉取 + 重命名 + 清理（`TOL_DOCKER_REAL_TEST=1`）已在本机通过；WSL / Docker 一键安装的提权 / 下载路径只用可注入桩单测覆盖，未在实机真正重装用户环境，需在缺少 WSL / Docker 的 Windows 上做最终验收。

## 3.4 构建、打包与发布

**本地开发**

```bash
go run ./cmd/tol                                             # 桌面窗口
mygo build -platform linux/amd64 -version 0.2.1 -o dist/desktop   # 构建本平台安装包（配置见 mygo.json）
mygo build -platform web -o dist ./cmd/tol                   # Web 静态站点，产物在 cmd/tol/dist/web
go test ./... && go vet ./... && mygo vet .                  # 自测
```

`mygo` CLI 安装（版本与 go.mod 一致）：`go install github.com/egoist/mygo/cmd/mygo@v1.0.0-beta.13`。

**桌面分发（Release 工作流）**

- 应用配置在仓库根 `mygo.json`（`name` / `slug` / `identifier` / 版本 / 图标 `assets/icon.png` / `main: ./cmd/tol` / Linux 桌面条目与包元数据 `linux.maintainer` / `comment` / `webview:false` / `command:tol` / `macos.formats: [dmg, pkg]`），版本通过 `-version <tag>` 与 `MYGO_LDFLAGS="-X main.version=<tag>"` 注入。
- 三个安装包作业（均在 `release.yml`，只在有 Release tag 时运行）：
  - `desktop-linux`（ubuntu）：`mygo build -platform linux/amd64,linux/arm64` → `tol-<ver>-linux-<arch>.tar.gz`（含 install.sh 的安装归档）、`tol_<ver>_<arch>.deb`、`tol-<ver>-1.<rpm 架构>.rpm`；Debian / RPM 包注册桌面条目、图标与 `/usr/bin/tol` 命令链接（`webview:false`，只依赖 GTK，不依赖 WebKitGTK）。
  - `desktop-windows`（ubuntu + `nsis`）：`mygo build -platform windows/amd64,windows/arm64` → `tol-setup-<ver>-<arch>.exe` 安装程序（NSIS 生成，按用户安装到 `%LOCALAPPDATA%\Programs`，带开始菜单 / 桌面快捷方式与卸载项）；另把 `TOL.exe` 重命名为 `tol.exe` 打根目录 `zip` 便携版（保持 Scoop 清单约定）。
  - `desktop-macos`（macos-latest）：`mygo build -platform darwin/universal` → 通用应用 `TOL.app`、`tol-<ver>.dmg` 磁盘映像与 `tol-<ver>.pkg` 安装包（ad hoc 签名，未做 Developer ID 签名与公证）；另用 `go build` 生成 `tol-<ver>-darwin-<arch>.tar.gz` 命令行归档供 Homebrew Formula 使用。
- 兼容命名：`tol-<ver>-linux-<arch>.tar.gz`、`tol-<ver>-windows-<arch>.zip`、`tol-<ver>-darwin-<arch>.tar.gz` 与旧版附件名一致，`tools/packaging` 的 Homebrew Formula / Scoop Manifest 生成逻辑无需变更；`checksums` 作业用 `tol*` 模式下载全部附件并生成 `SHA256SUMS`。
- macOS 未签名会被 Gatekeeper 拦，README 里说明右键打开或 `xattr -dr com.apple.quarantine /Applications/TOL.app`。
- GBK 转换使用 `internal/gbk` 自包含映射表，避免 `golang.org/x/text` 带来的 wasm 体积增长。
- **OCR 引擎与模型不分发**：TOL 安装包不含 Tesseract 与 `traineddata`；仅在用户点设置页（或钉图准备卡）的「安装 Tesseract」「下载模型」按钮后，运行时经镜像竞速下载、SHA-256 校验后安装 / 落盘。因此 `mygo.json` / 安装包内容 / 发布工作流无需变更，Web wasm 不包含 OCR 下载或执行代码。

**自动更新（MyGo updater，详见 `docs/update.md`）**

- `mygo.json` 的 `updates.publicKey`（Ed25519 公钥）与 `updates.github: lishuangquan1987/tol` 启用 `mygo.Updater`；`mygo build` 为每个目标生成 `update-<target>.json`、带签名更新归档 `tol-<ver>-<target>.tar.gz` 与增量更新，CI 各作业用 `gh release upload` 把它们与安装程序上传到对应 tag 的 Release（不传各作业自己的 `SHA256SUMS`，最终校验和由 `checksums` 作业统一生成）。
- 桌面入口 `cmd/tol/updater_desktop.go` 注册 `plugins/updater` 更新窗口与自定义 `internal/updates.Source`（Web 入口 `updater_web.go` 为空实现）：启动 10 秒后后台检查、之后每天一次；设置页「应用更新」卡片提供手动「检查更新」。开发 / 包管理器安装的版本由 MyGo 判定为不可自我更新。
- `internal/updates` 是 `mygo.UpdateSource` 实现，不依赖 UI：清单 URL 为 `https://github.com/lishuangquan1987/tol/releases/latest/download/update-<target>.json`，macOS 目标固定 `darwin-universal`，其余为 `GOOS-GOARCH`。候选地址为 `ghx.Mirrors()`（与 GitHub 加速共用同一清单，不另维护副本）逐个加前缀；清单取首个合法 JSON（≤1 MiB、`version`/`url` 非空），归档 / 增量更新对每个镜像以 Range 样本（≤256 KiB、单镜像 8 秒）测吞吐，首个成功后最多再等 2 秒，按吞吐从高到低依次打开（响应头 20 秒上限，响应体不限时）；样本 / 打开时校验 gzip / delta 魔数与清单 `size`，读取中途断流或提前 EOF 由 `mirrorReader` 从已交付偏移向下一个镜像 Range 续传（对方忽略 Range 返回 200 时跳过前缀），响应体空闲读超时默认 30 秒（持续低速下载不受总时长限制），停住的镜像会被取消并换镜像；全部失败才报本地化错误。只接受无用户名、`.tar.gz` / `.delta` 后缀的 `https://github.com/...` 下载地址；内容真实性由 MyGo 用编译进应用的公钥验签保证。
- 发布工作流 `.github/workflows/release.yml` 在 Release `published` 时：`meta` 取 `tag#v` 作为版本号（`-version`），各平台作业以仓库 Secret `MYGO_UPDATER_PRIVATE_KEY` 运行 `mygo build` 并 `gh release upload` 安装包 / 更新文件（含便携 zip、pkg 与 Homebrew 归档，不含各作业的 `SHA256SUMS`）；随后 `checksums` 重新生成唯一校验和（平台失败时也运行），`packaging` 需三个平台与校验和全部成功，Pages 作业照旧。私钥丢失会使已安装版本无法再更新，绝不能入库。

**Web 分发（Pages 工作流）**

- 步骤：装 Go → 装 `mygo` CLI → `mygo build -platform web -o dist ./cmd/tol` → `go run ./tools/pages`（用纯 Go Zopfli 压缩 wasm 为 gzip、生成带下载进度的加载页并输出体积；不再强制 6 MiB 预算，可选 `-max-bytes`）→ `actions/upload-pages-artifact` + `actions/deploy-pages`。
- 压缩：`tools/pages` 用 `github.com/ralscha/zopfli-go`（纯 Go、仅构建期工具依赖，不进 wasm；`FastOptions` + 4 并发，确定性可复现）代替标准库 `compress/gzip`——同一份 wasm 体积约再小 5%（较标准库 gzip 少约 320 KB；包含 PCRE 兼容模式 `dlclark/regexp2`、内嵌时区文件与 MyGo 中文语言包；加载页与浏览器 `DecompressionStream("gzip")` 无需改动）。
- 加载：模板内联脚本在 `<head>` 里立刻发起 wasm.gz 请求（不等 `wasm_exec.js` 下载，省一个 RTT），同时并行查 Cache Storage（按 hash 文件名缓存当前版本、清理旧版本）；首次访问用 `DecompressionStream("gzip")` + `WebAssembly.instantiateStreaming` 让下载 / 解压 / 编译重叠进行，缓存命中后不再走网络（模拟 4G + 4x CPU 节流：首次约 5.6 s，重复访问约 1.2 s）。流式编译失败时自动退回缓冲后 `instantiate`。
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
| wasm 首包（gzip，Zopfli 压缩后） | 不设硬性上限（构建打印体积；加载页展示下载进度） |
| 桌面二进制 | ≤ 40 MB（含内嵌资源） |

超出预算的改动不进主分支，先查依赖体积或算法。

## 3.6 风险与对策

| 风险 | 对策 |
| --- | --- |
| MyGo v1.x 仍是 beta（`v1.0.0-beta.13`），API 可能变 | 锁定 `go.mod` 版本；升级单独提交并重跑视觉检查；不追最新 |
| wasm 单线程，大输入冻结页面 | 设输入大小阈值 + 分段处理 + 进度提示；重任务避开每次输入都实时算（防抖/手动触发）。正则工作台 160 ms 防抖自动重算，但高亮 / 逐条浏览只渲染前 500 条且输入 > 16 KiB 时省略整段高亮，完整匹配（上限 10,000）仍可复制；PCRE 最坏回溯仍受工具层 2 秒超时约束（见 `docs/04` §4.16，未把 regexp2 移出主线程）。JSON 工作台 220 ms 防抖自动执行当前操作，参与当前操作的输入合计 > 256 KiB 时清除过期结果、暂停自动执行并明确提示（结构对比 / Schema 计入 B 面板），显式按钮仍可运行流式处理（见 `docs/04` §4.17）。时间工作台 200 ms 防抖自动刷新主时间 / 多时区 / 雪花 / cron / 日期，主输入 > 256 KiB 时清空过期结果并暂停自动换算，显式按钮仍可运行（见 `docs/04` §4.18）。文本对比 220 ms 防抖自动比较两侧，合计 > 256 KiB 清空过期结果并暂停自动比较；着色逐行预览仅在受保护的 diff 结果不超过 500 行且两侧合计 ≤ 200 KiB 时构建，超限改为可复制的文本兜底（见 `docs/04` §4.19）。转义与编解码 180 ms 防抖自动重跑上次操作并刷新智能识别；智能候选最多尝试 6 种解码、输入上限 256 KiB、只接受解码成功且可打印的 UTF-8（避免把二进制/普通词误报），候选预览最多 3 条 / 240 runes；主输入 > 256 KiB 时清空结果并暂停自动重算（见 `docs/04` §4.20）。哈希与密码 220 ms 自动计算五种摘要，主输入 > 256 KiB 暂停自动哈希；密码选项 180 ms 防抖自动重生成（很小计算量，无额外阈值），切换语言会取消待执行定时且绝不重生成密码（见 `docs/04` §4.21）。URL / CIDR 输入 180 ms 防抖自动解析，各自 > 256 KiB 清空对应结构化结果并暂停；字段行仅渲染已解析结果，完整文本仍保留用于复制全部（见 `docs/04` §4.22）。格式转换 220 ms 按上次方向自动重算（合法 JSON 默认 JSON→YAML），>256 KiB 清空结果并暂停；结果卡仅在输出非空时构建，14 个方向按钮动态区只读当前 op 信号（见 `docs/04` §4.23）。文本处理 180 ms 自动按上次行操作或查找替换重算，主文本 > 256 KiB 清空结果并暂停；自动重算不写历史；8 个统计小卡由 `ant.Statistic` 在桌面 4 列 / 手机 2 列布局，输入为空不构建（见 `docs/04` §4.24）。JWT 令牌 / 密钥 / 期望算法变化 180 ms 自动解码或（上次验签且密钥非空）自动验签；令牌 > 256 KiB 清空结果并暂停，自动不写历史；自动验签保留已解码令牌供结构卡展示（见 `docs/04` §4.25）。加密工具：HMAC 160 ms 防抖自动重算、AES 200 ms 按上次方向自动重算，消息 / AES 输入 > 256 KiB 清结果并暂停；AES 每次加密使用随机 nonce，自动重新加密会得到不同密文；自动运行不写历史（见 `docs/04` §4.26）。证书解析 PEM 输入 200 ms 自动解析，> 256 KiB 清空结构化结果并暂停；自动不写历史，结构化结果每张证书一个分区，仅渲染已解析证书（见 `docs/04` §4.27）。命名风格输入 160 ms 防抖一次生成六种结果，输入 > 256 KiB 清空并暂停；六行结果仅在结构化结果非空时构建，自动不写历史（见 `docs/04` §4.28）。单位换算数值 / 类别 / 输入单位变化 160 ms 自动换算，首次打开默认 100 米自动出结果；> 256 KiB 清空并暂停；结果顶部原值表达式 + 每目标单位一行（见 `docs/04` §4.29）。进制转换输入 / 输入进制变化 140 ms 自动换算，五种结果改结构化行；输入 > 256 KiB 清空并暂停；2–36 任一输入进制可选（见 `docs/04` §4.30）。颜色转换输入 140 ms 自动换算，首次打开默认 #2563eb 自动出结果；新增 CMYK 输出、HSV / CMYK 回读与 WCAG 对比度卡；自动计时改用 MyGo 引擎计时器 `Context.After`（在窗口上下文内重建动态卡），仅无窗口上下文的单元测试回退定时器（见 `docs/04` §4.31）。ID 生成结果改为结构化 `idRows` 逐行渲染并保留 `idOut` 多行报告；ULID 小写由 `idgen.Options.Lowercase` 纯函数处理，界面仅传选项（见 `docs/04` §4.32）。Compose ↔ docker run 输入 220 ms 自动识别方向（`composex.DetectDirection` 纯函数）并转换；结果标题标明形态并上移，支持用作输入回填复位方向；使用 MyGo 引擎计时器 `Context.After`（无窗口单元测试回退），见 `docs/04` §4.33。Mock 假数据首次打开与参数变化 180 ms 自动重生成（不写历史，使用 MyGo 引擎计时器 `Context.After` / 无窗口测试回退）；数量与种子在 UI 层校验为整数 / 范围，错误使用本地化文案并清旧结果；结果元信息（条数 / 语言 / 格式 / 实际种子）与种子递增「换一批」由 `ui/mock.go` 组合 `mockx.Generate`，见 `docs/04` §4.34。二维码内容 / 纠错级别 / 配色 / 模板字段变化 200 ms 自动生成（不写历史、>256 KiB 暂停），自动计时用 `Context.After`（单测回退），模板必填为空时跳过不覆盖；`BatchZIPStyled` 复用 `EncodePNGStyled` 使批量 ZIP 与页面配色一致；反向解码 Base64 200 ms 自动识别并可把结果回填主输入（`useQRDecodedAsInput`），见 `docs/04` §4.35。条形码内容 / 制式 / 模块宽度 / 高度变化 180 ms 自动生成（不写历史、>256 KiB 暂停，自动计时用 `Context.After` / 单测回退）；`barcodex.MaxCode128Bytes=512` 在编码层拒绝超长内容，`barcodex.NormalizeSize` 暴露实际尺寸供界面元信息；EAN-13 自动补校验位 / 错误校验位由工具层校验并在结果元信息展示校验位，见 `docs/04` §4.36。密码箱主口令创建最少 8 字符 + 强度显示（`hashx.Strength`）在界面层约束，已有文件解锁不受影响；删除改为 `vaultAskDelete` / `vaultConfirmDelete` / `vaultCancelDelete` 的待确认状态，确认后才调用 `vaultDelete` 写回加密文件；搜索计数 / 无匹配 / 清空、复制账号 / 密码 / 网址与可见显示 / 隐藏按钮均走信号；`ui/vault_ux_test.go` 用 `t.Setenv("AppData"/"XDG_CONFIG_HOME"/"HOME", t.TempDir())` 隔离密码箱文件并校验文件不含明文，见 `docs/04` §4.37。图片压缩 / 缩放载入或参数变化 260 ms 自动处理（不写历史），原图 >8 MiB 或 >1600 万像素清结果并暂停（`imgAutoPaused`），窗口用 `Context.After` / 单测回退；JPEG 质量仅在有效输出为 JPEG 时校验，最大宽高非负整数校验错误走 `imageFail` 清结果；`imageSizeText` + `imgResW/H` 组成压缩收益元信息，`clearImage` 取消任务并复位（保留输出选项），见 `docs/04` §4.38。流水线 Recipe 输入 / 步骤 / 参数变化 220 ms 防抖自动运行（不写历史），>256 KiB 清结果并暂停（`recipeAutoPaused`），窗口 `Context.After` / 单测回退；`recipeAutoGen` 取消过期任务；`recipeFinalCard` 在步骤区上方展示最终结果、成功 / 失败摘要、耗时与「用作输入」，失败时显示 Warning 摘要；`recipeFailStep` / `recipeStepTotal` / `recipeElapsedMs` 供切语言 `updateRecipeSummary` 重建；`clearRecipe` 取消任务并复位（保留步骤），`openWithRecipe` 带入输入并自动运行；`ui/recipe_ux_test.go` 用 `mygo.App.SetPath(PathUserData, t.TempDir())` 隔离配方偏好，见 `docs/04` §4.39。GitHub 加速链接输入 / 自定义前缀 160 ms 防抖自动生成（`ghAutoGen`、自动不写历史、>2048 字符报错、非法清旧结果、空输入静默清空），`clearGh` 取消任务并复位；镜像汇总 / 复制全部由结果行离线派生，git 片段 `Dynamic` 改为 `.Get()` 订阅修复不刷新 bug；仓库搜索 `ghSearchAPI` 可注入桩，`ghSearchGen` 使新查询 / 翻页 / 清空丢弃迟到响应，满页显示上一页 / 下一页与页内计数；`ui/gh_ux_test.go` 用桩覆盖分页与竞态，见 `docs/04` §4.40。首页识别改为 180 ms 防抖（`homeAutoGen` / `homeRev` / `homeDetect` / `homeViewList` / `homeAnalyzed`），>256 KiB 清空并暂停（`homeAutoPaused`），显式「识别当前输入」仍可分析；`refreshOutputs` 切语言重算多视角名称；`clearHome` 取消任务并复位（保留历史）；历史新增 `homeHistoryQuery` 筛选（工具名 / ID / 预览 / 原文）、单条删除写回、确认态 `homeHistoryClearAsk` 清空全部、时间展示与手机分行布局；`ui/home_ux_test.go` 用临时 `PathUserData` 隔离，见 `docs/04` §4.41。设置页新增 `settingsResetDone` 布尔信号与快捷键三态 `hotkeyStatusText`；`resetAllSettings` 恢复快捷键与三项托盘 / 截图行为（不改 MD5 key / 历史）；全局快捷键注册 / 注销经 `registerGlobalHotkey` / `unregisterGlobalHotkey` 可替换入口，单测用桩；MD5 key 保存 / 清除反馈；Web 设置页新增主题 / 语言 / 密度 / 历史按钮与 `settings.web_page_desc`；`ui/command_keywords_test.go` 校验关键词覆盖，`ui/settings_ux_test.go`（!js）覆盖状态 / 恢复默认 / key 保留，见 `docs/04` §4.42。桌面截图入口新增 `shotHotkeyStatusKey`（未绑定 / 失败 / 已生效）并读取 `shotKeySig` / `shotKeyErr` 动态渲染键帽与状态；长 `shot.hint` 拆为三步说明与快捷键速查卡（`catalog_v36`），原生覆盖层 `shot_desktop.go` 未改；`ui/shot_ux_test.go` 校验三态，既有 `shot_desktop_test.go` 回归，见 `docs/04` §4.43 | 全量 UX 审查新增 `ui/autotimer.go` 的 `deferAuto`：窗口 / Web 用 `currentUIContext().After`，仅无窗口测试回退 `time.AfterFunc + postUI`，24 处早期防抖统一定时器迁移；`openWith` 增加 Time / Regex / Diff / QR 清理与即时计算 helper 并抑制带入 / 历史重开时的重复历史；`refreshOutputs` 增加 Base / Image / Vault / QR decode 原始错误重译；`diffx.Line.RightText` 保真忽略选项下的右侧原文；JSON 严格校验按原文定位、NDJSON 补前导空白列；`convOpChosen`、`timeZonesOn`、`vaultUiRev`、`qrTplAutoGen` / `qrDecErrRaw` / `imgErrRaw`、`settingsResetDone` 失败 / 变更清理；`ghPager` 空页分支、翻页状态重置与空搜索原始错误；`qrPickFile` / `registerGlobalHotkey` 等测试注入点；`ui/test_isolation_test.go` 用 `TestMain` 把用户配置目录指向进程级临时目录；审计回归测试见 `docs/04` §4.44；Round 30 补强 `hasPrimaryAction` / `runPrimary` 的 Base / Image 主操作、`homeAutoAfter` 首页可控调度钩子与 generation 测试、GitHub 两个慢错误分支的确定性回调校验、`escapeSmartState.URLComponent` 候选新鲜度，见 `docs/04` §4.45 |
| 体积膨胀（时区表、编码表、第三方库） | 只嵌入常用时区；编码表按需引入；新增依赖必须评估 wasm 体积 |
| 浏览器沙箱限制（CORS、剪贴板） | 能力差异表（3.3）驱动 UI 降级，不做假装可用的按钮 |
| 功能贪多导致每个都浅 | 严格按 2.2 的取舍原则与 04 的验收标准；不达标的功能不上首屏 |

## 3.7 多语言（i18n）方案

> 对应产品要求见 `docs/02` §2.8，验收检查表见 `docs/04` §4.11。**当前状态（v0.1.0）**：已落地。`internal/i18n` 提供 `zh-Hans` / `en` 两份 catalog、`T(lang, key, args...)` 与占位符 / key 对齐测试；工具层错误改为 key / 结构化类型；全部页面与命令面板支持中英双语；偏好经 `mygo.App.SetLocale` 持久化（Web 存在 `localStorage["mygo:locale"]`）。

**目标**：同一份 Go 源码同时服务桌面与 Web，语言切换即时生效、UI 状态不丢、包体积增量可控（≤ ~50 KB）。

**分层**

```
internal/i18n/         语言类型、catalog（zh-Hans / en）、T(lang, key, args...) ；纯 Go，不依赖 UI
internal/registry/     工具元信息只存 key（名称、分组、简介），不存具体文案
internal/tools/        返回结构化结果 / 错误 key，不拼自然语言句子
ui/                    持有语言信号；所有文案经 i18n.T 渲染；切换时重建视图根
```

1. **文案 key 约定**：按区域前缀命名，如 `common.cmd_button`、`group.format`、`tool.json.name`、`tool.json.summary`、`home.hint.json`、`err.json.syntax`、`time.ago.minutes`、`detect.jwt.label`；一份 key 对应一份完整句子，不拼接。
2. **catalog 与校验**：`zh-Hans` 与 `en` 各一份 Go map（编译进二进制，避免额外文件 IO）；单测校验两份 key 集合完全一致、占位符参数个数一致；CI 强制。运行期缺 key 回退到默认语言，再缺才显示 key，但正常构建不应发生。
3. **语言信号与切换**：`App` 持有 `lang *mgo.Signal[i18n.Lang]`，与主题 / 密度共用 `themeRev` 计数器触发 `mgo.DynamicOn` 重建根视图；切换时先 `mygo.App.SetLocale`（持久化偏好并触发 `OnLocaleChanged`），再同步 `ant.Locale`，重算带自然语言的结果与错误，最后 bump `themeRev`。用户已输入的内容存在信号里，重建后保留。
4. **默认语言与持久化**：`cmd/tol` 启动时用 `mygo.App.SetLanguages("zh-Hans", "en")` 声明支持语言，由框架按系统 / 浏览器语言取 `mygo.App.Locale()`，经 `i18n.Parse` 归一化（前缀匹配 `en` / `zh`，未命中回退 `zh-Hans`）；偏好持久化由 `mygo.App.SetLocale` 完成（Web 存 `localStorage["mygo:locale"]`），桌面由框架写入用户配置。
5. **工具层不产出文案**：`detect` 的标签 / 动作、`timex` 的单位与相对时间、`hashx` 的强度标签、各包的 `error` 都改为结构化值（枚举 / 错误类型含 key + 参数）；`internal/tools` 可 import `internal/i18n` 构造带 key 的错误，但输出字符串由调用方按当前语言渲染。标准库返回的英文细节（如 `encoding/json` 的语法细节）原样拼在已翻译的“第 N 行第 M 列：”之后，不二次翻译。
6. **命令面板关键词**：每个工具维护多语言关键词表（中文名、英文名、拼音、别名），检索时合并所有语言的关键词，与当前界面语言无关。
7. **新增语言流程**：新增 catalog 文件并注册语言元信息（code、显示名）→ 跑 key 一致性测试 → 亮 / 暗 × 各语言页面实测布局与溢出 → 体积检查。
8. **测试与验收自动化**：`internal/i18n` 单测覆盖 key 对齐、占位符对齐、缺 key 回退；CI 可选加一条扫描，禁止 `ui/` 与 `internal/registry` 新增非注释中文 / 英文自然语言字面量（示例数据、格式模板除外）。
