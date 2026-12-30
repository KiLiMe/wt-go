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

// The find bar's geometry, matching legacy's ui/find.go: a 320 DIP bar inset
// 8 DIPs from the searched pane, stacking a scope/status row under it when the
// pane is narrower than 300 DIPs.
const (
	findWidth       float32 = 320
	findHeight      float32 = 38
	findMargin      float32 = 8
	findNarrow      float32 = 300
	findScopeHeight float32 = 18
)

// prompt is the find bar, which follows the terminal pane in front and asks it
// for text.
type prompt struct {
	kind    string
	query   string
	session *terminal.Session
	bounds  gfx.Rect
	field   gfx.Rect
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
	w.cancelTerminalPointerInteractions()
	w.focusRestore = gfx.ID{}
	if p := w.prompt; p != nil && p.kind == action.Find && p.session != nil {
		p.session.EndSearch()
	}
	w.menu = false
	w.prompt = nil
	w.pal = nil
	w.tabsList = nil
	w.tabMenu = nil
	w.termMenu = nil
	w.focus = 0
}

// syncPromptTarget keeps the find bar bound to the focused terminal pane. It
// ends the search on a pane the focus left, starts the same query on the new
// pane, and closes the bar when the front tab has no terminal (as settings).
func (w *Window) syncPromptTarget() bool {
	p := w.prompt
	if p == nil || p.kind != action.Find {
		return p != nil
	}
	v := w.active()
	if v == nil || v.Session == nil {
		w.dismiss()
		return false
	}
	if p.session != v.Session {
		if p.session != nil {
			p.session.EndSearch()
		}
		p.session = v.Session
		if p.query != "" {
			w.setError(p.session.Find(p.query))
		}
	}
	return true
}

func (w *Window) update(query string) {
	p := w.prompt
	if p == nil {
		return
	}
	p.query = query
	if p.kind == action.Find && p.session != nil {
		w.setError(p.session.Find(query))
	}
	w.inv.Invalidate()
}

func (w *Window) promptText() *app.TextInput {
	return &app.TextInput{Bounds: w.prompt.field, FontSize: 14, OnEvent: func(e app.TextEvent) (app.TextState, error) {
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
		if p.session != nil {
			p.session.NextMatch(e.Modifiers&gfx.ModifierShift != 0)
		}
	}
}

// focusedPaneRoom returns the room of the focused pane within the window, or
// the whole room when no split geometry exists yet.
func (w *Window) focusedPaneRoom() gfx.Rect {
	whole := gfx.Rect{X: w.room.X, Y: w.room.Y, Width: w.room.W, Height: w.room.H}
	tab, ok := w.tabs.Front()
	if !ok || w.isSettingsTab(tab) || tab.Focus == nil {
		return whole
	}
	for _, place := range tab.Layout(w.room).Panes {
		if place.Node == tab.Focus {
			return rectangle(place.Rect)
		}
	}
	return whole
}

// promptStatus is legacy's status wording: empty for no query, "No matches"
// while none are found (including while still searching), "{count} found" when
// matches exist but none is picked yet, else "{index} of {total}".
func promptStatus(query string, selected, total int, searching bool) string {
	if query == "" {
		return ""
	}
	if total == 0 {
		return locales.FindNone()
	}
	if selected == 0 {
		return locales.FindCount(total)
	}
	return locales.FindPosition(selected, total)
}

func (w *Window) drawPrompt(c *gfx.Canvas, size gfx.Size) {
	p := w.prompt
	if p == nil || p.kind != action.Find || p.session == nil {
		return
	}
	room := w.focusedPaneRoom()
	wide := room.Width >= findNarrow
	width := min(findWidth, max(room.Width-2*findMargin, 0))
	x, y := room.X+findMargin, room.Y+findMargin
	if wide {
		if right := room.X + room.Width - width - findMargin; right >= room.X {
			x = right
		}
	}
	height := findHeight
	if !wide {
		height += findScopeHeight
	}
	p.bounds = gfx.Rect{X: x, Y: y, Width: width, Height: height}
	t := w.chrome()
	c.PushLayer(layOverlay)
	defer c.PopLayer()
	c.Rounded(p.bounds, 8, t.card)
	c.RoundedBorder(p.bounds, 8, 1, t.border, t.card)

	// The top row: field, (wide) status, previous, next, close.
	row := gfx.Rect{X: p.bounds.X, Y: p.bounds.Y, Width: p.bounds.Width, Height: findHeight}
	const btn, gap, pad, statusW = float32(28), float32(6), float32(8), float32(90)
	closeRect := gfx.Rect{X: row.X + row.Width - pad - btn, Y: row.Y + (findHeight-btn)/2, Width: btn, Height: btn}
	nextRect := gfx.Rect{X: closeRect.X - gap - btn, Y: closeRect.Y, Width: btn, Height: btn}
	prevRect := gfx.Rect{X: nextRect.X - gap - btn, Y: closeRect.Y, Width: btn, Height: btn}
	text := p.query + "│"
	if p.query == "" {
		text = locales.Find()
	}
	field := gfx.Rect{X: row.X + pad, Y: row.Y, Width: prevRect.X - gap - (row.X + pad), Height: findHeight}
	n, total, busy := p.session.Matches()
	if busy {
		c.RequestFrame()
	}
	status := promptStatus(p.query, n, total, busy)
	statusRect := gfx.Rect{}
	if wide {
		statusRect = gfx.Rect{X: field.X + field.Width + gap, Y: row.Y, Width: statusW, Height: findHeight}
		field.Width -= statusW + gap
	}
	p.field = field
	c.Clip(field)
	c.Label(text, field, gfx.TextStyle{Size: 14, Color: t.text})
	c.Unclip()
	if wide && status != "" {
		c.HitWithOptions(controlID(10), statusRect, status, gfx.HitOptions{Role: gfx.RoleStatus, SkipFocus: true})
		c.LabelCenter(status, statusRect, gfx.TextStyle{Size: 11, Color: t.muted})
	}
	prevLabel, nextLabel := locales.FindPrevious(), locales.FindNext()
	if button(c, t, controlID(2), prevRect, prevLabel, "↑") {
		p.session.NextMatch(true)
		c.RequestFrame()
	}
	if button(c, t, controlID(3), nextRect, nextLabel, "↓") {
		p.session.NextMatch(false)
		c.RequestFrame()
	}
	if button(c, t, controlID(1), closeRect, locales.Close(), "×") {
		w.dismiss()
		c.RequestFrame()
		return
	}
	if wide {
		return
	}
	// Narrow panes name the pane they search and show the status under the
	// field, as legacy does when the row has no room for both.
	scope := gfx.Rect{X: p.bounds.X, Y: row.Y + findHeight, Width: p.bounds.Width, Height: findScopeHeight}
	title := strings.TrimSpace(p.session.Title())
	if title == "" {
		title = locales.Pane()
	}
	left := gfx.Rect{X: scope.X + pad, Y: scope.Y, Width: max(scope.Width-2*pad, 0), Height: scope.Height}
	scopeText := locales.FindInPane(title)
	scopeRect := left
	if status != "" {
		statusW := float32(110)
		scopeRect.Width = max(left.Width-statusW-gap, 0)
		statusRect = gfx.Rect{X: left.X + left.Width - statusW, Y: left.Y, Width: statusW, Height: left.Height}
		c.HitWithOptions(controlID(12), statusRect, status, gfx.HitOptions{Role: gfx.RoleStatus, SkipFocus: true})
		c.LabelCenter(status, statusRect, gfx.TextStyle{Size: 11, Color: t.muted})
	}
	c.HitWithOptions(controlID(11), scopeRect, scopeText, gfx.HitOptions{Role: gfx.RoleStatus, SkipFocus: true})
	c.LabelOrEllipsis(scopeText, scopeRect, gfx.TextStyle{Size: 11, Color: t.muted})
}
