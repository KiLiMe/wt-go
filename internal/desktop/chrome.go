package desktop

import (
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"

	"vivaterm/locales"
)

// chrome is the window palette the strip and the pages draw with. It is
// resolved in theme.go and kept on the window so that a frame does not parse a
// scheme for every control.
func (w *Window) chrome() chrome { return w.ui }

func (w *Window) captionStyle() app.WindowControlsStyle {
	t := w.chrome()
	return app.WindowControlsStyle{Foreground: t.text, Hover: t.hover, Pressed: t.line, Minimize: locales.Minimize(), Maximize: locales.Maximize(), Restore: locales.Restore(), CloseName: locales.CloseWindow()}
}

// icon draws a 16 DIP icon in a 26 DIP button and reports its click. It is
// kept for the compact square controls outside the tab layout.
func (t chrome) icon(c *gfx.Canvas, id gfx.ID, x, y, width float32, label string, ic gfx.Icon) bool {
	r := gfx.Rect{X: x, Y: y, Width: width, Height: 26}
	c.HitWithOptions(id, r, label, gfx.HitOptions{Role: gfx.RoleButton, SkipFocus: true})
	if c.Hovered() == id {
		c.Rounded(r, 5, t.hover)
	}
	c.DrawIcon(ic, gfx.Rect{X: x + (width-16)/2, Y: y + 5, Width: 16, Height: 16}, t.text)
	return c.Clicked(id)
}
