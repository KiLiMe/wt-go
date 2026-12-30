package desktop

import (
	"strconv"
	"strings"

	"github.com/vivaui/viva/gfx"
)

// menuItem is one row of a popup menu. An empty label is a separator; a
// disabled row is drawn muted and skipped by keyboard navigation.
type menuItem struct {
	label    string
	run      func()
	disabled bool
}

// popupMenu is the shared state of the window's popup menus: where the
// pointer opened it, which row the keyboard selected, and how wide it draws.
type popupMenu struct {
	x, y     float32
	selected int
	width    float32
}

// firstMenuItem is the index of the first selectable row, or 0 when none is.
func firstMenuItem(items []menuItem) int {
	for i, it := range items {
		if it.label != "" && !it.disabled {
			return i
		}
	}
	return 0
}

// nextMenuItem moves from one selectable row to the next in delta direction,
// wrapping around and skipping separators and disabled rows.
func nextMenuItem(items []menuItem, from, delta int) int {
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

// menuKeyEvent applies one key to a popup menu. It reports the chosen row's
// run function and whether the menu should close; up/down skip separators and
// disabled rows, a letter jumps to the next enabled label starting with it,
// Enter chooses, and Escape closes.
func menuKeyEvent(e gfx.KeyEvent, items []menuItem, selected *int) (run func(), closed bool) {
	if len(items) == 0 {
		return nil, true
	}
	*selected = min(max(*selected, 0), len(items)-1)
	switch e.Key {
	case gfx.KeyEscape:
		if e.Repeat {
			return nil, false
		}
		return nil, true
	case gfx.KeyUp:
		// Direction repeats keep moving through the menu.
		*selected = nextMenuItem(items, *selected, -1)
	case gfx.KeyDown:
		*selected = nextMenuItem(items, *selected, 1)
	case gfx.KeyTab:
		if e.Repeat {
			return nil, false
		}
		*selected = nextMenuItem(items, *selected, 1)
	case gfx.KeyEnter:
		if e.Repeat {
			return nil, false
		}
		it := items[*selected]
		if it.label != "" && !it.disabled {
			return it.run, true
		}
		return nil, true
	default:
		if e.Repeat {
			return nil, false
		}
		text := strings.ToLower(e.Text)
		if len([]rune(text)) != 1 {
			return nil, false
		}
		letter := text
		for n := 1; n <= len(items); n++ {
			i := (*selected + n) % len(items)
			it := items[i]
			if it.label != "" && !it.disabled && strings.HasPrefix(strings.ToLower(it.label), letter) {
				*selected = i
				break
			}
		}
	}
	return nil, false
}

// drawMenu paints a popup menu in the overlay layer and handles its backdrop
// and item clicks. It returns the clicked row and whether the menu closed.
// A menu opened from a pointer flips above or left of the pointer when it
// would overflow the window; both modes clamp the box inside the window.
func (w *Window) drawMenu(c *gfx.Canvas, size gfx.Size, m *popupMenu, items []menuItem, scope gfx.Scope, minY float32, flip bool) (chosen int, closed bool) {
	if m == nil || len(items) == 0 {
		return -1, true
	}
	m.selected = min(max(m.selected, 0), len(items)-1)
	width := m.width
	if width <= 0 {
		width = 196
	}
	const rowH float32 = 32
	height := float32(12)
	for _, it := range items {
		if it.label == "" {
			height += 9
		} else {
			height += rowH + 2
		}
	}
	x, y := m.x, m.y
	if flip {
		if x+width > size.Width-6 {
			x -= width
		}
		if y+height > size.Height-6 {
			y -= height
		}
	}
	x = min(max(x, 6), max(float32(6), size.Width-width-6))
	y = min(max(y, minY), max(minY, size.Height-height-6))
	box := gfx.Rect{X: x, Y: y, Width: width, Height: height}
	t := w.chrome()
	c.PushLayer(layOverlay)
	defer c.PopLayer()
	backdrop := scopedID(scope, "backdrop")
	c.HitWithOptions(backdrop, gfx.Rect{Width: size.Width, Height: size.Height}, "", gfx.HitOptions{SkipFocus: true, Backdrop: true})
	if c.Clicked(backdrop) {
		return -1, true
	}
	c.HitWithOptions(scopedID(scope, "card"), box, "", gfx.HitOptions{SkipFocus: true})
	c.Rounded(box, 8, t.card)
	c.RoundedBorder(box, 8, 1, t.border, t.card)
	cy := box.Y + 6
	for i, it := range items {
		if it.label == "" {
			c.Fill(gfx.Rect{X: box.X + 10, Y: cy + 4, Width: box.Width - 20, Height: 1}, t.line)
			cy += 9
			continue
		}
		id := scopedID(scope, "item."+strconv.Itoa(i))
		r := gfx.Rect{X: box.X + 4, Y: cy, Width: box.Width - 8, Height: rowH}
		c.HitWithOptions(id, r, it.label, gfx.HitOptions{Role: gfx.RoleMenuItem, SkipFocus: true, Disabled: it.disabled})
		if !it.disabled && (c.Hovered() == id || i == m.selected) {
			c.Rounded(r, 5, t.hover)
		}
		ink := t.text
		if it.disabled {
			ink = t.muted
		}
		label := gfx.Rect{X: r.X + 8, Y: r.Y, Width: r.Width - 16, Height: r.Height}
		c.Label(it.label, label, gfx.TextStyle{Size: 13, Color: ink})
		if !it.disabled && c.Clicked(id) {
			return i, true
		}
		cy += rowH + 2
	}
	return -1, false
}
