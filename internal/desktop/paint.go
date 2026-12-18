package desktop

import (
	"github.com/vivaui/viva/gfx"

	"wtgo/internal/icons"
	"wtgo/internal/layout"
	"wtgo/internal/pane"
	"wtgo/locales"
)

const stripHeight = 38

var widgetIDs gfx.Tree
var controls = widgetIDs.Feature("desktop.controls")

func controlID(index int) gfx.ID { return controls.At(index) }

func terminalID(id pane.ID) gfx.ID { return gfx.Item(int(id) * 4) }

func rectangle(r layout.Rect) gfx.Rect { return gfx.Rect{X: r.X, Y: r.Y, Width: r.W, Height: r.H} }

var glyphs = map[string]gfx.Icon{"+": icons.AddLine, "×": icons.CloseLine, "⚙": icons.Settings3Line, "↑": icons.ArrowUpSLine, "↓": icons.ArrowDownSLine, "‹": icons.ArrowLeftSLine, "›": icons.ArrowRightSLine}

func button(c *gfx.Canvas, id gfx.ID, b gfx.Rect, label, glyph string) bool {
	c.HitWithOptions(id, b, label, gfx.HitOptions{Role: gfx.RoleButton, SkipFocus: true})
	if c.Hovered() == id {
		c.Rounded(b, 5, gfx.RGB24(0x454953))
	}
	ink := gfx.RGB24(0xe1e4eb)
	if icon, ok := glyphs[glyph]; ok {
		c.DrawIcon(icon, gfx.Rect{X: b.X + (b.Width-16)/2, Y: b.Y + (b.Height-16)/2, Width: 16, Height: 16}, ink)
	} else {
		c.LabelCenter(glyph, b, gfx.TextStyle{Size: 14, Color: ink})
	}
	return c.Clicked(id)
}

func (w *Window) strip(c *gfx.Canvas, width float32) {
	const addWidth = 76
	if button(c, controlID(300), gfx.Rect{X: width - 36, Y: 4, Width: 31, Height: 31}, locales.Settings(), "⚙") {
		w.preferences()
		c.RequestFrame()
	}
	available := width - addWidth
	count := max(1, min(len(w.tabs.Tabs), int(available/100)))
	start := max(0, w.tabs.Active-count+1)
	tw := min(float32(210), available/float32(count))
	x := float32(0)
	for i := start; i < min(len(w.tabs.Tabs), start+count); i++ {
		tab := w.tabs.Tabs[i]
		first := tab.First().ID
		id := gfx.Item(int(first)*4 + 1)
		name := tab.ProfileName
		v := w.views.Get(first)
		if w.settings.TitleFromActiveTerminal {
			v = w.views.Get(tab.Focus.ID)
		}
		if t := v.Session.Title(); t != "" {
			name = t
		}
		if name == "" {
			name = "Terminal"
		}
		if v.Session.Ended() {
			name += " · " + locales.TabExited()
		}
		b := gfx.Rect{X: x + 3, Y: 4, Width: tw - 5, Height: 31}
		bg := gfx.RGB24(0x262932)
		if i == w.tabs.Active {
			bg = gfx.RGB24(0x373c48)
		} else if c.Hovered() == id {
			bg = gfx.RGB24(0x30343d)
		}
		c.Rounded(b, 6, bg)
		if i == w.tabs.Active {
			c.Fill(gfx.Rect{X: x + 12, Y: 33, Width: tw - 24, Height: 2}, gfx.RGB24(0x75c5fa))
		}
		b.Width -= 29
		c.HitWithOptions(id, b, name, gfx.HitOptions{Role: gfx.RoleButton, SkipFocus: true})
		if c.Clicked(id) {
			w.tabs.Active = i
			c.RequestFrame()
		}
		b.X += 10
		b.Width -= 12
		c.Clip(b)
		c.Label(name, b, gfx.TextStyle{Size: 13, Color: gfx.RGB24(0xe6e8ed)})
		c.Unclip()
		if button(c, gfx.Item(int(first)*4+2), gfx.Rect{X: x + tw - 31, Y: 7, Width: 25, Height: 25}, locales.CloseTab(), "×") {
			w.requestTab(i)
			c.RequestFrame()
			return
		}
		x += tw
	}
	if button(c, gfx.Item(1), gfx.Rect{X: x + 3, Y: 4, Width: 31, Height: 31}, locales.NewTab(), "+") {
		w.err = w.openTab(w.defaultProfile)
		c.RequestFrame()
	}
}

func (w *Window) paint(c *gfx.Canvas, size gfx.Size) {
	c.Fill(gfx.Rect{Width: size.Width, Height: size.Height}, gfx.RGB24(0x20232b))
	for i, t := range w.tabs.Tabs {
		if i != w.tabs.Active {
			for _, v := range w.views.All(t) {
				v.Session.Drain()
			}
		}
	}
	w.strip(c, size.Width)
	w.room = layout.Rect{Y: stripHeight, W: size.Width, H: max(0, size.Height-stripHeight)}
	if tab, ok := w.tabs.Front(); ok {
		w.panes(c, tab)
	} else {
		w.focus = 0
		if button(c, gfx.Item(2), gfx.Rect{X: size.Width/2 - 80, Y: size.Height/2 - 18, Width: 160, Height: 36}, locales.NewTab(), locales.NewTab()) {
			w.err = w.openTab(w.defaultProfile)
			c.RequestFrame()
		}
	}
	if w.prompt != nil {
		if w.active() == nil || w.active().Session != w.prompt.session {
			w.dismiss()
		} else {
			w.drawPrompt(c, size)
		}
	}
	if w.prefs != nil {
		w.drawPreferences(c, size)
	}
	if w.question != nil {
		w.drawQuestion(c, size)
	}
	if w.err != nil {
		b := gfx.Rect{Y: size.Height - 28, Height: 28, Width: size.Width}
		c.Fill(b, gfx.RGB24(0x662e32))
		c.Label(w.err.Error(), b, gfx.TextStyle{Size: 13, Color: gfx.RGB24(0xffffff)})
	}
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
		c.HitWithOptions(id, r, "Terminal", gfx.HitOptions{Role: gfx.RoleTerminal})
		if e, ok := c.PointerOn(id); ok {
			v.Pointer(e)
			c.RequestFrame()
		}
		if c.Clicked(id) || c.Pressed() == id {
			t.Focus = n
		}
		c.Fill(r, gfx.RGB24(v.Background))
		pad := w.settings.Padding
		r.X += pad.X
		r.Y += pad.Y
		r.Width -= 2 * pad.X
		r.Height -= 2 * pad.Y
		v.Paint(c, r, n == t.Focus)
		if n == t.Focus && len(geometry.Panes) > 1 {
			c.Fill(gfx.Rect{X: place.Rect.X, Y: place.Rect.Y, Width: place.Rect.W, Height: 2}, gfx.RGB24(0x75c5fa))
		}
	}
	if w.focus != t.Focus.ID {
		w.focus = t.Focus.ID
		c.RequestFocus(terminalID(w.focus))
		c.RequestFrame()
	}
}
