package desktop

import (
	"runtime"

	"github.com/vivaui/viva/gfx"

	"vivaterm/internal/termview"
)

// terminalShortcut is a built-in key of the terminal, as mygo's terminal
// DefaultKeybinds once had. They are not user actions and do not appear in the
// action catalog or the keybindings settings page.
type terminalShortcut uint8

const (
	terminalShortcutNone terminalShortcut = iota
	terminalShortcutCopy
	terminalShortcutPaste
	terminalShortcutSelectAll
	terminalShortcutClear
	terminalShortcutScrollPageUp
	terminalShortcutScrollPageDown
	terminalShortcutScrollTop
	terminalShortcutScrollBottom
	terminalShortcutZoomIn
	terminalShortcutZoomOut
	terminalShortcutZoomReset
)

// terminalShortcutFor maps a normalized key chord to the terminal action it
// runs on goos. Ctrl+Shift+C remains in termview.View.Key, where it predates
// this layer and is also used by the standalone view tests.
func terminalShortcutFor(goos, chord string) terminalShortcut {
	switch chord {
	case "ctrl+insert":
		return terminalShortcutCopy
	case "ctrl+shift+v", "shift+insert":
		return terminalShortcutPaste
	case "ctrl+shift+a":
		return terminalShortcutSelectAll
	case "ctrl+shift+k":
		return terminalShortcutClear
	case "shift+pageup":
		return terminalShortcutScrollPageUp
	case "shift+pagedown":
		return terminalShortcutScrollPageDown
	}
	switch goos {
	case "darwin":
		switch chord {
		case "super+c":
			return terminalShortcutCopy
		case "super+v":
			return terminalShortcutPaste
		case "super+a":
			return terminalShortcutSelectAll
		case "super+k":
			return terminalShortcutClear
		case "super+pageup":
			return terminalShortcutScrollPageUp
		case "super+pagedown":
			return terminalShortcutScrollPageDown
		case "super+home":
			return terminalShortcutScrollTop
		case "super+end":
			return terminalShortcutScrollBottom
		case "super+equal", "shift+super+equal", "super+shift+equal":
			return terminalShortcutZoomIn
		case "super+minus":
			return terminalShortcutZoomOut
		case "super+0":
			return terminalShortcutZoomReset
		}
	case "windows":
		switch chord {
		case "ctrl+shift+pageup":
			return terminalShortcutScrollPageUp
		case "ctrl+shift+pagedown":
			return terminalShortcutScrollPageDown
		case "ctrl+shift+home":
			return terminalShortcutScrollTop
		case "ctrl+shift+end":
			return terminalShortcutScrollBottom
		case "ctrl+equal", "ctrl+shift+equal":
			return terminalShortcutZoomIn
		case "ctrl+minus":
			return terminalShortcutZoomOut
		case "ctrl+0":
			return terminalShortcutZoomReset
		}
	default:
		switch chord {
		case "shift+home":
			return terminalShortcutScrollTop
		case "shift+end":
			return terminalShortcutScrollBottom
		case "ctrl+equal", "ctrl+shift+equal":
			return terminalShortcutZoomIn
		case "ctrl+minus":
			return terminalShortcutZoomOut
		case "ctrl+0":
			return terminalShortcutZoomReset
		}
	}
	return terminalShortcutNone
}

// selectAllTerminal selects the session's scrollback and copies it when the
// view copies on select, as the select-all shortcut and menu both do.
func (w *Window) selectAllTerminal(v *termview.View) {
	if v == nil || v.Session == nil {
		return
	}
	if text := v.Session.SelectAll(); text != "" && v.CopyOnSelect {
		_ = w.setClipboardText(text)
	}
	w.inv.Invalidate()
}

// terminalKey handles the terminal's built-in shortcuts for the active pane.
// Callers only reach it outside modals, overlays, settings, find bars and the
// right-click menus, after the user's window keybindings had their say.
func (w *Window) terminalKey(e gfx.KeyEvent) (gfx.EventResult, bool) {
	if e.Release {
		return gfx.EventResult{}, false
	}
	v := w.active()
	if v == nil || v.Session == nil {
		return gfx.EventResult{}, false
	}
	chord, ok := chord(e)
	if !ok {
		return gfx.EventResult{}, false
	}
	action := terminalShortcutFor(runtime.GOOS, chord)
	if action == terminalShortcutNone {
		return gfx.EventResult{}, false
	}
	s := v.Session
	switch action {
	case terminalShortcutCopy:
		w.copySelection(v)
		return gfx.EventResult{Handled: true}, true
	case terminalShortcutPaste:
		w.pasteClipboard(v)
		return gfx.EventResult{Handled: true, Repaint: true}, true
	case terminalShortcutSelectAll:
		w.selectAllTerminal(v)
		return gfx.EventResult{Handled: true, Repaint: true}, true
	case terminalShortcutClear:
		if !s.ClearScreen() {
			return gfx.EventResult{}, false
		}
		return gfx.EventResult{Handled: true, Repaint: true}, true
	case terminalShortcutScrollPageUp:
		if !s.ScrollPage(-1) {
			return gfx.EventResult{}, false
		}
		return gfx.EventResult{Handled: true, Repaint: true}, true
	case terminalShortcutScrollPageDown:
		if !s.ScrollPage(1) {
			return gfx.EventResult{}, false
		}
		return gfx.EventResult{Handled: true, Repaint: true}, true
	case terminalShortcutScrollTop:
		if !s.ScrollToTop() {
			return gfx.EventResult{}, false
		}
		return gfx.EventResult{Handled: true, Repaint: true}, true
	case terminalShortcutScrollBottom:
		if !s.ScrollToBottom() {
			return gfx.EventResult{}, false
		}
		return gfx.EventResult{Handled: true, Repaint: true}, true
	case terminalShortcutZoomIn:
		v.ZoomFont(1)
		return gfx.EventResult{Handled: true, Repaint: true}, true
	case terminalShortcutZoomOut:
		v.ZoomFont(-1)
		return gfx.EventResult{Handled: true, Repaint: true}, true
	case terminalShortcutZoomReset:
		v.ResetFontZoom()
		return gfx.EventResult{Handled: true, Repaint: true}, true
	}
	return gfx.EventResult{}, false
}
