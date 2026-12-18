// Package termview paints Ghostty cells and routes Viva events to a session.
package termview

import (
	"math"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"

	"wtgo/internal/terminal"
	"wtgo/internal/terminal/vt"
)

type View struct {
	Background         uint32
	Face               gfx.MonoFace
	Weight, LineHeight float32
	Selection          uint32
	Session            *terminal.Session
	FontSize           float32
	bounds             gfx.Rect
	cursor             gfx.Rect
	wheel              float32
	err                error
}

func (v *View) Config(inv *app.Invalidator) app.Config {
	if v.FontSize <= 0 {
		v.FontSize = 15
	}
	return app.Config{Title: "wt-go", Width: 960, Height: 600, Invalidator: inv, Paint: v.paint, OnKey: v.Key, TextInput: v.Text, OnScroll: v.Scroll}
}

func (v *View) Scroll(e gfx.ScrollEvent) gfx.EventResult {
	v.wheel += e.DeltaY / max(1, v.cursor.Height)
	n := int(v.wheel)
	v.wheel -= float32(n)
	if n != 0 {
		v.err = v.Session.Wheel(n, modifiers(e.Modifiers), e.X-v.bounds.X, e.Y-v.bounds.Y)
	}
	return gfx.EventResult{Handled: true, Repaint: n != 0}
}

func (v *View) paint(c *gfx.Canvas, size gfx.Size) {
	bounds := gfx.Rect{Width: size.Width, Height: size.Height}
	id := gfx.Item(1)
	c.HitWithOptions(id, bounds, "Terminal", gfx.HitOptions{Role: gfx.RoleTerminal})
	c.RequestFocusOnce(id)
	if e, ok := c.PointerOn(id); ok {
		v.Pointer(e)
		c.RequestFrame()
	}
	v.Paint(c, bounds, true)
}

func (v *View) Paint(c *gfx.Canvas, bounds gfx.Rect, focused bool) {
	if bounds.Width <= 0 || bounds.Height <= 0 {
		return
	}
	v.bounds = bounds
	c.Clip(bounds)
	defer c.Unclip()
	w, h := c.MonoCellSize(v.FontSize, v.Face)
	if v.LineHeight > 0 {
		h = max(1, float32(math.Round(float64(v.FontSize*v.LineHeight))))
	}
	cols, rows := max(1, int(bounds.Width/w)), max(1, int(bounds.Height/h))
	err := v.Session.Resize(cols, rows, int(math.Round(float64(w))), int(math.Round(float64(h))))
	frame, frameErr := v.Session.Frame()
	if err == nil {
		err = frameErr
	}
	if err != nil {
		v.err = err
	} else {
		v.cursor = v.draw(c, frame, bounds, w, h, focused)
	}
	if v.err != nil || v.Session.Ended() {
		msg := "[process exited]"
		if v.err != nil {
			msg = v.err.Error()
		}
		line := gfx.Rect{X: bounds.X, Y: bounds.Y + bounds.Height - h, Width: bounds.Width, Height: h}
		c.Fill(line, gfx.RGB24(0x323640))
		c.Label(msg, line, gfx.TextStyle{Size: v.FontSize, Color: gfx.RGB24(0xffffff)})
	}
}

func color(rgb vt.RGB) gfx.Color { return gfx.RGB(rgb.R, rgb.G, rgb.B) }

func resolve(c vt.Color, palette *[256]vt.RGB, fallback vt.RGB) vt.RGB {
	switch c.Kind {
	case 1:
		return palette[c.Index]
	case 2:
		return c.RGB
	}
	return fallback
}

func (v *View) draw(c *gfx.Canvas, r *vt.RenderState, bounds gfx.Rect, w, h float32, focused bool) gfx.Rect {
	size, selection := v.FontSize, v.Selection
	colors := r.Colors()
	c.Fill(bounds, color(colors.Background))
	cur := r.Cursor()
	cursor := gfx.Rect{X: bounds.X + float32(cur.X)*w, Y: bounds.Y + float32(cur.Y)*h, Width: w, Height: h}
	r.Rows()
	var marks []rune
	for y := 0; r.NextRow(); y++ {
		start, end, selected := r.RowSelection()
		for x, cell := range r.RowCells() {
			if cell.Wide == vt.SpacerTail || cell.Wide == vt.SpacerHead {
				continue
			}
			rect := gfx.Rect{X: bounds.X + w*float32(x), Y: bounds.Y + h*float32(y), Width: w, Height: h}
			if cell.Wide == vt.WideChar {
				rect.Width *= 2
			}
			var style vt.Style
			if cell.Style != 0 {
				style = r.CellStyle(x)
			}
			fg, bg := resolve(style.FG, &colors.Palette, colors.Foreground), resolve(style.BG, &colors.Palette, colors.Background)
			if cell.HasBackground {
				bg = cell.Background
				if cell.Palette {
					bg = colors.Palette[bg.R]
				}
			}
			if style.Inverse {
				fg, bg = bg, fg
			}
			if selected && x >= start && x <= end {
				bg = vt.RGB{R: uint8(selection >> 16), G: uint8(selection >> 8), B: uint8(selection)}
				fg = vt.RGB{R: 255, G: 255, B: 255}
			}
			if bg != colors.Background {
				c.Fill(rect, color(bg))
			}
			if style.Invisible {
				continue
			}
			if cell.Codepoint != 0 && cell.Codepoint != ' ' {
				text := string(cell.Codepoint)
				if cell.Grapheme {
					marks = r.CellGraphemes(x, marks[:0])
					text = string(marks)
				}
				ts := gfx.TextStyle{Mono: true, MonoFace: v.Face, Weight: v.Weight, Size: size, Color: color(fg), Italic: style.Italic}
				if style.Bold {
					ts.Weight = min(900, max(700, v.Weight+300))
				}
				c.Label(text, rect, ts)
			}
			if style.Underline != 0 || style.Strikethrough {
				line := rect
				line.Height = 1
				if style.Underline != 0 {
					line.Y += h - 2
					c.Fill(line, color(resolve(style.UnderlineColor, &colors.Palette, fg)))
				}
				if style.Strikethrough {
					line.Y = rect.Y + h/2
					c.Fill(line, color(fg))
				}
			}
		}
	}
	if focused && cur.Visible && cur.InView {
		bar := cursor
		switch cur.Style {
		case vt.CursorUnderline:
			bar.Y += bar.Height - 2
			bar.Height = 2
		case vt.CursorBar:
			bar.Width = 2
		}
		ink := colors.Foreground
		if colors.HasCursor {
			ink = colors.Cursor
		}
		switch cur.Style {
		case vt.CursorBlockHollow:
			c.Border(bar, 1, color(ink), gfx.RGBA(0, 0, 0, 0))
		case vt.CursorBlock:
			c.Fill(bar, gfx.RGBA(ink.R, ink.G, ink.B, .65))
		default:
			c.Fill(bar, color(ink))
		}
	}
	return cursor
}
