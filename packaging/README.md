# 包管理器分发（Homebrew / Scoop）

`tools/packaging` 会根据 Release 的 `SHA256SUMS` 自动渲染两份清单（它们使用的 `tar.gz` / `zip` 归档由 `mygo build` 产物生成，命名与旧版一致）：

- `Formula/tol.rb` → Homebrew tap（`lishuangquan1987/homebrew-tol`）
- `bucket/tol.json` → Scoop bucket（`lishuangquan1987/scoop-bucket`）

本地生成：

```bash
go run ./tools/packaging -version 0.2.0 -checksums dist/SHA256SUMS -out dist/packaging
```

Release 工作流（`.github/workflows/release.yml` 的 `packaging` job）会在生成 `SHA256SUMS` 后自动运行：

1. 渲染清单并上传为 Release 附件（`tol.rb`、`tol.json`）。
2. 如果配置了 `HOMEBREW_TAP_TOKEN` 与 `SCOOP_BUCKET_TOKEN`（有目标仓库写权限的 token），
   会自动提交到对应 tap / bucket 仓库；未配置时只生成清单，不报错。
