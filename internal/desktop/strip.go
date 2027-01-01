package desktop

import (
	"github.com/vivaui/viva/gfx"

	"vivaterm/internal/pane"
)

// tabControlIDs are the hit targets of a tab's label and close button. A
// settings tab has no pane to number its controls after, so it uses the fixed
// ids within the controls feature.
func (w *Window) tabControlIDs(tab *pane.Tab) (item, close gfx.ID) {
	if !w.isSettingsTab(tab) {
		if n := tab.First(); n != nil && n.Pane() {
			base := int(n.ID) * 4
			return gfx.Item(base + 1), gfx.Item(base + 2)
		}
	}
	return controlID(500), controlID(501)
}

// strip paints the title bar and dispatches its pointer interaction. Layout,
// drawing and drag/scroll handling live in strip_geometry.go,
// strip_paint.go and strip_interact.go.
func (w *Window) strip(c *gfx.Canvas, width float32) {
	t := w.chrome()
	g := w.layoutStrip(c, width)
	w.stripGeom = g
	bar := gfx.Rect{Width: width, Height: stripHeight}
	c.Fill(bar, t.surface)
	c.MoveRegion(bar)
	w.drawStripTabs(c, t, &g)
	w.drawStripControls(c, t, &g)
	w.handleTabDrag(c, &g)
	if w.tabDrag != nil {
		w.autoScrollDrag(c, &g)
	}
	w.stripGeom = g
}
