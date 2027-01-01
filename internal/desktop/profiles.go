package desktop

import (
	"github.com/vivaui/viva/gfx"

	"vivaterm/internal/icons"
	"vivaterm/internal/profile"
	"vivaterm/locales"
)

func (w *Window) menuProfiles() []profile.Profile {
	var visible []profile.Profile
	for _, p := range w.profiles {
		if !p.Hidden {
			visible = append(visible, p)
		}
	}
	return visible
}

func (w *Window) choices() []profile.Profile {
	var visible []profile.Profile
	for _, p := range w.profiles {
		if !p.Hidden {
			visible = append(visible, p)
		}
	}
	if len(visible) == 0 {
		device := w.device
		if device.Name == "" {
			device.Name = deviceLabel(w.device.Name)
		}
		return []profile.Profile{device}
	}
	return visible
}

// menuCount is the profile entries followed by Settings and About, which the
// strip's menu offers below a separator as the legacy menu did.
func (w *Window) menuCount() int { return len(w.choices()) + 2 }

func (w *Window) closeProfileMenu() {
	w.menu = false
	w.focus = 0
}

func (w *Window) menuKey(key gfx.Key) {
	total := w.menuCount()
	w.menuIndex = min(max(w.menuIndex, 0), total-1)
	switch key {
	case gfx.KeyUp:
		w.menuIndex = (w.menuIndex + total - 1) % total
	case gfx.KeyDown, gfx.KeyTab:
		w.menuIndex = (w.menuIndex + 1) % total
	case gfx.KeyEnter:
		w.closeProfileMenu()
		w.activateMenu(w.menuIndex)
	case gfx.KeyEscape:
		w.closeProfileMenu()
	}
}

func (w *Window) activateMenu(index int) {
	choices := w.choices()
	switch {
	case index < len(choices):
		w.setError(w.openTab(choices[index]))
	case index == len(choices):
		w.preferences()
	default:
		w.openAbout()
	}
}

func (w *Window) profileMenu(c *gfx.Canvas, size gfx.Size) {
	c.PushLayer(layOverlay)
	defer c.PopLayer()
	t := w.chrome()
	outside := controlID(306)
	c.HitWithOptions(outside, gfx.Rect{Width: size.Width, Height: size.Height}, "", gfx.HitOptions{SkipFocus: true, Backdrop: true})
	if c.Clicked(outside) {
		w.closeProfileMenu()
		c.RequestFrame()
		return
	}
	choices := w.choices()
	total := len(choices) + 2
	w.menuIndex = min(max(w.menuIndex, 0), total-1)
	rows := max(1, min(total, int((size.Height-stripHeight-22)/33)))
	start := max(0, min(w.menuIndex-rows+1, total-rows))
	x := min(size.Width-252, w.menuX)
	y := float32(stripHeight + 2)
	box := gfx.Rect{X: x, Y: y, Width: 244, Height: float32(rows)*33 + 12}
	c.HitWithOptions(controlID(307), box, "", gfx.HitOptions{SkipFocus: true})
	c.Rounded(box, 9, t.card)
	c.RoundedBorder(box, 9, 1, t.border, t.card)
	for row := 0; row < rows; row++ {
		i := start + row
		r := gfx.Rect{X: x + 6, Y: y + 6 + float32(row)*33, Width: 232, Height: 32}
		if i == len(choices) && row > 0 {
			c.Fill(gfx.Rect{X: r.X + 6, Y: r.Y, Width: r.Width - 12, Height: 1}, t.line)
			r.Y += 2
			r.Height -= 2
		}
		id := controlID(1000 + i)
		var name string
		if i < len(choices) {
			name = choices[i].Name
		} else if i == len(choices) {
			name = locales.Settings()
		} else {
			name = locales.About()
		}
		c.HitWithOptions(id, r, name, gfx.HitOptions{Role: gfx.RoleMenuItem, SkipFocus: true})
		if c.Hovered() == id || i == w.menuIndex {
			c.Rounded(r, 5, t.hover)
		}
		if i < len(choices) {
			p := choices[i]
			drawMark(c, gfx.Rect{X: r.X + 10, Y: r.Y + 8, Width: 17, Height: 17}, p.Icon, p.Color, t, p.Command)
		} else if i == len(choices) {
			c.DrawIcon(icons.Settings3Line, gfx.Rect{X: r.X + 10, Y: r.Y + 8, Width: 17, Height: 17}, t.text)
		}
		label := gfx.Rect{X: r.X + 38, Y: r.Y, Width: r.Width - 44, Height: r.Height}
		c.LabelOrEllipsis(name, label, gfx.TextStyle{Size: 14, Color: t.text})
		if c.Clicked(id) {
			w.closeProfileMenu()
			w.activateMenu(i)
			c.RequestFrame()
			return
		}
	}
}
