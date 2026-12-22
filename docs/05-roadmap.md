# 05 里程碑

> 顺序原则：先把“数据通路”打通（core + 一个工具 + 两端能跑），再堆工具数量。每完成一个里程碑都要有可下载的产物和可打开的 Pages。

## M0 设计定稿（当前）

- [x] 调研结论、产品范围、技术选型、功能规格、工程规范落到本仓库
- [x] GitHub 仓库创建（`lishuangquan1987/tol`）

## M1 骨架 + 6 个核心工具（1–2 周）

**目标**：桌面窗口 + wasm 站点都能跑，粘贴即识别可用。

- [x] 初始化 `go.mod`（Go 1.27.3+、MyGo v1.0.0-beta.13、mygo-antdesign/v2），`cmd/tol` 最小窗口
- [x] `internal/registry` 工具元信息 + `internal/tools` 接口约定
- [x] 工具：JSON 工作台（格式化 / 校验 / jq / Go 结构体 / TS 接口）、转义 / 去转义（含多轮）、时间戳（含雪花 ID / ObjectId）、哈希 / 密码 / UUID、正则、文本 diff
- [x] 粘贴即识别（4.0）+ 一个输入多结果并列
- [x] `mygo build -platform web` 跑通，Pages 部署一次（已上线 <https://lishuangquan1987.github.io/tol/>）
- [x] 单测覆盖：每个工具的脏输入用例（非法输入、超长、多轮转义、多时区）

> 同步落地：`.github/workflows/ci.yml`（gofmt / go vet / mygo vet / go test / 三端交叉编译 / Web 体积门禁）、`.github/workflows/release.yml`（Release 自动打包 6 个桌面目标上传附件 + 部署 Pages）。

**验收**：50 MB JSON 不崩；坏 JSON 报行列；粘贴识别直达结果；Pages 可打开。

## M2 UI 完整化 + 首批安装包（2–3 周）

- [x] 侧栏分类 + 命令面板搜索（`Ctrl/Cmd+K`，跨语言关键词）+ 历史记录（最近 100 条，可清空；桌面端写用户偏好、Web 端写 localStorage，跨会话保留）
- [x] 主题：亮 / 暗切换、密度切换（用 `ant.Apply`）
- [x] 多语言（i18n）：`internal/i18n` 接入，简体中文 + English，默认跟随系统语言、顶栏切换并记住偏好；全部用户可见文案与报错走 catalog，命令面板跨语言关键词（见 `docs/02` §2.8、`docs/03` §3.7、`docs/04` §4.11）
- [x] 工具补充（v0.1.0 已落地）：二维码生成（实时预览 + SVG 源码）、JWT 解析与 HS256 验签、URL 解析、CIDR 子网计算、JSON ↔ YAML / CSV / SQL 互转、命名风格转换
- [x] 工具补充：二维码反向解码 / 嵌入 Logo / 模板 / 批量 ZIP、JSON ↔ XML / INI / `.env` 互转、流式 JSON 与 NDJSON 处理
- [x] 工具补充（v0.1.0 后）：JWT 签发与 HS256 / RS256 / ES256 验签、一键生成密钥对（HS256 共享密钥 / RSA 2048 / EC P-256 PEM）
- [x] 桌面专属：文件拖拽（窗口拖入文本/图片）、系统剪贴板（文本与图片）、全局快捷键（截图热键 `CmdOrCtrl+Shift+A`）
- [x] 发布 v0.1.0：Release 工作流（Windows / macOS / Linux 安装包）+ Pages 自动部署（<https://github.com/lishuangquan1987/tol/releases/tag/v0.1.0>，在线 Web 自动更新为 `0.1.0`）
- [x] CI 门禁：gofmt / go vet / mygo vet / go test / web 产物大小检查（M1 已随 `.github/workflows/ci.yml` 落地）

**验收**：首包 gzip ≤ 6 MB；启动 < 1 s；三段平台包都能下载运行。

## M3 流水线与深度能力（2–4 周）

- [x] 流水线 recipe：步骤编排（18 种操作：JSON 格式化 / 压缩 / jq、Base64、Gzip、URL、HTML 实体、Hex、文本整理）、每步中间结果可见、失败停在原地、导出 / 导入分享串、桌面端自动记住最近配方
- [x] 流水线增强：Web 端浏览器本地存储持久化（localStorage）、内置配方模板、URL 参数 `?recipe=` 直达分享
- [x] mock 假数据、GBK 乱码修复、`.env` 解析、compose 互转、图片压缩 / favicon
- [x] CLI 子命令（复用 `internal/tools`）：`tol json -i a.json`
- [x] 历史记录跨会话持久化（桌面写用户配置，Web 写 `localStorage`）
- [x] 桌面截图（微信式，桌面专属）：全局热键 → 冻结整屏 → 无边框置顶覆盖层框选 → 标注（矩形/椭圆/箭头/画笔/马赛克/文字/序号）→ 撤销/重做 → 复制/保存；按平台捕获（Windows PowerShell/GDI、macOS `screencapture`、Linux `import`/`scrot`/Wayland `grim` 或降级提示），细节与已知限制见 `docs/04` 4.9
- [x] 性能打磨：流式 JSON/NDJSON、diff 超时与内存保护（超限回退整段替换并提示）
- [x] Homebrew tap / Scoop bucket：`tools/packaging` 按 SHA256SUMS 自动渲染 Formula / Manifest，发布流水线自动生成并可选推送
- [x] 发布 v0.2.0：Release 工作流产出 6 个桌面安装包、`SHA256SUMS`、`tol.rb` 与 `tol.json`，Pages 自动更新为 `0.2.0`（<https://github.com/lishuangquan1987/tol/releases/tag/v0.2.0>）

**验收**：6 条验收标准（docs/04）全部通过；发布 v0.2.0。

## M4 全面测试与日常功能增强（已完成）

- [x] 全工具测试与修复：JSON 流式控制字符转义、IPv6 `/128` `/127` 范围、纯时间补日期、cron `a/n` 步长与不可能表达式上限、密码熵计算、二维码 Logo alpha 合成、Compose 多行命令与选项保留、Base64 data URI / GBK 自动识别、diff 超时保护等
- [x] 多行输入框点击任意位置聚焦（`textArea` 辅助）、切换页面滚动回顶、桌面侧栏可滚动、历史记录「重新打开」恢复输入、主题 / 密度偏好持久化
- [x] 现有工具增强：diff 忽略空白 / 大小写 + 词级视图；转义新增 URL component/form、Base64 URL-safe、Hex / Base32、GBK Hex/Base64；正则 10 个预设 + Go / JS / Python 代码生成；时间新增雪花 ID 生成与日期计算；图片与二维码 Web 端文件选择 / 剪贴板 / 下载可用 + 示例图 + 颜色校验与色块；JWT 无 exp 状态
- [x] 新增日常工具：单位换算（长度 / 重量 / 温度 / 数据存储 / 时间 / 面积）、颜色转换（HEX / RGB / HSL / HSV + 实时色块 + 随机色）
- [x] 浏览器实测（390×844 手机与 1280×800 桌面）：全部页面布局、输入、结果、复制 / 下载与导航；Web wasm gzip 5.78 MB ≤ 6 MiB 门禁

**验收**：`gofmt` / `go vet` / `mygo vet` / `go test ./...` / 六端交叉编译全绿；18 个工具入口均可用。

## M5 mygo 安装包分发（已完成）

- [x] 根目录新增 `mygo.json` 与 `assets/icon.png`，应用名 / identifier / 图标 / Linux 桌面条目与包元数据 / macOS 打包格式集中配置
- [x] 发布流水线改用 `mygo build`：Linux 产出 `tar.gz` / `.deb` / `.rpm`；Windows 用 NSIS 产出 `tol-setup-<ver>-<arch>.exe` 与便携版 `zip`；macOS 在 `macos-latest` 产出通用 `dmg` / `pkg`，并保留 Homebrew 用的 `darwin` 命令行归档
- [x] `checksums` 覆盖全部安装包附件；`tools/packaging`（Homebrew Formula / Scoop Manifest）与附件命名保持兼容
- [x] README / docs / packaging 说明同步

**验收**：Release 附件包含各平台安装包（dmg / pkg / setup.exe / deb / rpm）与便携归档，`SHA256SUMS` 校验通过。

## M6 补齐全部“尚未实现”项（已完成）

- [x] JSON：转义非 ASCII 输出开关（UTF-16 代理对，流式 / 压缩 / NDJSON 一致）；JSON → TOML、JSON ↔ query string；按路径结构 diff；JSON Schema 校验（常用关键字 + 组合关键字 + 本地 `$defs` `$ref`，错误按路径本地化）
- [x] 转义 / 编码：URL query 参数表格化编辑与重拼（保留 fragment / 方括号键名 / `+` 空格）；图片转 Data URI（桌面与 Web 文件选择）
- [x] 时间：多时区并列（UTC + 本地 + 自选，14 个内嵌时区，约 60 KB，不引入全量时区库）
- [x] 正则：PCRE 兼容模式（`dlclark/regexp2`：前后瞻 / 反向引用 / 命名分组，2 s 超时保护，切换后自动重跑）
- [x] 桌面截图：按光标显示器抓取与定位（负坐标 / 非整数缩放 1:1 物理像素对齐）；选区拖动（移动工具）、方向键微调（Shift 10px）、Shift 等比、尺寸标签与十字辅助线；马赛克实时像素化且强度随线宽可调；序号数字与中文文字标注（画布 + 导出使用系统字体，缺字体回退点阵）；贴到 TOL 窗口；记住上次保存目录
- [x] 门禁：单测覆盖新增功能与截图交互 / 平台裁剪；六端交叉编译、`mygo vet`、`go test ./...` 全绿；Web wasm gzip 5.98 MB ≤ 6 MiB（余量约 26 KB，M7 调整后见下）

## M7 桌面设置与托盘（已完成）

- [x] 新增“设置”页（侧栏底部常驻入口 + 命令面板可搜索，Web 端提示仅桌面端可用）
- [x] 截图全局快捷键可录制 / 清除 / 恢复默认（默认 `CmdOrCtrl+Shift+A`）；新增唤醒 TOL 快捷键（默认 `Alt+Shift+T`，后台 / 托盘时恢复并聚焦主窗口）；录制期间暂停全局快捷键，冲突 / 被占用给出提示，偏好持久化
- [x] 系统托盘：`mygo.NewTray` 运行时生成图标；左键显示主窗口，右键菜单（显示主窗口 / 立即截图 / 退出 TOL）；关闭窗口与最小化窗口分别可开关隐藏到托盘；macOS Dock / 应用重新激活恢复窗口；托盘不可用时自动退回正常关闭
- [x] 引入 MyGo 自带 `locales/zh-Hans`，原生快捷键录制器与对话框跟随中文
- [x] 单测覆盖默认快捷键解析与 Accelerator 往返、托盘图标像素、关闭到托盘判定；Xvfb 虚拟显示器实测设置页布局、清除 / 恢复默认持久化、全局截图快捷键触发覆盖层、唤醒快捷键恢复隐藏窗口
- [x] Web wasm gzip 5.99 MB ≤ 6 MiB（余量约 12 KB）；文档同步并发布 v0.2.3

## M8 截图可用性修复（已完成）

- [x] 修复覆盖层工具栏在浅色主题下文字不可见、输入框撑满整行挤掉按钮的问题：改为跟随主题的两行紧凑工具栏，选中工具 / 颜色 / 线宽实时高亮；底部独立提示条
- [x] 框选拖动过程中实时显示选框与物理像素尺寸（此前松开后才出现），松开出现四角 / 四边缩放手柄，支持拖拽缩放与最小尺寸保护
- [x] 触发截图前隐藏自身主窗口、关闭后恢复，截图中不再包含 TOL 窗口；覆盖层改用无边框定位窗口代替 `FullScreen`，避开 macOS 原生全屏动画 / 独立 Space 与 Linux 多屏错位；为菜单栏 / 任务栏预留区域
- [x] Windows 改用纯 Go GDI BitBlt 原生抓屏（无需 PowerShell，无黑框闪烁与启动延迟，混合 DPI 下按光标显示器物理像素抓取）；macOS 增加屏幕录制权限预检与可操作提示；Linux 增加 maim / spectacle / xfce4-screenshooter 后端
- [x] 修复预览与导出线宽 / 箭头大小在 HiDPI 下不一致；保存对话框挂到覆盖层为父窗口、默认文件名带时间戳并继续记住目录
- [x] 单测补充选区缩放 / 文字标注交互；Xvfb 实测工具栏可见性、拖动实时选框、缩放、文字标注、贴到窗口、复制 PNG 到系统剪贴板（校验尺寸与像素）、热键触发与 Esc/Ctrl+C 键盘焦点、截屏不含主窗口；Web wasm gzip 5.99 MB ≤ 6 MiB；文档同步并发布 v0.2.4

## M9 参考微信截图增强（已完成）

- [x] 放大镜取色：未框选时覆盖层立即在光标处显示十字线与 9×9 像素放大镜（坐标 / HEX / RGB，右下越界自动翻转），按 `C` 复制 `#RRGGBB` 并提示；拖动框选 / 已选区时自动让位
- [x] 工具栏跟随选区：图标按钮 + 悬停提示（`ant.Tooltip`），优先贴选区下方居中、空间不足放上方、上下都不够停靠底部；未框选与拖动选区期间隐藏；文字输入框仅在文字工具选中时出现，放置后清空；新增 `Ctrl+Y` 重做、序号撤销后不重号
- [x] 微信式退出：覆盖层右键任意位置、或未框选时单击（未拖动）直接退出；Esc / 双击 / Enter 行为保持
- [x] 钉图浮窗：`ui/shot_pin.go` 打开置顶无边框小窗显示带标注截图，位置对齐原选区、HiDPI 按缩放换算 DIP、超大图等比限制在桌面 90%；拖动移动、双击 / 右键 / Esc / ✕ 关闭，⧉ 复制、⇩ 保存并记住目录
- [x] 单测补充工具栏上下 / 停靠 / HiDPI 布局、放大镜取色与翻转、序号不重号、无选区单击退出、钉图尺寸换算；Xvfb 实测放大镜与颜色复制（剪贴板校验 `#336699`）、工具栏贴选区下方 / 上方、文字工具输入与放置、复制 PNG（校验尺寸与像素）、钉图窗口（位置 / 拖动 / 复制 / 双击关闭）、右键与单击退出、Esc 恢复主窗、悬停提示
- [x] 文档同步；Web wasm gzip 5.99 MB ≤ 6 MiB（6,278,402 字节）；发布 v0.3.0

## M10 桌面布局优化（已完成）

- [x] 公共布局原语：`inlineFieldRow` 输入列 `MinWidth(0)` 占满剩余宽度；新增 `fieldStyle`（桌面 `Grow(1)` / 移动端 `Fill`）；桌面内容内边距 24 DIP 与顶栏对齐
- [x] 修复窄输入框：设置页快捷键录制器满宽（标签左列 + 录制器右列）、Mock 四字段平分整行、哈希密码长度输入满宽、二维码前景 / 背景色左右平分且模板下拉满宽、Recipe 步骤下拉与参数框平分整行
- [x] 重排页面：JSON 工作台选项行 / 操作行分离并卡片化比较区；转义页按钮三行分组；文本对比桌面端工具栏合并一行；JWT 增加令牌 / 密钥标签并收紧行高；首页历史记录预览撑满、按钮靠右
- [x] 导航：桌面侧栏文字左对齐、分组标题间距、导航区滚动；移动端保持大按钮与堆叠布局（命名页下拉满宽）
- [x] 验证：1600×1000 与 1200×840 桌面窗口逐页截图核对；390×844 手机视口 Web wasm 验证 6 个关键页面无溢出；`gofmt` / `go vet` / `go test` / `mygo vet` / 六端交叉编译通过；发布 v0.3.1

## M11 体验细节优化（已完成）

- [x] 截图文字标注改为画布就地输入框（`mgo.Dynamic` + 原生 `mgo.TextInput` `.AutoFocus()`），点画布即可直接打字，✓ / ✕ 按钮提交与取消，位置按 `shotTextEditorPos` 夹在屏幕内，尺寸走主题
- [x] 草稿保护：再次点击落字后再移动输入框；切工具 / 改颜色线宽 / 撤销 / 复制 / 保存 / 贴到窗口 / 钉图前自动落字，落字坐标整数对齐；重做在保留草稿的同时恢复已撤销标注
- [x] 标注线条改 `Painter.StrokePolyline`（椭圆 48 点闭合、箭头箭杆 + 折线箭尖、画笔整段），删除逐段 `strokeSeg`
- [x] 历史记录 `Preview` 为首行摘要（截断 80 rune），`Text` 保留完整多行输入（上限 4096 rune）供“重新打开”恢复
- [x] 所有结果复制按钮统一 `App.copyText`，成功后顶部 toast “已复制 / Copied”（1.5 秒）；删除 Windows 抓屏遗留的无用 `GetDIBits` 引用
- [x] 补齐空状态与结果复制：首页“多视角”每个结果块增加独立复制按钮（复制完整内容 + “已复制”提示）；首页与 URL/CIDR 页增加“填入示例”按钮（填入后自动识别 / 计算）；Web `StoreSet` 捕获 localStorage 配额或隐私模式异常并返回错误
- [x] 验证：单测覆盖就地输入框重开落字 / 切工具落字 / 位置夹取 / 历史截断；Xvfb 实测文字输入自动聚焦、未回车草稿在复制 / Esc 取消 / 重开时的行为、复制“已复制”提示、剪贴板 PNG 校验、首页多视角复制按钮与 URL/CIDR 示例按钮；Web wasm gzip 6,289,603 字节（约 6.00 MB）≤ 6 MiB；六端交叉编译通过；文档同步、`mygo.json` 版本升至 v0.3.2

## M12 解除 wasm 体积上限并扩展生成 / 解析工具（已完成）

- [x] 解除 wasm 6 MiB 硬性上限：移除 CI / Release 的 `-max-bytes 6291456` 门禁，`tools/pages` 仍用 Zopfli 压缩并输出 gzip 体积（保留可选 `-max-bytes` 手动限制）；同步 `AGENTS.md`、`README.md`、`docs/02`、`docs/03`、`docs/04` 描述
- [x] 新工具 ID 生成（`internal/tools/idgen`）：UUID v7（RFC 9562 时间戳 / 版本 / 变体）、ULID（26 位 Crockford Base32 时间有序）、NanoID（默认 21 位 URL 安全字母表、拒绝采样、长度 1–128）；批量 1–100，参数改动即时刷新；单测覆盖格式、时间戳、唯一性与非法参数 / 随机源不足
- [x] 新工具条形码（`internal/tools/barcodex`）：Code 128 自动 B/C 切换 + mod 103 校验，EAN-13 校验位自动补齐 / 校验与首位 L/G 排列；SVG 源码复制 + PNG 预览（可放大）+ 保存 PNG / SVG；单测覆盖图案表、编码公式、错误输入与 SVG / PNG 尺寸像素
- [x] 新工具证书解析（`internal/tools/certx`）：PEM 证书链（忽略私钥块、兼容 DER），展示主题 / 颁发者 / 序列号 / 有效期状态 / SAN / 公钥与签名算法 / CA / 自签名 / SHA-1 与 SHA-256 指纹；内置 2124 年到期 ECDSA 示例证书；单测覆盖字段、链、错误与状态边界，新增 `ui/cert_test.go` 验证双语报告
- [x] 接入：注册表新增 3 个工具（共 21 个入口，分组：ID / 条形码在“哈希与生成”，证书在“开发与运维”）、命令面板中英文关键词、历史记录重新打开、语言切换重算、桌面与移动端布局、中英文文案与错误 key 全部补齐
- [x] 验证：`gofmt -l .` 为空、`go vet ./...`、`go test ./...`、`mygo vet .` 全绿；六端交叉编译通过；Web wasm gzip 6,333,790 字节（约 6.04 MB，已解除 6 MiB 上限）；Xvfb 桌面实测（ID 生成切换 NanoID 自动刷新、条形码 Code 128 示例预览、EAN-13 校验报错与自动补位、证书示例解析、中英文切换）与 Playwright 390×844 手机视口实测三页单栏无溢出（scrollWidth=390）且示例按钮可用；文档同步、`mygo.json` 版本升至 v0.3.3

## M13 易用性体验优化（已完成）

- [x] 对标同类产品：it-tools（收藏 / 最近使用 / 首页入口）、DevToys（Smart Detection / 清空 / 键盘直达）、CyberChef（收藏 / 最近配方）、uTools / Raycast（最近使用置前、命令面板动作），取舍记录于 `docs/04` §4.13
- [x] 收藏与最近使用：侧栏工具行 ☆ / ★ 一键收藏（tooltip + aria-label + 顶部轻提示，最多 12 个，满额时提示先取消、不静默挤掉已有收藏），“收藏”“最近使用”分组置顶；自动记录最近打开的 6 个工具（排除首页 / 设置）；桌面偏好与 Web localStorage（`fav_tools.v1` / `recent_tools.v1`）跨会话保存
- [x] 首页快捷入口：输入为空时显示收藏 / 最近使用（首次使用展示常用推荐 6 项，最近行排除已收藏工具不重复），输入内容自动隐藏让位结果
- [x] 命令面板增强：收藏（★ 前缀）→ 最近使用（“最近使用”前缀）→ 其余工具动态排序；工具页提供收藏 / 取消收藏当前工具与执行主操作条目（带快捷键提示）
- [x] 一键清空：`App.clearButton` 统一清空输入、结果、错误与页面附属状态，覆盖首页、JSON、转义、转换、命名、Recipe、二维码、JWT、时间、哈希、条形码、正则、diff、Compose、颜色、单位、URL/CIDR
- [x] 主操作快捷键：`Ctrl/Cmd+Enter` 执行当前页主操作（空文本输入跳过不报错，命令面板打开时不触发），页面按钮与快捷键行为一致
- [x] 侧栏细节：导航内容右侧留 8 DIP 避开浮在内容上的 ScrollView 滚动条，星标可正常点击
- [x] 验证：新增 `ui/favorites_test.go`；`gofmt -l .` 为空、`go vet ./...`、`go test -count=1 ./...`、`mygo vet .` 全绿；六端交叉编译通过；Xvfb 1600×1000 实测收藏 / 取消 / 快捷入口 / 命令面板 / Ctrl+Enter 格式化 / 清空；Playwright 390×844 手机视口实测单栏无溢出（scrollWidth=390）、星标不压滚动条、localStorage 刷新保留；Web wasm gzip 6,357,613 字节（约 6.06 MB）；文档同步、`mygo.json` 版本升至 v0.3.4

## M14 功能补全与工具深链接（已完成）

- [x] 对标：DevToys（文本分析、去重排序、全半角、进制转换、AES/HMAC）、it-tools（Text tools、Integer base converter、HMAC/AES、独立工具 URL）、CyberChef 与在线工具站，取舍记录于 `docs/04` §4.14
- [x] 文本处理工具（`internal/tools/textx` + `ui/text.go`）：实时统计（字符 / 不含空白 / 字节 / 行 / 非空行 / 单词 / 汉字 / 阅读秒数）；行处理（去空行、去重、忽略大小写去重、升序 / 降序 / 按长度排序、反转行序）；空白与符号（去首尾空白、去行尾空格、合并空白、去 BOM、全角 ↔ 半角）；大小写与换行（大写 / 小写 / 标题格式 / 反转文本 / CRLF ↔ LF）；查找替换（忽略大小写、`$` 字面量）；结果可复制 / 回填为输入继续处理，支持历史恢复；首页纯文本识别新增“文本处理”动作
- [x] 进制转换工具（`internal/tools/basex` + `ui/base.go`）：任意 2–36 进制大整数（`math/big`，最多 4096 位）实时并列输出二 / 八 / 十 / 十六 / 三十六进制；自动识别 `0x`/`0b`/`0o` 前缀，支持负数、空格与下划线分隔；错误定位到非法字符位置
- [x] 加密工具（`internal/tools/cryptox` + `ui/crypto.go`）：HMAC-SHA-256/512/1/MD5 实时输出 HEX 与 Base64；AES-256-GCM（SHA-256 派生口令、随机 nonce、认证标签）加解密与“生成随机口令”；`Ctrl/Cmd+Enter` 执行加密主操作；全部本地完成，不写入历史
- [x] Web 工具深链接：导航同步 `?tool=<id>`（`history.replaceState`，保留其它参数与 hash）；启动读取合法工具 ID 并记录最近使用，未知 ID 回退首页；合法 `?recipe=` 分享串自动打开流水线 Recipe 页；桌面端 URL 接口为空操作
- [x] 接入与文档：注册表新增 3 个工具（共 24 个入口，分组：进制转换在“格式化”，文本处理在“文本”，加密工具在“哈希与生成”）、命令面板中英文关键词与主操作、清空按钮、移动端堆叠布局与 i18n 文案全部补齐；同步 README / AGENTS / docs 并把 `mygo.json` 升至 v0.4.0
- [x] 验证：`textx` / `basex` / `cryptox` / `detect` / `favorites` 单测补齐；`gofmt -l .` 为空、`go vet ./...`、`go test -count=1 ./...`、`mygo vet .` 全绿，六端交叉编译通过；Playwright Web 实测深链接、刷新保持、Recipe 分享链接、进制 / 文本 / HMAC / AES 交互与 390×844 手机视口无溢出；Xvfb 桌面实测新工具入口、命令面板与页面布局；Web wasm gzip 约 6.11 MB

## M15 代码审查修复（已完成）

- [x] 安全与隐私：JWT 验签显式期望算法 + 拒绝 PEM 作 HMAC 密钥 + 页面验签算法下拉；JWT 不写入历史并在启动时清理旧明文令牌；发布流水线最小权限、Actions 固定 SHA、tap / bucket 推送改用临时 `GIT_ASKPASS`
- [x] 数据正确性：JSON 转换拒绝尾随内容并保留大数 / 高精度小数；JSON Schema 精确数字比较、无截断去重、布尔子 schema 与结构对比；GBK 自动解码不误伤 ASCII；未知命名风格报错；图片输出扩展名按实际格式；GIF 解码注册；点阵字体非 ASCII 回退 `?`
- [x] 资源边界：diff 有效带 trace + 32 MiB 预算 + 输入预检并复用受保护差异；正则 10,000 匹配上限与截断提示；Recipe 32 步 / 4 KiB 参数 / 512 KiB 分享串 / 32 MiB 解压上限与 O(n log n) 排序；抓屏外部命令 8 秒超时并恢复主窗口；Web 文件选择 64 MiB 上限与 cancel 清理
- [x] CLI 与平台：布尔开关不吞位置参数、负数取值、数值参数非法 / 缺值 / 越界报错；平台哨兵错误与存储 / 剪贴板 / 抓屏错误中英文 key 本地化
- [x] 回归测试与验证：新增 `ui/review_fix_test.go`、`internal/cli/cli_test.go`、`internal/platform` 超时与本地化测试、`internal/tools/shotx/font_test.go` 及各工具回归测试；`gofmt -l .` 为空、`go vet ./...`、`go test -count=1 ./...`、`mygo vet .` 全绿；六端交叉编译通过；Playwright 实测 JWT 页布局、历史明文清理，CLI 实测 favicon 开关 / 非法参数 / 负 seed / diff；Web wasm gzip 6,430,408 字节（约 6.13 MB）；文档与 `mygo.json`（0.4.1）同步

## M16 逐功能体验对标（进行中）

**目标**：按 `docs/02` §2.7 逐个功能对标 2–3 个同类标杆并补齐差距，用实际页面截图和测试验收，不用「能跑」代替「好用」。调研来源、对比结论与范围外取舍写入 `docs/04`。

- [x] 正则工作台对标 regex101 / DevToys（RegExr 当日维护不可用）：实时高亮、当前匹配导航、捕获组表格、i / m / s 标志与代码生成同步、复制当前 / 捕获组 / 全部、预设带示例立即执行、大输入截断与零宽提示；证据见 `docs/04` §4.16
- [x] JSON 工作台对标 JSON Editor Online / json.cn / DevToys：220 ms 防抖自动执行当前操作、选项即时刷新、256 KiB 暂停保护、jq 输入自动执行、错误行片段与 `^` 上下文、格式化结果回填、首页识别直达即出结果、主结果上移且移动端首屏可见；证据见 `docs/04` §4.17
- [x] 时间工作台对标 Epoch Converter / Time.is：主输入 / 雪花 / cron / 日期 / 时区选择 200 ms 防抖自动刷新，256 KiB 暂停保护；7 行逐格式一键复制（秒 / 毫秒 / 微秒 / 纳秒 / UTC / 本地 / ISO 8601）；纳秒大整数、多时区联动、清空取消定时、语言切换补齐多时区 / 日期刷新；证据见 `docs/04` §4.18
- [x] 文本对比对标 Diffchecker / VS Code Diff / Beyond Compare：220 ms 自动比较（合计 >256 KiB 暂停并提示）、选项 / 样例 / 交换即时刷新；桌面双栏 / 移动单列逐行着色，删除浅红 / 新增浅绿 / 行内词级深色块 / 两侧原行号 / 空位占位；旧词级标记文本仅在着色预览省略时作为兜底，行级与 unified 仍可复制；独立输入 aria 标签；证据见 `docs/04` §4.19
- [x] 转义与编解码对标 CyberChef（Auto Bake / Magic）/ IT-Tools / DevToys（Smart Detection）：纯工具层 `SmartDecodeCandidates` 对转义、URL、Hex、Base64（含 data URI）、Base32、HTML 实体给出可打印候选；卡片可一键采用 / 直接复制且与已采用操作去重；180 ms 自动重跑上次操作、256 KiB 暂停；URL 参数表输入自动解析并保持焦点与手工编辑联动；证据见 `docs/04` §4.20
- [x] 哈希 / 密码对标 1Password Password Generator / DevToys / CyberChef（Auto Bake）：哈希输入 220 ms 自动计算、256 KiB 暂停、全部摘要复制；首次进入自动生成默认密码，长度 / 字符集改动 180 ms 自动重生成，4 段主题色强度条；密码区前移；切换语言取消待执行重生成且不替换密码；深链接 / 首页识别直达立即出结果；证据见 `docs/04` §4.21
- [x] URL / CIDR 对标 Browserling URL Parser / CIDR.xyz / IT-Tools：输入 180 ms 自动解析与 256 KiB 暂停；URL 字段表逐项复制、解码后的 query 键值独立复制、复制全部文本；CIDR 字段表逐项复制、IPv4/IPv6 与包含检查；首页识别 openWith 立即解析；证据见 `docs/04` §4.22
- [x] 格式转换对标 JSON Formatter JSON to YAML / ConvertJson.com / DevToys：输入 220 ms 自动按上次方向重算，合法 JSON 默认 JSON→YAML，>256 KiB 暂停；14 个方向按钮分组与当前方向主色高亮；结果上移、复制结果 + 应用到输入；示例立即转换、openWith 合法 JSON 立即出结果；证据见 `docs/04` §4.23
- [x] 文本处理对标 WordCounter / Character Count Online / DevToys 文本分析器：实时统计改为 8 个指标小卡（桌面 4×2、手机 2×4）；19 个操作与查找替换输入变化 180 ms 自动按上次操作重算，>256 KiB 暂停，自动不写历史；当前操作主色高亮；结果上移，复制结果 / 用作输入，回填后复位当前操作；证据见 `docs/04` §4.24
- [x] JWT 对标 jwt.io Debugger / JWTDecoder.com / OAuth Tools：粘贴令牌 180 ms 自动解码，>256 KiB 暂停，自动不写历史；Header / Payload 独立 JSON 块各自复制 + 复制全部文本；签名与有效期状态置于结果卡前，验签失败 / 超限仍保留已解码内容；验签后令牌 / 密钥 / 算法变化自动重验签，密钥清空自动回退仅解码；当前模式高亮，openWith 立即解码；证据见 `docs/04` §4.25
- [x] 加密工具对标 FreeFormatter HMAC Generator / DevGlan HMAC & AES / it-tools：HMAC 算法 / 密钥 / 消息 160 ms 自动重算与 256 KiB 暂停，HEX / Base64 独立复制 + 全部复制；AES-256-GCM 首次显式选方向，之后明文·密文 / 口令 / 随机口令变化 200 ms 自动按上次方向重算，明确加密 / 解密结果标题，结果上移，复制结果 / 用作输入，回填复位方向；清空取消任务；证据见 `docs/04` §4.26
- [x] 证书解析对标 SSL Shopper Certificate Decoder / SSLChecker / CertLogik：PEM 输入 200 ms 自动解析与 256 KiB 暂停，自动不写历史；结构化证书分区、状态置顶且有效 / 过期 / 未生效颜色区分；全部字段逐项复制 + 复制全部文本；手机标签与值上下排；示例 / openWith 立即解析；清空取消任务；证据见 `docs/04` §4.27
- [x] 命名风格对标 ConvertCase Universal Case Converter / TextCaseConverter / stringcase.org · jawira Case Converter：输入 160 ms 自动同时给出六种命名风格，不写历史、>256 KiB 暂停；六行独立复制 + 复制全部文本；桌面 / 手机响应布局；示例与 openWith 立即出结果；证据见 `docs/04` §4.28
- [x] 单位换算对标 UnitConverters.net / RapidTables Unit Conversion / OnlineConversion：数值、类别、输入单位 160 ms 自动换算，首次打开默认 100 米自动出结果，不写历史、>256 KiB 暂停；顶部原值表达式 + 每目标单位结构化行、逐项复制 + 复制全部文本；桌面 / 手机响应布局；非法值自动报错；证据见 `docs/04` §4.29
- [x] 进制转换对标 RapidTables Base Converter / BinaryHexConverter：UI 输入进制从 5 个预设扩为 2–36 全部可选；数字 / 输入进制 140 ms 自动换算，不写历史、>256 KiB 暂停；五种结果改为结构化行逐项复制 + 复制全部文本；非法数字自动报错并清旧结果；桌面 / 手机响应布局；openWith / 示例复位自动识别；证据见 `docs/04` §4.30
- [x] 颜色转换对标 RapidTables Color Converter / WebAIM Contrast Checker / WCAG 2.x：新增 CMYK 输出、HSV / CMYK 输入回读；颜色变化 140 ms 自动换算与首次打开自动出结果，不写历史、>256 KiB 暂停；HEX / RGB / HSL / HSV / CMYK 结构化行逐项复制 + 复制全部文本；额外 WCAG 白 / 黑背景对比度与 AA / AAA 标签；桌面 / 手机响应布局；证据见 `docs/04` §4.31
- [x] ID 生成对标 uuidgenerator.net / ulid.org / uuidtools.com：新增 ULID 小写输出选项（整批即时重生成）；结果改为元信息 + 每个 ID 独立等宽行逐项复制 + 复制全部文本；初始 5 条 ULID、选项改动即时刷新；桌面 / 手机响应布局；证据见 `docs/04` §4.32
- [x] Compose ↔ docker run 对标 Composerize / Decomposerize / Composeverter：输入 220 ms 自动识别方向并双向转换，自动不写历史、>256 KiB 暂停；结果标题区分 docker run 命令 / Compose 文件并上移到按钮前；复制结果 / 用作输入（回填复位方向）；当前方向主色高亮；示例 / openWith 立即转换；清空取消任务；证据见 `docs/04` §4.33
- [x] Mock 假数据对标 Mockaroo / generatedata.com / Faker.js：首次打开自动生成；参数变化 180 ms 自动重生成（不写历史）；结果元信息（条数 / 语言 / 格式 / 种子）；数量与种子校验报错及自动恢复；新增「换一批（种子 +1）」、复制结果；证据见 `docs/04` §4.34
- [x] 二维码对标草料二维码 / QRCode Monkey / QR Code Generator：内容 / 纠错级别 / 配色 200 ms 自动生成并刷新带色预览（自动不写历史、>256 KiB 暂停）；模板字段自动填入；新增保存 SVG；批量 ZIP 沿用级别 / 配色 / Logo；粘贴 Base64 自动解码（>256 KiB 暂停）并可回填再生成；证据见 `docs/04` §4.35
- [x] 条形码对标 TEC-IT Barcode Generator / free-barcode-generator.net / Barcodes Inc：内容 / 制式 / 模块宽度 / 高度 180 ms 自动生成预览（不写历史、>256 KiB 暂停）；制式输入提示、结果元信息（字符数 / EAN-13 校验位 / 实际尺寸）；Code 128 512 字符上限与非法输入本地化错误、清旧结果和禁用保存；示例自动生成；证据见 `docs/04` §4.36
- [x] 密码箱对标 KeePassXC / 1Password / Bitwarden：创建主口令至少 8 字符 + 实时强度与不足提示；条目密码生成可见并带强度条；复制账号 / 密码 / 网址为带文字按钮，显示 / 隐藏为文字按钮；删除二次确认；搜索计数、无匹配提示与清空筛选；锁定清空待确认并验证错误 / 正确口令恢复；临时隔离配置的 Tester 流程测试与桌面截图；证据见 `docs/04` §4.37
- [x] 图片压缩 / 缩放对标 Squoosh / TinyPNG / iLoveIMG：载入图片与参数变化 260 ms 自动处理（不写历史）；>8 MiB 或 >1600 万像素暂停；JPEG 质量条件校验、最大宽高非法值本地化报错并清结果 / 禁用保存 / 自动恢复；可读字节单位 + 尺寸 + 较原图节省 / 增大 / 相同元信息；新增移除图片；favicon / PNG / JPEG / 保存保留；证据见 `docs/04` §4.38
- [x] 流水线 Recipe 对标 CyberChef / DevToys：输入与步骤变化 220 ms 防抖自动运行（不写历史）；>256 KiB 清空过期结果并暂停、显式运行仍可执行；新增最终结果卡、成功 / 失败摘要与耗时、复制与用作输入；失败显示第 N / M 步提示不显示最终结果；空输入自动不报错；增删移动 / 模板 / 导入旧结果立即失效并自动重跑；清空取消任务并复位；切语言重建摘要；证据见 `docs/04` §4.39
- [x] GitHub 加速对标 GitHub CLI / dev-sidecar / GitHub520：链接与自定义前缀变化 160 ms 自动生成镜像与 git 片段（不写历史），示例自动生成、非法 / 超长 Alert 并清旧结果、空输入静默清空、清空取消任务；结果类型 / 镜像计数汇总 + 复制全部镜像，修复 git 片段实时显示；桌面搜索空状态提示、满页上一页 / 下一页与页内仓库计数；搜索 / 翻页 generation 丢弃迟到响应，空关键字取消慢请求，失败清状态并恢复；保留离线转换、桌面浏览下载、测速、hosts、Web 降级；证据见 `docs/04` §4.40
- [x] 首页对标 DevToys Smart Detection / Maccy / CopyQ：输入 180 ms 防抖自动识别 + 多视角（不写历史），generation 丢弃过期任务；>256 KiB 清空过期识别并暂停，显式「识别当前输入」仍可分析一次（>20,000 字符只留统计 + 提示）；清空取消任务并复位；历史搜索 / 计数 / 无匹配 / 清空筛选、记录时间、复制 / 重开 / 单条删除、清空全部二次确认；手机历史分行堆叠；证据见 `docs/04` §4.41
- [x] 设置 / 命令面板对标 Snipaste / DevToys / CopyQ：快捷键三态（已生效 / 未绑定 / 注册失败）、一键恢复默认快捷键与托盘 / 截图行为并保留 MD5 key 与历史、MD5 key 保存 / 未填写提示与清除、Web 端可用设置卡（主题 / 语言 / 密度 / 去首页管理历史）与 Web 专属描述、命令面板关键词补全；证据见 `docs/04` §4.42
- [x] 桌面截图入口对标 Snipaste / ShareX / Greenshot：入口显示键帽与已生效 / 未绑定 / 注册失败三态（失败 Alert 详情）；长提示拆成三步完成截图（框选区域 / 标注与打码 / 完成输出）与快捷键速查（确认 / 复制 / 保存 / 撤销 / 重做 / 取色 / 微调 / 取消）；桌面 / 手机 / 暗色英文 Tester 与 Web 降级验证；原生覆盖层与既有测试保持不变；差距见 `docs/04` §4.43
- [x] 全量 UX 审查与修复（Round 29）：逐项复查 `cf49a9d..6258d15` 28 个提交，修复 Web 早期 15 页不安全定时器（实际 Web 验证 unit / base / JSON 自动）、首页文件拖入不识别、openWith 旧结果 / QR 不生成 / 历史重复、diff 忽略选项右列原文、JSON 错误摘录错位、Ctrl+Enter 模式、转换方向、时区暂停、GitHub 分页空页 / 状态泄漏 / 空搜索重译、设置恢复默认失败提示、Vault 搜索焦点、图片校验 / 语言、QR 模板 / 旧导出 / 解码取消、Recipe 错误被自动任务清掉 / 二进制回填、Base 重译、Compose 误判与测试偏好隔离；新增 4 组审计回归测试；剩余低优先级项见 `docs/04` §4.44
+- [x] 审查后续补强（Round 30）：Base / Image 纳入 Ctrl+Cmd+Enter 与命令面板主操作；首页 `homeAutoAfter` 测试钩子 + `TestAuditHomeGeneration...` 真正验证旧任务丢弃与显式取消；GitHub 慢网络 / 慢解析错误确定性丢弃测试（两个错误分支）；Escape 智能候选校验 URL 组件口径并在切换后立即隐藏旧候选；详见 `docs/04` §4.45
+- [x] 最近一周全量代码审查与修复（Round 1）：对 `b57dede..6b0d997` 全仓 113 提交做 4 片只读审查，关闭 1 Critical（vault 弱 KDF → PBKDF2-HMAC-SHA256 600k + 随机盐 + 版本化信封 + 旧格式迁移）与 30+ Important（工具层 Schema/jq/PCRE/MD5/diff/Compose/图片/QR/Recipe/JWT/证书/Mock/NanoID/条码/ghx、UI 语言与竞态/持久化、平台 UIA/坐标/托盘/CLI/Scoop/CI、shotx 分层），补对应回归并全量复验；详见 `docs/04` §4.46
- [x] 第五轮收尾复审与修复（Round 5）：Round 4 发现全部关闭；修复 Linux root 误选（`--maxdepth 0` 识别排除 root，空桌面 false）、Compose 特殊网络+附件对称拒绝、QueryToJSON `\b`/`\f`/非法 UTF-8 估算精确化；WSL 实跑 Linux 测试通过；全量验证与 Web gzip 6,948,185；无未关闭 Critical/Important，总目标完成；详见 `docs/04` §4.50
- [x] 第六轮全量独立复审与修复（Round 6）：6 个只读审查代理分片复核 `4713367`；修复 CLI 哈希 / 图片扩展名 / config 前缀 / diff 输出 / cron / bool / QR 模板、JSONC 块注释、正则替换输出预算、Schema 深度致命错误、jq / UTF-8 / INI / ENV / 时间戳 / TimeAgo、Compose Extra 字段回环、ICO alpha 掩码、JWT 大数与 TTL、颜色 / 单位边界、GitHub 头像异步与下载流回收、截图 / 钉图系统关闭生命周期与提示重译、Escape picker 代次、Recipe 参数、vaultx 分层；WSL Linux 平台测试 PASS，六端交叉编译与 Web gzip 6,961,776；详见 `docs/04` §4.51
- [x] 桌面截图窗口识别（吸图）真实覆盖层修复（Round 7）：真实 Windows 桌面探针复现「打开截图后悬停应用无高亮」；根因为 `WindowFromPoint` 命中覆盖层 `MyGoSurface` 子窗而 `windowUnderSkipping` 从子窗走 `GW_HWNDNEXT` 只遍历同父兄弟，改为先 `GA_ROOT` 到 `MyGoWindow` 顶层再沿 z 序找非自身应用；过滤 DWM cloaked / 禁用 / 鼠标穿透 / 桌面 `Progman` 幽灵高亮；`detectWindowAt` 重写为最新位置必达（预热期间 / 空白桌面 / `(0,0)` / 关闭后迟到结果全处理），点击增加 `detectAt` 新鲜度校验与按下点同步 GDI 回退；真实窗口悬停高亮、点击选中与桌面清空复核，新增 10 个原生 / 调度回归；详见 `docs/04` §4.52
- [x] 开机启动（可配置，Round 8）：设置页新增独立卡片，默认关闭；Windows 写当前用户 Run 的带引号可执行路径，macOS 写用户 LaunchAgent（`.app` 用 `open -a`），Linux 写 XDG `autostart/tol.desktop`；启用 / 禁用即时生效，失败回滚并显示可重译错误，启动时按偏好同步修复路径，恢复默认也会关闭；平台临时注册表 / 临时 XDG 文件与 UI 开关点击 / 启动同步 / 重置测试通过，WSL 实跑 Linux 测试，六端交叉编译与 Web gzip 6,965,351；详见 `docs/04` §4.53
- [x] 截图流畅度与工具栏专业化（Round 9）：定位唤起慢的主因为隐藏主窗口后固定 220ms 等待 DWM 淡出、吸图慢为每次移动走 20–150ms UIA；Windows 改为 DWM cloak + `DwmFlush` 即时遮蔽（关闭 / 失败前恢复），热键到覆盖层 309–356ms → 93–123ms；吸图改为 GDI 即时窗口预览（53–381µs）+ 85ms 停顿后 UIA 控件细化，代次丢弃迟到结果，点击复用即时高亮；工具栏 880 DIP 分段圆角阴影卡片、32px 按钮、主题 token、圆形色环、带文字复制 / 保存主次操作；新增 `shot_detect_fast_test.go` / `shot_toolbar_ui_test.go` 及平台钩子测试，实机检查无残影与主窗口恢复；六端交叉编译、Web gzip 6,964,661 通过；详见 `docs/04` §4.54
- [x] 第四轮收口复审与修复（Round 4）：4 个独立复审代理复核 `e24dddd..1f66fe2`，Round 3 清单确认关闭；修复 QueryToJSON 深层缩进输出（深度≤64 + 精确 8MiB 预算）、Compose 网络附件回环/mac_address/priority、Linux `--maxdepth 1` 真实顶层 stacking 与标题兜底条件、Recipe 自动/显式运行校验；WSL 实跑 Linux 平台测试通过；全量验证与 Web gzip 6,946,995；详见 `docs/04` §4.49
- [x] 第三轮定向复审与修复（Round 3）：4 个新独立复审代理核对 `59510d9..e24dddd`，Round 2 清单确认关闭；修复新暴露的 Recipe 隐藏旧 Arg/无效态结构编辑、GH 跨搜索旧 Releases 覆盖、Linux stacking 顶层选窗/Wayland-XWayland/900ms 总预算/缺 PID、QueryToJSON 总槽位与溢出下标、qrx 批量错误优先级、Compose 网络附件与 stop-timeout/坏类型、Barcode 保存保留预算错误；WSL 实跑 linux/amd64 测试通过；全量验证与 Web gzip 6,933,743；详见 `docs/04` §4.48
- [x] 第二轮独立复审与修复（Round 2）：4 个原审查者 + 2 个 adversarial 复审确认 Round 1 发现全部关闭，并修复新暴露的 ~12 项 Important / 若干 Minor（Schema 指数/递归 $ref/步预算、Query 下标与混合形态、MD5 6/4/4、PCRE `$+`、ToGoStruct 导出、JSONC/XML/INI、Recipe 64MiB 累计、qrx Logo 复用、Compose networks/回环/IPv6、JWT 尾垃圾、UI QR/GH/MD5/Recipe/Barcode/Diff/SQL、Linux xdotool 真实探测与 CI Skip、Windows 叶子控件、CLI 文件限额、Scoop regex）；全量测试/交叉编译/Web 构建通过；详见 `docs/04` §4.47
- [ ] 继续逐页对标其余工具（按首屏频次 / 差距优先），每次记录标杆来源、对比结论与验证证据

## 每个里程碑的 DoD（完成定义）

1. `gofmt -l .` 为空，`go vet ./...`、`mygo vet .` 零告警
2. `go test ./...` 全绿；新工具必须有脏输入单测
3. 桌面端与 Web 端都实际点过一遍（Web 上受限能力有降级提示）
4. 体验达标：按 `docs/02` §2.7 对标同类工具不落后，按 `docs/04` §4.10 检查表逐项通过，入口清晰可发现
5. 多语言：按 `docs/04` §4.11 检查表逐个页面过中英双语，无硬编码文案、无缺 key、无截断
6. 文档同步：改了什么，docs/ 对应段落跟到最新，不写“已完成”实际没做的
7. 产物可复现：CI 全绿、Pages / Release 工作流跑通
