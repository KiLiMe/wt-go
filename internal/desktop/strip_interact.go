package desktop

import (
	"time"

	"github.com/vivaui/viva/gfx"

	"vivaterm/internal/termview"
)

const (
	tabDragThreshold = 6
	tabRevealFrames  = 2
	tabScrollEdge    = 28
	tabScrollStep    = 24
	tabAutoStep      = 12
	tabAutoInterval  = 16 * time.Millisecond
)

type tabStripState struct {
	scroll    float32
	maxScroll float32
	reveal    int
}

// tabDragState follows one primary press on a tab until release, including
// moves that leave the tab's own rectangle because Viva captures the press
// target.
type tabDragState struct {
	id       gfx.ID
	from     int
	startX   float32
	startY   float32
	x        float32
	y        float32
	moved    bool
	canceled bool
	drop     int
	autoNext time.Duration
}

func (w *Window) revealTab() { w.tabStrip.reveal = tabRevealFrames }

// cancelTabDrag drops any in-flight drag before tabs change or an overlay
// takes the pointer, so a later release cannot reorder the wrong tabs.
func (w *Window) cancelTabDrag() { w.tabDrag = nil }

// cancelTabDragForWindow ends a drag the window can no longer follow (loss of
// activation/keyboard or a platform pointer cancel) and asks for one repaint
// so the insertion indicator and any edge auto-scroll stop at once.
func (w *Window) cancelTabDragForWindow() gfx.EventResult {
	if w.tabDrag == nil {
		return gfx.EventResult{}
	}
	w.cancelTabDrag()
	w.inv.Invalidate()
	return gfx.EventResult{Repaint: true}
}

func (w *Window) windowActivated() { w.windowInactive = false }

func (w *Window) windowDeactivated() gfx.EventResult {
	w.windowInactive = true
	w.cancelTerminalPointerInteractions()
	w.clearHeldKeys()
	w.clearPreedit()
	if w.winMenu != nil {
		w.closeWindowMenu()
	}
	res := w.cancelTabDragForWindow()
	res.Repaint = true
	return res
}

func (w *Window) windowFocusLost() gfx.EventResult {
	w.cancelTerminalPointerInteractions()
	w.clearHeldKeys()
	w.clearPreedit()
	if w.winMenu != nil {
		w.closeWindowMenu()
	}
	res := w.cancelTabDragForWindow()
	res.Repaint = true
	return res
}

// windowResized closes the titlebar window menu because its rows are laid out
// for the old window bounds and would otherwise keep a stale edge position.
func (w *Window) windowResized(_ gfx.Size) {
	if w.winMenu != nil {
		w.closeWindowMenu()
		w.inv.Invalidate()
	}
}

// cancelTerminalPointerInteractions stops active scrollbar drags, selection
// drags and autoscroll ticks in every terminal view.
func (w *Window) cancelTerminalPointerInteractions() {
	for _, tab := range w.tabs.Tabs {
		for _, v := range w.views.All(tab) {
			if v != nil {
				v.CancelPointer()
			}
		}
	}
}

// cancelScrollbarDrags ends any held scrollbar when the pointer leaves the
// window; a selection drag outside the window keeps its autoscroll.
func (w *Window) cancelScrollbarDrags() {
	for _, tab := range w.tabs.Tabs {
		for _, v := range w.views.All(tab) {
			if v != nil && v.ScrollbarHeld() {
				v.CancelScrollbarDrag()
			}
		}
	}
}

// clearViewHover clears hover coordinates after the pointer leaves the
// terminal area for another control, reporting whether anything changed.
func (w *Window) clearViewHover() bool { return w.clearOtherViewHover(nil) }

// clearOtherViewHover clears hover on every view except keep, so split panes
// do not keep a stale thumb or link hover when the pointer moves to a sibling.
func (w *Window) clearOtherViewHover(keep *termview.View) bool {
	changed := false
	for _, tab := range w.tabs.Tabs {
		for _, v := range w.views.All(tab) {
			if v != nil && v != keep && v.ClearHover() {
				changed = true
			}
		}
	}
	return changed
}

// viewForTarget finds the visible terminal view a Viva pointer event targets.
func (w *Window) viewForTarget(target gfx.ID) *termview.View {
	if target.IsZero() {
		return nil
	}
	tab, ok := w.tabs.Front()
	if !ok || w.isSettingsTab(tab) || w.hasOverlay() {
		return nil
	}
	for _, n := range tab.Panes() {
		if terminalID(n.ID) == target {
			return w.views.Get(n.ID)
		}
	}
	return nil
}

func pointerOutsideWindow(ev gfx.PointerEvent) bool {
	if ev.Viewport.Width > 0 && (ev.X < 0 || ev.X >= ev.Viewport.Width) {
		return true
	}
	return ev.Viewport.Height > 0 && (ev.Y < 0 || ev.Y >= ev.Viewport.Height)
}

// windowPointer observes application-level pointer events. Viva reports a
// platform pointer cancel and the press it ends as a zero-target PointerExit
// through this hook before the control pass, so cancel there as well. Moves
// over a terminal are forwarded as hover coordinates so the scrollbar and
// link hover follow a pointer that is not dragging.
func (w *Window) windowPointer(ev gfx.PointerEvent) gfx.EventResult {
	if ev.Kind == gfx.PointerExit {
		w.cancelTerminalPointerInteractions()
		res := w.cancelTabDragForWindow()
		res.Repaint = true
		return res
	}
	if ev.Kind == gfx.PointerDown {
		if ev.Button == gfx.PointerButtonSecondary && !w.hasOverlay() &&
			w.stripGeom.blankWindowMenuPoint(ev.X, ev.Y) {
			w.clearPreedit()
			w.openWindowMenu(ev.X, ev.Y)
			return gfx.EventResult{Handled: true, Repaint: true}
		}
		if w.viewForTarget(ev.Target) == nil {
			w.clearPreedit()
			return gfx.EventResult{}
		}
	}
	if ev.Kind != gfx.PointerMove {
		return gfx.EventResult{}
	}
	if ev.Captured {
		// A scrollbar drag belongs to the window: leaving it ends the drag,
		// while selection autoscroll continues past the edge.
		if v := w.viewForTarget(ev.Target); v != nil && v.ScrollbarHeld() && pointerOutsideWindow(ev) {
			v.CancelScrollbarDrag()
			return gfx.EventResult{Repaint: true}
		}
		return gfx.EventResult{}
	}
	if v := w.viewForTarget(ev.Target); v != nil {
		w.clearOtherViewHover(v)
		v.HoverPointer(ev)
		return gfx.EventResult{Repaint: true}
	}
	if w.clearViewHover() {
		return gfx.EventResult{Repaint: true}
	}
	return gfx.EventResult{}
}

// tabDragPointerLost reports whether this pointer event pass was delivered to
// a target other than the captured drag tab. An ordinary paint has no pointer
// pass and must not be mistaken for a lost capture.
func (w *Window) tabDragPointerLost(c *gfx.Canvas, d *tabDragState) bool {
	if _, _, pass := c.PointerPass(); !pass {
		return false
	}
	ev, ok := c.PointerOn(d.id)
	return !ok || ev.Kind == gfx.PointerExit
}

// scrollTabs moves the strip viewport by DIPs and clamps the offset. Manual
// scrolling ends any active reveal so the view does not snap back.
func (w *Window) scrollTabs(by float32) {
	if by == 0 {
		return
	}
	w.tabStrip.scroll += by
	if w.tabStrip.scroll < 0 {
		w.tabStrip.scroll = 0
	}
	if w.tabStrip.scroll > w.tabStrip.maxScroll {
		w.tabStrip.scroll = w.tabStrip.maxScroll
	}
	w.tabStrip.reveal = 0
}

// moveTab reorders the tab at from to to and brings it in front, matching the
// legacy pane.Set.Move used by MoveTab.
func (w *Window) moveTab(from, to int) {
	w.cancelTabDrag()
	n := len(w.tabs.Tabs)
	if from < 0 || from >= n || to < 0 || to >= n || from == to {
		return
	}
	wasActive := w.tabs.Active == from
	w.tabs.Move(from, to)
	if !wasActive {
		// Moving another tab in front changes the active terminal; moving the
		// active tab keeps the same terminal and its held keys stay paired.
		w.clearHeldKeys()
		w.cancelPendingPastes()
		w.focus = 0
	}
	w.revealTab()
	w.syncTitle()
	w.inv.Invalidate()
}

func (w *Window) beginTabDrag(i int, id gfx.ID, ev gfx.PointerEvent) {
	w.tabDrag = &tabDragState{
		id: id, from: i, drop: i,
		startX: ev.X, startY: ev.Y, x: ev.X, y: ev.Y,
	}
}

func tabEdgeDir(g *stripGeometry, x float32) int {
	if !g.scrolls || g.viewport.Width <= 0 {
		return 0
	}
	edge := min(float32(tabScrollEdge), max(g.viewport.Width/3, 1))
	if x < g.viewport.X+edge {
		return -1
	}
	if x > g.viewport.Right()-edge {
		return 1
	}
	return 0
}

// canScrollTabsEdge reports whether the viewport can move further toward dir.
func (w *Window) canScrollTabsEdge(dir int) bool {
	switch {
	case dir < 0:
		return w.tabStrip.scroll > 0.01
	case dir > 0:
		return w.tabStrip.scroll < w.tabStrip.maxScroll-0.01
	}
	return false
}

// scrollTabsAtEdge checks the pointer position against the viewport edge and
// scrolls by step when it is in the edge band.
func (w *Window) scrollTabsAtEdge(g *stripGeometry, x float32, step float32) bool {
	if !g.scrolls {
		return false
	}
	dir := tabEdgeDir(g, x)
	if dir == 0 {
		return false
	}
	before := w.tabStrip.scroll
	if dir < 0 {
		w.scrollTabs(-step)
	} else {
		w.scrollTabs(step)
	}
	return w.tabStrip.scroll != before
}

// tabDropIndex maps a pointer x over the visible strip to the tab index it
// is dropped on. A gap belongs to the nearer visible tab.
func tabDropIndex(g *stripGeometry, x float32) int {
	best := -1
	bestDist := float32(1 << 20)
	for _, tg := range g.tabs {
		vis := intersectRect(tg.rect, g.viewport)
		if vis.Width <= 0 {
			continue
		}
		if x >= tg.rect.X && x <= tg.rect.Right() {
			return tg.index
		}
		left := max(tg.rect.X, g.viewport.X)
		right := min(tg.rect.Right(), g.viewport.Right())
		dist := float32(0)
		if x < left {
			dist = left - x
		} else if x > right {
			dist = x - right
		}
		if dist < bestDist {
			bestDist = dist
			best = tg.index
		}
	}
	return best
}

// handleTabDrag consumes captured pointer moves and the release for the tab
// that started the drag. It is called once per paint, after the geometry is
// known, even when the source tab has scrolled out of view.
func (w *Window) handleTabDrag(c *gfx.Canvas, g *stripGeometry) {
	d := w.tabDrag
	if d == nil {
		return
	}
	ev, ok := c.PointerOn(d.id)
	if !ok {
		if _, _, pass := c.PointerPass(); pass {
			w.cancelTabDrag()
			w.inv.Invalidate()
			c.RequestFrame()
		}
		return
	}
	consume := func() { c.Consume() }
	switch ev.Kind {
	case gfx.PointerDown:
		// The tab item already started this drag in the same pass.
		return
	case gfx.PointerExit:
		// Leaving the window ends the press and cancels the drag.
		consume()
		w.tabDrag = nil
		c.RequestFrame()
		return
	case gfx.PointerMove:
		d.x, d.y = ev.X, ev.Y
		if !d.moved {
			if absF(ev.X-d.startX) >= tabDragThreshold || absF(ev.Y-d.startY) >= tabDragThreshold {
				d.moved = true
			} else {
				consume()
				return
			}
		}
		if d.canceled {
			consume()
			return
		}
		if ev.Y < 0 || ev.Y > stripHeight || ev.X < 0 || ev.X > g.width {
			d.canceled = true
			consume()
			c.RequestFrame()
			return
		}
		if g.scrolls && w.canScrollTabsEdge(tabEdgeDir(g, ev.X)) && w.scrollTabsAtEdge(g, ev.X, tabScrollStep) {
			*g = w.layoutStrip(c, g.width)
			d.autoNext = c.Now() + tabAutoInterval
		}
		d.drop = tabDropIndex(g, ev.X)
		consume()
		c.RequestFrame()
	case gfx.PointerUp:
		d.x, d.y = ev.X, ev.Y
		if ev.Y < 0 || ev.Y > stripHeight || ev.X < 0 || ev.X > g.width {
			d.canceled = true
		}
		consume()
		from, moved, canceled, drop := d.from, d.moved, d.canceled, d.drop
		if moved && !canceled {
			if under := tabDropIndex(g, ev.X); under >= 0 {
				drop = under
			}
		}
		w.tabDrag = nil
		if moved {
			if !canceled && drop >= 0 && drop != from {
				w.moveTab(from, drop)
			}
		} else if !canceled {
			w.activateTab(from)
		}
		c.RequestFrame()
	}
}

// autoScrollDrag continues scrolling while a drag rests in the edge band.
// Frames are scheduled only while the viewport can still move that way.
func (w *Window) autoScrollDrag(c *gfx.Canvas, g *stripGeometry) {
	d := w.tabDrag
	if d == nil || !d.moved || d.canceled || !g.scrolls {
		return
	}
	if !c.WindowActive() && w.windowInactive {
		d.autoNext = 0
		return
	}
	if w.tabDragPointerLost(c, d) {
		d.autoNext = 0
		w.cancelTabDrag()
		w.inv.Invalidate()
		c.RequestFrame()
		return
	}
	dir := tabEdgeDir(g, d.x)
	if dir == 0 || !w.canScrollTabsEdge(dir) {
		d.autoNext = 0
		return
	}
	now := c.Now()
	if now >= d.autoNext {
		if !w.scrollTabsAtEdge(g, d.x, tabAutoStep) {
			d.autoNext = 0
			return
		}
		*g = w.layoutStrip(c, g.width)
		d.drop = tabDropIndex(g, d.x)
		c.RequestFrame()
		d.autoNext = now + tabAutoInterval
	}
	dir = tabEdgeDir(g, d.x)
	if dir == 0 || !w.canScrollTabsEdge(dir) {
		d.autoNext = 0
		return
	}
	if wait := d.autoNext - now; wait > 0 {
		c.RequestFrameIn(wait)
	}
}

func absF(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}
