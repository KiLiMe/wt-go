package desktop

import (
	"strconv"
	"strings"

	"github.com/vivaui/viva/gfx"

	"wtgo/internal/profile"
	"wtgo/locales"
)

type tabMenuState struct {
	tab      int
	x        float32
	y        float32
	selected int
}

type tabMenuItem struct {
	label    string
	run      func()
	disabled bool
}

func (w *Window) openTabMenu(i int, x, y float32) {
	if i < 0 || i >= len(w.tabs.Tabs) {
		return
	}
	w.dismiss()
	w.closeExclusive()
	m := &tabMenuState{tab: i, x: x, y: y}
	m.selected = firstTabMenuItem(w.tabMenuItems(m))
	w.tabMenu = m
	w.inv.Invalidate()
}

// tabMenuItems is the context menu of the tab at m.tab. The settings tab has
// no name of its own to keep and no profile to open again, so its menu offers
// only closing, as the legacy menu did. Closing other tabs is disabled with a
// single tab.
func (w *Window) tabMenuItems(m *tabMenuState) []tabMenuItem {
	if m == nil || m.tab < 0 || m.tab >= len(w.tabs.Tabs) {
		return nil
	}
	tab := w.tabs.Tabs[m.tab]
	var items []tabMenuItem
	if !w.isSettingsTab(tab) {
		items = append(items,
			tabMenuItem{label: locales.Rename(), run: func() { w.beginRename(m.tab) }},
			tabMenuItem{label: locales.DuplicateTab(), run: func() { w.duplicateTab(m.tab) }},
			tabMenuItem{},
		)
	}
	items = append(items,
		tabMenuItem{label: locales.CloseTab(), run: func() { w.requestTab(m.tab) }},
		tabMenuItem{label: locales.CloseOtherTabs(), run: func() { w.requestCloseOtherTabs(m.tab) }, disabled: len(w.tabs.Tabs) < 2},
	)
	return items
}

func firstTabMenuItem(items []tabMenuItem) int {
	for i, it := range items {
		if it.label != "" && !it.disabled {
			return i
		}
	}
	return 0
}

func nextTabMenuItem(items []tabMenuItem, from, delta int) int {
	if len(items) == 0 {
		return 0
	}
	i := from
	for range len(items) {
		i = (i + delta + len(items)) % len(items)
		if items[i].label != "" && !items[i].disabled {
			return i
		}
	}
	return from
}

// tabMenuKey drives the tab menu from the keyboard: arrows move through the
// enabled items, a letter jumps to the next item starting with it, Enter runs
// the item and Escape closes the menu.
func (w *Window) tabMenuKey(e gfx.KeyEvent) {
	m := w.tabMenu
	if m == nil {
		return
	}
	items := w.tabMenuItems(m)
	if len(items) == 0 {
		w.tabMenu = nil
		return
	}
	m.selected = min(max(m.selected, 0), len(items)-1)
	switch e.Key {
	case gfx.KeyEscape:
		w.tabMenu = nil
	case gfx.KeyUp:
		m.selected = nextTabMenuItem(items, m.selected, -1)
	case gfx.KeyDown, gfx.KeyTab:
		m.selected = nextTabMenuItem(items, m.selected, 1)
	case gfx.KeyEnter:
		it := items[m.selected]
		w.tabMenu = nil
		if it.label != "" && !it.disabled && it.run != nil {
			it.run()
		}
	default:
		text := strings.ToLower(e.Text)
		if len([]rune(text)) != 1 {
			return
		}
		letter := text
		for n := 1; n <= len(items); n++ {
			i := (m.selected + n) % len(items)
			it := items[i]
			if it.label != "" && !it.disabled && strings.HasPrefix(strings.ToLower(it.label), letter) {
				m.selected = i
				break
			}
		}
	}
}

func (w *Window) drawTabMenu(c *gfx.Canvas, size gfx.Size) {
	m := w.tabMenu
	if m == nil {
		return
	}
	items := w.tabMenuItems(m)
	if len(items) == 0 {
		w.tabMenu = nil
		return
	}
	m.selected = min(max(m.selected, 0), len(items)-1)
	t := w.chrome()
	c.PushLayer(layOverlay)
	defer c.PopLayer()
	c.HitWithOptions(tabMenuID("backdrop"), gfx.Rect{Width: size.Width, Height: size.Height}, "", gfx.HitOptions{SkipFocus: true, Backdrop: true})
	if c.Clicked(tabMenuID("backdrop")) {
		w.tabMenu = nil
		c.RequestFrame()
		return
	}
	width := float32(196)
	rowH := float32(32)
	height := float32(12)
	for _, it := range items {
		if it.label == "" {
			height += 9
		} else {
			height += rowH + 2
		}
	}
	x := min(max(m.x, float32(6)), max(float32(6), size.Width-width-6))
	y := min(max(m.y, float32(stripHeight+2)), max(float32(stripHeight+2), size.Height-height-6))
	box := gfx.Rect{X: x, Y: y, Width: width, Height: height}
	c.HitWithOptions(tabMenuID("card"), box, "", gfx.HitOptions{SkipFocus: true})
	c.Rounded(box, 8, t.card)
	c.RoundedBorder(box, 8, 1, t.border, t.card)
	cy := box.Y + 6
	for i, it := range items {
		if it.label == "" {
			c.Fill(gfx.Rect{X: box.X + 10, Y: cy + 4, Width: box.Width - 20, Height: 1}, t.line)
			cy += 9
			continue
		}
		id := tabMenuID("item." + strconv.Itoa(i))
		r := gfx.Rect{X: box.X + 4, Y: cy, Width: box.Width - 8, Height: rowH}
		c.HitWithOptions(id, r, it.label, gfx.HitOptions{Role: gfx.RoleMenuItem, SkipFocus: true, Disabled: it.disabled})
		if !it.disabled && (c.Hovered() == id || i == m.selected) {
			c.Rounded(r, 5, t.hover)
		}
		ink := t.text
		if it.disabled {
			ink = t.muted
		}
		c.Label(it.label, gfx.Rect{X: r.X + 8, Y: r.Y, Width: r.Width - 16, Height: r.Height}, gfx.TextStyle{Size: 13, Color: ink})
		if !it.disabled && c.Clicked(id) {
			w.tabMenu = nil
			it.run()
			c.RequestFrame()
			return
		}
		cy += rowH + 2
	}
}

func (w *Window) duplicateTab(i int) {
	if i < 0 || i >= len(w.tabs.Tabs) {
		return
	}
	tab := w.tabs.Tabs[i]
	if w.isSettingsTab(tab) || tab.Focus == nil {
		return
	}
	p := profile.Default(w.profiles, tab.ProfileID, w.device)
	if tab.ProfileID == "" {
		p = w.defaultProfile
	}
	dir := ""
	if v := w.views.Get(tab.Focus.ID); v != nil {
		dir = v.Directory()
	}
	w.setError(w.openTabIn(p, dir))
}

// requestCloseOtherTabs closes every tab but keep, asking once when the
// settings ask and one of the other tabs still runs a program or cannot be
// read. The settings tab is dropped without a question, as the legacy menu
// did; it runs nothing and its draft is rolled back.
func (w *Window) requestCloseOtherTabs(keep int) {
	if keep < 0 || keep >= len(w.tabs.Tabs) || len(w.tabs.Tabs) < 2 {
		return
	}
	if !w.neverAsksClose() {
		kept := w.tabs.Tabs[keep]
		list := w.processList()
		act := w.othersActivity(kept, list)
		if w.asksClose(act) {
			w.ask(question{locales.ConfirmCloseOthersTitle(), w.closeText(act, closeOthersTexts), locales.Close(), func() {
				if i := w.tabs.Index(kept); i >= 0 {
					w.closeOtherTabs(i)
				}
			}})
			return
		}
	}
	w.closeOtherTabs(keep)
}

func (w *Window) closeOtherTabs(keep int) {
	if keep < 0 || keep >= len(w.tabs.Tabs) {
		return
	}
	dropped := w.tabs.Keep(keep)
	for _, tab := range dropped {
		if tab == w.settingsTab {
			w.closeSettingsState()
		}
		for _, id := range tab.IDs() {
			if v := w.views.Take(id); v != nil {
				v.Session.Close()
			}
		}
	}
	w.syncTitle()
	w.inv.Invalidate()
}
