# TOL

> 程序员日常工具箱。名字取 **tool** 的谐音：三个字母，好敲、好记。

把每天要用的零碎小工具收进一个入口：JSON / YAML / INI / XML 格式化与互转、转义与编解码、时间戳与 cron、哈希与密码、正则、二维码、文本 diff，以及桌面专属的微信式截图（规划中，跨平台评估见 [docs/03-architecture.md](docs/03-architecture.md) §3.3.1）…… 默认离线、免登录、数据不出本机。

- **桌面端**：Windows / macOS / Linux，纯 Go、无 cgo，单文件可跑
- **Web 端**：WebAssembly，部署在 GitHub Pages，打开即用、无需安装
- **命令行**：同一个二进制，管道友好（后续里程碑）

界面基于 [MyGo](https://github.com/egoist/mygo) v1.x 原生 UI 与 [mygo-antdesign](https://github.com/lishuangquan1987/mygo-antdesign) v2 控件库（视觉规范对齐 Ant Design v6.7.2）。

## 当前状态

**v0.1.0（M1 + M2 主体）**：12 个工具已上线——JSON 工作台（格式化 / 校验 / jq / Go 结构体 / TS 接口）、转义与编解码、格式转换（JSON ↔ YAML / CSV / SQL）、文本对比、正则测试、命名风格、URL 解析与 CIDR、二维码生成、JWT 解析、验签与签发（HS256 / RS256 / ES256，含密钥对生成）、时间戳 / 雪花 ID / ObjectId / cron、哈希 / 密码 / UUID、流水线 Recipe（18 种操作串联、每步中间结果可见、配方可分享）；首页「粘贴即识别」直达结果，`Ctrl/Cmd+K` 命令面板跨语言搜索，支持简体中文 / English 切换与偏好记忆、亮暗主题、标准 / 紧凑密度、会话内历史记录。桌面窗口与 Web（WASM）同源构建，在线版 <https://lishuangquan1987.github.io/tol/> 每次 Release 自动更新，六个桌面安装包作为 Release 附件分发。尚未实现、留待后续里程碑的功能见 [docs/05-roadmap.md](docs/05-roadmap.md)（桌面截图、CLI、文件拖拽、二维码反向解码、Web 端配方持久化等）。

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
go build -trimpath -ldflags "-s -w" -o bin/tol ./cmd/tol   # 构建桌面可执行文件

mygo build -platform web -o dist ./cmd/tol      # 构建 WebAssembly 静态站点（产物 cmd/tol/dist/web）
go run ./tools/pages -dir cmd/tol/dist/web -version dev   # 压缩 wasm、生成加载页并校验 6 MiB 预算

go test ./... && go vet ./... && mygo vet .     # 自测
```

`mygo` CLI 需与 go.mod 一致：`go install github.com/egoist/mygo/cmd/mygo@v1.0.0-beta.13`。

## 发布

- 发布 Release（打 tag，如 `v0.1.0`）会触发 `.github/workflows/release.yml`：打包 `linux/darwin/windows × amd64/arm64` 六个桌面包并上传为 Release 附件，同时用同一 tag 重新构建并部署在线 Web。
- 也可以在 Actions 手动触发：填已存在的 Release tag 可重传附件；留空则只用当前 `main` 刷新在线 Web。
- macOS 安装包未签名，首次打开需右键 → 打开，或执行 `xattr -dr com.apple.quarantine /path/to/tol`。

## 协议

MIT
