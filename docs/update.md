# TOL 自动更新（MyGo updater 实践记录）

> 2026-12-24 实现。目标：桌面端用 MyGo 自带更新机制检查并安装新版本；国内访问
> GitHub 失败时，清单和安装包走与「GitHub 加速」相同的镜像清单并自动选择更快
> 的镜像；GitHub Actions 在发布 Release 时自动打包上传，版本号直接取 Release tag。

## 1. 结果概览

- 使用 MyGo v1.0.0-beta.13 的 `mygo.Updater` 与官方 `plugins/updater` 更新窗口：
  启动 10 秒后后台检查一次，之后每天一次；发现新版本弹出窗口显示版本与发布说明，
  可安装、稍后提醒、跳过版本，下载有进度条，安装后重启进入新版本。
- 设置页桌面端新增「应用更新」卡片与「检查更新」按钮；Web 端不渲染该卡片。
- 更新源是 `internal/updates.Source`（实现 `mygo.UpdateSource`）。它**不直接访问
  github.com**：清单与更新归档 / 增量更新都走 `internal/tools/ghx.Mirrors()` 的
  16 个镜像前缀——与 GitHub 加速页共用同一份清单，没有第二份镜像列表。
- `mygo.json` 配置 `updates.publicKey` / `updates.github = "lishuangquan1987/tol"`；
  `mygo build` 生成并签名的 `update-<target>.json`、`tol-<ver>-<target>.tar.gz` 与
  增量更新由发布流水线上传到对应 Release。
- GitHub Actions `Release` 工作流（`.github/workflows/release.yml`）在 Release
  发布后为 Linux / Windows / macOS 构建安装包与更新文件，`-version` 使用 Release
  tag 去掉开头 `v` 的版本号；作业用 `gh release upload` 上传更新归档、清单和安装包，
  最终的 `SHA256SUMS` 只由校验和作业生成一次。
- **真实发布验证（2026-12-24）**：配置 Secret 后发布 `v0.4.1`，Release 工作流
  run `51505024409` 的 7 个作业（解析 / Linux / Windows / macOS / Web / SHA256SUMS
  / Homebrew·Scoop）全部成功，Release 共 27 个附件，含 5 个目标
  （linux-amd64/arm64、windows-amd64/arm64、darwin-universal）的
  `update-<target>.json` 与更新归档；这是首个带更新器的版本，尚无更早的更新清单，
  所以本次没有 `.delta`（下一个版本会自动生成）。

## 2. 密钥与配置（一次配置）

1. 生成 Ed25519 更新签名密钥（本机已生成在 `%APPDATA%\mygo\update-keys\`）：

   ```sh
   mygo keygen
   # 写出 mygo-update.key（私钥，保密）和 mygo-update.pub（公钥）
   ```

2. 公钥写入仓库根 `mygo.json`（已写入）：

   ```json
   "updates": {
     "publicKey": "c1lMYx3tBdBcYWHdlQdiVuOvJ6tFm2SygohMJt3AgL4=",
     "github": "lishuangquan1987/tol"
   }
   ```

3. **必须把私钥加入 GitHub 仓库 Actions Secret**：

   ```sh
   gh secret set MYGO_UPDATER_PRIVATE_KEY < ~/AppData/Roaming/mygo/update-keys/mygo-update.key
   # 在 Git Bash 中路径按实际位置；PowerShell 可直接输入文件内容
   ```

   或在 GitHub 仓库 Settings → Secrets and variables → Actions 新增
   `MYGO_UPDATER_PRIVATE_KEY`，值是 `mygo-update.key` 的完整一行 base64。

   - 私钥绝不能提交到仓库、写进文档或发到公共频道；丢失私钥后已安装的应用无法
     再验证新版本，只能让用户重新安装带新公钥的新版本。
   - 发布流水线会检查 Secret；未配置时在构建步骤报「缺少仓库 Secret
     MYGO_UPDATER_PRIVATE_KEY」并失败，避免发布一个安装后无法更新的版本。

## 3. 更新源实现（`internal/updates/source.go`）

`Source` 实现的是 MyGo 的接口（方法签名与 `mygo.UpdateSource` 一致，不依赖 UI）：

```go
Manifest(ctx context.Context, prereleases bool) (io.ReadCloser, error)
Open(ctx context.Context, url string) (io.ReadCloser, error)
```

### 3.1 清单

- 清单 URL 与 MyGo 默认 feed 相同：
  `https://github.com/lishuangquan1987/tol/releases/latest/download/update-<target>.json`。
- 目标名：Windows / Linux 为 `GOOS-GOARCH`（`windows-amd64`、`linux-arm64` 等）；
  macOS 的 `mygo build -platform darwin/universal` 生成 `darwin-universal` 清单，
  因此 `TargetForRuntime()` 在 macOS 固定返回 `darwin-universal`，其余平台按运行时
  GOOS/GOARCH 返回。
- 把清单 URL 套到 `ghx.Mirrors()` 的每个前缀后面并发 GET；**第一个返回 HTTP 200、
  小于 1 MiB、可解析 JSON 且 `version` / `url` 非空的响应获胜**。HTML 门户页、404、
  截断 JSON 都按该镜像失败处理。其余镜像请求立即取消。
- 镜像列表在 `Source.Mirrors == nil` 时每次从 `ghx.Mirrors()` 读取，所以以后只维护
  ghx 的清单即可同时服务 GitHub 加速与自动更新（单元测试断言两者一致）。

### 3.2 归档 / 增量更新（按实测吞吐选最快）

`Open(ctx, url)` 收到的地址是 `mygo build` 写进清单的 `https://github.com/.../releases/download/...`，
处理步骤：

1. 只允许 `https://github.com/` 下、无 URL 用户名、以 `.tar.gz` 或 `.delta` 结尾的
   地址；其他协议 / 主机 / 后缀直接拒绝（`err.updates.url`）。清单本身不签名，
   限制地址可避免被篡改的清单把下载引到外部或内网；真正的信任来自 MyGo 对归档 /
   增量更新的 Ed25519 签名校验。
2. 对每个镜像前缀并发发 `GET`（带 `Range: bytes=0-262143`、`Accept-Encoding: identity`），
   最多读 256 KiB；以「从发起请求到读完样本的耗时」计算 `字节 / 秒`。服务端忽略
   Range 返回 200 也能工作，客户端读满样本就关闭。样本开头还必须是 gzip 魔数
   `1f 8b`（归档）或 `mygo delta 1\n`（增量），**返回 200 门户 HTML 的镜像直接得
   0 分、不参与排名**。
3. 单个探测上限 8 秒（`ProbeTimeout`）；**第一个镜像成功后最多再等 2 秒**
   （`RankGrace`）收集其它镜像的结果，之后取消未返回的慢 / 死镜像（`context.Cancel`）。
   按吞吐从高到低排名，剔除 0 字节的失败镜像。
4. 依次用排名靠前的镜像发起完整 GET（无 Range）；响应头等待上限 20 秒
   （`HeaderTimeout`），响应体读取不设总超时（大归档可长时间流式下载）。打开时
   校验状态 200、`Content-Length` 与清单 `size` 一致、归档 / 增量的魔数正确；
   某个镜像打开失败 / 200 HTML / 长度明显不符就尝试下一个。
5. 交给 MyGo 的是 `mirrorReader`：读取中途遇到网络错误，或已知总长度下提前收到
   EOF，就关闭当前镜像，按吞吐排名对下一个镜像带 `Range: bytes=<已读偏移>-` 续传。
   下一个镜像响应 `206` 时校验 `Content-Range` 的起点 / 总长度；若它忽略 Range
   返回 `200` 全量，则丢弃已读前缀后继续。MyGo 始终看到连续的同一个流，进度不回退、
   不用重下整个文件。全部镜像失败返回 `err.updates.download`。
6. 响应体还有**空闲读超时**（`IdleTimeout`，默认 30 秒，每次读到数据就重置）：
   镜像发完响应头后静默停住、`Read` 永远不返回时，看门狗会取消这一次请求，让
   `Read` 带错返回，`mirrorReader` 随即从已交付偏移换下一个镜像续传。它不是下载
   总超时——只要还在持续收到字节，几十分钟的大文件也不会被掐断。

所以「哪个快用哪个」有两层：清单是「最先返回合法 JSON 的镜像」，更新文件是「采样
吞吐最高的镜像」；每次安装归档 / 增量更新都重新测，网络状况变化时自动换镜像。

### 3.3 踩坑记录

- **探测超时不能设为固定的 2 秒**：实测本机先访问 `gh-proxy.com` 的 TTFB 约
  1.5 秒、总耗时约 2.6 秒；最初把整个探测上下文限制在 2 秒，结果 16 个镜像全部
  超时、`Open` 直接报「所有镜像都无法下载」。改为「单镜像探测上限 8 秒 + 首个成功
  后最多等 2 秒」后，`TOL_UPDATE_REAL_TEST=1 go test ./internal/updates -run TestRealOpenViaMirrors`
  在约 5.3 秒内通过（经真实镜像读到最新清单 `version=0.4.1`，再下载并解压校验了
  11,457,129 字节的 `tol-0.4.1-windows-amd64.tar.gz`）。
- **探测请求的 Range 兼容性**：不能假设镜像都支持 Range；忽略 Range 返回整文件时
  靠客户端 `io.LimitReader` 截断样本，不能把整包读完再比较。`206` 与 `200` 都接受。
- **镜像可能在 200 下返回 HTML 或中途断流**：只在请求错误 / 非 200 时换镜像不够，
  MyGo 拿到 reader 后只读一次，签名 / 长度校验失败不会重新调用 `Open`。现在探测
  阶段先验魔数（HTML 直接排除），打开阶段再验魔数和 `Content-Length`，读取阶段由
  `mirrorReader` 记录已交付字节并对下一个镜像 Range 续传（对方忽略 Range 时跳过后
  重播）。`Manifest` 解析时把归档 / 增量各自的 `size` 记入 `Source`，用来识别
  gzip / delta 流提前 EOF。对应单测覆盖「最快镜像 200 HTML」「探测合法但完整 GET
  返回 HTML」「最快镜像写 10 字节后断流，第二镜像 206 续传」「第二镜像忽略 Range
  返回 200 全量」「最快镜像发 5 字节后静默不发送，空闲超时后 206 续传」五种情况。
- **响应头后停住不会触发 EOF**：socket 不关、只是不再发字节时，阻塞中的 `Read`
  既不返回 EOF 也不返回错误；只靠错误 / EOF 换镜像会永久卡住。因此在 `requestStream`
  的响应体外包 `stalledBody` 看门狗（与 MyGo updater 自己的 `stalledBody` 同一
  思路）：记录最后一次读到字节的时间，每隔 `IdleTimeout/4` 检查一次，满一个窗口
  没有数据就 `cancel()` 该请求，阻塞的 `Read` 返回后按断流处理。`TestOpenResumesAfterIdleBodyStall`
  用 `IdleTimeout=300ms` 验证：最快镜像写完 5 字节后停住，300ms 级超时取消，下一
  镜像 `bytes=5-` 续传得到完整内容。
- **响应头超时不能取消已胜出的响应体**：`openStream` 用独立的响应头计时器，不用
  `context.WithTimeout + defer cancel`，否则响应头一到函数返回、body 马上被取消，
  大文件必失败。此坑与 GitHub 加速下载相同；`mirrorReader` 只在 Close / 换镜像时
  关闭当前响应。
- **不要用 `mygo build` 的默认 feed 直接连 GitHub**：默认 feed 会请求 github.com；
  自建 `UpdateSource` 后 `mygo.Updater.SetSource` 必须早于 `App.Run()` 注册（插件
  首次检查在启动 10 秒后），否则插件可能仍使用默认源。
- **开发构建不会更新**：`go run` / `go test` 没有 `mygo build` 注入的公钥和
  `production=1`，MyGo 判定 `Updater.Enabled() == false`；这是预期行为，不是镜像
  更新源失效。用 `mygo build` 构建的安装版验证。
- **包管理器安装的版本不自动更新**：deb / rpm 等由系统包管理器维护；自动更新面向
  Windows 安装程序、macOS 应用包和 `install.sh` 安装到用户目录的版本。便携 zip 可以
  替换但必须放在用户可写目录，更新后自行重启。
- **macOS 统一目标名**：`-platform darwin/universal` 的清单是
  `update-darwin-universal.json`；按 `runtime.GOARCH` 拼 `darwin-arm64` 会永远取不到
  清单，必须用 `TargetForRuntime()`。
- **不要用并行的 `mygo build -upload` 维护 `SHA256SUMS`**：每个 `-upload` 都会
  基于本作业产物生成 `SHA256SUMS`，先读 Release 上现有的再合并、`--clobber`
  覆盖。三个平台并行时会互相丢行，Release 在构建期间已公开，install.ps1 / 用户
  会拿到不完整校验和；任一平台失败时后续作业还会跳过，残缺校验和会留在 Release。
  流水线改为各作业 `mygo build`（只生成并签名，不带 `-upload`），用 `find` 收集
  安装包 / 更新归档 / 清单 / 增量 / `install.sh` / `install.ps1`（**排除各作业的
  `SHA256SUMS`**）后 `gh release upload`；`checksums` 作业在平台失败时也运行，
  只基于 Release 上实际存在的附件重建**一份**校验和。`packaging` 仍要求三个平台
  与校验和全部成功，不会拿残缺校验和生成 Homebrew / Scoop 清单。

## 4. 应用接入

- `cmd/tol/updater_desktop.go`（`!js`）：
  - `mygo.Updater.SetSource(updates.NewSource("lishuangquan1987/tol", updates.TargetForRuntime(), nil))`
  - `mygo.Use(updater.New(updater.Options{ ErrorDetail: ... }))`：ErrorDetail 用
    `i18n.FormatError(i18n.Parse(mygo.App.Locale()), err)`，更新源的中文 / 英文错误
    随界面语言显示。
- `cmd/tol/updater_web.go`（`js && wasm`）是空实现；Web 由 Pages 随 Release 重建，
  没有就地更新。
- `ui/update_check_desktop.go` 暴露 `checkForUpdates()` 调用
  `updater.CheckForUpdates()`（测试可替换 `checkUpdatesFn`）；设置页「应用更新」
  卡片显示当前策略与「检查更新」按钮。界面文案在 `internal/i18n/catalog_v52.go`
  中英成对。
- 插件自动检查：启动 10 秒后后台检查，之后每天一次；发现新版本会打开本机原生
  更新窗口（MyGo 自带中文翻译，跟随 `App.Locale`）。

## 5. GitHub Actions 发布流水线

`.github/workflows/release.yml` 触发条件仍是 `release: published`（或手动
workflow_dispatch）。`meta` 作业从 `github.event.release.tag_name` 取出 tag：
`version = "${tag#v}"`，`ref = tag`；所有构建都传 `-version "$VERSION"`，因此
**版本号就是 Release 的版本号**（如 tag `v0.5.0` → 版本 `0.5.0`、清单内版本
`0.5.0`、上传路径 `v0.5.0`）。

三个构建作业都设置：

```yaml
env:
  GH_TOKEN: ${{ github.token }}
  MYGO_UPDATER_PRIVATE_KEY: ${{ secrets.MYGO_UPDATER_PRIVATE_KEY }}
```

并在 `mygo build ... -version "$VERSION"` 前检查 secret 非空。三个构建作业都只用
`mygo build` 生成（不传 `-upload`），然后 `gh release upload` 上传：

- 各目标安装程序（tar.gz / deb / rpm / setup.exe / dmg / pkg）；
- 更新归档 `tol-<ver>-<target>.tar.gz`、`update-<target>.json`、增量更新
  `tol-<from>-to-<ver>-<target>.delta`，以及 `install.sh` / `install.ps1`；
- Windows 便携版 `tol-<ver>-windows-<arch>.zip`（保留 Scoop 根目录 `tol.exe` 约定）；
- macOS Homebrew 用的 `tol-<ver>-darwin-{amd64,arm64}.tar.gz`。

作业用 `find ... \( -name 'tol-*.tar.gz' -o -name '*.deb' ... \)` 从 `dist/installers`
收集上述文件到 `dist/release/`，模式故意**不匹配** mygo 在输出根目录生成的
`SHA256SUMS`。这样并行构建不会同时读改写同一个校验和文件；最终 `checksums`
作业从 Release 实际附件重新生成唯一的 `SHA256SUMS`。

为什么不用 `mygo build -upload`：

1. `-upload` 会在每个作业内调用 `mergeReleaseChecksums`，读 Release 上已有的
   `SHA256SUMS`、合并本平台行、再 `gh release upload --clobber`。三个平台并行
   构建且 Release 已发布时，读改写会丢行，短时间内公开的校验和缺少其它平台
   安装程序；任一平台失败还会让最终 `checksums` 作业跳过，错误校验和留在 Release。
2. `-upload` 的上传类型不包含 Windows 便携 zip、macOS `.pkg` 与 Homebrew 命令行
   归档，本来也需要单独上传。

因此改为：各平台作业只负责生成并上传自己的文件（不含 `SHA256SUMS`）；`checksums`
作业的 `if` 是 `always() && needs.meta.outputs.tag != ''`，即使某个平台作业失败
也会对已上传的附件算一份真实校验和；`packaging` 作业把三个桌面作业加入 `needs`，
只有三个平台与校验和都成功才会生成 Homebrew / Scoop 清单。`web` 作业照旧构建部署
Pages。

发布步骤：

1. 确认仓库 Secret `MYGO_UPDATER_PRIVATE_KEY` 已配置（只需一次）。
2. 在 GitHub Releases 新建 tag（如 `v0.5.0`）的 Release 并发布；工作流自动运行。
3. 等三个构建作业与 `checksums` / `packaging` / `web` 作业绿色后，已安装旧版本的
   桌面端在下一次检查时会看到新版本窗口。

`mygo build` 的增量更新失败不会阻塞发布：没有可用旧版本清单时只打印警告，仍会
生成完整归档与清单。

## 6. 验证命令与已实测结果

```sh
gofmt -l .                       # 必须为空
go vet ./...
mygo vet .
go test ./... -count=1

# 更新源单测（模拟镜像；包含吞吐排名、清单校验、取消、URL 限制）
go test ./internal/updates -count=1 -v

# 真实镜像下载（默认 Skip；显式开启才访问外网）
TOL_UPDATE_REAL_TEST=1 go test ./internal/updates -run TestRealOpenViaMirrors -count=1 -v

# 本地构建并验证签名清单（私钥只在环境变量里，不写进仓库）
MYGO_UPDATER_PRIVATE_KEY="$(cat "$APPDATA/mygo/update-keys/mygo-update.key")" \
  go run github.com/egoist/mygo/cmd/mygo@v1.0.0-beta.13 build \
  -platform windows/amd64 -version 0.5.0 -o "$TEMP/tol-update-build"
```

本次实测：

- `go test ./internal/updates`：清单竞速、非法响应过滤、吞吐采样选最快镜像、首选
  镜像打开失败按排名回退、200 HTML 镜像被探测 / 打开阶段排除、断流后 206 续传与
  忽略 Range 时 200 全量重读、响应头后静默停住的空闲超时换镜像、Content-Range
  解析、URL / 后缀限制、全部失败本地化错误、取消、共享镜像清单均通过；
  `TestManifestChoosesFirstValidMirror` 连跑 10 次无失败（HTML 与合法镜像通过
  通道同步，不依赖 goroutine 调度顺序）。
- `TestRealOpenViaMirrors`：经真实 16 个镜像读取最新清单（`version=0.4.1`），再用
  清单里的 URL 下载并解压校验 `tol-0.4.1-windows-amd64.tar.gz`
  （11,457,129 字节），5.3 秒完成；本机曾因 2 秒总超时失败，调整超时策略后通过
  （见 §3.3）。
- 本地 `mygo build -platform windows/amd64 -version 0.5.0`（beta.13，设置
  `MYGO_UPDATER_PRIVATE_KEY`）成功生成 `update-windows-amd64.json`（402 字节，
  `url` 指向 `https://github.com/lishuangquan1987/tol/releases/download/v0.5.0/tol-0.5.0-windows-amd64.tar.gz`）、
  已签名归档、`tol-setup-0.5.0-amd64.exe` 与 `install.ps1`；清单带 `signature` /
  `signature2`，说明公钥与构建配置对接成功。
- 另用一次性（不入库）集成验证把 `mygo.Updater.Check` 接到本地 TLS 模拟镜像：
  `packageUpdateFeed` / `packageUpdateKey` / `production=1` 用测试命令的 `-ldflags`
  注入后，`Updater.Check` 经 `internal/updates.Source` 清单竞速返回了 `9.9.9` 版本
  的 `Update`。这验证了 MyGo UpdateSource 接口契约、公钥 / feed 注入和版本比较的
  端到端对接。
- **真实 CI 发布验收**：配置 Secret 后由 API 创建并发布 `v0.4.1`（目标提交
  `9640491`），Release 工作流 run `51505024409` 的 7 个作业全部成功；Release 附件
  27 个，含 5 个 `update-<target>.json`、5 个带签名的更新归档、全部安装包、两个
  便携 zip、安装脚本与一份 17 行的 `SHA256SUMS`；通过 `gh-proxy.com` 读取
  `update-windows-amd64.json` 确认 `version=0.4.1`、`size=11457129`、
  `signature` / `signature2` 非空；`SHA256SUMS` 覆盖两个 Windows 便携 zip、
  Universal 更新归档与所有安装程序 / 更新归档。
- **真实 `Updater.Check`**：同一份公钥以 `-ldflags` 注入 `packageUpdateKey` /
  `packageUpdateFeed` / `packageUpdateTarget=windows-amd64` / `production=1`，把
  `MyGo.App.Version` 设为 `0.3.1`，一次性的真实环境测试经镜像更新源读到了
  `v0.4.1` 清单并由 MyGo `Updater.Check` 返回 `Update.Version == "0.4.1"`
  （约 1.5 秒）。

**尚未在本次环境实测的部分**：`Update.Install` 真正下载、验证签名并替换本机已安装
应用后重启进入新版本的 GUI 端到端过程。`v0.4.1` 是首个带更新器的版本，要等发布
`v0.4.2` 或更高版本时，在装有 `v0.4.1` 的 Windows / macOS 实机上再验证一次「下载 →
替换 → 重启」；当前已验证真实清单、真实归档下载 / 长度 / gzip / 签名元数据以及
MyGo `Updater.Check` 的版本比较。

## 7. 故障排查

| 现象 | 原因 / 处理 |
| --- | --- |
| 设置页点「检查更新」提示无法更新 / 无反应 | 用的是 `go run` / 开发构建，或由 deb / rpm 等包管理器安装；用 Release 发布的安装版验证 |
| CI 日志：缺少 `MYGO_UPDATER_PRIVATE_KEY` | 到仓库 Settings → Secrets and variables → Actions 配置私钥；确认名字无空格 |
| 更新窗口提示「所有 GitHub 镜像都没能返回有效的更新清单」 | 全部镜像失败 / 被网络拦截；确认网络能访问 `ghx.Mirrors()` 中至少一个前缀，并检查最新 Release 是否已上传目标平台的 `update-<target>.json`（`releases/latest/download/...`） |
| 清单返回了但一直「已是最新」 | 对比当前 `App.Version()` 与清单 `version`：版本号必须大于当前版本（semver）；latest Release 的清单需存在且是最新正式版（预发布不会成为 latest） |
| 安装更新时签名校验失败 | `mygo.json` 的 `publicKey` 与 CI 里 `MYGO_UPDATER_PRIVATE_KEY` 不是同一对；或 Release 上同名的更新归档被替换成不同内容。重新用同一把私钥构建并上传 |
| 下载到一半失败 | 更新源按实测吞吐从最快镜像开始、断流后按偏移续传并逐个回退，全部失败才报错。可重试检查更新；镜像清单调整只需改 `internal/tools/ghx/ghx.go` 的 `Mirrors()`，加速页和更新共用 |
| 自动检查没在启动 10 秒时发生 | 开发构建、或应用已运行超过 10 秒且上次检查在一天内、或用户关闭了后台检查；点设置页「检查更新」可手动触发 |

## 8. 维护清单

- 更换签名密钥：重新 `mygo keygen` → 更新 `mygo.json` 公钥 → 更新 Secret → 重新
  构建安装包并发布一个所有平台的新版本；旧安装包只能接收旧私钥签名的更新。
- 调整镜像：只修改 `ghx.Mirrors()`，先按 GitHub 加速的探针复测再用；不要另建
  一份更新专用镜像列表。
- 版本升级：Release tag 使用 `vX.Y.Z`（与 `updates.tagPrefix` 默认 `v` 对应）；
  `mygo.json` 的 `version` 仅作开发默认值，发布时由 `-version` 覆盖。
