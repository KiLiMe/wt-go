package desktop

import (
	"sort"
	"strings"
	"unicode"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/text"

	"wtgo/internal/action"
	"wtgo/locales"
)

const (
	paletteRowHeight = 30
	palettePadding   = 6
	paletteRows      = 8
)

type paletteItem struct {
	action, title, group, key string
}

type paletteState struct {
	editor   *text.Editor
	selected int
	scroll   int
	bounds   gfx.Rect
	field    gfx.Rect
}

func paletteID(name string) gfx.ID { return scopedID(paletteScope, name) }

func (w *Window) openPalette() {
	w.closeExclusive()
	w.dismiss()
	w.pal = &paletteState{editor: text.NewEditor("")}
	w.inv.Invalidate()
}

func (w *Window) closePalette() {
	w.pal = nil
	w.inv.Invalidate()
}

func (w *Window) paletteText() *app.TextInput {
	p := w.pal
	if p == nil {
		return nil
	}
	return &app.TextInput{
		Bounds:   p.field,
		FontSize: 14,
		Color:    w.chrome().text,
		State:    app.TextStateOf(p.editor),
		OnEvent: func(e app.TextEvent) (app.TextState, error) {
			e.Apply(p.editor)
			p.selected = 0
			p.scroll = 0
			w.inv.Invalidate()
			return app.TextStateOf(p.editor), nil
		},
	}
}

func (w *Window) paletteCommands() []paletteItem {
	var out []paletteItem
	for _, cmd := range action.All() {
		if _, ok := action.GotoIndex(cmd.ID); ok {
			continue
		}
		if _, ok := action.ProfileIndex(cmd.ID); ok {
			continue
		}
		out = append(out, paletteItem{
			action: cmd.ID,
			title:  action.Title(cmd.ID),
			group:  action.GroupTitle(cmd.GroupKey),
			key:    w.shortcut(cmd.ID),
		})
	}
	for i, tab := range w.tabs.Tabs {
		if i >= action.MaxNumber {
			break
		}
		id := action.GotoAction(i + 1)
		out = append(out, paletteItem{
			action: id,
			title:  w.tabName(tab),
			group:  action.GroupTitle(action.GroupTab),
			key:    w.shortcut(id),
		})
	}
	for i, p := range w.menuProfiles() {
		if i >= action.MaxNumber {
			break
		}
		id := action.ProfileAction(i + 1)
		out = append(out, paletteItem{
			action: id,
			title:  locales.PaletteNewTabWith(p.Name),
			group:  action.GroupTitle(action.GroupProfiles),
			key:    w.shortcut(id),
		})
	}
	return out
}

// shortcut is the first key the settings bind an action on, or "".
func (w *Window) shortcut(id string) string {
	for _, kb := range w.settings.Keybindings {
		if kb.Action == id {
			return kb.Key
		}
	}
	return ""
}

func (w *Window) paletteMatched() []paletteItem {
	filter := strings.TrimSpace(w.pal.editor.String())
	cmds := w.paletteCommands()
	if filter == "" {
		return cmds
	}
	type scored struct {
		item  paletteItem
		score int
	}
	var hits []scored
	for _, cmd := range cmds {
		score := matchPalette(filter, cmd)
		if score >= 0 {
			hits = append(hits, scored{cmd, score})
		}
	}
	sort.SliceStable(hits, func(i, j int) bool { return hits[i].score > hits[j].score })
	out := make([]paletteItem, len(hits))
	for i, h := range hits {
		out[i] = h.item
	}
	return out
}

// matchPalette scores how well a filter finds a command, -1 for no match.
func matchPalette(filter string, cmd paletteItem) int {
	lower := strings.ToLower(strings.TrimSpace(filter))
	if lower != "" {
		// A typed id, title, group or key is a direct hit: "tab.new" and
		// "ctrl+shift+t" are how people who know the catalog search.
		for _, field := range []string{cmd.action, cmd.title, cmd.group, cmd.key} {
			if strings.Contains(strings.ToLower(field), lower) {
				return 200
			}
		}
	}
	score := fuzzy(filter, cmd.title)
	if score >= 0 {
		score += 50
	}
	wordsText := cmd.group + " " + strings.ReplaceAll(cmd.action, ".", " ") + " " + cmd.key
	return max(score, wordsMatch(filter, wordsText))
}

func fuzzy(query, s string) int {
	if query == "" {
		return 0
	}
	q := []rune(strings.ToLower(query))
	r := []rune(strings.ToLower(s))
	score, qi, run := 0, 0, 0
	for i := 0; i < len(r) && qi < len(q); i++ {
		if q[qi] == ' ' {
			qi++
			continue
		}
		if r[i] != q[qi] {
			run = 0
			continue
		}
		bonus := 1
		if i == 0 || !unicode.IsLetter(r[i-1]) && !unicode.IsDigit(r[i-1]) {
			bonus += 6
		}
		run++
		score += bonus + run*2
		qi++
	}
	if qi < len(q) {
		return -1
	}
	return score*10 - len(r)
}

func wordsMatch(query, list string) int {
	terms := strings.Fields(strings.ToLower(query))
	if len(terms) == 0 {
		return -1
	}
	score := 0
	for _, t := range terms {
		best := -1
		for _, w := range strings.Fields(strings.ToLower(list)) {
			if strings.HasPrefix(w, t) {
				best = max(best, fuzzy(t, w))
			}
		}
		if best < 0 {
			return -1
		}
		score += best
	}
	return score
}

func (w *Window) paletteKey(e gfx.KeyEvent) bool {
	p := w.pal
	if p == nil || e.Release {
		return false
	}
	// A held key must not step through or activate several palette rows;
	// text input repeats are handled by the native editor, not here.
	if e.Repeat {
		switch e.Key {
		case gfx.KeyEscape, gfx.KeyEnter, gfx.KeyUp, gfx.KeyDown:
			return true
		}
		if e.Modifiers&gfx.ModifierControl != 0 {
			switch strings.ToLower(e.Text) {
			case "n", "p":
				return true
			}
		}
	}
	items := w.paletteMatched()
	switch e.Key {
	case gfx.KeyEscape:
		w.closePalette()
		return true
	case gfx.KeyEnter:
		if len(items) > 0 {
			id := items[min(p.selected, len(items)-1)].action
			w.closePalette()
			w.dispatch(id, false)
		}
		return true
	case gfx.KeyUp:
		if p.selected > 0 {
			p.selected--
		}
		w.keepPaletteVisible(items)
		return true
	case gfx.KeyDown:
		if p.selected < len(items)-1 {
			p.selected++
		}
		w.keepPaletteVisible(items)
		return true
	}
	if e.Modifiers&gfx.ModifierControl != 0 {
		switch strings.ToLower(e.Text) {
		case "n":
			if p.selected < len(items)-1 {
				p.selected++
			}
			w.keepPaletteVisible(items)
			return true
		case "p":
			if p.selected > 0 {
				p.selected--
			}
			w.keepPaletteVisible(items)
			return true
		}
	}
	return false
}

func (w *Window) keepPaletteVisible(items []paletteItem) {
	p := w.pal
	if p == nil {
		return
	}
	if len(items) == 0 {
		p.selected, p.scroll = 0, 0
		return
	}
	p.selected = min(max(p.selected, 0), len(items)-1)
	if p.selected < p.scroll {
		p.scroll = p.selected
	}
	if p.selected >= p.scroll+paletteRows {
		p.scroll = p.selected - paletteRows + 1
	}
	p.scroll = max(0, min(p.scroll, max(0, len(items)-paletteRows)))
}

func (w *Window) paletteScroll(e gfx.ScrollEvent) gfx.EventResult {
	p := w.pal
	if p == nil || e.DeltaY == 0 {
		return gfx.EventResult{Handled: true}
	}
	items := w.paletteMatched()
	if e.DeltaY < 0 {
		p.scroll = max(0, p.scroll-1)
	} else {
		p.scroll = min(max(0, len(items)-paletteRows), p.scroll+1)
	}
	return gfx.EventResult{Handled: true, Repaint: true}
}

func (w *Window) drawPalette(c *gfx.Canvas, size gfx.Size) {
	p := w.pal
	if p == nil {
		return
	}
	t := w.chrome()
	items := w.paletteMatched()
	w.keepPaletteVisible(items)
	width := min(size.Width-32, float32(600))
	listHeight := float32(paletteRows*paletteRowHeight + 2*palettePadding)
	height := 48 + 1 + listHeight
	x, y := (size.Width-width)/2, max((size.Height-height)/2, float32(stripHeight+8))
	c.PushLayer(layOverlay)
	defer c.PopLayer()
	screen := gfx.Rect{Width: size.Width, Height: size.Height}
	c.Fill(screen, gfx.RGBA(0, 0, 0, .44))
	c.HitWithOptions(paletteID("backdrop"), screen, locales.CommandPalette(), gfx.HitOptions{SkipFocus: true, Backdrop: true})
	if c.Clicked(paletteID("backdrop")) {
		w.closePalette()
		c.RequestFrame()
		return
	}
	box := gfx.Rect{X: x, Y: y, Width: width, Height: height}
	c.HitWithOptions(paletteID("card"), box, "", gfx.HitOptions{SkipFocus: true})
	c.Rounded(box, 9, t.card)
	c.RoundedBorder(box, 9, 1, t.border, t.card)
	p.bounds = box
	field := gfx.Rect{X: x + 14, Y: y + 8, Width: width - 28, Height: 32}
	p.field = field
	c.HitWithOptions(paletteID("field"), field, locales.PalettePlaceholder(), gfx.HitOptions{
		Role: gfx.RoleTextField, Cursor: gfx.PointerCursorText, Value: p.editor.String(),
		TextBounds: field, TextSize: 14, TextWeight: 400, TextColor: t.text, NavigationKeys: true, Autofocus: true,
	})
	if p.editor.RuneCount() == 0 {
		c.Label(locales.PalettePlaceholder(), field, gfx.TextStyle{Size: 14, Color: t.muted})
	}
	c.RequestFocusOnce(paletteID("field"))
	c.Fill(gfx.Rect{X: x, Y: y + 47, Width: width, Height: 1}, t.line)
	list := gfx.Rect{X: x, Y: y + 48, Width: width, Height: listHeight}
	if len(items) == 0 {
		c.Label(locales.PaletteNoMatch(), gfx.Rect{X: list.X + 16, Y: list.Y + 12, Width: list.Width - 32, Height: 22}, gfx.TextStyle{Size: 12, Color: t.muted})
		return
	}
	c.Clip(list)
	start := p.scroll
	for row := 0; row < paletteRows && start+row < len(items); row++ {
		i := start + row
		item := items[i]
		r := gfx.Rect{X: list.X + palettePadding, Y: list.Y + palettePadding + float32(row)*paletteRowHeight, Width: list.Width - 2*palettePadding, Height: paletteRowHeight - 2}
		id := paletteID("row." + item.action)
		c.HitWithOptions(id, r, item.title, gfx.HitOptions{Role: gfx.RoleMenuItem, SkipFocus: true})
		if i == p.selected {
			c.Rounded(r, 5, t.hover)
		} else if c.Hovered() == id {
			c.Rounded(r, 5, t.hover.WithAlpha(.6))
		}
		keyWidth := float32(0)
		if item.key != "" {
			keyWidth = 110
			c.LabelOrEllipsis(item.key, gfx.Rect{X: r.X + r.Width - keyWidth - 8, Y: r.Y, Width: keyWidth, Height: r.Height}, gfx.TextStyle{Size: 11, Color: t.muted})
		}
		groupWidth := float32(0)
		if item.group != "" {
			groupWidth = 84
			c.LabelOrEllipsis(item.group, gfx.Rect{X: r.X + r.Width - keyWidth - groupWidth - 12, Y: r.Y, Width: groupWidth, Height: r.Height}, gfx.TextStyle{Size: 11, Color: t.muted})
		}
		c.LabelOrEllipsis(item.title, gfx.Rect{X: r.X + 10, Y: r.Y, Width: max(10, r.Width-20-keyWidth-groupWidth), Height: r.Height}, gfx.TextStyle{Size: 13, Color: t.text})
		if c.Clicked(id) {
			w.closePalette()
			w.dispatch(item.action, false)
			c.RequestFrame()
			return
		}
	}
	c.Unclip()
}
