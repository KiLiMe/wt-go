# AGENTS.md

## 约定

- 始终以干净、模块化的方式写代码，架构合理、职责分离。不要因为提了需求就硬塞功能。如果找不到自然的方式实现，且认为该重构才能让整体更干净，提前停下来说明。
- 项目根路径 AGENTS.md 只写约定、验证和路径，其他放到 docs
- 始终以干净、模块化的方式写代码，架构合理、职责分离。
- 不要因为是我提的需求就硬塞功能。如果找不到自然的方式实现，且你认为该重构才能让整体更干净，那就提前停下来说明。
- 代码注释用英文；注释解释“为什么”，不复述代码

## 验证

- 界面交互与截图用 Viva 自带的 headless 会话（`github.com/vivaui/viva/headless`）验证，不要用 XTest 之类控制用户屏幕。
- 用法：`w, err := desktop.Open(settings, args)` 后 `headless.Open(w.Config(), nil, headless.Options{Scale: 1})` 打开会话，通过 `Session` 的 `Move` / `Press` / `Release` / `Click` / `DoubleClick` / `Type` / `Keys` 驱动输入，`Frame()` 或 `Snapshot()` 取状态，`Screenshot(path)` 或 `Image()` 保存截图；无头单元测试用 `app.Driver`，窗口夹具见 `internal/desktop/prefs_testutil_test.go` 的 `openTest` / `openWindowTest`。
- 临时截图放 `tmp_agent/`，验证完清理；不要提交到仓库。


## 路径

| 路径 | 内容 |
| --- | --- |
| `main.go` | 入口，一行 `os.Exit(desktop.Run())` |
| `internal/desktop/` | 应用状态与动作：标签、窗格、设置读写、热重载、浮层管理、进程生命周期、命令面板与查找栏 |
| `internal/terminal/` | 会话、PTY/ConPTY、Ghostty VT 绑定与动态库清单、剪贴板、查找、指针/选区与自动滚动 |
| `internal/termview/` | Viva 终端网格、输入、选择与滚动、链接、内联图片、滚动条、查找高亮与自动滚动 |
| `tools/ghostty/` / `tools/vivabuild/` | 固定版本原生库获取和校验、跨平台便携包组装 |
| `legacy/` | 旧 MyGo 前端，独立 Go 模块 |
| `internal/action/` | 动作目录：id、标题、分组、默认键位、连发标志（纯函数） |
| `internal/pane/` | 窗格树与标签集合（`Tab`/`Node`/`Set`）：切分、焦点、关闭补位；不做 IO |
| `internal/layout/` | 窗格树的几何计算（矩形与分割线），不认识终端 |
| `internal/profile/` | profile 模型、自动发现合并、默认/设备解析、标签标记（纯函数） |
| `internal/store/` | `settings.json` 的解析、序列化、默认值、未知键保留与范围校验（纯函数） |
| `internal/palette/` | 配色：自定义 > 内置 7 套 > Ghostty 617 套（纯函数） |
| `internal/sys/` | 系统服务：路径（便携版 `data` 目录，ADR-83）、原子写、坏配置归档、Job Object、shell 探测、进程树判定、打开路径/网址、崩溃日志 |
| `internal/i18n/` | 按 key 说一句话（`T`/`F`/`Has`），使用当前应用语言 |
| `locales/` | 消息目录：`en.json` / `zh-Hans.json` 与 `go generate ./locales` 出的 `catalog_gen.go` |
| `internal/icons/` | Remix Icon v4.8.0 SVG（`go generate ./internal/icons`），由 Viva `gfx` 绘制（纯函数） |
| `internal/fault/` | 故障码与一行含义：日志、`vivaterm diag`、文档共用一套编号（纯函数） |
| `internal/cli/` | 不开窗口部分：`vivaterm diag` 报告、`vivaterm mcp` 工具（只调 `internal/sys`） |
| `internal/mcp/` | 精简 MCP 服务器：JSON-RPC 2.0 over stdio + tools/resources（只用标准库） |
| `tools/genicon/` | 用 `uv run tools/genicon/render.py` 从 SVG 生成应用图标 |
| `resources/icon.svg` / `resources/icon.png` | 应用图标源文件与 1024×1024 PNG，`viva build` 将 PNG 打包进 exe |
| `resources/windows-<goarch>/conpty/` | 随包 ConPTY（`conpty.dll` / `OpenConsole.exe` / `ConPTY-LICENSE.txt`，ADR-82）；哈希钉在 `Scripts/conpty.json`，`conpty_test.go` 校验 |
| `resources/data/README.txt` | 装出来是 exe 旁的 `data/README.txt`：同目录存在 `data` 目录即走便携模式（ADR-83） |
| `Scripts/build.ps1` / `build.sh` | 日常构建与打包（`-Test`/`--test`、`-Clean`/`--clean`、`-Package`/`--package`、`--install` 仅 Linux：装到 `~/.local/opt`、`-Version`/`--expect <版本>`） |
| `docs/Viva迁移.md` | 当前 Viva 实现的功能边界、构建与验证入口（其他文档见 `docs/`） |
| `docs/` | `使用说明.md` / `配置参考.md` / `故障排查.md` / `代码导读.md` / `性能优化.md` / `内存优化.md` / `decisions.md` |
| `viva.toml` | `go tool viva build` 的包名、版本与打包信息 |
| `refs/` | 只读参考项目（`.gitignore`），清单见 `refs/AGENTS.md` |
| `_ref/` | 第三方参考项目，清单见 `_ref/AGENTS.md` |
