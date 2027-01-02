package termview

import (
	"math"
	"slices"

	"github.com/vivaui/viva/gfx"

	"vivaterm/internal/terminal/vt"
)

// Kitty graphics' Unicode placeholder cell: its foreground color is the
// image id, its underline color the placement id, and its combining marks
// the row and column of the image it shows.
const placeholderRune = 0x10eeee

type holderRun struct {
	x, w             int
	image, placement uint32
	row, col         int
	high             int
}

type holderCell struct {
	image, placement uint32
	row, col, high   int
}

// virtualImage is a virtual placement shown through placeholder cells.
type virtualImage struct {
	id         uint32
	bmp        gfx.Bitmap
	imgW, imgH int
	cols, rows int
	layer      int
}

func (v *View) rowHolders(rows int) {
	if len(v.holders) < rows {
		v.holders = append(v.holders, make([][]holderRun, rows-len(v.holders))...)
	}
	v.holders = v.holders[:rows]
	for y := range v.holders {
		v.holders[y] = v.holders[y][:0]
	}
}

// collectHolders scans the visible rows for placeholder cells, keeping the
// runs that show virtual placements. It runs only when virtual placements
// exist, as ordinary images use no placeholder cells.
func (v *View) collectHolders(r *vt.RenderState, cols, rows int) {
	v.rowHolders(rows)
	if len(v.virtual) == 0 {
		return
	}
	var buf []rune
	r.Rows()
	for y := 0; r.NextRow() && y < rows; y++ {
		cells := r.RowCells()
		for x := 0; x < len(cells) && x < cols; x++ {
			cell := cells[x]
			if cell.Wide == vt.SpacerTail || cell.Wide == vt.SpacerHead {
				continue
			}
			if cell.Codepoint != placeholderRune {
				continue
			}
			style := cellStyleAt(r, cell, x)
			if style.Invisible {
				continue
			}
			var marks []rune
			if cell.Grapheme {
				buf = r.CellGraphemes(x, buf[:0])
				marks = buf
				if len(marks) > 0 && marks[0] == placeholderRune {
					marks = marks[1:]
				}
			}
			v.holders[y] = addHolder(v.holders[y], x, readHolder(style, marks))
		}
	}
}

func readHolder(s vt.Style, marks []rune) holderCell {
	h := holderCell{image: colorID(s.FG), placement: colorID(s.UnderlineColor), row: -1, col: -1, high: -1}
	if len(marks) > 0 {
		h.row = diacritic(marks[0])
	}
	if len(marks) > 1 {
		h.col = diacritic(marks[1])
	}
	if len(marks) > 2 {
		if d := diacritic(marks[2]); d < 256 {
			h.high = d
		}
	}
	return h
}

func colorID(c vt.Color) uint32 {
	switch c.Kind {
	case 1:
		return uint32(c.Index)
	case 2:
		return uint32(c.RGB.R)<<16 | uint32(c.RGB.G)<<8 | uint32(c.RGB.B)
	}
	return 0
}

func addHolder(runs []holderRun, x int, h holderCell) []holderRun {
	if n := len(runs); n > 0 {
		r := &runs[n-1]
		if r.x+r.w == x && r.image&0xffffff == h.image && r.placement == h.placement &&
			(h.row < 0 || h.row == r.row) && (h.col < 0 || h.col == r.col+r.w) && (h.high < 0 || h.high == r.high) {
			r.w++
			return runs
		}
	}
	r := holderRun{x: x, w: 1, image: h.image, placement: h.placement, row: max(h.row, 0), col: max(h.col, 0), high: h.high}
	if h.high >= 0 {
		r.image |= uint32(h.high) << 24
	}
	return append(runs, r)
}

func (v *View) virtualFor(image, placement uint32) (virtualImage, bool) {
	var best virtualImage
	found := false
	for _, vi := range v.virtual[image] {
		if placement != 0 {
			if vi.id == placement {
				return vi, true
			}
			continue
		}
		if !found || vi.id < best.id {
			best, found = vi, true
		}
	}
	return best, found
}

// holderRegion returns the image part a placeholder run shows (in bitmap
// pixels) and where it goes within the run (in device pixels from the run's
// top left); cw and ch are Ghostty's device-pixel cell sizes. A virtual image
// is fitted centered in its placed cells like Ghostty does.
func holderRegion(h holderRun, vi virtualImage, cw, ch float32) (src, dst gfx.Rect, ok bool) {
	if cw <= 0 || ch <= 0 {
		return src, dst, false
	}
	cols, rows := vi.cols, vi.rows
	if rows <= 0 {
		rows = int(math.Ceil(float64(float32(vi.imgH) / ch)))
	}
	if cols <= 0 {
		cols = int(math.Ceil(float64(float32(vi.imgW) / cw)))
	}
	if cols <= 0 || rows <= 0 || vi.imgW <= 0 || vi.imgH <= 0 {
		return src, dst, false
	}
	iw, ih := float32(vi.imgW), float32(vi.imgH)
	pw, ph := float32(cols)*cw, float32(rows)*ch
	scale := min(pw/iw, ph/ih)
	img := gfx.Rect{X: (pw - iw*scale) / 2, Y: (ph - ih*scale) / 2, Width: iw * scale, Height: ih * scale}
	run := gfx.Rect{X: float32(h.col) * cw, Y: float32(h.row) * ch, Width: float32(h.w) * cw, Height: ch}
	x0, y0 := max(img.X, run.X), max(img.Y, run.Y)
	x1, y1 := min(img.X+img.Width, run.X+run.Width), min(img.Y+img.Height, run.Y+run.Height)
	if x1 <= x0 || y1 <= y0 {
		return src, dst, false
	}
	src = gfx.Rect{X: (x0 - img.X) / scale, Y: (y0 - img.Y) / scale, Width: (x1 - x0) / scale, Height: (y1 - y0) / scale}
	dst = gfx.Rect{X: x0 - run.X, Y: y0 - run.Y, Width: x1 - x0, Height: y1 - y0}
	return src, dst, true
}

func (v *View) drawHolders(c *gfx.Canvas, layer int, grid gfx.Rect) {
	if len(v.virtual) == 0 {
		return
	}
	cw, ch := v.cellPixels()
	scale := v.renderScale()
	for y := range v.holders {
		for _, h := range v.holders[y] {
			vi, ok := v.virtualFor(h.image, h.placement)
			if !ok || vi.layer != layer {
				continue
			}
			// holderRegion fits the image in Ghostty's device-pixel cells;
			// dst comes back in device pixels from the run's top left.
			src, dst, ok := holderRegion(h, vi, float32(cw), float32(ch))
			if !ok {
				continue
			}
			dst.X = grid.X + float32(h.x)*v.cellW + dst.X/scale
			dst.Y = grid.Y + float32(y)*v.cellH + dst.Y/scale
			dst.Width /= scale
			dst.Height /= scale
			c.DrawBitmapShaded(vi.bmp, src, dst, 0, v.imageFade())
		}
	}
}

func diacritic(r rune) int {
	i, ok := slices.BinarySearch(diacritics, r)
	if !ok {
		return -1
	}
	return i
}

// diacritics are the combining marks of the numbers from 0, Kitty's
// rowcolumn-diacritics.txt.
var diacritics = []rune{
	0x0305, 0x030d, 0x030e, 0x0310, 0x0312, 0x033d, 0x033e, 0x033f, 0x0346, 0x034a,
	0x034b, 0x034c, 0x0350, 0x0351, 0x0352, 0x0357, 0x035b, 0x0363, 0x0364, 0x0365,
	0x0366, 0x0367, 0x0368, 0x0369, 0x036a, 0x036b, 0x036c, 0x036d, 0x036e, 0x036f,
	0x0483, 0x0484, 0x0485, 0x0486, 0x0487, 0x0592, 0x0593, 0x0594, 0x0595, 0x0597,
	0x0598, 0x0599, 0x059c, 0x059d, 0x059e, 0x059f, 0x05a0, 0x05a1, 0x05a8, 0x05a9,
	0x05ab, 0x05ac, 0x05af, 0x05c4, 0x0610, 0x0611, 0x0612, 0x0613, 0x0614, 0x0615,
	0x0616, 0x0617, 0x0657, 0x0658, 0x0659, 0x065a, 0x065b, 0x065d, 0x065e, 0x06d6,
	0x06d7, 0x06d8, 0x06d9, 0x06da, 0x06db, 0x06dc, 0x06df, 0x06e0, 0x06e1, 0x06e2,
	0x06e4, 0x06e7, 0x06e8, 0x06eb, 0x06ec, 0x0730, 0x0732, 0x0733, 0x0735, 0x0736,
	0x073a, 0x073d, 0x073f, 0x0740, 0x0741, 0x0743, 0x0745, 0x0747, 0x0749, 0x074a,
	0x07eb, 0x07ec, 0x07ed, 0x07ee, 0x07ef, 0x07f0, 0x07f1, 0x07f3, 0x0816, 0x0817,
	0x0818, 0x0819, 0x081b, 0x081c, 0x081d, 0x081e, 0x081f, 0x0820, 0x0821, 0x0822,
	0x0823, 0x0825, 0x0826, 0x0827, 0x0829, 0x082a, 0x082b, 0x082c, 0x082d, 0x0951,
	0x0953, 0x0954, 0x0f82, 0x0f83, 0x0f86, 0x0f87, 0x135d, 0x135e, 0x135f, 0x17dd,
	0x193a, 0x1a17, 0x1a75, 0x1a76, 0x1a77, 0x1a78, 0x1a79, 0x1a7a, 0x1a7b, 0x1a7c,
	0x1b6b, 0x1b6d, 0x1b6e, 0x1b6f, 0x1b70, 0x1b71, 0x1b72, 0x1b73, 0x1cd0, 0x1cd1,
	0x1cd2, 0x1cda, 0x1cdb, 0x1ce0, 0x1dc0, 0x1dc1, 0x1dc3, 0x1dc4, 0x1dc5, 0x1dc6,
	0x1dc7, 0x1dc8, 0x1dc9, 0x1dcb, 0x1dcc, 0x1dd1, 0x1dd2, 0x1dd3, 0x1dd4, 0x1dd5,
	0x1dd6, 0x1dd7, 0x1dd8, 0x1dd9, 0x1dda, 0x1ddb, 0x1ddc, 0x1ddd, 0x1dde, 0x1ddf,
	0x1de0, 0x1de1, 0x1de2, 0x1de3, 0x1de4, 0x1de5, 0x1de6, 0x1dfe, 0x20d0, 0x20d1,
	0x20d4, 0x20d5, 0x20d6, 0x20d7, 0x20db, 0x20dc, 0x20e1, 0x20e7, 0x20e9, 0x20f0,
	0x2cef, 0x2cf0, 0x2cf1, 0x2de0, 0x2de1, 0x2de2, 0x2de3, 0x2de4, 0x2de5, 0x2de6,
	0x2de7, 0x2de8, 0x2de9, 0x2dea, 0x2deb, 0x2dec, 0x2ded, 0x2dee, 0x2def, 0x2df0,
	0x2df1, 0x2df2, 0x2df3, 0x2df4, 0x2df5, 0x2df6, 0x2df7, 0x2df8, 0x2df9, 0x2dfa,
	0x2dfb, 0x2dfc, 0x2dfd, 0x2dfe, 0x2dff, 0xa66f, 0xa67c, 0xa67d, 0xa6f0, 0xa6f1,
	0xa8e0, 0xa8e1, 0xa8e2, 0xa8e3, 0xa8e4, 0xa8e5, 0xa8e6, 0xa8e7, 0xa8e8, 0xa8e9,
	0xa8ea, 0xa8eb, 0xa8ec, 0xa8ed, 0xa8ee, 0xa8ef, 0xa8f0, 0xa8f1, 0xaab0, 0xaab2,
	0xaab3, 0xaab7, 0xaab8, 0xaabe, 0xaabf, 0xaac1, 0xfe20, 0xfe21, 0xfe22, 0xfe23,
	0xfe24, 0xfe25, 0xfe26, 0x10a0f, 0x10a38, 0x1d185, 0x1d186, 0x1d187, 0x1d188, 0x1d189,
	0x1d1aa, 0x1d1ab, 0x1d1ac, 0x1d1ad, 0x1d242, 0x1d243, 0x1d244,
}
