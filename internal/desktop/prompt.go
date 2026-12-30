package desktop

import (
	"strings"
	"unicode/utf8"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"

	"wtgo/internal/action"
	"wtgo/internal/terminal"
	"wtgo/locales"
)

// prompt is the find bar, which asks the terminal in front for text.
type prompt struct {
	kind    string
	query   string
	session *terminal.Session
	bounds  gfx.Rect
}

func (w *Window) openFind() {
	v := w.active()
	if v == nil {
		return
	}
	w.dismiss()
	w.closeExclusive()
	w.prompt = &prompt{kind: action.Find, session: v.Session}
}

// dismiss closes the transient overlays: the find bar (clearing its
// highlight), the profile menu, the palette and the tab menu.
func (w *Window) dismiss() {
	w.cancelTabDrag()
	w.focusRestore = gfx.ID{}
	if p := w.prompt; p != nil && p.kind == action.Find {
		p.session.Find("")
	}
	w.menu = false
	w.prompt = nil
	w.pal = nil
	w.tabsList = nil
	w.tabMenu = nil
	w.termMenu = nil
	w.focus = 0
}

func (w *Window) update(query string) {
	p := w.prompt
	p.query = query
	if p.kind == action.Find {
		w.setError(p.session.Find(query))
	}
	w.inv.Invalidate()
}

func (w *Window) promptText() *app.TextInput {
	return &app.TextInput{Bounds: w.prompt.bounds, FontSize: 14, OnEvent: func(e app.TextEvent) (app.TextState, error) {
		if w.prompt != nil && (e.Kind == app.TextInsert || e.Kind == app.TextPaste) {
			w.update(w.prompt.query + strings.NewReplacer("\n", "", "\r", "").Replace(e.Text))
		}
		return app.TextState{}, nil
	}}
}

func (w *Window) promptKey(e gfx.KeyEvent) {
	p := w.prompt
	switch e.Key {
	case gfx.KeyEscape:
		w.dismiss()
	case gfx.KeyBackspace:
		_, size := utf8.DecodeLastRuneInString(p.query)
		w.update(p.query[:len(p.query)-size])
	case gfx.KeyEnter:
		p.session.NextMatch(e.Modifiers&gfx.ModifierShift != 0)
	}
}

func (w *Window) drawPrompt(c *gfx.Canvas, size gfx.Size) {
	p := w.prompt
	width := min(size.Width-24, float32(490))
	x := (size.Width - width) / 2
	p.bounds = gfx.Rect{X: x, Y: stripHeight + 6, Width: width, Height: 38}
	t := w.chrome()
	c.PushLayer(layOverlay)
	defer c.PopLayer()
	c.Rounded(p.bounds, 6, t.card)
	c.RoundedBorder(p.bounds, 6, 1, t.border, t.card)
	text := p.query + "│"
	if p.query == "" {
		text = locales.Find()
	}
	field := p.bounds
	field.X += 12
	field.Width -= 52
	if p.kind == action.Find {
		field.Width -= 175
	}
	c.Clip(field)
	c.Label(text, field, gfx.TextStyle{Size: 14, Color: t.text})
	c.Unclip()
	if button(c, t, controlID(1), gfx.Rect{X: x + width - 33, Y: p.bounds.Y + 4, Width: 28, Height: 30}, locales.Close(), "×") {
		w.dismiss()
		c.RequestFrame()
		return
	}
	if p.kind == action.Find {
		n, total, busy := p.session.Matches()
		if busy {
			c.RequestFrame()
		}
		status := locales.FindNone()
		if total > 0 {
			status = locales.FindPosition(n, total)
		}
		if p.query != "" {
			c.LabelCenter(status, gfx.Rect{X: x + width - 212, Y: p.bounds.Y, Width: 122, Height: 38}, gfx.TextStyle{Size: 11, Color: t.text})
		}
		for i, glyph := range []string{"↑", "↓"} {
			name := locales.FindPrevious()
			if i == 1 {
				name = locales.FindNext()
			}
			if button(c, t, controlID(2+i), gfx.Rect{X: x + width - 90 + float32(i)*28, Y: p.bounds.Y + 4, Width: 28, Height: 30}, name, glyph) {
				p.session.NextMatch(i == 0)
				c.RequestFrame()
			}
		}
		return
	}
}
