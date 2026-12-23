# TOL

> 程序员日常工具箱。名字取 **tool** 的谐音：三个字母，好敲、好记。

把每天要用的零碎小工具收进一个入口：JSON / YAML / INI / XML 格式化与互转、转义与编解码（含 GBK 乱码修复）、时间戳与 cron、哈希与密码、正则、二维码（生成 / 模板 / Logo / 反向解码）、文本 diff、Mock 假数据、Docker Compose 互转、单位换算、颜色转换、图片压缩与 favicon、流水线 Recipe、条形码、ID 生成（UUID v7 / ULID / NanoID）、PEM 证书解析，以及桌面专属的微信式截图…… 默认离线、免登录、数据不出本机。

- **桌面端**：Windows / macOS / Linux，纯 Go、无 cgo；提供安装包（macOS dmg / pkg、Windows setup.exe、Linux deb / rpm / tar.gz），也保留解压即用的便携版
- **Web 端**：WebAssembly，部署在 GitHub Pages，打开即用、无需安装
- **命令行**：同一个二进制，管道友好（`tol json -i a.json` 等子命令复用全部工具）

界面基于 [MyGo](https://github.com/egoist/mygo) v1.x 原生 UI 与 [mygo-antdesign](https://github.com/lishuangquan1987/mygo-antdesign) v2 控件库（视觉规范对齐 Ant Design v6.7.2）。

## 当前状态

**v0.4.1（新增文本处理 / 进制转换 / 加密工具与工具深链接；完成代码审查加固）**：24 个工具入口——JSON 工作台（格式化 / 校验 / 转义非 ASCII / jq / Go 结构体 / TS 接口 / 流式与 NDJSON / 按路径结构 diff / JSON Schema 校验 / JSON → TOML / query）、转义与编解码（多轮去转义、URL 组件 / 表单编码、URL query 参数表格编辑与重拼、图片转 Data URI、Base64 标准 / URL-safe、Hex / Base32、GBK ↔ UTF-8 与乱码修复）、格式转换（JSON ↔ YAML / TOML / query / CSV / SQL / XML / INI / `.env`）、进制转换（2–36 进制大整数实时互转，支持 0x / 0b / 0o 前缀、负数、空格与下划线分隔）、文本处理（字符 / 单词 / 行数 / 汉字 / 字节统计，去空行、去重、排序、反转、大小写、全半角、BOM 与换行清理、查找替换及结果回填）、文本对比（行级 / 词级 + 忽略空白 / 大小写，带超时与内存保护）、正则测试（RE2 + PCRE 兼容模式、10 个常用预设 + 生成 Go / JS / Python 代码）、命名风格、URL 解析与 CIDR、二维码（生成 / SVG 改色 / PNG / Logo / 模板 / 批量 ZIP / 反向解码）、JWT 解析、验签与签发（HS / RS / ES / PS × 256 / 384 / 512，密钥对生成、表单化 claims、过期高亮）、时间戳 / 雪花 ID（反解与生成）/ ObjectId / cron / 日期计算（相差天数、加减天数、星期）/ 多时区并列、哈希 / 密码 / UUID、加密工具（HMAC-SHA256 / 512 / 1 / MD5 实时签名、AES-256-GCM 随机 nonce 本地加解密）、ID 生成（UUID v7 / ULID / NanoID 批量，参数改动即时刷新）、条形码（Code 128 / EAN-13，SVG 源码复制 + PNG 预览 + 保存 PNG / SVG）、证书解析（PEM 证书链：主题 / 颁发者 / 有效期状态 / SAN / 公钥算法 / SHA-1 与 SHA-256 指纹）、Mock 假数据、Docker Compose ↔ docker run、图片压缩 / 缩放 / favicon（Web 端同样可用并带示例图）、单位换算（长度 / 重量 / 温度 / 数据存储 / 时间 / 面积）、颜色转换（HEX / RGB / HSL / HSV + 实时色块 + 随机颜色）、流水线 Recipe（18 种操作串联、内置模板、Web localStorage 持久化、URL 参数分享）；桌面端支持文件拖拽、剪贴板图片与微信式截图（全局热键 `Cmd/Ctrl+Shift+A` 与唤醒快捷键 `Alt+Shift+T` 均可在“设置”页录制 / 清除 / 恢复默认，按光标显示器抓取并自动隐藏主窗口；参考微信截图：未框选时跟随指针显示像素放大镜、坐标与 HEX / RGB，按 C 复制颜色值；浮动工具栏紧贴选区下方（放不下时自动放到上方）并带悬停提示，框选 / 拖动时隐藏；拖动时实时显示选框 / Shift 等比 / 拖边角缩放 / 方向键微调 / 移动工具拖动选区、矩形 / 椭圆 / 箭头 / 画笔 / 马赛克 / 序号（撤销后不重号）/ 中文文字标注（画布就地输入框自动聚焦、未回车草稿在切工具 / 改参数 / 复制 / 保存 / 贴窗 / 钉图前自动落字、再次点击先落字再移动）、撤销 / 重做（Ctrl+Z / Ctrl+Shift+Z / Ctrl+Y）、复制 / 保存并记住目录 / 贴到 TOL 窗口 / 钉图到桌面最上层（可拖动、右键或双击 / Esc / 关闭按钮退出、复制 / 保存）；右键或无选区单击直接退出；Windows 原生 GDI 抓屏，macOS 权限预检与引导），系统托盘常驻（左键恢复主窗口、右键菜单显示 / 截图 / 退出），关闭或最小化窗口可隐藏到托盘；并提供 CLI 子命令；历史记录与配方跨会话保存（桌面偏好文件 / Web localStorage），历史记录列表以首行摘要显示、一键重新打开可恢复完整多行输入；主题与密度偏好跨会话记忆。首页「粘贴即识别」直达结果，`Ctrl/Cmd+K` 命令面板跨语言搜索（收藏工具置前并带 ★ 标记、最近使用其次，并提供当前工具收藏 / 主操作条目），任意工具页按 `Ctrl/Cmd+Enter` 执行主操作；支持简体中文 / English 切换与偏好记忆、亮暗主题、标准 / 紧凑密度。任意工具页可收藏 / 分享：Web 端地址栏同步 `?tool=` 参数（切换工具即更新、刷新保持），带合法 `?recipe=` 分享串的链接直接打开流水线 Recipe；桌面窗口与 Web（WASM）同源构建；Web 页面按窗口宽度自适应，手机等窄屏（< 900 DIP）自动切为单栏 + 顶部栏/整屏菜单导航，页面间距收紧、表单行自动堆叠，wasm 经 Zopfli 预压缩后首包约 6.13 MB（已解除 6 MiB 硬性上限），打开时边下载边解压编译，重复访问命中浏览器缓存直接启动。在线版 <https://lishuangquan1987.github.io/tol/> 每次 Release 自动更新；桌面安装包由 `mygo build` 直接打包（macOS 通用 dmg / pkg、Windows setup.exe、Linux deb / rpm / tar.gz）并作为 Release 附件分发，同时保留便携版 tar.gz / zip，并由 `tools/packaging` 自动生成 Homebrew Formula 与 Scoop Manifest。桌面端布局优化：除操作按钮外，单行输入框 / 下拉框 / 多行文本域均撑满可用宽度；多字段表单（Mock、单位换算、图片压缩、JWT 表单）平分整行，设置页快捷键录制器左侧标签、右侧满宽录制器，二维码颜色输入左右平分；侧栏导航文字左对齐并增加分组间距；转义页按钮按用途三行分组，JSON 工作台选项与操作分离、比较区卡片化，文本对比工具栏合并为一行；移动端仍自动堆叠为单列。体验细节：所有结果复制按钮（含首页多视角每个结果块）统一弹出顶部“已复制”轻提示（1.5 秒自动消失）；首页与 URL/CIDR 页提供“填入示例”并自动出结果；侧栏每个工具行可点 ☆ 一键收藏（★ 置顶到“收藏”分组，取消与收藏都有轻提示，最多 12 个、满额提示先取消），“最近使用”自动记录最近 6 个工具，二者跨会话保存；首页输入为空时展示“快捷入口”（收藏 / 最近使用，首次使用时为常用推荐），输入内容后自动让位结果；所有主要输入页提供“清空”一键清除输入与结果；截图文字标注就地输入框自动聚焦、草稿不丢失，椭圆 / 箭头 / 画笔改用平滑折线绘制。当前边界（截图一次仅覆盖光标所在显示器、Wayland 与系统权限等）见 [docs/04-feature-specs.md](docs/04-feature-specs.md) §4.9 与 [docs/05-roadmap.md](docs/05-roadmap.md)。

**v0.4.1 代码审查加固**：JWT 验签改为显式选择期望算法并校验 header 一致，拒绝 PEM 公私钥作为 HMAC 密钥；JWT 不再写入历史记录，读取旧历史时自动清理其中残留的明文令牌；JSON 转换拒绝尾随内容并保留大整数 / 高精度小数（YAML / CSV / SQL / TOML / XML / INI / ENV），JSON Schema 精确比较数字、长字符串去重不截断并支持布尔子 schema；diff 回溯改为有效带快照并增加 32 MiB 内存预算与输入规模预检（界面 / CLI 复用已计算差异）；正则匹配最多返回 10,000 条并提示截断；Recipe 限制 32 步、单步参数 4 KiB、分享串 512 KiB 与 gzip 解压 32 MiB；抓屏外部命令 8 秒超时并恢复主窗口；Web 选择文件限制 64 MiB 并在取消 / 完成时清理隐藏 input；CLI 修复布尔开关吞掉位置参数、支持负数参数并校验非法数值；平台错误按界面语言本地化；GIF 解码显式注册、图片结果扩展名按实际输出格式生成、未知命名风格返回错误、点阵字体非 ASCII 回退 `?`；发布流水线改为逐 job 最小权限、Actions 固定 commit SHA，并使用临时 `GIT_ASKPASS` 推送 tap / bucket，不在 URL 中拼接 token。

**Round 6 全量独立复审（2026-12-21）**：6 个只读审查代理复核核心工具、运行时工具、UI 异步与平台入口、CLI / 发布和跨模块 i18n / 分层，无 Critical；修复 CLI（`tol hash sha256 -i file`、`tol image` 默认扩展名、GitHub config 前缀校验、diff 失败不截断输出、cron 起始时间、非法布尔开关、QR 模板显式内容）、JSONC 块注释 / 正则替换 8 MiB 输出预算 / Schema 深度致命错误 / jq 与 UTF-8 / INI 代理对 / ENV 空白 / TimeAgo 与非 ASCII 时间戳、Compose Extra 字段回环 / 旧式 ICO 掩码 / JWT `1e400` 与 TTL / 颜色与单位边界、GitHub 头像异步与下载流关闭、截图 / 钉图系统关闭生命周期、Escape picker 代次、Recipe 参数和 vaultx 文件层下沉等缺陷；详见 [docs/04 §4.51](docs/04-feature-specs.md)。验证：全量测试 / vet / `mygo vet` / gofmt 通过，六端交叉编译通过，WSL 实跑 Linux 平台测试 PASS，Web wasm gzip 6,961,776 字节（约 6.64 MB）。

**Round 7 桌面截图窗口识别修复（2026-12-22）**：修复真实截图覆盖层内 `WindowFromPoint` 命中本进程 `MyGoSurface` 子窗口后，`windowUnderSkipping` 从子窗口遍历 `GW_HWNDNEXT` 找不到下方应用，导致悬停应用始终没有白色高亮 / 点击选不中窗口的根因（先 `GA_ROOT` 到顶层根再枚举）；同时过滤 DWM cloaked UWP 幽灵窗口 / 禁用 / 鼠标穿透 / 桌面 `Progman`，异步探测改为最新位置必达，点击增加 `detectAt` 新鲜度校验与按下点同步 GDI 回退。新增原生覆盖层 / cloaked / 桌面回归与调度竞态测试；在真实 Windows 覆盖层验证了悬停高亮、点击选中与桌面清空，详见 [docs/04 §4.52](docs/04-feature-specs.md)。

**Round 8 可配置开机启动（2026-12-22）**：桌面设置页新增「开机启动」卡片（默认关闭，启动后正常显示主窗口，无需管理员权限）：Windows 写当前用户 `HKCU\...\Run` 的带引号可执行路径，macOS 写用户 `LaunchAgents/com.tol.app.plist`（`.app` 用 `open -a`），Linux 写 `$XDG_CONFIG_HOME/autostart/tol.desktop`；切换失败回滚并显示可重译错误，启动时按偏好幂等修复路径，恢复默认设置会一并关闭。新增平台路径 / 转义 / 临时注册表 / 临时 XDG 文件与 UI 开关点击 / 启动同步 / 重置回归，WSL 实跑 Linux 测试通过；详见 [docs/04 §4.53](docs/04-feature-specs.md)。

**Round 9 截图流畅度与工具栏专业化（2026-12-22）**：截图唤起由隐藏主窗口后固定等待 220ms 淡出，改为 Windows DWM cloak + `DwmFlush` 即时遮蔽并在关闭 / 失败前恢复；实测热键到覆盖层从 309–356ms 降至 **93–123ms**。窗口吸附改为每次移动同步 GDI 窗口级预览（53–381µs），停顿 85ms 后才发 UIA 控件级细化，代次丢弃迟到结果且点击复用即时窗口高亮。工具栏改为 880 DIP 分段圆角阴影卡片：32px 工具按钮、主题 token 选中 / 悬停态、圆形色板环、三档线宽分组，以及带图标与文字的「复制」主操作和「保存」次级按钮；新增 `shot_detect_fast_test.go` / `shot_toolbar_ui_test.go` 与平台钩子测试，实机截图确认无残影、主窗口恢复与工具栏排版；详见 [docs/04 §4.54](docs/04-feature-specs.md)。

**钉图选字 OCR（2026-12-23，首期仅 Windows 桌面）**：钉图浮窗新增「选字」，可拖选文字、双击选行、Ctrl+A 全选、Ctrl+C / 按钮复制选中或全部文字；普通模式的拖动、关闭、复制 / 保存行为不变。TOL 不捆绑 Tesseract 与模型：设置页「文字识别（Tesseract）」卡片的「安装 Tesseract」经与 GitHub 加速同源的最快镜像竞速下载官方 5.5.6 安装包，校验 SHA-256 后 `/S /CurrentUser` 静默安装；「下载模型」同法下载固定 commit 的 tessdata_fast 简体中文 + 英文模型（约 6.6 MB），校验并写入用户配置目录。需本机已安装 / 由 TOL 安装 Tesseract 5.x；识别在本机离线运行，Web 不显示入口。自动化测试用可控桩覆盖安装 / 识别流程，真实镜像下载已实测且大小 / SHA-256 与清单一致；真实 Tesseract 5.5.6、静默安装与准确率基准仍待实机验收。详见 [docs/03 §3.4](docs/03-architecture.md) 与 [docs/04 §4.9](docs/04-feature-specs.md)。

## 文档索引

| 文档 | 内容 |
| --- | --- |
| [docs/01-background.md](docs/01-background.md) | 背景：开发者日常链路、现有工具与真实痛点 |
| [docs/02-product.md](docs/02-product.md) | 产品定位、功能取舍、功能地图与体验原则 |
| [docs/03-architecture.md](docs/03-architecture.md) | 技术选型（MyGo v1.x + mygo-antdesign v2 + WASM）、分层架构、构建与分发 |
| [docs/04-feature-specs.md](docs/04-feature-specs.md) | 核心工具深度规格与验收标准 |
| [docs/05-roadmap.md](docs/05-roadmap.md) | 里程碑与迭代计划 |
| [AGENTS.md](AGENTS.md) | 给 AI 编码助手的工程规范：硬规则、命令、提交约定 |

## 快速开始

```bash
go run ./cmd/tol                                # 运行桌面窗口
mygo build -platform linux/amd64 -version 0.2.1 -o dist/desktop   # 构建本平台安装包（按 GOOS/GOARCH 选择）
go build -trimpath -ldflags "-s -w" -o bin/tol ./cmd/tol   # 仅构建桌面可执行文件

mygo build -platform web -o dist ./cmd/tol      # 构建 WebAssembly 静态站点（产物 cmd/tol/dist/web）
go run ./tools/pages -dir cmd/tol/dist/web -version dev   # 压缩 wasm、生成加载页并打印体积

go test ./... && go vet ./... && mygo vet .     # 自测
```

`mygo` CLI 需与 go.mod 一致：`go install github.com/egoist/mygo/cmd/mygo@v1.0.0-beta.13`。

### 命令行用法

不传参数运行 `tol` 打开桌面窗口；带子命令则走命令行（复用同一套 `internal/tools`，支持 `-i 文件` 或 stdin）：

```bash
tol json format -i a.json          # 格式化 JSON（也支持 minify / validate / jq <expr> / stream_format / ndjson）
tol json jq '.users[] | .name' -i a.json
echo '{"a":1}' | tol convert to_yaml
tol escape fixmojibake -i broken.txt
tol diff -a old.txt -b new.txt
tol mock -n 20 -format csv -locale zh -seed 42
tol compose to_run -i docker-compose.yml
tol image photo.jpg -o out.jpg -q 80 -w 1280 -h 720
tol image icon.png -favicon
tol qr encode "https://example.com" -o qr.png -level H
tol qr decode qr.png
tol qr template wifi -ssid MyWiFi -pass secret -o wifi.png
tol hash sha256 -i big.bin
tol time unix 1700000000
```

## 发布

- 发布 Release（打 tag，如 `v0.2.1`）会触发 `.github/workflows/release.yml`：用 `mygo build` 构建并上传安装包附件——Linux 的 `tar.gz` / `deb` / `rpm`、Windows 的 `setup.exe` 安装程序与便携版 `zip`、macOS 通用 `dmg` / `pkg`（以及 Homebrew 用的 `darwin` 命令行归档）；同时用同一 tag 重新构建并部署在线 Web。配置见 `mygo.json`（应用名、图标 `assets/icon.png`、Linux 桌面条目与包信息）。
- 也可以在 Actions 手动触发：填已存在的 Release tag 可重传附件；留空则只用当前 `main` 刷新在线 Web。
- macOS 安装包（dmg / pkg）未签名，首次打开需右键 → 打开，或执行 `xattr -dr com.apple.quarantine /Applications/TOL.app`。
- 发布时 `tools/packaging` 会按 `SHA256SUMS` 渲染 `Formula/tol.rb` 与 `bucket/tol.json` 并作为 Release 附件上传；配置 `HOMEBREW_TAP_TOKEN` / `SCOOP_BUCKET_TOKEN` 后会自动推送到对应 tap / bucket，见 `packaging/README.md`。

## 协议

MIT
