package desktop

import (
	"github.com/vivaui/viva/gfx"

	"vivaterm/internal/termview"
	"vivaterm/locales"
)

type terminalMenuState struct {
	popupMenu
	view *termview.View
	// canPaste is the clipboard snapshot taken when the menu opens, so Paste's
	// disabled state does not need a native clipboard call every painted frame.
	// The open-time read is asynchronous: the cached state shows on the first
	// frame and the read's result updates it. Executing Paste reads the
	// clipboard again, seeing changes made while the menu was open.
	canPaste     bool
	snapshotDone bool
}

// openTerminalMenu opens the terminal's context menu at the pointer. Only one
// popup overlay may hold the keyboard, so any other overlay is dismissed first.
func (w *Window) openTerminalMenu(v *termview.View, x, y float32) {
	if v == nil || v.Session == nil {
		return
	}
	w.dismiss()
	w.closeExclusive()
	w.clearHeldKeys()
	known, hasText := w.clipboardCache()
	m := &terminalMenuState{
		popupMenu: popupMenu{x: x, y: y, width: 196},
		view:      v,
		canPaste:  known && hasText,
	}
	m.selected = firstMenuItem(w.terminalMenuItems(m))
	w.termMenu = m
	w.inv.Invalidate()
	w.readClipboardAsync(func(text string, err error) {
		if w.termMenu != m {
			return
		}
		m.canPaste = err == nil && text != ""
		m.snapshotDone = true
		items := w.terminalMenuItems(m)
		// Keep the current selection while it is still a valid enabled item;
		// only fall back when the snapshot disabled or removed it, so Enter
		// before and after the snapshot activates the same row.
		if m.selected < 0 || m.selected >= len(items) || items[m.selected].label == "" || items[m.selected].disabled {
			m.selected = firstMenuItem(items)
		}
	})
}

func (w *Window) closeTerminalMenu() {
	w.termMenu = nil
	// Clearing the remembered pane focus makes the next frame ask Viva for
	// focus on the terminal again, so typing works after the menu closes.
	w.focus = 0
}

// terminalMenuItems matches main's terminal context menu: Copy, Paste,
// Select All, a separator, and Clear Terminal. Copy keeps the selection as
// Ctrl+Shift+C does; Clear Terminal is disabled on the alternate screen.
func (w *Window) terminalMenuItems(m *terminalMenuState) []menuItem {
	if m == nil || m.view == nil || m.view.Session == nil {
		return nil
	}
	s := m.view.Session
	selected := s.Selection()
	return []menuItem{
		{
			label:    locales.Copy(),
			disabled: selected == "",
			run: func() {
				if text := s.Selection(); text != "" {
					_ = w.setClipboardText(text)
				}
			},
		},
		{
			label:    locales.Paste(),
			disabled: !m.canPaste,
			run:      func() { w.pasteCurrentClipboard(s) },
		},
		{
			label: locales.SelectAll(),
			run: func() {
				if text := s.SelectAll(); text != "" && m.view.CopyOnSelect {
					_ = w.setClipboardText(text)
				}
				w.inv.Invalidate()
			},
		},
		{},
		{
			label:    locales.ClearTerminal(),
			disabled: s.AltScreen(),
			run: func() {
				s.ClearScreen()
				w.inv.Invalidate()
			},
		},
	}
}

func (w *Window) terminalMenuKey(e gfx.KeyEvent) {
	m := w.termMenu
	if m == nil {
		return
	}
	items := w.terminalMenuItems(m)
	if len(items) == 0 {
		w.closeTerminalMenu()
		return
	}
	run, closed := menuKeyEvent(e, items, &m.selected)
	if !closed {
		return
	}
	w.closeTerminalMenu()
	if run != nil {
		run()
	}
}

func (w *Window) drawTerminalMenu(c *gfx.Canvas, size gfx.Size) {
	m := w.termMenu
	if m == nil {
		return
	}
	items := w.terminalMenuItems(m)
	if len(items) == 0 {
		w.closeTerminalMenu()
		return
	}
	chosen, closed := w.drawMenu(c, size, &m.popupMenu, items, termMenuScope, stripHeight+2, true)
	if !closed {
		return
	}
	w.closeTerminalMenu()
	if chosen >= 0 {
		it := items[chosen]
		if it.label != "" && !it.disabled && it.run != nil {
			it.run()
		}
	}
	c.RequestFrame()
}
