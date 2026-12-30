package termview

import (
	"time"

	"github.com/vivaui/viva/gfx"
)

// autoScrollInterval is how often a selection dragged past the top or bottom
// of the grid scrolls one row, as legacy's ticking frame does.
const autoScrollInterval = 40 * time.Millisecond

// syncAutoscroll updates the view's tick flag from the session's selection
// gesture state; it is called after pointer events change dragging.
func (v *View) syncAutoscroll() {
	if v.Session == nil {
		v.ticking, v.tickAt = false, 0
		return
	}
	dir := v.Session.AutoscrollDir()
	if dir == 0 || !v.Session.CanAutoscroll(dir) {
		v.ticking, v.tickAt = false, 0
		return
	}
	if !v.ticking {
		v.ticking, v.tickAt = true, 0
	}
}

// stopAutoscroll stops the 40 ms tick without touching the selection.
func (v *View) stopAutoscroll() { v.ticking, v.tickAt = false, 0 }

// advanceAutoscroll performs due selection autoscroll ticks before the frame
// is rendered, so the scrolled viewport and extended selection appear in the
// same frame. It schedules the next 40 ms frame only while a scroll is still
// possible and the pane remains focused.
func (v *View) advanceAutoscroll(c *gfx.Canvas, focused bool) {
	if v.Session == nil {
		v.stopAutoscroll()
		return
	}
	if !focused {
		if v.ticking || v.barHeld {
			v.stopAutoscroll()
			v.cancelScrollbarDrag()
		}
		v.Session.CancelPointer()
		return
	}
	if v.ticking && !c.WindowActive() {
		// An inactive window stops selection autoscroll even if the platform
		// did not deliver a focus-loss callback to the view.
		v.stopAutoscroll()
		v.Session.CancelPointer()
		return
	}
	dir := v.Session.AutoscrollDir()
	if dir == 0 || !v.Session.CanAutoscroll(dir) {
		v.stopAutoscroll()
		return
	}
	if !v.ticking {
		v.ticking = true
	}
	if !c.HasClock() {
		return
	}
	now := c.Now()
	if v.tickAt == 0 {
		v.tickAt = now + autoScrollInterval
	}
	for steps := 0; steps < 64 && now >= v.tickAt; steps++ {
		if !v.Session.AutoScrollTick() {
			v.stopAutoscroll()
			return
		}
		v.tickAt += autoScrollInterval
		dir = v.Session.AutoscrollDir()
		if dir == 0 || !v.Session.CanAutoscroll(dir) {
			v.stopAutoscroll()
			return
		}
	}
	if now >= v.tickAt {
		v.tickAt = now + autoScrollInterval
	}
	c.RequestFrameIn(v.tickAt - now)
}
