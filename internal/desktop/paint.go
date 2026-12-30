package desktop

import (
	"time"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"

	"wtgo/internal/icons"
	"wtgo/internal/layout"
	"wtgo/internal/pane"
	"wtgo/internal/termview"
	"wtgo/locales"
)

const stripHeight = 38

var widgetIDs gfx.Tree
var controls = widgetIDs.Feature("desktop.controls")

func controlID(index int) gfx.ID { return controls.At(index) }

func terminalID(id pane.ID) gfx.ID { return gfx.Item(int(id) * 4) }

func rectangle(r layout.Rect) gfx.Rect { return gfx.Rect{X: r.X, Y: r.Y, Width: r.W, Height: r.H} }

var glyphs = map[string]gfx.Icon{"+": icons.AddLine, "×": icons.CloseLine, "⚙": icons.Settings3Line, "↑": icons.ArrowUpSLine, "↓": icons.ArrowDownSLine, "‹": icons.ArrowLeftSLine, "›": icons.ArrowRightSLine}

func button(c *gfx.Canvas, t chrome, id gfx.ID, b gfx.Rect, label, glyph string) bool {
	c.HitWithOptions(id, b, label, gfx.HitOptions{Role: gfx.RoleButton, SkipFocus: true})
	if c.Hovered() == id {
		c.Rounded(b, 5, t.hover)
	}
	ink := t.text
	if icon, ok := glyphs[glyph]; ok {
		c.DrawIcon(icon, gfx.Rect{X: b.X + (b.Width-16)/2, Y: b.Y + (b.Height-16)/2, Width: 16, Height: 16}, ink)
	} else {
		c.LabelCenter(glyph, b, gfx.TextStyle{Size: 14, Color: ink})
	}
	return c.Clicked(id)
}

func (w *Window) paint(c *gfx.Canvas, size gfx.Size) {
	w.syncTitle()
	if t := w.settings.Theme; t == "" || t == "system" {
		// Follow the desktop's light or dark look while the appearance changes
		// under the window.
		w.ui = resolveChrome(w.settings, w.colors).withOpacity(w.opacity(w.settings.BackgroundOpacity))
	}
	if w.showFrames {
		w.meter.tick(time.Now())
		c.RequestFrame()
	}
	c.Fill(gfx.Rect{Width: size.Width, Height: size.Height}, w.chrome().background)
	for i, t := range w.tabs.Tabs {
		if i != w.tabs.Active || w.prefs != nil || w.hasOverlay() {
			for _, v := range w.views.All(t) {
				v.Session.Drain()
			}
		}
	}
	w.strip(c, size.Width)
	w.room = layout.Rect{Y: stripHeight, W: size.Width, H: max(0, size.Height-stripHeight)}
	if tab, ok := w.tabs.Front(); w.prefs != nil {
		w.drawPreferences(c, size)
	} else if ok {
		w.panes(c, tab)
	} else {
		w.focus = 0
		if button(c, w.chrome(), gfx.Item(2), gfx.Rect{X: size.Width/2 - 80, Y: size.Height/2 - 18, Width: 160, Height: 36}, locales.NewTab(), locales.NewTab()) {
			w.err = w.openTab(w.defaultProfile)
			c.RequestFrame()
		}
	}
	if w.menu {
		w.profileMenu(c, size)
	}
	if w.prompt != nil {
		if w.active() == nil || w.active().Session != w.prompt.session {
			w.dismiss()
		} else {
			w.drawPrompt(c, size)
		}
	}
	if w.tabMenu != nil {
		w.drawTabMenu(c, size)
	}
	if w.pal != nil {
		w.drawPalette(c, size)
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
	w.drawFrames(c, size)
	if w.err != nil {
		c.PushLayer(layError)
		defer c.PopLayer()
		b := gfx.Rect{Y: size.Height - 28, Height: 28, Width: size.Width}
		c.Fill(b, gfx.RGB24(0x662e32))
		c.LabelOrEllipsis(w.err.Error(), b, gfx.TextStyle{Size: 13, Color: gfx.RGB24(0xffffff)})
	}
}

// terminalPointer handles the mouse in a terminal pane: right-click actions,
// copy-on-select, and then the session's own pointer handling.
func (w *Window) terminalPointer(v *termview.View, e gfx.PointerEvent) {
	if e.Kind == gfx.PointerDown && e.Button == gfx.PointerButtonSecondary {
		handled := true
		switch w.settings.RightClick {
		case "nothing":
		case "copy":
			if w.settings.RightClickCopyPastePriority || !v.Session.MouseTracking() || e.Modifiers&gfx.ModifierShift != 0 {
				w.copySelection(v)
			} else {
				handled = false
			}
		case "paste":
			if w.settings.RightClickCopyPastePriority || !v.Session.MouseTracking() || e.Modifiers&gfx.ModifierShift != 0 {
				w.pasteClipboard(v)
			} else {
				handled = false
			}
		case "menu":
			handled = false
		default: // copyOrPaste
			if w.settings.RightClickCopyPastePriority || !v.Session.MouseTracking() || e.Modifiers&gfx.ModifierShift != 0 {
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
			return
		}
	}
	v.Pointer(e)
	if e.Kind == gfx.PointerUp && e.Button == gfx.PointerButtonPrimary && w.settings.CopyOnSelect {
		if text := v.SelectionText(); text != "" {
			_ = app.SetClipboardText(text)
		}
	}
}

func (w *Window) copySelection(v *termview.View) {
	if text := v.SelectionText(); text != "" {
		_ = app.SetClipboardText(text)
	}
}

func (w *Window) pasteClipboard(v *termview.View) {
	text, err := app.ClipboardText()
	if err != nil || text == "" {
		return
	}
	if w.guardPaste(v.Session, text) {
		return
	}
	w.err = v.Session.Text(text, true)
}

func (w *Window) panes(c *gfx.Canvas, t *pane.Tab) {
	geometry := t.Layout(w.room)
	for i, d := range geometry.Divides {
		id := gfx.Item(4*i + 3)
		cursor := gfx.PointerCursorResizeHorizontal
		if d.Dir == layout.Stacked {
			cursor = gfx.PointerCursorResizeVertical
		}
		c.HitWithOptions(id, rectangle(d.Line), "Resize", gfx.HitOptions{Cursor: cursor, SkipFocus: true})
		if c.Hovered() == id || c.Pressed() == id {
			c.Fill(rectangle(d.Line), gfx.RGB24(0x75c5fa))
		}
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
				t.Focus = n
			}
			w.terminalPointer(v, e)
			c.RequestFrame()
		}
		if c.Clicked(id) || c.Pressed() == id {
			t.Focus = n
		}
		v.Paint(c, r, n == t.Focus && w.prefs == nil && !w.menu && !w.hasOverlay())
	}
	if w.focus != t.Focus.ID {
		w.focus = t.Focus.ID
		c.RequestFocus(terminalID(w.focus))
		c.RequestFrame()
	}
}
