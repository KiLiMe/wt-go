package desktop

import (
	"strconv"
	"strings"

	"github.com/vivaui/viva/gfx"

	"vivaterm/internal/action"
	"vivaterm/internal/layout"
	"vivaterm/internal/pane"
)

var keyNames = map[gfx.Key]string{
	gfx.KeyTab: "tab", gfx.KeyEnter: "enter", gfx.KeyEscape: "escape", gfx.KeySpace: "space",
	gfx.KeyBackspace: "backspace", gfx.KeyDelete: "delete", gfx.KeyInsert: "insert",
	gfx.KeyHome: "home", gfx.KeyEnd: "end", gfx.KeyPageUp: "pageup", gfx.KeyPageDown: "pagedown",
	gfx.KeyUp: "up", gfx.KeyDown: "down", gfx.KeyLeft: "left", gfx.KeyRight: "right",
	gfx.KeyF1: "f1", gfx.KeyF2: "f2", gfx.KeyF3: "f3", gfx.KeyF4: "f4", gfx.KeyF5: "f5", gfx.KeyF6: "f6",
	gfx.KeyF7: "f7", gfx.KeyF8: "f8", gfx.KeyF9: "f9", gfx.KeyF10: "f10", gfx.KeyF11: "f11", gfx.KeyF12: "f12",
}

var punctuationNames = map[string]string{
	",": "comma", ".": "period", "/": "slash", ";": "semicolon", "'": "quote",
	"\\": "backslash", "-": "minus", "=": "equal", "+": "equal",
}

// chord writes the key event as a keybinding does, "ctrl+shift+t". It reports
// false for a modifier-only press or a key that has no name.
func chord(e gfx.KeyEvent) (string, bool) {
	key, ok := keyNames[e.Key]
	if !ok {
		key = strings.ToLower(e.Text)
		if name, found := punctuationNames[key]; found {
			key = name
		} else if len([]rune(key)) == 1 {
			r := []rune(key)[0]
			if !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9') {
				// A shifted symbol such as "!" binds the key it is typed on.
				switch r {
				case '!':
					key = "1"
				case '@':
					key = "2"
				case '#':
					key = "3"
				case '$':
					key = "4"
				case '%':
					key = "5"
				case '^':
					key = "6"
				case '&':
					key = "7"
				case '*':
					key = "8"
				case '(':
					key = "9"
				case ')':
					key = "0"
				case '_':
					key = "minus"
				case ':':
					key = "semicolon"
				case '"':
					key = "quote"
				case '<':
					key = "comma"
				case '>':
					key = "period"
				case '?':
					key = "slash"
				case '|':
					key = "backslash"
				default:
					return "", false
				}
			}
		} else {
			return "", false
		}
	}
	if key == "" {
		return "", false
	}
	var parts []string
	if e.Modifiers&gfx.ModifierControl != 0 {
		parts = append(parts, "ctrl")
	}
	if e.Modifiers&gfx.ModifierAlt != 0 {
		parts = append(parts, "alt")
	}
	if e.Modifiers&gfx.ModifierShift != 0 {
		parts = append(parts, "shift")
	}
	if e.Modifiers&gfx.ModifierMeta != 0 {
		parts = append(parts, "super")
	}
	parts = append(parts, key)
	return strings.Join(parts, "+"), true
}

// parseChord reads a keybinding string into the normalized form chord writes.
func parseChord(s string) (mods, key string, ok bool) {
	s = strings.ToLower(strings.TrimSpace(s))
	if s == "" {
		return "", "", false
	}
	var rawKey string
	var modsList []string
	if s == "+" || s == "++" {
		rawKey = "equal"
	} else if strings.HasSuffix(s, "++") {
		// An ending "++" names the equal key, as "ctrl++" does.
		rest := strings.TrimSuffix(s, "++")
		rawKey = "equal"
		modsList = strings.Split(rest, "+")
	} else {
		parts := strings.Split(s, "+")
		rawKey = parts[len(parts)-1]
		modsList = parts[:len(parts)-1]
	}
	switch rawKey {
	case "return":
		rawKey = "enter"
	case "esc":
		rawKey = "escape"
	case "del":
		rawKey = "delete"
	case "ins":
		rawKey = "insert"
	case "pgup":
		rawKey = "pageup"
	case "pgdn":
		rawKey = "pagedown"
	case "plus":
		rawKey = "equal"
	case "-":
		rawKey = "minus"
	case "=":
		rawKey = "equal"
	case ",":
		rawKey = "comma"
	case ".":
		rawKey = "period"
	case "/":
		rawKey = "slash"
	case ";":
		rawKey = "semicolon"
	case "'":
		rawKey = "quote"
	case "\\":
		rawKey = "backslash"
	}
	ctrl, shift, alt, super := false, false, false, false
	for _, m := range modsList {
		switch strings.TrimSpace(m) {
		case "ctrl", "control":
			ctrl = true
		case "shift":
			shift = true
		case "alt":
			alt = true
		case "win", "super", "meta", "cmd", "command":
			super = true
		default:
			return "", "", false
		}
	}
	if !validKeyName(rawKey) {
		return "", "", false
	}
	// Canonical modifier order matches the catalog's default bindings, so
	// normalization does not turn "alt+shift+right" into another spelling.
	var out []string
	if ctrl {
		out = append(out, "ctrl")
	}
	if alt {
		out = append(out, "alt")
	}
	if shift {
		out = append(out, "shift")
	}
	if super {
		out = append(out, "super")
	}
	out = append(out, rawKey)
	return strings.Join(out, "+"), rawKey, true
}

func validKeyName(k string) bool {
	if keyNamesHasValue(k) {
		return true
	}
	if k == "minus" || k == "equal" || k == "comma" || k == "period" || k == "slash" || k == "semicolon" || k == "quote" || k == "backslash" {
		return true
	}
	if len(k) == 1 && (k[0] >= 'a' && k[0] <= 'z' || k[0] >= '0' && k[0] <= '9') {
		return true
	}
	if strings.HasPrefix(k, "f") {
		n, err := strconv.Atoi(k[1:])
		return err == nil && n >= 1 && n <= 12
	}
	return false
}

func keyNamesHasValue(k string) bool {
	for _, v := range keyNames {
		if v == k {
			return true
		}
	}
	return false
}

func sameChord(a, b string) bool {
	na, _, oka := parseChord(a)
	nb, _, okb := parseChord(b)
	if oka && okb {
		return na == nb
	}
	return strings.EqualFold(strings.TrimSpace(a), strings.TrimSpace(b))
}

func (w *Window) key(e gfx.KeyEvent) gfx.EventResult {
	w.syncModalContext()
	if w.modalSwallow(e) {
		return gfx.EventResult{Handled: true}
	}
	if e.Release || w.modalConsumesAllKeys() {
		w.recordModalKeyEvent(e)
	}
	if w.renaming != nil {
		if !e.Release && !e.Repeat {
			switch e.Key {
			case gfx.KeyEnter:
				w.commitRename()
			case gfx.KeyEscape:
				w.cancelRename()
			}
		}
		return gfx.EventResult{Handled: true, Repaint: true}
	}
	if w.about != nil {
		if !e.Release && !e.Repeat {
			switch e.Key {
			case gfx.KeyEnter, gfx.KeyEscape:
				w.closeAbout()
			}
		}
		return gfx.EventResult{Handled: true, Repaint: true}
	}
	if w.question != nil {
		if !e.Release && !e.Repeat {
			switch e.Key {
			case gfx.KeyEnter:
				w.answer(true)
			case gfx.KeyEscape:
				w.answer(false)
			}
		}
		return gfx.EventResult{Handled: true, Repaint: true}
	}
	if w.pal != nil {
		if w.paletteKey(e) {
			return gfx.EventResult{Handled: true, Repaint: true}
		}
		return gfx.EventResult{}
	}
	if w.tabsList != nil {
		if w.tabsListKey(e) {
			return gfx.EventResult{Handled: true, Repaint: true}
		}
		return gfx.EventResult{}
	}
	if w.winMenu != nil {
		if !e.Release {
			w.windowMenuKey(e)
		}
		return gfx.EventResult{Handled: true, Repaint: true}
	}
	if w.tabMenu != nil {
		if !e.Release {
			w.tabMenuKey(e)
		}
		return gfx.EventResult{Handled: true, Repaint: true}
	}
	if w.termMenu != nil {
		if !e.Release {
			w.terminalMenuKey(e)
		}
		return gfx.EventResult{Handled: true, Repaint: true}
	}
	if w.menu {
		if !e.Release {
			switch {
			case !e.Repeat:
				w.menuKey(e.Key)
			case e.Key == gfx.KeyUp || e.Key == gfx.KeyDown:
				// Direction repeats keep moving through the menu; activation
				// keys (Enter/Escape/Tab) ignore repeats.
				w.menuKey(e.Key)
			}
		}
		return gfx.EventResult{Handled: true, Repaint: true}
	}
	if w.showingSettings() {
		return w.preferencesKey(e)
	}
	if w.prompt != nil {
		if !e.Release {
			if e.Repeat && (e.Key == gfx.KeyEscape || e.Key == gfx.KeyEnter) {
				return gfx.EventResult{Handled: true, Repaint: true}
			}
			w.promptKey(e)
		}
		return gfx.EventResult{Handled: true, Repaint: true}
	}
	if !e.Release {
		key, ok := chord(e)
		if ok {
			for _, kb := range w.settings.Keybindings {
				if sameChord(kb.Key, key) && w.dispatch(kb.Action, e.Repeat) {
					return gfx.EventResult{Handled: true, Repaint: true}
				}
			}
		}
	}
	if res, ok := w.terminalKey(e); ok {
		return res
	}
	if v := w.active(); v != nil {
		return v.Key(e)
	}
	return gfx.EventResult{}
}

func (w *Window) dispatch(id string, repeat bool) bool {
	if repeat && !action.Repeats(id) {
		return true
	}
	tab, ok := w.tabs.Front()
	if !ok {
		switch id {
		case action.Settings, action.About, action.Palette, action.TabNew:
		default:
			return false
		}
	}
	switch id {
	case action.Settings:
		w.preferences()
	case action.About:
		w.openAbout()
	case action.Frames:
		w.showFrames = !w.showFrames
		w.meter = frameMeter{}
	case action.Find:
		w.openFind()
	case action.Palette:
		w.openPalette()
	case action.TabNew:
		w.setError(w.openTab(w.defaultProfile))
	case action.TabDuplicate:
		w.duplicateTab(w.tabs.Active)
	case action.TabClose:
		w.requestTab(w.tabs.Active)
	case action.TabNext:
		if len(w.tabs.Tabs) > 0 {
			w.activateTab((w.tabs.Active + 1) % len(w.tabs.Tabs))
		}
	case action.TabPrev:
		if len(w.tabs.Tabs) > 0 {
			w.activateTab((w.tabs.Active + len(w.tabs.Tabs) - 1) % len(w.tabs.Tabs))
		}
	case action.PaneSplitRight:
		w.setError(w.split(layout.SideBySide))
	case action.PaneSplitDown:
		w.setError(w.split(layout.Stacked))
	case action.PaneSplitAuto:
		if tab != nil && !w.isSettingsTab(tab) {
			w.setError(w.split(tab.Auto(w.room)))
		}
	case action.PaneFocusLeft:
		w.movePaneFocus(tab, pane.Left)
	case action.PaneFocusRight:
		w.movePaneFocus(tab, pane.Right)
	case action.PaneFocusUp:
		w.movePaneFocus(tab, pane.Up)
	case action.PaneFocusDown:
		w.movePaneFocus(tab, pane.Down)
	case action.PaneClose:
		if tab != nil && w.isSettingsTab(tab) {
			w.requestTab(w.tabs.Active)
		} else if tab != nil && tab.Count() == 1 {
			w.requestTab(w.tabs.Active)
		} else if tab != nil {
			id, _ := tab.Close()
			w.clearHeldKeys()
			if v := w.views.Take(id); v != nil {
				w.cancelClipboardSession(v.Session)
				w.forgetSessionClipboard(v.Session)
				v.Session.Close()
			}
			w.cancelPendingPastes()
			w.clearPreedit()
		}
	case action.PaneCloseOthers:
		if tab != nil && !w.isSettingsTab(tab) {
			for _, n := range tab.Panes() {
				if n != tab.Focus {
					// Closing another pane leaves the focused terminal unchanged,
					// so its held key tracking stays paired.
					id, _ := tab.CloseAt(n)
					if v := w.views.Take(id); v != nil {
						w.cancelClipboardSession(v.Session)
						w.forgetSessionClipboard(v.Session)
						v.Session.Close()
					}
				}
			}
		}
	default:
		if i, ok := action.GotoIndex(id); ok {
			if i < len(w.tabs.Tabs) {
				w.activateTab(i)
			}
		} else if i, ok := action.ProfileIndex(id); ok {
			for _, p := range w.profiles {
				if p.Hidden {
					continue
				}
				if i == 0 {
					w.setError(w.openTab(p))
					break
				}
				i--
			}
		} else {
			return false
		}
	}
	w.syncTitle()
	w.inv.Invalidate()
	return true
}

// shortcut handles printable chords from Config.OnShortcut: key recording,
// palette movement, the palette key while settings is open, and the window's
// global keybindings. Unhandled chords continue to the focused text field or
// terminal.
func (w *Window) shortcutKey(e gfx.KeyEvent) gfx.EventResult {
	w.syncModalContext()
	if w.modalSwallow(e) {
		return gfx.EventResult{Handled: true}
	}
	if e.Release || w.modalConsumesAllKeys() {
		w.recordModalKeyEvent(e)
	}
	if e.Release {
		return gfx.EventResult{}
	}
	if w.renaming != nil {
		// Let the dialog's text field keep its editing chords.
		return gfx.EventResult{}
	}
	// Popup menus capture printable letters here because OnShortcut sees a
	// letter before the text system does; forwarding it to the menu keeps
	// first-letter navigation working from the real keyboard and headless.
	if w.winMenu != nil || w.tabMenu != nil || w.termMenu != nil {
		if e.Text != "" && e.Modifiers&(gfx.ModifierControl|gfx.ModifierAlt|gfx.ModifierMeta) == 0 {
			if e.Repeat {
				return gfx.EventResult{Handled: true}
			}
			switch {
			case w.winMenu != nil:
				w.windowMenuKey(gfx.KeyEvent{Text: e.Text})
			case w.termMenu != nil:
				w.terminalMenuKey(gfx.KeyEvent{Text: e.Text})
			default:
				w.tabMenuKey(gfx.KeyEvent{Text: e.Text})
			}
			return gfx.EventResult{Handled: true, Repaint: true}
		}
		return gfx.EventResult{Handled: true}
	}
	if w.about != nil || w.question != nil || w.menu {
		return gfx.EventResult{Handled: true}
	}
	if w.pal != nil {
		// Ctrl+N/P keep stepping through results, repeats included. Printable
		// repeats are left unhandled so the native editor receives them (and
		// WM_CHAR on Windows is not swallowed).
		if e.Modifiers&gfx.ModifierControl != 0 {
			switch strings.ToLower(e.Text) {
			case "n":
				items := w.paletteMatched()
				if w.pal.selected < len(items)-1 {
					w.pal.selected++
				}
				w.keepPaletteVisible(items)
				return gfx.EventResult{Handled: true, Repaint: true}
			case "p":
				items := w.paletteMatched()
				if w.pal.selected > 0 {
					w.pal.selected--
				}
				w.keepPaletteVisible(items)
				return gfx.EventResult{Handled: true, Repaint: true}
			}
		}
		return gfx.EventResult{}
	}
	if w.tabsList != nil {
		// The tab list is the palette's sibling: Ctrl+N/P step through its
		// rows, and printable repeats reach the native filter editor.
		if e.Modifiers&gfx.ModifierControl != 0 {
			switch strings.ToLower(e.Text) {
			case "n":
				w.tabsListMove(1)
				return gfx.EventResult{Handled: true, Repaint: true}
			case "p":
				w.tabsListMove(-1)
				return gfx.EventResult{Handled: true, Repaint: true}
			}
		}
		return gfx.EventResult{}
	}
	if w.showingSettings() {
		p := w.prefs
		if p.recording != "" {
			if e.Repeat {
				return gfx.EventResult{Handled: true}
			}
			if key, ok := chord(e); ok {
				w.setKeybinding(p.recording, key)
				p.recording = ""
				return gfx.EventResult{Handled: true, Repaint: true}
			}
			return gfx.EventResult{}
		}
		if p.popup != nil {
			// A select menu is open: its own keys (Escape, arrows, Enter) go
			// to preferencesKey; no global shortcut may stack another overlay
			// above it. Claim the chord so the driver does not fall through
			// to a terminal that is not focused either.
			return gfx.EventResult{Handled: true}
		}
		// Global bindings stay live while a settings text field has focus:
		// the native editor only sees chords no action claimed.
		if key, ok := chord(e); ok {
			for _, kb := range w.settings.Keybindings {
				if sameChord(kb.Key, key) && w.dispatch(kb.Action, e.Repeat) {
					return gfx.EventResult{Handled: true, Repaint: true}
				}
			}
		}
		return gfx.EventResult{}
	}
	if w.prompt != nil {
		return gfx.EventResult{}
	}
	if key, ok := chord(e); ok {
		for _, kb := range w.settings.Keybindings {
			if sameChord(kb.Key, key) && w.dispatch(kb.Action, e.Repeat) {
				return gfx.EventResult{Handled: true, Repaint: true}
			}
		}
	}
	if res, ok := w.terminalKey(e); ok {
		return res
	}
	return gfx.EventResult{}
}
