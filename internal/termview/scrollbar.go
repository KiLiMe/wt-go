package termview

import (
	"math"

	"github.com/vivaui/viva/gfx"

	"vivaterm/internal/terminal/vt"
)

// Scrollbar geometry in logical DIPs, matching legacy: a 12 DIP hit track at
// the pane's right edge, a 6 DIP thumb centered in it, 2 DIP clearance at each
// end, and a 24 DIP shortest thumb.
const (
	scrollbarTrackWidth = 12
	scrollbarThumbWidth = 6
	scrollbarInset      = 2
	scrollbarMinThumb   = 24
	scrollbarAlpha      = 0.35
)

func scrollbarScrolls(sb vt.Scrollbar) bool { return sb.Total > sb.Len && sb.Len > 0 }

// scrollbarThumb lays out the thumb for sb in the full pane box. ok is false
// when there is no scrollback to show.
func scrollbarThumb(pane gfx.Rect, sb vt.Scrollbar) (gfx.Rect, bool) {
	if !scrollbarScrolls(sb) || pane.Width <= 0 || pane.Height <= 0 {
		return gfx.Rect{}, false
	}
	inner := max(pane.Height-2*scrollbarInset, 0)
	if inner <= 0 {
		// A pane shorter than the 2 DIP insets has no track to put a thumb on.
		return gfx.Rect{}, false
	}
	thumbLen := min(max(inner*float32(sb.Len)/float32(sb.Total), scrollbarMinThumb), inner)
	travel := inner - thumbLen
	at := float32(0)
	if reach := sb.Total - sb.Len; reach > 0 {
		at = max(0, min(travel*float32(sb.Offset)/float32(reach), travel))
	}
	x := pane.X + pane.Width - scrollbarTrackWidth + (scrollbarTrackWidth-scrollbarThumbWidth)/2
	return gfx.Rect{X: x, Y: pane.Y + scrollbarInset + at, Width: scrollbarThumbWidth, Height: thumbLen}, true
}

// overScrollbar reports whether the scrollbar takes the pointer at (x, y):
// inside its strip while there is scrollback, or anywhere while dragging.
func (v *View) overScrollbar(x, y float32) bool {
	if v.barHeld {
		return true
	}
	if v.Session == nil {
		return false
	}
	p := v.paneBounds
	if p.Width <= 0 || p.Height <= 0 {
		return false
	}
	if x < p.X+p.Width-scrollbarTrackWidth || x >= p.X+p.Width || y < p.Y || y >= p.Y+p.Height {
		return false
	}
	return scrollbarScrolls(v.Session.Scrollbar())
}

// scrollbarPointer handles a pointer event on the bar and reports whether it
// took the event. A press on the thumb keeps the grab offset; one elsewhere
// on the strip centers the thumb on the pointer; moves until release scroll.
func (v *View) scrollbarPointer(e gfx.PointerEvent) bool {
	over := v.overScrollbar(e.X, e.Y)
	v.barHover = over
	switch {
	case e.Kind == gfx.PointerUp && e.Button == gfx.PointerButtonPrimary && (v.barHeld || v.barSwallowRelease):
		v.barHeld = false
		v.barSwallowRelease = false
		v.barGrab = 0
		return true
	case v.barHeld:
		v.dragScrollbar(e.Y)
		return true
	case over && e.Kind == gfx.PointerDown && e.Button == gfx.PointerButtonPrimary:
		thumb, ok := v.currentThumb()
		if !ok {
			return false
		}
		v.barGrab = thumb.Height / 2
		if e.Y >= thumb.Y && e.Y < thumb.Y+thumb.Height {
			v.barGrab = e.Y - thumb.Y
		}
		v.barHeld = true
		v.barSwallowRelease = true
		v.dragScrollbar(e.Y)
		return true
	}
	return false
}

func (v *View) currentThumb() (gfx.Rect, bool) {
	if v.Session == nil {
		return gfx.Rect{}, false
	}
	return scrollbarThumb(v.paneBounds, v.Session.Scrollbar())
}

// dragScrollbar scrolls so the thumb's top sits barGrab below y, clamped to
// the scrollback's ends.
func (v *View) dragScrollbar(y float32) {
	if v.Session == nil {
		return
	}
	sb := v.Session.Scrollbar()
	thumb, ok := scrollbarThumb(v.paneBounds, sb)
	if !ok {
		return
	}
	inner := max(v.paneBounds.Height-2*scrollbarInset, 0)
	travel := inner - thumb.Height
	reach := sb.Total - sb.Len
	if travel <= 0 || reach <= 0 {
		return
	}
	top := y - v.barGrab - (v.paneBounds.Y + scrollbarInset)
	at := max(0, min(top/travel, 1))
	to := int(math.Round(float64(at * float32(reach))))
	if d := to - int(sb.Offset); d != 0 {
		v.Session.Scroll(d)
	}
}

// cancelScrollbarDrag ends a bar drag without touching the selection; leaving
// the window or losing focus must not leave a held thumb behind.
func (v *View) cancelScrollbarDrag() {
	v.barHeld = false
	v.barGrab = 0
	v.barHover = false
}

// drawScrollbar paints the thumb while the pointer is over the terminal or
// drags it, in the terminal foreground at 35% alpha; dragging widens it by
// two DIPs toward the grid as legacy does.
func (v *View) drawScrollbar(c *gfx.Canvas, pane gfx.Rect, colors *vt.Colors) {
	if !v.pointerIn && !v.barHeld {
		return
	}
	if v.Session == nil {
		return
	}
	thumb, ok := scrollbarThumb(pane, v.Session.Scrollbar())
	if !ok {
		return
	}
	radius := float32(scrollbarThumbWidth) / 2
	if v.barHeld {
		thumb.X -= 2
		thumb.Width += 2
		radius++
	}
	fg := colors.Foreground
	c.Rounded(thumb, radius, v.fade(gfx.RGBA(fg.R, fg.G, fg.B, scrollbarAlpha)))
}
