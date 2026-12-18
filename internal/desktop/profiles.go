package desktop

import (
	"github.com/vivaui/viva/gfx"

	"wtgo/internal/icons"
	"wtgo/internal/palette"
	"wtgo/internal/profile"
)

func (w *Window) choices() []profile.Profile {
	var visible []profile.Profile
	for _, p := range w.profiles {
		if !p.Hidden {
			visible = append(visible, p)
		}
	}
	if len(visible) == 0 {
		return []profile.Profile{w.device}
	}
	return visible
}

func (w *Window) menuKey(key gfx.Key) {
	choices := w.choices()
	switch key {
	case gfx.KeyUp:
		w.menuIndex = (w.menuIndex + len(choices) - 1) % len(choices)
	case gfx.KeyDown, gfx.KeyTab:
		w.menuIndex = (w.menuIndex + 1) % len(choices)
	case gfx.KeyEnter:
		w.menu = false
		w.err = w.openTab(choices[min(w.menuIndex, len(choices)-1)])
	case gfx.KeyEscape:
		w.menu = false
	}
}

func (w *Window) profileMenu(c *gfx.Canvas, size gfx.Size) {
	c.PushLayer(1)
	defer c.PopLayer()
	t := w.chrome()
	outside := controlID(306)
	c.HitWithOptions(outside, gfx.Rect{Width: size.Width, Height: size.Height}, "", gfx.HitOptions{SkipFocus: true})
	if c.Clicked(outside) {
		w.menu = false
		c.RequestFrame()
		return
	}
	choices := w.choices()
	w.menuIndex = min(w.menuIndex, len(choices)-1)
	rows := max(1, min(len(choices), int((size.Height-stripHeight-22)/34)))
	start := max(0, w.menuIndex-rows+1)
	x := min(size.Width-252, w.menuX)
	y := float32(stripHeight + 2)
	box := gfx.Rect{X: x, Y: y, Width: 244, Height: float32(rows)*34 + 12}
	c.Rounded(box, 9, t.line)
	box.X++
	box.Y++
	box.Width -= 2
	box.Height -= 2
	c.Rounded(box, 8, t.surface)
	for i := start; i < start+rows; i++ {
		p := choices[i]
		id := controlID(1000 + i)
		r := gfx.Rect{X: x + 6, Y: y + 6 + float32(i-start)*34, Width: 232, Height: 33}
		c.HitWithOptions(id, r, p.Name, gfx.HitOptions{Role: gfx.RoleMenuItem, SkipFocus: true})
		if c.Hovered() == id || i == w.menuIndex {
			c.Rounded(r, 5, t.hover)
		}
		c.DrawIcon(icons.TerminalLine, gfx.Rect{X: r.X + 10, Y: r.Y + 8, Width: 17, Height: 17}, gfx.RGB24(palette.Mark(p.Color, w.colors.Foreground)))
		r.X += 38
		r.Width -= 44
		c.LabelOrEllipsis(p.Name, r, gfx.TextStyle{Size: 14, Color: t.text})
		if c.Clicked(id) {
			w.menu = false
			w.err = w.openTab(p)
			c.RequestFrame()
			return
		}
	}
}
