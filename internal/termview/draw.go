package termview

import (
	"github.com/vivaui/viva/gfx"

	"vivaterm/internal/terminal"
	"vivaterm/internal/terminal/vt"
)

func cellStyleAt(r *vt.RenderState, cell vt.Cell, x int) vt.Style {
	if cell.Style != 0 {
		return r.CellStyle(x)
	}
	return vt.Style{}
}

func cellColors(style vt.Style, cell vt.Cell, colors *vt.Colors) (fg, bg vt.RGB, hasBg bool) {
	fg = resolve(style.FG, &colors.Palette, colors.Foreground)
	bg = resolve(style.BG, &colors.Palette, colors.Background)
	hasBg = style.BG.Kind != 0
	if cell.HasBackground {
		bg = cell.Background
		if cell.Palette {
			bg = colors.Palette[bg.R]
		}
		hasBg = true
	}
	if style.Inverse {
		fg, bg = bg, fg
		hasBg = true
	}
	return fg, bg, hasBg
}

func selectedBG(selection uint32) vt.RGB {
	return vt.RGB{R: uint8(selection >> 16), G: uint8(selection >> 8), B: uint8(selection)}
}

// computePads reads the rows for PaddingColor extend/always before the image
// layers are drawn, because padding extension belongs below the first image
// layer just as cell backgrounds do.
func (v *View) computePads(r *vt.RenderState, colors *vt.Colors, cols, rows int) []padRow {
	pads := make([]padRow, rows)
	r.Rows()
	for y := 0; r.NextRow() && y < rows; y++ {
		row := padRow{filled: true}
		cells := r.RowCells()
		for x := 0; x < len(cells) && x < cols; x++ {
			cell := cells[x]
			if cell.Wide == vt.SpacerTail || cell.Wide == vt.SpacerHead {
				continue
			}
			width := 1
			if cell.Wide == vt.WideChar {
				width = 2
			}
			style := cellStyleAt(r, cell, x)
			_, bg, hasBg := cellColors(style, cell, colors)
			if !hasBg || bg == colors.Background {
				row.filled = false
			}
			x1 := min(x+width, cols)
			if n := len(row.spans); n > 0 && row.spans[n-1].x1 == x && row.spans[n-1].c == bg {
				row.spans[n-1].x1 = x1
				row.spans[n-1].cursor = false
			} else {
				row.spans = append(row.spans, padSpan{x0: x, x1: x1, c: bg, cursor: style.Inverse})
			}
		}
		pads[y] = row
	}
	return pads
}

func (v *View) drawPadExtension(c *gfx.Canvas, pads []padRow, pane, bounds gfx.Rect, cols, rows int, w, h float32, always bool) {
	if len(pads) == 0 {
		return
	}
	padL := bounds.X - pane.X
	padR := pane.X + pane.Width - (bounds.X + bounds.Width)
	extends := func(row padRow) bool { return always || row.filled }
	for y, row := range pads {
		if len(row.spans) == 0 || !extends(row) {
			continue
		}
		ry := bounds.Y + h*float32(y)
		if first := row.spans[0]; first.x0 == 0 && !first.cursor && padL > 0 {
			c.Fill(gfx.Rect{X: pane.X, Y: ry, Width: padL, Height: h}, v.fade(color(first.c)))
		}
		if last := row.spans[len(row.spans)-1]; last.x1 >= cols && !last.cursor && padR > 0 {
			c.Fill(gfx.Rect{X: bounds.X + bounds.Width, Y: ry, Width: padR, Height: h}, v.fade(color(last.c)))
		}
	}
	vertical := func(row padRow, y0, y1 float32) {
		if y1 <= y0 || len(row.spans) == 0 || !extends(row) {
			return
		}
		for _, sp := range row.spans {
			if sp.cursor {
				continue
			}
			x0 := bounds.X + float32(sp.x0)*w
			x1 := bounds.X + float32(sp.x1)*w
			if sp.x0 == 0 {
				x0 = pane.X
			}
			if sp.x1 >= cols {
				x1 = pane.X + pane.Width
			}
			c.Fill(gfx.Rect{X: x0, Y: y0, Width: x1 - x0, Height: y1 - y0}, v.fade(color(sp.c)))
		}
	}
	vertical(pads[0], pane.Y, bounds.Y)
	vertical(pads[len(pads)-1], bounds.Y+float32(rows)*h, pane.Y+pane.Height)
}

// drawBackgrounds draws every cell background and selection highlight in one
// pass, before the below-text image layer.
func (v *View) drawBackgrounds(c *gfx.Canvas, r *vt.RenderState, colors *vt.Colors, bounds gfx.Rect, cols, rows int, w, h float32, selection uint32) {
	r.Rows()
	for y := 0; r.NextRow() && y < rows; y++ {
		start, end, selected := r.RowSelection()
		cells := r.RowCells()
		for x := 0; x < len(cells) && x < cols; x++ {
			cell := cells[x]
			if cell.Wide == vt.SpacerTail || cell.Wide == vt.SpacerHead {
				continue
			}
			width := 1
			if cell.Wide == vt.WideChar {
				width = 2
			}
			style := cellStyleAt(r, cell, x)
			_, bg, _ := cellColors(style, cell, colors)
			if selected && x >= start && x <= end {
				bg = selectedBG(selection)
			}
			if bg != colors.Background {
				rect := gfx.Rect{X: bounds.X + w*float32(x), Y: bounds.Y + h*float32(y), Width: w * float32(width), Height: h}
				c.Fill(rect, v.fade(color(bg)))
			}
		}
	}
}

// cursorBlock describes the cell under a filled block cursor so text drawn
// there uses the cursor's text color instead of the cell's.
type cursorBlock struct {
	active      bool
	row, x0, x1 int
	fg, bg      vt.RGB
}

// wideCellAt reports whether the cell at x of row is the first half of a
// wide character.
func wideCellAt(r *vt.RenderState, row, x int) bool {
	r.Rows()
	for y := 0; r.NextRow(); y++ {
		if y != row {
			continue
		}
		cells := r.RowCells()
		return x >= 0 && x < len(cells) && cells[x].Wide == vt.WideChar
	}
	return false
}

// cursorGeometry returns the cursor's logical rectangle and cells, widening
// for a wide character and moving off its tail half as Ghostty does.
func cursorGeometry(r *vt.RenderState, cur vt.Cursor, bounds gfx.Rect, w, h float32) (gfx.Rect, int, int, int) {
	x := cur.X
	if cur.WideTail && x > 0 {
		x--
	}
	x1 := x
	if wideCellAt(r, cur.Y, x) {
		x1 = x + 1
	}
	return gfx.Rect{X: bounds.X + float32(x)*w, Y: bounds.Y + float32(cur.Y)*h, Width: w * float32(x1-x+1), Height: h}, cur.Y, x, x1
}

// drawTexts draws cell text, underlines and strikethrough between the
// below-text and above-text image layers. Search match text uses the match's
// text color, and a block cursor's cell uses the cursor's text color.
func (v *View) drawTexts(c *gfx.Canvas, r *vt.RenderState, colors *vt.Colors, bounds gfx.Rect, cols, rows int, w, h, size float32, selection uint32, spans []terminal.SearchSpan, cursor cursorBlock) {
	var marks []rune
	r.Rows()
	for y := 0; r.NextRow() && y < rows; y++ {
		start, end, selected := r.RowSelection()
		cells := r.RowCells()
		for x := 0; x < len(cells) && x < cols; x++ {
			cell := cells[x]
			if cell.Wide == vt.SpacerTail || cell.Wide == vt.SpacerHead {
				continue
			}
			width := 1
			if cell.Wide == vt.WideChar {
				width = 2
			}
			rect := gfx.Rect{X: bounds.X + w*float32(x), Y: bounds.Y + h*float32(y), Width: w * float32(width), Height: h}
			style := cellStyleAt(r, cell, x)
			fg, bg, _ := cellColors(style, cell, colors)
			if selected && x >= start && x <= end {
				bg = selectedBG(selection)
				fg = vt.RGB{R: 255, G: 255, B: 255}
			}
			if sp, ok := searchSpanAt(spans, y, x); ok {
				bg, fg = searchRGB(sp.Selected)
			}
			glyphFG, glyphBG := fg, bg
			if cursor.active && y == cursor.row && x >= cursor.x0 && x <= cursor.x1 {
				glyphFG, glyphBG = cursor.fg, cursor.bg
			}
			if style.Invisible {
				continue
			}
			placeholder := cell.Codepoint == placeholderRune
			if cell.Codepoint != 0 && cell.Codepoint != ' ' && !placeholder {
				text := string(cell.Codepoint)
				if cell.Grapheme {
					marks = r.CellGraphemes(x, marks[:0])
					text = string(marks)
				}
				ts := gfx.TextStyle{Mono: true, MonoFace: v.Face, Weight: v.Weight, Size: size, Color: v.fade(color(glyphFG)), Italic: style.Italic}
				ts.Color = v.fade(adjustContrast(ts.Color, v.fade(color(glyphBG)), v.MinimumContrast))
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
		}
	}
}

// drawHover draws the link hover underline after the above-text images, as
// Ghostty does, so a z>=0 image cannot hide it.
func (v *View) drawHover(c *gfx.Canvas, bounds gfx.Rect, cols, rows int, w, h float32) {
	if !v.hoverActive || v.hoverRow < 0 || v.hoverRow >= rows {
		return
	}
	x0, x1 := max(v.hoverStart, 0), min(v.hoverEnd, cols-1)
	if x0 > x1 {
		return
	}
	rect := gfx.Rect{X: bounds.X + w*float32(x0), Y: bounds.Y + h*float32(v.hoverRow), Width: w * float32(x1-x0+1), Height: h}
	line := gfx.Rect{X: rect.X, Y: rect.Y + h - 2, Width: rect.Width, Height: 1}
	c.Fill(line, v.fade(gfx.RGB(0x4d, 0xa6, 0xff)))
}

func cursorInk(colors *vt.Colors) vt.RGB {
	if colors.HasCursor {
		return colors.Cursor
	}
	return colors.Foreground
}

// drawBlockCursor fills the block cursor behind cell text, as Ghostty does;
// the text is drawn on top in the cursor's text color.
func (v *View) drawBlockCursor(c *gfx.Canvas, bar gfx.Rect, colors *vt.Colors) {
	c.Fill(bar, v.fade(color(cursorInk(colors))))
}

// drawCursor draws the non-block cursor styles after the above-text images
// and link hover, as Ghostty does.
func (v *View) drawCursor(c *gfx.Canvas, bar gfx.Rect, style vt.CursorStyle, colors *vt.Colors) {
	switch style {
	case vt.CursorUnderline:
		bar.Y += bar.Height - 2
		bar.Height = 2
	case vt.CursorBar:
		bar.Width = 2
	}
	ink := cursorInk(colors)
	switch style {
	case vt.CursorBlockHollow:
		c.Border(bar, 1, v.fade(color(ink)), gfx.RGBA(0, 0, 0, 0))
	default:
		c.Fill(bar, v.fade(color(ink)))
	}
}

// draw draws the frame in Ghostty's layer order: background and padding,
// images below backgrounds, cell backgrounds and selection, search match
// highlights, images below text, block cursor fill, text and decorations,
// images above text, link hover, non-block cursor, then the scrollbar.
func (v *View) draw(c *gfx.Canvas, r *vt.RenderState, bounds, pane gfx.Rect, w, h float32, focused bool) gfx.Rect {
	size, selection := v.EffectiveFontSize(), v.Selection
	colors := r.Colors()
	c.Fill(bounds, v.fade(color(colors.Background)))
	cur := r.Cursor()
	cursor := gfx.Rect{X: bounds.X + float32(cur.X)*w, Y: bounds.Y + float32(cur.Y)*h, Width: w, Height: h}
	cols, rows := max(1, int(bounds.Width/w)), max(1, int(bounds.Height/h))
	extend := v.PaddingColor == "extend" || v.PaddingColor == "always"
	always := v.PaddingColor == "always"
	doExtend := extend && (v.PaddingX > 0 || v.PaddingY > 0)

	v.readImages()
	var pads []padRow
	if doExtend {
		pads = v.computePads(r, &colors, cols, rows)
		v.drawPadExtension(c, pads, pane, bounds, cols, rows, w, h, always)
	}
	if len(v.virtual) > 0 {
		v.collectHolders(r, cols, rows)
	}
	cursor, cRow, cX0, cX1 := cursorGeometry(r, cur, bounds, w, h)
	var spans []terminal.SearchSpan
	if v.Session != nil {
		spans = v.Session.SearchSpans(cols, rows)
	}
	grid := gfx.Rect{X: bounds.X, Y: bounds.Y, Width: float32(cols) * w, Height: float32(rows) * h}
	v.drawImages(c, imageLayerBelowBackground, grid)

	v.drawBackgrounds(c, r, &colors, bounds, cols, rows, w, h, selection)
	v.drawSearchHighlights(c, spans, bounds, w, h)
	v.drawImages(c, imageLayerBelowText, grid)

	showCursor := cur.Visible && cur.InView
	v.blinkHidden = false
	v.blinkPending = false
	if showCursor && focused && cur.Blinking && c.WindowActive() && c.HasClock() && !v.Session.Ended() {
		if !v.blinkFocused {
			v.blinkFocused = true
			v.blinkStart = c.Now()
		}
		since := max(c.Now()-v.blinkStart, 0)
		phase := since % (2 * cursorBlinkPeriod)
		v.blinkHidden = phase >= cursorBlinkPeriod
		c.RequestFrameIn(cursorBlinkPeriod - phase%cursorBlinkPeriod)
		v.blinkPending = true
		showCursor = !v.blinkHidden
	} else {
		v.blinkFocused = false
	}
	style := cur.Style
	if !focused && style == vt.CursorBlock {
		style = vt.CursorBlockHollow
	}
	block := cursorBlock{}
	if showCursor && style == vt.CursorBlock {
		v.drawBlockCursor(c, cursor, &colors)
		block = cursorBlock{active: true, row: cRow, x0: cX0, x1: cX1, fg: colors.Background, bg: cursorInk(&colors)}
	}

	v.drawTexts(c, r, &colors, bounds, cols, rows, w, h, size, selection, spans, block)
	v.drawImages(c, imageLayerAboveText, grid)
	v.drawHover(c, bounds, cols, rows, w, h)
	if showCursor && style != vt.CursorBlock {
		v.drawCursor(c, cursor, style, &colors)
	}
	if v.Session != nil {
		v.drawScrollbar(c, pane, &colors)
	}
	return cursor
}
