# wt-go

基于 Viva 和 libghostty-vt 的桌面终端，支持多标签、分屏、profile 和配色方案，使用 `settings.json`。

当前主线已切换到 Viva。旧版保留在 `legacy/`，功能覆盖范围与验证方法见 [Viva 迁移说明](docs/Viva迁移.md)。

## 快速开始

```pwsh
git clone https://github.com/KiLiMe/wt-go.git; cd wt-go   # 1 取源码
pwsh ./Scripts/build.ps1                                  # 2 构建（Linux：./Scripts/build.sh）
./build/windows-amd64/wt-go.exe                           # 3 运行
```

发布页每个平台一个便携 zip：Windows 含 `wt-go.exe`、`ghostty-vt.dll`、`conpty\` 与 `data\`（便携模式），Linux 含 `wt-go`、`libghostty-vt.so`、`data/` 与 `wt-go.desktop`，均带 `LICENSE` 与随包第三方许可文件（`Viva-LICENSE.txt`、`Ghostty-LICENSE.txt`、`MyGo-LICENSE.txt`、`RemixIcon-*`，Windows 另带 `conpty/ConPTY-LICENSE.txt`）；解压即用，没有安装器或 `.deb`。
构建脚本参数：`-Test` / `--test` 先跑 gofmt 与 vet、测试，`-Clean` / `--clean` 清理 `build/` 里的产物（保留便携模式的 `data/`），`-Package` / `--package` 只出 `dist/`，`--install` 装到本机（Linux：`~/.local/opt/wt-go` 与菜单项，`data/` 原样保留）。

## 依赖环境

| 项 | 要求 | 出处 |
| --- | --- | --- |
| Go | 1.27.3 | `go.mod` |
| Viva | `v0.7.2` | `go.mod` |
| libghostty-vt | `befcdfd2c3a1`，构建时校验 SHA-256 | `internal/terminal/native/ghostty.json` |
| Windows | Windows 10 1809+ / 11（ConPTY） | 主要支持与验证目标 |
| Linux（实验性） | X11 或 XWayland、XCB、Pango、Cairo、CJK 字体，可选 Vulkan | 见下方安装命令 |
| macOS（实验性） | 可编译，CI 仅跑测试不打包 | `.github/workflows/ci.yml` |

Linux 运行库与字体安装：

```sh
# Debian / Ubuntu
sudo apt install libxcb1 libcairo2 libpango-1.0-0 libpangocairo-1.0-0 fonts-noto-cjk
# Fedora
sudo dnf install libxcb cairo pango pangocairo google-noto-sans-cjk-fonts
# Arch
sudo pacman -S libxcb cairo pango noto-fonts-cjk
```

## 文档

- [使用说明](docs/使用说明.md)：功能、交互、设置页与平台差异
- [配置参考](docs/配置参考.md)：`settings.json` 全字段、路径写法与默认键位
- [故障排查](docs/故障排查.md)：`wt-go diag`、故障码 `E1xx`–`E3xx` 与 `wt-go mcp`
- [代码导读](docs/代码导读.md)：包边界、渲染主循环、关键暗坑与发版流程
- [架构决策](docs/decisions.md)：关键架构与设计取舍（ADR）
- 开发约定见 [AGENTS.md](AGENTS.md)

## 许可

wt-go 采用 [MIT 许可证](LICENSE)（Copyright (c) 2026 KiLiMe）。随二进制分发的第三方组件保留原许可：

| 组件 | 用途 | 许可 |
| --- | --- | --- |
| Viva | 窗口、输入与渲染框架 | Apache-2.0（`Viva-LICENSE.txt`，源文件 `resources/licenses/Viva-LICENSE.txt`） |
| mygo（`KiLiMe/mygo`） | VT/PTY 绑定与 legacy 对照（代码来源与测试参考） | MIT（`MyGo-LICENSE.txt`，源文件 `internal/terminal/LICENSE`） |
| libghostty-vt（Ghostty） | 终端内核（`ghostty-vt.dll` / `libghostty-vt.so`） | MIT（`Ghostty-LICENSE.txt`，源文件 `resources/licenses/Ghostty-LICENSE.txt`） |
| Windows Terminal ConPTY | Windows 随包控制台（`conpty.dll` / `OpenConsole.exe`，随 Windows 包装 `conpty/ConPTY-LICENSE.txt`） | MIT（源文件 `resources/windows-*/conpty/ConPTY-LICENSE.txt`） |
| Remix Icon v4.8.0 | 界面图标（`internal/icons/svg/`） | Apache-2.0（随包 `RemixIcon-LICENSE.txt` / `RemixIcon-NOTICE.txt`，源文件 `internal/icons/LICENSE`、`internal/icons/NOTICE`） |
