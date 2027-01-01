# Viva 迁移说明

根目录的 `main.go`、Linux 与 Windows 构建脚本和 CI 都使用 Viva v0.7.2。旧版应用及其测试保存在 `legacy/` 独立模块中。该模块通过 `replace vivaterm => ..` 复用设置、窗格、动作等基础包，不参与主程序编译。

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

Windows 本地运行 `pwsh ./Scripts/build.ps1 -Test`。脚本从 `viva.toml` 读取版本，调用 `go tool viva build`，同时放入动态库与全部随包许可/声明文件（Viva、Ghostty、purego、x/sys、x/text、Go 标准库、mygo、Remix 及 Windows ConPTY）。Windows 包还会带上 `conpty/`。日常构建在 `build/<os>-<arch>/`，分发构建在 `dist/<os>-<arch>/`。单独运行 `go tool viva build` 只生成程序，完整便携包由 `tools/vivabuild` 组装。便携目录 `data/` 中已有的设置和日志会保留。

## 模块与版本

- `internal/desktop` 管理窗口、标签（设置页本身也是一个普通标签页）、快捷键、分屏、配置、热重载、窗口状态、浮层、链接打开与查找。`internal/pane` 中的树只保存稳定 ID，窗口负责会话的创建与释放。
- `internal/terminal` 管理 PTY 和 Ghostty 状态。VT 绑定、PTY、ConPTY 键位兼容逻辑与对应测试来自 `github.com/KiLiMe/mygo` 的 `680cb128acef`，MIT 声明见 `internal/terminal/LICENSE`。`internal/termview` 负责 Viva 输入和字符网格绘制。Motty 仅作参考。
- libghostty-vt 固定为 `befcdfd2c3a1cb24d9ec886e93c95b2b5daa7028`。版本、下载地址和哈希见 `internal/terminal/native/ghostty.json`。运行时优先使用 `VIVATERM_GHOSTTY_VT` 指定的文件，其次使用程序旁和用户缓存中的库。加载前校验 SHA-256，运行时不下载。
- `internal/palette` 合并自定义、7 套内置和 617 套 Ghostty 配色。`go generate ./locales ./internal/icons` 更新消息访问函数和图标。

## 当前功能边界

- 标签栏与窗口标题栏合并，支持新建/切换/拆分/关闭标签与窗格、拖动分割线、鼠标选择与 `Ctrl+Shift+C` 复制；标签右键菜单、重命名与设置标签页均可用。标签栏按旧版几何实现：标签栏高 38 DIP、标签高 30 DIP，宽度在 116–240 DIP 间按可用份额分配（`tabWidth: compact` 按加粗名称量宽并夹在 48–172 名称宽），固定 `+`/`▾`/设置按钮位置不随活动标签左右跳动；右侧保留 `dragRoom=56` DIP（设置按钮占最右 30 DIP，其左侧留 20 DIP 拖窗空白），`Config.MinWidth=483` DIP（容纳至少一个完整标签与全部固定控件；更窄时隐藏滚动控制并保留部分可见标签、固定控件不重叠）；标签总宽溢出时出现 `❮`/`❯` 左右滚动按钮与「全部标签页」列表按钮，滚轮/触控板横向滚动（`DeltaX` 优先否则 `DeltaY`，`Ctrl+滚轮` 按旧版 handler 同样横向滚动，`scrollMultiplier` 不作用于标签条），切标签/关闭/新建/`+` 自动 reveal 活动标签，滚轮与按钮两端 clamp 且到端淡出；仅标签本体开始拖动（6 DIP 阈值、插入位置指示、靠近视口边缘自动滚动且滚动后重算落点、到达滚动极限不再调度 16 ms 帧、拖出标签栏/窗口取消、标签集合变更或打开/关闭浮层时先取消拖动，固定按钮不可拖），松手按 `pane.Set.Move` 语义重排（含首尾、同索引、单标签与设置标签），移动活动标签保持其焦点，移动非活动标签使其成为活动标签并正确恢复终端输入与标题；窗口失活/`OnFocusLost`/平台 PointerCancel 与捕获丢失会立即取消拖动并停止自动滚动调度（`Config.OnPointer`/`OnDeactivate`/`OnFocusLost` + `c.WindowActive()`/PointerPass 捕获检查），之后可正常点击和开始新拖动；非活动标签预设图标按旧版 0.85 透明度绘制，关闭按钮仅在活动/悬停标签显示并保留占位，活动终端标签名用终端前景色、活动设置标签背景用窗口主题背景；全部标签列表的非活动图标同样按 0.85 绘制。设置页是普通标签页，`Ctrl+,` 或 `settings.open` 只切回原标签、不重建草稿；切到别的标签保留草稿与当前页面，关闭有未保存改动的设置标签页或窗口前会确认。
- 设置页包含「常规与启动」「终端与交互」「外观与排版」「配置文件」「快捷键」「高级与系统」六页，支持跨页搜索（字段标签、`settings.json` 键名、中英文页面名与关键词；窄窗口也显示可点击结果）、实时预览、校验横幅、保存前外部修改检测与未知键保留。配置文件页可增删改、隐藏、重置内置、重新探测与编辑名称/命令/参数/目录/颜色/图标；快捷键页支持录制、冲突检测与恢复默认；外观页的主题与终端配色分离，支持自定义配色复制/删除、字体与光标排版实时预览。
- 终端交互：右键策略按新标签固定；`rightClick: "menu"` 在指针处弹出终端上下文菜单，菜单项对齐主版（Copy / Paste / Select All / 分隔线 / Clear Terminal），无选区/无剪贴板/备用屏时对应项禁用（Paste 禁用态取打开菜单时的异步读取快照：先用上次缓存立即显示并刷新，执行时异步重读当前剪贴板），菜单自动翻转保持在窗口内，键盘可上下/首字母/Enter/Esc，关闭后恢复终端焦点，且按下与松开都不向鼠标上报程序泄漏右键事件；动作目录没有对应 Copy/Paste/SelectAll/ClearTerminal 动作，因此菜单不硬编码快捷键列；链接支持 OSC 8 / URL（含 `ftp://`、`mailto:`、`file://`，去掉句末标点）/路径（引号含空格、`--out=` 值、逗号后路径、`main.go:12:3:` 编译器形态，打开时去掉行列与尾冒号），鼠标上报时按住 Shift 才交给链接，链接打开失败在窗口显示 `E209`；支持选中即复制、多行粘贴确认；终端内置快捷键（复制/粘贴/全选/清屏及翻页/滚动首尾）已恢复，窗口动作键位优先于这些终端键，详见 [配置参考](配置参考.md)。剪贴板读取按 `deny` / `allow` / `ask` 工作：`ask` 用窗口确认框逐条确认；预览是请求时启动的异步读取，允许时按回答时的当前剪贴板返回（对齐主版），拒绝或 Esc 拒绝；OSC 52 / Kitty 的 primary 请求一律按协议拒绝，不读取普通 CLIPBOARD 也不写普通剪贴板；Kitty 5522 list-only 请求不弹框，按实际内容回答（空剪贴板为空成功列表，有文本为 `text/plain`）；异步读取以延迟回复保持顺序，请求按到达顺序排队（上限 16，超出立即拒绝），后台标签切回前台才弹，确认期间终端继续渲染，关闭标签/窗口或程序退出时清理未回答请求。`pointerText` 按新标签固定指针形状；程序发送有效的 `OSC 22` 形状名（包括显式 `text` 形状）可覆盖，无效形状被忽略；与 libghostty 一致，`RIS`/`Reset` 不会清除程序已请求的形状。
- 浮层：关于（显示 Viva 版本、运行时、ConPTY 来源、设置与日志路径等）、帧率读数、标签右键菜单与终端右键菜单（支持键盘导航与首字母）、标签重命名、确认框（含剪贴板读取确认）、增强命令面板和「全部标签页」列表（溢出时由标签条按钮打开，列出含视野外与设置标签在内的所有标签，序号/图标/换行全名/活动标记，按 `MatchTabs` 顺序字母模糊过滤并稳定排序，仅文本实际变化重置选择/滚动，支持方向键/`Ctrl+N/P`/Enter/Esc/点击与选中行滚入视野；关闭后恢复打开前的设置控件焦点，支持从终端选回设置标签时恢复最后设置焦点）；标签与终端菜单共用 `internal/desktop/menu.go` 的绘制/键盘代码；所有弹出菜单/浮层（含设置页的下拉弹层）同一时间只保留一个，打开其他浮层经 `closeExclusive` 关闭下拉弹层，下拉打开时全局快捷键不叠出第二层；模态与浮动菜单的激活键（Enter/Esc/首字母）忽略 `e.Repeat`，方向键导航与文本编辑器重复输入保留；`Window.modalOwner` 跟踪当前模态/native 文本上下文，`Window.key`/`shortcutKey` 与 `Window.text` 的 OnEvent 统一把该上下文消费的命名键和可打印字符记入 `activeModalKeys`，上下文关闭或切换（按钮/背景点击、快捷键等）时提升到 `swallowModalKeys`；`modalSwallow` 按同一 base key/text 且当前修饰符是记录修饰符的子集匹配（松开 Shift/Ctrl 后同键 repeat 仍被吞，增加修饰符如 plain Tab→Ctrl+Tab 不被误吞），其 repeat/release 被吞掉直到 release 或下一次 fresh 非 repeat 按下（含终端未请求 KeyReleases 的情形），避免按住 Enter 连续确认或关闭浮层后漏入终端；所有浮层关闭路径同时清 `w.focus` 让下一帧重新 `RequestFocus` 回终端，标签右键/终端右键菜单打开时滚轮被吞掉不滚动下方标签条。
- 终端绘制：活动窗格且窗口聚焦时按 `Cursor().Blinking` 以 600 ms 半周期请求重绘闪烁（Viva 帧时钟 `RequestFrameIn`，失焦/关闭/程序要求不闪/程序退出后不启动也不调度帧，仍绘制退出提示条）；`paddingColor` 区分 `background` / `extend`（整行自定义背景才延伸；孤立反色光标留本格；与相邻同色格合并后的 span 按主版 `paint.go` 规则 `cursor=false` 可延伸）/ `always`（默认背景也延伸）；Profile 12 套预设图标移植为 `internal/icons/presets/` 的多色 `gfx.Icon`，按 legacy `presets.go` 还原 `cmd` 尾线（x54..84,y84..96）、PowerShell 尾线（x71..101,y77..91）与 bash 竖线（y23..105）等几何，标签条与设置页图标选择器按原色绘制，自动/单字符模式与保存语义不变；块光标为实心光标色填充于文字之前、文字用光标文字色（非块光标在文字/hover 之后），精确层序为背景/padding → 低于背景图片 → 单元格背景/选区 → 搜索高亮 → 低于文字图片 → 块光标填充 → 文字/装饰 → 高于文字图片 → 链接 hover → 非块光标 → 滚动条；`SnapScale` 对 NaN/Inf/`<=0` 回退 1。
- 窗口状态：保存并恢复 `window-state.json` 的位置、大小与最大化状态；首次标签启动失败或配置读取失败时窗口不退出，保留空态/默认配置并在窗口提示故障码（`E301`/`E201` 等）。运行时写入 `vivaterm.log`，崩溃写崩溃日志。
- 内联图片（Kitty 图形协议）：会话默认存储预算 320 MiB（对齐主版 mygo）；线协议支持 PNG/RGB/RGBA 与分块传输（GrayAlpha/Gray 仅在解码路径支持，libghostty 拒绝 `f=3/f=4`），支持放置裁剪缩放、滚动/scrollback/备用屏、删除后清理；总预算超限时 Ghostty 淘汰最旧图片（及其 placement），单图超预算或尺寸超限才拒绝。HiDPI 下传给 Ghostty/PTY/鼠标编码器的 cell 是设备像素（`round(逻辑尺寸*scale)`），View 网格保持逻辑坐标；placement 的偏移/宽高按 scale 转逻辑坐标、源区域保持位图像素，绘制按 scale 裁剪到精确的 `cols*cellW × rows*cellH` 网格（padding 与右/下余量不画图），PTY 像素尺寸与鼠标/滚轮坐标均用设备像素。按 `ImageID+Generation` 缓存 premultiplied BGRA `gfx.Bitmap`（进程级原子分配 ID/每代新 Version；普通 placement `Visible=false` 或消失即淘汰，虚拟 placement 不检查 `Visible`，同 mygo；同 ID 更新先释放旧缓存再解码）；Z 序分低于背景/低于文字/高于文字三层；块光标填充在高于文字图片之前，链接 hover 下划线在高于文字图片之后、非块光标之前（对齐 mygo）。虚拟 Unicode 占位符 U+10EEEE 按 mygo 的设备格居中缩放与行列/ID 规则实现：普通图片不进入文本/查找/选区/链接命中，但占位符单元格本身仍是 U+10EEEE+组合符文本，仍出现在 Contents、Find、拖选与复制中（对齐 Ghostty/mygo）。320 MiB 是存储预算，解码/替换瞬间仍会同时持有 `Session.Image` 拷贝与新 BGRA 位图，峰值可高于预算；完全滚出视口的图片会淘汰缓存、滚回重解码（同 mygo 的性能取舍）。活动标签关闭按钮前景：终端标签用终端前景色、设置标签用主题 text，hover 背景均为该前景色 16% alpha。
- Shell Integration：主版 main 从未启用 `terminal.Options.ShellIntegration`，因此不移植 zsh 注入/OSC 133 提示符装饰/退出码 UI；VT 层 `RowPrompt` 仍保留 OSC 133 语义。
- GPU 加速设置已对齐 main：`gpuAcceleration`（`auto`/`off`，默认 `auto`）出现在设置页「外观与排版」和设置搜索索引；`off` 在创建窗口前设置 `VIVA_SOFTWARE_RENDERING=1`，由 Viva 在 Linux/macOS 走 CPU 光栅器、Windows 走 WARP 软件渲染；环境已有非空 `VIVA_SOFTWARE_RENDERING` 时优先，下次启动生效。
- 终端滚动条：仅在 `Scrollbar.Total > Len`、窗格高度足够容纳上下 2 DIP inset（`inner > 0`）且有指针在终端内或拖动中显示右侧 thumb（6 DIP 宽、12 DIP 轨道/命中带、上下 2 DIP、最短 24 DIP、终端前景色 35% alpha；拖动时向网格侧加宽 2 DIP）；按 thumb 保留抓取偏移不跳变，按轨道空白把 thumb 居中到指针并立即滚动，拖动按行滚动并夹紧顶/底；滚动条带不触发链接 hover/点击，按下不启动文本选区也不向程序发送鼠标事件；释放、窗口失活/失焦、平台 PointerCancel、指针离开窗口都会结束拖动且清掉定时/捕获状态；滚轮、图片/scrollback、查找高亮与之兼容；逻辑 DIP 命中与绘制经 SnapScale 换算设备像素。
- 查找：复用 libghostty `vt.Search`（`ViewportMatches`/`SelectedMatch`），`Session` 暴露 `SearchStatus`/`SearchSpans`；`vt.ViewportPoint` 只在 `0<=x<cols && 0<=y<rows` 时报告 `shown=true`（越界保留坐标/失败但为 false），`SearchSpans` 按原始端点裁剪到视口：跨视口匹配首可见行 `X0=0`、末可见行 `X1=cols-1`、中间行满宽，两端都越界时覆盖整个视口，宽字符匹配边缘扩展到占位尾列，选中匹配按同一匹配判定；所有可见匹配以暖黄底黑字高亮，选中匹配橙底黑字，重叠匹配先画普通再画选中，层序在选区之后、低于文字图片之前；输出/滚动时高亮与计数更新，选中匹配不在视野（含起点在视口上方）时按屏幕行滚到视图中部。查找栏跟随当前焦点终端窗格（切换分屏/终端标签时结束旧窗格搜索并把同一查询应用到新窗格，进入设置页/无终端标签关闭），定位在目标窗格右上，宽栏为输入框/状态/上/下/关闭互不重叠（状态在按钮左侧、点击不穿透），窄于 300 DIP 改为下方显示窗格名与状态，且第二行状态不越界；窄于 152 DIP 的极窄布局只保留输入框与关闭按钮（隐藏状态与上/下），窄于 140 DIP 再缩小边距与内边距，极窄关闭按钮图标按命中矩形等比缩小不溢出；非 compact 布局在窗格高度不足 38/56 DIP 时降为 compact 并把 prompt 纵向夹紧/缩短到窗格内；`syncPromptTarget` 在 `panes()` 之后执行，点击另一窗格时本帧即把查找栏切到新焦点窗格；所有命中区都在 prompt 内，显示「没有匹配 / 找到 N 个 / 第 i 个，共 N 个」，`Enter`/`Shift+Enter` 及上下按钮切换；搜索推进只在 `Session.Frame` 的 3 ms 预算内进行，`drawPrompt` 只读状态并在 `Searching` 时逐帧请求重绘，完成搜索的那一帧直接绘制完整高亮。搜索高亮不写入终端 selection：用户拖选、选中即复制、右键复制与 `Ctrl+Shift+C` 始终作用于用户选区；关闭查找只清搜索高亮，不残留搜索选区也不清用户选区。
- 拖选自动滚动：主键拖出网格上/下边界（含进入 padding 或窗口外）每 40 ms 滚一行并扩展选区、保持锚点；回到网格内、到滚动边界、释放、失焦/失活、平台 PointerCancel、打开浮层或切换标签时停止且不再调度 `RequestFrameIn`。Ghostty auto-tick 本身执行滚动（不额外 `ScrollBy`，避免每步双行），Shift 扩展选区手动滚动后 `ExtendSelection`；Alt 矩形在拖动/tick 期间保持；鼠标上报模式下 Shift 拖选可用。
- 尚未完全对齐旧版的部分及当前限制，按责任层分为三类：

### 应用层已处理与待处理项

- **已处理（B1/B2/B3/B7/B8/B9）**：终端聚焦时已恢复旧版默认终端快捷键：复制 `Ctrl+Shift+C` / `Ctrl+Insert`（macOS `Cmd+C`）、粘贴 `Ctrl+Shift+V` / `Shift+Insert`（macOS `Cmd+V`，复用多行粘贴确认与剪贴板策略）、全选 `Ctrl+Shift+A`（macOS `Cmd+A`）、清屏 `Ctrl+Shift+K`（macOS `Cmd+K`，备用屏不执行），翻页 `Shift+PageUp/Down` 全平台；Windows 另有 `Ctrl+Shift+PageUp/Down`，macOS 另有 `Cmd+PageUp/Down`；滚动首尾非 Windows/macOS 用 `Shift+Home/End`，Windows 用 `Ctrl+Shift+Home/End`，macOS 用 `Cmd+Home/End`（macOS 不映射 `Shift+Home/End`）。窗口/用户 `keybindings` 优先，模态浮层、设置页、查找栏与重命名输入框不触发。B2：终端向 Viva 请求 `KeyReleases`，`View.Key` 把 press/release（含修饰键）交给 Ghostty 键编码器；按键按 press/release 在所属 `View` 内配对；切标签/切窗格、拖拽使活动标签改变、打开设置/查找/菜单/模态/浮层，以及窗口失焦/失活时清理跟踪（关闭后台标签等键盘焦点未变时不误清），未匹配的 repeat/release 丢弃；release 只在程序启用 Kitty keyboard event types 等协议时按 Ghostty 语义编码，默认不凭空发送。新终端默认用 `SetModeDefault(ModeGraphemes, true)` 开启字素簇，程序可用 DEC mode 2027 开关，RIS/Reset 恢复默认；`SetTerminfoName` 与 PTY `TERM` 一致（缺省或空值为 `xterm-256color`），XTGETTCAP 回复与 `TERM` 对齐。B2 的自动化验证基于 headless、Unix PTY 与源码核对；Windows AltGr/IME 与 macOS 真机键盘输入路径尚未在真机验证。B3：滚轮按 Viva `ScrollEvent` 的 `Precise`/`Pages`/`DeltaX` 与终端模式分流：Linux（XCB、GTK X11、GTK Wayland 均为 48 DIP/档）与 macOS（AppKit 10 DIP/档）离散滚轮一档按旧版 `3 × scrollMultiplier` 行滚动，Windows 按 Viva `WheelPixels` 的 16 DIP/行跟随系统“每次滚动行数”并乘 `scrollMultiplier`（`Delta=16×行数` → `行数 × scrollMultiplier` 行），均不随字号/单元格高度变化；高精度触控板按逻辑 DIP 距离/单元格高度 × `scrollMultiplier` 累计，`Pages`（系统“一屏一档”）按视口 `rows-1` 行滚动且不乘倍率；横向滚轮/触控板在程序鼠标追踪（且未按 Shift）时以鼠标按钮 6/7 上报，否则不消费且不误作纵向；备用屏 + DEC mode 1007 在未被鼠标追踪接管时发送无修饰符上下方向键；`scrollMultiplier` 只在 `View` 应用一次，标签条不乘倍率。B3 新增每终端本地临时字号缩放（`Ctrl/Cmd + 滚轮` 与 `Ctrl/Cmd + =/-/0`，不落盘；全局字号设置变更时以新基准重置本地偏移，`0` 重置）。B3 自动化验证基于 headless、Unix PTY 与驱动事件；Windows 高精度滚轮/系统“一页一档”与 macOS 实机滚轮尚未真机验证。Viva v0.7.2 原生滚轮回调不填 `ScrollPhase`，触控板 momentum 仅由 touch/合成事件携带；本地 momentum 逻辑仅用合成 `ScrollPhaseFinger`/`ScrollPhaseMomentum` 测试，不声称原生 momentum 已验证。B9：终端程序读取（OSC 52/Kitty）、用户粘贴（快捷键/右键/菜单）与右键菜单禁用态快照统一走异步剪贴板；Viva 的 `app.PrimarySelection`/`SetPrimarySelection` 仅 Linux 提供（其他平台返回 `ErrUnsupported`），本项按旧版统一拒绝 primary，不路由 PRIMARY 以免跨平台语义分叉：经后台 goroutine 调用 `app.ClipboardTextAsync` 并经 `Config.Delivery` 把结果交回窗口线程；libghostty 的 ClipboardRead 回调只允许同步返回，但绑定提供 `ClipboardDeferred`/`AnswerClipboard` 延迟回复，因此 `Session` 通过 `ClipboardReadAsync` 在读取完成后写入 PTY，保持允许/询问/Kitty list-only 的顺序，队列上限 16；primary 读写一律拒绝且不触碰普通剪贴板，primary 读取在已有未回答读取时排队拒绝以保持协议顺序（队列满时立即拒绝优先）；`ask` 预览为请求时异步快照，允许时重读当前剪贴板；菜单打开时用缓存即时显示并异步刷新，执行时异步重读；粘贴重复触发以最新一次为准，关闭标签/窗口清除 pending，多行确认在读取完成后弹出。B9 自动化验证基于 headless、Unix PTY 与注入的慢/延迟读取器；Viva v0.7.2 的 native `app.ClipboardTextAsync` 实际同步调用 `ClipboardText`，因此应用层用后台 goroutine 包装；后台 goroutine 只是包住 Viva 调用：Linux XCB 与 Windows Win32 才在后台线程读取；Linux GTK 后端（GTK X11/Wayland）经 `onMain`，macOS AppKit 经 `viva_on_main_sync`/`dispatch_sync(main)` 派发回主线程并等待，慢或繁忙时仍可能卡住 UI（见平台约束）；真实 GTK/X11、macOS、Windows 慢所有者与 primary 真机行为尚未验证。 B8：链接识别把连续软换行行（`Session.RowWrapped`/`vt.Terminal.Row` 直到未 wrap 或视口边界，硬换行终止）作为一个逻辑行，使用 `RowTextCells` 的每 rune 列号与 cell 宽度（宽字符占位尾列、占位符按其 cell 宽度）映射到线性列并还原为每行 hover 段落；URL、路径、引号含空格路径、`--out=`、`file:行:列:` 与 OSC 8 超链接均可跨 2–3 行完整命中、逐行点击和按行画下划线，普通文本不会并入相邻 OSC 8；`links.hover` 保存全部段落，层序仍高于文字图片且在非块光标之前，移出/拖选/清屏/菜单或标签切换（`ClearHover`/`CancelPointer`）/失焦/滚动/缩放/尺寸变化后由每帧重算清理。URL 主正则改为显式 ASCII 允许区间，允许集与旧版等价（排除空白、双引号、单引号、尖括号、反引号与非 ASCII），便于审计并避免误收包裹引号；只扫描视口内可见软换行行，因此链接 scheme 在视口上方时不识别、跨到视口下方时可能只匹配可见前缀（与旧版一致）。验证基于真实 Unix PTY/Session、headless 像素采样与 Snapshot；Windows/macOS 与真实 Wayland 真机交互仍未逐项验证。 B7：终端文本按行合并为 `LabelRunsWithIdentity` 的 `TextRun`（每行一个稳定 `TextIdentity`，由 `RowID` 派生，窄/宽字符与组合字素按列拆分，非 ASCII 各自成 run，未启用连字），并按包含字素、样式、颜色、选区/搜索/光标、对比度、字体度量与缩放的行键缓存经缓存行（未变行不重建 run/deco）；实现 `Faint`（对比度后 50% alpha）、`Overline`、单/双/点/虚/波浪下划线与 `UnderlineColor`、删除线（线宽 `round(size*scale/14)` DIP、位置按基线随字号缩放，几何绘制不依赖 TextRun 的单线装饰），`Blink` 与旧版一致忽略；盒线、方块、Braille、几何形状、Legacy Computing 与 Powerline 等 cell glyph 跳过 `minimumContrast`，其余文字保留；Powerline `E0B0–E0B7`（以及 Viva 已覆盖的 `E0B0–E0D4`）由 Viva `LabelRuns` 的 cell glyph 几何按 cell 高度绘制（核对 v0.7.2 `gfx/powerline.go` 与 `IsCellGlyph` 已包含，未再重复应用层几何），测试覆盖固定字号 15 下不同 `LineHeight`（1 与 1.6）的 `E0B0–E0B7` 满格对齐，以及形状删除线/上划线使用对比度色而本体跳过对比度。B7 自动化验证基于 headless 截图/像素采样与 Snapshot `Texts`/`TextRuns` 检查；Windows/Linux/macOS 真机字体渲染、HiDPI 与复杂脚本未逐项真机回归。
- **待处理（应用层可修，不依赖 Viva 新 API）**：旧版 Windows 的 performable `Ctrl+C`/`Ctrl+V` 尚未移植；字体候选校验/E204 诊断与字体列表同步加载退化；透明度多层 alpha 叠加导致实际不透明度偏高且图片不随透明度淡出；IME 预编辑字体/宽度；文本连字（Ligatures）策略尚未启用；Linux GTK 与 macOS AppKit 剪贴板读取仍在主线程等待（见平台约束）；Viva 诊断/Linux 系统库检查；本地 pprof 未接；全屏/混合 DPI 与 Windows/Linux 最大化状态保存；标签栏右键「窗口菜单」（最小化/关闭/设置入口）；macOS 打包签名/菜单与 Option 配置等。

### 需 Viva 上游支持、当前暂停的项（ADR-111）

上游 Viva GUI 修改已暂停；下列能力需 Viva 提供新公开 API，暂列已知限制并持续跟踪，待上游提供 API 后再重新评估（不是永久无法解决，也不包含上面的应用层问题）：

1. **标题栏运行时高度**：旧版窗口化 38 DIP、最大化 30 DIP；当前 `Config.TitlebarHeight` 固定 38 DIP，最大化不收缩。
2. **公开最大化/还原切换 API**：`app.Window` 没有设置最大化/还原的公开方法，标题栏窗口菜单 Restore/Maximize 受限；Minimize/Close/Settings 不受此限。另 Viva 在 macOS 忽略 `Config.Maximized` 且不调用 `OnMaximize`，因此 macOS 最大化状态保存/恢复无法在应用层修复（只有 Windows/Linux 可作为应用层修复，见下方平台约束）。
3. **窗口控制按钮隐藏/改序/摆放**：Windows/Linux 自定义标题栏由 Viva 固定绘制尾端三按钮，`WindowControlsStyle` 只能改外观/文案/配色，不能隐藏、改序或放到左侧；macOS 原生 traffic lights 不受影响。
4. **`DrawBitmapRegion` 的区域绘制 `DevicePixels`**：区域绘制不能标记 `DevicePixels`，分数缩放（125%/150%）Kitty 图片网格边缘最多 1 设备像素 bleed（现有测试覆盖该边界）。
5. **运行期 GPU/软件渲染器切换**：`gpuAcceleration=off` 经 `VIVA_SOFTWARE_RENDERING` 在创建窗口前决定，改设置需重启；环境变量已有非空值时优先（ADR-109）。

### 平台与原生库约束

- **剪贴板（异步读取限制）**：Viva v0.7.2 的 native `app.ClipboardTextAsync` 在非 Web 平台同步调用 `ClipboardText`；本应用在后台 goroutine 调用并经 `Config.Delivery` 回到窗口线程。后台 goroutine 仅包住 Viva 调用，不能让这些后端真正异步：Linux GTK（`gtk_system_linux.go` 的 `onMain`）会把读取派发回 GTK 主线程并等待 `gtk_clipboard_wait_for_text`；macOS AppKit（`system_darwin.m` 的 `viva_on_main_sync`/`dispatch_sync(main)`）同样派发回主线程等待；慢或繁忙的剪贴板所有者仍可能卡住 UI。只有 Linux XCB 与 Windows Win32 在后台线程执行读取。未真机验证：Linux GTK X11/Wayland 与 macOS 主线程等待/慢所有者、Windows 真机剪贴板、三平台 primary 请求。
- **Linux（实验性）**：X11/XWayland 使用 XCB（需系统 XCB、Pango、Cairo）；Wayland 会话且系统有 GTK3 时 Viva 启动先尝试 GTK Wayland（GTK3 系统库，可选/原生 Wayland 依赖，非 X11/XWayland 必需），失败或无 GTK3 时回退 XWayland；既无 GTK3 又无 XWayland 不可用；`GDK_BACKEND=x11` 可强制 XCB 路径。XCB 输入法走 IBus/Fcitx5（经 IBus 前端）/Fcitx4，不支持仅 XIM；GTK Wayland 才走 GTK 输入法（如 `GTK_IM_MODULE`）。原生 Wayland 未在本分支真机验证；Wayland 下窗口位置与置顶受合成器限制，主进程被 `kill -9` 时子 shell 可能残留一次。
- **Windows ConPTY**：便携包随带 `conpty/`（ADR-82），缺失时按 `VIVATERM_CONPTY` → 程序旁 → 系统 conhost 顺序回退；系统 conhost 会自行回答查询、可能丢弃程序所需回复或要求 `ENABLE_VIRTUAL_TERMINAL_INPUT`（ADR-72/73/81）。Windows 真机窗口、HiDPI、输入法、鼠标、剪贴板（含慢所有者/primary）仍需回归。
- **libghostty-vt**：固定版本 `befcdfd2c3a1` 与 SHA-256 校验，运行时不联网；按 `VIVATERM_GHOSTTY_VT` → exe 同目录 → 用户缓存 `vivaterm/natives/<sha256>/` 查找，缺失报 `E102`。VT/渲染能力受该固定版本绑定与 libghostty API 范围约束。
- **macOS（实验性）**：当前仅保证可编译并跑测试，未接打包/签名；真实窗口、菜单、输入法、快捷键与剪贴板/primary 仍需真机验证。Viva 在 macOS 忽略 `Config.Maximized`，且 `OnMaximize` 不回调（见 `app.Config` 的 `Maximized`/`OnMaximize` 文档）；因此最大化状态保存/恢复只在 Windows/Linux 可作为应用层修复，macOS 需 Viva 上游支持。

## 验证

```sh
go test -race -count=1 -timeout 120s ./...
go vet ./...
(cd legacy && go test ./...)
```

原生库测试默认在找不到库时跳过。先执行 `go run ./tools/ghostty`，或明确指定 `VIVATERM_GHOSTTY_VT` 可以验证固定构建。Linux 的 `internal/desktop/window_test.go` 和 `internal/termview/view_test.go` 使用 Viva Headless 驱动真实 Shell。Windows 交叉编译不能覆盖 ConPTY、输入法和窗口生命周期，需要 Windows 真机回归。
