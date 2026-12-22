# 做减法第二轮：分组合并、一页多工具拆页、结果区滚动、顶栏收敛、宽屏分栏 设计规格

日期：2026-12-22
状态：已确认（用户：五项「要做」，按本设计分三个提交落地）

## 目标

承接 Round 10（`docs/04` §4.55）评审留下的五项「继续减」：

1. 侧栏 9 个分组合并成 5 个（flow / dev / daily / media 各只有 1–2 个工具，折叠后仍是 9 行标题）。
2. 哈希 / 时间 / 转义 / URL 解析与 CIDR 等「一页多工具」拆成独立页面，按任务命名。
3. 结果区 `CodeBlock` 加 `MaxHeight` + 内部滚动（长结果仍然把页面撑得很长）。
4. 顶栏只留必要控件：密度与版本 Tag 进设置页，删标语。
5. ≥ 1100 DIP 时输入 / 结果左右分栏（对标 DevToys / CyberChef / JSON 格式化站）。

## ① 分组合并（`internal/registry` + `internal/i18n`）

26 个现有工具 + 7 个新页 = 33 个，5 个分组 key：`group.format / group.text / group.dev / group.generate / group.daily`。

| 分组 | 工具 |
| --- | --- |
| 格式与编码 `group.format` | json、convert、base、escape、urlparams |
| 文本与正则 `group.text` | text、diff、regex、naming |
| 网络与开发 `group.dev` | net、cidr、jwt、github、compose、cert、crypto、recipe |
| 时间与生成 `group.generate` | time、snowflake、cron、datecalc、hash、password、md5crack、id、mock |
| 日常与媒体 `group.daily` | vault、unit、color、qr、barcode、image、shot |

删除 `group.net / group.time / group.flow / group.media` 四个 key；`group.generate` 文案由「哈希与生成」改为「时间与生成」。`nav_groups.v1` 持久化按新 key 过滤（旧 key 自动失效）。命令面板不受影响（按工具关键词检索）。

## ② 拆页（7 个新工具 ID，均复用现有信号与运行函数）

| 新 ID | 名称 | 从哪一页拆出 | 保留的能力 |
| --- | --- | --- | --- |
| `password` | 密码生成 | 哈希页的密码卡片 | 长度 / 字符集 / 强度条 / 生成与复制（自动重生成不变） |
| `md5crack` | MD5 反查 | 哈希页的反查卡片 | 字典 / 枚举 / 在线渠道（桌面） |
| `hash` | 哈希 | 原「哈希与生成」 | 只剩摘要计算 + 复制；「UUID v4」按钮移除 |
| `snowflake` | 雪花 ID | 时间页 | 雪花 / ObjectId 反解与生成 |
| `cron` | Cron 表达式 | 时间页 | 5 / 6 段与宏 → 未来执行时间 |
| `datecalc` | 日期计算 | 时间页 | 日期差 / 加减天数 |
| `time` | 时间戳 | 原「时间戳」 | 时间戳 ↔ 日期 + 多时区 + 逐格式复制 |
| `urlparams` | URL 参数表 | 转义页 | query 解析 / 表格编辑 / 拼回 |
| `net` | URL 解析 | 原「URL 解析与 CIDR」 | URL 拆解 + 字段复制 |
| `cidr` | CIDR 计算 | 原「URL 解析与 CIDR」 | 子网 / 掩码 / 主机范围 |

- `idgen` 新增 `UUIDv4` 类型，「ID 生成」页选单多一项（替代哈希页的 UUID 按钮）。
- 每个新页：registry 一行、`page()` 分发、`openWith` / 首页识别动作 / 历史打开 / `?tool=` 深链接 / `hasPrimaryAction` / `runPrimary` / 命令面板关键词（含「密码生成、cron、雪花、子网、query 参数」等任务词）。
- 首页识别动作指向新 ID：CIDR → `cidr`、Cron → `cron`（新增这两类识别，以 `net.ParseCIDR` / `timex.ParseCron` 为准）；雪花 ID 与 19 位纳秒时间戳无法无歧义区分、32 位十六进制与普通哈希难以区分，不做这两类识别。

## ③ 结果区滚动（`ui/responsive.go` 的 `codeBlock` 助手）

- 行数 ≤ 24：原样渲染。
- 行数 > 24：包进限高容器（24 行高）内部滚动，结果卡上方出现文字按钮「展开全部」；结果变化后复位收起。复制按钮复制的仍是完整内容（`maxShowBytes` 截断规则不变）。
- 分栏右栏同样受限，避免右栏无限长。

## ④ 顶栏与设置

- 桌面顶栏：`[★ 收藏当前工具] [搜索命令 (Ctrl+K)] [语言] [主题]`——删标语、删密度按钮、删版本 Tag。
- 手机：顶栏 `[☰] [品牌] [★] [语言] [主题]`；整屏菜单头部删版本 Tag，底部删密度按钮（保留命令面板按钮）。
- 设置页（桌面 `settingsBody` 与 Web 卡片）新增「外观」卡片：密度切换（标准 / 紧凑）；页面底部一行「TOL v<版本>」。

## ⑤ 宽屏分栏（`ui/responsive.go` 的 `toolPanes` 助手）

- `paneBreakpoint = 1100` DIP；`mgo.DynamicOn` 监听窗口宽度，跨过断点才重建。宽窗：`Row` + 两列 `Grow(1) / MinWidth(0)`；窄窗与手机：`Column` 先左后右。标题与简介仍满宽。
- 覆盖 8 页：json、escape、convert、text、cert、compose、jwt、regex。

| 页 | 左栏 | 右栏 |
| --- | --- | --- |
| JSON / 转义 / 格式转换 / 证书 / Compose | 输入框 + 模式 / 方向行 + 选项 + jq / 对比 B 面板 | 暂停提示 + 错误 + 结果卡 |
| 文本处理 | 输入框 + 查找替换 + 示例 / 清空 | 统计小卡 + 结果 |
| JWT | 令牌 + 密钥 + 解码 / 验签 + 签发表单 | 签名状态 + 结果卡 |
| 正则 | 模式 + 标志 + 测试文本 + 替换 + 常用预设 | 匹配反馈 + 代码生成卡 |

## 测试

- `internal/registry`：5 个分组、33 个工具全部有合法分组、分组顺序无空组。
- 拆页：`page()` 对每个新 ID 可渲染；`openWith` / 首页识别 / 历史打开路由到新页；命令面板中英文关键词命中新 ID；`?tool=cron` 深链接打开对应页；哈希页不再出现密码 / 反查 / UUID 按钮；ID 页出现 UUID v4。
- 结果区：> 24 行结果高度封顶、出现「展开全部」，点击后高度放开、结果变化后复位。
- 顶栏 / 设置：顶栏文本不含标语 / 密度 / 版本；设置页含外观卡（密度切换可用）与版本行；手机菜单无密度按钮与版本 Tag。
- 分栏：1440 宽下 JSON 输入框与结果卡 X 坐标不同（左右），`Resize(1000, 900)` 后 X 相同（上下堆叠）；390×844 同样堆叠无横向溢出。
- 全量 `gofmt -l .`、`go vet ./...`、`go test ./...`、`mygo vet .`、六端交叉编译。

## 提交顺序

1. ③ + ④（结果区滚动、顶栏收敛 + 设置外观卡）。
2. ① + ②（分组合并、拆 7 页 + UUID v4）。
3. ⑤（分栏）。
4. 文档：`docs/04` §4.56–§4.58、`docs/02` 功能地图、`docs/03` 外壳描述、`AGENTS.md`；密码箱导入规格顺延为 §4.59。

## 明确不做

- 转换 / 文本等页剩余的多方向按钮组（已高亮当前方向，下一轮再收）；分栏比例拖拽；结果区虚拟化；哈希 / 密码 / 反查之外的页面拆分（二维码模板 / 批量属于同一任务）。
