package termview

import (
	"math"
	"runtime"

	"github.com/vivaui/viva/gfx"

	"vivaterm/internal/terminal/vt"
)

// zoomNotchDIP is the legacy touchpad distance that makes one font zoom step.
const zoomNotchDIP = 40

// wheelUnit is the platform/backend's non-precise wheel distance per notch
// and the legacy rows that notch scrolls at scrollMultiplier 1.
type wheelUnit struct {
	dipPerNotch  float32
	rowsPerNotch float32
}

var (
	// Viva's XCB backend sends 48 DIP per notch; GTK X11 and GTK Wayland send
	// wheel notches as 48 DIP too (touchpads set Precise and use raw distance).
	wheelUnitLinux = wheelUnit{dipPerNotch: 48, rowsPerNotch: 3}
	// Viva's AppKit callback scales non-precise line deltas by 10 into DIPs;
	// one wheel notch is 10 DIP and the legacy terminal scrolls 3 rows.
	wheelUnitDarwin = wheelUnit{dipPerNotch: 10, rowsPerNotch: 3}
	// Viva's Win32 WheelPixels gives 16 DIP per line-to-scroll line, so one
	// notch of lines*16 DIP already carries the system's line count.
	wheelUnitWindows = wheelUnit{dipPerNotch: 16, rowsPerNotch: 1}
)

func wheelUnitFor(goos string) wheelUnit {
	switch goos {
	case "darwin":
		return wheelUnitDarwin
	case "windows":
		return wheelUnitWindows
	default:
		return wheelUnitLinux
	}
}

func wheelZoomModifier() gfx.Modifiers {
	if runtime.GOOS == "darwin" {
		return gfx.ModifierMeta
	}
	return gfx.ModifierControl
}

// wheelRowDelta converts one scroll axis to rows. Discrete wheel notches use
// the platform's verified DIP-per-notch unit and legacy rows-per-notch;
// precise trackpad motion keeps its distance over the cell height and
// receives the precision multiplier.
func wheelRowDelta(delta, cellHeight float32, precise bool, multiplier float32, unit wheelUnit) float32 {
	if delta == 0 {
		return 0
	}
	if precise {
		return delta / cellHeight * multiplier
	}
	return delta / unit.dipPerNotch * unit.rowsPerNotch * multiplier
}

func (v *View) takeWheelRows(acc *float32, rows float32) int {
	*acc += rows
	n := int(*acc)
	*acc -= float32(n)
	return n
}

// scrollCellHeight is the logical height of one row for precise scrolling.
// It follows the current effective font size even between a zoom change and
// the next paint, rather than reusing the previous frame's cursor height.
func (v *View) scrollCellHeight() float32 {
	size := v.EffectiveFontSize()
	if v.LineHeight > 0 {
		return max(1, float32(math.Round(float64(size*v.LineHeight))))
	}
	if v.cellH > 0 && v.LineHeight == 0 && v.renderedLineHeight == 0 &&
		v.renderedFontSize == size && v.renderedFace == v.Face && v.renderedWeight == v.Weight {
		return v.cellH
	}
	// With no line-height override, a changed face/weight needs a new paint
	// to measure the font; before that use the latest cursor row height rather
	// than the cached cell height of the old metrics.
	if v.cursor.Height > 0 {
		return v.cursor.Height
	}
	if v.cellH <= 0 && v.cursor.Height > 0 {
		return v.cursor.Height
	}
	if v.LineHeight > 0 {
		return max(1, float32(math.Round(float64(size*v.LineHeight))))
	}
	if v.cellH > 0 && v.renderedFontSize > 0 {
		return max(1, v.cellH*size/v.renderedFontSize)
	}
	if v.cursor.Height > 0 {
		return v.cursor.Height
	}
	if v.cellH > 0 {
		return v.cellH
	}
	return 16
}

// pageScrollRows moves whole viewport pages for the system's one-screen-per-
// notch setting, keeping rows-1 lines for context as ScrollPage does.
func pageScrollRows(pages float32, viewportRows int) int {
	if pages == 0 {
		return 0
	}
	n := int(pages * float32(max(viewportRows-1, 1)))
	if n == 0 {
		if pages > 0 {
			return 1
		}
		return -1
	}
	return n
}

func pageScrollSteps(pages float32) int {
	if pages == 0 {
		return 0
	}
	n := int(pages)
	if n == 0 {
		if pages > 0 {
			return 1
		}
		return -1
	}
	return n
}

func (v *View) scrollRows(e gfx.ScrollEvent, horizontal bool) int {
	if e.Pages != 0 {
		if horizontal {
			return pageScrollSteps(e.Pages)
		}
		_, rows := v.Session.Size()
		return pageScrollRows(e.Pages, rows)
	}
	multiplier := v.ScrollMultiplier
	if multiplier <= 0 {
		multiplier = 1
	}
	unit := wheelUnitFor(runtime.GOOS)
	if horizontal {
		return v.takeWheelRows(&v.wheelX, wheelRowDelta(e.DeltaX, v.scrollCellHeight(), e.Precise, multiplier, unit))
	}
	return v.takeWheelRows(&v.wheel, wheelRowDelta(e.DeltaY, v.scrollCellHeight(), e.Precise, multiplier, unit))
}

// Scroll turns a wheel or trackpad gesture into scrollback scrolling, mouse
// wheel reports, alternate-screen arrow keys, or a local font zoom. A
// horizontal gesture over a program that did not ask for the mouse passes
// through unhandled instead of being swallowed or treated as vertical.
func (v *View) Scroll(e gfx.ScrollEvent) gfx.EventResult {
	if v.Session == nil {
		return gfx.EventResult{}
	}
	if e.Phase == gfx.ScrollPhaseEnd {
		v.scrollZoom = false
		return gfx.EventResult{Handled: true}
	}
	zooming := e.Modifiers&wheelZoomModifier() != 0
	if e.Precise {
		if e.Phase == gfx.ScrollPhaseMomentum {
			zooming = v.scrollZoom
		} else {
			v.scrollZoom = zooming
		}
	}
	if zooming {
		if !e.Precise {
			steps := 0
			switch {
			case e.DeltaY < 0:
				steps = 1
			case e.DeltaY > 0:
				steps = -1
			}
			if steps != 0 {
				v.ZoomFont(steps)
			}
			return gfx.EventResult{Handled: true, Repaint: steps != 0}
		}
		v.zoomWheel -= e.DeltaY
		steps := int(v.zoomWheel / zoomNotchDIP)
		if steps == 0 {
			return gfx.EventResult{Handled: true}
		}
		v.zoomWheel -= float32(steps) * zoomNotchDIP
		v.ZoomFont(steps)
		return gfx.EventResult{Handled: true, Repaint: true}
	}
	horizontal := e.DeltaX != 0 && (e.DeltaY == 0 || (e.Precise && abs32(e.DeltaX) > abs32(e.DeltaY)))
	mods := modifiers(e.Modifiers)
	tracked := v.Session.MouseTracking() && mods&vt.ModShift == 0
	if horizontal && !tracked {
		// The terminal has no sideways scrollback. A sideways wheel or swipe
		// belongs to the handler around the view unless the program asked for
		// mouse wheel buttons 6 and 7.
		return gfx.EventResult{}
	}
	if horizontal {
		rows := v.scrollRows(e, true)
		if rows == 0 {
			return gfx.EventResult{Handled: true}
		}
		s := v.renderScale()
		v.err = v.Session.WheelAxis(rows, true, mods, (e.X-v.bounds.X)*s, (e.Y-v.bounds.Y)*s)
		v.syncAutoscroll()
		return gfx.EventResult{Handled: true, Repaint: true}
	}
	rows := v.scrollRows(e, false)
	if rows == 0 {
		return gfx.EventResult{Handled: true}
	}
	s := v.renderScale()
	v.err = v.Session.Wheel(rows, mods, (e.X-v.bounds.X)*s, (e.Y-v.bounds.Y)*s)
	v.syncAutoscroll()
	return gfx.EventResult{Handled: true, Repaint: true}
}
