package desktop

import (
	"github.com/vivaui/viva/gfx"
)

var (
	aboutScope      = widgetIDs.Feature("desktop.about")
	renameScope     = widgetIDs.Feature("desktop.rename")
	paletteScope    = widgetIDs.Feature("desktop.palette")
	popupScope      = widgetIDs.Feature("desktop.popup")
	tabMenuScope    = widgetIDs.Feature("desktop.tabmenu")
	termMenuScope   = widgetIDs.Feature("desktop.termmenu")
	windowMenuScope = widgetIDs.Feature("desktop.windowmenu")
	tabsListScope   = widgetIDs.Feature("desktop.tabslist")
)

// closeExclusive drops the modal overlays and the settings page's select
// menu: only one of them may hold the keyboard, and whatever opens next closes
// the one before it.
func (w *Window) closeExclusive() {
	w.cancelTabDrag()
	w.cancelTerminalPointerInteractions()
	w.focusRestore = gfx.ID{}
	w.focus = 0
	w.pal = nil
	w.tabsList = nil
	w.about = nil
	w.renaming = nil
	w.clearQuestion()
	w.winMenu = nil
	w.tabMenu = nil
	w.termMenu = nil
	if w.prefs != nil {
		w.prefs.popup = nil
	}
}

// hasOverlay reports whether a modal overlay or the profile menu holds the
// keyboard, so the settings page and terminal behind it stay still.
func (w *Window) hasOverlay() bool {
	return w.about != nil || w.renaming != nil || w.question != nil || w.pal != nil || w.tabsList != nil || w.menu || w.winMenu != nil || w.tabMenu != nil || w.termMenu != nil
}

func overlayButton(c *gfx.Canvas, t chrome, id gfx.ID, r gfx.Rect, title string, primary, disabled bool) bool {
	c.HitWithOptions(id, r, title, gfx.HitOptions{Role: gfx.RoleButton, Disabled: disabled})
	fill, ink := t.hover, t.text
	if primary {
		fill, ink = t.accent, t.accentText
	}
	if disabled {
		fill, ink = t.surface, t.muted
	} else if c.Hovered() == id {
		fill = fill.Mix(ink, .15)
	}
	c.Rounded(r, 5, fill)
	c.LabelCenter(title, r, gfx.TextStyle{Size: 13, Weight: 500, Color: ink})
	return !disabled && c.Clicked(id)
}
