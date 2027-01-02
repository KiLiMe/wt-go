package desktop

import (
	"math"
	"sync/atomic"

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
	var active, visible *gfx.Rect
	activeBg := t.surface
	for _, tg := range g.tabs {
		if tg.index == g.active && tg.index >= 0 {
			r := tg.rect
			active = &r
			if v := intersectRect(intersectRect(r, g.viewport), bar); v.Width > 0 && v.Height > 0 {
				visible = &v
			}
			if tg.index < len(w.tabs.Tabs) && w.isSettingsTab(w.tabs.Tabs[tg.index]) {
				activeBg = t.background
			} else {
				activeBg = w.fade(gfx.RGB24(w.colors.Background))
			}
			break
		}
	}
	w.fillStripBackground(c, bar, t.surface, activeBg, active, visible)
	c.MoveRegion(bar)
	w.drawStripTabs(c, t, &g)
	w.drawStripControls(c, t, &g)
	w.handleTabDrag(c, &g)
	if w.tabDrag != nil {
		w.autoScrollDrag(c, &g)
	}
	w.stripGeom = g
}

// tabCornerRadius is the rounded top corner of a tab.
const tabCornerRadius = float32(8)

type stripCornerKey struct {
	scale        float32
	active, base gfx.Color
	radius       float32
}

type stripCornerCache struct {
	key    stripCornerKey
	bitmap gfx.Bitmap
	valid  bool
}

var stripCornerIDs atomic.Uint64

// stripCornerBitmap bakes one rounded top corner (strip surface outside the
// arc, active background inside) into a premultiplied bitmap at device scale.
// Viva's path anti-aliasing feathers each primitive independently, so two
// adjacent translucent paths double-composite on their shared curve; one
// opaque-baked corner bitmap faded once keeps every pixel a single layer.
func (w *Window) stripCornerBitmap(c *gfx.Canvas, slot int, right bool, active, base gfx.Color, rad float32) gfx.Bitmap {
	scale := c.PixelScale()
	if scale <= 0 {
		scale = 1
	}
	key := stripCornerKey{scale: scale, active: active, base: base, radius: rad}
	cache := &w.stripCorners[slot]
	if cache.valid && cache.key == key {
		return cache.bitmap
	}
	n := max(1, int(math.Round(float64(rad*scale))))
	bmp := gfx.Bitmap{
		Pix: make([]byte, n*n*4), Width: n, Height: n, Stride: n * 4,
		ID: stripCornerIDs.Add(1), Version: 1,
	}
	const samples = 4
	alpha := base.Alpha
	for iy := 0; iy < n; iy++ {
		for ix := 0; ix < n; ix++ {
			inside := 0
			for sy := 0; sy < samples; sy++ {
				for sx := 0; sx < samples; sx++ {
					x := (float32(ix) + (float32(sx)+0.5)/samples) / scale
					y := (float32(iy) + (float32(sy)+0.5)/samples) / scale
					var dx, dy float32
					if right {
						dx, dy = x, y-rad
					} else {
						dx, dy = x-rad, y-rad
					}
					if dx*dx+dy*dy <= rad*rad {
						inside++
					}
				}
			}
			ca := float32(inside) / (samples * samples)
			r := ca*active.Red + (1-ca)*base.Red
			g := ca*active.Green + (1-ca)*base.Green
			b := ca*active.Blue + (1-ca)*base.Blue
			a := alpha
			at := (iy*n + ix) * 4
			premul := func(v float32) byte { return byte(min(max(v*a*255+0.5, 0), 255)) }
			bmp.Pix[at], bmp.Pix[at+1], bmp.Pix[at+2], bmp.Pix[at+3] = premul(b), premul(g), premul(r), byte(min(max(a*255+0.5, 0), 255))
		}
	}
	cache.key, cache.bitmap, cache.valid = key, bmp, true
	return bmp
}

func (w *Window) fillStripBackground(c *gfx.Canvas, bar gfx.Rect, base, activeBg gfx.Color, active, visible *gfx.Rect) {
	if active == nil || visible == nil || visible.Width <= 0 || visible.Height <= 0 {
		c.Fill(bar, base)
		return
	}
	r, v := *active, *visible
	// Strip surface tiles the bar around the visible active rectangle, never
	// underneath it. Rectangles already carry the window opacity once.
	if v.Y > bar.Y {
		c.Fill(gfx.Rect{X: bar.X, Y: bar.Y, Width: bar.Width, Height: v.Y - bar.Y}, base)
	}
	if v.X > bar.X {
		c.Fill(gfx.Rect{X: bar.X, Y: v.Y, Width: v.X - bar.X, Height: v.Height}, base)
	}
	if right := v.X + v.Width; right < bar.X+bar.Width {
		c.Fill(gfx.Rect{X: right, Y: v.Y, Width: bar.X + bar.Width - right, Height: v.Height}, base)
	}
	if bottom := v.Y + v.Height; bottom < bar.Y+bar.Height {
		c.Fill(gfx.Rect{X: bar.X, Y: bottom, Width: bar.Width, Height: bar.Y + bar.Height - bottom}, base)
	}
	rad := min(tabCornerRadius, min(r.Width/2, r.Height))
	topVisible := v.Y <= r.Y+0.01 && v.Y+v.Height >= r.Y+rad-0.01 && rad > 0
	roundedLeft := topVisible && r.Width >= 2*rad && v.X <= r.X+0.01 && v.X+v.Width >= r.X+rad-0.01
	roundedRight := topVisible && r.Width >= 2*rad && v.X <= r.X+r.Width-rad+0.01 && v.X+v.Width >= r.X+r.Width-0.01
	if !topVisible {
		c.Fill(v, activeBg)
		return
	}
	topLeft := v.X
	if roundedLeft {
		topLeft = r.X + rad
	}
	topRight := v.X + v.Width
	if roundedRight {
		topRight = r.X + r.Width - rad
	}
	if topRight > topLeft {
		c.Fill(gfx.Rect{X: topLeft, Y: v.Y, Width: topRight - topLeft, Height: rad}, activeBg)
	}
	if v.Y+rad < v.Y+v.Height {
		c.Fill(gfx.Rect{X: v.X, Y: v.Y + rad, Width: v.Width, Height: v.Height - rad}, activeBg)
	}
	if roundedLeft {
		bmp := w.stripCornerBitmap(c, 0, false, activeBg, base, rad)
		c.DrawBitmapShaded(bmp, gfx.Rect{Width: float32(bmp.Width), Height: float32(bmp.Height)}, gfx.Rect{X: r.X, Y: r.Y, Width: rad, Height: rad}, 0, 0)
	}
	if roundedRight {
		bmp := w.stripCornerBitmap(c, 1, true, activeBg, base, rad)
		c.DrawBitmapShaded(bmp, gfx.Rect{Width: float32(bmp.Width), Height: float32(bmp.Height)}, gfx.Rect{X: r.X + r.Width - rad, Y: r.Y, Width: rad, Height: rad}, 0, 0)
	}
}
