package desktop

import (
	"strings"
	"unicode/utf8"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"

	"vivaterm/internal/action"
	"vivaterm/internal/terminal"
	"vivaterm/locales"
)

// The find bar's geometry, matching legacy's ui/find.go: a 320 DIP bar inset
// 8 DIPs from the searched pane, stacking a scope/status row under it when the
// pane is narrower than 300 DIPs. Below findCompactWidth the narrow row cannot
// fit prev/next beside a usable field, so only the field and close button stay;
// very narrow panes drop the side margins and button padding to keep them in
// the pane.
const (
	findWidth        float32 = 320
	findHeight       float32 = 38
	findMargin       float32 = 8
	findNarrow       float32 = 300
	findScopeHeight  float32 = 18
	findCompactWidth float32 = 152
	findVeryNarrow   float32 = 140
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

// findLayout is the find bar's hit/draw geometry for one room. Every rectangle
// is inside bounds and the field, status and buttons never overlap.
type findLayout struct {
	bounds                     gfx.Rect
	field, status              gfx.Rect
	scopeLabel, scopeStatus    gfx.Rect
	prev, next, close          gfx.Rect
	wide, compact, showButtons bool
	showScope, showStatus      bool
}

func layoutFind(room gfx.Rect) findLayout {
	const btn, gapNormal, padNormal, statusW, scopeStatusW = float32(28), float32(6), float32(8), float32(90), float32(110)
	var l findLayout
	narrow := room.Width < findNarrow
	required := findHeight
	if narrow {
		required += findScopeHeight
	}
	// A pane too short for the chosen row layout falls back to the compact
	// one-row form, then the prompt itself shrinks to the pane's height.
	compact := room.Width < findCompactWidth || (room.Height > 0 && room.Height < required)
	if compact {
		pad, margin := padNormal, findMargin
		switch {
		case room.Width < 16:
			pad, margin = 0, 0
		case room.Width < findVeryNarrow:
			pad, margin = 4, 2
		}
		height := findHeight
		if room.Height > 0 && height > room.Height {
			height = room.Height
		}
		width := min(findWidth, max(room.Width-2*margin, 0))
		if width <= 0 {
			width = max(room.Width, 1)
		}
		x := room.X + margin
		if x+width > room.X+room.Width {
			x = room.X + max(room.Width-width, 0)
		}
		y := room.Y + findMargin
		if room.Height > 0 && y+height > room.Y+room.Height {
			y = room.Y + max(room.Height-height, 0)
		}
		l.bounds = gfx.Rect{X: x, Y: y, Width: width, Height: height}
		l.compact = true
		inner := max(width-2*pad, 0)
		gap := gapNormal
		closeW := min(btn, max(float32(16), inner/3))
		if inner < closeW+gap+1 {
			// Reclaim the gap first, then shrink the close hit target so a
			// tiny prompt still has a positive field and clickable close.
			gap = min(gap, max(inner-closeW-1, 0))
			closeW = max(min(closeW, inner-gap-1), 0)
		}
		closeH := min(btn, max(height-8, 0))
		if closeH == 0 && height > 0 {
			closeH = min(btn, height)
		}
		l.close = gfx.Rect{X: x + width - pad - closeW, Y: y + (height-closeH)/2, Width: closeW, Height: closeH}
		fieldRight := l.close.X - gap
		if closeW == 0 {
			fieldRight = x + width - pad
		}
		l.field = gfx.Rect{X: x + pad, Y: y, Width: max(fieldRight-(x+pad), 0), Height: height}
		return l
	}
	width := min(findWidth, max(room.Width-2*findMargin, 0))
	x, y := room.X+findMargin, room.Y+findMargin
	if !narrow {
		if right := room.X + room.Width - width - findMargin; right >= room.X {
			x = right
		}
	}
	height := findHeight
	if narrow {
		height += findScopeHeight
	}
	if room.Height > 0 && y+height > room.Y+room.Height {
		y = room.Y + max(room.Height-height, 0)
	}
	l.bounds = gfx.Rect{X: x, Y: y, Width: width, Height: height}
	row := gfx.Rect{X: x, Y: y, Width: width, Height: findHeight}
	l.close = gfx.Rect{X: row.X + row.Width - padNormal - btn, Y: row.Y + (findHeight-btn)/2, Width: btn, Height: btn}
	l.next = gfx.Rect{X: l.close.X - gapNormal - btn, Y: l.close.Y, Width: btn, Height: btn}
	l.prev = gfx.Rect{X: l.next.X - gapNormal - btn, Y: l.close.Y, Width: btn, Height: btn}
	l.showButtons = true
	field := gfx.Rect{X: row.X + padNormal, Y: row.Y, Height: findHeight}
	if narrow {
		field.Width = max(l.prev.X-gapNormal-field.X, 0)
		l.showScope = true
		scope := gfx.Rect{X: x, Y: y + findHeight, Width: width, Height: findScopeHeight}
		left := gfx.Rect{X: scope.X + padNormal, Y: scope.Y, Width: max(scope.Width-2*padNormal, 0), Height: scope.Height}
		sw := min(scopeStatusW, max(left.Width-gapNormal, 0))
		l.scopeLabel = gfx.Rect{X: left.X, Y: left.Y, Width: max(left.Width-sw-gapNormal, 0), Height: left.Height}
		l.scopeStatus = gfx.Rect{X: left.X + left.Width - sw, Y: left.Y, Width: sw, Height: left.Height}
		l.showStatus = sw > 0
	} else {
		l.wide = true
		l.status = gfx.Rect{X: l.prev.X - gapNormal - statusW, Y: row.Y, Width: statusW, Height: findHeight}
		field.Width = max(l.status.X-gapNormal-field.X, 0)
		l.showStatus = true
	}
	l.field = field
	return l
}

func (w *Window) openFind() {
	v := w.active()
	if v == nil {
		return
	}
	w.dismiss()
	w.closeExclusive()
	w.clearHeldKeys()
	w.clearPreedit()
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
	w.winMenu = nil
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
	l := layoutFind(w.focusedPaneRoom())
	p.bounds = l.bounds
	p.field = l.field
	t := w.chrome()
	c.PushLayer(layOverlay)
	defer c.PopLayer()
	c.Rounded(l.bounds, 8, t.card)
	c.RoundedBorder(l.bounds, 8, 1, t.border, t.card)

	text := p.query + "│"
	if p.query == "" {
		text = locales.Find()
	}
	// Session.Frame already advances the search before the terminal paints; the
	// prompt only reads its status and asks for the next frame while scanning.
	st := p.session.SearchStatus()
	if st.Searching {
		c.RequestFrame()
	}
	status := promptStatus(p.query, st.Selected, st.Total, st.Searching)
	if l.field.Width > 0 {
		c.Clip(l.field)
		c.Label(text, l.field, gfx.TextStyle{Size: 14, Color: t.text})
		c.Unclip()
	}
	if l.wide && status != "" && l.status.Width > 0 {
		c.HitWithOptions(controlID(10), l.status, status, gfx.HitOptions{Role: gfx.RoleStatus, SkipFocus: true})
		c.LabelCenter(status, l.status, gfx.TextStyle{Size: 11, Color: t.muted})
	}
	if l.showButtons {
		prevLabel, nextLabel := locales.FindPrevious(), locales.FindNext()
		if button(c, t, controlID(2), l.prev, prevLabel, "↑") {
			p.session.NextMatch(true)
			c.RequestFrame()
		}
		if button(c, t, controlID(3), l.next, nextLabel, "↓") {
			p.session.NextMatch(false)
			c.RequestFrame()
		}
	}
	if button(c, t, controlID(1), l.close, locales.Close(), "×") {
		w.dismiss()
		c.RequestFrame()
		return
	}
	if !l.showScope {
		return
	}
	// Narrow panes name the pane they search and show the status under the
	// field, as legacy does when the row has no room for both.
	title := strings.TrimSpace(p.session.Title())
	if title == "" {
		title = locales.Pane()
	}
	scopeText := locales.FindInPane(title)
	if l.showStatus && status != "" && l.scopeStatus.Width > 0 {
		c.HitWithOptions(controlID(12), l.scopeStatus, status, gfx.HitOptions{Role: gfx.RoleStatus, SkipFocus: true})
		c.LabelCenter(status, l.scopeStatus, gfx.TextStyle{Size: 11, Color: t.muted})
	}
	c.HitWithOptions(controlID(11), l.scopeLabel, scopeText, gfx.HitOptions{Role: gfx.RoleStatus, SkipFocus: true})
	c.LabelOrEllipsis(scopeText, l.scopeLabel, gfx.TextStyle{Size: 11, Color: t.muted})
}
