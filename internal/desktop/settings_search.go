package desktop

import (
	"sort"
	"strings"

	"vivaterm/locales"
)

type settingHit struct {
	name, key, page, pageName, words string
}

func settingsIndex() []settingHit {
	var out []settingHit
	add := func(p, key, name, words string) {
		out = append(out, settingHit{name: name, key: key, page: p, pageName: pageTitle(p), words: words})
	}
	add(pageGeneral, "language", locales.Language(), "language locale i18n 语言 界面")
	add(pageGeneral, "defaultProfile", locales.DefaultProfile(), "profile shell startup default 默认 配置文件 启动")
	add(pageGeneral, "startDirectory", locales.StartDirectory(), "directory cwd folder start 起始目录 目录")
	add(pageGeneral, "newTabPosition", locales.NewTabPosition(), "tab position order 新标签 位置")
	add(pageGeneral, "tabWidth", locales.TabWidth(), "tab width size 标签 宽度")
	add(pageGeneral, "titleFromActiveTerminal", locales.TitleFollowsPane(), "title rename terminal 标题 跟随")
	add(pageGeneral, "alwaysOnTop", locales.AlwaysOnTop(), "window always on top 置顶 窗口")
	add(pageGeneral, "maxPanes", locales.PanesPerTab(), "pane split max count 窗格 上限")
	add(pageGeneral, "closeOnLastTab", locales.CloseOnLastTab(), "close tab window 关闭 标签")
	add(pageGeneral, "confirmClose", locales.ConfirmClose(), "confirm close ask 确认 关闭")
	add(pageGeneral, "confirmCloseWindow", locales.ConfirmCloseWindow(), "confirm window close ask 确认 关闭 窗口")

	add(pageAppearance, "theme", locales.Theme(), "theme dark light system 主题 界面")
	add(pageAppearance, "gpuAcceleration", locales.GpuAcceleration(), "gpuAcceleration gpu acceleration software render cpu warp viva VIVA_SOFTWARE_RENDERING 加速 显卡 软件 渲染 内存")
	add(pageAppearance, "backgroundOpacity", locales.BackgroundOpacity(), "opacity translucent transparency background 透明度 背景")
	add(pageAppearance, "font", locales.Font(), "font.family family typeface 字体")
	add(pageAppearance, "font.weight", locales.FontWeight(), "font.weight font weight bold 字重 粗细 字体")
	add(pageAppearance, "font.size", locales.FontSize(), "font.size font size 字号 字体")
	add(pageAppearance, "font.lineHeight", locales.LineHeight(), "font.lineHeight line height spacing 行高")
	add(pageAppearance, "padding", locales.Padding(), "padding.x padding.y padding space 内边距")
	add(pageAppearance, "paddingColor", locales.PaddingColor(), "padding color 内边距 颜色")
	add(pageAppearance, "cursorShape", locales.Cursor(), "cursor shape 光标 形状")
	add(pageAppearance, "cursorBlink", locales.Blink(), "cursorBlink cursor blink 光标 闪烁")
	add(pageAppearance, "pointerText", locales.Pointer(), "pointerText pointer cursor arrow ibeam text 指针 箭头 光标")
	add(pageAppearance, "minimumContrast", locales.MinimumContrast(), "minimumContrast contrast 对比度")
	add(pageAppearance, "colorScheme", locales.Scheme(), "colorScheme scheme color colours palette theme 配色 方案 颜色")

	add(pageInteraction, "copyOnSelect", locales.CopyOnSelect(), "copy select mouse clipboard 复制 选中 鼠标")
	add(pageInteraction, "rightClick", locales.RightClick(), "right click mouse menu paste 右键 鼠标")
	add(pageInteraction, "rightClickCopyPastePriority", locales.RightClickCopyPastePriority(), "right click mouse tracking copy paste 右键 鼠标 上报 复制 粘贴")
	add(pageInteraction, "links", locales.Links(), "links.open link click mouse open path url hyperlink 链接 打开 路径 网址 超链接")
	add(pageInteraction, "linksProgram", locales.LinksProgram(), "links.program link hyperlink osc8 program set 链接 超链接 程序 设置")
	add(pageInteraction, "linksURL", locales.LinksURL(), "links.url link url http mailto printed text 链接 网址 打印 文本")
	add(pageInteraction, "linksPath", locales.LinksPath(), "links.path link path file guess line number 链接 路径 文件 行号")
	add(pageInteraction, "linksHover", locales.LinksHover(), "links.hover link ctrl hover underline pointer hand 链接 悬停 下划线 手型 指针")
	add(pageInteraction, "scrollMultiplier", locales.ScrollMultiplier(), "scroll wheel mouse speed 滚轮 滚动")
	add(pageInteraction, "clipboardRead", locales.ClipboardRead(), "clipboard read paste osc52 剪贴板 读取 粘贴")
	add(pageInteraction, "clipboardWrite", locales.ClipboardWrite(), "clipboard write copy osc52 剪贴板 写入 复制")
	add(pageInteraction, "pasteMultilineConfirm", locales.PasteMultiline(), "paste multiline confirm clipboard 粘贴 多行")
	add(pageInteraction, "scrollbackMB", locales.Scrollback(), "scrollback buffer history lines 回滚 缓冲")

	add(pageProfiles, "", locales.Profiles(), "profile shell command 配置文件")
	add(pageProfiles, "profile.name", locales.Name(), "name rename profile 名称")
	add(pageProfiles, "profile.command", locales.CommandLine(), "command line exec shell 命令行")
	add(pageProfiles, "profile.args", locales.Arguments(), "arguments args 参数")
	add(pageProfiles, "profile.dir", locales.StartDirectory(), "directory cwd profile 起始目录")
	add(pageProfiles, "profile.icon", locales.Icon(), "icon mark preset glyph 图标 标记")
	add(pageProfiles, "profile.color", locales.IconColor(), "color icon 图标 颜色")
	add(pageProfiles, "profile.hidden", locales.Hidden(), "hide hidden 隐藏")

	add(pageActions, "keySearch", locales.KeySearch(), "keybinding shortcut key hotkey 快捷键 键位")
	add(pageActions, "restoreDefaults", locales.RestoreDefaults(), "reset keybindings restore default 恢复 重置 默认")
	add(pageActions, "onlyChanged", locales.OnlyChanged(0), "changed modified 已修改")

	add(pageAdvanced, "probe", locales.ProbeAgain(), "probe rediscover shell detect 重新探测 探测")
	add(pageAdvanced, "settingsFolder", locales.SettingsFolder(), "settings folder file path 设置目录")
	add(pageAdvanced, "programFolder", locales.ProgramFolder(), "program folder path 程序目录")
	add(pageAdvanced, "reset", locales.Reset(), "reset delete settings 重置 删除")
	return out
}

// pageSearchWords are the page's names and topics in both languages, so a
// search for a page finds the settings it holds whichever language the window
// speaks.
func pageSearchWords(page string) string {
	switch page {
	case pageGeneral:
		return "general 常规 启动 通用 窗口"
	case pageInteraction:
		return "interaction 交互 终端 鼠标 剪贴板 滚动"
	case pageAppearance:
		return "appearance 外观 排版 字体 配色 主题"
	case pageProfiles:
		return "profiles profile 配置文件 配置 默认值"
	case pageActions:
		return "actions action 快捷键 键位 动作"
	case pageAdvanced:
		return "advanced 高级 系统 目录 重置"
	}
	return ""
}

func searchSettingsIndex(query string) []settingHit {
	parts := strings.Fields(strings.ToLower(query))
	if len(parts) == 0 {
		return nil
	}
	phrase := strings.Join(parts, " ")
	type scored struct {
		hit   settingHit
		score int
	}
	var hits []scored
	for _, h := range settingsIndex() {
		name := strings.ToLower(h.name)
		key := strings.ToLower(h.key)
		page := strings.ToLower(h.page)
		pageName := strings.ToLower(h.pageName)
		pageWords := strings.ToLower(pageSearchWords(h.page))
		words := strings.ToLower(h.words)
		combined := strings.Join([]string{name, key, page, pageName, pageWords, words}, " ")
		score := -1
		switch {
		case name == phrase:
			score = 0
		case key != "" && key == phrase:
			score = 5
		case strings.HasPrefix(name, phrase):
			score = 10
		case key != "" && strings.HasPrefix(key, phrase):
			score = 15
		case strings.Contains(name, phrase):
			score = 20
		case key != "" && strings.Contains(key, phrase):
			score = 25
		case strings.Contains(words, phrase):
			score = 30
		case strings.Contains(pageName, phrase):
			score = 31
		case page == phrase:
			score = 32
		case strings.Contains(pageWords, phrase):
			score = 33
		case strings.Contains(combined, phrase):
			score = 35
		case len(parts) > 1 && holdsAll(combined, parts):
			score = 40
		}
		if score < 0 {
			continue
		}
		hits = append(hits, scored{h, score})
	}
	sort.SliceStable(hits, func(i, j int) bool { return hits[i].score < hits[j].score })
	out := make([]settingHit, 0, len(hits))
	for _, h := range hits {
		out = append(out, h.hit)
	}
	return out
}

func holdsAll(text string, words []string) bool {
	for _, w := range words {
		if !strings.Contains(text, w) {
			return false
		}
	}
	return true
}
