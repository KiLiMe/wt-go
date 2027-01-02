package desktop

import (
	"github.com/vivaui/viva/gfx"
)

// Strip measurements follow the legacy MyGo strip so the tab bar keeps the
// same widths, overflow threshold and fixed control slots.
const (
	tabHeight           float32 = 30
	stripGutter         float32 = 8
	tabChrome           float32 = 68
	minTabName          float32 = 48
	maxTabName          float32 = maxTabWidth - tabChrome
	minTabWidth         float32 = minTabName + tabChrome
	maxTabWidth         float32 = 240
	tabLineRoom         float32 = 1
	stepWidth           float32 = 24
	tabStep             float32 = 176
	stripButtonSize     float32 = 28
	stripDividerGutter  float32 = 4
	stripDividerRoom    float32 = 1 + 2*stripDividerGutter
	stripButtonsGap     float32 = 2
	stripButtonsWidth   float32 = 2*stripButtonSize + 2*stripDividerRoom + 3*stripButtonsGap
	scrollControlsWidth float32 = 2*stepWidth + stripDividerRoom + stripButtonSize
	settingsButtonWidth float32 = 30
	// dragRoom matches legacy tabs_geometry.go. The Viva settings button sits
	// inside its right end, leaving a fixed 20 DIP blank drag area beside the
	// strip buttons; the total right reservation is still 56 DIP.
	dragRoom       float32 = 56
	stripDragGap   float32 = dragRoom - settingsButtonWidth - 6
	minWindowWidth         = int(stripGutter + minTabWidth + dragRoom + stripButtonsWidth + scrollControlsWidth + 3*46)
)

type stripTabGeom struct {
	index    int
	rect     gfx.Rect
	close    gfx.Rect
	contentX float32
}

// stripGeometry is the strip layout for one frame: tab positions in screen
// coordinates, the clipped viewport, and the fixed controls. The calculations
// are pure once the canvas has measured tab names.
type stripGeometry struct {
	width                      float32
	insetLeft, insetRight      float32
	contentLeft, contentRight  float32
	viewport                   gfx.Rect
	tabs                       []stripTabGeom
	scrolls                    bool
	scrollControls             bool
	scroll, maxScroll          float32
	leftArrow, rightArrow      gfx.Rect
	allTabs                    gfx.Rect
	newTab, profiles, settings gfx.Rect
	stripButtonsX              float32
	dividerAboveTabs           float32
	dividerBelowTabs           float32
	active                     int
}

func clampTabName(measured float32) float32 {
	return min(max(measured, minTabName), maxTabName)
}

// tabStripWidths splits room among tabs like the legacy tabsShare: all tabs
// take the same share clamped between the minimum and maximum, unless compact
// mode asks each tab to stop at its own measured name.
func (w *Window) tabStripWidths(c *gfx.Canvas, room float32) ([]float32, float32) {
	n := len(w.tabs.Tabs)
	if n == 0 {
		return nil, 0
	}
	share := max((room-float32(n-1)*tabLineRoom)/float32(n), 0)
	base := min(max(share, minTabWidth), maxTabWidth)
	widths := make([]float32, n)
	total := float32(0)
	compact := w.settings.TabWidth == "compact"
	for i, tab := range w.tabs.Tabs {
		tw := base
		if compact {
			name := w.tabName(tab)
			regular := clampTabName(c.TextWidthWeight(name, 13, 400))
			bold := clampTabName(c.TextWidthWeight(name, 13, 700))
			asked := max(regular, bold) + tabChrome
			tw = min(tw, asked)
		}
		widths[i] = tw
		total += tw
	}
	total += float32(n-1) * tabLineRoom
	return widths, total
}

func intersectRect(a, b gfx.Rect) gfx.Rect {
	x := max(a.X, b.X)
	y := max(a.Y, b.Y)
	right := min(a.Right(), b.Right())
	bottom := min(a.Bottom(), b.Bottom())
	if right <= x || bottom <= y {
		return gfx.Rect{}
	}
	return gfx.Rect{X: x, Y: y, Width: right - x, Height: bottom - y}
}

func (w *Window) layoutStrip(c *gfx.Canvas, width float32) stripGeometry {
	insetLeft, insetRight := c.TitlebarInsets()
	g := stripGeometry{width: width, insetLeft: insetLeft, insetRight: insetRight, active: w.tabs.Active}
	g.contentLeft = insetLeft + stripGutter
	g.settings = gfx.Rect{X: width - insetRight - 6 - settingsButtonWidth, Y: 10, Width: settingsButtonWidth, Height: 26}
	// The reserved dragRoom begins at the strip's right content edge and ends
	// at the window-control inset, with the settings button at its right end.
	g.contentRight = width - insetRight - dragRoom
	if g.contentRight < g.contentLeft {
		g.contentRight = g.contentLeft
	}

	n := len(w.tabs.Tabs)
	avail := max(0, g.contentRight-g.contentLeft-stripButtonsWidth)
	widths, total := w.tabStripWidths(c, avail)
	scrolls := n > 0 && total > avail+0.01
	var viewportW float32
	if scrolls {
		g.scrolls = true
		if avail >= scrollControlsWidth+1 {
			g.scrollControls = true
			viewportW = avail - scrollControlsWidth
			widths, total = w.tabStripWidths(c, viewportW)
			g.viewport = gfx.Rect{X: g.contentLeft + stepWidth, Y: 8, Width: viewportW, Height: tabHeight}
			g.leftArrow = gfx.Rect{X: g.contentLeft, Y: 9, Width: stepWidth, Height: 28}
			g.rightArrow = gfx.Rect{X: g.viewport.Right(), Y: 9, Width: stepWidth, Height: 28}
			g.allTabs = gfx.Rect{X: g.rightArrow.Right() + stripDividerRoom, Y: 9, Width: stripButtonSize, Height: stripButtonSize}
			g.stripButtonsX = g.allTabs.Right()
			g.dividerAboveTabs = g.rightArrow.Right() + 4
		} else {
			// Narrower than the usable minimum: keep the fixed buttons anchored
			// right and show a clipped viewport instead of overlapping controls
			// or collapsing the viewport to zero.
			viewportW = avail
			g.stripButtonsX = g.contentRight - stripButtonsWidth
			widths, total = w.tabStripWidths(c, viewportW)
			g.viewport = gfx.Rect{X: g.contentLeft, Y: 8, Width: viewportW, Height: tabHeight}
		}
		g.maxScroll = max(0, total-viewportW)
	} else {
		g.viewport = gfx.Rect{X: g.contentLeft, Y: 8, Width: max(total, 0), Height: tabHeight}
		g.stripButtonsX = g.contentLeft + total
	}
	g.scroll = w.tabStrip.scroll
	if g.scroll > g.maxScroll {
		g.scroll = g.maxScroll
	}
	if g.scroll < 0 {
		g.scroll = 0
	}

	// The active tab is revealed for the frames a change asks for, then the
	// user may scroll the strip away from it like the legacy strip does.
	if w.tabStrip.reveal > 0 && n > 0 && g.scrolls {
		active := min(max(w.tabs.Active, 0), n-1)
		left, right := float32(0), float32(0)
		acc := float32(0)
		for i, tw := range widths {
			if i > 0 {
				acc += tabLineRoom
			}
			if i == active {
				left, right = acc, acc+tw
				break
			}
			acc += tw
		}
		if left < g.scroll {
			g.scroll = left
		} else if right > g.scroll+viewportW {
			g.scroll = right - viewportW
		}
		if g.scroll > g.maxScroll {
			g.scroll = g.maxScroll
		}
		if g.scroll < 0 {
			g.scroll = 0
		}
	}
	w.tabStrip.scroll = g.scroll
	w.tabStrip.maxScroll = g.maxScroll

	g.tabs = make([]stripTabGeom, n)
	acc := float32(0)
	for i := 0; i < n; i++ {
		if i > 0 {
			acc += tabLineRoom
		}
		tw := widths[i]
		x := g.contentLeft + acc - g.scroll
		if g.scrolls {
			x = g.viewport.X + acc - g.scroll
		}
		g.tabs[i] = stripTabGeom{
			index:    i,
			contentX: acc,
			rect:     gfx.Rect{X: x, Y: 8, Width: tw, Height: tabHeight},
			close:    gfx.Rect{X: x + tw - 32, Y: 10, Width: 26, Height: 26},
		}
		acc += tw
	}

	bx := g.stripButtonsX
	// stripButtons is [divider 9][gap 2][new 28][gap 2][divider 9][gap 2][profiles 28].
	g.newTab = gfx.Rect{X: bx + stripDividerRoom + stripButtonsGap, Y: 9, Width: stripButtonSize, Height: stripButtonSize}
	g.dividerBelowTabs = bx + 4
	mid := bx + stripDividerRoom + stripButtonsGap + stripButtonSize + stripButtonsGap
	g.profiles = gfx.Rect{X: mid + stripDividerRoom + stripButtonsGap, Y: 9, Width: stripButtonSize, Height: stripButtonSize}
	return g
}
