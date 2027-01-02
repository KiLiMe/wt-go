package termview

import (
	"github.com/vivaui/viva/gfx"

	"vivaterm/internal/terminal"
	"vivaterm/internal/terminal/vt"
)

// Search highlight colors, matching legacy's theme defaults: all matches are
// warm yellow with black text, the selected match is orange with black text.
const (
	searchMatchBG  uint32 = 0xffe082
	searchMatchFG  uint32 = 0x000000
	searchSelectBG uint32 = 0xf2a57e
	searchSelectFG uint32 = 0x000000
)

func searchColors(selected bool) (bg, fg gfx.Color) {
	b, f := searchRGB(selected)
	return gfx.RGB(b.R, b.G, b.B), gfx.RGB(f.R, f.G, f.B)
}

func searchRGB(selected bool) (bg, fg vt.RGB) {
	pack := func(v uint32) vt.RGB {
		return vt.RGB{R: uint8(v >> 16), G: uint8(v >> 8), B: uint8(v)}
	}
	if selected {
		return pack(searchSelectBG), pack(searchSelectFG)
	}
	return pack(searchMatchBG), pack(searchMatchFG)
}

// drawSearchHighlights paints every visible match above cell backgrounds and
// selection but below the below-text image layer, as Ghostty's find view does.
func (v *View) drawSearchHighlights(c *gfx.Canvas, spans []terminal.SearchSpan, bounds gfx.Rect, w, h float32) {
	fill := func(sp terminal.SearchSpan) {
		bg, _ := searchColors(sp.Selected)
		rect := gfx.Rect{
			X: bounds.X + float32(sp.X0)*w, Y: bounds.Y + float32(sp.Row)*h,
			Width: float32(sp.X1-sp.X0+1) * w, Height: h,
		}
		c.Fill(rect, v.fade(bg))
	}
	// Normal matches first, then the selected one, so overlapping matches
	// ("aa" in "aaaa") cannot paint over the selected highlight.
	for _, sp := range spans {
		if !sp.Selected {
			fill(sp)
		}
	}
	for _, sp := range spans {
		if sp.Selected {
			fill(sp)
		}
	}
}

// searchSpanAt reports the match covering a viewport cell. Matches are sorted
// by row within SearchSpans, so this is a short linear scan.
func searchSpanAt(spans []terminal.SearchSpan, row, x int) (terminal.SearchSpan, bool) {
	for _, sp := range spans {
		if sp.Row == row && x >= sp.X0 && x <= sp.X1 {
			return sp, true
		}
	}
	return terminal.SearchSpan{}, false
}

// searchBackgroundAt resolves the highlight background covering a cell with
// the selected match taking precedence over overlapping plain matches.
func searchBackgroundAt(spans []terminal.SearchSpan, row, x int) (vt.RGB, bool) {
	var bg vt.RGB
	found := false
	for _, sp := range spans {
		if sp.Row != row || x < sp.X0 || x > sp.X1 {
			continue
		}
		bg, _ = searchRGB(sp.Selected)
		found = true
		if sp.Selected {
			return bg, true
		}
	}
	return bg, found
}
