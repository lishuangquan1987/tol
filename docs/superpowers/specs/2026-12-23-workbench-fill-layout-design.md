# 工作台铺满布局、结果 tab、行号编辑器与侧栏层级（2026-12-23）

用户确认的三项决定：① 所有「输入 + 结果」页一次改成铺满布局；② 手机也上下各半铺满；③ 接受「简介压成一行短句」与「着色对比改用 MyGo 的 diff 视图组件」。另一项独立需求：侧栏父级分组与子级工具项要有清楚的层级。

## 目标

- 页面不再整页滚动：标题一行、工具条一行，剩余高度全部给输入区与结果区；桌面左右各 50%，手机上下各 50%，两个区域各自在框内滚动。
- 输入框与结果区都是带行号的编辑器（MyGo `ui/editor`），等宽字体、软换行、框内滚动。
- 一页有多个结果段落时用 tab 收纳（`ant.Tabs`）；摘要 / 错误提示留在 tab 上方一行。
- 侧栏：分组标题小一号、灰色、加粗、箭头在左、分组之间留白；工具项正常字号并缩进到箭头右侧。

## 范围

- 改：JSON / 转义 / 格式转换 / 文本处理 / 文本对比 / 正则 / JWT / 证书 / Compose 九个「输入 + 结果」页；侧栏。
- 不改：首页、设置页、密码箱、图片、截图、ID 生成 / Mock / 密码生成等「首次即出结果」的生成器页（它们没有独立的结果区可铺满）。
- 文本对比的「着色对比」：未勾选忽略选项时用 `editor.DiffView`（左右对齐、连接线、行号）；勾选忽略空白 / 大小写后 MyGo 组件不支持，退回现有的手工着色表（它支持忽略选项），tab 内一行说明。

## 组件

- `fillPageColumn(t)`：不包外层 ScrollView 的页面列，`Height(Fill)`；`content()` 对铺满页直接渲染，不再套 ScrollView。
- `a.fillPanes(t, left, right)`：桌面 `Row` 两列 `Grow(1)`，手机 `Column` 两行 `Grow(1)`；每列 = 小标题 + 操作行 + `Grow(1)` 内容。
- `editorInput(sig, placeholder, aria, onChange)`：按信号缓存的 `*editor.State`（带行号、占位符、软换行、label），`Watch(Version)` → `sig.Set` + onChange，`Watch(sig)` → `Buffer.Set`（程序化写入：清空 / 示例 / 用作输入 / 首页带入）。进入页面时聚焦。
- `codeViewer(key, text)`：只读 `editor.State`（按调用点 key 缓存，内容变化时 `Buffer.Set`）。
- `resultTabs(key, items)`：`ant.Tabs` + 按选中下标切换内容；内容区 `Grow(1)`。
- 侧栏 `navGroupHeader` / `navItem`：字号、颜色、缩进、留白按上文。

## 验证

- 渲染核对 1912 / 1440 / 390：无整页滚动条、两区各半、框内可滚、tab 可切。
- 现有 UI 测试改为通过信号与 label 操作编辑器；全量 `go test ./...`、`mygo vet`、六端交叉编译。
