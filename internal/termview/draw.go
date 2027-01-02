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
	base := v.fade(gfx.RGB24(v.Background))
	vertical := func(row padRow, y0, y1 float32) {
		if y1 <= y0 || len(row.spans) == 0 || !extends(row) {
			return
		}
		x := pane.X
		fill := func(x0, x1 float32, col gfx.Color) {
			if x1 > x0 {
				c.Fill(gfx.Rect{X: x0, Y: y0, Width: x1 - x0, Height: y1 - y0}, col)
			}
		}
		for _, sp := range row.spans {
			x0 := bounds.X + float32(sp.x0)*w
			x1 := bounds.X + float32(sp.x1)*w
			if sp.x0 == 0 {
				x0 = pane.X
			}
			if sp.x1 >= cols {
				x1 = pane.X + pane.Width
			}
			if x0 > x {
				fill(x, x0, base)
			}
			if sp.cursor {
				fill(x0, x1, base)
			} else {
				fill(x0, x1, v.fade(color(sp.c)))
			}
			x = max(x, x1)
		}
		if x < pane.X+pane.Width {
			fill(x, pane.X+pane.Width, base)
		}
	}
	vertical(pads[0], pane.Y, bounds.Y)
	vertical(pads[len(pads)-1], bounds.Y+bounds.Height, pane.Y+pane.Height)
}

// drawPaddingBackground paints the pane padding with the palette background,
// skipping only the padding areas that PaddingColor extension fills, so no
// padding pixel receives two semi-transparent layers.
func (v *View) drawPaddingBackground(c *gfx.Canvas, pads []padRow, pane, bounds gfx.Rect, cols, rows int, w, h float32, doExtend, always bool) {
	if pane.Width <= 0 || pane.Height <= 0 {
		return
	}
	base := v.fade(gfx.RGB24(v.Background))
	padL := max(bounds.X-pane.X, 0)
	padR := max(pane.X+pane.Width-(bounds.X+bounds.Width), 0)
	padT := max(bounds.Y-pane.Y, 0)
	padB := max(pane.Y+pane.Height-(bounds.Y+bounds.Height), 0)
	fillTop := func() {
		if padT > 0 {
			c.Fill(gfx.Rect{X: pane.X, Y: pane.Y, Width: pane.Width, Height: padT}, base)
		}
	}
	fillBottom := func() {
		if padB > 0 {
			c.Fill(gfx.Rect{X: pane.X, Y: bounds.Y + bounds.Height, Width: pane.Width, Height: padB}, base)
		}
	}
	if !doExtend || len(pads) == 0 {
		fillTop()
		fillBottom()
		if padL > 0 {
			c.Fill(gfx.Rect{X: pane.X, Y: bounds.Y, Width: padL, Height: bounds.Height}, base)
		}
		if padR > 0 {
			c.Fill(gfx.Rect{X: bounds.X + bounds.Width, Y: bounds.Y, Width: padR, Height: bounds.Height}, base)
		}
		return
	}
	extends := func(row padRow) bool { return always || row.filled }
	if !extends(pads[0]) {
		fillTop()
	}
	if !extends(pads[len(pads)-1]) {
		fillBottom()
	}
	for y := 0; y < rows && y < len(pads); y++ {
		ry := bounds.Y + float32(y)*h
		row := pads[y]
		ext := extends(row) && len(row.spans) > 0
		leftCovered := ext && row.spans[0].x0 == 0 && !row.spans[0].cursor
		rightCovered := ext && row.spans[len(row.spans)-1].x1 >= cols && !row.spans[len(row.spans)-1].cursor
		if padL > 0 && !leftCovered {
			c.Fill(gfx.Rect{X: pane.X, Y: ry, Width: padL, Height: h}, base)
		}
		if padR > 0 && !rightCovered {
			c.Fill(gfx.Rect{X: bounds.X + bounds.Width, Y: ry, Width: padR, Height: h}, base)
		}
	}
	usedBottom := bounds.Y + float32(rows)*h
	if usedBottom < bounds.Y+bounds.Height {
		rem := bounds.Y + bounds.Height - usedBottom
		if padL > 0 {
			c.Fill(gfx.Rect{X: pane.X, Y: usedBottom, Width: padL, Height: rem}, base)
		}
		if padR > 0 {
			c.Fill(gfx.Rect{X: bounds.X + bounds.Width, Y: usedBottom, Width: padR, Height: rem}, base)
		}
	}
}

// drawBackgrounds paints each cell background exactly once (default,
// non-default, selection or search highlight) before the below-text image
// layer, so adjacent background regions never stack their alphas.
func (v *View) drawBackgrounds(c *gfx.Canvas, r *vt.RenderState, colors *vt.Colors, bounds gfx.Rect, cols, rows int, w, h float32, selection uint32, spans []terminal.SearchSpan) {
	r.Rows()
	defaultBG := v.fade(color(colors.Background))
	fill := func(x0, x1, y int, col gfx.Color) {
		if x1 <= x0 {
			return
		}
		rect := gfx.Rect{X: bounds.X + w*float32(x0), Y: bounds.Y + h*float32(y), Width: w * float32(x1-x0), Height: h}
		c.Fill(rect, col)
	}
	for y := 0; r.NextRow() && y < rows; y++ {
		start, end, selected := r.RowSelection()
		cells := r.RowCells()
		runStart, runEnd := 0, 0
		var runColor vt.RGB
		have := false
		flush := func() {
			if have {
				fill(runStart, runEnd, y, v.fade(color(runColor)))
				have = false
			}
		}
		for x := 0; x < cols; {
			bg := colors.Background
			width := 1
			blank := true
			if x < len(cells) {
				cell := cells[x]
				switch cell.Wide {
				case vt.WideChar:
					width = 2
					blank = false
				case vt.SpacerTail, vt.SpacerHead:
					// A wide character's tail or wrapped head is a layout
					// marker, not a colored cell; keep it at the default row
					// background even when selection/search reaches it.
				default:
					blank = false
				}
				if !blank {
					style := cellStyleAt(r, cell, x)
					_, bg, _ = cellColors(style, cell, colors)
				}
			}
			if !blank {
				if selected && x >= start && x <= end {
					bg = selectedBG(selection)
				}
				if searchBG, ok := searchBackgroundAt(spans, y, x); ok {
					bg = searchBG
				}
			}
			if have && bg == runColor && x == runEnd {
				runEnd = min(x+width, cols)
			} else {
				flush()
				runStart, runEnd, runColor, have = x, min(x+width, cols), bg, true
			}
			x += width
		}
		flush()
		if runEnd < cols {
			fill(runEnd, cols, y, defaultBG)
		}
	}
	// Fill the unused grid remainder inside the padded inner rectangle with the
	// render default background once, never stacked over a cell/row layer.
	if remW := bounds.Width - float32(cols)*w; remW > 0 {
		c.Fill(gfx.Rect{X: bounds.X + float32(cols)*w, Y: bounds.Y, Width: remW, Height: bounds.Height}, defaultBG)
	}
	if remH := bounds.Height - float32(rows)*h; remH > 0 {
		c.Fill(gfx.Rect{X: bounds.X, Y: bounds.Y + float32(rows)*h, Width: min(bounds.Width, float32(cols)*w), Height: remH}, defaultBG)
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
// below-text and above-text image layers. Each row is one LabelRuns line
// with a stable row identity; per-row runs/decorations are cached by every
// state that can change them. Search match text uses the match's text color,
// and a block cursor's cell uses the cursor's text color.
func (v *View) drawTexts(c *gfx.Canvas, r *vt.RenderState, colors *vt.Colors, bounds gfx.Rect, cols, rows int, w, h, size float32, selection uint32, spans []terminal.SearchSpan, cursor cursorBlock) {
	if len(v.textCache) != rows {
		v.textCache = make([]cachedTextRow, rows)
	}
	var seen map[uint64]struct{}
	r.Rows()
	for y := 0; r.NextRow() && y < rows; y++ {
		start, end, selected := r.RowSelection()
		cells := r.RowCells()
		key := v.hashTextRow(colors, cells, cols, y, w, h, size, selection, spans, cursor, start, end, selected, r)
		entry := &v.textCache[y]
		if !entry.valid || entry.key != key {
			entry.line = v.buildTextRow(colors, cells, cols, y, selection, spans, cursor, start, end, selected, r)
			entry.key = key
			entry.valid = true
			v.textBuilds++
		}
		line := &entry.line
		rowRect := gfx.Rect{X: bounds.X, Y: bounds.Y + h*float32(y), Width: w * float32(cols), Height: h}
		if line.hasText && len(line.runs) > 0 {
			if seen == nil {
				seen = make(map[uint64]struct{})
			}
			id := textIdentityItem(r.RowID().Key(), y, seen)
			ts := gfx.TextStyle{Mono: true, MonoFace: v.Face, Weight: v.Weight, Size: size, Color: line.runs[0].Color}
			c.LabelRunsWithIdentity(gfx.TextIdentity{Owner: v.textIdentityOwner(), Item: id}, line.value, rowRect, ts, w, line.runs)
		}
		v.drawDecos(c, line, bounds, w, h, size, rowRect.Y, v.scale)
	}
}

// drawHover draws the link hover underline after the above-text images, as
// Ghostty does, so a z>=0 image cannot hide it.
func (v *View) drawHover(c *gfx.Canvas, bounds gfx.Rect, cols, rows int, w, h float32) {
	if !v.hoverActive {
		return
	}
	ink := v.fade(gfx.RGB(0x4d, 0xa6, 0xff))
	segments := v.hoverSegments
	if len(segments) == 0 && v.hoverRow >= 0 && v.hoverRow < rows {
		segments = []linkSegment{{row: v.hoverRow, x0: v.hoverStart, x1: v.hoverEnd}}
	}
	for _, seg := range segments {
		if seg.row < 0 || seg.row >= rows {
			continue
		}
		x0, x1 := max(seg.x0, 0), min(seg.x1, cols-1)
		if x0 > x1 {
			continue
		}
		rect := gfx.Rect{X: bounds.X + w*float32(x0), Y: bounds.Y + h*float32(seg.row), Width: w * float32(x1-x0+1), Height: h}
		line := gfx.Rect{X: rect.X, Y: rect.Y + h - 2, Width: rect.Width, Height: 1}
		c.Fill(line, ink)
	}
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
	v.foreground, v.colorsSet = colors.Foreground, true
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
	}
	v.drawPaddingBackground(c, pads, pane, bounds, cols, rows, w, h, doExtend, always)
	if doExtend {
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

	v.drawBackgrounds(c, r, &colors, bounds, cols, rows, w, h, selection, spans)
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
