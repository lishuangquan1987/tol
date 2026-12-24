# AGENTS.md

> 面向 AI 编码助手（CodeBuddy / Copilot / Claude Code 等）的项目指南。
> 改本仓库代码或文档前，先读完本文件、`docs/03-architecture.md` 与 `docs/04-feature-specs.md`。

## 1. 项目是什么

**TOL**（tool 的谐音）是面向个人开发者的本地优先工具箱：JSON / YAML / 文本格式化、转义与编解码、时间、哈希与密码、正则、二维码、文本 diff 等，粘贴即用、默认离线。

- 形态：**桌面窗口 + Web（WebAssembly）+ CLI 子命令**，同一份 Go 源码复用 `internal/tools`。
- 技术：**Go 1.27.3+** + **MyGo v1.x**（`github.com/egoist/mygo v1.0.0-beta.13`）+ **mygo-antdesign v2**（`github.com/lishuangquan1987/mygo-antdesign/v2/ant`）。
- 当前状态：**M1–M15 已实现**，M16 逐功能体验对标进行中（正则工作台已加入 160 ms 防抖实时高亮、上一处 / 下一处、捕获组表格与位置、i / m / s 标志、复制当前 / 捕获组 / 全部；JSON 工作台已加入 220 ms 防抖自动执行当前操作、256 KiB 暂停保护、错误行 `^` 上下文、jq 输入即执行与格式化结果回填；时间工作台已加入 200 ms 防抖自动换算、256 KiB 暂停保护、逐格式一键复制与纳秒大整数换算；文本对比已加入 220 ms 自动比较与暂停保护、桌面双栏 / 移动单列逐行着色、行内词级高亮与交换左右；转义与编解码已加入 180 ms 自动重跑、智能识别候选与一键采用 / 复制、URL 参数自动解析；哈希与密码已加入 220 ms 自动摘要、首次进入默认密码、选项 180 ms 自动重生成与主题色强度条；URL / CIDR 已加入 180 ms 自动解析、逐字段复制与结构化结果；格式转换已加入 220 ms 自动重算、方向分组与当前方向高亮、结果回填；文本处理已加入 8 项统计小卡、180 ms 自动重算上次操作 / 查找替换与回填后复位；JWT 已加入 180 ms 自动解码 / 自动验签、Header·Payload 分区复制与签名状态前置；加密工具已加入 HMAC 分区复制、AES 自动重算、结果回填与方向复位；证书解析已加入 200 ms 自动解析、结构化分区、状态置顶与逐项复制；命名风格已改为 160 ms 自动同时输出六种结果与逐项复制；单位换算已改为 160 ms 自动换算、首次打开自动出结果、结构化行逐项复制；进制转换已支持 2–36 任意输入进制、140 ms 自动换算与结构化行逐项复制；颜色转换已加入 CMYK / HSV 回读、WCAG 文本对比度卡、自动换算与结构化行逐项复制；ID 生成已加入 ULID 小写选项、结果元信息与逐 ID 等宽行复制；Compose ↔ docker run 已加入方向自动识别、结果上移、方向高亮与用作输入回填；Mock 假数据已加入首次打开与参数变化自动重生成、结果元信息、数量 / 种子校验与种子递增换一批；二维码已加入内容 / 级别 / 配色自动生成与带色预览、模板字段自动填入、保存 SVG、批量沿用配色、Base64 自动解码与回填再生成；条形码已加入内容 / 制式 / 尺寸自动生成预览、制式输入提示、结果元信息与 EAN-13 校验位、Code 128 512 字符上限与非法输入即时报错；密码箱已加入主口令最少 8 字符与实时强度、条目密码生成强度、复制账号 / 密码 / 网址文字按钮、显隐文字按钮、删除二次确认、搜索计数 / 无匹配 / 清空筛选与完整锁定清理；图片压缩 / 缩放已加入载入与参数变化自动处理、大图 / 高像素暂停、JPEG 质量条件校验与最大宽高校验、压缩收益元信息、移除图片；流水线 Recipe 已加入 220 ms 防抖自动运行、256 KiB 暂停、最终结果卡与成功 / 失败摘要、耗时、「用作输入」、失败前置提示与切语言重建摘要；GitHub 加速已加入链接 / 自定义前缀 160 ms 自动生成、非法 / 超长错误清旧结果、镜像计数汇总与复制全部、git 片段实时显示修复、搜索空状态提示、满页分页、过期响应丢弃与空关键字取消慢请求；首页已加入 180 ms 防抖识别与多视角、256 KiB 暂停与显式识别、清空取消复位、历史搜索 / 匹配计数 / 时间 / 复制 / 单条删除 / 清空二次确认与手机历史分行；设置页已加入快捷键已生效 / 未绑定 / 注册失败三态、一键恢复默认快捷键与托盘 / 截图行为、MD5 key 保存 / 清除反馈、Web 端主题 / 语言 / 密度 / 历史入口；命令面板补充历史、GitHub 搜索分页、截图快捷键关键词；桌面截图入口已加入键帽 + 已生效 / 未绑定 / 注册失败三态、三步说明卡与快捷键速查卡（原生覆盖层未改）；全量 UX 审查已修复早期 15 页 Web 防抖定时器（统一 `deferAuto`）、文件拖入识别、openWith 旧结果 / QR / 历史重复、diff 忽略选项右列原文、JSON 错误定位、Ctrl+Enter 模式、转换方向、时区暂停、GitHub 分页空页 / 状态 / 空搜索重译、设置失败提示、Vault 搜索焦点、图片 / QR / Recipe / Base / Compose 等问题，并把 UI 测试偏好目录改为进程级隔离；调研、审查与剩余差距见 `docs/04` §4.16–§4.44；Round 30 补强 Base / Image 主操作、首页 `homeAutoAfter` generation 测试、GitHub 慢错误分支与 Escape 候选口径新鲜度（§4.45）；Round 1 全量代码审查关闭 1 Critical（密码箱 PBKDF2 + 随机盐 + v2 信封 + 旧格式迁移）与 30+ Important（Schema/jq/PCRE/MD5/diff/Compose/图片/QR/Recipe/JWT/证书/UIA/多屏坐标/CLI/Scoop/语言竞态等，§4.46），其余工具继续逐页对标；Round 2 第二轮复审确认 Round 1 全部发现关闭并修复新暴露的 Schema 指数/递归 `$ref`/步预算、Query 下标与混合形态、MD5 6/4/4、PCRE `$+`、ToGoStruct 导出、JSONC/XML/INI、Recipe 64MiB 累计、qrx 批量 Logo、Compose networks/回环/IPv6、JWT 尾垃圾、UI QR/GH/MD5/Recipe/Barcode/Diff/SQL、Linux xdotool/CI Skip、Windows 叶子控件、CLI 文件限额、Scoop regex 等问题（§4.47）；Round 3 第三轮定向复审确认 Round 2 全部关闭并收口 Recipe 隐藏 Arg、GH 跨搜索旧 Releases、Linux stacking/Wayland/总预算选窗、Query 总槽位与溢出下标、qrx 批量优先级、Compose 网络附件/stop-timeout、Barcode 保存保留错误等（§4.48）；Round 4 收口复审确认 Round 3 清单关闭，并修复 QueryToJSON 深层输出预算（≤64 层 / ≤8MiB）、Compose 网络附件反向回环与 mac_address/priority、Linux `--maxdepth 1` 顶层 stacking 与标题兜底仅 PID 未知、Recipe 自动/显式运行校验（§4.49）；Round 5 收尾复审确认 Round 4 发现全部关闭，并修复 Linux root 误选（`--maxdepth 0` 识别排除）、Compose 特殊网络+附件对称拒绝、QueryToJSON `\b`/`\f`/非法 UTF-8 输出估算精确化，无未关闭 Critical/Important（§4.50））（新增 ID 生成（UUID v7 / ULID / NanoID）、条形码（Code 128 / EAN-13，SVG / PNG）、证书解析（PEM / X.509 有效期 / SAN / 指纹）；桌面布局优化：输入框除操作按钮外撑满宽度、多字段表单平分整行、设置页录制器满宽、侧栏左对齐与分组间距、转义按钮三行分组、JSON 工作台分组与比较区卡片化、文本对比工具栏合并；新增文本处理（统计 / 去重排序 / 大小写 / 全半角 / 查找替换）、进制转换（2–36 大数实时互转）、加密工具（HMAC / AES-256-GCM）与 Web `?tool=` 工具深链接（`?recipe=` 自动打开 Recipe）；24 个工具入口、粘贴即识别、Recipe、CLI、桌面拖拽/剪贴板/截图（多屏按光标显示器抓取与 1:1 物理像素对齐、参考微信截图的放大镜取色（C 复制）/ 工具栏跟随选区 / 贴到窗口 / 钉图浮窗 / 右键或无选区单击退出、移动/微调/等比/中文文字/记住保存目录）、mygo 安装包分发（dmg / pkg / setup.exe / deb / rpm / tar.gz）、Homebrew/Scoop 清单生成、JSON 扩展（转义非 ASCII / TOML / query / 结构 diff / Schema）、query 参数表 / Data URI、多时区并列、PCRE 兼容模式；易用性优化：侧栏收藏置顶 + 5 个可折叠分组共 33 个一事一页工具（Round 10 起行内 ☆ 与「最近使用」分组移出侧栏，收藏入口改为顶栏 ★「收藏当前工具」；Round 11 把 9 组合并为 5 组并拆出密码生成 / MD5 反查 / 雪花 ID / Cron / 日期计算 / URL 参数表 / CIDR 7 页）、首页快捷入口、主要输入页一键清空、`Ctrl/Cmd+Enter` 执行当前工具主操作、命令面板收藏置前 / 当前工具动作；设置页可录制截图 / 唤醒全局快捷键、托盘与关闭 / 最小化隐藏到托盘；截图隐藏主窗口、拖动实时选框、边角缩放、主题自适应工具栏、Windows 原生 GDI 抓屏），发布流水线见 `.github/workflows/`；当前边界见 `docs/04` §4.9。v0.4.1 代码审查修复：JWT 验签显式期望算法、历史记录不保存并自动清理明文 JWT、转换大数精度与尾随内容校验、JSON Schema 精确比较与布尔子 schema、diff 带快照与内存预算、正则匹配上限、Recipe 资源边界、抓屏命令超时、Web 文件选择上限与取消清理、CLI 参数校验、平台错误本地化与发布流水线最小权限 / Actions 固定 SHA。v0.5.0 新增：MD5 反查（内置字典 + 有界枚举本地弱口令恢复，桌面端双免费在线渠道——nitrxgen 免 key 与 md5decrypt 免费注册 key（设置页录入、本地存储）——并本地复核明文，`tol hash crack`）、GitHub 加速工具（第 25 个入口：**关键字搜索仓库 → 浏览 Releases → 列附件 → 经镜像自动选优下载**（按延迟最小优先、失败自动切换下一个镜像），镜像链接转换 / 测速（非 2xx 视为失败）/ 社区 hosts 拉取展示复制 / dev-sidecar 等深度加速指引，`tol github` 及 search / releases 子命令，链接转换完全离线、网络能力桌面专属且绝不自动改系统文件）。代码审查修复：反查与测速 / hosts 后台执行不冻结界面、全部模式共享候选预算、ghx 镜像结果结构化（Custom / Base 字段）、git 配置注释按界面语言渲染、hosts 卡片内容展示与复制进动态区域、测速与 hosts 专属错误文案、md5decrypt 响应用 encoding/json 解析。

- Round 6 全量独立复审与修复（`docs/04` §4.51）：6 个只读审查代理分片复核 `4713367` 并实际探针；修复 CLI 哈希位置算法 / 图片默认扩展名 / GitHub config 前缀校验 / diff 失败不截断输出 / cron 起始时间 / 非法布尔开关 / QR 模板显式内容；JSONC 块注释 token 边界、正则替换 8 MiB 输出预算与 20 万匹配 / 64 捕获组上限、JSON Schema 深度致命错误、jq 非有限值本地化、非法 UTF-8 统一、INI 代理对、ENV Unicode 首尾空白、非 ASCII 数字时间戳检测、TimeAgo 饱和；Compose Extra 字段（pull_policy / platform / shm_size / stop_signal / ipc / pid / read_only / security_opt / devices / sysctls）回环、旧式 32bpp ICO 零 alpha 掩码、JWT `1e400` 与精确大整数、颜色 NaN/Inf、单位溢出与 i18n 参数；GitHub 头像异步 + 负缓存、竞速下载 / 超时响应体全关闭、截图覆盖层 / 钉图系统关闭生命周期、截图 / 托盘提示与首页拖入错误重译、Escape picker 独立代次 / 错误 raw / 空输入切语言、Recipe 导入错误参数、JWT 表单 TTL 校验；`vaultx` 收敛为纯 `Encode/Decode`，文件路径与原子保存迁至 `internal/platform`（Web 降级），解除 `internal/tools` 直接文件 I/O；WSL 实跑 linux/amd64 `internal/platform` 测试 PASS，六端交叉编译与 Web gzip **6,961,776 B（约 6.64 MB）**；无未关闭的 Critical / Important。

- Round 7 桌面截图窗口识别（吸图）真实覆盖层修复（`docs/04` §4.52）：真实 Windows 桌面探针复现打开截图覆盖层后悬停应用无高亮；根因是 `WindowFromPoint` 命中覆盖层自己的 `MyGoSurface` 子窗，旧 `windowUnderSkipping` 从子窗调用 `GW_HWNDNEXT` 只能遍历同父兄弟，永远找不到下方应用；改为先用 `GetAncestor(GA_ROOT)` 爬到 `MyGoWindow` 顶层根，再按顶层 z 序跳过自身 / DWM cloaked / 禁用 / 鼠标穿透 / `Progman` / `WorkerW` 查找真正命中的窗口（`WindowRectAtPoint` / `controlRectAtPointCOM` 入口也拒绝 cloaked 与桌面幽灵窗口）。异步探测重写为单飞 + 最新位置必达，预热期间 / 空白桌面 / `(0,0)` 的最后移动都不丢，关闭后迟到结果丢弃；单击选窗口校验 `detectAt == 按下点`，不匹配时按按下点同步 GDI 重测，避免选到旧高亮窗口。新增 `internal/platform/detect_overlay_windows_test.go`（自身子窗口覆盖 + 外部 cloaked 窗口 + 桌面类 + DWM cloak）与 `ui/shot_detect_scheduler_test.go`（调度最新优先 / 预热 / 关闭 / 点击竞态），真实覆盖层验证悬停白色高亮、点击选区与桌面清空；全量测试 / vet / `mygo vet` / 六端交叉编译通过。

- Round 8 可配置开机启动（`docs/04` §4.53；设计规格 `docs/superpowers/specs/2026-12-22-autostart-design.md`）：按用户确认的方案 A 实现桌面专属、默认关闭、正常显示主窗口的开机启动。`internal/platform/autostart*.go`：Windows 写 / 删 `HKCU\Software\Microsoft\Windows\CurrentVersion\Run` 的 `TOL`（可执行路径加双引号，使用已在依赖里的 `golang.org/x/sys/windows/registry`，不请求管理员权限）；macOS 写 / 删用户 `~/Library/LaunchAgents/com.tol.app.plist`（`.app/Contents/MacOS/` 内用 `/usr/bin/open -a` 正常启动，启用时不立即 bootstrap；禁用尽力 `launchctl bootout`）；Linux 写 / 删 `$XDG_CONFIG_HOME/autostart/tol.desktop`（按 Desktop Entry 规则转义 Exec）；文件用临时文件 + `0600` + fsync + 原子改名；Web `autostart_js.go` 返回 `ErrUnsupported`。UI 新增偏好 `autostart.enabled`、`autostart` / `autostartErr` / `autostartErrRaw` 信号、桌面设置页独立「开机启动」卡片、`applyAutostart` 失败回滚与错误重译、`syncAutostartOnStartup` 启动时幂等修复路径、`resetAllSettings` 默认关闭且失败不报完成；新增 `ui/autostart_settings_test.go`（逻辑 + 真实 `mgo.Tester` 点击 + 页面渲染）、`internal/platform/autostart_test.go`、`autostart_windows_test.go`（临时 HKCU 键，不碰真实 Run）、`autostart_linux_test.go`（WSL 实跑临时 XDG）。全量测试 / `go vet` / `mygo vet` / 六端交叉编译通过，Web gzip 6,965,351。
- Round 9 截图流畅度与工具栏专业化（`docs/04` §4.54）：用户反馈截图卡、窗口吸附不跟手、工具栏不够专业。真实 Windows 测得优化前热键到覆盖层 309–356 ms（`startShot` 固定 `Sleep(220ms)` 等 DWM 淡出）；帧日志（`MYGO_FRAME_STATS=0.001`）显示覆盖层悬停 / 拖动 GPU 帧 0.5–1.6 ms，故不改绘制管线。`internal/platform/window_capture_windows.go` 新增 `SetWindowCloaked`（`DwmSetWindowAttribute(DWMWA_CLOAK)`）与 `FlushWindowComposition`（`DwmFlush`），其他平台 / Web 有安全 stub；`App.cloakedMain` 记录被 cloak 的主窗口句柄，`startShot` cloak → `Hide()` → `DwmFlush()`，`uncloakMainAfterCapture` 在覆盖层关闭 / 抓屏失败恢复显示前解除；cloak 失败保留 220ms fallback。吸图：`detect_fast_*.go` 的 `FastWindowProbe()` 仅 Windows true；`shotEditor` 每次无选区移动同步 `previewWindowAt` 做 GDI 窗口级预览（实测 53–381µs），`scheduleControlDetect` 停顿 85ms 后发 UIA 控件细化，`detectGen` / `controlGen` 丢弃迟到结果；仍停留当前控件内保留控件高亮、移出才回窗口级，`beginSelect` / `afterWindowClosed` 取消计时器，点击复用与按下点匹配的即时预览；macOS / Linux 探测走外部命令，保持原异步路径。工具栏 `shotBarWidth=880`、估算高度 48：圆角阴影卡片、SurfaceHover 分段底座、32×32 图标按钮（accent + AccentText 选中态）、圆形 22px 色环、三档线宽组、带图标和文字的复制主按钮 / 保存次级描边按钮与贴图 / 钉图 / 关闭图标；全部使用主题 token 和既有 `shot.*` i18n key。新增 `ui/shot_detect_fast_test.go`、`ui/shot_toolbar_ui_test.go`、`internal/platform/window_capture_windows_test.go`。实机验证：热键到覆盖层 **93–123ms**，打开截图无 TOL 残影、高亮与放大镜立即显示，Esc 后主窗口恢复可见；新版工具栏实机截图检查通过。全量 `go test -count=1 ./...`（曾因并行跑重任务出现一次无关 `TestImageAutoMetaValidationPauseAndHistory` 时序失败，单独重跑与独占全量均通过）、`go vet`、`mygo vet`、六端交叉编译、Web gzip **6,964,661** 通过；`-race` 仍因无可用 cgo/gcc 未跑。

- Round 10 做减法（`docs/04` §4.55；用户反馈：输入框随内容变高、「最近使用」不该放左栏、用户要的是简单易用不是花里胡哨）：源码评审（Nielsen 10 项 28/40，弱项在「简洁」）后落地四件事——① `ui/responsive.go` 的 `textArea(sig, rows, …)` 按行数设固定 `Height`（10 行输入粘 300 行从 5605 DIP 回到 238 DIP），25 处调用显式传行数；② 侧栏 = 首页 + 收藏置顶 + 可折叠分组（默认只展开当前工具所在分组，`nav_groups.v1` 持久化显式状态），去「最近使用」与每行 ☆，顶栏 ★ / ☆「收藏当前工具」；③ JSON 8 个同权重按钮 → `[格式化|压缩|校验|更多…]` 分段 + 「更多」下拉 + 唯一主操作「运行」，结果标题「结果 · <操作>」；转义 16 个按钮 → 桌面 3 段 + 「更多」下拉 / 手机全量下拉 + 「运行」，`syncJSONMode` / `syncEscMode` 让分段始终反映当前操作；④ 删除 23 页常驻的 `*.live_hint`（180 ms 防抖 / 256 KiB 等实现细节）及 25 个 i18n key，暂停态 Alert 保留。新增 `ui/textarea_height_test.go`、`ui/simplify_test.go`（侧栏折叠 / 持久化 / 顶栏收藏、JSON 与转义模式行桌面 + 手机）。`gofmt -l .`、`go vet ./...`、`go test -count=1 ./...`、`mygo vet .`、js/wasm 编译通过；未做项见 §4.55 末尾（9 分组合并、哈希 / 时间等一页多工具拆分、结果区 MaxHeight、顶栏密度 / 版本进设置、宽屏左右分栏）。

- Round 11 做减法第二轮（`docs/04` §4.56–§4.58；设计规格 `docs/superpowers/specs/2026-12-22-simplify-round2-design.md`）：用户指定 §4.55.7 的五项「要做」。三个提交：① 结果区 `codeBlock` 超 24 行限高滚动 + 「展开全部 / 收起」；桌面顶栏只留 ★ 收藏 / 命令面板 / 语言 / 主题，密度与版本进设置页「外观」卡（`ant.Switch` + `setCompact`），删标语与 `common.slogan`。② `internal/registry` 9 组 → 5 组（格式与编码 / 文本与正则 / 网络与开发 / 时间与生成 / 日常与媒体，33 个工具），拆出 `password / md5crack / snowflake / cron / datecalc / urlparams / cidr` 7 页（复用原信号与运行函数，`openWith` / 主操作 / 命令面板关键词 / 深链接随 registry 生效；哈希页去 UUID 按钮，ID 生成新增 UUID v4；首页识别新增 CIDR / Cron，雪花与 MD5 因歧义不做），删 13 个旧文案 key，新增 `catalog_v40`，`catalog_test` 前缀补齐。③ `toolPanes` ≥1100 DIP 左右分栏接入 8 页，窄窗 / 手机回落堆叠。新增 `internal/registry/registry_test.go`、`internal/tools/detect/split_test.go`、`ui/split_pages_test.go`、`ui/simplify_round2_test.go`；`gofmt`、`go vet`、`mygo vet`、`go test ./...`、六端交叉编译通过。

- Round 12 密码箱导入与加密备份（`docs/04` §4.59；规格 `docs/superpowers/specs/2026-12-22-vault-import-export-design.md`）：`internal/tools/vaultx/import.go` 纯函数 `ParseImport`（Bitwarden 明文 JSON + 按 11 家表头别名对列的 CSV：Chrome / Edge / Firefox / Bitwarden / KeePass / 1Password / LastPass / Dashlane / Proton Pass / Apple 密码，BOM / CRLF / 引号字段，两步验证只计数并提示）与 `Merge`（账号 + 密码 + 网址去重，500 条上限溢出计数）；桌面密码箱工具栏新增「导入」「备份」：导入卡片 `ToggleGroup` 选来源（默认 TOL 备份、记住上次选择，TOL 来源多一行备份主口令，导入按钮未就绪置灰），绿色 Alert 汇总，错误留卡片内；备份 = `vaultx.Encode` + `SaveFile`（`tol-vault-YYYYMMDD-HHMM.enc`），不做明文导出。新增 `catalog_v41`，Web 端为 5 个新方法补桩。测试 `vaultx/import_test.go`、`ui/vault_import_test.go`（文件对话框为内存桩）。

- Round 13 排版对齐与开机启动回显（`docs/04` §4.60；用户实机截图指出「基本的审美对齐都没有」）：① `a.section(title, body)` 替代工具页里的 `ant.Card`（25 文件 76 处；设置页 / 密码箱条目 / Recipe 步骤仍用卡片），`resultCard` 改小节样式，靠左文字按钮用 `linkButton` 去水平内边距，让同一列的标题 / 输入框 / 代码块 / 文字共用一条网格线；② JSON / 转义 / 时间页工具条两段式（左选项、右「运行」/ 示例 / 清空靠同一右边缘）；③ `paneBreakpoint` 1100 → 1800 DIP；④ 开机启动：新增 `platform.AutostartRegistered()` / `AutostartBlocked()`，设置页开启后回显「已登记：<命令行>」并对登记丢失 / 被系统「启动应用」禁用 / `go run` 临时目录三种情况提示（`catalog_v42`）。排查记录：用户机器 Run 值与偏好正确、`StartupApproved` 尚无 TOL 条目，说明开关在本次登录之后打开，需注销 / 重启后才会被 Windows 处理。

- Round 14 做减法第三轮（`docs/04` §4.60.4、§4.61）：复制按钮统一为 `a.copyFieldButton`（图标 + 文字），顶栏收藏改 `ant.Star` 矢量图标（字符在真实渲染器字体回退下曾显示成应用图标）；格式转换 14 个方向按钮 → `[JSON→YAML | YAML→JSON | CSV→JSON | 更多…]` 分段 + 下拉 + 运行，文本处理 19 个操作按钮 → `[去空行 | 去重 | 转大写 | 更多…]` 分段 + 下拉 + 运行，手机端均用全量下拉，结果标题「结果 · <操作>」，文本页 Ctrl+Enter 执行当前操作；删 `convertGroups / textActionGroups` 与 5 个旧文案 key。「自动执行」全局开关经评估不做（会打断「填入示例」路径）。

- Round 15 粘贴即用（`docs/04` §4.62）：`navigate()` 切页后第一个主输入框 `AutoFocus()`（启动时首页即聚焦；主题 / 语言重建与输入中的重建不抢焦点；手机端不弹键盘）。因 ant 封装拿不到内层可聚焦元素，`textArea` / 新增 `mainTextInput` 改为自绘 ant 同款外观并持有内层 `ui.TextArea` / `ui.TextInput`（26 + 10 处调用改签名）；内层必须在 `frame.Children` 闭包内创建。首页快捷入口提示改为顶栏 ★。

- Round 16 唤醒即识别（`docs/04` §4.63）：唤醒热键回调改为 `wakeFromHotkey`——首页输入框为空时直接读取系统剪贴板填入并立即识别（默认开启，设置页全局快捷键卡可关，偏好 `wake.paste`）；护栏：非首页 / 输入非空不覆盖、TOL 自己 2 分钟内复制的内容（`copyText` 记录 `lastCopyAt`）不填、空白或 >256 KiB 不填。`readClipboardText` 为测试桩；Web 无全局热键不提供。

- Round 17 空状态补齐（`docs/04` §4.64）：逐页核对后给 HMAC / AES / 雪花 ID / MD5 反查补「填入示例」并立即出结果（反查示例为 `123456` 的 MD5，内置字典命中）。浏览器真实渲染核对因本机 agent-browser 守护进程无响应未能进行。

- Round 18 错误恢复（`docs/04` §4.65）：转换页 JSON 语法错误改为带行列（`convertx.jsonErrAt`，`err.convert.json_pos`），与 JSON 工作台报错口径一致，所有 JSON→X 方向一并受益。

- Round 19 命令面板实测（`docs/04` §4.66）：新增 `ui/palette_search_test.go`（真实 Tester 打开面板，14 组中英文 / 拼音 / 别名查询 + 英文界面中文查询 + 空查询 + 无结果），确认跨语言搜索成立；`time` 关键词补 `shijianchuo sjc`。

- Round 20 手机视口核对（`docs/04` §4.67）：新增 `ui/mobile_overflow_test.go`，390×844 下 24 页的主输入框 / 清空 / 运行按钮矩形全部落在视口内，覆盖自绘输入框与「分段 + 运行」行；顺带把 docs/04 §4.61–§4.66 挪到 §4.60 之后（此前误插在 §4.59 之前）。

- Round 21 文案一致性（`docs/04` §4.68）：结果回填动作统一为「用作输入」；首页输入框下方显示当前唤醒热键与「剪贴板自动识别」提示（桌面、已绑定时）；二维码 / 条形码 / 图片 / Recipe 四页简介删掉「N ms 自动…（不写历史）」实现细节；按钮里的 ☰ / ✕ / ✓ / ⧉ / ⇩ 与「★ 」前缀全部换成 ant 矢量图标（Menu / Close / Check / Copy / Save / Star），杜绝字体回退问题；文本对比两侧一致时摘要直说「没有差异」而不是 0 / 0 / N。

- Round 22 记住窗口状态（`docs/04` §4.69）：桌面端偏好 `window.bounds.v1` 保存窗口位置 / 大小 / 最大化，启动恢复；最小化到托盘时不保存，显示器布局变化导致标题栏落到所有屏幕之外时放弃恢复；`ui/window_bounds.go` + 单测。启动时无深链接则回到上次使用的工具（偏好 `page.last`，首页 / 设置页不记录）。

- Round 23 工作台铺满布局（`docs/04` §4.71；规格 `docs/superpowers/specs/2026-12-23-workbench-fill-layout-design.md`）：9 个「输入 + 结果」页改为铺满——标题一行、桌面左右各半 / 手机上下各半、不再整页滚动；输入与结果换成 MyGo `ui/editor` 带行号编辑器（`editorInput` / `codeViewer`，编辑器 ↔ 信号双向桥接），多段结果用 `ant.Tabs` 收纳（`resultTabs`），文本对比「着色对比」用 `editor.DiffView`；侧栏分组标题小一号灰色加粗、工具项缩进一级。踩坑：`Grow(1)` 需配 `Shrink(1)`，`Fill` 列需 `MinHeight(0)`。`ui/workbench.go`；`paneBreakpoint` 不再使用。

- Round 24 GitHub 下载（`docs/04` §4.72）：竞速下载改为按实际吞吐选通道（每个 200 通道先采样 ≤ 512 KB / ≤ 1.5 s，最快者胜出并续传，样本不浪费），进度显示滑动速度与剩余时间；下载行提供「取消下载」，真正取消请求并删除 `.part`。`ui/gh_net_race.go`。

- Round 25 铺满布局密度修正（`docs/04` §4.73）：主轴容器去掉 `Height(Fill)`（与 `Grow` 叠加会溢出顶栏 + 标题的高度）；工具条统一 `fillToolbar`（小一号控件，示例 / 清空并入模式行）；次要说明改为按操作上下文显示；结果标题行合并（`resultHeader`）；JWT 密钥框固定 3 行；手机标题行只留标题。

- Round 26 UI 打磨（`docs/04` §4.74，按 `ui-taste` polish 流程）：9 个铺满页结果区空状态统一为居中的 `ant.Empty`（`emptyHint`；错误 / 暂停时不叠空状态）；桌面顶栏命令面板入口改为放大镜图标 + 浅色胶囊；首页「多个视角」的复制按钮右对齐；手机端 JSON 改用全量下拉（`jsonOpAll`），diff / 正则 / JSON 的 tab 在窄屏用短标签；英文 PCRE 标签缩短。`internal/i18n/catalog_v50.go`、`ui/ui_polish_test.go`。

- Round 27 Windows 开机启动排查（`docs/04` §4.75）：偏好 `autostart.enabled=true` 但 HKCU `Run\TOL` 缺失。实测 `platform.SetAutostart(true)` 写入有效；删值后重新启动 `TOL.exe`，启动同步 1 秒内写回正确命令。真凶：UI 测试隔离缺陷——`TestResetAllSettingsDisablesAutostartAndHonorsFailure` 把共享临时偏好留成 `true`，随后 `TestSettingsHotkeyStatusResetAndMD5Persistence` 的 `resetAllSettings` 未桩 `setAutostart`，真实删除用户 `Run\TOL`；对照实验可复现，修复后全量 `go test ./...` 不再删。修复：新增 `ui/autostart_test_isolation_test.go`（`init` 内存桩 `setAutostart`/`autostartRegistered`），相关用例显式桩并恢复、偏好复位 `false`。加固：`SetAutostart(true)` 写后读回校验（`err.platform.autostart_unverified`，`catalog_v51.go`）；`ensureAutostartRegistered` 在窗口 `OnFocus` / 进入设置页时对「开关开但登记缺失」自愈；新增 `TestEnsureAutostartRegisteredSelfHealsMissingEntry`；清理 `AGENTS.md` 误留的 `*** End Patch` 行。

- Round 28 铺满页布局统一（`docs/04` §4.76；用户截图指出工具栏压在输入框下方、左右两框高低不齐）：新增 `ui/workbench.go` 的 `workbench(tools, leftHead, rightHead, left, right)` 骨架并接入 json / escape / convert / text / regex / jwt / cert / compose 8 页——工具区（模式 / 选项 / 次要输入 / 示例清空运行 / 暂停与错误提示）整行上移到标题下；中间同一 Row 放左右栏头（左栏名 + 右栏 tab 与结果标题 / 动作），底部同一 Row 两个等宽列、两框同顶同底各在框内滚动；手机端工具在上、输入 / 结果上下各半。`resultTabs` 拆成 `resultTabBar` + `resultTabBody`（保留 `resultTabs` 包装给 diff），删 `toolPanes`、`convertResultCard`、`composeResultCard`，`certResultCard` 去掉内嵌标题 / 底部按钮并移入右栏头；新增文案 `workbench.input`（输入内容 / Input text）、`workbench.test_text`（测试内容 / Text under test，避开 aria 重名）与 `catalog_v51.go`；英文 `regex.presets_title` 缩短为 `Regex presets` 修复截断；新增 `ui/workbench_layout_test.go` 的 `TestWorkbenchToolbarAboveAndPanesAligned`（8 页控件在主输入上方；5 页结果框与输入框同顶同高且在右半）。渲染核对 1186×836 / 1600×900 / 390×844、中英、亮暗；`go test ./...`、`go vet`、`mygo vet`、六端交叉编译通过。

- Round 29 空态与结果面板统一（`docs/04` §4.77；用户空态截图指出「结果」标题下是一块无框空白 + 居中空态，并问是否 mygo-antdesign 样式问题）：按 1184×801 复现，两个 `ant.Paragraph` 栏名位置一致（同为 `{256/718, 137, 450, 22}`），归因为自身 `emptyHint` 没有像 `editorFrame` / `codeViewer` 一样套面板，非 ant 缺陷（未提 issue）。`ui/workbench.go` 的 `emptyHint` 改为 Surface 背景 + 圆角 + 1px Border + 撑满高度的列容器居中放 `ant.Empty`，所有空态自动同形；桌面 `workbench` 主轴间距 Space(2)→Space(3)；新增 `TestEmptyResultStateSitsInRightPane`。重新渲染 convert 与 8 页空态通过；`go test ./...`、`go vet`、`mygo vet`、六端交叉编译通过。

- Round 30 全站巡检类似空框问题（`docs/04` §4.78）：渲染 home / settings / 33 个工具页默认态 + 铺满页非默认 tab。非铺满页是单栏布局，无左右双框问题；同类问题在铺满页的自定义结果 tab：regex 结果 / 常用正则、jwt 解析 / 签发、cert 列表、escape 智能识别、text 统计没有描边面板；regex 代码生成按钮与 json 对比示例按钮放在内容区顶部，把右框顶边压到左框之下。修复：新增 `resultPanel`（Surface + 圆角 + 1px Border + Padding + 撑满高度）套住上述自定义结果；regex 语言按钮与 json 对比示例按钮移入右栏头；新增 `TestTabbedResultPanelsStayAlignedWithInput`。渲染复核填充态 + 空态 + 默认态；`go test ./...`、`go vet`、`mygo vet`、六端交叉编译通过（隔离 worktree 验证，未混入并行 OCR 未完成文件）。

- Round 31 截图全屏避开任务栏（`docs/04` §4.80）：Windows 全屏截图时工具栏落在整屏底部被任务栏遮住。`shotDisplayFor(disp)` 优先用 MyGo `Display.WorkArea`（rcWork，不含任务栏 / appbar、Dock / 菜单栏；零尺寸回退 Bounds）作为抓取范围与覆盖层几何；`shotDisplay.WorkArea` + `platform.DisplayTarget.WorkArea` 传给 `openShotWindow` 的 `ed.target`（探测 / 取色原点 = 工作区物理原点）；`display_windows.go` 记录 `rcWork` 物理矩形与 DIP，并在 `WorkArea` 时解析到它；`dispH` = 工作区高度故全屏选区时工具栏底边 = workH−8（任务栏上方）。本机实测：显示器 1920×1080 → 工作区 1032（48px 任务栏），另一屏 1792×1120 → 1792×1072；`TestResolveAndCaptureDisplayWorkArea` 真机通过（抓取图不含任务栏），`TestShotDisplayUsesWorkAreaAboveTaskbar` 通过；`shot.desc` 中英更新。全量 `-skip TestWindowProbeSkipsOwnOverlayChild` 通过（该探针用例被始终置顶的 DeepSeek Harness 窗口覆盖夹具，HEAD `199649e` 隔离 worktree 同样复现，非本次引入）；go vet / mygo vet / 六端编译通过。

- Round 32 GitHub 镜像清单更新 + Docker 镜像页（`docs/04` §4.81）：按本机实测报告把 16 个 raw + release 复测通过的前缀写入 `ghx.Mirrors()`（按平均耗时排序）；实测仅 6 个能代理 `api.github.com`，新增 `ghx.APIMirrors()` 供 `APIURLVariants` 使用，避免只支持 raw / release 的前缀返回 HTML 污染搜索。新增工具 `docker`（桌面专属，Web 只显示降级说明）：搜索 Docker Hub 镜像（1ms.run 公开搜索 / 标签 API 优先，失败回退 Docker Hub 官方 v2 API）→ 点镜像取标签 → 拉取镜像 / TOL 加速拉取（`dockerx.Mirrors()` 5 个在 WSL Docker 中实测 pull hello-world 成功的镜像站，失败逐个切换后回退直连，成功后 `docker tag` 回规范名）/ 重命名（`docker tag` + `docker rmi`，`NormalizeRef` 校验）；完整命令行与 stdout/stderr 流式日志、单飞作业、取消、本地化错误。Windows 经 `wsl.exe -d <distro> -u root -e docker …`：检测 WSL / 发行版 / docker / 守护进程，缺 WSL 或发行版时「安装 WSL」走 PowerShell `Start-Process -Verb RunAs` + `wsl --install -d Ubuntu-24.04 --no-launch`，缺 Docker 时在 WSL 内一键跑 `get.docker.com`（失败回退 apt docker.io）并尝试启动；Linux / macOS 只检测本机 docker，不装 WSL。文件：`internal/tools/dockerx`、`internal/platform/docker_*.go`、`ui/docker*.go`、`internal/i18n/catalog_docker.go`、registry 第 34 个工具；测试：dockerx / platform / ui 新用例（环境探测与安装流程、generation 丢弃过期搜索与标签、直连 / TOL 回退 / 全部失败 / 取消 / 重命名校验与 rmi 失败、桌面 / 手机 / 缺环境渲染），`TOL_DOCKER_REAL_TEST=1` 实测真实 1ms.run 搜索标签与 WSL Docker 中 `hello-world` TOL 加速拉取 → 重命名 → 清理通过；一键安装提权路径仅桩测，待缺 WSL / Docker 的 Windows 实机验收。

- Round 34 Docker 镜像站测速选快（`docs/04` §4.83）：用户反馈 TOL 加速拉取 `golang:1.28-rc` 时固定先试 `docker.1ms.run`，输出多行 `Pulling fs layer` 后卡住。实测 1ms.run 对 blob 返回 429、DaoCloud 可经 307 CDN 取 blob、1panel / proxy.vvvv.ee 可下载。新增 `internal/tools/dockerx/registry.go`（Bearer 挑战 / token / index 子 manifest 选择 / 最大合法层解析）与 `ui/docker_mirror_speed.go`：并发对 `dockerx.Mirrors()` 走 Registry v2 真测速（换 token → index 选本机架构 → 最大层 256 KiB Range 样本），每站上限 10 秒；首个有效结果后再等 2 秒即取消剩余探测，失败 / 未完成按原顺序排末尾；按吞吐 BPS 降序执行 `docker pull` 并 `docker tag`，日志逐站显示 `KiB/s` / 未测出速度（新增中英 `docker.speed.*` 与提示更新），测速阶段可取消且不启动 docker pull，全部镜像站失败仍回退官方直连。真实测速 `golang:1.28-rc` 4.40 秒：1panel 346 KiB/s、proxy 261 KiB/s 排前，1ms / dao / hub 兜底；`TOL_DOCKER_REAL_TEST=1` 真 WSL 拉取 hello-world + 重命名通过（20.07 秒）。新增 `registry_test.go`、`docker_mirror_speed_test.go` 与既有 Docker 测试全部通过；未对数百 MB 的 golang:1.28-rc 整镜像做完整下载验收，未加不输出即判死的看门狗（非 TTY docker pull 无字节进度）。

- Round 35 网络扫描（`docs/04` §4.84；规格 `docs/superpowers/specs/2026-12-24-netscan-design.md`；用户需求：局域网看哪些 IP 存活 + 对具体 IP 端口扫描，要求并发；确认用 ping、只要界面不做 CLI）：新增工具 `netscan`（第 35 个，「网络与开发」组，`DesktopOnly`，Web 只显示降级 Alert）。`internal/tools/netscan` 纯函数：`PlanTargets`（CIDR / 完整 IP 范围 / 末段范围 / 单 IP 混合，去重升序，上限 65536，IPv6 前缀拒绝展开）、`ParsePortSpec`（1–65535 去重排序，上限 65535）、`CommonPorts`（101 端口）、`ServiceName`、`LocalIPv4Addrs`、结果结构与 `FormatMS`；`internal/platform`：`PingSweep`（256 worker 池，实时 onHost / onProgress 回调，ctx 取消）与 `ScanPorts`（512 worker，`net.Dialer.DialContext`，Open / Closed(ECONNREFUSED) / Filtered 三态，只逐条回调 Open）。关键实测：① Windows 每目标起 ping.exe 在企业安全软件下退化到 5.6–10.5 秒（单次 ping 实际 1.06 秒，瓶颈是进程创建）→ 改 iphlpapi `IcmpSendEcho` 原生 ICMP（纯 syscall 无 cgo、无需管理员，Status==IP_SUCCESS 判定 + 直读 RTT，IPv6 回退系统 ping），/24 实测 **1.05 秒**；② 本机地址直接标记存活（Windows 防火墙默认拦 ICMP，否则「自己不在线」）；③ 成功判定看输出 `TTL=` / `time=` 不依赖退出码（中文系统「时间=3ms」可解析 RTT）；Linux `-W` 秒 / macOS `-W` 毫秒故放平台层。UI 四件套：两个独立单飞作业（存活卡实时列表按 IP 排序 + 行内「扫描端口」把 IP 带入端口卡并立即开始；端口卡留空 = 常用端口、开放端口行显示 `ip:port + 服务名 + RTT`、汇总「开放 x · 关闭 y · 过滤 z」）、复制按钮、取消、gen 丢弃过期回调、错误按语言重译；`Ctrl/Cmd+Enter` = 存活扫描。i18n `catalog_netscan.go` 中英全量 + `catalog_test` 前缀加 netscan；命令面板关键词含拼音。测试：netscan 脏输入全表、platform pingArgs / 中文输出解析 / 并发上限 / 取消 / 本机特判 / ECONNREFUSED 桩三态 / 真实回环（`TOL_NETSCAN_REAL_TEST=1` 门控）、UI 流程 / 取消 / 迟到回调 / 行联动 / 390×844 / 英文渲染；全量 `go test ./...`、`go vet`、`mygo vet`、六端交叉编译通过。本机行为记录：安全软件对测试二进制的端口扫描会丢已关闭端口的 RST（拒绝→Filtered），真实测试接受两种 not-open 分类、拒绝路径用桩确定性覆盖。

- Round 36 截图文字黑色背景修复（`docs/04` §4.85）：用户反馈截图写文字选红色时文字带黑色背景。根因是画布文字标注绘制先画一份偏移 1.5 DIP、60% 透明度的黑色文字副本当「阴影」，中文笔画密集时黑影露出右下边缘像黑色背景；而导出图像（`shotx.drawTextWithFace`）从来没有这层——预览 ≠ 导出。修复：删除画布阴影副本，画布与导出一致（纯选色字形、无任何背景）；白色文字在浅色截图上的可见性与导出行为一致（所见即所得）。`go test ./...` 全绿。

- Round 37 全站多智能体 UI/UX 审核与收尾（`docs/04` §4.86）：11 个只读子代理分页组审查 37 页在 zh/en、亮/暗、常规/compact、1440×900 与 390×844 下 8 变体无头渲染，主代理逐条复核并修到关闭，再由原子代理复审；修复 `fillToolbar` / `resultHeader` 手机与 960 窄桌面动作孤行（工作台栏头改顶部对齐）、桌面侧栏 compact 截断、单行超长 SVG 折叠、`hintParagraph` 提升 190+ 处说明对比度、自绘输入框占位符 / 导航灰字改用主题 `TextMuted`、Alert/Spinner/错误与段落式异步进度加入 `RoleStatus`/`RoleAlert`（ant 原生输入 placeholder 对比度问题已提上游 issue #17，不以项目内样式绕过）；GitHub Disclosure 与截图工具栏 / 极窄钉图 a11y、Web 加载页双语（localStorage `mygo:locale` 或浏览器语言）、JWT 验签语义与手机工具条、证书错误/暂停结果面板、JSON jq 模式同步、URL 参数手机整行、QR 原生位图 224 DIP 预览与保存状态、单位英文标签、颜色 / MD5 操作分组、无密码箱 TOL 备份首屏恢复与表单互斥、录制态 signal 刷新、MD5 取消等待回调、文本替换模式同步。新增 `ui/ux_audit_fixes_test.go` 等回归，全量无头重渲染与关键截图验收；剩余低优取舍为英文证书指纹按字符换行；上游 mygo-antdesign 原生输入 placeholder 对比度（issue #17）待修复，未在项目内以样式绕过。

## 2. 必须遵守的硬规则

### 2.1 技术栈固定（不要替换）

1. **版本线不能混**：只用 `github.com/lishuangquan1987/mygo-antdesign/v2/ant`（依赖 MyGo **v1.x**）。v1 线（`.../mygo-antdesign/ant`，依赖 MyGo v0.11.1）是 legacy，**禁止引入**，两条线不能进同一个二进制。
2. **不要引入** Wails / Electron / 前端框架 / `syscall/js` 手写桥 / cgo。UI 用 MyGo 的 `ui` 包 + `ant` 控件库；Web 端只通过 `mygo build -platform web` 产出。
3. **保持无 cgo**：所有依赖必须纯 Go，保证交叉编译出 Windows / macOS / Linux。
4. 不要 Fork 或修改 MyGo、mygo-antdesign 源码；它们是 go.mod 里的依赖。
5. **mygo-antdesign 组件问题先提上游 issue，不自行改样式绕过**：发现组件缺陷（布局、交互、对比度 / 无障碍、主题 token 等）时，先在 https://github.com/lishuangquan1987/mygo-antdesign/issues 查重并提交 issue，附**最小复现**、实际 / 期望结果与**版本信息**（go.mod 的模块版本 / 伪版本 commit、`mygo` 版本、Go 版本与 OS）。不要改依赖源码，也不要用项目内自写样式、复制替代控件等方式静默绕过；修复前把 issue 链接记入 `docs/04` 的已知限制，上游修复并升级后移除临时处置。确需临时兼容时必须先告知用户并关联该 issue。

### 2.2 MyGo v2 模型铁律（写错会静默失效）

v2 是**保留模式 + 信号**，不是 v1 的立即模式：

1. **视图只运行一次**。状态用 `ui.NewSignal(初值)` 创建，读 `sig.Peek()`、写 `sig.Set(v)`。
2. **主题只设一次**：启动时 `ant.Apply(ant.Light())`（或 `ant.Dark()`、`ant.WithDensity(ant.Compact)`）；运行时切换在事件回调里再调 `ant.Apply`。
3. **事件是回调**：`ant.OnClick(func() { ... })`、`ant.OnChange(...)`，不放位置参数。
4. **动态区域**：依赖信号变化的内容用 `ui.Show(func() bool, func() {...})`、`ui.For(...)`、`ui.Dynamic(func() {...})` 包住。
5. **禁止 v1 写法**：不要写 `func view(c *ui.Context)`、不要用 `&value` 指针绑定。控件签名是 `ant.TextInput(sig, ...)`、`ant.Button("文本", ant.Primary(), ant.OnClick(...))`。
6. 需要窗口服务时在视图或事件回调里调用 `ui.Current()`。

```go
func view() {
    input := ui.NewSignal("")
    ant.Apply(ant.Light())
    ui.Column().Style(s.Padding(16), s.Gap(8)).Children(func() {
        ant.TextInput(input, ant.Placeholder("粘贴要处理的内容"))
        ant.Button("格式化", ant.Primary(), ant.OnClick(func() {
            format(input.Peek())
        }))
    })
}
```

### 2.3 样式铁律（违反会导致主题切换失效）

1. **颜色只能来自主题**：用 `ui.Current().Theme()` 的字段或 `ant` 的 Token，禁止在业务/控件代码里写裸 `ui.Hex("#...")`。
2. **间距只能走主题度量**：`t.Space(n)` / `t.Rem(n)`，禁止裸像素字面量（1px 描边、焦点环例外）。
3. **多语言**：控件默认文案随 `ant.Locale` 切换；应用自身文案不得写死中文 / 英文，统一走 `internal/i18n`（见 2.8）。
4. 主题 / 密度切换必须同时检查亮暗两种状态下的对比度。

### 2.4 分层边界

```
cmd/tol/              入口：注册工具、开窗口
ui/                   视图层：只做展示与交互，不写解析逻辑
internal/registry/    工具元信息：ID / 名称 / 分类 / 参数 / 是否仅桌面
internal/tools/<id>/  纯函数实现：Run(in []byte, opts Opts) (out []byte, err error)
internal/platform/    平台差异，build tag 隔离（js && wasm 与 !js）
```

1. **`internal/tools` 不得 import `ui` / `ant` / `mygo`**，也不要用 `os/exec` 等平台 API；只吃 `[]byte` 吐 `[]byte` / 结构体，这样才能单测、被 CLI 复用、被 Web 端编译。
2. **解析逻辑只能在 `internal/tools`**；`ui/` 里不允许出现正则解析、编码转换之类的业务代码。
3. **新增工具 = 写一个包 + 注册一行**：不要在前端手写工具清单，界面由 `registry` 元信息生成。
4. **Web 端降级**：桌面专属能力（系统对话框、托盘、全局快捷键、本地文件路径）用 `//go:build js && wasm` / `//go:build !js` 分开，Web 上必须置灰并写明“需桌面端”，不允许出现点了没反应的按钮。

### 2.5 依赖与体积

- 标准库优先；新增第三方依赖前先确认：纯 Go、无 cgo、活跃维护、对 wasm 体积的影响可接受。
- 体积不再设 6 MiB 硬性上限：构建期仍用纯 Go Zopfli（`github.com/ralscha/zopfli-go`，仅工具依赖、不进 wasm）压缩 wasm 并打印 gzip 体积、生成带下载进度的加载页；新增重依赖前评估首屏加载耗时与冷启动体验。GBK 表仍使用 `internal/gbk` 自包含实现，不引 `golang.org/x/text` 以避免无谓膨胀；`tools/pages` 可选用 `-max-bytes` 做临时上限检查。
- 二维码生成直接用 `ant.QRCode`（ant 已内化实现），不要再引第三方二维码库。

### 2.6 文档一致性

- 文档里写的功能状态必须与代码一致，**不要把没做的写成已完成**。
- 改功能范围 / 技术选型，同步更新 `docs/02`、`docs/03`、`docs/04` 对应段落。
- 不用占位图片 URL（如 example.com）；没有真实资源就用文字说明。

### 2.7 体验红线（不落后于同类工具 + 入口清晰）

1. **每个功能的体验不得落后于同类工具**：开发 / 改动前先对标至少 2–3 个同类标杆（清单见 `docs/02` §2.7），默认体验不低于标杆最好一档；提交 / PR 写清对标对象与结论（持平 / 超越 / 故意取舍及理由），不允许“能跑但难用”就上线。
2. **通用体验底线**：空状态有示例、粘贴即用、结果一键复制有反馈、错误说人话带位置、大输入有提示不卡死、Web 降级写明原因。检查表见 `docs/04` §4.10。
3. **功能入口清晰**：侧栏分类导航 + 首页粘贴即识别 + `Ctrl/Cmd+K` 命令面板三层入口；一个能力只有一个主页面，不重复实现；规划中功能不放可用入口，Web 受限能力置灰不可点。
4. **Web 端适配手机浏览器**：宽度 < 900 DIP 切为单栏 + 顶部菜单导航，页面内边距收紧，输入框与按钮不并排挤在窄行；新增 / 修改页面后用手机视口（如 390×844）实测无横向溢出、菜单可滚动、输入可聚焦。
5. 新增 / 调整入口必须同步检查命令面板关键词（中文名、英文别名、拼音、常用动作词）能搜到，且不随界面语言变化而失效。

### 2.8 多语言（i18n）硬规则

1. **至少支持简体中文（`zh-Hans`）与 English（`en`）**：默认跟随系统 / 浏览器语言（无法识别时回退简体中文），界面顶部可一键切换并记住偏好；切换后立即生效、不丢当前输入。
2. **所有用户可见文案必须走 `internal/i18n`**：导航、工具名 / 简介、按钮、占位符、标签、空状态、提示、报错、密码强度、相对时间、状态反馈都不得在 `ui/`、`internal/tools`、`internal/registry` 里写死自然语言字面量。
3. **数据与界面分离**：JSON / diff / unified diff / 哈希 / 编码结果等数据输出保持原样，不随语言变化；给人看的说明文字用文案 key 或结构化值在 UI 层翻译。`internal/tools` 不要拼自然语言句子，返回 key / 枚举 / 结构化错误，由 `internal/i18n` 渲染。
4. **结构化文案，不做字符串拼接**：带变量的句子用占位符（如 `fmt.Sprintf` 风格参数）；数量 / 复数用对应语言的格式，不要把 `"共 " + n + " 条"` 拆开拼。
5. **同步框架语言**：切换应用语言时同时设置 `mygo.App.SetLocale` 与 `ant.Locale`，保证原生控件、日期选择器等默认文案一致。
6. **语言名称用该语言自身书写**（`简体中文`、`English`）；命令面板关键词支持跨语言命中（中文界面搜 `timestamp`、英文界面搜 `时间戳` / `base64 解码` 都能搜到）。
7. **新增文案必须补齐全部语言**：`internal/i18n` 的单测强制校验各语言 key 集合一致；缺 key 直接 CI 失败，运行期不得把裸 key 显示给用户。
8. **新增语言 = 加一份 catalog + 注册一行 + 过一致性测试与页面实测**；不要把语言判断散落到业务代码的 `if lang == ...` 分支里。
9. 排版与布局要按最长语言校验：英文文案通常更长，按钮 / 侧栏 / 表头不得截断或溢出（亮暗与中英四种组合都过一遍）。

## 3. 常用命令

```bash
go run ./cmd/tol                                       # 运行桌面窗口
go build -trimpath -ldflags "-s -w" -o bin/tol ./cmd/tol   # 构建桌面可执行文件
mygo build -platform linux/amd64 -version 0.2.1 -o dist/desktop   # 用 mygo 打包桌面安装包（deb/rpm/tar.gz，配置见 mygo.json）

mygo build -platform web -o dist ./cmd/tol             # 构建 Web 站点（产物 cmd/tol/dist/web）
go run ./tools/pages -dir cmd/tol/dist/web -version dev  # 压缩 wasm、生成加载页并打印体积（可选 -max-bytes）
mygo vet .                                             # MyGo 1.x 保留模式静态检查

go test -count=1 ./...                                 # 全部测试
go vet ./...                                           # 静态检查
gofmt -l .                                             # 输出必须为空
```

**测试时不得弹出 UIA Probe 窗口**：`internal/platform` 的原生 UI 探针测试会创建置顶、可见、抢焦点的窗口（`TOL UIA Probe Window` 等），运行 `go test ./...` 时不能在用户桌面上闪现这些框。相关测试（`TestUIAWindowsControlLevelDetection`、`TestUIAIndexesAreCorrect`、`TestWindowRectAtPointFallbackOnProbeWindow`、`TestWindowProbeSkipsOwnOverlayChild`、`TestWindowCloakedReadsDwmCloakAttribute`、`TestWindowProbeSkipsCloakedWindow`）已默认 Skip，只有显式设置 `TOL_ALLOW_VISIBLE_PROBE_TESTS=1` 才会创建窗口；普通测试不要设置该变量，也不要为了让它们跑起来删掉 `allowVisibleProbeWindows` 闸门。确需实机复验 UIA / 吸图时，先告知用户会短暂弹出探针窗口并取得同意，再显式 `TOL_ALLOW_VISIBLE_PROBE_TESTS=1 go test ./internal/platform -run '<单个用例>'`。

前置：Go 1.27.3+；`mygo` CLI 版本与 go.mod 一致：`go install github.com/egoist/mygo/cmd/mygo@v1.0.0-beta.13`。

## 4. 开发工作流

1. 在 `docs/04-feature-specs.md` 找到该工具的**验收标准**，按它写用例（脏输入优先：非法 JSON、多轮转义、超长文本、多时区）。
2. 先在 `internal/tools/<id>/` 实现纯函数 + 单测，`go test ./internal/tools/...` 通过。
3. 在 `internal/registry` 注册元信息（ID、名称、分类、参数、是否仅桌面）。
4. 接视图：在 `ui/` 下写工具页，只调用 `tools`，遵守 2.2 / 2.3。
5. 桌面端与 Web 端各点一遍（Web 上受限能力确认有降级提示）；大输入确认不卡死。
6. 复查改动 → 跑测试 → 提交 → 推送（见 5.1，强制）。新增 / 修改用户可见文案时，同步补齐 `zh-Hans` 与 `en` 翻译并切换语言实测两种界面。

**阶段内不做的事**：不要为“以后可能用到”提前加抽象层或接口；一个工具一个包，简单函数就够了。

## 5. 提交与推送（强制）

**每完成一个功能，就立即提交并尝试推送代码**：功能实现、自查与测试通过后，不要停在「本地已改好但没提交」的状态——按 5.1 复查、测试，然后 `git add` → `git commit` → `git push origin main`。推送失败先重试一次，仍失败时如实报告失败原因与本地提交哈希；不要把多个无关功能攒成一次提交。

### 5.1 每次改完代码：先复查、再测试、没问题就提交推送

改完代码（包括只改文档）后，按下面四步走完，**不允许停在“改完但没提交”的状态**：

1. **自己复查改动的代码**：用 `git diff`（未提交时）或 `git show`（已提交时）逐行看一遍本次改动，重点检查：
   - 逻辑是否正确、边界情况（空输入 / 非法输入 / 超长输入）是否处理；
   - 是否符合 2.1–2.7 的红线：无 cgo、无 v1 写法、颜色 / 间距走主题、`internal/tools` 不 import UI、视图在动态区域内正确读信号；
   - 是否带入无关改动、临时文件、调试输出或构建产物；
   - 文档 / 注释 / 提交说明是否与代码一致（没做的不写已完成）。
2. **跑测试与检查**：按改动范围至少跑 `gofmt -l .`、`go vet ./...`、`go test ./...`；涉及 UI 加跑 `mygo vet .`；涉及 Web 构建或依赖时再跑一次 `mygo build -platform web -o dist ./cmd/tol` 与 `tools/pages` 体积校验。失败就修到全绿，**不要带病提交**。测试期间不得弹出可见的 UIA Probe 窗口（见第 3 节）：不要设置 `TOL_ALLOW_VISIBLE_PROBE_TESTS`，除非用户明确同意后做单次实机复验。
3. **没问题就提交并推送**：复查与测试通过后立刻提交（一个任务一个提交）并 `git push origin main`；推送失败先重试一次，仍失败如实报告，**不要声称已推送成功**。
4. **修了再测再推**：复查或测试发现问题时，先修复，再回到第 1 步重新复查、跑测试，确认没问题后再提交推送。

### 5.2 提交规范

- 一个任务一个提交，不要把无关改动堆进一次提交；提交前 `git status` 确认没有临时文件、大产物（`dist/`、`bin/` 不入库）。
- 提交信息：`<type>: <中文描述>`，type 取 `feat` / `fix` / `docs` / `test` / `refactor` / `chore`。
  - 示例：`docs: 初始化设计文档与 AGENTS.md`、`feat(tools): 实现 JSON 格式化与行列级报错`
- 提交前必须通过：`gofmt -l .` 为空、`go vet ./...`、`go test ./...`；涉及 UI 时加跑 `mygo vet .`。
- 提交后立即 `git push origin main`；推送失败先重试一次，仍失败就如实报告，**不要声称已推送成功**。

## 6. 不要做的事

- 不要引入 cgo、Wails、Electron、前端框架、`syscall/js` 桥。
- 不要用 v1 立即模式写法（`func(c *ui.Context)`、`&value` 绑定）或引入 v1 模块。
- 不要写死颜色 / 间距；不要在 `ui/` 里写解析逻辑。
- 不要在界面或工具代码里硬编码中文 / 英文文案，不要只加一种语言的文案。
- 不要在 `internal/tools` 里 import UI 包或用平台 API。
- 不要在 Web 上留着“点了没反应”的桌面专属按钮。
- 不要为了凑功能数量而降低单个工具的深度：达不到 `docs/04` 验收的功能不上首屏。
- 不要未复查、未自测就提交；不要改完代码停在本地不提交、不推送。

## 7. 关键文档索引

| 文件 | 用途 |
| --- | --- |
| `docs/01-background.md` | 背景与痛点：为什么做这个工具 |
| `docs/02-product.md` | 定位、取舍原则（四象限 + 三问）、功能地图、首批 10 个工具、体验原则 |
| `docs/03-architecture.md` | 技术选型、v2 心智模型、分层架构、平台差异、构建分发、体积预算 |
| `docs/04-feature-specs.md` | 每个核心工具的深度规格与验收标准 |
| `docs/05-roadmap.md` | M1–M3 里程碑与 DoD |
| `docs/update.md` | 自动更新：MyGo updater 接入、GitHub 镜像更新源、签名密钥与 Release 自动上传 |
| `README.md` | 项目介绍与文档入口 |
