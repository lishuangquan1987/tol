# 01 背景：开发者的一天，工具很多，断点也很清楚

## 1.1 四个环节与工具现状

| 环节 | 现在常用的工具 | 实际在做的动作 |
| --- | --- | --- |
| 写代码 | VS Code / JetBrains、Copilot / Cursor、LSP、eslint / ruff / golangci、pre-commit | 跳转定义、看 blame、等 CI 报错 |
| 本地调试 | 终端 + tmux、delve / pdb / gdb、Chrome DevTools、Docker Compose、curl / Postman、mitmproxy | 起服务、造请求、下断点 |
| 线上排查 | `tail -f`、ripgrep / grep、awk / sed / jq、less、`kubectl logs` / stern、ELK / Loki、Sentry | 过滤、统计、找上下几行 |
| 线上定位 | Jaeger / SkyWalking / OTel、Prometheus + Grafana、pprof / 火焰图、strace / perf、top / ss / lsof | 拼 traceId、看慢在哪一段 |
| 核对数据 | DBeaver / TablePlus / DataGrip、mysql / psql / redis-cli、慢查询、explain | 验证“代码错还是数据错” |
| 收尾沉淀 | git bisect / blame、GitHub Actions / Jenkins、工单、Wiki / Runbook | 找引入点、写复盘 |

## 1.2 六个真实痛点

1. **文本脏**：多行堆栈被按行拆散；键名各写各的（`err` / `error` / `err_msg`）；时间戳有 epoch 秒、毫秒、带时区三种混在一起；同一段字符串被转义了两三层。
2. **命令有门槛**：`grep | awk | sort | uniq -c | sort -rn` 是隐性技能，参数记不住，临时用还得查。
3. **工具散落在三处**：在线站（广告、要登录、要上传）、IDE 插件（只覆盖自己那点功能）、命令行（结果要手动搬运）——同一个动作要在三处找。
4. **重复劳动**：时间戳换算、把 JSON 字符串抠出来展开、算 p99、去重计数、编码风格互转，每次都手搓一遍。
5. **隐私顾虑**：要处理的往往是日志、密钥、用户数据——恰恰是不能上传到在线工具的东西。
6. **过程无法复用**：处理步骤散在脑子里，这次会做、下次忘了；团队里也没法把“我是这么查的”存下来。

## 1.3 结论：机会在“收敛”，不在“新增”

单点工具（格式化、二维码、密码生成）都已经有人做了，而且做得不差。没人靠“功能数量”赢过，因为用户最后比的还是**顺手程度**和**是否敢把数据放进去**。

所以这个产品不追求“什么都有”，只追求三件事：

1. **一个入口**：粘贴进去就识别、就给出能做的事，不再先选工具。
2. **比在线站好用一档**：每个留下来的工具都能处理真实项目里的脏输入（大文件、多重转义、行列级报错）。
3. **可信**：完全离线、免登录、数据不出本机；桌面与浏览器两端都是这个前提。
