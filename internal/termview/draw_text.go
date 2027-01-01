package termview

import (
	"math"
	"strings"
	"sync/atomic"

	"github.com/vivaui/viva/gfx"

	"vivaterm/internal/terminal"
	"vivaterm/internal/terminal/vt"
)

// nextTextOwner assigns each View a distinct owner for Viva's retained text
// cache, so labels of different panes can never share a TextIdentity.
var nextTextOwner atomic.Uint32

// Decoration kinds stored on a row and drawn as geometry after its text.
const (
	decoStrike   = 6
	decoOverline = 7
)

type textDeco struct {
	x0, x1 int
	kind   int
	color  gfx.Color
}

type textRow struct {
	value   string
	runs    []gfx.TextRun
	decos   []textDeco
	hasText bool
}

type cachedTextRow struct {
	key   uint64
	valid bool
	line  textRow
}

// isShapeCell reports whether a cell holds a shape Viva draws as geometry or
// one of the box/Powerline/legacy ranges from the legacy terminal; those keep
// their program color under minimumContrast, as in Ghostty and the legacy view.
func isShapeCell(r rune) bool {
	if gfx.IsCellGlyph(r) {
		return true
	}
	return 0x2500 <= r && r <= 0x259f || 0x1fb00 <= r && r <= 0x1fbff || 0xe0b0 <= r && r <= 0xe0d7
}

type textCell struct {
	skip        bool
	invisible   bool
	placeholder bool
	width       int
	text        string
	shape       bool
	color       gfx.Color // glyph/box color after shape, Faint, contrast, overlays and block cursor
	decoColor   gfx.Color // strike/overline color after contrast/Faint and selection/search overlays
	weight      float32
	italic      bool
	underline   int
	ulColor     gfx.Color // underline color after explicit/default and selection/search overlays
	strike      bool
	over        bool
}

// cellText resolves a cell's display text, colors and decorations in the
// legacy order: resolve FG/BG, contrast (shape skips it), Faint, explicit
// underline color (not contrasted/fainted), then selection/search overrides
// all glyphs and decorations, and finally the block cursor overrides only the
// glyph/shape color with its opaque text color. Selection is per column.
func (v *View) cellText(style vt.Style, cell vt.Cell, colors *vt.Colors, r *vt.RenderState, x, width, start, end int, selected bool, selection uint32, spans []terminal.SearchSpan, cursor cursorBlock, row int, marks []rune) (textCell, []rune) {
	tc := textCell{width: width}
	cellFG, cellBG, _ := cellColors(style, cell, colors)
	textColor := adjustContrast(color(cellFG), color(cellBG), v.MinimumContrast)
	shapeColor := color(cellFG)
	if style.Faint {
		textColor.Alpha *= 0.5
		shapeColor.Alpha *= 0.5
	}
	textColor = v.fade(textColor)
	shapeColor = v.fade(shapeColor)
	decoColor := textColor
	ulColor := textColor
	if style.UnderlineColor.Kind != 0 {
		ulColor = v.fade(color(resolve(style.UnderlineColor, &colors.Palette, cellFG)))
	}
	cp := cell.Codepoint
	tc.shape = isShapeCell(cp)
	glyphColor := textColor
	if tc.shape {
		glyphColor = shapeColor
	}
	// Selection and search replace every glyph, box and decoration color,
	// including an explicit underline color, after contrast/Faint.
	if selected && x >= start && x <= end {
		over := v.fade(gfx.RGB(255, 255, 255))
		glyphColor, decoColor, ulColor = over, over, over
	}
	if sp, ok := searchSpanAt(spans, row, x); ok {
		_, fg := searchRGB(sp.Selected)
		over := v.fade(color(fg))
		glyphColor, decoColor, ulColor = over, over, over
	}
	// The block cursor redraws only glyphs and box shapes in its opaque text
	// color; decorations keep the row's normal selection/search/base color.
	if cursor.active && row == cursor.row && x >= cursor.x0 && x <= cursor.x1 {
		glyphColor = v.fade(color(cursor.fg))
	}
	tc.color = glyphColor
	tc.decoColor = decoColor
	tc.ulColor = ulColor
	tc.invisible = style.Invisible
	tc.underline = style.Underline
	tc.strike = style.Strikethrough
	tc.over = style.Overline
	tc.italic = style.Italic
	tc.weight = v.Weight
	if style.Bold {
		tc.weight = min(900, max(700, v.Weight+300))
	}
	if cell.Wide == vt.SpacerTail || cell.Wide == vt.SpacerHead {
		tc.skip = true
		return tc, marks
	}
	if cp == placeholderRune {
		tc.placeholder = true
		return tc, marks
	}
	if cp == 0 || cp == ' ' {
		return tc, marks
	}
	text := string(cp)
	if cell.Grapheme {
		marks = r.CellGraphemes(x, marks[:0])
		if len(marks) > 0 {
			text = string(marks)
		}
	}
	tc.text = text
	return tc, marks
}

// rowHasher is a small FNV-style mixer for cache keys; the key covers every
// cell/state input that changes the row's text, colors or decorations.
type rowHasher struct{ h uint64 }

func (h *rowHasher) u64(v uint64) {
	h.h ^= v
	h.h *= 1099511628211
}
func (h *rowHasher) u32(v uint32) { h.u64(uint64(v)) }
func (h *rowHasher) i32(v int)    { h.u64(uint64(int64(v))) }
func (h *rowHasher) bool(v bool) {
	if v {
		h.u64(1)
	} else {
		h.u64(0)
	}
}
func (h *rowHasher) color(c gfx.Color) {
	h.u32(math.Float32bits(c.Red))
	h.u32(math.Float32bits(c.Green))
	h.u32(math.Float32bits(c.Blue))
	h.u32(math.Float32bits(c.Alpha))
}
func (h *rowHasher) str(s string) {
	h.u32(uint32(len(s)))
	for i := 0; i < len(s); i++ {
		h.u32(uint32(s[i]))
	}
}

func (v *View) hashTextRow(colors *vt.Colors, cells []vt.Cell, cols, row int, w, h, size float32, selection uint32, spans []terminal.SearchSpan, cursor cursorBlock, start, end int, selected bool, r *vt.RenderState) uint64 {
	var hh rowHasher
	hh.u64(14695981039346656037)
	hh.u32(math.Float32bits(size))
	hh.u32(math.Float32bits(w))
	hh.u32(math.Float32bits(h))
	hh.u32(math.Float32bits(v.scale))
	hh.u32(math.Float32bits(v.LineHeight))
	hh.u32(math.Float32bits(v.Weight))
	hh.u32(uint32(v.Face))
	hh.u32(math.Float32bits(v.MinimumContrast))
	hh.u32(math.Float32bits(v.Opacity))
	hh.u32(uint32(selection))
	hh.i32(cols)
	hh.i32(start)
	hh.i32(end)
	hh.bool(selected)
	hh.color(color(colors.Background))
	hh.color(color(colors.Foreground))
	hh.bool(cursor.active)
	hh.i32(cursor.row)
	hh.i32(cursor.x0)
	hh.i32(cursor.x1)
	hh.color(color(cursor.fg))
	hh.color(color(cursor.bg))
	var marks []rune
	for x := 0; x < len(cells) && x < cols; x++ {
		cell := cells[x]
		width := 1
		if cell.Wide == vt.WideChar {
			width = 2
		}
		style := cellStyleAt(r, cell, x)
		tc, m := v.cellText(style, cell, colors, r, x, width, start, end, selected, selection, spans, cursor, row, marks)
		marks = m
		hh.bool(tc.skip)
		hh.bool(tc.invisible)
		hh.bool(tc.placeholder)
		hh.i32(tc.width)
		hh.str(tc.text)
		hh.bool(tc.shape)
		hh.color(tc.color)
		hh.color(tc.decoColor)
		hh.color(tc.ulColor)
		hh.u32(math.Float32bits(tc.weight))
		hh.bool(tc.italic)
		hh.i32(tc.underline)
		hh.color(tc.ulColor)
		hh.bool(tc.strike)
		hh.bool(tc.over)
		// Blink is ignored visually (as in the legacy view), so it is not in
		// the cache key.
		hh.u32(uint32(style.Underline))
		hh.bool(style.Bold)
		hh.bool(style.Italic)
		hh.bool(style.Faint)
		hh.bool(style.Inverse)
		hh.bool(style.Invisible)
		hh.bool(style.Strikethrough)
		hh.bool(style.Overline)
	}
	return hh.h
}

func (v *View) buildTextRow(colors *vt.Colors, cells []vt.Cell, cols, row int, selection uint32, spans []terminal.SearchSpan, cursor cursorBlock, start, end int, selected bool, r *vt.RenderState) textRow {
	var line textRow
	var b strings.Builder
	var marks []rune
	addDeco := func(x0, x1, kind int, c gfx.Color) {
		if n := len(line.decos); n > 0 {
			d := &line.decos[n-1]
			if d.x1 == x0 && d.kind == kind && d.color == c {
				d.x1 = x1
				return
			}
		}
		line.decos = append(line.decos, textDeco{x0: x0, x1: x1, kind: kind, color: c})
	}
	cur := -1
	lastASCII := false
	for x := 0; x < len(cells) && x < cols; x++ {
		cell := cells[x]
		width := 1
		if cell.Wide == vt.WideChar {
			width = 2
		}
		style := cellStyleAt(r, cell, x)
		lx := x
		tc, m := v.cellText(style, cell, colors, r, lx, width, start, end, selected, selection, spans, cursor, row, marks)
		marks = m
		if tc.skip {
			continue
		}
		if tc.underline != 0 {
			addDeco(lx, lx+width, tc.underline, tc.ulColor)
		}
		if tc.strike {
			addDeco(lx, lx+width, decoStrike, tc.decoColor)
		}
		if tc.over {
			addDeco(lx, lx+width, decoOverline, tc.decoColor)
		}
		if tc.invisible || tc.placeholder || tc.text == "" || tc.text == " " {
			continue
		}
		line.hasText = true
		ascii := len(tc.text) == 1 && tc.text[0] < 0x80
		if ascii && cur >= 0 && lastASCII {
			run := &line.runs[cur]
			if run.Column+run.Cells == int32(lx) && run.Color == tc.color && run.Weight == tc.weight && run.Italic == tc.italic {
				b.WriteString(tc.text)
				run.Bytes += int32(len(tc.text))
				run.Cells += int32(width)
				continue
			}
		}
		b.WriteString(tc.text)
		line.runs = append(line.runs, gfx.TextRun{
			Column: int32(lx),
			Bytes:  int32(len(tc.text)),
			Cells:  int32(width),
			Color:  tc.color,
			Weight: tc.weight,
			Italic: tc.italic,
		})
		if ascii {
			cur = len(line.runs) - 1
			lastASCII = true
		} else {
			cur = -1
			lastASCII = false
		}
	}
	line.value = b.String()
	return line
}

func (v *View) drawDecos(c *gfx.Canvas, line *textRow, bounds gfx.Rect, w, h, size, rowY, scale float32) {
	if len(line.decos) == 0 {
		return
	}
	thick := max(float32(math.Round(float64(size*scale/14))), 1) / scale
	base := c.MonoBaseline(size, v.Face, h)
	ul := rowY + base + max(float32(math.Round(float64(size*scale/10))), 1)/scale
	px := func(x int) float32 { return bounds.X + w*float32(x) }
	for _, d := range line.decos {
		x0, x1 := px(d.x0), px(d.x1)
		col := d.color
		switch d.kind {
		case decoStrike:
			c.Fill(gfx.Rect{X: x0, Y: rowY + base - size*0.3, Width: x1 - x0, Height: thick}, col)
		case decoOverline:
			c.Fill(gfx.Rect{X: x0, Y: rowY, Width: x1 - x0, Height: thick}, col)
		case vt.UnderlineDouble:
			c.Fill(gfx.Rect{X: x0, Y: ul - thick, Width: x1 - x0, Height: thick}, col)
			c.Fill(gfx.Rect{X: x0, Y: ul + thick, Width: x1 - x0, Height: thick}, col)
		case vt.UnderlineCurly:
			amp := 1.5 * thick
			period := w
			n := int((x1 - x0) / period * 8)
			if n < 2 {
				c.Fill(gfx.Rect{X: x0, Y: ul, Width: x1 - x0, Height: thick}, col)
				continue
			}
			pb := c.PathBuilder()
			localY := ul - rowY + amp
			pb.MoveTo(0, localY)
			for i := 1; i <= n; i++ {
				fx := (x1 - x0) * float32(i) / float32(n)
				py := localY + amp*float32(math.Sin(float64(fx/period*2*math.Pi)))
				pb.LineTo(fx, py)
			}
			path := pb.Path(x1-x0, h+2*amp)
			c.DrawPath(path, gfx.Rect{X: x0, Y: rowY - amp, Width: x1 - x0, Height: h + 2*amp}, gfx.PathStyle{Stroke: col, StrokeWidth: thick, Cap: gfx.CapButt, Join: gfx.JoinRound})
		case vt.UnderlineDotted, vt.UnderlineDashed:
			step, dash := 2*thick, thick
			if d.kind == vt.UnderlineDashed {
				step, dash = w/2, w/4
			}
			for x := x0; x < x1; x += step {
				c.Fill(gfx.Rect{X: x, Y: ul, Width: min(dash, x1-x), Height: thick}, col)
			}
		default:
			c.Fill(gfx.Rect{X: x0, Y: ul, Width: x1 - x0, Height: thick}, col)
		}
	}
}

func (v *View) textIdentityOwner() uint32 {
	if v.textOwner == 0 {
		v.textOwner = nextTextOwner.Add(1)
	}
	return v.textOwner
}

// textIdentityItem returns a unique item within one frame for a row. RowID
// keys are stable across scroll/redraw but not guaranteed unique, so
// collisions and zero keys are probed to a free value.
func textIdentityItem(id uint64, y int, seen map[uint64]struct{}) uint64 {
	if id == 0 {
		id = uint64(y) + 1
	}
	for {
		if _, dup := seen[id]; !dup {
			seen[id] = struct{}{}
			return id
		}
		id = id*6364136223846793005 + 1442695040888963407
		if id == 0 {
			id = 1
		}
	}
}
