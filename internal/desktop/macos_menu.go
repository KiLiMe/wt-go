package desktop

import (
	"log"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/keymap"

	"vivaterm/internal/action"
	"vivaterm/internal/termview"
	"vivaterm/locales"
)

// macMenuBar builds the application's own menus for Viva's macOS menu bar.
// Viva keeps its standard application and Window menus and inserts these
// between them; there is no public API to add entries to those two menus.
func macMenuBar(w *Window) []app.Menu {
	return []app.Menu{
		{
			Title: locales.File(),
			Items: []app.MenuBarItem{
				{Title: action.Title(action.TabNew), OnSelect: w.macMenuAction(action.TabNew)},
				{Title: action.Title(action.TabClose), OnSelect: w.macMenuAction(action.TabClose)},
				{Separator: true},
				{Title: locales.CloseWindow(), Shortcut: macMenuChord(gfx.ModifierMeta, 'w'), OnSelect: w.macMenuCloseWindow},
				{Title: locales.Settings(), Shortcut: macMenuChord(gfx.ModifierMeta, ','), OnSelect: w.macMenuSettings},
			},
		},
		{
			Title: locales.Edit(),
			Items: []app.MenuBarItem{
				{Title: locales.Undo(), Shortcut: macMenuChord(gfx.ModifierMeta, 'z'), OnSelect: w.macMenuTextOnly},
				{Title: locales.Redo(), Shortcut: macMenuChord(gfx.ModifierMeta|gfx.ModifierShift, 'z'), OnSelect: w.macMenuTextOnly},
				{Separator: true},
				{Title: locales.Cut(), Shortcut: macMenuChord(gfx.ModifierMeta, 'x'), OnSelect: w.macMenuTextOnly},
				{Title: locales.Copy(), Shortcut: macMenuChord(gfx.ModifierMeta, 'c'), OnSelect: w.macMenuCopy},
				{Title: locales.Paste(), Shortcut: macMenuChord(gfx.ModifierMeta, 'v'), OnSelect: w.macMenuPaste},
				{Title: locales.SelectAll(), Shortcut: macMenuChord(gfx.ModifierMeta, 'a'), OnSelect: w.macMenuSelectAll},
			},
		},
	}
}

func macMenuChord(modifiers gfx.Modifiers, char byte) keymap.Chord {
	return keymap.Chord{Modifiers: modifiers, Char: char}
}

// macMenuAllowsWindowActions mirrors the shortcut dispatcher's modal guards:
// File actions do not run while an overlay, prompt, rename, palette, settings
// popup or keybinding recording owns the keyboard. A plain settings page still
// allows global actions, as shortcutKey does.
func (w *Window) macMenuAllowsWindowActions() bool {
	if w.hasOverlay() || w.prompt != nil {
		return false
	}
	if w.showingSettings() && w.prefs != nil && (w.prefs.popup != nil || w.prefs.recording != "") {
		return false
	}
	return true
}

func (w *Window) macMenuAction(id string) func() gfx.EventResult {
	return func() gfx.EventResult {
		if !w.macMenuAllowsWindowActions() {
			return gfx.EventResult{}
		}
		if !w.dispatch(id, false) {
			return gfx.EventResult{}
		}
		return gfx.EventResult{Repaint: true}
	}
}

func (w *Window) macMenuCloseWindow() gfx.EventResult {
	if !w.macMenuAllowsWindowActions() {
		return gfx.EventResult{}
	}
	w.requestWindowClose()
	return gfx.EventResult{Repaint: true}
}

func (w *Window) macMenuSettings() gfx.EventResult {
	if !w.macMenuAllowsWindowActions() {
		return gfx.EventResult{}
	}
	w.preferences()
	return gfx.EventResult{Repaint: true}
}

// macMenuTerminalView returns the active terminal only when the terminal itself
// (rather than a settings/find/rename/search text field or overlay) owns the
// keyboard. Viva offers a menu entry's shortcut to the focused control first;
// this fallback keeps a direct menu click from acting on a background terminal.
func (w *Window) macMenuTerminalView() *termview.View {
	if w.hasOverlay() || w.prompt != nil || w.showingSettings() {
		return nil
	}
	tab, ok := w.tabs.Front()
	if !ok || w.isSettingsTab(tab) || tab.Focus == nil {
		return nil
	}
	if w.lastFocused != terminalID(tab.Focus.ID) {
		return nil
	}
	return w.views.Get(tab.Focus.ID)
}

// macMenuTextOnly is the menu callback for commands that belong to a native
// text editor (Undo/Redo/Cut). Viva's public menu API cannot invoke an AppKit
// text editor's selector; keyboard chords are handled natively by Viva before
// the menu, and a terminal has no use for these commands.
func (w *Window) macMenuTextOnly() gfx.EventResult {
	return gfx.EventResult{}
}

func (w *Window) macMenuCopy() gfx.EventResult {
	if v := w.macMenuTerminalView(); v != nil {
		w.copySelection(v)
	}
	return gfx.EventResult{}
}

func (w *Window) macMenuPaste() gfx.EventResult {
	v := w.macMenuTerminalView()
	if v == nil {
		return gfx.EventResult{}
	}
	w.pasteClipboard(v)
	return gfx.EventResult{Repaint: true}
}

func (w *Window) macMenuSelectAll() gfx.EventResult {
	v := w.macMenuTerminalView()
	if v == nil {
		return gfx.EventResult{}
	}
	w.selectAllTerminal(v)
	return gfx.EventResult{Repaint: true}
}

// enableMenuBar installs the macOS menu bar once Viva's application loop and
// window exist. A failure is logged and leaves the in-window UI untouched.
func (w *Window) enableMenuBar(set func([]app.Menu) error) {
	if set == nil {
		return
	}
	w.setMenuBar = set
	w.menuLanguage = locales.Locale()
	if err := set(macMenuBar(w)); err != nil {
		log.Printf("vivaterm: install menu bar: %v", err)
	}
}

// syncMenuBarLanguage rebuilds the native menu labels after a live language
// change.
func (w *Window) syncMenuBarLanguage() {
	if w.setMenuBar == nil || w.menuLanguage == locales.Locale() {
		return
	}
	w.menuLanguage = locales.Locale()
	if err := w.setMenuBar(macMenuBar(w)); err != nil {
		log.Printf("vivaterm: install menu bar: %v", err)
	}
}
