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

type prompt struct {
	kind, query string
	session     *terminal.Session
	bounds      gfx.Rect
	selected    int
}

func (w *Window) openPrompt(kind string) {
	w.dismiss()
	w.prompt = &prompt{kind: kind, session: w.active().Session}
}

func (w *Window) dismiss() {
	if p := w.prompt; p != nil && p.kind == action.Find {
		p.session.Find("")
	}
	w.menu = false
	w.prompt = nil
	w.focus = 0
}

func (w *Window) update(query string) {
	p := w.prompt
	p.query = query
	p.selected = 0
	if p.kind == action.Find {
		w.err = p.session.Find(query)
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

var commands = []string{action.TabNew, action.TabDuplicate, action.TabNext, action.TabPrev, action.PaneSplitRight, action.PaneSplitDown, action.PaneSplitAuto, action.PaneFocusLeft, action.PaneFocusRight, action.PaneFocusUp, action.PaneFocusDown, action.Find, action.Settings, action.PaneClose, action.PaneCloseOthers, action.TabClose}

func (p *prompt) options() []string {
	var result []string
	query := strings.ToLower(p.query)
	for _, id := range commands {
		if strings.Contains(strings.ToLower(action.Title(id)), query) || strings.Contains(id, query) {
			result = append(result, id)
		}
	}
	return result
}

func (w *Window) promptKey(e gfx.KeyEvent) {
	p := w.prompt
	switch e.Key {
	case gfx.KeyEscape:
		w.dismiss()
	case gfx.KeyBackspace:
		_, size := utf8.DecodeLastRuneInString(p.query)
		w.update(p.query[:len(p.query)-size])
	case gfx.KeyEnter, gfx.KeyUp, gfx.KeyDown:
		back := e.Key == gfx.KeyUp || e.Modifiers&gfx.ModifierShift != 0
		if p.kind == action.Find {
			p.session.NextMatch(back)
			return
		}
		list := p.options()
		if len(list) == 0 {
			return
		}
		if e.Key == gfx.KeyEnter {
			id := list[p.selected]
			w.dismiss()
			w.dispatch(id, false)
		} else if back {
			p.selected = (p.selected + len(list) - 1) % len(list)
		} else {
			p.selected = (p.selected + 1) % len(list)
		}
	}
}

func (w *Window) drawPrompt(c *gfx.Canvas, size gfx.Size) {
	p := w.prompt
	width := min(size.Width-24, float32(490))
	x := (size.Width - width) / 2
	p.bounds = gfx.Rect{X: x, Y: stripHeight + 6, Width: width, Height: 38}
	c.PushLayer(1)
	defer c.PopLayer()
	c.Rounded(p.bounds, 6, gfx.RGB24(0x393f4d))
	label := action.Title(p.kind)
	text := p.query + "│"
	if p.query == "" {
		text = label
	}
	field := p.bounds
	field.X += 12
	field.Width -= 52
	if p.kind == action.Find {
		field.Width -= 175
	}
	c.Clip(field)
	c.Label(text, field, gfx.TextStyle{Size: 14, Color: gfx.RGB24(0xffffff)})
	c.Unclip()
	if button(c, controlID(1), gfx.Rect{X: x + width - 33, Y: p.bounds.Y + 4, Width: 28, Height: 30}, locales.Close(), "×") {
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
			c.LabelCenter(status, gfx.Rect{X: x + width - 212, Y: p.bounds.Y, Width: 122, Height: 38}, gfx.TextStyle{Size: 11, Color: gfx.RGB24(0xdde3ee)})
		}
		for i, glyph := range []string{"↑", "↓"} {
			name := locales.FindPrevious()
			if i == 1 {
				name = locales.FindNext()
			}
			if button(c, controlID(2+i), gfx.Rect{X: x + width - 90 + float32(i)*28, Y: p.bounds.Y + 4, Width: 28, Height: 30}, name, glyph) {
				p.session.NextMatch(i == 0)
				c.RequestFrame()
			}
		}
		return
	}
	list := p.options()
	count := max(1, min(8, int((size.Height-p.bounds.Y-44)/32)))
	start := max(0, p.selected-count+1)
	for i := start; i < min(len(list), start+count); i++ {
		r := gfx.Rect{X: x, Y: p.bounds.Y + 40 + float32(i-start)*32, Width: width, Height: 32}
		bg := gfx.RGB24(0x2c303b)
		if i == p.selected {
			bg = gfx.RGB24(0x38597d)
		}
		c.Fill(r, bg)
		id := controlID(10 + i)
		title := action.Title(list[i])
		c.HitWithOptions(id, r, title, gfx.HitOptions{Role: gfx.RoleButton, SkipFocus: true})
		r.X += 12
		c.Label(title, r, gfx.TextStyle{Size: 13, Color: gfx.RGB24(0xffffff)})
		if c.Clicked(id) {
			w.dismiss()
			w.dispatch(list[i], false)
			c.RequestFrame()
			return
		}
	}
}
