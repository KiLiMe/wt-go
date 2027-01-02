# 架构决策记录（ADR）

只保留仍具参考价值的决定、核心理由与关键代价；测试清单、调查过程与实现行号已省略（以代码与 `git log` 为准）。

> 历史说明：本表保留从 legacy MyGo 到 Viva 的决策演进。ADR-01..107 中涉及 mygo 框架、mygo 控件/字体/标题栏或 `internal/app` 路径的实现细节属于 legacy 历史（局部已标「legacy 历史」）；当前主程序以 Viva 实现、[Viva 迁移说明](Viva迁移.md) 与 **ADR-108、ADR-110、ADR-111** 为准；ADR-01、ADR-41 由 ADR-108 明确取代。

## 总表

| 编号 | 决定 | 状态 |
| --- | --- | --- |
| ADR-01 | 用 mygo 而不是 WPF/Electron/Tauri | 已被 ADR-108 取代（legacy 历史） |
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
| ADR-30 | 设置页控件用现成的，不手搓 | legacy 历史（Viva 设置页自绘控件） |
| ADR-31 | 界面主题从配色方案推导 | 有效（ADR-64 拆分） |
| ADR-32 | Linux 用内存 fontconfig 规则保住文字颜色 | legacy 历史（Viva 自带文本渲染） |
| ADR-33 | 界面图标用打进二进制的 SVG，不用字体字形 | 有效 |
| ADR-34 | 自定义配色按「基名 + (custom)」命名，行尾给删除 | 有效 |
| ADR-35 | 启动探测到的 shell 写入配置，仅首次创建文件时执行 | 有效 |
| ADR-36 | 字体列表后台枚举一次并缓存（进程级），仅主字体校验已安装/等宽，后续候选保留为 fallback 并记录 E204 诊断（Viva 迁移后修订） | 有效（修订） |
| ADR-37 | 不做进程内 `malloc_trim`（仅省 3–4 MB 且很快被复用） | 结论：不做 |
| ADR-38 | 设置页一帧取一次快照，配色列表随 `apply` 失效 | 有效 |
| ADR-39 | 等 shell 出现时读内核 children 文件，不再全量扫进程表 | 有效 |
| ADR-40 | 性能基线（2026-11-11 单机实测记录） | 归档 |
| ADR-41 | 文案交给 mygo catalog，`internal/i18n` 只留薄门面 | 已被 ADR-108 取代（Viva 文案由 locales 生成） |
| ADR-42 | 目录留空回落到 cwd | 已被 ADR-53 取代 |
| ADR-43 | 设置页卡片化，弹菜单画在窗口内，「关于」只读编译期信息 | 有效 |
| ADR-44 | 默认配置文件留空＝跟随设备，不是列表第一项 | 有效 |
| ADR-45 | 标签前是色块图标，不是色点 | 有效 |
| ADR-46 | 窗口恢复上次位置与大小，`startSize` 删除 | 有效 |
| ADR-47 | 暴露 Ghostty 行为：滚轮倍数、最小对比度、内边距色、剪贴板读写 | 有效 |
| ADR-48 | 标签宽度按份额分，强调线删掉 | 有效 |
| ADR-49 | 起始目录认两个保留词：`current` 与 `home` | 有效 |
| ADR-50 | `wt-go -d <目录>` 覆盖本次启动目录，不写文件 | 有效（名称由 ADR-110 修订） |
| ADR-51 | Windows 上留空即家目录 | 已被 ADR-53 取代 |
| ADR-52 | 标签先显示启动的 shell 名，再更新为 shell 标题 | 有效 |
| ADR-53 | 起始目录不分平台：留空一律回落家目录 | 有效 |
| ADR-54 | 新建标签只认 `defaultProfile`，不另设开关 | 有效 |
| ADR-55 | 快捷键页：一个动作一个键，改没改看得见 | 有效 |
| ADR-56 | 无可用 profile 时直接跟随设备，不在菜单留空位 | 有效 |
| ADR-57 | ConPTY 载不动的键位在 mygo 编码器里降级为老式字节 | 有效 |
| ADR-58 | fork mygo：拆条写与跳过部分 OSC 回复 | 已被 ADR-72/73 修订（legacy 历史，Viva 版内建） |
| ADR-59 | 程序自身 fork 的剪贴板工具不归 wt-go 管（Linux 装 `xclip`） | 有效（名称由 ADR-110 修订） |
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
| ADR-86 | Win10 自绘标题栏的顶部 1px 归 mygo：让出客户区第 0 行并用黑刷露出 DWM 的边框线 | legacy 历史（Viva 自绘标题栏） |
| ADR-87 | 默认字体先点名常见等宽族、泛名兜底，不把 `monospace` 交给 fontconfig 按语言打分 | 有效 |
| ADR-88 | 字体普查固定字号，外观页菜单先用自报等宽预填 | legacy 历史（Viva 无普查弹层） |
| ADR-89 | 开发者剖析走 `WTGO_PPROF` 的本机 pprof，不扩 MCP | legacy 历史（Viva 版由 C1 以独立新入口 `VIVATERM_PPROF` 提供，非旧名兼容） |
| ADR-90 | 窗口化时标签栏比最大化高 8 DIP，tab 底对齐：复刻 Windows Terminal 的 40/32 | legacy 历史（Viva 标题栏固定 38 DIP） |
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
| ADR-104 | 查找（对齐 legacy/mygo）：由 vt.Search 的 ViewportMatches/SelectedMatch 驱动，Session 暴露 SearchStatus/SearchSpans；SearchSpans 按原始端点裁剪到视口（首可见行从头、末可见行到底、两端越界铺满视口），宽字符扩展到占位尾列，选中匹配按同一匹配判定；所有可见匹配暖黄底黑字、选中匹配橙底黑字（重叠匹配先普通后选中），层序为单元格背景/选区 → 搜索高亮 → 低于文字图片 → 文字，z>=0 图片仍覆盖；查找栏跟随焦点终端窗格（同一查询转到新窗格并结束旧窗格），无终端/设置页关闭，布局保证输入框/状态/按钮不重叠且点击状态不穿透；窄于 300 DIP 显示窗格名与状态且第二行不越界，窄于 152 DIP 只保留输入框与关闭、窄于 140 DIP 缩小边距与内边距且关闭图标按命中矩形等比缩小；高度不足时降为 compact 并纵向夹紧/缩短到窗格内；`syncPromptTarget` 在 `panes()` 后运行，焦点变更同帧重绑；状态按没有匹配/找到 N 个/第 i 个共 N 个显示；搜索推进只在 Session.Frame，drawPrompt 只读状态并在 Searching 时 RequestFrame，完成帧直接绘制完整高亮；搜索不写入终端选区，复制/拖选/右键/选中即复制始终作用于用户选区，关闭只清搜索高亮并保留用户选区 | 有效 |
| ADR-105 | 拖选自动滚动：左键拖出网格上/下边界每 40 ms 滚一行并扩展选区，保持锚点；非 Shift 的 Ghostty auto-tick 本身执行滚动，不再额外调用 ScrollBy（否则双行），Shift 扩展选区手动 ScrollBy 后 ExtendSelection；回到网格内、到顶/底边界、释放、失焦/失活、PointerCancel、打开浮层或切标签都停止并清 tick；Alt 矩形在 drag/tick 期间保持，鼠标上报下 Shift 可拖选；定时由 Viva 帧时钟 RequestFrameIn(40ms) 调度，无时钟静态画布不排帧 | 有效 |
| ADR-106 | 块光标与 P3-1：块光标实心填充在文字之前、文字用光标文字色（背景色），非块光标在 hover 之后最上；z>=0 图片仍按 Ghostty 层序覆盖文字与光标内容；Viva DrawBitmapRegion 不支持设置 DevicePixels 且多段缩放无法用 DrawBitmapPixels，故分数缩放网格边缘接受最多 1 设备像素 bleed 并注明/测试边界；SnapScale 对 NaN/Inf/<=0 回退 1 | 有效 |
| ADR-107 | 边界语义：vt.ViewportPoint 仅当 0<=x<cols && 0<=y<rows 时 shown=true（越界不显示，越界坐标/失败不伪造可见）；vt.CellWide 对负坐标及超出网格返回 Narrow；滚动条极矮窗格（inner<=0）不产生 thumb；滑到视口外/起点在视口上方的匹配由 ScreenRow-Offset 取得原始行再裁剪与居中 | 有效 |
| ADR-108 | 迁移到 Viva 后的构建与发布：桌面框架由 mygo 改为 Viva v0.7.2（取代 ADR-01；`legacy/` 仅作独立对照模块）；图标与文案分别由 `go generate ./internal/icons`（`go tool viva icons` / Remix SVG）与 `go generate ./locales`（`tools/gencatalog`）生成（取代 ADR-41）；`viva.toml` 为唯一版本/打包源（当前 0.5.2），`go tool viva build` 生成程序，`tools/vivabuild` 组装便携包与 `.wt-go-files`，`tools/ghostty` 按固定 SHA-256 获取 libghostty-vt，`packaged.go` 把 `viva.toml` 版本注入 `internal/cli`；`Scripts/build.sh`（`--test/--package/--install/--clean/--expect`）与 `build.ps1`（`-Test/-Package/-Clean/-Version`）是本地入口，CI 跑 gofmt/vet/race test、macOS 测试、Linux/Windows 便携 zip 与 tag 版本核对，不产 `.deb`/`.rpm`/NSIS/PKGBUILD | 有效（名称由 ADR-110 修订） |
| ADR-109 | GPU 加速设置对齐 main：`gpuAcceleration` 取 `auto`（默认，Viva 用可用 GPU：Linux Vulkan、Windows Direct3D 11、macOS Metal）或 `off`；`off` 在读取设置后、`OpenAt`/OpenWindow 创建窗口前设置 `VIVA_SOFTWARE_RENDERING=1`，由 Viva 走 CPU 光栅器（Linux/macOS）或 WARP（Windows）；环境已有非空 `VIVA_SOFTWARE_RENDERING` 时以环境为准；下次启动生效；设置页外观与排版、搜索索引和保存/热重载与其他字段一致；main 的 ADR-91 在本分支采用新编号 ADR-109（ADR-91 已是模态重复键决策） | 有效 |
| ADR-110 | 产品、二进制与发布身份由 `wt-go` 改名为 `vivaterm`：`viva.toml` 的 `name`/`executable` 为 `vivaterm`，应用 id 为 `com.kilime.vivaterm`，版本仍由 `viva.toml` 单一来源提供（当前 0.5.2）；构建产物、便携包、desktop 入口、安装清单、安装目录与桌面/日志/缓存路径统一为 `vivaterm` / `vivaterm.desktop` / `.vivaterm-files` / `~/.local/opt/vivaterm` / `vivaterm.log`；环境变量前缀改为 `VIVATERM_*`（`VIVATERM_GHOSTTY_VT`、`VIVATERM_CONPTY`），MCP 服务与工具/资源改为 `vivaterm` / `vivaterm_*` / `vivaterm://*`；仓库 URL 为 `https://github.com/KiLiMe/vivaterm`（GitHub 仓库由 `KiLiMe/wt-go` 改名为 `KiLiMe/vivaterm`，旧地址由 GitHub 重定向）；根 module 改为 `vivaterm`，`legacy/go.mod` 的 module/require/replace 与 `legacy` 内 import 同步更新；本条同时修订 ADR-50、ADR-59、ADR-108 中涉及的旧产品名/安装清单名，历史正文保留原样；采用干净切换、不提供旧名数据/环境变量兼容：旧 `wt-go` 的配置与日志不被自动读取，安装版需手动迁移配置，便携版沿用 `data/` 目录；旧 `mygo/natives` 缓存不再读取，原生库需重新准备或放到 exe 旁；旧 `MYGO_*` 环境变量不再读取 | 有效 |
| ADR-111 | 上游 Viva GUI 改动暂停，本仓库优先处理应用层可修项；以下需 Viva 上游 API 的能力暂列已知限制并持续跟踪：① 标题栏运行时高度（旧版窗口化 38 DIP / 最大化 30 DIP，当前固定 38 DIP）；② 公开最大化/还原切换 API（标题栏窗口菜单 Restore/Maximize 受此限制并以禁用项保留；Minimize/Close/Settings 已由应用层接入）；③ 窗口控制按钮隐藏/改序/摆放（Windows/Linux 的 `WindowCustomTitlebar` 固定尾端三按钮，`WindowControlsStyle` 仅外观/文案/配色，不能隐藏、改序或左置；macOS 保持原生 traffic lights）；④ `DrawBitmapRegion` 的区域绘制 `DevicePixels`（分数缩放 Kitty 图片网格边缘最多 1 设备像素 bleed）；⑤ 运行期 GPU/软件渲染器切换（当前经 `VIVA_SOFTWARE_RENDERING` 在创建窗口前决定，改设置需重启，环境变量优先）；⑥ IME 预编辑能力限制（`app.TextInput` 无背景色/选区色/可配置下划线样式字段，只有单一 `Color`；macOS 终端预编辑忽略 `Weight`；终端预编辑单行不换行且受 `Bounds` 裁剪，窄行无法在保持光标锚点的同时显示完整宽组合；Windows IMM32 的 `CFS_EXCLUDE` 候选排除区随整行 `Bounds` 宽度扩大）；⑦ 无整窗 group opacity/离屏合成（`gfx.Canvas` 只有逐图元 alpha，`PushLayer` 仅是层级，无法等价原生窗口 `SetOpacity`；应用层已去重背景并各淡一次，但重叠卡片/浮层/模态遮罩/前景仍会逐图元叠色）；⑧ macOS 最大化状态与混合 DPI 物理位置（Viva v0.7.2 在 macOS 忽略 `Config.Maximized` 且不调用 `OnMaximize`，无法应用层保存/恢复最大化；全屏由 `SetFullscreen`/`OnFullscreen` 单独保存/恢复；普通窗口 `Frame`/`Config.Origin` 为逻辑像素，跨不同缩放显示器时仅近似、Wayland 可能忽略位置请求，且无公开物理像素 bounds，旧 `pixel*`/`fullScreen` 字段不写不读）；⑨ macOS 菜单栏与原生文本编辑动作（`Application.SetMenuBar` 只能在 Viva 自带的 application/Window 菜单之间插入应用自有菜单，不能追加 About 等条目；`MenuBarItem.OnSelect` 只返回 `gfx.EventResult`，无法调用 AppKit 原生文本框的 undo/cut/copy/paste/selectAll selector，菜单点击在原生文本框中只能空操作，键盘快捷键仍由 Viva 原生文本层处理；Viva 菜单包装在 OnSelect 前会把带 Shortcut 的项再交给应用 OnShortcut/OnKey，用户把同一 chord 绑定为其它动作时点击菜单会先执行用户绑定而非菜单显示命令；Viva macOS 构建走 Cocoa/Metal cgo，只能在 macOS 宿主构建，CI 产物为未签名/未公证 `.app`）；⑩ macOS KeyReleases 覆盖 AltSendsEscape（Viva v0.7.2 `darwin/native.m` 在 `_textKeyReleases=true` 时虽先交给 AppKit/IME 解释，随后仍把可打印 Option 键以 raw key 送出并丢弃 AppKit 组合文本，即使 `AltSendsEscape=false`；应用层在程序启用任一 Kitty keyboard flag（disambiguate 1/event types 2/alternate keys 4/report all keys 8/关联文本 16 等）时必须动态 `KeyReleases=true` 才能让可打印键经 Ghostty 编码器并获得相应事件，因此这些程序下 Option 重音/组合暂不可恢复，需上游让 KeyReleases 先尊重 AltSendsEscape 或拆分开关）。仅为暂停上游等待 API，待 Viva 上游提供后再重新评估；应用层问题不在此列 | 有效（上游暂停；待 Viva API 后重新评估） |

---


---

## 核心架构与技术边界

> 下表与条目同时保留 legacy MyGo 时期的决策背景；Viva 当前实现以本文 ADR-108、ADR-110、ADR-111、[Viva 迁移说明](Viva迁移.md) 与当前代码/测试为准。表中标注「legacy 历史」的条目只说明旧前端为何那样做，不再约束主程序。

### 基础选型与包边界（ADR-01..09, 33, 41, 108）
- **GUI 与终端核心（ADR-02/08/33/108）**：当前桌面框架是 Viva v0.7.2（ADR-01 的 mygo 已被取代，旧实现留在 `legacy/`），终端内核仍用 `libghostty-vt`（不自研 VT/解析器）。消息唯一来源为 `locales/*.json`，`go generate ./locales` 生成 `locales/catalog_gen.go`（`internal/i18n` 只是薄门面，取代 ADR-41）；图标为 `internal/icons` 的 Remix SVG 经 `go generate ./internal/icons` 生成，由 Viva `gfx` 绘制。
- **进程模型（ADR-03/09）**：不做退出后常驻守护进程，仅管理 vivaterm 自己启动的子进程，换取简单生命周期；代价是关窗口即结束未脱管会话。
- **配置策略（ADR-04/66）**：采用扁平自定 `settings.json`（不兼容 WT 两层继承）；枚举拼写错误仅字段回退，JSON/数值越界才拒绝并归档；未知顶层键保留，内部对象未知键不保证。
- **职责隔离（ADR-05/07/08）**：`internal/action` 定义全部动作与默认键；`internal/pane` 只管稳定 ID 的窗格树与标签集合，`internal/layout` 算矩形几何（焦点移动按几何不按树序，ADR-12）；纯解析包不碰 OS，全部副作用收进 `internal/sys` 并由 `internal/desktop/deps_test.go` 强制检验。会话创建/关闭由 `internal/desktop` 负责，`pane` 不做 IO。
- **Viva 终端视图（ADR-102/103/104/105）**：`internal/terminal` 包装 PTY/ConPTY 与 Ghostty VT（含搜索、手势、图片、鼠标/键盘编码器）；`internal/termview` 负责 Viva 字符网格绘制、输入、选择、滚动条、查找高亮、自动滚动与 Kitty 内联图片；`internal/desktop` 负责窗口、标签条、设置页、浮层、链接与查找栏。

### Windows / ConPTY、链接与输入边界（ADR-57, 72, 73, 81, 82, 84, 92, 93, 99）
- **来源与实现**：早期冻结版以 `github.com/KiLiMe/mygo` 的 `my-go-custom` 分支维护定制（ADR-57/58 等）；Viva 迁移后主程序不再依赖 mygo，ConPTY/VT 相关逻辑落在 `internal/terminal/{pty,vt}` 与 `internal/sys`，链接与剪贴板策略在 `internal/desktop`。
  1. **键位降级（ADR-57）**：`kittyKeyboard` 未开启或仅部分标志位启用时，ConPTY 无法透传的按键降为传统字节序列（`internal/terminal/legacy.go`）。
  2. **ConPTY 随包与静默策略（ADR-72/73/81/82）**：Windows 系统自带 `conhost` 会剥掉终端发回给程序的 OSC/CSI 回复且延后开启 `ENABLE_VIRTUAL_TERMINAL_INPUT`。vivaterm 随包分发 MIT 许可的 `Microsoft.Windows.Console.ConPTY`（`resources/windows-<goarch>/conpty/`，哈希钉在 `Scripts/conpty.json`）并按 `VIVATERM_CONPTY → conpty/ → exe 同目录 → 系统 conhost` 选用；未启用转发的系统 conhost 路径开启 `ENABLE_VIRTUAL_TERMINAL_INPUT` 并整批静默回复；随包 ConPTY 的 `ClearPseudoConsole` 不主动清屏，清屏后依赖 VT 层重绘。
  3. **链接与粘贴（ADR-84/92/93）**：链接支持 OSC 8/URL/路径（含 `file:///C:/...` 与 `:行:列:`），鼠标上报时按住 Shift 才交给链接；由 `internal/desktop/links.go` 调 `sys.OpenURL`/`sys.OpenPath` 并在失败时显示 `E209`，相对路径按 OSC 7 与窗格启动目录解析（暂不嗅探 PowerShell OSC 9;9）。剪贴板读按 `deny/allow/ask` 工作，`ask` 队列上限 16、预览取请求时快照、允许时重读，Kitty list-only 不弹框；终端右键菜单不硬编码快捷键列，Paste 禁用态取打开时快照、执行时重读。
- **Shell Integration（ADR-99）**：主版 `main` 从未启用 `terminal.Options.ShellIntegration`，因此不移植 zsh 注入/OSC 133 提示符装饰/退出码 UI；VT 层 `RowPrompt` 保留 OSC 133 语义供将来使用。

### 平台、生命周期与可观测性（ADR-19..22, 27, 28, 32, 39, 59, 68, 83, 89）
- **子进程与关闭确认（ADR-19/25/39/59）**：Windows 将自身加入带 `JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE` 与 `BREAKAWAY_OK` 的 Job Object（重置重启时脱离）；关闭确认读取内核子进程信息判断（不下探到程序自己 fork 的外部工具），`confirmClose` 为 `never` 时跳过整轮扫描。
- **便携模式（ADR-83）**：exe 同目录存在 `data` 目录即便携版，配置/日志/崩溃日志均收进 `data/{config,logs,crashes}`；Viva 版由 `internal/sys` 的 `DataDir/ConfigDir/LogDir/CrashDir` 统一提供，便携包在 `tools/vivabuild` 中保留已有 `data/`。
- **诊断与日志（ADR-20..22, 27, 68）**：panic 写 `crash-*.log` 后重抛；已知故障统一走 `internal/fault` 编号；`vivaterm diag [--json] [--redact]` 检查原生库、设置、shell/profile、便携/ConPTY 等；Linux 额外以纯 Go 动态加载静态探测文字栈 Pango/PangoCairo/Cairo/GObject/fontconfig、按后端要求的 XCB/GTK3、可选 Vulkan、Wayland/X11 会话与后端（E306 条件必需库缺失、E307 无可用显示后端；CJK 仅提示不实检；非 Linux 不检查）；桌面仅在 `vivaterm.log` 打开成功后安装 Viva diagnostics handler（Info+，写入 `vivaterm: viva ...`，重复 1 秒内合并，已有监听器不替换，退出清理）；`OnTransparentChange` 变化或设置页 `apply` 修改 `backgroundOpacity` 时写应用日志 `vivaterm: transparency active/inactive ...`（非 Viva 诊断；1→<1 立即记录、<1→1 重置后再次启用重新记录，同状态不刷屏，值为进入状态时值），硬件渲染器成功无法从日志确认；`vivaterm mcp` 只走 stdio（JSON-RPC 2.0），提供 diag/status/settings/profiles/log 工具与两个资源；`version` 显示构建版本及 `(packaged 0.5.2)`。
- **本机 pprof（ADR-89/110）**：legacy 的 `WTGO_PPROF`（`internal/app/pprof.go`）是历史实现；Viva 主程序按 ADR-110 的 `VIVATERM_*` 命名提供独立新入口 `VIVATERM_PPROF`（不兼容旧名）：仅 `desktop.Run` 窗口进程在日志就绪后且变量非空时按用户地址启动 `net/http/pprof`（默认 mux），空值/未设置不监听，CLI `diag`/`mcp`/`version` 不启动；监听/端口失败只写 `vivaterm: the profile server on <地址>: <原因>` 到 `vivaterm.log` 且不阻塞窗口；只按用户给定地址监听，文档明确它是无认证/TLS 的本机调试入口，不应暴露公网；`startProfileServer` 返回实际地址与幂等 stop 便于测试（`127.0.0.1:0`、`/debug/pprof/` 200）。
- **Linux 字体渲染（ADR-32）**：ADR-32 的 fontconfig `rgba=none` 属于 legacy cairo/GTK 渲染路径；Viva 使用自身文本渲染，`internal/sys/textcolor_linux.go` 的规则仅供共享兼容/测试保留，不作为当前 Linux 启动步骤。

### 设置、外观与交互设计（ADR-10..17, 23..26, 29..31, 34..38, 43..56, 60..67, 74..80, 85, 91..98, 100..107）
- **状态与重载（ADR-14..16, 38, 67）**：设置页草稿实时预览但仅「保存」时校验落盘；校验失败保留红条与草稿；后台监听配置目录按字节热重载（有未保存草稿时不覆盖，坏文件归档保留旧设置）。
- **外观与字体（ADR-10, 29, 34, 36, 47, 64, 70, 77, 79, 80, 109）**：`theme` 管窗口、`colorScheme` 管终端，仅活动标签随窗格底色；`gpuAcceleration`（`auto`/`off`）在下次启动创建窗口前映射为 Viva 的 `VIVA_SOFTWARE_RENDERING=1`（`off` 且环境未显式设置时），用于强制 CPU/WARP 软件绘制；配色仅保留带色板预览的可搜索列表（自定义 > 内置 7 套 > Ghostty 617 套）；字体栏为逗号列表输入框，粗体字重由框架从单一 `font.weight` 派生；`paddingColor` 支持 background/extend/always。
- **字体回落（ADR-29/36）**：默认候选表点名常见等宽族、泛名兜底，规则由 `internal/store/defaults_other.go` 与设置页共享；当前 Viva 桌面恢复候选校验：寻找主字体时跳过未安装/比例/非法族（首个主字体前跳过的比例族记入 `Proportional`）并记录 `E204`，主字体选定后已安装候选与泛名按原顺序作为 fallback（保留比例/泛名候选、只去重，最多 8 个，名称须 ≤96 字节且无逗号/控制字符；截断/非法会提示并记录 `E204`），整列不可用或仅比例字体时回落 `monospace` 并记录 `E204`。字体列表由后台按进程枚举全部已安装族与等宽族一次并缓存，不阻塞首帧；设置页提示与 `View.Face`/IME `MonoFace` 使用同一选择结果。
- **默认字体与字号普查（ADR-87/88）**：默认候选规则和字号预填属于 legacy 设置页细节；当前 Viva 外观页继续使用 `store.DefaultFontFamily` 的默认候选表与「默认值不写入文件」语义，字体选择器不再依赖 legacy fontconfig 按 `(family, size)` 记忆化的普查弹层，而使用进程级后台枚举结果（ADR-36 修订）。
- **标签栏高度随最大化（ADR-90）**：ADR-90 的 40/32 DIP 与 tab 底对齐是 legacy MyGo/WinUI 复刻；当前 Viva 标题栏/标签条固定 38 DIP 高、30 DIP 标签，最小窗口 483 DIP（ADR-95/98），不随最大化改变高度（运行时高度待 Viva 上游 API，见 ADR-111）。
- **标签、窗口与交互（ADR-11, 13, 24, 26, 45, 46, 48, 52, 63, 65, 74, 76, 78, 86, 95..98）**：窗口几何存入 `window-state.json`；浮层同时只保留一个并经 `closeExclusive`/`dismiss` 清理；按住连发只作用于 `Action.Repeats`（翻标签、移焦点）；标签条几何/拖动/滚动/全部标签列表按 ADR-95/96/98 与 legacy 对照；标签图标支持 12 套预设图形、单字形或命令猜测；模态按键/重复键由 `modalkeys.go` 统一处理（ADR-91/97）。
- **终端收尾与边界（ADR-100..107）**：内联图片（Kitty、320 MiB 预算、HiDPI 精确网格、占位符文本语义）、滚动条（12 DIP 命中带/6 DIP thumb、极矮窗格不显示）、查找（跨视口端点裁剪、ViewportPoint 视口判定、重叠匹配选中优先、查找栏布局与极窄/短高度降级）、拖选自动滚动（40 ms 帧时钟、Ghostty auto-tick 不重复滚动）与块光标/1 设备像素 bleed 均以 Viva 实现为准，详见 ADR-100..107 与 [Viva 迁移说明](Viva迁移.md)。
- **Profile 与路径解析（ADR-35, 44, 49, 50, 53, 54, 56, 62, 71, 75, 85）**：仅首次写配置时探测 shell；`defaultProfile` 留空时按固定优先级显式解析本机首个可用 shell（跳过隐藏项与 Docker WSL 发行版）；`hidden` 为单条属性，列表全量展示以便取消隐藏；内建项支持单条「重置为内置」；起始目录统一回落家目录，`current`/`home` 为保留词，`-d` 覆盖单次启动目录。

### Viva 上游暂停与已知限制（ADR-111）

上游 Viva GUI 修改已暂停，当前优先处理本仓库应用层可修项；以下能力需要 Viva 上游提供新 API，暂列已知限制并持续跟踪，**待上游提供 API 后再重新评估**，不代表永久无法实现，也**不包含应用层问题**：

1. **标题栏运行时高度**：旧版窗口化 38 DIP、最大化 30 DIP；当前 `Config.TitlebarHeight` 在创建窗口时固定为 38 DIP，最大化不收缩。
2. **公开最大化/还原切换 API**：`app.Window` 只有最大化/全屏状态查询与 `Minimize`，没有设置最大化/还原的公开方法；标题栏窗口菜单中的 Restore/Maximize 受此限制并以禁用项保留（Minimize/Close/Settings 已由应用层实现，见 `internal/desktop/windowmenu.go`）。
3. **窗口控制按钮隐藏/改序/摆放**：Windows/Linux 的自定义标题栏由 Viva 固定绘制尾端最小化/最大化(还原)/关闭三按钮；`WindowControlsStyle` 只能改颜色、文案、悬停外观等，不能隐藏、改序或放到左侧；macOS 保留系统原生 traffic lights。
4. **`DrawBitmapRegion` 的区域绘制 `DevicePixels`**：区域绘制 API 不能标记 `DevicePixels`；分数缩放（125%/150%）下 Kitty 图片网格边缘最多 1 设备像素 bleed（现有实现与测试已覆盖该边界）。
5. **运行期 GPU/软件渲染器切换**：当前 `gpuAcceleration=off` 在创建窗口前设置 `VIVA_SOFTWARE_RENDERING=1`；环境变量已有非空值时优先，改设置需重启（ADR-109）。
6. **IME 预编辑能力限制**：`app.TextInput` 只有单一 `Color`（字形与平台组合下划线共用），无背景色、选区色或可配置下划线样式字段；macOS v0.7.2 的终端预编辑 `viva_draw_terminal_preedit` 忽略 `Weight`；Viva 终端预编辑单行绘制且按 `Bounds` 裁剪，光标在行末/底行且组合宽于剩余行宽时只能显示可见前缀，不能既保持光标格锚点又横向溢出整行，也没有把宽度与候选锚点分离的独立字段；Windows IMM32 的候选排除区 `CFS_EXCLUDE` 使用 `Bounds` 的 `X..X+Width`，扩展预编辑宽度会同时扩大排除区（候选窗可能被推远）。应用层已将 `Bounds` 扩到可用行宽、避开滚动条，并在失焦/切换/窗口失活时清理组合状态。
7. **整窗 group opacity / 离屏合成**：Viva v0.7.2 只有逐图元 alpha 与逐像素窗口透明 clear（`Transparent`/`WindowTransparency`），没有整窗/区域组透明度或离屏合成 API（`PushLayer` 仅排序）。因此重叠的前景文字/装饰/图片、卡片、浮层、悬停与模态遮罩仍逐图元 source-over 合成，无法等价旧 MyGo 原生窗口 `SetOpacity` 的整窗统一淡化；应用层已去除重复背景层、合并单元格/选区/搜索背景、图片使用 `DrawBitmapShaded` 淡出，并在合成器不可用时回退不透明；`OnTransparentChange` 状态变化写入应用日志 `vivaterm: transparency active/inactive ...`（非 Viva 诊断，重复不刷屏），`diag` 不伪造运行期渲染器/合成器状态。但组透明度仍需上游提供 API。
8. **macOS 最大化与混合 DPI 物理位置**：Viva v0.7.2 在 macOS 忽略 `Config.Maximized` 且不调用 `OnMaximize`，应用层无法保存/恢复 macOS 最大化状态（全屏由 `SetFullscreen`/`OnFullscreen` 单独保存/恢复）；普通窗口的 `Window.Frame` 与 `Config.Origin` 在所有平台都是逻辑像素，跨不同缩放显示器时只保证近似位置、Wayland 合成器可能忽略位置请求，且 Viva 没有公开普通窗口的物理像素 bounds，无法可靠保存/恢复旧 MyGo 的 `pixelX/Y/Width/Height` 字段；`window-state.json` 精确按小写键读取，旧 `fullScreen` 等大小写变体与未知字段忽略并丢弃。
9. **macOS 菜单栏与原生文本编辑动作**：`Application.SetMenuBar` 只能插入应用自有菜单，Viva 自带的 application 与 Window 菜单保留且不能追加条目（应用菜单没有 About）；`MenuBarItem.OnSelect` 只返回 `gfx.EventResult`，不能调用 AppKit 原生文本框的 `undo:`/`cut:`/`copy:`/`paste:`/`selectAll:` selector，因此菜单点击在原生文本框中无操作（终端上下文由应用层映射现有动作，原生文本框键盘快捷键仍由 Viva 在菜单前处理）；Viva 菜单包装会在 OnSelect 之前把带 Shortcut 的项再交给应用 `OnShortcut`/`OnKey`，若用户把 `Cmd+W`/`Cmd+,`/`Cmd+C/V/A` 绑定为其它窗口动作，点击菜单会先执行该用户绑定而非菜单显示命令（v0.7.2 行为，应用层未规避）；Viva macOS 构建依赖 Cocoa/Metal cgo，只能在 macOS 宿主构建，CI 生成未签名未公证 `.app`，签名/公证需 Apple 开发者证书。
10. **macOS KeyReleases 覆盖 AltSendsEscape**：Viva v0.7.2 `internal/platform/darwin/native.m` 在 `_textKeyReleases=true` 时（`keyDown:` 2324-2337、2388-2406 行）虽先尝试 AppKit/IME 解释，但随后仍把可打印 Option 键以 raw key event 送出并丢弃 AppKit 组合文本，即使 `AltSendsEscape=false`。应用层在程序启用任一 Kitty keyboard flag（disambiguate 1/event types 2/alternate keys 4/report all keys 8/关联文本 16 等）时动态设置 `KeyReleases=true`，才能让可打印键经 Ghostty 编码器（CSI-u/Kitty 编码）并收到相应 Kitty 事件，因此这些程序下 Option 重音/组合不可恢复；Kitty flags=0 时 `KeyReleases=false` 可保留 macOS Option 组合。需上游让 `KeyReleases` 先尊重 `AltSendsEscape` 或拆分两开关（或区分 release 与 raw-printable 路由）。
