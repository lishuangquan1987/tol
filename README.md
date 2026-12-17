# TOL

> 程序员日常工具箱。名字取 **tool** 的谐音：三个字母，好敲、好记。

把每天要用的零碎小工具收进一个入口：JSON / YAML / INI / XML 格式化与互转、转义与编解码、时间戳与 cron、哈希与密码、正则、二维码、文本 diff…… 默认离线、免登录、数据不出本机。

- **桌面端**：Windows / macOS / Linux，纯 Go、无 cgo，单文件可跑
- **Web 端**：WebAssembly，部署在 GitHub Pages，打开即用、无需安装
- **命令行**：同一个二进制，管道友好（后续里程碑）

界面基于 [MyGo](https://github.com/egoist/mygo) v1.x 原生 UI 与 [mygo-antdesign](https://github.com/lishuangquan1987/mygo-antdesign) v2 控件库（视觉规范对齐 Ant Design v6.7.2）。

## 当前状态

**设计阶段**：本仓库目前是调研结论、产品范围、技术选型与工程规范；代码从里程碑 M1 开始落地（见 [docs/05-roadmap.md](docs/05-roadmap.md)）。

## 文档索引

| 文档 | 内容 |
| --- | --- |
| [docs/01-background.md](docs/01-background.md) | 背景：开发者日常链路、现有工具与真实痛点 |
| [docs/02-product.md](docs/02-product.md) | 产品定位、功能取舍、功能地图与体验原则 |
| [docs/03-architecture.md](docs/03-architecture.md) | 技术选型（MyGo v1.x + mygo-antdesign v2 + WASM）、分层架构、构建与分发 |
| [docs/04-feature-specs.md](docs/04-feature-specs.md) | 核心工具深度规格与验收标准 |
| [docs/05-roadmap.md](docs/05-roadmap.md) | 里程碑与迭代计划 |
| [AGENTS.md](AGENTS.md) | 给 AI 编码助手的工程规范：硬规则、命令、提交约定 |

## 快速开始（M1 落地后可用）

```bash
go run ./cmd/tol                                # 运行桌面窗口
go build -trimpath -ldflags "-s -w" -o bin/tol ./cmd/tol   # 构建桌面可执行文件
mygo build -platform web -o dist ./cmd/tol      # 构建 WebAssembly 静态站点（产物 dist/web）
```

## 协议

MIT
