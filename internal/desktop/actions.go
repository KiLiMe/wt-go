package desktop

import (
	"strings"

	"github.com/vivaui/viva/gfx"

	"wtgo/internal/action"
	"wtgo/internal/layout"
	"wtgo/internal/pane"
)

var keyNames = map[gfx.Key]string{gfx.KeyTab: "tab", gfx.KeyLeft: "left", gfx.KeyRight: "right", gfx.KeyUp: "up", gfx.KeyDown: "down", gfx.KeyEnter: "enter", gfx.KeyEscape: "escape", gfx.KeySpace: "space", gfx.KeyDelete: "delete", gfx.KeyInsert: "insert", gfx.KeyHome: "home", gfx.KeyEnd: "end"}

func chord(e gfx.KeyEvent) string {
	key := keyNames[e.Key]
	if key == "" {
		key = strings.ToLower(e.Text)
		if key == "," {
			key = "comma"
		}
	}
	if e.Modifiers&gfx.ModifierShift != 0 {
		key = "shift+" + key
	}
	if e.Modifiers&gfx.ModifierAlt != 0 {
		key = "alt+" + key
	}
	if e.Modifiers&gfx.ModifierControl != 0 {
		key = "ctrl+" + key
	}
	if e.Modifiers&gfx.ModifierMeta != 0 {
		key = "super+" + key
	}
	return key
}

func (w *Window) key(e gfx.KeyEvent) gfx.EventResult {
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
	if w.menu {
		if !e.Release {
			w.menuKey(e.Key)
		}
		return gfx.EventResult{Handled: true, Repaint: true}
	}
	if w.prefs != nil {
		if !e.Release {
			w.preferencesKey(e)
		}
		return gfx.EventResult{Handled: true, Repaint: true}
	}
	if w.prompt != nil {
		if !e.Release {
			w.promptKey(e)
		}
		return gfx.EventResult{Handled: true, Repaint: true}
	}
	if !e.Release {
		key := chord(e)
		for _, kb := range w.settings.Keybindings {
			if kb.Key == key && w.dispatch(kb.Action, e.Repeat) {
				return gfx.EventResult{Handled: true, Repaint: true}
			}
		}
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
	if !ok && id != action.TabNew {
		return false
	}
	switch id {
	case action.Settings:
		w.preferences()
	case action.Find, action.Palette:
		w.openPrompt(id)
	case action.TabNew:
		w.err = w.openTab(w.defaultProfile)
	case action.TabDuplicate:
		p := w.defaultProfile
		for _, candidate := range w.profiles {
			if candidate.ID == tab.ProfileID {
				p = candidate
				break
			}
		}
		w.err = w.openTab(p)
	case action.TabClose:
		w.requestTab(w.tabs.Active)
	case action.TabNext:
		w.tabs.Active = (w.tabs.Active + 1) % len(w.tabs.Tabs)
	case action.TabPrev:
		w.tabs.Active = (w.tabs.Active + len(w.tabs.Tabs) - 1) % len(w.tabs.Tabs)
	case action.PaneSplitRight:
		w.err = w.split(layout.SideBySide)
	case action.PaneSplitDown:
		w.err = w.split(layout.Stacked)
	case action.PaneSplitAuto:
		w.err = w.split(tab.Auto(w.room))
	case action.PaneFocusLeft:
		tab.Move(pane.Left, w.room)
	case action.PaneFocusRight:
		tab.Move(pane.Right, w.room)
	case action.PaneFocusUp:
		tab.Move(pane.Up, w.room)
	case action.PaneFocusDown:
		tab.Move(pane.Down, w.room)
	case action.PaneClose:
		if tab.Count() == 1 {
			w.requestTab(w.tabs.Active)
		} else {
			id, _ := tab.Close()
			w.views.Take(id).Session.Close()
		}
	case action.PaneCloseOthers:
		for _, n := range tab.Panes() {
			if n != tab.Focus {
				id, _ := tab.CloseAt(n)
				w.views.Take(id).Session.Close()
			}
		}
	default:
		if i, ok := action.GotoIndex(id); ok {
			if i < len(w.tabs.Tabs) {
				w.tabs.Active = i
			}
		} else if i, ok := action.ProfileIndex(id); ok {
			for _, p := range w.profiles {
				if p.Hidden {
					continue
				}
				if i == 0 {
					w.err = w.openTab(p)
					break
				}
				i--
			}
		} else {
			return false
		}
	}
	return true
}
