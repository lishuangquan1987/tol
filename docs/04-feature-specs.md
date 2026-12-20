# 04 核心功能深度规格与验收标准

> 写实现之前先读这里的“验收标准”：它们是对“好用”的可测试定义。达不到验收的版本不上首屏。

## 4.0 通用入口：粘贴即识别

| 项 | 规格 |
| --- | --- |
| 输入 | 一个多行输入框，监听内容变化（防抖 150 ms） |
| 识别 | 按顺序嗅探：JSON / JSONC → JWT（`xxx.yyy.zzz`）→ Base64 → URL → 时间戳（10/13/16/19 位纯数字）→ HTML / 转义字符串 → cron → 普通文本 |
| 输出 | 顶部给出“识别为 X”的标签 + 2~4 个可执行动作按钮（如“格式化”“解码”“转时间”），点击切到对应工具页并带入内容 |
| 失败 | 识别不了就静默停留，不弹错；保留“手动选择工具”入口 |

**验收**：粘贴一段 Base64 编码的 JSON，出现“识别为 Base64 → 解码后是 JSON”，点一下直接看到格式化结果，全程不用选工具。

## 4.1 JSON 工作台（核心）

| 深度规格 | 验收标准 |
| --- | --- |
| 错误定位到 行:列 + 出错位置上下文片段 | 坏 JSON 显示 `第 12 行第 8 列: unexpected ','`，而不是“invalid character” |
| 支持 JSONC（注释、尾逗号）；解析用 `UseNumber` 保留大整数 | `12345678901234567890` 原样输出不丢精度 |
| 输出：缩进 2 / 4 / Tab、键排序开关、转义非 ASCII 开关、压缩 | 四种输出一键切换 |
| **流式处理**：单行 100 MB 不整树加载（token 流式重排）；NDJSON 逐行处理 | 50 MB 单行输入 < 3 s，内存不暴涨；web 端超阈值给出提示并分段 |
| jq 查询 + 路径提示 `$.data.items[0].id`，**一键复制路径** | `jq` 表达式 `.a[] \| select(.n>1)` 可执行 |
| 转出：**Go struct**、**TypeScript interface**、YAML / TOML / CSV / query string | 贴入一段接口返回，直接生成结构体或 interface |
| 结构 diff（按路径比较，不是文本 diff）、JSON Schema 校验 | 改了两个字段能只高亮对应路径 |

依赖候选：`encoding/json`、`tidwall/gjson` + `sjson`、`itchyny/gojq`、`santhosh-tekuri/jsonschema`、`tailscale/hujson`（JSONC）。

**当前状态（v0.2.2）**：格式化 / 压缩 / 校验 / JSONC / jq / Go 结构体 / TS 接口 / 流式格式化 / 流式压缩 / NDJSON 逐行格式化已上线；新增“转义非 ASCII”开关（输出 `\uXXXX`，非 BMP 字符输出 UTF-16 代理对，流式 / 压缩 / NDJSON 一致）；新增 JSON → TOML 与 JSON ↔ query string 转换（对象 `[a.b]` 子表、对象数组 `[[items]]`、嵌套 `a[b]` / 数组 `a[0]`）；新增按路径的结构 diff（增 / 删 / 改，长值截断显示）；新增内置 JSON Schema 校验（type / required / properties / additionalProperties / items / additionalItems / enum / const / minimum / maximum / exclusiveMinimum / exclusiveMaximum / multipleOf / minLength / maxLength / pattern / minItems / maxItems / uniqueItems / minProperties / maxProperties / allOf / anyOf / oneOf / not 与本地 `$defs` `$ref`，错误按路径本地化）。

**体验升级（2026-12，见 §4.17）**：文档 / 缩进 / 键排序 / 非 ASCII 转义 / jq 表达式 / B 面板变化后 220 ms 防抖自动执行当前操作（首次默认格式化，jq 输入直接切到 jq）；参与当前操作的输入合计 ≤ 256 KiB 才自动执行（结构对比 / Schema 计入 B 面板），超限立即清掉过期结果并显示暂停提示，显式按钮仍可处理任意大小；JSON 语法错误下方展示截取的出错行与 `^`（长行居中裁切、Tab 展开、中文按显示宽度对齐，A/B 面板能定位到真正出错的一边）；格式化 / 压缩结果新增「应用到输入」；首页识别为 JSON 后直达工具页即出格式化结果；主结果区移到对比 / Schema 之前，移动端收紧输入高度让结果更早进入首屏；自动执行不写历史。

## 4.2 转义 / 编码链

| 深度规格 | 验收标准 |
| --- | --- |
| **多轮去转义**：自动识别层数，逐层显示结果，可回退 | `"{\"a\":\"b\"}"` 一步展开并识别为 JSON，可跳转继续处理 |
| URL：component 与 form 两种编码（空格 `+` 还是 `%20`）；query 参数表格化编辑后拼回 | 粘长 URL 得出参数表，改一个值后重新拼回 |
| Base64：自动嗅探标准 / URL-safe / 无填充 / 带 data URI；图片转 data URI；hex / base32 互转 | 不知道编码变体也能直接用 |
| 字符集：UTF-8 ↔ GBK 乱码双向修复；HTML 实体、`\u4e2d`、Hex 转义 | “锟斤拷”这类直接还原 |

**当前状态（v0.2.2）**：多轮去转义、JSON / URL / HTML 实体 / Base64 编解码已上线；新增 UTF-8 ↔ GBK 转换与乱码修复（`escape_gbk.go`，使用 `internal/gbk` 自包含映射表，不引入 x/text 以控制 wasm 体积）；URL 支持组件 / 表单两种空格编码切换，Base64 支持 URL-safe 与自动剥离 `data:` 前缀，新增 Hex / Base32 编解码；GBK 解码可自动识别 Hex / Base64 / 原始字节输入，GBK 编码同时输出 Hex 与 Base64。新增 URL query 参数表格化编辑与重拼（解析为键值行，支持增行 / 删行 / 在线修改，保留 `#fragment` 与 `tags[0]` 等方括号键名，空格按表单 `+` 编码）；新增图片转 Data URI（桌面与 Web 文件选择，按扩展名 / 魔数识别 PNG / JPEG / GIF / WebP / BMP / ICO / SVG 的 MIME）。

## 4.3 时间

| 深度规格 | 验收标准 |
| --- | --- |
| 自动识别 10 / 13 / 16 / 19 位（秒 / 毫秒 / 微秒 / 纳秒）；多时区并列（UTC + 本地 + 自选）；批量多行转换 | 粘贴 4 行混合时间戳一次全部转换 |
| cron 5 / 6 段 + `@daily` 宏 → 未来 5 次执行时间；反向：两个时间 → 时间差 | `*/15 9-18 * * 1-5` 给出接下来 5 次具体时间 |
| **Snowflake ID / ObjectId 反解**：可填 epoch、位宽，得出时间 + 机器号 + 序号 | 别人发一个 19 位 ID，立刻知道是什么时候生成的 |

依赖候选：`time`、`robfig/cron/v3`。时区数据避免全量 `time/tzdata`（约 +450 KB），改从常用时区清单内嵌。

**当前状态（v0.2.2）**：时间戳 / 日期文本 / 纯时间 / 相对时间 / cron（5/6 段、宏、步长）/ 雪花 ID 与 ObjectId 反解已上线；新增雪花 ID 生成、日期计算（相差天数、加减天数、星期显示）与纯时间（`15:04:05`）自动补当天日期；cron `a/n` 步长语义与不可能表达式的搜索上限已修正（不会长时间卡住）。新增多时区并列：支持单行或多行批量输入，同时输出 UTC、本地时区与自选时区（内置 14 个常用时区，内嵌 tzdata 约 60 KB，不引入全量时区库；夏令时随日期正确切换）。

**体验升级（2026-12，见 §4.18）**：主时间输入、雪花 ID / ObjectId、cron、日期字段或时区选择变化后 200 ms 防抖自动刷新对应结果（各自独立 generation，自动执行不写历史；主输入变化会同步刷新已开启的多时区结果）；主输入 > 256 KiB 时清掉过期结果并暂停自动换算、保留显式按钮；第一行有效时间新增 7 行「逐格式一键复制」：Unix 秒 / 毫秒 / 微秒 / 纳秒、UTC、本地时间、ISO 8601（UTC），逐项带复制按钮与「已复制」提示；纳秒用大整数换算，覆盖 2262 年后与负时间；无效时间不显示该卡片，字节级空输入会清掉雪花结果；输入清空取消待执行自动换算；语言切换会同步重算多时区与日期结果。

## 4.4 哈希 / 密码 / JWT

| 深度规格 | 验收标准 |
| --- | --- |
| 文件流式哈希（md5 / sha256 / crc32）；HMAC；批量多行处理 | 500 MB 文件不 OOM |
| 密码：口令模式（EFF 词表）、排除易混字符（`0O1lI`）、必须包含类型、批量导出、强度评估 | 生成的是能记住的，不是 `x8K#mP` |
| JWT：解码展示 header / payload、`exp` 直接显示“已过期 3 天”、HS256 验签、签发可编辑 | 只解码不验签时明确标出“签名未校验”的风险提示 |

**当前状态（v0.4.1）**：已实现解码、HS / RS / ES / PS 系列（256 / 384 / 512）验签与签发（公钥支持 PEM 公钥与证书）、生成密钥对（HMAC 共享密钥、RSA 2048、P-256 / P-384 / P-521）；`exp` 以“X 天后过期 / 已过期 X”展示并在结果顶部高亮过期状态，无 `exp` 的 token 显示“无 exp 声明”；未验签时明确提示“签名未校验”；提供表单化编辑 Payload（sub / iss / aud / jti / 附加 JSON / TTL），TTL 自动写入 `iat` 与 `exp`。v0.4.1 起验签区提供显式「验签算法」下拉（生成密钥对时自动同步签发算法），`jwtx.Verify` 要求传入期望算法并校验 header `alg` 完全一致，HMAC 系列拒绝 PEM 公私钥作为密钥以防算法混淆；JWT 令牌 / 签名结果不再写入历史记录，启动读取旧历史时自动过滤并回写清理其中残留的明文 JWT。

### 4.4.1 MD5 反查（v0.5.0）

MD5 在数学上不可逆，不存在一般性求逆算法。本工具提供「弱口令恢复」而非「解密」：界面与文档明确写清这一边界，不夸大能力。

| 深度规格 | 验收标准 |
| --- | --- |
| 本地反查：内置约 300 条常见口令字典 + 有界枚举（纯数字 ≤8 位 / 小写字母 ≤6 位 / 数字+小写 ≤5 位），全部模式共享 4×10⁸ 候选预算硬上限 | `123456` / `password` / `12345678` 命中；9 位数与 7 位小写不在枚举空间内（枚举到上限即止并提示收窄），不会长时间卡死；反查在后台执行，界面显示进行中状态 |
| 在线反查（桌面专属）：nitrxgen.net（无 key）与 md5decrypt.net（免费 key，100 次/月，**设置页录入、本地偏好存储**）双渠道，单渠道 5 秒超时、失败跳下一家；**命中明文先本地重算 MD5 复核再展示**；解析用标准库 `encoding/json` | Web 端置灰并提示"需桌面端"；渠道返回错误明文被复核丢弃；全部失败提示"收录有限不代表不存在"；未配置 key 时文案如实说明只有 nitrxgen 渠道 |
| 多模式并行：字典 / 纯数字 / 小写 / 数字+小写复选，命中即停 | 勾选多模式后自动依次尝试，预算跨模式共享 |
| CLI：`tol hash crack -h <md5> [-mode ...] [-max N] [-online]`（`-online` 读取设置页 key） | `tol hash crack -mode digits 25d55ad283aa400af464c76d713c07ad` 输出 `12345678` |

依赖：纯标准库 `crypto/md5` / `net/http`；不内置任何硬编码 API key。

## 4.4.2 GitHub 加速（v0.5.0，工具 ID `github`）

四卡片布局，链接转换完全离线，网络能力桌面专属：

| 卡片 | 深度规格 | 验收标准 |
| --- | --- | --- |
| ⓪ 仓库浏览与 release 下载（桌面专属） | 关键字搜索仓库（GitHub Search API，按 star 排序取前 15）→ 点仓库列 Releases → 点 release 列附件（名称 + 人类可读大小）→ 点附件下载；下载前并发探测全部镜像延迟并缓存，**按延迟最小优先逐个镜像自动后台切换**（网络错误 / 非 2xx 即换下一个）；进度按百分比显示，结果给出保存路径。API 解析为 ghx 纯函数（`ParseRepoSearch` / `ParseReleases`，标准库 JSON），网络只在 UI 桌面层 | 搜索「dev sidecar」能列出 dev-sidecar；附件下载在首选镜像失败时自动切换次选；API 限流（403/429）给出明确提示；Web 端降级说明 |
| ① 链接转换 | 识别 `github.com` 仓库 / blob / tree、`raw.githubusercontent.com`、gist（页面与 raw）、`codeload`（archive）、`/releases/download/` 附件（路径段级匹配）、`git@github.com:` SSH、`.git` clone 与 `owner/repo` 简写；生成 gh-proxy 系镜像（ghfast.top / gh-proxy.com / ghproxy.net / hub.gitmirror.com）完整 URL + clone 命令 + `git config insteadOf` 片段（含恢复直连，注释按界面语言渲染）；支持自定义镜像前缀（同样进入 config 片段） | 粘贴 release 附件地址一键得到 4 个镜像下载地址；SSH 地址自动转 https 并提示 |
| ② 镜像测速 | 桌面端并发 HEAD 请求（3 秒超时）按延迟排序，标出最快镜像；**非 2xx 响应视为失败**；Web 端降级并说明原因 | 镜像失效（超时 / 4xx / 5xx）显示"失败"而非卡死，僵尸镜像不会被推荐 |
| ③ hosts 加速 | 拉取 GitHub520（每日更新，30k+ star，**经镜像 URL 包装**）与 ineo6/hosts（每日更新，托管 gitlab.com 直连）hosts 内容；多源回退，5 秒超时；只保留 GitHub 相关系目；**内容展示 + 复制 + 来源标注** + 三平台 hosts 文件路径与刷新 DNS 指引；**绝不自动写系统文件** | 断网时明确报错；Windows 指引含 `ipconfig /flushdns` |
| ④ 深度加速指引 | 推荐成熟独立开源方案：dev-sidecar 开发者边车（25.5k star，本地代理覆盖 GitHub/npm/StackOverflow，2026-12 仍活跃）与 FastGithub 社区维护版；说明其需安装与系统代理 / 证书配置，附官方仓库地址 | 需要完整“打开就顺畅”体验的用户有明确去处；TOL 保持零权限零安装 |

CLI：`tol github <链接> [-prefix 自定义镜像] [-mode links|config]`（prefix 对两种模式都生效，也可从 stdin 传入链接）；`tol github search <关键字> [-n 条数]` 搜索仓库；`tol github releases <owner/repo>` 列出 release 与附件。首页粘贴 GitHub 链接（https / SSH / owner-repo 简写）时自动追加"去 GitHub 加速"动作。镜像站会随时间失效：测速卡验证可用性、自定义前缀兜底，清单集中在 `ghx.Mirrors()` 便于维护。GitHub API 未认证限流为 10 次/分钟，界面与 CLI 均给出明确提示。

依赖：`internal/tools/ghx` 纯函数（不碰网络）；网络请求在 `ui/gh_desktop.go`（`//go:build !js`）与 `internal/platform`。

依赖候选：`crypto/*`、`golang.org/x/crypto/bcrypt`、`github.com/golang-jwt/jwt/v5`。

## 4.5 正则

| 深度规格 | 验收标准 |
| --- | --- |
| 默认 RE2（标准库 `regexp`）；界面明确标注“不支持前后瞻 / 反向引用”，需要时可切 PCRE 兼容模式（`dlclark/regexp2`） | 用户知道为什么 `(?<=a)` 在默认模式下报错 |
| 分组表格、替换预览（`$1` / 命名组）、多行样本、常用正则库、生成 Go / JS / Python 代码 | 10 MB 日志匹配设超时，不卡死 |

**当前状态（v0.2.2）**：RE2 匹配 / 替换 / 分组表格已上线；新增 10 个常用预设（邮箱、手机号、URL、IPv4、日期、时间、身份证、十六进制颜色、HTML 标签、连续中文）与 Go / JavaScript / Python 代码生成；界面明确提示不支持前后瞻与反向引用。新增 PCRE 兼容模式开关（`dlclark/regexp2`）：支持前后瞻、反向引用与 `(?<name>…)` 命名分组，带 2 秒超时保护；默认仍为 RE2，切换后自动重跑上次匹配并提示语法差异。 v0.4.1 起 RE2 与 PCRE 模式单次最多返回 `MaxMatches = 10,000` 条匹配，零宽模式（如 `x*`）超限时 `Result.Truncated=true`，界面提示已截断，避免数百万空匹配占满内存与渲染。

**体验升级（2026-12，见 §4.16）**：表达式 / 文本 / 替换 / 选项变化后 160 ms 防抖自动重算；输入上的命中用主题色实时高亮，当前匹配用选区色区别并可上一处 / 下一处循环浏览；捕获组表格列分组名、内容、行列位置与未参与匹配状态；支持 i / m / s 三个标志（RE2 与 PCRE 两种引擎一致，代码生成同步携带）；可复制当前匹配、当前捕获组或全部匹配，零宽命中以 ∅ 明示；预设按钮同时填入对应示例并立即执行。

## 4.6 二维码

| 深度规格 | 验收标准 |
| --- | --- |
| 生成：文本 / URL / WiFi（WPA/WEP、隐藏 SSID）/ vCard / 短信 / 地理；纠错 L / M / Q / H；SVG 与 PNG；logo 居中带圆形底板；批量转 zip | 带 logo 用 H 级仍可扫；SVG 可改色适配暗色 |
| **反向解码**：传一张图读出内容 | 截图里的二维码直接解析出 URL |

**当前状态（v0.2.0）**：
- 生成：文本 / URL / WiFi / vCard / 短信 / 地理 / 邮件 / 电话模板；L/M/Q/H 纠错；SVG（可改前景 / 背景色）与 PNG（可嵌 Logo，居中圆形白底）；批量每行一个导出 ZIP。
- 反向解码：`internal/tools/qrx/decode.go` 自研纯 Go 解码器（Otsu / 自适应二值化、定位点识别、仿射采样、BCH 格式纠错、Reed-Solomon 纠错、数字/字母数字/字节/ECI 段解析，UTF-8 失败回退 GBK）；支持 PNG / JPEG / GIF、旋转与局部遮挡（配合 H 级）。桌面端可从文件 / 剪贴板读图，Web 端可粘贴图片 Base64 / data URI；Web 端同样支持浏览器文件选择 / 剪贴板选图作为 Logo 或解码输入，PNG 保存触发浏览器下载。
- 颜色与校验：前景 / 背景色实时色块预览、无效颜色明确报错并规范化输出；PNG 按自定义颜色与 Logo 合成（Logo 预乘 alpha 正确合成），带 Logo 的 PNG 已验证可被解码器读出。
- 体积：解码器不引入第三方二维码库；不设 6 MiB 硬性上限，构建仍输出 Web wasm gzip 体积。

## 4.7 文本 diff

| 深度规格 | 验收标准 |
| --- | --- |
| 行级 + 词级双视图；忽略空白 / 大小写；输出 unified diff 可复制；大文件截断提示 | 两个一万行文件对比 < 500 ms |

**当前状态（v0.4.1）**：行级 Myers diff 与 unified diff 已上线；`LinesGuard` / `CharsGuard` 提供超时（默认 800 ms）、网格上限（8000 万格）、trace 内存上限（默认 32 MiB）与单侧 100 万项输入预检，回溯只保存每轮有效带（内存从 `O(D·N)` 降为 `O(D²)` 并计入预算），超限回退为整段删除 + 整段新增并提示；新增词级差异视图（`[-删除-]` / `{+新增+}`）与“忽略空白 / 忽略大小写”开关（词级视图对超大输入给出提示）。界面与 CLI 复用 `UnifiedFromLines` 基于已计算的受保护差异输出 unified diff，不重复执行无保护对比。

**体验升级（2026-12，见 §4.19）**：两侧输入 / 忽略选项变化后 220 ms 防抖自动比较（自动执行不写历史）并自动刷新全部结果；合计 > 256 KiB 清空过期结果、暂停自动比较并提示。桌面端新增并排双栏着色预览：删除浅红、新增浅绿、行内改动片段用更深词级色块，两侧各显示原文本行号，缺失对侧用弱底色占位；移动端改为单列（相同行只出现一次、改动行先红后绿）。新增「交换左右」、示例立即执行、清空取消待执行自动任务；输入 aria 标签与可见标签区分。旧 `[-删除-] / {+新增+}` 词级标记文本仅在着色预览省略（超 500 行或大输入 / 超限）时作为可复制兜底；行级与 unified 文本结果保持可复制。

## 4.7.1 日常工具：单位换算 / 颜色转换

| 工具 | 规格 | 验收标准 |
| --- | --- | --- |
| 单位换算 | 长度 / 重量 / 温度 / 数据存储（1024 进制）/ 时间 / 面积六类；选择类别与输入单位后列出该类全部单位结果；温度使用公式换算（非比例因子） | 输入 `100 米` 一次得到 km / cm / mm / mi / yd / ft / in / nmi 等全部结果，数值去尾 0 |
| 颜色转换 | 支持 `#RGB` / `#RRGGBB`（可省 `#`）/ `rgb(...)` / `hsl(...)`；输出 HEX / RGB / HSL / HSV；实时色块预览；随机颜色 | 输入 `#e11d48` 得到 `rgb(225, 29, 72)`，色块与输入一致；非法颜色给明确报错 |

**当前状态（v0.2.0）**：`internal/tools/unitx`、`internal/tools/colorx` 与对应页面已上线，接入侧栏「日常工具」分组、命令面板关键词、首页粘贴识别跳转与历史记录。

## 4.8 流水线 recipe（差异化功能）

把上面的工具串起来：`Base64 decode → gunzip → JSON 格式化 → 取某个字段`。

| 项 | 规格 |
| --- | --- |
| 结构 | 有序步骤列表，每步 = 工具 ID + 参数；每步可折叠查看中间结果 |
| 存储 | 本地保存（配置文件 / 浏览器本地存储）；配方可导出为字符串/URL 参数，纯静态站也能分享 |
| 执行 | 上一步输出 = 下一步输入；任意一步失败时停在原地并显示错误 |

**验收**：粘一段被压缩后的 Base64，一步看到解压后的 JSON 数组，且每步中间结果可见。

**当前状态（v0.4.1）**：已实现（`internal/tools/recipe` + 界面「流水线 Recipe」），支持 18 种操作、单步失败即停、导出 / 导入分享串；桌面端保存到用户偏好、Web 端保存到 `localStorage`；内置 4 套常用模板；支持把配方编码进 `?recipe=` 链接打开即恢复。资源边界：最多 32 步、单步参数 4 KiB、分享串 512 KiB、gzip 解压输出 32 MiB；载入已保存配方复用 `Validate` 校验；`sortLines` 改用 `sort.Strings`（O(n log n)）。

## 4.9 桌面截图（微信式，桌面专属）

像微信 `Alt+A` 一样：全局快捷键唤起 → 冻结屏幕 → 框选区域 → 标注 → 复制 / 保存。仅桌面端提供，Web 端入口置灰并标注“需桌面端”。跨平台可行性（Windows 高、macOS 中、Linux X11 中、Wayland 低、Web 不可行）与实现方案见 [docs/03-architecture.md](03-architecture.md) §3.3.1。

| 项 | 规格 |
| --- | --- |
| 触发 | 全局快捷键默认 `CmdOrCtrl+Shift+A`（避开微信 `Alt+A`，可在“设置”页用按键录制器修改 / 清除 / 恢复默认；用 `GlobalShortcut.RegisterWith` 描述用途以适配 Wayland 门户）；主窗口按钮 / 托盘菜单同入口；快捷键被占用时明确提示并可重设 |
| 设置与托盘 | 桌面“设置”页（侧栏底部常驻入口）：截图快捷键、唤醒 TOL 快捷键（默认 `Alt+Shift+T`，后台 / 托盘时恢复并聚焦主窗口）均可录制、撤销与恢复默认，偏好持久化；关闭窗口 / 最小化窗口时隐藏到系统托盘可分别开关；托盘图标左键恢复主窗口、右键菜单（显示主窗口 / 立即截图 / 退出 TOL）；macOS 点击 Dock 图标或应用重新激活且无可见窗口时同样恢复 |
| 冻结与覆盖层 | 触发瞬间捕获光标所在显示器的整屏图像；每屏一个无边框、透明、置顶全屏覆盖窗显示冻结图；选区外压暗约 50%，选框保持原亮度；显示选区尺寸与十字辅助线；支持拖动选区、方向键微调、`Shift` 等比、`Enter` / 双击确认、`Esc` 取消 |
| 标注 | 矩形、椭圆、箭头、画笔、马赛克（像素化强度可调）、文字、序号；颜色与线宽可选；撤销 / 重做（`Ctrl+Z` / `Ctrl+Shift+Z`）；确认前不修改原图 |
| 输出 | 默认复制为 PNG 到剪贴板并提示；`Ctrl+S` 保存文件（记住上次目录）；可选“贴到 TOL 窗口”；不加水印 |
| 多屏 / 缩放 | 支持多显示器、150% / 200% 缩放与负坐标虚拟桌面；选区与输出图像按 1:1 物理像素对齐 |
| 性能 | 触发到覆盖层可交互 < 150 ms；标注交互无明显掉帧；4K 单屏内存峰值 ≤ 4 × 单帧 RGBA |
| 隐私 | 全程本地，不上传、不写缓存；临时文件用完即删；DRM、密码框等系统保护内容遵循系统限制，不强行绕过 |

**验收**：
- 按热键 < 150 ms 出现压暗覆盖层，十字辅助线与像素放大镜立即出现在光标处（坐标 / HEX / RGB），按 `C` 复制颜色值；框选时实时显示 W×H，松开后在选区下方（放不下则在上面）出现工具栏，进入标注态；`Esc` / 右键 / 无选区单击后无残留窗口，焦点回到原应用。
- 截一段含密钥的代码，画箭头 + 打码后 `Ctrl+C`，粘贴到聊天软件得到带标注的 PNG；撤销两步能回到原图。
- 双屏 + 150% 缩放下选区与输出像素完全对齐，文字不发虚。
- 标注后可复制、保存或“钉图”：桌面出现置顶无边框浮窗显示带标注的截图，可拖动，双击 / 右键 / Esc 关闭，浮窗按钮可再次复制或保存。
- 缺少权限 / 捕获后端时给出可操作指引（如 macOS 跳转系统设置、Wayland 说明限制），不静默失败、不产出空白图。

**当前状态（v0.3.2，桌面）**：
- 设置与托盘：新增“设置”页（`ui/settings.go`，桌面内容在 `settings_desktop.go`，Web 端提示仅桌面可用）：`mgo.ShortcutRecorder` 录制截图 / 唤醒快捷键（录制期间暂停全局快捷键、与另一项冲突时拒绝并提示、注册失败显示原因、清除后即停用、恢复默认一键生效，偏好保存到 `hotkey.shot` / `hotkey.wake`）；托盘使用 `mygo.NewTray`（32×32 运行时生成图标），左键 `showMainWindow`（还原最小化并聚焦）、右键临时挂载菜单（显示主窗口 / 立即截图 / 退出）；`win.OnClose` / `win.OnMinimize` 按 `tray.close` / `tray.min` 偏好隐藏到托盘（托盘不可用时自动退回正常关闭，`OnBeforeQuit` 标记真正退出以便托盘退出放行）；`OnActivate` 在 macOS Dock 重新激活且无可见窗口时恢复窗口；引入 MyGo 自带 `locales/zh-Hans` 让原生控件与对话框跟随中文。
- 截图：桌面端注册全局热键 `CmdOrCtrl+Shift+A`（`GlobalShortcut.RegisterWith`，默认值可改）；触发时先隐藏自身主窗口（关闭覆盖层 / 失败后恢复，截图中不再出现 TOL 自身窗口），再按光标所在显示器抓取整屏（`platform.CaptureScreenAt`：Windows 纯 Go 调用 GDI `BitBlt` 直接读取屏幕 DC 物理像素，无 PowerShell 进程与黑框闪烁；macOS 预检屏幕录制权限后 `screencapture -R`，未授权给出系统设置路径提示；Linux X11 整屏抓取后按物理像素裁剪，新增 `maim` / `spectacle` / `xfce4-screenshooter` 后端，Wayland 优先 `grim -g` 区域抓取），覆盖层用无边框、置顶、定位窗口精确覆盖显示器 Bounds（支持负坐标虚拟桌面；不再用 `FullScreen`，避免 macOS 原生全屏动画 / 独立 Space 与 Linux 多屏错位），并为 macOS 菜单栏、任务栏预留工具栏 / 提示边距；由抓取图像实际尺寸与显示器 DIP 尺寸反推缩放比，非整数缩放（125% / 150%）下选区与输出 1:1 物理像素对齐；拖动框选全程实时显示蓝色选框与物理像素尺寸（不再等到松开才出现），Shift 等比，选区外 50% 压暗；选区四角 / 四边有手柄可拖拽缩放（有最小尺寸保护），切“移动”工具或在选区内拖动可平移，方向键微调（1px，Shift 10px）；矩形 / 椭圆（Shift 正方形 / 圆）/ 箭头（Shift 45°）/ 画笔 / 马赛克（块大小随线宽可调，覆盖层实时像素化，预览线宽按缩放比换算与导出一致）/ 序号（绘制数字）/ 文字（支持中文，画布使用系统字体）；撤销 / 重做（Ctrl+Z / Ctrl+Shift+Z）；Enter / 双击或 Ctrl+C 复制 PNG 到剪贴板，Ctrl+S 保存（默认文件名带时间戳、记住上次目录、保存对话框以覆盖层为父窗口避免被置顶窗遮挡、取消保存保留覆盖层），“贴到窗口”切到图片工具预览并聚焦主窗，Esc 取消；工具栏改为跟随亮 / 暗主题的两行紧凑布局（工具 / 撤销重做 / 复制保存取消 一行，颜色 / 线宽 / 贴到窗口 / 文字输入 一行），修复此前固定深色底 + 浅色主题控件导致按钮文字不可见、输入框撑满挤掉按钮的问题，且选中工具 / 颜色 / 线宽会实时高亮；底部显示操作提示与状态提示；Web 端说明仅桌面可用并提供桌面版下载链接。
- 微信式交互增强：未框选时跟随指针绘制 9×9 像素放大镜（中心像素白框、坐标、HEX、RGB），按 `C` 把 `#RRGGBB` 复制到剪贴板并在底部提示“已复制颜色”；工具栏改为图标按钮 + 悬停提示（`ant.Tooltip`），颜色 / 线宽 / 文字输入仅在选区确定后显示（文字输入框只在文字工具选中时出现，放置后自动清空并提示占位符，避免默认文本残留）；工具栏紧贴选区下方居中，下方放不下自动改放选区上方，上下都不够时停靠屏幕底部，拖动选区 / 缩放期间暂时隐藏；右键任意位置或未框选时单击（未拖动）直接退出截图，Shift 等比、方向键微调、移动工具拖动选区保持可用；序号取“现有最大序号 + 1”，撤销中间标注后不重号；新增 `Ctrl+Y` 重做；新增“钉图”：把合成结果钉成桌面置顶无边框浮窗（`ui/shot_pin.go`，位置对齐原选区并按显示器缩放换算 DIP、超大图等比限制在桌面 90% 内），拖动移动、双击 / 右键 / Esc / 右上角 ✕ 关闭，右上角 ⧉ 复制、⇩ 保存（复用保存目录偏好与系统对话框），< 120 DIP 的极窄图自动隐藏按钮；钉图后主窗口恢复规则与截图一致。
- 文字标注交互（v0.3.2）：点文字工具后直接在画布点击处弹出就地输入框并自动聚焦（无需再点输入框，可直接打字，中文与 Enter 提交 / Esc 取消），✓ / ✕ 按钮同步可点；输入框位置按屏幕宽高夹在可视区域内（靠右 / 下边缘自动向左 / 上让出，尺寸走主题间距）；已有草稿时再次点击画布先落字到原位置再在新位置继续输入，落字坐标整数物理像素对齐；未按 Enter 的草稿在点画布其他位置、切换工具、改颜色 / 线宽、撤销、复制、保存、贴到窗口、钉图前自动落字，不丢失也不悬空；重做仅恢复已撤销标注、保留当前草稿与输入框（不提前落字清空重做栈）；椭圆 / 箭头 / 画笔线条改用 `Painter.StrokePolyline` 整段绘制，曲线更连续、绘制性能更好。
- 文字导出：优先使用系统字体（Windows 微软雅黑、macOS 苹方、Linux Noto Sans CJK / 文泉驿 / DejaVu）；找不到可用字体时回退内置 5×7 点阵（ASCII 大写）。
- 当前边界：一次覆盖光标所在显示器，不支持跨显示器拖拽选区；Wayland 与系统截屏权限遵循系统限制；macOS 普通置顶窗位于系统菜单栏 / Dock 之下，工具栏与底部提示已让开对应区域，钉图浮窗同样位于系统菜单栏之下；钉图右键按微信“快速关闭”习惯直接关闭而不弹菜单；缺少捕获后端或权限时给出可操作提示。
- 子进程超时（v0.4.1）：Linux / macOS 抓屏外部命令统一经 `runCaptureCmd` 执行，超时 8 秒（`captureTimeout`）并返回 `ErrCaptureTimeout`；超时后 `startShot` 复位 `shotOpen`、恢复主窗口并提示「截图失败：抓屏命令超时」，不会让全局快捷键永久失效。

**不做（后续单独立项）**：OCR 识图与翻译（模型体积与成本高，系统/微信已内置）、滚动长截图（需滚动检测与拼接，Wayland 不可行）、录屏。

## 4.9.1 桌面布局规范（v0.3.1）

**原则**：桌面窗口（≥ 900 DIP）内容区让输入控件吃满可用宽度——除操作按钮外，单行输入框、下拉框、多行文本域都应撑满其所在行；操作按钮保持自身宽度并靠右排列；多个字段并排时平分整行并在窗口变窄时自动换行。

- `ui/responsive.go` 提供公共布局原语：`pageColumn`（桌面内容内边距 24 DIP，与顶栏左右对齐）、`inlineFieldRow`（桌面输入框 `Grow(1)` + `MinWidth(0)` 占满按钮之外宽度，移动端上下堆叠）、`fieldStyle`（字段容器桌面 `Grow(1)` / 移动端 `Fill`）
- 设置页：快捷键录制器为“左侧标签列 + 右侧满宽录制器（清除按钮贴右）”，移动端上下堆叠；错误提示跟随录制器列
- 多字段表单：Mock 四个字段（数量 / 种子 / 语言 / 格式）平分整行；哈希密码长度输入框占满“生成”按钮之外宽度；二维码前景 / 背景色输入左右平分、模板类型下拉满宽；Recipe 步骤类型下拉与参数输入框平分整行；时间 / 图片 / 单位 / JWT 表单沿用等宽字段列
- 页面重排：JSON 工作台将缩进 / 排序 / 非 ASCII 选项合为一行、操作按钮单独一行，对比区改为卡片；转义页按钮按用途分三行（常用解码 / Base64、Hex、Data URI、乱码修复 / Base32、HTML、GBK）避免落单；文本对比桌面端把选项与操作合并为一条工具栏；JWT 顶部令牌与验签密钥增加文字标签并收紧行高
- 导航与列表：桌面侧栏导航项文字左对齐、分组标题增加上间距，导航区独立滚动；首页历史记录行预览文字 `Grow(1)` 撑满，打开按钮靠右
- 验收：1600×1000 与默认 1200×840 桌面窗口下逐页检查无被按钮挤压的输入框、无落单按钮；390×844 手机视口（Web wasm）下各页单列堆叠、无横向溢出；桌面单测与六端交叉编译通过

## 4.10 通用体验基线与入口检查表

适用于所有工具页，与具体工具规格同等强制；原理见 `docs/02-product.md` §2.7。

| 检查项 | 可测试的验收标准 |
| --- | --- |
| 对标同类工具 | 每个功能在提交 / PR 中列出至少 2–3 个同类标杆工具及对比结论；核心动作体验不低于标杆最好一档，故意取舍要写明理由 |
| 空状态 | 首次进入有用途说明 + 「填入示例」按钮；不出现大片空白或只有占位符 |
| 粘贴即用 | 进入页面输入框即获得焦点；粘贴后自动识别或一次点击出结果 |
| 结果可复制 | 每个结果块都有复制按钮；点击后 1 秒内出现“已复制”反馈，复制内容与显示一致（不截断） |
| 错误可理解 | 报错包含位置（行:列或偏移）与修复提示；不出现裸异常、英文堆栈或静默失败 |
| 参数即时生效 | 改参数后立即刷新或点击主按钮一次即得结果；主操作在视觉上唯一且明显 |
| 大输入 | 超过阈值给出提示或进度；UI 在 1 秒内必须有反馈，不假死、不 OOM |
| 降级明确 | Web 上桌面专属能力置灰 + 原因 + 桌面版下载链接；禁用态不响应点击 |
| 入口三层 | 侧栏分类导航、首页粘贴即识别、命令面板（`Ctrl+K` / `Cmd+K`）均可到达；任一工具两步内可达 |
| 入口唯一 | 一个能力只有一个主页面；不存在两个功能重复的入口或重复实现 |
| 未完成不入口 | 规划中 / 未完成的功能不出现在可用导航中 |
| 键盘体验 | 常用操作有快捷键；清空 / 重置一键可达；`Esc` 关闭弹层不误触 |
| 两端一致 | 桌面端与 Web 端同功能操作路径一致；差异只来自明确的平台能力限制 |
| 手机可用 | Web 端在 390×844 等手机视口下：宽度 < 900 DIP 自动单栏，顶部栏可开菜单 / 切语言 / 切主题；工具页无横向溢出，输入框与按钮上下堆叠，长内容可滚动；菜单点击工具后自动收起；多行输入框点击任意位置可聚焦；切换工具页回到顶部 |

## 4.11 多语言（i18n）检查表

适用于所有页面与新文案，与 4.10 同等强制；产品要求见 `docs/02` §2.8，技术方案见 `docs/03` §3.7。

| 检查项 | 可测试的验收标准 |
| --- | --- |
| 语言覆盖 | 至少 `zh-Hans` 与 `en`；每个页面两种语言都完整；不存在缺 key 显示裸 key 或中英混杂 |
| 默认与切换 | 默认跟随系统 / 浏览器语言，未支持语言回退简体中文；顶栏一键切换立即生效，当前输入与结果不丢失 |
| 偏好记忆 | 切换后刷新 / 重启仍保持所选语言 |
| 框架一致 | 切换语言后 `mygo.App.SetLocale` 与 `ant.Locale` 同步生效，原生控件文案一致 |
| 数据不翻译 | JSON / 编码 / 哈希 / diff / unified diff 等输出与语言无关，切换前后结果逐字节一致 |
| 报错本地化 | 错误提示、输入校验、密码强度、相对时间、复制反馈等随语言切换；位置信息与原文片段保留 |
| 命令面板 | 任一界面语言下，中文名、英文名、别名、拼音关键词都能命中对应工具 |
| 布局不截断 | 英文最长文案在按钮 / 侧栏 / 标签 / 表头不截断、不溢出；中英 × 亮暗四种组合检查通过 |
| 体积 | 不再设 wasm 6 MiB 硬性上限；构建输出 gzip 体积供观察，新文案仍集中管理并按语言打包 |
| 可维护 | 新文案走 `internal/i18n`，补齐全部语言；key 集合一致性测试通过；代码中无硬编码用户可见文案 |

## 4.12 扩展工具：ID 生成 / 条形码 / 证书解析

**当前状态（v0.3.3）**：三个新工具已上线，注册在侧栏对应分组、命令面板中英文关键词可检索、历史记录可重新打开输入（条形码 / 证书），桌面端与 Web 端（含 390×844 手机视口）布局一致。

### ID 生成（`internal/tools/idgen`）

- 类型：UUID v7（RFC 9562：48 位毫秒时间戳 + 版本位 `7` + RFC 4122 变体位 `10xx` + 随机位）、ULID（26 位 Crockford Base32，48 位毫秒时间戳 + 80 位随机数，可按时间排序）、NanoID（默认 21 位 URL 安全字母表，拒绝采样避免取模偏差，长度可配 1–128）。
- 交互：类型 / 数量（1–100）/ NanoID 长度（1–128）改动即时刷新，主按钮「生成」可重新生成一批；页面初始即有 5 条 ULID 结果，结果卡片可复制（走统一 `copyText` 带“已复制”轻提示）。
- 验收：格式、版本 / 变体位、时间戳还原、字母表、批量唯一性与非法参数 / 随机源不足报错均有单测；切换类型到 NanoID 后结果长度随配置变化；语言切换后文案即时更新。

### 条形码（`internal/tools/barcodex`）

- 制式：Code 128（可打印 ASCII 32–126，107 符号表；纯数字偶数位直接 Start C，其余在连续 4 位以上数字处自动切换 B/C，奇数位数字先 B 编一位再切 C；mod 103 校验；左右静区各 10 模块）、EAN-13（12 位自动补校验位 / 13 位校验，错误校验位报“最后一位应为 X”；首位数字通过左侧 6 位 L/G 奇偶排列表达；左静区 11、右静区 7 模块）。
- 输出：SVG 源码（可复制 / 保存 SVG）与 PNG 位图预览（点击可放大、可保存 PNG）；模块宽度 1–8 px、高度 24–240 px；字典型错误提示中文 / 英文对应（含非法字符位置）。
- 验收：单测校验符号表结构、Code 128 纯数字 / 混合 / 奇数位公式与校验值、EAN-13 校验位与 95 模块结构、SVG 宽度与 PNG 像素（静区为白、首模块为黑）；桌面与手机视口实测预览清晰、按钮与字段无溢出。

### 证书解析（`internal/tools/certx`）

- 输入：单张或多张 PEM 证书（私钥等非证书块忽略，兼容单张 DER）；错误分“空输入 / 未找到证书 / 第 N 张解析失败”。
- 输出：逐张展示主题、颁发者、序列号（十六进制）、有效期状态（有效剩余天数 / 已过期天数 / 尚未生效天数）、NotBefore / NotAfter（UTC RFC3339）、SAN（DNS / IP / Email）、公钥算法（RSA 位数 / ECDSA 曲线 / Ed25519）、签名算法、是否 CA / 自签名、SHA-1 与 SHA-256 冒号分隔指纹。
- 示例：内置 CN=TOL Sample 的 ECDSA P-256 自签 CA 证书（2024–2124，SAN `tol.local` / `cert.tol.local` / `127.0.0.1` / `dev@tol.local`），一键填入并解析；结果卡片可复制报告，切换语言后重新渲染标签与状态。
- 验收：单测覆盖示例证书全部字段与指纹、证书链 + 忽略私钥块、空 / 非证书 / 损坏证书报错、有效期状态边界；`ui/cert_test.go` 验证中英文报告标签与状态；桌面端与 Web 手机视口实测解析结果与布局。

**验收汇总**：`gofmt -l .` 为空，`go vet ./...`、`go test ./...`、`mygo vet .` 全绿；六端交叉编译通过；Web wasm gzip 约 6.04 MB（不再设 6 MiB 上限，仍由 `tools/pages` 输出体积）。

## 4.13 易用性优化：收藏 / 最近使用 / 快捷入口 / 清空 / 主操作快捷键（v0.3.4）

**对标同类产品**：

| 产品 | 可借鉴点 | TOL 的落地与取舍 |
| --- | --- | --- |
| it-tools | 工具收藏与最近使用、首页工具入口 | 侧栏每个工具行右侧 ☆ / ★ 一键收藏（最多 12 个），“收藏”“最近使用”分组置顶；首页输入为空时显示“快捷入口”（收藏 / 最近使用 / 首次使用时的常用推荐），输入内容后自动隐藏让位结果 |
| DevToys | Smart Detection、一键清空、键盘直达 | 首页“粘贴即识别”保留；主要输入页补齐「清空」；新增 `Ctrl/Cmd+Enter` 执行当前页主操作。Web 端系统剪贴板读取受浏览器权限与 MyGo 接口限制（`Clipboard.ReadText` 仅返回页面内缓存），未新增“从剪贴板粘贴”按钮，避免出现点了没反应 |
| CyberChef | 收藏 / 最近配方、自动执行 | Recipe 已有内置模板与输入变化即时重算；收藏与最近使用扩展到全部工具并进入命令面板排序 |
| uTools / Raycast | 最近使用置顶、命令面板动作 | 命令面板动态排序：收藏（带 ★ 前缀）→ 最近使用（带“最近使用”前缀）→ 其余注册表顺序；当前工具页额外提供“收藏 / 取消收藏当前工具”与“执行当前工具的主操作”（显示 `Ctrl+Enter` / `⌘↩` 快捷键提示） |

**当前状态（v0.3.4）**：桌面端与 Web 端（含 390×844 手机视口）均已生效，偏好跨会话持久化。

### 收藏与最近使用（`ui/favorites.go`）

- 侧栏每行工具（含移动端整屏菜单）右侧为 ☆ / ★ 按钮，带 `ant.Tooltip` 与 `aria-label`（“收藏此工具 / 取消收藏”）；点击后顶部轻提示“已加入收藏：X / 已取消收藏：X”（1.5 秒）。
- 收藏最多 12 个，新收藏排最前；取消后重新收藏会回到最前。达到上限后再收藏新工具会提示“收藏已达上限（12 个），请先取消一个再收藏”，不会静默挤掉已有收藏。侧栏“收藏”分组置顶展示实心 ★ 行；收藏超过侧栏高度时随导航区滚动。
- 打开任意已注册工具页自动记入最近使用（最多 6 个，最新在前、去重，排除首页 / 设置页）；侧栏“最近使用”分组只显示未收藏的最近工具，避免与“收藏”重复。
- 持久化：桌面写入偏好文件、Web 写入 localStorage，key 为 `fav_tools.v1` / `recent_tools.v1`；读取时过滤已下线 / 未知 ID、去重并截断（`parseToolList`），旧数据不会污染导航。
- 侧栏导航内容右侧留出 `t.Space(2)`（8 DIP）：ScrollView 的滚动条浮在内容之上，不留边时行尾星标会被滚动条覆盖导致点击无响应（Xvfb 实测发现并修复）。

### 首页快捷入口（`ui/home.go`）

- 首页输入为空时展示“快捷入口”卡片：有收藏 / 最近记录时分别显示“收藏（★ 工具名）”与“最近使用”行按钮；最近使用行自动排除已在收藏行的工具（`quickAccessRows`），两组不重复，若最近工具全部已收藏则只显示收藏行；首次使用（两者都空）显示常用推荐：JSON 工作台、时间戳、哈希与生成、转义与编解码、正则测试、二维码；点击直接跳转工具页。
- 输入非空时卡片自动隐藏，只展示识别结果、多视角结果与历史记录，不干扰粘贴处理。

### 命令面板增强（`ui/app.go` `commandItems`）

- 条目改为动态生成（随选中页、收藏 / 最近信号刷新）：收藏工具最前、最近使用其次、其余保持原顺序；收藏条目 Detail 前加 `★ `，最近条目 Detail 前加“最近使用 · ”（英文 Recent）。
- 当前页为工具页时增加两条动作：`action:fav`（收藏 / 取消收藏当前工具，标题随状态切换）、`action:primary`（执行当前工具的主操作，显示 `Ctrl/Cmd+Enter` 快捷键）。

### 一键清空与主操作快捷键

- `App.clearButton` 统一渲染「清空」按钮：输入框恢复占位符，同时清除对应结果 / 错误信号及页面附属状态（如二维码 PNG 缓存、`lastEscOp` / `lastConvOp` / `lastCompOp` / `lastJWT` / `lastRegex` 等）。覆盖首页（仅清输入，保留历史记录）、JSON、转义、格式转换、命名风格、Recipe、二维码、JWT、时间戳（一并清空复用同一输入的多时区结果）、哈希、条形码、正则、文本对比、Compose、颜色、单位换算、URL/CIDR；证书页原有清空按钮保留。
- `Ctrl/Cmd+Enter`（`mgo.Shortcut(mgo.Cmd, mgo.KeyEnter)`）执行当前页主操作，与主按钮行为一致：JSON 格式化、转义按上次操作（默认去转义）、格式转换按上次操作（默认 JSON→YAML）、命名转换、Recipe 运行、URL/CIDR（优先有内容的输入）、二维码生成、JWT 解码、时间转换、哈希计算、ID 生成、条形码生成、证书解析、正则查找、文本对比、Mock 生成、Compose 转换、单位换算、颜色转换；文本输入为空时跳过，不弹错误。命令面板打开期间不触发，多行输入框内不会插入换行。

### 验收

- `ui/favorites_test.go`：`parseToolList` 过滤未知 ID / 去重 / 截断；`toggleToolID` 新增置前、取消、取消后再收藏回到最前；`pushRecentID` 去重与上限截断；`orderToolIDs` 收藏→最近→其余；`recentWithoutFavorites`；`quickAccessRows` 首次推荐 / 收藏不重复出现在最近 / 全收藏不回退推荐 / 仅最近保持顺序；`commandItems` 收藏 ★ 与最近前缀顺序、`action:fav` 标题随收藏态切换、`action:primary` 快捷键为 `Ctrl/Cmd+Enter`、首页不出现当前工具动作；`hasPrimaryAction` 覆盖范围。
- `gofmt -l .` 为空，`go vet ./...`、`go test -count=1 ./...`、`mygo vet .` 全绿；六端交叉编译（linux/amd64、linux/arm64、windows/amd64、darwin/amd64、darwin/arm64、js/wasm）通过。
- Xvfb 1600×1000 桌面实测：侧栏点 ☆ 出现“已加入收藏：格式转换”提示、收藏分组与首页快捷入口同步更新；点 ★ 取消收藏并移除；首次进入首页显示“常用工具”推荐；命令面板中收藏带 ★、最近使用其次、当前 JSON 页出现“收藏当前工具”“执行当前工具的主操作 Ctrl+Enter”；JSON 填示例后按 `Ctrl+Enter` 输出格式化结果且输入未被改写；点「清空」输入恢复占位符且结果卡片消失。
- Playwright 390×844 手机视口 Web 实测：各页 `scrollWidth=390` 无横向溢出；整屏菜单星标位于滚动条左侧、点击收藏出现“Added to favorites: JSON Workbench”提示；刷新后首页快捷入口仍显示“Favorites ★ JSON Workbench”（localStorage `tol:fav_tools.v1`），命令面板收藏项带 ★；wasm gzip 6,357,613 字节（约 6.06 MB）。

## 4.14 功能补全：文本处理 / 进制转换 / 加密工具与工具深链接（v0.4.0）

**对标同类产品**：

| 产品 | 可借鉴点 | TOL 的落地与取舍 |
| --- | --- | --- |
| DevToys | 文本分析器（字符 / 单词 / 行 / 阅读时间）、去重排序、全半角、进制转换、AES/HMAC | 新增“文本处理”“进制转换”“加密工具”三个工具页；文本操作结果可“用作输入”串联处理，进制转换实时显示各进制大数结果，加密全部本地完成 |
| it-tools | Text tools、List converter、Integer base converter、Encrypt/decrypt、HMAC generator、每个工具独立 URL | 文本覆盖统计 + 行处理 + 空白 / 符号 + 大小写 / 换行 + 查找替换；进制支持 2–36 任意进制大整数与 0x/0b/0o 自动识别；Web 端每个工具同步到 `?tool=<id>` 地址，可刷新 / 收藏 / 分享 |
| CyberChef | 链式处理、HMAC / AES 常用算子 | 文本处理可把输出回填为输入继续操作；HMAC 与 AES 本地计算；取舍：不引入额外加密依赖，仅提供标准库 HMAC-SHA 与 AES-256-GCM（不含旧式 DES/RC4 等不安全算法） |
| 在线开发者工具站 | 字数统计、去重排序、大小写 / 全半角、进制转换、HMAC、AES 加解密 | 入口统一到工具页并接入收藏 / 最近使用 / 命令面板；错误定位到字符位置或给出可理解的中英文提示 |

**当前状态（v0.4.0）**：共 24 个工具入口；桌面端与 Web 端（含 390×844 手机视口）均已生效。

### 文本处理（`internal/tools/textx` + `ui/text.go`）

- 输入文本实时显示统计卡片：字符数、不含空白字符数、UTF-8 字节数、行数（末尾换行不额外算一行）、非空行数、英文 / 数字单词数、汉字数、按中文 300 字/分 + 单词 200/分估算的阅读秒数。
- 行处理：去空行、去重（保留首次出现）、忽略大小写去重、升序 / 降序 / 按长度排序（同长度按字典序）、反转行序；行操作统一换行并在原文本以换行结尾时保留结尾换行。
- 空白与符号：去首尾空白、去行尾空格、合并行内空白、去除 UTF-8 BOM、全角 → 半角（U+FF01–FF5E 与 U+3000）、半角 → 全角。
- 大小写与换行：全部大写 / 小写、标题格式（按单词首字母大写，中文等非拉丁字符不受影响）、反转文本（按 rune）、CRLF → LF、LF → CRLF。
- 查找与替换：普通替换默认区分大小写，可勾选忽略大小写（`(?i)` 字面量匹配，`$` 等替换字符按字面量处理）；空查找或空输入时不产生结果。
- 结果卡片提供“复制结果”和“用作输入”（把输出回填输入并清空结果，继续串行处理）；清空按钮同时清空输入、结果、查找 / 替换文本与忽略大小写选项；操作与替换会写入历史记录，可重新打开恢复输入。
- 首页“粘贴即识别”的纯文本动作增加“文本处理”（`openWith("text", …)` 带入内容）。

### 进制转换（`internal/tools/basex` + `ui/base.go`）

- 输入进制下拉：自动识别（默认）、2、8、10、16、36；自动模式下 `0x` / `0b` / `0o` 前缀按对应进制解析，否则按十进制。
- 输入支持正负号、空格 / 制表符 / 下划线分隔（如 `0b1010_1010`、`1 000 000`），显式进制与匹配前缀可同时使用；数字长度上限 4096 位。
- 使用 `math/big` 精确解析与输出，不受 64 位限制；结果实时并列显示二进制 / 八进制 / 十进制 / 十六进制 / 三十六进制（字母大写）。
- 错误给出可理解提示：空输入、进制越界（2–36）、缺数字、非法字符（指出第几个字符及字符本身）、超长；支持“填入示例”（`0x2A`）与一键清空。

### 加密工具（`internal/tools/cryptox` + `ui/crypto.go`）

- HMAC 签名：算法 SHA-256（默认）/ SHA-512 / SHA-1 / MD5；密钥与消息内容填写后实时输出 HEX 与 Base64 两种摘要，支持清空；算法切换即时重算。
- AES-256-GCM：口令任意字符串，本地经 SHA-256 派生 256 位密钥；加密使用 `crypto/rand` 随机 12 字节 nonce，输出 Base64（nonce + 密文 + 认证标签），相同明文每次密文不同；解密对错误口令、非法 Base64、过短密文或篡改数据统一提示“解密失败：密文格式无效、口令错误或数据被篡改”。
- “生成随机口令”按钮生成 32 字节随机密钥（URL-safe Base64）；提供“加密”（主按钮，`Ctrl/Cmd+Enter` 执行）、“解密”与清空按钮；页面说明所有运算在本地完成，不上传输入或密钥。加密输入不写入历史记录，避免把密钥 / 明文留在历史摘要中。
- 说明与取舍：不复刻过时的 DES / 3DES / RC4 / ECB 等弱算法，避免给出错误的安全示范。

### 工具深链接（`internal/platform` `SetURLParam` + `ui/app.go`）

- Web 端：`navigate` 切换工具时用 `history.replaceState` 把地址更新为 `?tool=<id>`（首页 / 设置页移除 `tool` 参数，切换离开 Recipe 时移除 `recipe` 参数，保留其它 query 参数与 hash，不刷新页面也不新增浏览历史）；桌面端 `SetURLParam` 为空操作。
- 启动时读取 `?tool=<id>`：合法且已注册的工具直接作为初始页并记入最近使用；未知 ID 忽略并回到首页。带合法 `?recipe=<分享串>` 的链接在未指定工具（或工具非法）时默认打开流水线 Recipe 页并载入配方；无效 `recipe` 仍回到首页。工具参数优先于 recipe 参数，避免分享串覆盖显式指定的工具。
- 刷新页面保持当前工具页，便于收藏 / 分享直达同一工具。

### 验收

- `internal/tools/textx`、`basex`、`cryptox` 单测覆盖：文本统计（中英文 / 多字节 / 空文本 / 行数）、全部文本操作与替换边界（`$` 字面量、忽略大小写、空查找、尾换行）；进制解析自动前缀 / 分隔符 / 负数 / 超大整数 / 各种错误与字符位置；HMAC RFC 4231 / RFC 2202 测试向量、AES-GCM 随机 nonce / 往返 / 篡改 / 错误口令 / 空明文、随机密钥；`detect` 纯文本动作包含文本处理；`favorites_test` 更新主操作覆盖 crypto。
- `gofmt -l .` 为空，`go vet ./...`、`go test -count=1 ./...`、`mygo vet .` 全绿；六端交叉编译（linux/amd64、linux/arm64、windows/amd64、darwin/amd64、darwin/arm64、js/wasm）通过。
- Playwright Web 实测：`?tool=text` / `?tool=base` / `?tool=crypto` 直达对应工具页且刷新保持；`?tool=nope` 回退首页；`?recipe=tol-recipe:v1:…` 直接打开 Recipe 页，`?recipe=bad` 回退首页；命令面板搜索 `crypto` 回车后地址更新为 `?tool=crypto`，搜索 `进制转换` 在桌面端可直达；进制输入 `0xFF` 实时得到 `11111111 / 377 / 255 / FF / 73`；HMAC（key=`key`，消息 `The quick brown fox jumps over the lazy dog`）得到 HEX `f7bc83f430538424b13298e6aa6fb143ef4d59a14946175997479dbc2d1a3cd8`；AES 输入 `hello 世界` 点击 / 按 `Ctrl+Enter` 加密后复制密文、粘贴并解密恢复原文；文本示例统计为 53 字符 / 35 不含空白 / 71 字节 / 6 行（5 非空）/ 9 单词 / 2 汉字 / 4 秒，去重结果正确；390×844 手机视口文本处理、进制转换、加密工具页 `scrollWidth=390` 无横向溢出。
- Xvfb 1600×1000 桌面实测：首页与侧栏出现“进制转换 / 文本处理 / 加密工具”，命令面板搜索“进制转换”显示条目并回车打开页面；进制页与加密页布局正常、下拉与标签不截断。
- 文档同步：`README.md`、`AGENTS.md`、`docs/02-product.md`、`docs/03-architecture.md`、`docs/04-feature-specs.md`、`docs/05-roadmap.md`；`mygo.json` 版本升至 `0.4.0`；Web wasm gzip 约 6.11 MB（`mygo build -platform web` 后由 `tools/pages` 输出）。

## 4.15 代码审查修复：安全 / 精度 / 资源边界 / 平台细节（v0.4.1）

针对全仓代码审查列出的高 / 中 / 低优先级问题逐项修复，并补充回归测试：

| 审查问题 | 修复内容 |
| --- | --- |
| 切换语言重新随机生成密码 | `refreshOutputs` 不再调用 `runPassword`，改走 `refreshPasswordTexts`：只重算 `pwScore` 并重译 `pwErrRaw`，已生成 / 已复制的密码保持不变 |
| JWT 验签算法混淆 | `jwtx.Verify(token, key, expectedAlg)` 要求显式期望算法，header `alg` 必须完全一致；HMAC 系列拒绝含 PEM 标记的密钥；签发同规则；新增「验签算法」下拉与 `jwtVerifyAlg` 信号，生成密钥对时同步选择 |
| 转换器接受尾随垃圾 | `decodeJSON` 在首个完整值后用 `Decode` 校验 `io.EOF`，尾随内容返回 `err.convert.trailing`，覆盖 YAML / CSV / SQL / XML / TOML / INI / ENV / query 等所有转换 |
| 大数字转换丢精度 | 去掉 `normalize` 的 `int64/float64` 转换，全流程保留 `json.Number`：JSON→YAML 用 `yaml.Node` 保留原写法并按整数 / 浮点打标，CSV / SQL / TOML / XML / INI / ENV 输出原始十进制 |
| JWT 令牌明文进历史 | `historyAllowed("jwt") == false`，`newHistoryItem` / `saveHistory` 拒绝记录；`decodeHistory` 过滤旧记录并在 `loadHistory` 时回写清理（或删除空 key） |
| GBK 自动解码误伤 ASCII / 误判大数 | 纯 ASCII 文本原样返回；连续无前缀十六进制需 ≥4 字节且解码无替换字符才按 Hex；Base64 仅在显式填充 / URL 安全字符或同时含多类字符时尝试 |
| diff 回溯内存 `O(D·N)` | `myers` 与 `myersLimited` 改为 `traceBand` 有效带快照（`O(D²)`）；`Limit.MaxBytes` 默认 32 MiB、单侧 `maxDiffItems=1_000_000` 预检；UI / CLI 用 `UnifiedFromLines` 复用受保护差异 |
| JSON Schema 数字 / 去重 / 布尔子 schema 误判 | `jsonEqual` 用 `big.Rat` 精确比较数字、`canonicalKey` 无截断递归比较；`uniqueItems` 用规范键；`validateAny` / `subValidateAny` 支持 `true` / `false` 子 schema（properties / items / additionalItems / allOf / anyOf / oneOf / not / `$ref`）；结构对比也改用 `jsonEqual` |
| 零宽正则匹配无上限 | `regexx.MaxMatches = 10_000`，RE2 请求 `MaxMatches+1` 探测截断，PCRE 计数到上限停止；`Result.Truncated` 驱动界面提示 |
| Recipe 资源边界 | `MaxSteps=32`、`MaxStepArgBytes=4096`、`MaxShareBytes=512 KiB`、`MaxDecompressBytes=32 MiB`（`io.LimitReader` + 超限报错）；`Validate` 用于分享串、已保存配方与步骤校验；`sortLines` 改 `sort.Strings`；步骤已满时界面提示 |
| 抓屏命令无超时 | 新增 `runCaptureCmd` 与 `captureTimeout=8s`，Darwin / Linux 抓屏统一带 `context.WithTimeout`，`ErrCaptureTimeout` 本地化并在 `startShot` 恢复主窗口 |
| Web 文件选择无上限 / 回调泄漏 | 读取前检查 `file.size` 与 `Uint8Array` 长度上限 `MaxReadFileBytes=64 MiB`；`onChange` / `onCancel` 共享幂等清理（移除隐藏 input 并释放 `js.Func`），异常路径也释放；读取失败 / 权限错误使用 i18n key |
| CLI 参数解析与静默默认值 | 新增 `boolCLIFlags`（`sort` / `favicon` / `hidden`）不再吞后续位置参数；支持 `-name=value`、`--` 与负数取值；`intFlag` / `int64Flag` / `rangeFlag` 对非法数字、缺值、越界返回明确错误（mock / image / qr） |
| 发布流水线凭证与权限 | 顶层 `permissions: {}`，各 job 最小权限（元数据读、上传写、Pages 写 + OIDC）；所有 Actions 固定到 commit SHA；Homebrew / Scoop 推送改用临时 `GIT_ASKPASS`（脚本不含 token，从 `GIT_PUSH_TOKEN` 读取，trap 清理）替代 URL 拼接 token |
| 平台错误英文直出 | 哨兵错误改为 `keyError`（实现 `Error` / `Localize`，保持 `errors.Is` 可用）；文件过大 / 非文件 / 读取失败 / 剪贴板失败 / 存储写入失败 / 抓屏缺失等改用 `i18n.E` key，中英文同步 |
| 低优先级细节 | 点阵字体非 ASCII 统一回退 `?`；`imgx` / `qrx` 显式注册 `image/gif`；图片结果扩展名按 `info.Format` 生成；`namingx.To` 未知风格报错；`AGENTS.md` 状态同步至 M1–M15 |
| 测试缺口 | 新增 `ui/review_fix_test.go`、`internal/cli/cli_test.go`、`internal/platform/errors_test.go`、`internal/platform/capture_other_test.go`、`internal/tools/shotx/font_test.go`，并补充 convertx / escape / namingx / regexx / diffx / jsonx / recipe / imgx 回归测试 |

**验收**：`gofmt -l .` 为空，`go vet ./...`、`go test -count=1 ./...`、`mygo vet .` 全绿；六端交叉编译（linux/amd64、linux/arm64、windows/amd64、darwin/amd64、darwin/arm64、js/wasm）通过；Web 构建 `wasm gzip 6,430,408 字节（约 6.13 MB）`；Playwright 实测旧 `tol:history.v1` 中明文 JWT 在页面加载后被清理并保留普通记录，JWT 页桌面 1366 与 390×844 手机视口均无横向溢出、验签算法下拉（HS256）完整显示，填入 HS256 令牌与密钥验签显示“签名校验通过（HS256）”；Web 图片页选择文件后隐藏 input 已清理；CLI 实测 `tol image icon.png --favicon -o …` 正确识别布尔开关、非法 `-n abc` 返回中文错误、负 seed 正常生成、`tol diff` 正常输出。

## 4.16 体验对标：正则工作台实时高亮与捕获组

**调研日期**：2026-12-20。目标是按 `docs/02` §2.7 的「每个功能的体验不得落后于同类标杆」逐项核对，先解决正则页「只输出文本清单、看不到匹配在哪里」的最明显差距。

**网上调研（实际访问并核对的页面）**：

- [regex101](https://regex101.com/) 与 [Regex Editor 文档](https://docs.regex101.com/application/)：把 Match / Substitution / Extraction / Unit Tests 分模式；在输入上高亮命中，Match Information 与高亮联动展示每条匹配及捕获组；[捕获组文档](https://docs.regex101.com/editor/groups/)区分完整匹配、命名组、未参与匹配的组；[Pattern and flags 文档](https://docs.regex101.com/editor/pattern-and-flags/)明确 i（忽略大小写）、m（多行锚点）、s（点号跨行）的语义；[代码与导出文档](https://docs.regex101.com/editor/code-and-export/)说明代码生成会携带 pattern、flags 与测试文本，并可导出匹配。[Privacy and local processing](https://docs.regex101.com/application/privacy/)说明匹配与替换在本地浏览器执行，只有云保存 / 发布等会发送数据。
- [DevToys 官网](https://devtoys.app/)：主打本地离线、免登录的开发者工具箱与 Smart Detection，工具清单把 Regular Expression 列在 Testers，并有成熟的桌面控件（Rich code editor、浅深主题、响应式）。
- [RegExr](https://regexr.com/)：调研当天官网显示「Temporarily Offline」维护页，因此**不把其当前交互作为已核实的对比证据**；仅把它历史上「浏览器内即时匹配高亮」的定位列为基线参考。

**对比与落地**：

| 体验点 | 标杆做法（已核实） | TOL 本轮落地 | 结论 |
| --- | --- | --- | --- |
| 修改即反馈 | regex101 的编辑器、高亮、匹配信息联动 | 改表达式 / 测试文本 / 替换串 / i·m·s 标志 / PCRE → 160 ms 防抖自动重算；空表达式立即清空旧结果，避免过期高亮 | 持平；离线优先且无需点「匹配」也能看到结果 |
| 在输入中定位 | regex101 高亮输入并把命中关联到 Match Information | `mgo.Spans` 在原文内用主题成功色高亮全部命中，当前匹配用选区色；上一处 / 下一处循环；零宽命中用 ∅ 可见标记 | 持平；零宽命中可见性是额外改进 |
| 捕获组 | regex101 展示 full match、命名组、未参与匹配的组与对应高亮 | 捕获组表格含 `$0` / 命名组 / `$n`、内容、行列位置；未参与匹配明确标出；长值显示截断并说明可复制完整值 | 持平核心信息；省略了单独的 Match Information 侧栏（窄屏更省空间） |
| 标志与代码 | regex101 提供各引擎的标志选择；代码生成包含 flags | i / m / s 在 RE2（内联标志）与 PCRE（regexp2 选项）一致生效，替换沿用；Go / JS / Python 生成代码同步带上所选标志 | 持平核心用法；仅保留两种引擎，不追求多 flavor |
| 复制与保留上下文 | regex101 支持复制当前匹配、代码，并导出多种格式 | 一键复制当前匹配、当前捕获组（不截断）、全部完整匹配；替换结果 / 替换为空 / 零宽 / 截断均有明确状态 | 持平常用复制；结构化 JSON/CSV 导出留作后续，不虚报已完成 |
| 大输入与大命中量 | regex101 面向大输入的工作区 | 工具层仍单次最多保留 10,000 条；界面最多高亮 / 浏览前 500 条匹配，输入 > 16 KiB 时省略整段高亮但保留当前匹配表格与全部复制；仍用 160 ms 防抖 | 故意取舍：先保证 WASM 单线程不卡顿，并在界面明确告知；不声称对大输入达到 regex101 的全部能力 |

**有意不做（本轮范围边界）**：多 flavor / 单元测试套件 / 调试器 / 语法图解 / AI 解释 / 云工作区 / JSON·CSV 匹配导出。理由：前三项需要独立的解析、可视化或服务能力，与 TOL「本地优先、同一套纯 Go、Web 单线程」的边界冲突；TOL 已有的 Recipe、文本处理与各格式转换承担一部分提取 / 后续编辑场景。上述取舍不影响本轮对「实时高亮、捕获组、复制、标志」四条核心体验的补齐。

**实现与边界**：

- 工具层 `internal/tools/regexx` 新增 `Options{PCRE, IgnoreCase, Multiline, DotAll}`、`FindWithOptions`、`ReplaceWithOptions`、`CodeWithOptions`；旧 `Find / Replace / FindOpt / ReplaceOpt / Code` 保持兼容。RE2 的 `(?ims)` 与 PCRE 的 IgnoreCase / Multiline / Singleline 一一对应，替换与代码生成不丢标志。
- 界面层 `ui/regex.go` 新增结构化 `regexViewState`（只保存本次快照，自动重算不写历史）；命中高亮为纯展示分段 `regexHighlightSegments`（重叠 / 越界匹配安全跳过）；分组复制不截断；长值只截断表格显示并给出说明。
- 自动重算在 Web 单线程下仍可能在最坏 PCRE 回溯时占用到 2 秒超时；明确写了提示并保持手动「匹配 / Ctrl+Cmd+Enter」作为即时入口。真实实现并未把 `regexp2` 移到后台线程（WASM 也没有线程可移），这是与多线程桌面标杆的已知差距，不在文档里伪装成已解决。

**验收证据**：

- `go test -count=1 ./internal/tools/regexx ./internal/i18n ./ui` 通过；新增 `TestFindWithOptionsFlags`、`TestPCREFindAndReplaceWithOptions`、`TestCodeGenerationWithFlags`，以及 `ui/regex_test.go` 的补齐输入 / 选中 / 零宽 / 重叠 / 行列换算 / 复制文本 / 结构化执行 / 错误恢复 / 自动防抖执行用例（`TestRegexScheduleAutoRunsWithCurrentFlags`）。
- MyGo Tester 无头渲染实测（1440×1000）：中文浅色显示 3 处匹配、蓝选区首条命中、组表格 `$0/$1/$2` 与位置，点「下一处」后摘要变成「当前第 2 / 3 处匹配」且高亮随选中切换；替换模式同时显示替换结果 `<name> <version>.1 <mode>` 和结果表格；切到英文 + 深色后文案与对比度正常；390×844 手机视口单列展示、无横向溢出。
- 实际浏览器 Web 构建（WASM，`?tool=regex` 直达）：在画布内输入 `(\w+)=(\w+)` 与 `name=tol version=0.1 mode=local`，无需点击即自动出现「共 3 处匹配」、高亮与捕获组表格；切到 390×844 视口无横向溢出，用 End 滚动到捕获组表格确认布局。页面顶栏读数为 `scrollWidth=390`。
- 预设现在会填入各自的示例（此前示例字段未被使用），避免先点预设再猜输入；`清空` 会取消尚未触发的自动重算。

## 4.17 体验对标：JSON 工作台即时反馈与错误定位

**调研日期**：2026-12-20。JSON 工作台是首屏最高频入口，按 `docs/02` §2.7 以 JSON Editor Online、json.cn、DevToys 为标杆逐项核对。

**网上调研（实际访问并核对的页面）**：

- [JSON Editor Online 首页](https://jsoneditoronline.org/) / [Features](https://jsoneditoronline.org/features/)：Text / Tree / Table 三种编辑模式；Format / Smart Format / Copy formatted；打开文档即校验是否合法 JSON，不是合法 JSON 时提示出错位置并在可能时自动修复；结构对比在数据层而不是文本层高亮差异；Transform / Query 有预览与向导；官方称支持最大 512 MB 文档，并可离线使用。
- [JSON Editor Online 文档/FAQ](https://jsoneditoronline.org/help/index.html)：代码模式粘贴后 Format / Copy formatted 一键完成；校验不通过会指出位置并可能提供 auto-repair；查询可写表达式后看预览再转换；Schema 校验问题同时内联展示与底部列表汇总，点击可定位。
- [JSON.cn](https://www.json.cn/)：JSON 在线解析、压缩转义、编辑器、排序、JSONPath、JSON5、转 JSON Schema / Go / TypeScript / Java 等形成一套常用入口，说明「校验 / 格式化 / 查询 / 转换」应在一个工作台内连贯完成，而不是每次开口令才看到结果。
- [DevToys 官网](https://devtoys.app/)：主打本地离线、Smart Detection、Rich code editor；工具清单含 JSON 格式化 / JSON↔YAML / JSON Array to Table / JSONPath Tester，印证桌面工具也要把常用格式操作做到即贴即用。

**对比与落地**：

| 体验点 | 标杆做法（已核实） | TOL 本轮落地 | 结论 |
| --- | --- | --- | --- |
| 即时校验 / 格式化 | JSON Editor Online 打开文档即校验；代码模式可 Format / Copy formatted | 220 ms 防抖自动执行当前操作，首次默认格式化；修改缩进 / Sort keys / Escape non-ASCII 仍沿用当前操作刷新；首页识别 JSON 后直达即出结果 | 持平即时反馈核心；本地优先无需点按钮，自动执行不写历史 |
| 把错误放在眼前 | JSON Editor Online 指出错误位置并可能自动修复；Schema 问题可点击定位 | 保留行列 + 标准细节，新增出错行片段与 `^`；长行居中裁切、Tab 展开、中文 / emoji 按显示宽度对齐；对比 / Schema 能在 A、B 两个输入中定位真正出错的一侧 | 错误上下文超过原规格；**未实现 auto-repair**，不声称追平 |
| 查询预览 | JSON Editor Online 的 Transform 有预览、向导、多查询语言 | jq 输入框一改就自动出结果（直接切到 jq 操作），不需要先点「执行 jq」；仍支持 previous jq 表达式 | 持平即时预览；暂不做多语言 / 向导，保留 jq 单语言 |
| 结果进入操作流 | JSON Editor Online 支持 Copy formatted / 可在文本模式继续编辑 | 每个结果显示「复制结果」；格式化 / 压缩结果新增「应用到输入」，可一键把规范结果回填后继续编辑 | 持平常用流程；**未实现** 语法高亮编辑器 / Tree / Table 模式 |
| 主结果首屏可见 | JSON Editor Online 双面板并排展示编辑与结果 | 主结果区上移到对比 / Schema 之前；移动端输入高度 10 → 6 行、B 面板 6 → 4 行；1440×1000 首屏同时看到输入、操作与结果，390×844 首屏可见结果标题与正文开头 | 为窄屏 / 纵向布局的取舍；不把原先把结果压在首屏以下的状态留着 |
| 大输入顺畅 | JSON Editor Online 宣称支持到 512 MB；DevToys 离线桌面处理 | 现有流式 Format / Minify / NDJSON 继续保留；自动运行设 256 KiB 上限，超过后立刻清掉过期结果并显示「已暂停自动更新」，点按钮仍可手动处理 | **故意取舍**：WASM 单线程不为每次输入冒险处理大文件；不宣称已与 JSON Editor Online 的 512 MB 浏览器体验等价 |

**有意不做 / 已知差距**：Tree / Table 结构化编辑、Smart Format 的紧凑排版、JsonRepair 自动修复、多查询语言（JMESPath / JSON Query / JSONPath）、查询向导、Schema 问题点击定位到源码、语法高亮编辑器。它们需要独立编辑器 / 解析器投入，其中云端或大文件内存模式与 TOL 本地优先 / WASM 边界冲突；本轮把高频「贴入→看见格式化 / 错误定位→回填继续」做顺，不虚报已追平全部能力。

**实现与边界**：

- `ui/json.go` 增加 `scheduleJSON` / `scheduleJSONJQ`（220 ms 防抖，读取当前操作；jq 强制切到 jq）、256 KiB 自动阈值（仅当前操作为 `struct_diff` / `schema` 时把 B 面板计入阈值）、`jsonAutoPaused` 暂停提示；运行沿用现有纯函数 `jsonx.*`，不把解析移入 UI。
- `clearJSONResult` 在输入清空 / 超限时清掉过期结果、错误、上下文并恢复暂停状态；`clearJSON` 取消待执行计时器和 `lastJSONOp`；`applyJSONResult` 幂等回填输入。
- 错误上下文用 `errors.As(err, *jsonx.SyntaxError)`，`jsonErrorExcerpt` 只做展示：140 显示列窗口、Tab 展开为 4 空格、`jsonDisplayWidth` 处理 CJK / emoji 占 2 列；不修改标准库原始错误细节。
- 结果区移到对比 / Schema 之前，移动端主输入 6 行 / B 输入 4 行；自动执行只对 ≤ 256 KiB 运行，显式操作不受自动上限影响。

**验收证据**：

- `ui/json_ux_test.go`：自动格式化不写历史；Sort keys 选项自动刷新；显式 Go struct 后输入变化继续自动重算；jq 输入自动切换到 jq；非法 JSON 自动报错并附正确行列与 `^`，修正后自动恢复；>256 KiB 暂停并清掉过期输出，缩小后可恢复；清空取消待执行自动运行；应用回填与长行 / Tab / CJK 检查；B 面板错误定位到 B 而非 A。
- MyGo Tester 无头实测（1440×1000 / 390×844）：在 "JSON 输入" 里实际键入紧凑 JSON 后 220 ms 自动出现格式化结果与「应用到输入」；在 "jq 表达式" 里键入 `.b` 后自动得到 22；错误页可见「出错位置 + 行 + ^」；>256 KiB 显示「已暂停自动更新」；中文浅色、英文深色布局均无截断；移动端无横向溢出且改为 6 行输入，首屏能看到结果区。
- 实际 WASM 浏览器（`?tool=json`，1440×1000）：点「填入示例」立即得到格式化结果；勾选「按键名排序」后无需再点格式化即重排输出；点「应用到输入」后主输入变为排序后的格式化 JSON；在 jq 输入框键入 `.id` 自动得到 `1024`；在 390×844 视口页面 `scrollWidth=390`，无横向溢出。
- 提交前验证：`gofmt -l .` 为空，`go vet ./...` / `go test -count=1 ./...` / `mygo vet .` 全绿，六端交叉编译通过；Web 构建 wasm gzip 6,627,940 字节（约 6.32 MB）。

## 4.18 体验对标：时间戳自动换算与逐格式复制

**调研日期**：2026-12-20。时间转换是首屏高频入口，按 `docs/02` §2.7 核对 Epoch Converter 与 Time.is。

**网上调研（实际访问并核对的页面）**：

- [Epoch Converter](https://www.epochconverter.com/)：明确支持秒（10 位）/ 毫秒（13 位）/ 微秒（16 位）/ 纳秒（19 位）时间戳互转；Timestamp to readable date 同时显示 UTC 与 local time；日期转时间戳接受 ISO 8601 / RFC 3339、D-M-Y、M/D/Y、Y-M-D、相对日期、RFC 5322、HTTP-date、RFC 9557 等输入；同时显示当前 Unix epoch 时间与各语言取时间 / 换算代码示例。
- [Time.is](https://time.is/)：以「精确现在时间」为中心，主屏同时列出东京 / 北京 / 巴黎 / 伦敦 / 纽约 / 洛杉矶等多个时区的当前时间，覆盖 7 百万+地点与 58 种语言，支持时区对照、时间差、Unix 时间转换等入口。它提供的是持续走动的「此刻」与跨时区扫读，不是时间戳批量换算工具。

**对比与落地**：

| 体验点 | 标杆做法（已核实） | TOL 本轮落地 | 结论 |
| --- | --- | --- | --- |
| 自动识别精度 | Epoch Converter 支持秒 / 毫秒 / 微秒 / 纳秒 | 原有 10 / 13 / 16 / 19 位自动识别、日期文本与 `now`、多行批量全部保留 | 持平核心精度；批量多行是同页额外能力 |
| 即时反馈 | Epoch Converter 提供表单式换算 | 主输入 / 雪花 ID / cron / 日期任一字段或时区选择变化后 200 ms 防抖自动重算；自动执行不写历史；生成序号保证清空后旧定时任务不回填；主输入 > 256 KiB 时清掉过期结果并暂停自动执行、保留显式按钮 | 在交互即时性上补齐并超过原「点按钮才出结果」；大输入沿用 JSON 工作台的暂停提示模式，保证 WASM 单线程不因每次输入而卡顿 |
| 逐格式复用 | Epoch Converter 并排展示 UTC / local 与多种时间戳 | 第一行有效时间独立成卡，逐项显示并一键复制 Unix 秒 / 毫秒 / 微秒 / 纳秒、UTC、本地时间、ISO 8601（UTC）；复制沿用统一 toast；纳秒用 `big.Int` 避免 2262 后溢出 | 补齐「任一格式一键复制」；数据值不随界面语言变化 |
| 时区并列 | Time.is 首屏并排多个时区，当前时间持续走动 | 原有 UTC + 本地 + 14 个自选常用时区；主输入或时区选择变化后自动重算，且不重复写历史；内置 tzdata 离线可用 | 持平核心对照；**故意不做**默认每秒走动的时钟（仅提供「填入当前时间戳」按钮），也不提供 7 百万地点搜索 |
| 多行 / 大数据 | Epoch Converter 单时间戳输入为主 | 一次粘贴混合 10 / 13 / 16 / 19 位、日期文本与 `now` 的多行结果，逐行独立；第一行有效项同时给快速复制卡 | 保留原有批量优势；不宣称比 Epoch Converter 支持更多日期输入格式 |

**有意不做 / 已知差距**：持续走动的精确时钟（Time.is 的主场景）、7 百万地点与时区搜索、时间差对照页、49 种以上时间输入格式、编程语言代码片段列表、日期选择器。TOL 仍以本地 / 离线 / 单页轻量为主，已覆盖日常「粘贴时间 → 立即看见 → 任选格式复制 → 多区域对照」；不把 Time.is 的实时钟或 Epoch Converter 的全面输入格式写成已具备。

**实现与边界**：

- `ui/time.go` 新增 `scheduleTimeRun`（按字段独立 generation 的 200 ms 防抖，自动调用在 `suppressHis` 包裹下运行）；`scheduleTime` 同时刷新已开启的 `timeZoneOut`，对超过 `256 KiB` 的主输入清空过期结果 / 多时区结果并置 `timeAutoPaused` 警告；`timeZone` 的 `SelectOf` 用 `OnChange` 直接重算；雪花 / cron / 日期字段同样接入自动刷新。
- `timeQuickFields` 只由纯标准库格式转换生成数据；`timeFirstValidInput` 跳过空行与无效行找到第一条有效时间；`timeUnixNanoString` 用大整数按 `tm.Unix()*1e9 + tm.Nanosecond()` 换算，覆盖负时间与 2262 年后。无效输入不渲染快速复制卡，避免给错误值。
- `clearTime` 取消待执行自动换算并清空主结果 / 多时区结果；`runSnow` 对 TrimSpace 后为空输入清空输出；`refreshOutputs` 在语言切换时补上原先缺失的多时区 / 日期重算。
- `Epoch Converter` 的部分输入格式（如 RFC 5322 / HTTP-date / RFC 9557）当前不支持；`Time.is` 的 tick 时钟与地点库不在本轮范围；文档已如实列出。

**验收证据**：

- `ui/time_ux_test.go`：`TestTimeQuickFieldsCopyEveryFormat` 校验 7 行值、ISO 8601、本地时区、2500 年 / 负时间的纳秒大整数；`TestTimeFirstValidInputSkipsBlankAndInvalidLines`；`TestTimeAutoRefreshAndZoneCoupling` 校验自动换算、多时区联动、清空取消定时且不写历史；`TestTimeAutoPauseForLargeInputAndResume` 校验 >256 KiB 暂停与恢复；`TestTimeSnowCronDateAutoRun` 校验雪花 / cron / 日期自动运行、无效输入报错、自动运行不写历史。
- MyGo Tester 无头实测（1440×1000 / 390×844）：真实聚焦「时间输入」键入 `1700028800` 后 200 ms 自动出现换算结果与 7 行快速复制卡，长值 `2023-11-15 06:13:20 UTC` 与 `1700028800000000000` 可见；非法输入后快速复制卡消失，改回有效值后重现；中文浅色 / 英文深色均无截断；390×844 下各行单列、复制按钮可点且无横向溢出。
- 实际 WASM 浏览器（`?tool=time`，1440×1000）：点「填入示例」立即得到 4 行批量换算与「逐格式一键复制」；在时间输入追加一行 `1700028800000` 后无需点按钮，结果自动多出一行。390×844 视口 `scrollWidth=390`，无横向溢出。
- 提交前验证：`gofmt -l .` 为空，`go vet ./...` / `go test -count=1 ./...` / `mygo vet .` 全绿，六端交叉编译通过；Web 构建 wasm gzip 6,637,010 字节（约 6.33 MB）。

## 4.19 体验对标：文本对比的实时重算与逐行着色

**调研日期**：2026-12-20。文本对比是「两段内容到底差在哪」的首屏高频场景，按 `docs/02` §2.7 核对 Diffchecker、VS Code 与 Beyond Compare。

**网上调研（实际访问并核对的页面）**：

- [Diffchecker](https://www.diffchecker.com/)：默认视图为 side-by-side，原文本在左、改动在右，删除红、新增绿、两侧一起滚动；另有 unified 单列（Git / 代码评审格式）；实时编辑器在任一文本输入后自动重算；支持调整粒度（Smart 自动选择、字符级、词级）、自定义忽略规则（时间戳 / 构建号 / 会话 ID 等）、语法高亮、逐变更合并 / 编辑、inline 评论、分享链接与导出 PDF；首页还能读取文件与多种对比类型（图片 / 文档 / Excel / 文件夹）。
- [Beyond Compare](https://www.scootersoftware.com/home)（页面版本 5.2.8）：桌面文件 / 文件夹 / 图片 / 表格对比，文本对比强调颜色编码与区段高亮、可选比较规则忽略不关心的差异；可在文本内置编辑器里编辑变更并合并 / 同步；v5.2 新增大纲、深色主题与自动换行等可读性能力。
- [VS Code — Source Control](https://code.visualstudio.com/docs/sourcecontrol/overview)：把逐文件更改的 diff 直接嵌进编辑器与源代码管理流程，保留编辑器行号、语法着色，并可在编辑器内导航 / 处理更改。

**对比与落地**：

| 体验点 | 标杆做法（已核实） | TOL 本轮落地 | 结论 |
| --- | --- | --- | --- |
| 默认视觉 | Diffchecker 默认双栏红 / 绿并可同步滚动；Beyond Compare 颜色编码、区段高亮、自动换行 | 桌面端双栏按行对齐（同处一滚动区，天然不会错位）；删除行浅红 / 新增行浅绿，行内更深色块标出词级改动；每侧保留各自原文行号与缺失行弱底占位；移动端单列先红后绿且不重复相同行 | 补齐到「一眼看出删改位置」档；**未做**代码语法着色与 Smart 精度自动选择 |
| 实时反馈 | Diffchecker 实时编辑器输入即重算 | 两侧输入或忽略选项变化后 220 ms 防抖自动比较，结果、统计与着色同步刷新；自动运行不写历史；交换 / 样例 / 显式按钮立即执行 | 持平核心交互；比原「必须先点对比」显著降低操作数 |
| 大输入与边界 | Diffchecker 宣称无文件大小上限；Beyond Compare 面向大文件 / 多格式 | 沿用 800 ms、8000 万格、trace 32 MiB 与 20,000 行文本兜底；两侧合计 > 256 KiB 自动比较暂停并清过期；着色预览仅在结果 ≤ 500 行且两侧合计 ≤ 200 KiB 时构建，否则提示并回退到完整可复制的文本结果 | **有界降级、不吹无上限**；在 wasm 单线程里优先不卡死 |
| 忽略规则 / 精度 | Diffchecker 可自定义忽略规则且可选 Smart / 字符 / 词；Beyond Compare 可设比较规则 | 保留「忽略空白 / 忽略大小写」两项即时开关；着色行内片段始终展示原文，行级配对口径按选项；未做自定义正则忽略 / Smart 自动粒度 | 部分落后，已在本节明示；不把未做的写成已具备 |
| 合并 / 协作 | Diffchecker 合并变更、行内评论、分享链接、PDF；Beyond Compare 接受 / 拒绝 / 合并与同步 | 本轮新增「交换左右」方便反向查看；**故意不做**编辑 / 合并 / 评论 / 分享 / PDF / 文件夹 / 图片 / Excel 对比 | 保持本地优先、轻量只读定位问题；复杂协作交给专门工具 |
| 文本复用 | Diffchecker unified；VS Code 编辑器内 diff | 行级 `+ / - / 空格` 文本与 unified diff 继续一键复制；移动端着色为单列统一视图；旧 `[-删除-] / {+新增+}` 标记文本仅在着色预览被省略时显示并复制，避免与着色卡重复 | 保留可复制结果，同时减少首屏重复信息 |

**有意不做 / 已知差距**：语法高亮（不引语言高亮依赖）、Smart 自动字符 / 词精度、自定义忽略规则列表或正则、合并与直接编辑、inline 评论、分享链接、PDF 导出、文件夹 / 图片 / Excel 对比、三栏合并视图。TOL 继续聚焦单页、离线、两段文本；本轮不宣称已追平 Diffchecker 的完整协作平台或 Beyond Compare 的多格式桌面能力。

**实现与边界**：

- `internal/tools/diffx/side.go` 新增纯结构化 `SideRows`：消费已受保护的 `Lines / LinesOpt` 结果，连续删除 / 新增按顺序配对；`SideCell` 带 `Present`、`LineNo`、`Text`、`Kind`、`Parts`；`sideInlineParts` 用 `Words` 生成词级片段；若词级切分不能逐字还原原文则整侧回退为整行标记，绝不显示另一侧文本或丢字符。单对改行合计 > 2 KiB 时不做无保护词级 Myers，只用整行底色高亮（长行仍完整可见）。
- `ui/diff.go`：`scheduleDiff` 独立 generation + 220 ms 防抖，自动调用包在 `suppressHis`；`clearDiff` 取消待执行任务并清空；`swapDiff` 交换两侧后立即重算；任一输入 / 选项变化都刷新；两个输入区新增独立 aria 标签（中文「原文 A 输入区 / 修改后 B 输入区」，英文对应）。`diffVisualCard` 桌面端双栏 `SideCell`（背景 + 行号 + 可选中 `Spans`）、移动端单列；`diffViewState{Omitted:true}` 时只提示并回退文本结果。只有着色预览不可用时才计算旧词级标记文本，并使用 400 ms 的 `WordsGuard` 上限；若同样超时则显示省略提示，行级 / unified 仍保留。
- 颜色只用主题的 `Danger / Success / Surface / SurfacePressed / TextMuted` 与透明度；间距用 `t.Space`；代码字体沿用现有等宽字体声明。大输入阈值 `256 KiB`、预览 ≤ 500 行 / ≤ 200 KiB、单对行内高亮 ≤ 2 KiB 均显式或写进实现说明；受保护文本渲染仍保留。
- `internal/i18n/catalog_v12.go` 新增中英文自动比较、暂停、交换、着色预览与其标题 / 列名 / 省略提示；`catalog_zh.go` / `catalog_en.go` 区分输入 aria 与可见标签。所有文案 key 双语言对齐。

**验收证据**：

- `internal/tools/diffx/side_test.go`：`TestSideRowsPairsChangedLinesAndNumbers` 校验成对改行、行内 Parts 与两侧原行号；`TestSideRowsEmptyAndOnlyOneSide` 校验单侧空文本；`TestSideRowsReconstructionForLopsidedBlock` 校验不对称增删块可逐字节拼回两侧原文且无双侧空行；`TestSideRowsSkipsInlineWorkForOverlongPairedLine` 校验 > 2 KiB 单对行不做词级切分。`diffx_test.go` 的 `TestWordsGuardMatchesWordsAndHonorsBudget` 校验 `WordsGuard` 与 `Words` 结果一致、极小预算下保底且保留全部词元。
- `ui/diff_ux_test.go`：`TestDiffAutoRunAndSideView` 校验自动比较、着色行与行内片段、不写历史且普通规模不重复计算旧词级文本；`TestDiffOptionsRefreshAutomatically` 校验忽略大小写后行归为相同且自动刷新不写历史；`TestDiffSwapAndClearCancelPending` 校验交换后的删增镜像与清空取消待执行任务；`TestDiffAutoPauseLargeAndResume` 校验 >256 KiB 暂停 / 恢复；`TestDiffVisualOmittedForManyRows` 校验超 500 行省略着色并保留可复制词级兜底文本；`TestDiffEmptyInputsClearResult` 校验空两侧清结果。
- MyGo Tester 实测（1440×1000 与 390×844，中文浅色 / 英文深色）：样例立即显示双栏删除浅红 / 新增浅绿、行内 `changed` 深绿、行号与缺失行占位；390×844 单列先 `− 2` 再 `+ 2`、无横向溢出；真实聚焦「原文 A 输入区 / 修改后 B 输入区」键入内容后 220 ms 自动出结果。旧词级标记文本卡在着色预览可用时不再重复展示。
- 实际 WASM 浏览器（`?tool=diff`，1440×1000）：点击「填入示例」立即出现统计与逐行着色；在原文追加 `line 6 from web` 后不点按钮，统计自动从「新增 2 / 删除 1」更新为「新增 2 / 删除 2」，新行自动着色并与右侧 `line 5` 行内配对；点击「交换左右」后输入与红 / 绿方向同步反转。390×844 视口 `scrollWidth=390`，无横向溢出。
- 提交前验证：`gofmt -l .` 为空，`go vet ./...` / `go test -count=1 ./...` / `mygo vet .` 全绿，六端交叉编译通过；Web 构建 wasm gzip 6,662,500 字节（约 6.35 MB）。
