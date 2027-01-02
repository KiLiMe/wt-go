package desktop

import (
	"log"

	"github.com/vivaui/viva/gfx"

	"vivaterm/locales"
)

// windowMenuState is the titlebar's window menu. Its rows mirror the legacy
// titleBarMenu; Restore and Maximize stay disabled because Viva exposes no
// public ToggleMaximize.
type windowMenuState struct {
	popupMenu
}

func pointInRect(r gfx.Rect, x, y float32) bool {
	return x >= r.X && x < r.X+r.Width && y >= r.Y && y < r.Y+r.Height
}

// blankWindowMenuPoint reports whether a point in the titlebar strip belongs
// to the blank drag area rather than to a tab, a strip button or a
// Viva-drawn window control.
func (g *stripGeometry) blankWindowMenuPoint(x, y float32) bool {
	if g.width <= 0 || x < 0 || x >= g.width || y < 0 || y >= stripHeight {
		return false
	}
	if x < g.insetLeft || (g.insetRight > 0 && x >= g.width-g.insetRight) {
		return false
	}
	for _, tg := range g.tabs {
		vis := intersectRect(tg.rect, g.viewport)
		if vis.Width > 0 && vis.Height > 0 && pointInRect(vis, x, y) {
			return false
		}
	}
	for _, r := range []gfx.Rect{g.leftArrow, g.rightArrow, g.allTabs, g.newTab, g.profiles, g.settings} {
		if r.Width > 0 && r.Height > 0 && pointInRect(r, x, y) {
			return false
		}
	}
	return true
}

func (w *Window) openWindowMenu(x, y float32) {
	w.dismiss()
	w.closeExclusive()
	w.clearHeldKeys()
	w.clearPreedit()
	m := &windowMenuState{popupMenu: popupMenu{x: x, y: y, width: 196}}
	m.selected = firstMenuItem(w.windowMenuItems())
	w.winMenu = m
	w.inv.Invalidate()
}

func (w *Window) closeWindowMenu() {
	w.winMenu = nil
	// Clear the remembered pane focus so the next frame asks Viva to focus
	// the terminal again, keeping typing alive after the menu closes.
	w.focus = 0
}

// windowMenuItems is the titlebar menu. Closing the window goes through
// requestClose, which asks for unsaved settings changes and confirmCloseWindow
// when multiple tabs are open (confirmClose process checks are for tabs only).
func (w *Window) windowMenuItems() []menuItem {
	return []menuItem{
		{label: locales.Restore(), disabled: true},
		{label: locales.Minimize(), run: w.minimizeWindow},
		{label: locales.Maximize(), disabled: true},
		{},
		{label: locales.CloseWindow(), run: w.requestWindowClose},
		{label: locales.Settings(), run: w.preferences},
	}
}

func (w *Window) minimizeWindow() {
	minimize := w.MinimizeWindow
	if minimize == nil && w.native != nil {
		minimize = w.native.Minimize
	}
	if minimize == nil {
		return
	}
	if err := minimize(); err != nil {
		log.Printf("vivaterm: minimize window: %v", err)
	}
}

func (w *Window) requestWindowClose() {
	w.requestClose(func() {
		if w.CloseWindow != nil {
			w.CloseWindow()
			return
		}
		if w.native != nil {
			w.native.Close()
		}
	})
}

func (w *Window) windowMenuKey(e gfx.KeyEvent) {
	m := w.winMenu
	if m == nil {
		return
	}
	items := w.windowMenuItems()
	if len(items) == 0 {
		w.closeWindowMenu()
		return
	}
	run, closed := menuKeyEvent(e, items, &m.selected)
	if !closed {
		return
	}
	w.closeWindowMenu()
	if run != nil {
		run()
	}
}

func (w *Window) drawWindowMenu(c *gfx.Canvas, size gfx.Size) {
	m := w.winMenu
	if m == nil {
		return
	}
	items := w.windowMenuItems()
	if len(items) == 0 {
		w.closeWindowMenu()
		return
	}
	chosen, closed := w.drawMenu(c, size, &m.popupMenu, items, windowMenuScope, 0, true)
	if !closed {
		return
	}
	w.closeWindowMenu()
	if chosen >= 0 {
		it := items[chosen]
		if it.label != "" && !it.disabled && it.run != nil {
			it.run()
		}
	}
	c.RequestFrame()
}
