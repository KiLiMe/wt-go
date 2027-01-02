# vivaterm

基于 Viva 和 libghostty-vt 的桌面终端，支持多标签、分屏、profile 和配色方案，使用 `settings.json`。

当前主线已切换到 Viva。旧版保留在 `legacy/`，功能覆盖范围与验证方法见 [Viva 迁移说明](docs/Viva迁移.md)。

## 快速开始

```pwsh
git clone https://github.com/KiLiMe/vivaterm.git; cd vivaterm   # 1 取源码
pwsh ./Scripts/build.ps1                                  # 2 构建（Linux：./Scripts/build.sh）
./build/windows-amd64/vivaterm.exe                        # 3 运行
```

发布页每个平台一个便携 zip：Windows 含 `vivaterm.exe`、`ghostty-vt.dll`、`conpty\` 与 `data\`（便携模式），Linux 含 `vivaterm`、`libghostty-vt.so`、`data/`，均带 `LICENSE` 与随包第三方许可/声明文件（`Viva-LICENSE.txt`、`Viva-NOTICE.txt`、`Viva-THIRD_PARTY_NOTICES.md`、`Ghostty-LICENSE.txt`、`purego-LICENSE.txt`、`x-sys-LICENSE.txt`、`x-sys-PATENTS.txt`、`x-text-LICENSE.txt`、`x-text-PATENTS.txt`、`Go-LICENSE.txt`、`MyGo-LICENSE.txt`、`RemixIcon-*`，Windows 另带 `conpty/ConPTY-LICENSE.txt`）；macOS 便携 zip 是**未签名、未公证**的 `vivaterm.app`（含 `Contents/MacOS/libghostty-vt.dylib` 与 `Contents/Resources/` 许可证/图标），首次打开可能被 Gatekeeper 拦截，需右键「打开」或本机临时签名，正式分发需 Apple 开发者证书；解压即用，没有安装器或 `.deb`。
构建脚本参数：`-Test` / `--test` 先跑 gofmt 与 vet、测试，`-Clean` / `--clean` 清理 `build/` 里的产物（保留便携模式的 `data/`），`-Package` / `--package` 只出 `dist/`，`--install` 装到本机（Linux：`~/.local/opt/vivaterm` 与 `vivaterm.desktop` 菜单项，`data/` 原样保留）。macOS（实验性）须在 macOS 宿主构建（Viva 的 Cocoa/Metal 桥使用 cgo，不能从 Linux/Windows 交叉编译）：`./Scripts/build.sh --package` 产出 `dist/darwin-<arch>/vivaterm.app`（未签名），`go run ./tools/vivabuild -target darwin` 在其他宿主会明确报错；签名/公证尚未接入 CI。

## 依赖环境

| 项 | 要求 | 出处 |
| --- | --- | --- |
| Go | 1.27.3 | `go.mod` |
| Viva | `v0.7.2` | `go.mod` |
| libghostty-vt | `befcdfd2c3a1`，构建时校验 SHA-256 | `internal/terminal/native/ghostty.json` |
| Windows | Windows 10 1809+ / 11（ConPTY） | 主要支持与验证目标 |
| Linux（实验性） | X11/XWayland 使用 XCB、Pango、Cairo、CJK 字体，可选 Vulkan；Wayland 会话与 GTK3 可选走原生 GTK Wayland，无 GTK3 回退 XWayland | 见下方安装命令与说明 |
| macOS（实验性） | macOS 13+；需在 macOS 宿主构建（Cocoa/Metal cgo），CI 跑测试并打包未签名 `.app` zip；真机窗口/菜单/Option 未验证，签名/公证需开发者证书 | `.github/workflows/ci.yml` |

Linux 运行库与字体安装：

```sh
# Debian / Ubuntu：X11/XWayland 必需（XCB、文字渲染与 CJK 字体）
sudo apt install libxcb1 libcairo2 libpango-1.0-0 libpangocairo-1.0-0 fonts-noto-cjk
# Debian / Ubuntu：GTK3 可选，仅 Wayland 会话下的原生 GTK Wayland 需要（Ubuntu 24.04+ 包名为 libgtk-3-0t64）
sudo apt install libgtk-3-0

# Fedora：X11/XWayland 必需
sudo dnf install libxcb cairo pango pangocairo google-noto-sans-cjk-fonts
# Fedora：GTK3 可选
sudo dnf install gtk3

# Arch：X11/XWayland 必需
sudo pacman -S libxcb cairo pango noto-fonts-cjk
# Arch：GTK3 可选
sudo pacman -S gtk3
```

Linux 后端选择（Viva v0.7.2 实际行为）：X11/XWayland 使用 XCB；处于 Wayland 会话且系统安装了 GTK3（3.22+）时，启动会先尝试 GTK Wayland（需要 GTK3 系统库，属可选的 Wayland 原生依赖，**不是** X11/XWayland 的必需依赖）；GTK3 不可用或无法连接 Wayland 时回退 XWayland（需要可用的 X11/XWayland `DISPLAY`）；既无 GTK3 又无 XWayland 时无法启动。`GDK_BACKEND=x11` 可强制 XCB 路径。Linux 支持仍为实验性，原生 Wayland 路径未在本分支做真机验证。

## 文档

- [使用说明](docs/使用说明.md)：功能、交互、设置页与平台差异
- [配置参考](docs/配置参考.md)：`settings.json` 全字段、路径写法与默认键位
- [故障排查](docs/故障排查.md)：`vivaterm diag`、故障码 `E1xx`–`E3xx` 与 `vivaterm mcp`
- [代码导读](docs/代码导读.md)：包边界、渲染主循环、关键暗坑与发版流程
- [架构决策](docs/decisions.md)：关键架构与设计取舍（ADR）
- 开发约定见 [AGENTS.md](AGENTS.md)

## 许可

vivaterm 采用 [MIT 许可证](LICENSE)（Copyright (c) 2026 KiLiMe）。随二进制分发的第三方组件保留原许可：

| 组件 | 用途 | 许可 |
| --- | --- | --- |
| Viva | 窗口、输入与渲染框架（`v0.7.2`） | Apache-2.0（`Viva-LICENSE.txt`；NOTICE 与第三方声明见 `Viva-NOTICE.txt`、`Viva-THIRD_PARTY_NOTICES.md`，源文件 `resources/licenses/`） |
| Go 标准库 | Go 运行时（`go.mod` 要求 Go 1.27.3） | BSD-3-Clause（`Go-LICENSE.txt`，源文件 `resources/licenses/Go-LICENSE.txt`，Go 官方 LICENSE 文本） |
| purego | 动态库绑定（`github.com/ebitengine/purego` v0.11.1） | Apache-2.0（`purego-LICENSE.txt`，源文件 `resources/licenses/purego-LICENSE.txt`） |
| golang.org/x/sys | 系统调用（v0.50.0） | BSD-3-Clause（`x-sys-LICENSE.txt`、`x-sys-PATENTS.txt`，源文件 `resources/licenses/`） |
| golang.org/x/text | 语言与文本处理（v0.44.0） | BSD-3-Clause（`x-text-LICENSE.txt`、`x-text-PATENTS.txt`，源文件 `resources/licenses/`） |
| mygo（`KiLiMe/mygo`） | VT/PTY 绑定与 legacy 对照（代码来源与测试参考） | MIT（`MyGo-LICENSE.txt`，源文件 `internal/terminal/LICENSE`） |
| libghostty-vt（Ghostty） | 终端内核（`ghostty-vt.dll` / `libghostty-vt.so` / `libghostty-vt.dylib`） | MIT（`Ghostty-LICENSE.txt`，源文件 `resources/licenses/Ghostty-LICENSE.txt`） |
| Windows Terminal ConPTY | Windows 随包控制台（`conpty.dll` / `OpenConsole.exe`，随 Windows 包装 `conpty/ConPTY-LICENSE.txt`） | MIT（源文件 `resources/windows-*/conpty/ConPTY-LICENSE.txt`） |
| Remix Icon v4.8.0 | 界面图标（`internal/icons/svg/`） | Apache-2.0（随包 `RemixIcon-LICENSE.txt` / `RemixIcon-NOTICE.txt`，源文件 `internal/icons/LICENSE`、`internal/icons/NOTICE`） |
