# Viva 迁移说明

根目录的 `main.go`、Linux 与 Windows 构建脚本和 CI 都使用 Viva v0.7.2。旧版应用及其测试保存在 `legacy/` 独立模块中。该模块通过 `replace wtgo => ..` 复用设置、窗格、动作等基础包，不参与主程序编译。

## 运行与构建

```sh
go run ./tools/ghostty
go run .
go run . -d current
go run . -- /bin/sh
```

`--` 后面的命令仅用于本次运行。`diag`、`mcp`、`help` 和 `version` 可以直接调用，不需要原生库或图形会话。

```sh
./Scripts/build.sh --test
./Scripts/build.sh --package --expect 0.5.2
go run ./tools/vivabuild --target windows --arch amd64 --out dist
```

Windows 本地运行 `pwsh ./Scripts/build.ps1 -Test`。脚本从 `viva.toml` 读取版本，调用 `go tool viva build`，同时放入动态库和许可证。Windows 包还会带上 `conpty/`。日常构建在 `build/<os>-<arch>/`，分发构建在 `dist/<os>-<arch>/`。单独运行 `go tool viva build` 只生成程序，完整便携包由 `tools/vivabuild` 组装。便携目录 `data/` 中已有的设置和日志会保留。

## 模块与版本

- `internal/desktop` 管理窗口、快捷键、标签、分屏、配置、查找、命令面板和确认框。`internal/pane` 中的树只保存稳定 ID，窗口负责会话的创建与释放。
- `internal/terminal` 管理 PTY 和 Ghostty 状态。VT 绑定、PTY、ConPTY 键位兼容逻辑与对应测试来自 `github.com/KiLiMe/mygo` 的 `680cb128acef`，MIT 声明见 `internal/terminal/LICENSE`。`internal/termview` 负责 Viva 输入和字符网格绘制。Motty 仅作参考。
- libghostty-vt 固定为 `befcdfd2c3a1cb24d9ec886e93c95b2b5daa7028`。版本、下载地址和哈希见 `internal/terminal/native/ghostty.json`。运行时优先使用 `MYGO_GHOSTTY_VT` 指定的文件，其次使用程序旁和用户缓存中的库。加载前校验 SHA-256，运行时不下载。
- `internal/palette` 合并自定义、7 套内置和 617 套 Ghostty 配色。`go generate ./locales ./internal/icons` 更新消息访问函数和图标。

## 当前功能边界

- `Ctrl+Shift+T` 新建标签，`Ctrl+Tab` 切换，`Alt+Shift+Right` 或 `Alt+Shift+Down` 分屏，`Alt+方向键` 移动焦点，`Ctrl+Shift+W` 关闭窗格。可以拖动分割线或鼠标选择文本，`Ctrl+Shift+C` 复制。
- `Ctrl+Shift+F` 查找，`Ctrl+Shift+P` 打开命令面板。标签栏与窗口标题栏合并，新增标签旁的下拉菜单可选择 Shell。设置页可编辑语言、默认 profile、配色、标签宽度、字号、回滚容量、多行粘贴确认、关闭窗口确认和标签关闭确认。外部保存会触发重新加载。文件无效时保留运行中的有效设置，打开的旧草稿不会直接覆盖外部更新。
- 原版的完整设置页、快捷键录制、标签拖动与上下文菜单、链接打开、内联图片、Shell Integration、完整剪贴板策略和部分窗口行为尚未完全移植。设置文件仍使用原模型，能解析一个字段不代表新版界面已实现对应行为。

## 验证

```sh
go test -race -count=1 -timeout 60s ./...
go vet ./...
(cd legacy && go test ./...)
```

原生库测试默认在找不到库时跳过。先执行 `go run ./tools/ghostty`，或明确指定 `MYGO_GHOSTTY_VT` 可以验证固定构建。Linux 的 `internal/desktop/window_test.go` 和 `internal/termview/view_test.go` 使用 Viva Headless 驱动真实 Shell。Windows 交叉编译不能覆盖 ConPTY、输入法和窗口生命周期，需要 Windows 真机回归。
