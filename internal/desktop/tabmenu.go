package desktop

import (
	"github.com/vivaui/viva/gfx"

	"vivaterm/internal/profile"
	"vivaterm/locales"
)

type tabMenuState struct {
	tab int
	popupMenu
}

// tabMenuItem is kept as the tab menu's name for a popup row; all popup
// menus share menuItem and the drawing and key code in menu.go.
type tabMenuItem = menuItem

func (w *Window) openTabMenu(i int, x, y float32) {
	if i < 0 || i >= len(w.tabs.Tabs) {
		return
	}
	w.dismiss()
	w.closeExclusive()
	w.clearHeldKeys()
	m := &tabMenuState{tab: i, popupMenu: popupMenu{x: x, y: y, width: 196}}
	m.selected = firstTabMenuItem(w.tabMenuItems(m))
	w.tabMenu = m
	w.inv.Invalidate()
}

// tabMenuItems is the context menu of the tab at m.tab. The settings tab has
// no name of its own to keep and no profile to open again, so its menu offers
// only closing, as the legacy menu did. Closing other tabs is disabled with a
// single tab.
func (w *Window) tabMenuItems(m *tabMenuState) []tabMenuItem {
	if m == nil || m.tab < 0 || m.tab >= len(w.tabs.Tabs) {
		return nil
	}
	tab := w.tabs.Tabs[m.tab]
	var items []tabMenuItem
	if !w.isSettingsTab(tab) {
		items = append(items,
			tabMenuItem{label: locales.Rename(), run: func() { w.beginRename(m.tab) }},
			tabMenuItem{label: locales.DuplicateTab(), run: func() { w.duplicateTab(m.tab) }},
			tabMenuItem{},
		)
	}
	items = append(items,
		tabMenuItem{label: locales.CloseTab(), run: func() { w.requestTab(m.tab) }},
		tabMenuItem{label: locales.CloseOtherTabs(), run: func() { w.requestCloseOtherTabs(m.tab) }, disabled: len(w.tabs.Tabs) < 2},
	)
	return items
}

func (w *Window) closeTabMenu() {
	w.tabMenu = nil
	w.focus = 0
}

func firstTabMenuItem(items []tabMenuItem) int { return firstMenuItem(items) }

func nextTabMenuItem(items []tabMenuItem, from, delta int) int {
	return nextMenuItem(items, from, delta)
}

// tabMenuKey drives the tab menu from the keyboard with the same rules as
// every popup menu.
func (w *Window) tabMenuKey(e gfx.KeyEvent) {
	m := w.tabMenu
	if m == nil {
		return
	}
	items := w.tabMenuItems(m)
	if len(items) == 0 {
		w.closeTabMenu()
		return
	}
	run, closed := menuKeyEvent(e, items, &m.selected)
	if !closed {
		return
	}
	w.closeTabMenu()
	if run != nil {
		run()
	}
}

func (w *Window) drawTabMenu(c *gfx.Canvas, size gfx.Size) {
	m := w.tabMenu
	if m == nil {
		return
	}
	items := w.tabMenuItems(m)
	if len(items) == 0 {
		w.closeTabMenu()
		return
	}
	chosen, closed := w.drawMenu(c, size, &m.popupMenu, items, tabMenuScope, stripHeight+2, false)
	if !closed {
		return
	}
	w.closeTabMenu()
	if chosen >= 0 {
		it := items[chosen]
		if it.label != "" && !it.disabled && it.run != nil {
			it.run()
		}
	}
	c.RequestFrame()
}

func (w *Window) duplicateTab(i int) {
	if i < 0 || i >= len(w.tabs.Tabs) {
		return
	}
	tab := w.tabs.Tabs[i]
	if w.isSettingsTab(tab) || tab.Focus == nil {
		return
	}
	p := profile.Default(w.profiles, tab.ProfileID, w.device)
	if tab.ProfileID == "" {
		p = w.defaultProfile
	}
	dir := ""
	if v := w.views.Get(tab.Focus.ID); v != nil {
		dir = v.Directory()
	}
	w.setError(w.openTabIn(p, dir))
}

// requestCloseOtherTabs closes every tab but keep, asking once when the
// settings ask and one of the other tabs still runs a program or cannot be
// read. The settings tab is dropped without a question, as the legacy menu
// did; it runs nothing and its draft is rolled back.
func (w *Window) requestCloseOtherTabs(keep int) {
	if keep < 0 || keep >= len(w.tabs.Tabs) || len(w.tabs.Tabs) < 2 {
		return
	}
	if !w.neverAsksClose() {
		kept := w.tabs.Tabs[keep]
		list := w.processList()
		act := w.othersActivity(kept, list)
		if w.asksClose(act) {
			w.ask(question{locales.ConfirmCloseOthersTitle(), w.closeText(act, closeOthersTexts), locales.Close(), func() {
				if i := w.tabs.Index(kept); i >= 0 {
					w.closeOtherTabs(i)
				}
			}})
			return
		}
	}
	w.closeOtherTabs(keep)
}

func (w *Window) closeOtherTabs(keep int) {
	if keep < 0 || keep >= len(w.tabs.Tabs) {
		return
	}
	w.cancelTabDrag()
	dropped := w.tabs.Keep(keep)
	for _, tab := range dropped {
		if tab == w.settingsTab {
			w.closeSettingsState()
		}
		w.cancelClipboardQuestion(tab)
		for _, id := range tab.IDs() {
			if v := w.views.Take(id); v != nil {
				w.cancelClipboardSession(v.Session)
				w.forgetSessionClipboard(v.Session)
				v.Session.Close()
			}
		}
	}
	w.revealTab()
	w.syncTitle()
	w.inv.Invalidate()
}
