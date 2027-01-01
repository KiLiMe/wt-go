package desktop

import (
	"sort"
	"strconv"
	"strings"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/text"

	"vivaterm/internal/icons"
	"vivaterm/locales"
)

const (
	tabsListWidth   float32 = 600
	tabsListRowStep float32 = 30
	tabsListLineH   float32 = 18
	tabsListPad     float32 = 6
	tabsListHeight  float32 = 8*tabsListRowStep + 2*tabsListPad
)

func tabsListID(name string) gfx.ID { return scopedID(tabsListScope, name) }

type tabsListState struct {
	editor       *text.Editor
	selected     int
	scroll       float32
	maxScroll    float32
	reveal       bool
	focusBefore  gfx.ID
	fromSettings bool
	bounds       gfx.Rect
	field        gfx.Rect
	list         gfx.Rect
}

// matchTabs selects a filter's tabs by their index, using the legacy MatchTabs
// rules: case-insensitive in-order fuzzy letters, stable score order, and
// every tab for an empty filter.
func matchTabs(filter string, names []string) []int {
	filter = strings.TrimSpace(filter)
	if filter == "" {
		out := make([]int, len(names))
		for i := range names {
			out[i] = i
		}
		return out
	}
	type scored struct {
		at    int
		score int
	}
	hits := make([]scored, 0, len(names))
	for i, name := range names {
		if score := fuzzy(filter, name); score >= 0 {
			hits = append(hits, scored{at: i, score: score})
		}
	}
	sort.SliceStable(hits, func(i, j int) bool { return hits[i].score > hits[j].score })
	out := make([]int, len(hits))
	for i, h := range hits {
		out[i] = h.at
	}
	return out
}

func (w *Window) tabsListMatched(l *tabsListState) []int {
	if l == nil {
		return nil
	}
	names := make([]string, len(w.tabs.Tabs))
	for i, tab := range w.tabs.Tabs {
		names[i] = w.tabName(tab)
	}
	return matchTabs(l.editor.String(), names)
}

func isSettingsControlID(id gfx.ID) bool {
	scope := id.Scope()
	return scope == prefsCtlScope || scope == popupScope || scope == navScope
}

// openTabsList remembers the Viva focus that the list must hand back when it
// closes, because settings has no panes tree to request focus for its fields.
func (w *Window) openTabsList() { w.openTabsListAt(w.lastFocused) }

func (w *Window) openTabsListAt(focus gfx.ID) {
	fromSettings := w.showingSettings()
	if fromSettings && isSettingsControlID(focus) {
		w.lastSettingsFocus = focus
	}
	w.closeExclusive()
	w.dismiss()
	w.clearHeldKeys()
	w.focusRestore = gfx.ID{}
	w.tabsList = &tabsListState{editor: text.NewEditor(""), focusBefore: focus, fromSettings: fromSettings}
	w.inv.Invalidate()
}

func (w *Window) closeTabsList() {
	l := w.tabsList
	if l != nil {
		restore := gfx.ID{}
		if l.fromSettings {
			restore = l.focusBefore
		}
		if !isSettingsControlID(restore) {
			restore = w.lastSettingsFocus
		}
		if isSettingsControlID(restore) {
			w.focusRestore = restore
		}
	}
	w.tabsList = nil
	w.focus = 0
	w.inv.Invalidate()
}

func (w *Window) tabsListText() *app.TextInput {
	l := w.tabsList
	if l == nil {
		return nil
	}
	return &app.TextInput{
		Bounds:   l.field,
		FontSize: 14,
		Color:    w.chrome().text,
		State:    app.TextStateOf(l.editor),
		OnEvent: func(e app.TextEvent) (app.TextState, error) {
			before := l.editor.String()
			e.Apply(l.editor)
			// Selection moves and IME unmark events touch the editor but do
			// not change the filter; legacy only resets on Changed().
			if l.editor.String() != before {
				l.selected = 0
				l.scroll = 0
				l.reveal = true
			}
			w.inv.Invalidate()
			return app.TextStateOf(l.editor), nil
		},
	}
}

// tabsListMove clamps the selection to the matched rows and asks the next
// paint to scroll it into view.
func (w *Window) tabsListMove(delta int) {
	l := w.tabsList
	if l == nil {
		return
	}
	hits := w.tabsListMatched(l)
	if len(hits) == 0 {
		l.selected = 0
		return
	}
	l.selected = min(max(l.selected+delta, 0), len(hits)-1)
	l.reveal = true
}

// tabsListKey handles the list's own named keys. An unhandled key is left to
// the native filter editor, as the palette does.
func (w *Window) tabsListKey(e gfx.KeyEvent) bool {
	l := w.tabsList
	if l == nil || e.Release {
		return false
	}
	hits := w.tabsListMatched(l)
	move := w.tabsListMove
	switch e.Key {
	case gfx.KeyEscape:
		if e.Repeat {
			return true
		}
		w.closeTabsList()
		return true
	case gfx.KeyEnter:
		if e.Repeat {
			return true
		}
		if len(hits) > 0 {
			idx := hits[min(max(l.selected, 0), len(hits)-1)]
			w.closeTabsList()
			w.activateTab(idx)
		}
		return true
	case gfx.KeyUp:
		move(-1)
		return true
	case gfx.KeyDown:
		move(1)
		return true
	}
	if e.Modifiers&gfx.ModifierControl != 0 {
		switch strings.ToLower(e.Text) {
		case "n":
			move(1)
			return true
		case "p":
			move(-1)
			return true
		}
	}
	return false
}

func (w *Window) tabsListScroll(e gfx.ScrollEvent) gfx.EventResult {
	l := w.tabsList
	if l == nil {
		return gfx.EventResult{Handled: true}
	}
	delta := e.DeltaY
	if delta == 0 {
		delta = e.DeltaX
	}
	if delta != 0 {
		l.scroll = clampScroll(l.scroll+delta, l.maxScroll)
		l.reveal = false
	}
	return gfx.EventResult{Handled: true, Repaint: delta != 0}
}

type tabsListRow struct {
	tab    int
	lines  []string
	weight float32
	height float32
}

func (w *Window) drawTabsList(c *gfx.Canvas, size gfx.Size) {
	l := w.tabsList
	if l == nil {
		return
	}
	t := w.chrome()
	hits := w.tabsListMatched(l)
	if len(hits) == 0 {
		l.selected = 0
	} else {
		l.selected = min(max(l.selected, 0), len(hits)-1)
	}

	width := min(size.Width-32, tabsListWidth)
	if width < 120 {
		width = max(size.Width-32, 0)
	}
	height := 48 + 1 + tabsListHeight
	x := (size.Width - width) / 2
	y := max((size.Height-height)/2, float32(stripHeight+8))

	c.PushLayer(layOverlay)
	defer c.PopLayer()
	screen := gfx.Rect{Width: size.Width, Height: size.Height}
	c.Fill(screen, gfx.RGBA(0, 0, 0, .44))
	c.HitWithOptions(tabsListID("backdrop"), screen, locales.AllTabs(), gfx.HitOptions{SkipFocus: true, Backdrop: true})
	if c.Clicked(tabsListID("backdrop")) {
		w.closeTabsList()
		c.RequestFrame()
		return
	}
	box := gfx.Rect{X: x, Y: y, Width: width, Height: height}
	c.HitWithOptions(tabsListID("card"), box, "", gfx.HitOptions{SkipFocus: true})
	c.Rounded(box, 9, t.card)
	c.RoundedBorder(box, 9, 1, t.border, t.card)
	l.bounds = box

	field := gfx.Rect{X: x + 14, Y: y + 8, Width: width - 28, Height: 32}
	l.field = field
	c.HitWithOptions(tabsListID("field"), field, locales.TabListPlaceholder(), gfx.HitOptions{
		Role: gfx.RoleTextField, Cursor: gfx.PointerCursorText, Value: l.editor.String(),
		TextBounds: field, TextSize: 14, TextWeight: 400, TextColor: t.text, NavigationKeys: true, Autofocus: true,
	})
	if l.editor.RuneCount() == 0 {
		c.Label(locales.TabListPlaceholder(), field, gfx.TextStyle{Size: 14, Color: t.muted})
	}
	c.RequestFocusOnce(tabsListID("field"))
	c.Fill(gfx.Rect{X: x, Y: y + 47, Width: width, Height: 1}, t.line)

	list := gfx.Rect{X: x, Y: y + 48, Width: width, Height: tabsListHeight}
	l.list = list
	inner := gfx.Rect{X: list.X + tabsListPad, Y: list.Y + tabsListPad, Width: list.Width - 2*tabsListPad, Height: list.Height - 2*tabsListPad}
	nameWidth := max(float32(10), inner.Width-90)

	rows := make([]tabsListRow, 0, len(hits))
	contentH := float32(0)
	for _, tabIndex := range hits {
		tab := w.tabs.Tabs[tabIndex]
		name := w.tabName(tab)
		weight := float32(400)
		if tabIndex == w.tabs.Active {
			weight = 600
		}
		// Every rune can at most take one line when broken individually; using
		// len(name)+1 keeps the row from ever ellipsizing the full name.
		lines := c.WrapLines(nil, name, 13, weight, nameWidth, len(name)+1)
		if len(lines) == 0 {
			lines = []string{""}
		}
		h := max(tabsListRowStep, 12+float32(len(lines))*tabsListLineH)
		rows = append(rows, tabsListRow{tab: tabIndex, lines: lines, weight: weight, height: h})
		contentH += h
	}
	l.maxScroll = max(0, contentH-inner.Height)
	if l.reveal && len(rows) > 0 {
		top := float32(0)
		for i := 0; i < l.selected && i < len(rows); i++ {
			top += rows[i].height
		}
		bottom := top + rows[min(l.selected, len(rows)-1)].height
		if top < l.scroll {
			l.scroll = top
		}
		if bottom > l.scroll+inner.Height {
			l.scroll = bottom - inner.Height
		}
		l.reveal = false
	}
	l.scroll = clampScroll(l.scroll, l.maxScroll)

	if len(rows) == 0 {
		c.Label(locales.TabListNoMatch(), gfx.Rect{X: list.X + 16, Y: list.Y + 12, Width: list.Width - 32, Height: 22}, gfx.TextStyle{Size: 12, Color: t.muted})
		return
	}

	chosen := -1
	c.Clip(inner)
	top := float32(0)
	for ri, row := range rows {
		rowRect := gfx.Rect{X: inner.X, Y: inner.Y + top - l.scroll, Width: inner.Width, Height: row.height}
		top += row.height
		vis := intersectRect(rowRect, inner)
		if vis.Width <= 0 || vis.Height <= 0 {
			continue
		}
		tab := w.tabs.Tabs[row.tab]
		name := w.tabName(tab)
		id := tabsListID("row." + strconv.Itoa(row.tab))
		c.HitWithOptions(id, vis, name, gfx.HitOptions{Role: gfx.RoleMenuItem, SkipFocus: true, Selected: ri == l.selected})
		if ri == l.selected {
			c.Rounded(rowRect, 6, t.hover)
		} else if c.Hovered() == id {
			c.Rounded(rowRect, 6, t.surface)
		}

		textTop := rowRect.Y + (rowRect.Height-float32(len(row.lines))*tabsListLineH)/2
		numberRect := gfx.Rect{X: rowRect.X + 10, Y: rowRect.Y + (rowRect.Height-18)/2, Width: 18, Height: 18}
		c.Label(strconv.Itoa(row.tab+1), numberRect, gfx.TextStyle{Size: 11, Color: t.muted})
		activeRow := row.tab == w.tabs.Active
		markRect := gfx.Rect{X: rowRect.X + 38, Y: rowRect.Y + (rowRect.Height-16)/2, Width: 16, Height: 16}
		if w.isSettingsTab(tab) {
			bg := t.accent
			if !activeRow {
				bg = bg.WithAlpha(.85)
			}
			c.Rounded(markRect, 5, bg)
			c.DrawIcon(icons.Settings3Line, gfx.Rect{X: markRect.X + 3, Y: markRect.Y + 3, Width: 10, Height: 10}, t.accentText)
		} else {
			alpha := float32(1)
			if !activeRow {
				alpha = .85
			}
			drawMarkAlpha(c, markRect, tab.Icon, tab.Color, t, w.commandFor(tab.ProfileID), alpha)
		}
		nameRect := gfx.Rect{X: rowRect.X + 64, Y: textTop, Width: nameWidth, Height: float32(len(row.lines)) * tabsListLineH}
		for i, line := range row.lines {
			c.Label(line, gfx.Rect{X: nameRect.X, Y: nameRect.Y + float32(i)*tabsListLineH, Width: nameWidth, Height: tabsListLineH}, gfx.TextStyle{Size: 13, Weight: row.weight, Color: t.text})
		}
		if activeRow {
			c.Rounded(gfx.Rect{X: rowRect.Right() - 16, Y: rowRect.Y + (rowRect.Height-6)/2, Width: 6, Height: 6}, 3, t.accent)
		}
		if c.Clicked(id) {
			chosen = row.tab
			break
		}
	}
	c.Unclip()
	if chosen >= 0 {
		w.closeTabsList()
		w.activateTab(chosen)
		c.RequestFrame()
	}
}
