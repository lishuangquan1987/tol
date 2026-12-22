# 密码箱导入 / 加密备份设计规格

日期：2026-12-22
状态：已确认（来源显式选择、只做加密备份、合并 + 自动去重），已实现并验证（落地记录 `docs/04` §4.59；来源选择会记住上次选择，汇总措辞为「N 项未导入（非账号或无法识别）」）

## 目标

让桌面端密码箱（`ui/vault.go`，条目模型只有 标题 / 账号 / 密码 / 网址 / 备注）具备两项能力：

1. **导入**：从主流密码软件的导出文件把账号密码迁进来，也能把另一台机器上导出的 TOL 加密备份合并回来。
2. **备份**：把当前密码箱整体导出成一个加密文件，换机 / 重装后在 TOL 里选这个文件 + 备份时的主口令即可恢复。

用户已确认的取舍：

| 问题 | 决定 | 理由 |
| --- | --- | --- |
| 导入来源 | 主流 CSV（Chrome / Edge / Brave、Firefox、Bitwarden、KeePass、1Password、LastPass、Dashlane、Proton Pass、Apple 密码 / Safari）+ Bitwarden 明文 JSON；**不做** KDBX 与各家加密导出 | 一套表头别名解析即可覆盖全部 CSV；KDBX / 加密导出需要实现 KeePass 数据库或各家私有加密格式，工作量和体积都大 |
| 来源选择 | `ant.ToggleGroup` 平铺按钮，默认「TOL 备份」，可选 Chrome / Edge、Firefox、Bitwarden、KeePass、其他 | 用户要求显式选来源、默认 TOL |
| 导出格式 | **只做加密备份**（与密码箱文件同格式的 v2 信封），不提供明文 CSV 导出 | 用户选择只做加密备份，避免密码明文落盘 |
| 已有条目时导入 | **合并 + 自动去重**（账号 + 密码 + 网址 相同视为重复），汇总提示 | 不丢已有条目，也不重复堆叠 |

## 方案取舍

- **方案 A（采用）**：导入卡片内用 ToggleGroup 显式选来源；文件读取复用 `platform.PickFileData`，写回复用 `platform.VaultSave`，导出复用 `platform.SaveFile`；解析与合并是 `internal/tools/vaultx` 里的纯函数。
- **方案 B（不采用）**：单入口按文件内容自动识别（无需选来源）。用户明确要求平铺选来源；且显式来源能给文件对话框精确过滤器和精确报错。
- **方案 C（不采用）**：向导（选来源 → 选文件 → 预览 → 确认）。多两步点击，与「简单易用」相悖。

## 数据层：`internal/tools/vaultx/import.go`（纯函数，不碰文件，无新依赖）

### 识别与解析

`ParseImport(data []byte) (ImportResult, error)`：

1. 剥 UTF-8 BOM；空白文件 → `err.vault.import_format`。
2. 内容以 `{` 开头且 JSON 含 `items` 数组 → **Bitwarden 明文 JSON**：只取 `type` 为 `1` / `login` 的项，`name` → 标题、`login.username` → 账号、`login.password` → 密码、`login.uris[0].uri` → 网址、`notes` → 备注；`login.totp` 非空计入 `OTP`。
3. 否则按 **CSV** 解析（`encoding/csv`，`LazyQuotes`、允许变长行）：读首行为表头，列名归一化（小写、去空白 / `_` / `-`）后按别名对列：

| 字段 | 别名 | 各家实际表头 |
| --- | --- | --- |
| 标题 | `name`、`title` | Chrome `name`；KeePass / 1Password / Apple `Title`；LastPass `name` |
| 网址 | `url`、`uri`、`loginuri`、`website`、`origin`、`websiteurl` | Chrome `url`；Firefox `url`；Bitwarden `login_uri`；KeePass `URL`；1Password `Url` |
| 账号 | `username`、`loginusername`、`user`、`login` | Chrome `username`；Bitwarden `login_username` |
| 密码 | `password`、`loginpassword`、`pass` | Chrome `password`；Bitwarden `login_password` |
| 备注 | `note`、`notes`、`extra`、`comment`、`comments`、`memo` | Chrome `note`；Bitwarden `notes`；KeePass `Notes`；LastPass `extra` |
| 两步验证 | `totp`、`otpauth`、`logintotp`、`otp` | 只计数，不落库 |
| 类型 | `type` | Bitwarden：只保留 `login` / `1`，安全笔记 / 卡片 / 身份跳过 |

   - 必须至少识别出「密码」列，否则报 `err.vault.import_format`（用户选错文件 / 选错来源）。
   - 一行没有密码也没有账号和网址 → `Skipped++`；密码 / 账号 / 网址任一超过 `MaxFieldLen`（4096）→ `Skipped++`；备注超过 `MaxNoteLen`（8192 字节）→ 按字节截断到 rune 边界。
   - 标题为空 → 用网址的主机名，仍为空用账号，仍为空用网址原文；三者都空的行已被上一条跳过。
   - KeePass 的 `Group`、Firefox 的 `httpRealm` / `formActionOrigin` / 时间列、1Password 的 `Favorite` / `Archived` / `Tags`、LastPass 的 `grouping` / `fav` 等列忽略。
   - 来源只决定过滤器与报错措辞；解析始终按别名对列，所以在「Chrome / Edge」下选了 Firefox 的文件同样能导入。

### 合并

`Merge(existing, incoming []Entry) (merged []Entry, added, duplicate, overflow int)`：去重键 = 账号 + 密码 + 去掉末尾 `/` 并 `TrimSpace` 的网址（标题不参与：同一网站在 Chrome 叫「GitHub」在别处叫「github.com」很常见）。新条目用 `NewID()` 与当前时间打标。合并后总数不超过 `MaxEntries`（500，现有资源上限），装不下的计入 `overflow`，汇总里说明。

### 备份字节

`Encode(pass, entries)` 就是备份内容（与密码箱文件同一 v2 信封，重新加密得到新随机盐 / nonce，与当前文件内容等价）。导入备份直接走现有 `Decode(pass, data)`：v2 与旧版 cryptox 文件都能解（旧版文件成功后 `VaultLoad` 本就会透明迁移，这里不另做）。

```go
type ImportResult struct {
	Entries []Entry // 可导入条目（已校验，未与现有库去重）
	Skipped int     // 无法识别 / 非登录项 / 字段超限的行
	OTP     int     // 含两步验证密钥的条目数（仍导入账号密码，只提示）
}
```

## 平台层：不加新接口

- 读文件：`platform.PickFileData(title, filters, done)`（桌面同步系统对话框，受 `MaxReadFileBytes` 64 MiB 保护，错误经 `done` 返回）。
- 写备份：`platform.SaveFile(title, defaultName, data)`，用户取消返回空路径且不提示。
- 写回合并结果：`platform.VaultSave(pass, entries)`（PBKDF2 + AES-GCM + 原子写入）。

## 界面：`ui/vault.go` + `ui/vault_actions.go`（仅解锁后的列表，桌面专属）

工具栏：`[搜索] [新增(主色)] [导入] [备份] [锁定]`。密码箱为空时在「暂无条目」下加一句「从其他密码软件迁移？点「导入」」。

### 导入卡片（点「导入」在列表上方展开，与「新增」表单同款卡片；打开时关闭新增表单）

```
导入密码
来源  [TOL 备份 | Chrome / Edge | Firefox | Bitwarden | KeePass | 其他]   ← ant.ToggleGroup，默认「TOL 备份」
备份主口令 [________]      ← 仅「TOL 备份」显示；提示：导出备份时用的那个，可与当前不同
[选择文件…]  已选择 chrome-passwords.csv           [导入] [取消]
只迁移 标题 / 账号 / 密码 / 网址 / 备注；两步验证密钥与自定义字段不会导入。
```

- 文件对话框过滤器按来源：TOL → `enc`；Bitwarden → `csv / json`；其余 → `csv`。取消选择不变。
- 「导入」在未选文件（TOL 来源下主口令也为空）时置灰。读文件失败（过大 / 不是文件）在卡片内红色 Alert。
- 流程：`ParseImport`（TOL 来源则 `Decode(备份主口令)`）→ `Merge(现有, 解析结果)` → `VaultSave` → 关闭卡片、清空选择与主口令、清搜索，列表上方绿色 Alert 汇总：「导入 %d 条，跳过 %d 条重复，%d 行无法识别」，按需追加「%d 条含两步验证密钥，TOL 不支持，未导入」「已达条目上限 %d，其余 %d 条未导入」。解析出 0 条可导入 → 红色 Alert「没有可导入的条目」。备份口令错误 / 文件损坏 → 复用 `err.vault.locked`。
- 换来源：清掉已选文件、主口令与错误（避免拿错文件配错来源）。
- 「取消」关闭卡片并清空。锁定时一并清空导入状态与绿色提示；下次导入 / 备份成功会替换绿色提示。

### 备份

「备份」→ `SaveFile("备份密码箱", "tol-vault-YYYYMMDD-HHMM.enc", Encode(当前主口令, 条目))` → 绿色提示「已备份 %d 条到 %s」；取消不提示；失败红色 Alert。

### Web 端

密码箱整体是桌面专属（Web 显示「仅桌面可用」后直接返回），不会出现点了没反应的按钮。

### i18n（`internal/i18n/catalog_v39.go`，中英同步）

`vault.import`、`vault.export`、`vault.import_card`、`vault.import_source`、`vault.import_src.tol / chrome / firefox / bitwarden / keepass / other`、`vault.import_pass`、`vault.import_pass_ph`、`vault.import_pass_hint`、`vault.import_pick`、`vault.import_picked`、`vault.import_do`、`vault.cancel`（已有）、`vault.import_hint`、`vault.import_summary`、`vault.import_otp_warn`、`vault.import_overflow`、`vault.export_done`、`vault.empty_import_hint`；错误 `err.vault.import_format`、`err.vault.import_empty`。

## 边界与安全

- 全程只有加密文件 / 用户主动选择的导入文件触碰磁盘；明文只在内存，锁定即清；不新增任何写明文的路径。
- 导入文件 ≤ 64 MiB（`MaxReadFileBytes`）、条目 ≤ 500、字段长度上限沿用 `validateEntry`。
- 两步验证密钥 / 自定义字段 / 多网址：条目模型没有，只提示不导入（不静默丢）。
- 合并永不删改现有条目；写回失败时不改内存条目（与 `vaultSaveEntry` 一致）。
- 所有新文案走 i18n，中英 key 一致由 `TestCatalogsAligned` / `TestAllCodeKeysExist` 强制。

## 测试

- `internal/tools/vaultx/import_test.go`：Chrome / Edge（含 `note` 与不含两版表头）、Firefox、Bitwarden CSV（新旧表头 + `type` 过滤）、Bitwarden JSON、KeePass、1Password、LastPass、Dashlane、Proton Pass、Apple 密码 的夹具；UTF-8 BOM + CRLF；密码含逗号 / 引号 / 换行；标题自动补全；坏行与字段超限跳过；备注截断；`Merge` 去重（末尾 `/` 与空白差异视为同一）与上限溢出；`ParseImport` 对空文件 / 无密码列表头报 `import_format`。
- `ui/vault_import_test.go`（`mgo.Tester` + 隔离临时目录，绝不碰真实密码箱；`vaultPickFileData` / `vaultSaveFile` 为可替换桩）：创建密码箱 → 空库显示迁移提示 → 点「导入」出现卡片且默认「TOL 备份」→ 切到「Chrome / Edge」选文件导入 → 条目出现、汇总正确、卡片关闭 → 再次导入同一文件全部去重 → TOL 备份：口令错误红色 Alert、正确则合并 → 「备份」桩收到加密字节且能被 `Decode` 解开、提示路径 → 锁定后导入状态与提示清空。
- 全量 `gofmt -l .`、`go vet ./...`、`go test ./...`、`mygo vet .`、六端交叉编译。

## 文档

- `docs/04-feature-specs.md` 新增 §4.56（本规格的落地与验证记录）；§4.37 的密码箱对标表补「导入 / 备份」一行。
- `docs/02-product.md` §2.3 功能地图「密码箱」加「导入（主流 CSV / Bitwarden JSON / TOL 备份）与加密备份」。
- `AGENTS.md` 增加本轮状态句。

## 明确不做

- KDBX 与各家的加密导出；明文 CSV 导出；TOTP / 自定义字段 / 多网址；条目上限 500 以上（列表未虚拟化，另立项）；定时 / 自动备份；CLI `tol vault import`（后续可加，纯函数已就绪）。
