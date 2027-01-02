package desktop

import (
	"time"

	"github.com/vivaui/viva/gfx"

	"vivaterm/internal/icons"
	"vivaterm/internal/layout"
	"vivaterm/internal/pane"
	"vivaterm/internal/terminal"
	"vivaterm/internal/termview"
	"vivaterm/locales"
)

const stripHeight = 38

var widgetIDs gfx.Tree
var controls = widgetIDs.Feature("desktop.controls")

func controlID(index int) gfx.ID { return controls.At(index) }

func terminalID(id pane.ID) gfx.ID { return gfx.Item(int(id) * 4) }

func rectangle(r layout.Rect) gfx.Rect { return gfx.Rect{X: r.X, Y: r.Y, Width: r.W, Height: r.H} }

var glyphs = map[string]gfx.Icon{"+": icons.AddLine, "×": icons.CloseLine, "⚙": icons.Settings3Line, "↑": icons.ArrowUpSLine, "↓": icons.ArrowDownSLine, "‹": icons.ArrowLeftSLine, "›": icons.ArrowRightSLine}

// buttonIconRect keeps a button's icon inside its hit rectangle, shrinking it
// for the compact find bar's close button on very narrow panes.
func buttonIconRect(b gfx.Rect) (gfx.Rect, bool) {
	size := min(float32(16), min(b.Width, b.Height))
	if size <= 0 {
		return gfx.Rect{}, false
	}
	return gfx.Rect{X: b.X + (b.Width-size)/2, Y: b.Y + (b.Height-size)/2, Width: size, Height: size}, true
}

func button(c *gfx.Canvas, t chrome, id gfx.ID, b gfx.Rect, label, glyph string) bool {
	c.HitWithOptions(id, b, label, gfx.HitOptions{Role: gfx.RoleButton, SkipFocus: true})
	if c.Hovered() == id {
		c.Rounded(b, 5, t.hover)
	}
	ink := t.text
	if icon, ok := glyphs[glyph]; ok {
		if r, ok := buttonIconRect(b); ok {
			c.DrawIcon(icon, r, ink)
		}
	} else {
		c.LabelCenter(glyph, b, gfx.TextStyle{Size: 14, Color: ink})
	}
	return c.Clicked(id)
}

func (w *Window) paint(c *gfx.Canvas, size gfx.Size) {
	w.ensureFonts()
	// Viva delays OnPointer's exit while a press is held, but leaving the
	// window still ends a scrollbar drag; the hover target is already zero.
	if c.Hovered().IsZero() {
		w.cancelScrollbarDrags()
	}
	w.syncModalContext()
	w.syncTitle()
	w.lastFocused = c.Focused()
	if !w.lastFocused.IsZero() && !w.isTerminalTarget(w.lastFocused) {
		w.clearPreedit()
	}
	if w.showingSettings() && !w.hasOverlay() && isSettingsControlID(w.lastFocused) {
		w.lastSettingsFocus = w.lastFocused
	}
	if t := w.settings.Theme; t == "" || t == "system" {
		// Follow the desktop's light or dark look while the appearance changes
		// under the window.
		w.ui = resolveChrome(w.settings, w.colors).withOpacity(w.effectiveOpacity())
	}
	if w.showFrames {
		w.meter.tick(time.Now())
		c.RequestFrame()
	}
	for i, t := range w.tabs.Tabs {
		if i != w.tabs.Active || w.isSettingsTab(t) || w.hasOverlay() {
			for _, v := range w.views.All(t) {
				v.Session.Drain()
			}
		}
	}
	w.strip(c, size.Width)
	if w.tabStrip.reveal > 0 {
		w.tabStrip.reveal--
	}
	w.room = layout.Rect{Y: stripHeight, W: size.Width, H: max(0, size.Height-stripHeight)}
	if tab, ok := w.tabs.Front(); ok && w.isSettingsTab(tab) && w.prefs != nil {
		w.drawPreferences(c, size)
	} else if ok && tab.Focus != nil {
		w.panes(c, tab)
	} else {
		w.focus = 0
		room := rectangle(w.room)
		if room.Height > 0 {
			c.Fill(room, w.chrome().background)
		}
		if button(c, w.chrome(), gfx.Item(2), gfx.Rect{X: size.Width/2 - 80, Y: size.Height/2 - 18, Width: 160, Height: 36}, locales.NewTab(), locales.NewTab()) {
			w.setError(w.openTab(w.defaultProfile))
			c.RequestFrame()
		}
	}
	if w.menu {
		w.profileMenu(c, size)
	}
	// panes() may move focus on a press in this paint; sync after it so the bar
	// never draws one frame with the old pane's session over the new pane.
	if w.prompt != nil && w.syncPromptTarget() {
		w.drawPrompt(c, size)
	}
	if w.winMenu != nil {
		w.drawWindowMenu(c, size)
	}
	if w.tabMenu != nil {
		w.drawTabMenu(c, size)
	}
	if w.termMenu != nil {
		w.drawTerminalMenu(c, size)
	}
	w.presentClipboardPrompt()
	if w.pal != nil {
		w.drawPalette(c, size)
	}
	if w.tabsList != nil {
		w.drawTabsList(c, size)
	}
	if w.about != nil {
		w.drawAbout(c, size)
	}
	if w.renaming != nil {
		w.drawRename(c, size)
	}
	if w.question != nil {
		w.drawQuestion(c, size)
	}
	if !w.focusRestore.IsZero() && !w.hasOverlay() {
		if w.showingSettings() && isSettingsControlID(w.focusRestore) {
			c.RequestFocusOnce(w.focusRestore)
		}
		w.focusRestore = gfx.ID{}
	}
	w.drawFrames(c, size)
	if w.err != nil {
		c.PushLayer(layError)
		defer c.PopLayer()
		b := gfx.Rect{Y: size.Height - 28, Height: 28, Width: size.Width}
		c.Fill(b, w.fade(gfx.RGB24(0x662e32)))
		c.LabelOrEllipsis(w.err.Error(), b, gfx.TextStyle{Size: 13, Color: w.fade(gfx.RGB24(0xffffff))})
	}
}

// terminalPointer handles the mouse in a terminal pane: right-click actions,
// copy-on-select, and then the session's own pointer handling.
func (w *Window) terminalPointer(v *termview.View, e gfx.PointerEvent) bool {
	// The menu policy owns both ends of a secondary click: opening the menu on
	// press and swallowing the release, so a program tracking the mouse never
	// receives a right-click it would act on.
	if v.RightClick == "menu" && e.Button == gfx.PointerButtonSecondary &&
		(e.Kind == gfx.PointerDown || e.Kind == gfx.PointerUp) {
		if e.Kind == gfx.PointerDown {
			w.openTerminalMenu(v, e.X, e.Y)
		}
		return false
	}
	if e.Kind == gfx.PointerDown && e.Button == gfx.PointerButtonSecondary {
		handled := true
		priority := v.RightClickPriority
		switch v.RightClick {
		case "nothing":
		case "copy":
			if priority || !v.Session.MouseTracking() || e.Modifiers&gfx.ModifierShift != 0 {
				w.copySelection(v)
			} else {
				handled = false
			}
		case "paste":
			if priority || !v.Session.MouseTracking() || e.Modifiers&gfx.ModifierShift != 0 {
				w.pasteClipboard(v)
			} else {
				handled = false
			}
		default: // copyOrPaste
			if priority || !v.Session.MouseTracking() || e.Modifiers&gfx.ModifierShift != 0 {
				if v.SelectionText() != "" {
					w.copySelection(v)
				} else {
					w.pasteClipboard(v)
				}
			} else {
				handled = false
			}
		}
		if handled {
			return false
		}
	}
	if v.Pointer(e) {
		return true
	}
	if e.Kind == gfx.PointerUp && e.Button == gfx.PointerButtonPrimary && w.settings.CopyOnSelect {
		if text := v.SelectionText(); text != "" {
			_ = w.setClipboardText(text)
		}
	}
	return false
}

func (w *Window) copySelection(v *termview.View) {
	if text := v.SelectionText(); text != "" {
		_ = w.setClipboardText(text)
	}
}

func (w *Window) pasteClipboard(v *termview.View) {
	w.pasteCurrentClipboard(v.Session)
}

// pasteCurrentClipboard reads the clipboard asynchronously at the moment of
// the paste, so a menu opened earlier does not paste a stale snapshot. A
// newer paste for the same session supersedes an earlier pending read, and
// closing the tab or window cancels the pending work.
func (w *Window) pasteCurrentClipboard(s *terminal.Session) {
	if s == nil || !w.hasSession(s) {
		return
	}
	// Right-click focuses the pane before its action, so the target must be
	// the active terminal when the paste starts. Context switches cancel the
	// pending token as well; checking again on completion keeps a late result
	// from pasting into a background tab or pane.
	if v := w.active(); v == nil || v.Session != s {
		return
	}
	token := w.beginPaste(s)
	w.readClipboardAsyncDrop(func(text string, err error) {
		if !w.takePaste(s, token) {
			return
		}
		if err != nil || text == "" || !w.hasSession(s) {
			return
		}
		if v := w.active(); v == nil || v.Session != s {
			return
		}
		w.pasteText(s, text)
	}, func() {
		w.dropPaste(s, token)
	})
}

func (w *Window) pasteText(s *terminal.Session, text string) {
	if s == nil || text == "" {
		return
	}
	if w.guardPaste(s, text) {
		return
	}
	w.setError(s.Text(text, true))
}

func (w *Window) panes(c *gfx.Canvas, t *pane.Tab) {
	geometry := t.Layout(w.room)
	for i, d := range geometry.Divides {
		id := gfx.Item(4*i + 3)
		cursor := gfx.PointerCursorResizeHorizontal
		if d.Dir == layout.Stacked {
			cursor = gfx.PointerCursorResizeVertical
		}
		line := rectangle(d.Line)
		c.HitWithOptions(id, line, "Resize", gfx.HitOptions{Cursor: cursor, SkipFocus: true})
		fill := w.chrome().background
		if c.Hovered() == id || c.Pressed() == id {
			fill = w.fade(gfx.RGB24(0x75c5fa))
		}
		c.Fill(line, fill)
		if e, ok := c.PointerOn(id); ok {
			pos := e.X
			if d.Dir == layout.Stacked {
				pos = e.Y
			}
			if e.Kind == gfx.PointerDown {
				w.drag = pos
			} else if e.Kind == gfx.PointerMove && e.Captured {
				t.Resize(d, pos-w.drag)
				w.drag = pos
				c.RequestFrame()
			}
		}
	}
	for _, place := range geometry.Panes {
		n := place.Node
		v := w.views.Get(n.ID)
		id := terminalID(n.ID)
		r := rectangle(place.Rect)
		c.HitWithOptions(id, r, "Terminal", gfx.HitOptions{Role: gfx.RoleTerminal, Cursor: v.Cursor()})
		if e, ok := c.PointerOn(id); ok {
			if e.Kind == gfx.PointerDown {
				w.focusPane(t, n)
			}
			if w.terminalPointer(v, e) {
				c.Consume()
			}
			c.RequestFrame()
		}
		if c.Clicked(id) || c.Pressed() == id {
			w.focusPane(t, n)
		}
		v.Paint(c, r, n == t.Focus && !w.menu && !w.hasOverlay())
	}
	if w.focus != t.Focus.ID {
		w.focus = t.Focus.ID
		c.RequestFocus(terminalID(w.focus))
		c.RequestFrame()
	}
}
