package desktop

import (
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"

	"wtgo/internal/icons"
	"wtgo/internal/palette"
	"wtgo/internal/profile"
	"wtgo/locales"
)

type chrome struct{ background, text, surface, hover, muted, line gfx.Color }

func (w *Window) chrome() chrome {
	bg, fg := gfx.RGB24(w.colors.Background), gfx.RGB24(w.colors.Foreground)
	return chrome{bg, fg, bg.Mix(fg, .15), bg.Mix(fg, .24), bg.Mix(fg, .78), bg.Mix(fg, .33)}
}

func (w *Window) captionStyle() app.WindowControlsStyle {
	t := w.chrome()
	return app.WindowControlsStyle{Foreground: t.text, Hover: t.hover, Pressed: t.line, Minimize: locales.Minimize(), Maximize: locales.Maximize(), Restore: locales.Restore(), CloseName: locales.CloseWindow()}
}

func (t chrome) icon(c *gfx.Canvas, id gfx.ID, x, y, width float32, label string, ic gfx.Icon) bool {
	r := gfx.Rect{X: x, Y: y, Width: width, Height: 26}
	c.HitWithOptions(id, r, label, gfx.HitOptions{Role: gfx.RoleButton, SkipFocus: true})
	if c.Hovered() == id {
		c.Rounded(r, 5, t.hover)
	}
	c.DrawIcon(ic, gfx.Rect{X: x + (width-16)/2, Y: y + 5, Width: 16, Height: 16}, t.text)
	return c.Clicked(id)
}

func (w *Window) strip(c *gfx.Canvas, width float32) {
	t := w.chrome()
	bar := gfx.Rect{Width: width, Height: stripHeight}
	c.Fill(bar, t.surface)
	c.MoveRegion(bar)
	left, right := c.TitlebarInsets()
	x := left + 8
	end := width - right - 6
	if w.prefs != nil {
		c.DrawIcon(icons.Settings3Line, gfx.Rect{X: x + 10, Y: 12, Width: 16, Height: 16}, t.text)
		c.Label(locales.Settings(), gfx.Rect{X: x + 35, Width: end - x - 35, Height: stripHeight}, gfx.TextStyle{Size: 14, Weight: 600, Color: t.text})
		return
	}
	room := max(float32(0), end-x-102)
	n := len(w.tabs.Tabs)
	count := max(1, min(n, int(room/116)))
	start := max(0, w.tabs.Active-count+1)
	if count < n && room >= 146 {
		room -= 52
		count = max(1, int(room/116))
		start = min(max(0, w.tabs.Active-count/2), n-count)
		if t.icon(c, controlID(304), x, 10, 26, locales.ScrollTabsLeft(), icons.ArrowLeftSLine) {
			w.tabs.Active = max(0, w.tabs.Active-1)
			c.RequestFrame()
		}
		x += 26
		if t.icon(c, controlID(305), x+room, 10, 26, locales.ScrollTabsRight(), icons.ArrowRightSLine) {
			w.tabs.Active = min(n-1, w.tabs.Active+1)
			c.RequestFrame()
		}
	}
	base := x
	share := min(float32(240), room/float32(count))
	for i := start; i < min(n, start+count); i++ {
		tab := w.tabs.Tabs[i]
		first := tab.First().ID
		id := gfx.Item(int(first)*4 + 1)
		v := w.views.Get(first)
		if w.settings.TitleFromActiveTerminal {
			v = w.views.Get(tab.Focus.ID)
		}
		name := tab.ProfileName
		if title := v.Session.Title(); title != "" {
			name = title
		}
		if name == "" {
			name = "Terminal"
		}
		if v.Session.Ended() {
			name += " · " + locales.TabExited()
		}
		tw := share
		if w.settings.TabWidth == "compact" {
			tw = min(tw, max(116, c.TextWidthWeight(name, 13, 700)+68))
		}
		active := i == w.tabs.Active
		r := gfx.Rect{X: x, Y: 8, Width: tw, Height: 30}
		ink := t.muted
		weight := float32(400)
		if active {
			ink = t.text
			weight = 700
			c.Rounded(r, 8, t.background)
			c.Fill(gfx.Rect{X: x, Y: 25, Width: tw, Height: 13}, t.background)
		} else if c.Hovered() == id {
			c.Rounded(r, 6, t.hover)
		} else if i > start && i-1 != w.tabs.Active {
			c.Fill(gfx.Rect{X: x, Y: 15, Width: 1, Height: 16}, t.line)
		}
		if tw >= 54 {
			r.Width -= 32
		}
		c.HitWithOptions(id, r, name, gfx.HitOptions{Role: gfx.RoleButton, SkipFocus: true})
		if c.Clicked(id) {
			w.tabs.Active = i
			c.RequestFrame()
		}
		if ev, ok := c.PointerOn(id); ok && ev.Kind == gfx.PointerDown && ev.Button == gfx.PointerButtonMiddle {
			w.requestTab(i)
			c.RequestFrame()
			return
		}
		mark := profile.Color(tab.ProfileID)
		for _, p := range w.profiles {
			if p.ID == tab.ProfileID && p.Color != "" {
				mark = p.Color
				break
			}
		}
		if tw >= 20 {
			c.DrawIcon(icons.TerminalLine, gfx.Rect{X: x + 9, Y: 15, Width: 16, Height: 16}, gfx.RGB24(palette.Mark(mark, w.colors.Foreground)))
		}
		if tw > 68 {
			c.LabelOrEllipsis(name, gfx.Rect{X: x + 32, Y: 8, Width: tw - 68, Height: 30}, gfx.TextStyle{Size: 13, Weight: weight, Color: ink})
		}
		if tw >= 54 && t.icon(c, gfx.Item(int(first)*4+2), x+tw-32, 10, 26, locales.CloseTab(), icons.CloseLine) {
			w.requestTab(i)
			c.RequestFrame()
			return
		}
		x += tw
	}
	if count < n && base > left+8 {
		x = base + room + 26
	}
	if t.icon(c, gfx.Item(1), x+4, 10, 30, locales.NewTab(), icons.AddLine) {
		w.err = w.openTab(w.defaultProfile)
		c.RequestFrame()
	}
	c.Fill(gfx.Rect{X: x + 36, Y: 15, Width: 1, Height: 16}, t.line)
	if t.icon(c, controlID(301), x+39, 10, 26, locales.Profiles(), icons.ArrowDownSLine) {
		w.dismiss()
		w.menu = true
		w.menuIndex = 0
		c.RequestFrame()
	}
	w.menuX = x + 36
	if t.icon(c, controlID(300), end-30, 10, 30, locales.Settings(), icons.Settings3Line) {
		w.preferences()
		c.RequestFrame()
	}
}
