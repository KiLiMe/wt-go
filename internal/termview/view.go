// Package termview paints Ghostty cells and routes Viva events to a session.
package termview

import (
	"math"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"

	"wtgo/internal/terminal"
	"wtgo/internal/terminal/vt"
)

// LinkSettings are the link switches the settings hold, copied into the view
// so that termview does not depend on the store.
type LinkSettings struct {
	Open    bool
	Program bool
	URL     bool
	Path    bool
	Hover   bool
}

type View struct {
	Background         uint32
	Face               gfx.MonoFace
	Weight, LineHeight float32
	Selection          uint32
	Session            *terminal.Session
	FontSize           float32
	Opacity            float32
	MinimumContrast    float32
	CopyOnSelect       bool
	Links              LinkSettings
	PointerText        bool
	// RightClick and RightClickPriority are copied from the settings when the
	// terminal is made: they are the tab's own pointer policy, as the docs say
	// a new tab takes them.
	RightClick         string
	RightClickPriority bool
	PaddingColor       string
	PaddingX, PaddingY float32
	// StartDir is where the pane started, the fallback directory for a
	// relative path link when the shell reported none.
	StartDir string
	// OnOpenLink receives a link the user clicked: "program", "url" or
	// "path", the link text, and the directory to resolve a relative path in.
	OnOpenLink func(kind, link, dir string)

	bounds             gfx.Rect
	cursor             gfx.Rect
	wheel              float32
	err                error
	cellW, cellH       float32
	pointerX, pointerY float32
	pointerIn          bool
	pointerMods        gfx.Modifiers
	pressed, moved     bool
	pressX, pressY     float32
	hoverKind          string
	hoverText          string
	hoverRow           int
	hoverStart         int
	hoverEnd           int
	hoverActive        bool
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
	c.HitWithOptions(id, bounds, "Terminal", gfx.HitOptions{Role: gfx.RoleTerminal, Cursor: v.Cursor()})
	c.RequestFocusOnce(id)
	if e, ok := c.PointerOn(id); ok {
		v.Pointer(e)
		c.RequestFrame()
	}
	v.Paint(c, bounds, true)
}

// CellSize is the cell advance the last frame drew with.
func (v *View) CellSize() (width, height float32) { return v.cellW, v.cellH }

// InnerBounds is the grid rectangle inside the pane's padding.
func (v *View) InnerBounds() gfx.Rect { return v.bounds }

func (v *View) opacity() float32 {
	if v.Opacity <= 0 {
		return 1
	}
	if v.Opacity > 1 {
		return 1
	}
	return v.Opacity
}

func (v *View) fade(c gfx.Color) gfx.Color {
	if o := v.opacity(); o < 1 {
		c.Alpha *= o
	}
	return c
}

func (v *View) Paint(c *gfx.Canvas, bounds gfx.Rect, focused bool) {
	if bounds.Width <= 0 || bounds.Height <= 0 {
		return
	}
	// The pane fills its whole room; the grid is inset by the padding setting.
	c.Fill(bounds, v.fade(gfx.RGB24(v.Background)))
	inner := bounds
	inner.X += v.PaddingX
	inner.Y += v.PaddingY
	inner.Width -= 2 * v.PaddingX
	inner.Height -= 2 * v.PaddingY
	if inner.Width <= 0 || inner.Height <= 0 {
		return
	}
	v.bounds = inner
	c.Clip(bounds)
	defer c.Unclip()
	w, h := c.MonoCellSize(v.FontSize, v.Face)
	if v.LineHeight > 0 {
		h = max(1, float32(math.Round(float64(v.FontSize*v.LineHeight))))
	}
	v.cellW, v.cellH = w, h
	cols, rows := max(1, int(inner.Width/w)), max(1, int(inner.Height/h))
	err := v.Session.Resize(cols, rows, int(math.Round(float64(w))), int(math.Round(float64(h))))
	frame, frameErr := v.Session.Frame()
	if err == nil {
		err = frameErr
	}
	v.updateHover(cols, rows)
	if err != nil {
		v.err = err
	} else {
		v.cursor = v.draw(c, frame, inner, bounds, w, h, focused)
	}
	if v.err != nil || v.Session.Ended() {
		msg := "[process exited]"
		if v.err != nil {
			msg = v.err.Error()
		}
		line := gfx.Rect{X: inner.X, Y: inner.Y + inner.Height - h, Width: inner.Width, Height: h}
		c.Fill(line, v.fade(gfx.RGB24(0x323640)))
		c.Label(msg, line, gfx.TextStyle{Size: v.FontSize, Color: v.fade(gfx.RGB24(0xffffff))})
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

// adjustContrast moves fg toward white or black until it reads on bg at the
// minimum ratio. A zero minimum leaves every color as the program painted it.
func adjustContrast(fg, bg gfx.Color, min float32) gfx.Color {
	if min <= 0 || ratio(fg, bg) >= float64(min) {
		return fg
	}
	target := gfx.RGB(255, 255, 255)
	if luminanceOf(bg) > .5 {
		target = gfx.RGB(0, 0, 0)
	}
	low, high := float32(0), float32(1)
	best := target
	for range 12 {
		mid := (low + high) / 2
		try := fg.Mix(target, mid)
		if ratio(try, bg) >= float64(min) {
			best = try
			high = mid
		} else {
			low = mid
		}
	}
	best.Alpha = fg.Alpha
	return best
}

func ratio(a, b gfx.Color) float64 {
	la, lb := luminanceOf(a), luminanceOf(b)
	if la < lb {
		la, lb = lb, la
	}
	return (la + .05) / (lb + .05)
}

func luminanceOf(c gfx.Color) float64 {
	lin := func(v float32) float64 {
		f := float64(v)
		if f <= .04045 {
			return f / 12.92
		}
		return math.Pow((f+.055)/1.055, 2.4)
	}
	return .2126*lin(c.Red) + .7152*lin(c.Green) + .0722*lin(c.Blue)
}

func (v *View) draw(c *gfx.Canvas, r *vt.RenderState, bounds, pane gfx.Rect, w, h float32, focused bool) gfx.Rect {
	size, selection := v.FontSize, v.Selection
	colors := r.Colors()
	c.Fill(bounds, v.fade(color(colors.Background)))
	cur := r.Cursor()
	cursor := gfx.Rect{X: bounds.X + float32(cur.X)*w, Y: bounds.Y + float32(cur.Y)*h, Width: w, Height: h}
	cols, rows := max(1, int(bounds.Width/w)), max(1, int(bounds.Height/h))
	var top, bottom, left, right []gfx.Color
	extend := v.PaddingColor == "extend" || v.PaddingColor == "always"
	if extend && (v.PaddingX > 0 || v.PaddingY > 0) {
		top = make([]gfx.Color, cols)
		bottom = make([]gfx.Color, cols)
		left = make([]gfx.Color, rows)
		right = make([]gfx.Color, rows)
	}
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
			if extend {
				col := color(bg)
				if y == 0 {
					top[min(x, len(top)-1)] = col
					if cell.Wide == vt.WideChar && x+1 < len(top) {
						top[x+1] = col
					}
				}
				if y == rows-1 {
					bottom[min(x, len(bottom)-1)] = col
					if cell.Wide == vt.WideChar && x+1 < len(bottom) {
						bottom[x+1] = col
					}
				}
				if x == 0 && y < len(left) {
					left[y] = col
				}
				if x == cols-1 && y < len(right) {
					right[y] = col
				}
			}
			if bg != colors.Background {
				c.Fill(rect, v.fade(color(bg)))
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
				ts := gfx.TextStyle{Mono: true, MonoFace: v.Face, Weight: v.Weight, Size: size, Color: v.fade(color(fg)), Italic: style.Italic}
				ts.Color = v.fade(adjustContrast(ts.Color, v.fade(color(bg)), v.MinimumContrast))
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
					c.Fill(line, v.fade(color(resolve(style.UnderlineColor, &colors.Palette, fg))))
				}
				if style.Strikethrough {
					line.Y = rect.Y + h/2
					c.Fill(line, v.fade(color(fg)))
				}
			}
			if v.hoverActive && y == v.hoverRow && x >= v.hoverStart && x <= v.hoverEnd {
				line := gfx.Rect{X: rect.X, Y: rect.Y + h - 2, Width: rect.Width, Height: 1}
				c.Fill(line, v.fade(gfx.RGB(0x4d, 0xa6, 0xff)))
			}
		}
	}
	if extend {
		padL := bounds.X - pane.X
		padT := bounds.Y - pane.Y
		padR := pane.X + pane.Width - (bounds.X + bounds.Width)
		padB := pane.Y + pane.Height - (bounds.Y + bounds.Height)
		bg := v.fade(color(colors.Background))
		get := func(list []gfx.Color, i int) gfx.Color {
			if i >= 0 && i < len(list) {
				return v.fade(list[i])
			}
			return bg
		}
		for x := 0; x < cols; x++ {
			rx := bounds.X + w*float32(x)
			if padT > 0 {
				c.Fill(gfx.Rect{X: rx, Y: pane.Y, Width: w, Height: padT}, get(top, x))
			}
			if padB > 0 {
				c.Fill(gfx.Rect{X: rx, Y: bounds.Y + bounds.Height, Width: w, Height: padB}, get(bottom, x))
			}
		}
		for y := 0; y < rows; y++ {
			ry := bounds.Y + h*float32(y)
			if padL > 0 {
				c.Fill(gfx.Rect{X: pane.X, Y: ry, Width: padL, Height: h}, get(left, y))
			}
			if padR > 0 {
				c.Fill(gfx.Rect{X: bounds.X + bounds.Width, Y: ry, Width: padR, Height: h}, get(right, y))
			}
		}
		if padL > 0 && padT > 0 {
			c.Fill(gfx.Rect{X: pane.X, Y: pane.Y, Width: padL, Height: padT}, get(top, 0))
		}
		if padR > 0 && padT > 0 {
			c.Fill(gfx.Rect{X: bounds.X + bounds.Width, Y: pane.Y, Width: padR, Height: padT}, get(top, len(top)-1))
		}
		if padL > 0 && padB > 0 {
			c.Fill(gfx.Rect{X: pane.X, Y: bounds.Y + bounds.Height, Width: padL, Height: padB}, get(bottom, 0))
		}
		if padR > 0 && padB > 0 {
			c.Fill(gfx.Rect{X: bounds.X + bounds.Width, Y: bounds.Y + bounds.Height, Width: padR, Height: padB}, get(bottom, len(bottom)-1))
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
			c.Border(bar, 1, v.fade(color(ink)), gfx.RGBA(0, 0, 0, 0))
		case vt.CursorBlock:
			c.Fill(bar, v.fade(gfx.RGBA(ink.R, ink.G, ink.B, .65)))
		default:
			c.Fill(bar, v.fade(color(ink)))
		}
	}
	return cursor
}
