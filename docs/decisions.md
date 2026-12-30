# 架构决策记录（ADR）

只保留仍具参考价值的决定、核心理由与关键代价；测试清单、调查过程与实现行号已省略（以代码与 `git log` 为准）。

## 总表

| 编号 | 决定 | 状态 |
| --- | --- | --- |
| ADR-01 | 用 mygo 而不是 WPF/Electron/Tauri | 有效 |
| ADR-02 | 终端内核用 libghostty-vt，不自研 VT | 有效 |
| ADR-03 | 只接管自己创建的进程 | 有效 |
| ADR-04 | 配置格式自定，不兼容 WT 的 settings.json | 有效 |
| ADR-05 | 界面与动作分离 | 有效 |
| ADR-06 | 先不到 sshterm 里改 | 有效 |
| ADR-07 | 窗格树独立为 `internal/pane` | 有效 |
| ADR-08 | OS 副作用集中到 `internal/sys`，纯解析包不做 IO | 有效 |
| ADR-09 | 会话常驻（退出后进程不结束）暂不采用 | 有效 |
| ADR-10 | 配色方案：自定义 > 内置 7 套 > Ghostty 617 套 | 有效 |
| ADR-11 | 标签栏兼作标题栏 | 有效（ADR-28 补齐 Linux） |
| ADR-12 | 窗格几何与焦点移动用矩形判定，不用树序 | 有效 |
| ADR-13 | 键盘焦点每帧用 `Element.Focus()` 保持 | 有效 |
| ADR-14 | 设置页实时预览：改了就应用，保存只负责写盘 | 有效 |
| ADR-15 | profile 编辑用工作副本，保存时才写回 | 有效 |
| ADR-16 | 热重载以文件字节为准，有未保存改动时不覆盖 | 有效 |
| ADR-17 | 多行粘贴确认在 `terminal.Options.OnPaste` 里拦 | 有效 |
| ADR-18 | 启动大小（列×行）用两次测量 | 已被 ADR-46 取代 |
| ADR-19 | 子进程收尾用 Job Object（`BREAKAWAY_OK` 用于重置重启） | 有效 |
| ADR-20 | 崩溃日志写在配置/崩溃目录，写完后重新 panic | 有效 |
| ADR-21 | 失败给编号，日志写文件，`diag` 一次说完 | 有效 |
| ADR-22 | 排查接口用 MCP 走 stdio，不做 HTTP | 有效 |
| ADR-23 | 设置页列出动作目录的每一条，录制以动作 id 为键 | 有效 |
| ADR-24 | 标签宽度用 `Context.MeasureText` 量，不再估算 | 有效 |
| ADR-25 | 关闭确认：按进程树判断（`running` / `always` / `never`） | 有效 |
| ADR-26 | 标签条自己滚动：溢出出箭头 + 视口接管滚轮 | 有效 |
| ADR-27 | `diag --redact`：个人路径脱敏 | 有效 |
| ADR-28 | Linux 也用自绘标题栏，按钮跟随桌面布局 | 有效 |
| ADR-29 | 字体族不是等宽就跳过它、用列表里下一个等宽的，整列都不行才回落到 `monospace`（原为整列直接回落，ADR-87 一并改掉） | 有效（修订） |
| ADR-30 | 设置页控件用现成的，不手搓 | 有效 |
| ADR-31 | 界面主题从配色方案推导 | 有效（ADR-64 拆分） |
| ADR-32 | Linux 用内存 fontconfig 规则保住文字颜色 | 有效 |
| ADR-33 | 界面图标用打进二进制的 SVG，不用字体字形 | 有效 |
| ADR-34 | 自定义配色按「基名 + (custom)」命名，行尾给删除 | 有效 |
| ADR-35 | 启动探测到的 shell 写入配置，仅首次创建文件时执行 | 有效 |
| ADR-36 | 字体列表按需枚举，等宽判定按 `(family, size)` 记忆化 | 有效 |
| ADR-37 | 不做进程内 `malloc_trim`（仅省 3–4 MB 且很快被复用） | 结论：不做 |
| ADR-38 | 设置页一帧取一次快照，配色列表随 `apply` 失效 | 有效 |
| ADR-39 | 等 shell 出现时读内核 children 文件，不再全量扫进程表 | 有效 |
| ADR-40 | 性能基线（2026-11-11 单机实测记录） | 归档 |
| ADR-41 | 文案交给 mygo catalog，`internal/i18n` 只留薄门面 | 有效 |
| ADR-42 | 目录留空回落到 cwd | 已被 ADR-53 取代 |
| ADR-43 | 设置页卡片化，弹菜单画在窗口内，「关于」只读编译期信息 | 有效 |
| ADR-44 | 默认配置文件留空＝跟随设备，不是列表第一项 | 有效 |
| ADR-45 | 标签前是色块图标，不是色点 | 有效 |
| ADR-46 | 窗口恢复上次位置与大小，`startSize` 删除 | 有效 |
| ADR-47 | 暴露 Ghostty 行为：滚轮倍数、最小对比度、内边距色、剪贴板读写 | 有效 |
| ADR-48 | 标签宽度按份额分，强调线删掉 | 有效 |
| ADR-49 | 起始目录认两个保留词：`current` 与 `home` | 有效 |
| ADR-50 | `wt-go -d <目录>` 覆盖本次启动目录，不写文件 | 有效 |
| ADR-51 | Windows 上留空即家目录 | 已被 ADR-53 取代 |
| ADR-52 | 标签先显示启动的 shell 名，再更新为 shell 标题 | 有效 |
| ADR-53 | 起始目录不分平台：留空一律回落家目录 | 有效 |
| ADR-54 | 新建标签只认 `defaultProfile`，不另设开关 | 有效 |
| ADR-55 | 快捷键页：一个动作一个键，改没改看得见 | 有效 |
| ADR-56 | 无可用 profile 时直接跟随设备，不在菜单留空位 | 有效 |
| ADR-57 | ConPTY 载不动的键位在 mygo 编码器里降级为老式字节 | 有效 |
| ADR-58 | fork mygo：拆条写与跳过部分 OSC 回复 | 已被 ADR-72/73 修订 |
| ADR-59 | 程序自身 fork 的剪贴板工具不归 wt-go 管（Linux 装 `xclip`） | 有效 |
| ADR-60 | 设置页整页统一底色，左栏与底栏不铺 `Surface` | 有效 |
| ADR-61 | 「显示隐藏的配置文件」页级视图开关 | 已被 ADR-71 取代 |
| ADR-62 | 「跟随系统」改为「跟随设备」并显式解析本机首个 shell | 有效 |
| ADR-63 | 窗口存在 ≥2 个标签时关闭先确认 | 有效 |
| ADR-64 | 窗口主题与终端配色分离：窗口随 `theme`，仅活动标签随窗格 | 有效 |
| ADR-65 | 浮层同时只开一个，按键分发只问栈顶 `top()` | 有效 |
| ADR-66 | 枚举名写错回落默认值，未知顶层键读入保留 | 有效 |
| ADR-67 | 保存校验不通过时错误横幅留页顶，草稿不丢失 | 有效 |
| ADR-68 | 脱敏按系统路径大小写规则匹配，WSL 探测跳过 Docker 自用发行版 | 有效 |
| ADR-69 | 设置页按用户心智分为 6 页 | 有效 |
| ADR-70 | 「外观与排版」顶部预览吸顶 | 有效 |
| ADR-71 | `hidden` 归属单条 profile，列表始终全量展示并标「已隐藏」 | 有效 |
| ADR-72 | ConPTY 剥掉 OSC 回复头（改写 ADR-58 病因） | 有效（范围见 ADR-73） |
| ADR-73 | ConPTY 不转发回复时整批不发（作废 ADR-58 拆条，扩至全答复） | 有效（条件收窄见 ADR-82） |
| ADR-74 | 按住不放仅连发方向步进类动作（`Action.Repeats`） | 有效 |
| ADR-75 | 内置 profile 支持单条「重置为内置」（保留 `dir`） | 有效 |
| ADR-76 | 标签图标支持预设图形、单字形或按命令自动猜 | 有效 |
| ADR-77 | 配色方案取消下拉，仅保留带色板的可搜索列表 | 有效 |
| ADR-78 | 标题栏空白处右键提供窗口菜单（不做移动/大小模态循环） | 有效 |
| ADR-79 | 字体栏改为文本输入框 + `＋` 菜单 + 实时等宽诊断提示 | 有效 |
| ADR-80 | 字体仅设普通字重，粗体由框架按 `min(max(w+300, 700), 900)` 派生 | 有效 |
| ADR-81 | 系统 conhost 创建的控制台先补 `ENABLE_VIRTUAL_TERMINAL_INPUT` | 有效（系统 conhost 兜底） |
| ADR-82 | 随包 Windows Terminal 的 ConPTY，让程序询问可收到回复 | 有效 |
| ADR-83 | exe 同目录存在 `data` 目录即启用便携模式 | 有效 |
| ADR-84 | 链接开启时悬停即提示、点击打开，路径剥离 `:行:列` 并按 OSC 7 解析 | 有效 |
| ADR-85 | 技术债收尾：校验范围单一来源、空数组输出 `[]`、版本读截断、参数整条传、跳过无效 profile 记日志 | 有效 |
| ADR-86 | Win10 自绘标题栏的顶部 1px 归 mygo：让出客户区第 0 行并用黑刷露出 DWM 的边框线 | 有效 |
| ADR-87 | 默认字体先点名常见等宽族、泛名兜底，不把 `monospace` 交给 fontconfig 按语言打分 | 有效 |
| ADR-88 | 字体普查固定字号，外观页菜单先用自报等宽预填 | 有效 |
| ADR-89 | 开发者剖析走 `WTGO_PPROF` 的本机 pprof，不扩 MCP | 有效 |
| ADR-90 | 窗口化时标签栏比最大化高 8 DIP，tab 底对齐：复刻 Windows Terminal 的 40/32 | 有效 |
| ADR-91 | 模态浮层仅激活键（Enter/Esc/首字母）忽略 `e.Repeat`，方向键导航 repeat 保留；`modalOwner` 记录当前模态/native 文本上下文消费的键，上下文关闭/切换时转入 `swallowModalKeys`，其 repeat/release 被吞到 release 或下一次 fresh 非 repeat 按下（覆盖按钮/背景关闭、设置/查找/调色板/重命名文本输入） | 有效 |
| ADR-92 | 剪贴板 `ask` 预览取请求时文本、允许时重读当前剪贴板；Kitty list-only 空剪贴板返回空成功列表；队列上限 16 | 有效 |
| ADR-93 | 终端菜单不硬编码快捷键列；Paste 禁用态取打开时快照、执行时重读剪贴板 | 有效 |
| ADR-94 | `paddingColor` 相邻同色反色格合并后按主版规则可延伸（`cursor=false`） | 有效 |
| ADR-95 | 标签条按 legacy 几何拆为布局/绘制/交互/滚动：`dragRoom=56`（设置按钮在右端 30，左留20拖窗空白）、最小窗口 483 DIP，更窄时隐藏滚动控制并保留部分可见标签且固定控件不重叠；溢出才有箭头与全部标签按钮，`DeltaX` 优先否则 `DeltaY`，Ctrl+滚轮按旧 handler 仍横向滚动且不乘 `scrollMultiplier`；仅标签本体可拖（6 DIP 阈值、插入指示、边缘自动滚动并更新 drop、极限不再调度帧、拖出/集合变更/浮层取消），松手走 `pane.Set.Move` 语义；非活动预设图标 alpha0.85、关闭按钮仅活动/悬停显示并留占位、活动终端标签名用终端前景色 | 有效 |
| ADR-96 | 溢出时「全部标签页」列表作为模态浮层：含视野外与设置标签，顺序字母模糊稳定排序、换行全名、选中行滚入视野，仅文本实际变化重置选择/滚动；进入 `modalToken`/`modalKeys`，关闭清 `w.focus` 并在设置页恢复打开前/最后设置控件焦点 | 有效 |
| ADR-97 | `modalKeyID` 保留命名键修饰符（plain Tab 与 Ctrl+Tab 分离）；`modalSwallow` 以同 base key/text 且当前修饰符为记录修饰符子集匹配（松开 Shift/Ctrl 仍吞，新增修饰符不误吞）；`modalToken.active()` 只比较实际上下文字段，`hasModalContext()` 不因序列号永久为真 | 有效 |
| ADR-98 | 标签拖动在窗口失活/失焦/平台 PointerCancel/捕获丢失时立即取消并停掉自动滚动帧（`OnPointer` Exit + `OnDeactivate` + `OnFocusLost` + PointerPass 捕获检查 + `autoScrollDrag` 的 `WindowActive` 检查）；活动设置标签背景改用主题背景；全部标签列表非活动图标与标签条一致用 0.85 alpha | 有效 |
| ADR-99 | 主版 main 的 `legacy/internal/app/terminal_options.go` 从未启用 `terminal.Options.ShellIntegration`，故不移植 zsh 注入/OSC 133 提示符装饰或退出码 UI；VT 层 `RowPrompt` 的 OSC 133 语义保留供将来使用 | 有效 |
| ADR-100 | 内联图片对齐 main：Session 默认 Kitty 存储预算 320 MiB（移除默认 0）；线协议 PNG/RGB/RGBA 与 GrayAlpha/Gray 解码路径转 premultiplied BGRA；按 ImageID+Generation 缓存、未见即淘汰（普通 placement 检查 Visible，虚拟 placement 不检查 Visible，同 mygo），同 ID 更新先删旧缓存再解码，Bitmap.ID 进程级 atomic 分配且每代新 Version；总预算超限由 Ghostty 淘汰最旧图片，单图超预算/尺寸上限拒绝；按 z 分三层并裁剪精确网格（Viva 分数逻辑像素取整在网格边缘最多 1 设备像素 bleed，DrawBitmapRegion 无 DevicePixels 开关，测试覆盖边界）；虚拟 U+10EEEE 占位符按 mygo 居中缩放与行/列/ID 规则实现，其单元格仍作为文本参与 Contents/Find/选区，普通图片不进入文本 | 有效 |
| ADR-101 | 活动标签关闭按钮前景：终端标签用终端前景色、设置标签用主题 text；hover 背景均为各自前景色 16% alpha（对齐 legacy closeButton 的 face.Foreground.Alpha(0.16)）；未活动悬停标签保持主题 text/hover | 有效 |
| ADR-102 | HiDPI 图片几何：Ghostty/PTY/鼠标编码器使用设备像素 cell（round(逻辑 cell*scale)），View 网格与光标仍用逻辑坐标；placement 偏移/尺寸除 scale 后按精确 cols*cellW×rows*cellH 裁剪，源区域保持位图像素，虚拟 holderRegion 用设备格尺寸且 dst 除 scale；块光标为实心光标色填充于单元格文字之前、文字用光标文字色，非块光标在文字/hover 之后（对齐 mygo；图片缩放/滚动不可见淘汰并重解码、解码峰值可高于 320 MiB 存储预算） | 有效 |
| ADR-103 | 终端滚动条：右侧 12 DIP 命中带、6 DIP thumb、上下 2 DIP inset、最小 24 DIP、前景色 35% alpha，拖动时向网格侧加宽 2 DIP；仅在 Total>Len、窗格扣除上下 inset 后仍有轨道（inner>0）且有指针在终端内或拖动时显示；按 thumb 保留 grab、按轨道居中 thumb、拖动按行滚动并夹紧两端；滚动条带不触发链接 hover/点击，按下不启动文本选区、不向程序发送鼠标事件；释放/失焦/失活/平台取消/离开窗口结束拖动；使用逻辑 DIP 命中与绘制，设备像素换算经 SnapScale | 有效 |
| ADR-104 | 查找（对齐 legacy/mygo）：由 vt.Search 的 ViewportMatches/SelectedMatch 驱动，Session 暴露 SearchStatus/SearchSpans；SearchSpans 按原始端点裁剪到视口（首可见行从头、末可见行到底、两端越界铺满视口），宽字符扩展到占位尾列，选中匹配按同一匹配判定；所有可见匹配暖黄底黑字、选中匹配橙底黑字（重叠匹配先普通后选中），层序为单元格背景/选区 → 搜索高亮 → 低于文字图片 → 文字，z>=0 图片仍覆盖；查找栏跟随焦点终端窗格（同一查询转到新窗格并结束旧窗格），无终端/设置页关闭，布局保证输入框/状态/按钮不重叠且点击状态不穿透；窄于 300 DIP 显示窗格名与状态且第二行不越界，窄于 152 DIP 只保留输入框与关闭、窄于 140 DIP 缩小边距与内边距；状态按没有匹配/找到 N 个/第 i 个共 N 个显示；搜索推进只在 Session.Frame，drawPrompt 只读状态并在 Searching 时 RequestFrame，完成帧直接绘制完整高亮；搜索不写入终端选区，复制/拖选/右键/选中即复制始终作用于用户选区，关闭只清搜索高亮并保留用户选区 | 有效 |
| ADR-105 | 拖选自动滚动：左键拖出网格上/下边界每 40 ms 滚一行并扩展选区，保持锚点；非 Shift 的 Ghostty auto-tick 本身执行滚动，不再额外调用 ScrollBy（否则双行），Shift 扩展选区手动 ScrollBy 后 ExtendSelection；回到网格内、到顶/底边界、释放、失焦/失活、PointerCancel、打开浮层或切标签都停止并清 tick；Alt 矩形在 drag/tick 期间保持，鼠标上报下 Shift 可拖选；定时由 Viva 帧时钟 RequestFrameIn(40ms) 调度，无时钟静态画布不排帧 | 有效 |
| ADR-106 | 块光标与 P3-1：块光标实心填充在文字之前、文字用光标文字色（背景色），非块光标在 hover 之后最上；z>=0 图片仍按 Ghostty 层序覆盖文字与光标内容；Viva DrawBitmapRegion 不支持设置 DevicePixels 且多段缩放无法用 DrawBitmapPixels，故分数缩放网格边缘接受最多 1 设备像素 bleed 并注明/测试边界；SnapScale 对 NaN/Inf/<=0 回退 1 | 有效 |
| ADR-107 | 边界语义：vt.ViewportPoint 仅当 0<=x<cols && 0<=y<rows 时 shown=true（越界不显示，越界坐标/失败不伪造可见）；vt.CellWide 对负坐标及超出网格返回 Narrow；滚动条极矮窗格（inner<=0）不产生 thumb；滑到视口外/起点在视口上方的匹配由 ScreenRow-Offset 取得原始行再裁剪与居中 | 有效 |

---

## 核心架构与技术边界

### 基础选型与包边界（ADR-01..09, 33, 41）
- **GUI 与终端核心（ADR-01/02/41）**：桌面框架选用 `mygo`，终端核心选用 `libghostty-vt`（不自研 VT/解析器）；文案唯一来源为 `locales/*.json`，由 `go tool mygo generate` 生成 `locales/catalog_gen.go`，`internal/i18n` 只作薄门面。
- **进程模型（ADR-03/09）**：不做退出后常驻守护进程，仅管理 wt-go 自己启动的子进程，换取简单生命周期；代价是关窗口即结束未脱管会话。
- **配置策略（ADR-04/66）**：采用扁平自定 `settings.json`（不兼容 WT 两层继承）；枚举拼写错误仅字段回退，JSON/数值越界才拒绝并归档；未知顶层键保留，内部对象未知键不保证。
- **职责隔离（ADR-05/07/08）**：`internal/action` 定义全部动作与默认键；`internal/pane` 与 `internal/layout` 分管树与矩形几何（焦点移动按几何不按树序，ADR-12）；纯解析包不碰 OS，全部副作用收进 `internal/sys` 并由 `internal/app/deps_test.go` 强制检验。
- **内嵌图标（ADR-33）**：界面图标用嵌入 SVG（`internal/icons`）而非字形字体，不依赖系统装字体。

### Windows / ConPTY 与 Fork 边界（ADR-57, 72, 73, 81, 82, 84）
- `github.com/KiLiMe/mygo` 的 `my-go-custom` 分支维护 wt-go 所需的定制改动。
  1. **键位降级（ADR-57）**：`kittyKeyboard` 未开启或仅部分标志位启用时，将 ConPTY 无法透传的按键降为传统字节序列。
  2. **ConPTY 随包与静默策略（ADR-72/73/81/82）**：Windows 系统自带 `conhost` 会剥掉终端发回给程序的 OSC/CSI 回复且延后开启 `ENABLE_VIRTUAL_TERMINAL_INPUT`。wt-go 随包分发 MIT 许可的 `Microsoft.Windows.Console.ConPTY`（`resources/windows-<goarch>/conpty/`，哈希钉在 `Scripts/conpty.json`）并按 `MYGO_CONPTY → conpty/ → exe 同目录 → 系统 conhost` 选用；仅在未启用转发的系统 conhost 路径下开启 `setVTInput()`（ADR-81）并由 `writeReply` 整批静默回复（ADR-73/82）。随包 ConPTY 的 `ClearPseudoConsole` 不主动清屏，清屏后依赖 `wt-go` VT 层重绘。
  3. **链接控制与路径（ADR-84）**：fork 提供 `SetLinks`、`SetLinkHoverHint`（免 `Ctrl` 悬停提示与点击打开、拖动则选区）及 `file:///C:/...` 盘符修正；wt-go 在 `OpenLink` 钩子中通过 `sys.OpenURL`/`sys.OpenPath` 自行打开并捕获 `ShellExecuteW` 错误（`E209`），相对路径依次按 OSC 7 `Terminal.Dir()` 与窗格启动目录解析（暂不嗅探 PowerShell 的 OSC 9;9）。

### 平台、生命周期与可观测性（ADR-19..22, 27, 28, 32, 39, 59, 68, 83, 89）
- **子进程与关闭确认（ADR-19/25/39/59）**：Windows 将自身加入带 `JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE` 与 `BREAKAWAY_OK` 的 Job Object（重置重启时脱离）；关闭确认通过读取内核子进程信息判断（不再全量扫进程表），但程序自己 fork 出的外部进程（如 Linux 下需要 `xclip` 保活选区）不归 wt-go 管理；`confirmClose` 为 `never` 时整轮扫描直接跳过（`internal/app/activity.go` 的 `neverAsksClose`），因为没人会问、问也不必点名程序。
- **便携模式（ADR-83）**：exe 同目录存在 `data` 目录即便携版，配置/日志/崩溃日志均收进 `data/{config,logs,crashes}`，并将 `mygo` 的 `PathUserData` 钉进 `data/config`。
- **诊断与日志（ADR-20..22, 27, 68）**：panic 写 `crash-*.log` 后重抛；已知故障统一走 `internal/fault` 编号；`wt-go diag --redact` 按各平台路径大小写规则对个人目录脱敏；`wt-go mcp` 仅走 stdio（JSON-RPC 2.0）。
- **性能剖析（ADR-89）**：`WTGO_PPROF=127.0.0.1:6060` 才在 `internal/app/pprof.go` 挂 `net/http/pprof` 的默认 mux，不设则不起任何监听，端口占用只记一行日志；`go tool pprof http://…:6060/debug/pprof/profile` 直接拿压栈/堆快照，比经 MCP 转一层有用。不违反 ADR-22：那条讲的是给用户与支持用的 `wt-go diag` / `wt-go mcp`，这是开发者的一次性剖析口，默认关、只本机。代价：多一个环境变量，发布版多 30 KB 的 `net/http` 代码段。
- **Linux 标题栏与字体渲染（ADR-28/32）**：Linux 同样使用自绘标题栏并读取 `gtk-decoration-layout`；启动时向内存 fontconfig 注入 `rgba=none` 避免 cairo 将次像素抗锯齿误染为彩色。

### 设置、外观与交互设计（ADR-10..17, 23..26, 29..31, 34..38, 43..56, 60..71, 74..80, 85）
- **状态与重载（ADR-14..16, 38, 67）**：设置页草稿实时预览但仅「保存」时校验落盘；校验失败保留红条与草稿；后台每秒按字节比对热重载（有未保存草稿时不覆盖）。
- **外观与字体（ADR-10, 29, 34, 36, 47, 64, 70, 77, 79, 80）**：`theme` 管窗口、`colorScheme` 管终端，仅活动标签随窗格底色；配色仅保留带色板预览的可搜索列表（选色板颜色按内置/Ghostty 名缓存）；字体栏为逗号列表输入框 + 等宽诊断菜单（按 `(family, size)` 记忆化测量），粗体字重由框架从单一 `font.weight` 派生。
- **字体回落（ADR-29）**：列表**逐名**判定，不是「整串先测一次」；整列都不行才回落 `monospace`；跳过比例族或整列不可用记一次 `E204`。逐名规则的完整理由见 `internal/app/font.go` 的 `selectFont`（例：`"Noto Sans, Hack, monospace"` 在装了 Noto Sans 的机器上用 Hack）。代价：每个候选族一次 ASCII shape（按 `(family, size)` 缓存）；缺失的名字测不出「缺失」（fontconfig 会别名到某字体），所以「是否装了」只有 `census` 的名单说得清。
- **标签栏高度随最大化（ADR-90）**：Windows Terminal 的标题栏高度来自它自己的标题按钮——窗口化 40 DIP、最大化 32（`TerminalApp/MinMaxCloseControl.xaml`，注释写明「32 是为了和 TabRowControl 一样高，最大化时 tab 贴顶」），而 tab 高 32 且在这个栏里**底对齐**（`TabRowControl.xaml` 的 `VerticalAlignment="Bottom"`，WinUI 默认的 `TabViewHeaderPadding` 8 被 `App.xaml` 清成 0），所以窗口化时 tab 上方空 8 DIP、最大化时齐平。wt-go 的 tab 是 30，于是 `ui.TabHeight` 30 只作最大化高度，窗口化时 `ui.StripHeight(false)` = 38，strip 的子行按 `AlignItems(End)` 贴底。`State.Maximized` 由 `app.view` 每帧给出，最大化/还原本来就会重绘（`OnMaximize`/`OnUnmaximize`）。代价：最大化时 pane 多 8 DIP、PTY 因此重排一次（WT 同样如此）；Windows 上窗口按钮的高度仍是 `TabHeight`，窗口化时它在 38 高的栏里居中、比 tab 的中心高 4 DIP（WT 是按钮 40 配 tab 底对齐，差 4），要与 WT 完全一致得让 mygo 的 `TitleBarHeight` 也能随最大化变。
- **字体普查的字号与预填（ADR-88）**：普查固定按 13 测（等宽是族的属性，不是字号的属性），外观页菜单先用 fontconfig 自报的等宽旗标预填、普查完成后再收窄。理由与代价见 `internal/app/font_monospace.go` 的 `census` 与 `advertisedMono`。
- **默认字体（ADR-87）**：默认值点名常见等宽族、泛名放末位，不把裸 `monospace` 交给 fontconfig 按会话语言打分；省略、写空、清空后提交一律补默认候选表；等于默认候选表的族不写进文件，用默认字体的机器跟随新版候选表。理由见 `internal/store/defaults_other.go` 与 `internal/store/file.go` 的 `Marshal`。代价：不自带字体（对比 WezTerm 内嵌 JetBrains Mono），极简机器仍回落到泛名行为。
- **标签、窗口与交互（ADR-11, 13, 24, 26, 45, 46, 48, 52, 63, 65, 74, 76, 78, 86）**：窗口几何由 `mygo` 存入 `window-state.json`；浮层栈只保留一个活跃浮层并将键盘交 `top()`；按住按键仅移动焦点/切标签动作连发；标签宽度用 `MeasureText` 与份额均分并支持横向滚动；标签图标支持预设 12 组自带配色图形、单字形或按命令猜测。
- **窗口边框归属（ADR-86）**：Win10 只在非客户区画那圈 1px 边框线，自绘标题栏的窗口要自己让出位置。这件事收在 `mygo`：`TitleBarHidden` 且非最大化/全屏时，客户区第 0 行不交给 surface（`topLine()`），surface 与各填充矩形下移一行，`WM_PAINT` 里用黑刷填那一行，让 DWM 的边框线透出。`wt-go` 只传 `TitleBarHidden`，不读系统主题色也不调 `DwmSetWindowAttribute(DWMWA_BORDER_COLOR)`（该属性在 Win10 无效，Win11 由 DWM 自己画）；颜色跟 `DWMWA_USE_IMMERSIVE_DARK_MODE` 所代表的外观走。代价：`go.mod` 只能 pin 到带这段修复的 mygo 提交，回退版本会让 Win10 顶部缺线。
- **Profile 与路径解析（ADR-35, 44, 49, 50, 53, 54, 56, 62, 71, 75, 85）**：仅首次写配置时探测 shell；`defaultProfile` 留空时按固定优先级显式解析本机首个可用 shell（跳过隐藏项与 Docker WSL 发行版）；`hidden` 为单条属性，列表全量展示以便取消隐藏；内建项支持单条「重置为内置」；起始目录统一回落家目录，`current`/`home` 为保留词，`-d` 覆盖单次启动目录。
