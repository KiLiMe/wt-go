package desktop

import (
	"strconv"

	"github.com/vivaui/viva/gfx"

	"wtgo/internal/profile"
	"wtgo/locales"
)

type tabMenuState struct {
	tab int
	x   float32
	y   float32
}

type tabMenuItem struct {
	label string
	run   func()
}

func (w *Window) openTabMenu(i int, x, y float32) {
	if i < 0 || i >= len(w.tabs.Tabs) {
		return
	}
	w.dismiss()
	w.closeExclusive()
	w.tabMenu = &tabMenuState{tab: i, x: x, y: y}
	w.inv.Invalidate()
}

func (w *Window) drawTabMenu(c *gfx.Canvas, size gfx.Size) {
	m := w.tabMenu
	if m == nil {
		return
	}
	t := w.chrome()
	c.PushLayer(layOverlay)
	defer c.PopLayer()
	c.HitWithOptions(tabMenuID("backdrop"), gfx.Rect{Width: size.Width, Height: size.Height}, "", gfx.HitOptions{SkipFocus: true, Backdrop: true})
	if c.Clicked(tabMenuID("backdrop")) {
		w.tabMenu = nil
		c.RequestFrame()
		return
	}
	items := []tabMenuItem{
		{locales.Rename(), func() { w.beginRename(m.tab) }},
		{locales.DuplicateTab(), func() { w.duplicateTab(m.tab) }},
		{"", nil},
		{locales.CloseTab(), func() { w.requestTab(m.tab) }},
		{locales.CloseOtherTabs(), func() { w.closeOtherTabs(m.tab) }},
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
		c.HitWithOptions(id, r, it.label, gfx.HitOptions{Role: gfx.RoleMenuItem, SkipFocus: true})
		if c.Hovered() == id {
			c.Rounded(r, 5, t.hover)
		}
		c.Label(it.label, gfx.Rect{X: r.X + 8, Y: r.Y, Width: r.Width - 16, Height: r.Height}, gfx.TextStyle{Size: 13, Color: t.text})
		if c.Clicked(id) {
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
	p := profile.Default(w.profiles, tab.ProfileID, w.device)
	if tab.ProfileID == "" {
		p = w.defaultProfile
	}
	w.err = w.openTab(p)
}

func (w *Window) closeOtherTabs(keep int) {
	if keep < 0 || keep >= len(w.tabs.Tabs) {
		return
	}
	kept := w.tabs.Tabs[keep]
	for i := len(w.tabs.Tabs) - 1; i >= 0; i-- {
		if w.tabs.Tabs[i] != kept {
			w.closeTab(i)
		}
	}
	for i, t := range w.tabs.Tabs {
		if t == kept {
			w.tabs.Active = i
			break
		}
	}
	w.inv.Invalidate()
}
