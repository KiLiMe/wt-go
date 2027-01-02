package desktop

import (
	"testing"

	"github.com/vivaui/viva/gfx"

	"vivaterm/locales"
)

func TestWindowMenuItemsAndDisabledNavigation(t *testing.T) {
	language("en")
	w := &Window{}
	items := w.windowMenuItems()
	want := []struct {
		label    string
		disabled bool
	}{
		{locales.Restore(), true},
		{locales.Minimize(), false},
		{locales.Maximize(), true},
		{"", false},
		{locales.CloseWindow(), false},
		{locales.Settings(), false},
	}
	if len(items) != len(want) {
		t.Fatalf("items = %d, want %d", len(items), len(want))
	}
	for i, w := range want {
		if items[i].label != w.label || items[i].disabled != w.disabled {
			t.Fatalf("item %d = %q disabled=%v, want %q disabled=%v", i, items[i].label, items[i].disabled, w.label, w.disabled)
		}
		if w.label != "" && !w.disabled && items[i].run == nil {
			t.Fatalf("enabled item %d %q has no action", i, w.label)
		}
	}
	if got := firstMenuItem(items); got != 1 {
		t.Fatalf("first selectable item = %d, want Minimize at 1", got)
	}
	if got := nextMenuItem(items, 1, -1); got != 5 {
		t.Fatalf("Up from Minimize = %d, want Settings at 5", got)
	}
	if got := nextMenuItem(items, 1, 1); got != 4 {
		t.Fatalf("Down from Minimize = %d, want Close Window at 4", got)
	}
	selected := 0
	if run, closed := menuKeyEvent(gfx.KeyEvent{Key: gfx.KeyEnter}, items, &selected); run != nil || !closed {
		t.Fatalf("Enter on disabled row = run=%v closed=%v, want no action and close", run != nil, closed)
	}
	// A letter that only names disabled Restore does not move the selection.
	selected = 1
	menuKeyEvent(gfx.KeyEvent{Text: "r"}, items, &selected)
	if selected != 1 {
		t.Fatalf("letter r selected %d, want unchanged Minimize 1", selected)
	}
}

func TestWindowMenuBlankGeometryAndControls(t *testing.T) {
	g := stripGeometry{
		width:       960,
		insetLeft:   70,
		insetRight:  138,
		contentLeft: 78, contentRight: 766,
		viewport: gfx.Rect{X: 78, Y: 8, Width: 400, Height: 30},
		tabs: []stripTabGeom{
			{index: 0, rect: gfx.Rect{X: 78, Y: 8, Width: 180, Height: 30}, close: gfx.Rect{X: 226, Y: 10, Width: 26, Height: 26}},
			{index: 1, rect: gfx.Rect{X: 268, Y: 8, Width: 180, Height: 30}},
		},
		scrolls: true, scrollControls: true,
		leftArrow:  gfx.Rect{X: 78, Y: 9, Width: 24, Height: 28},
		rightArrow: gfx.Rect{X: 478, Y: 9, Width: 24, Height: 28},
		allTabs:    gfx.Rect{X: 506, Y: 9, Width: 28, Height: 28},
		newTab:     gfx.Rect{X: 610, Y: 9, Width: 28, Height: 28},
		profiles:   gfx.Rect{X: 652, Y: 9, Width: 28, Height: 28},
		settings:   gfx.Rect{X: 786, Y: 10, Width: 30, Height: 26},
	}
	blank := []struct{ x, y float32 }{
		{300, 4},  // top margin above the tabs
		{263, 20}, // gap between tabs
		{770, 19}, // dragRoom gap before the settings button
		{700, 25}, // blank strip after the fixed buttons
	}
	for _, p := range blank {
		if !g.blankWindowMenuPoint(p.x, p.y) {
			t.Errorf("point (%v,%v) should be blank window-menu area", p.x, p.y)
		}
	}
	blocked := []struct{ x, y float32 }{
		{120, 20},          // tab body
		{239, 20},          // tab close button
		{35, 20},           // leading traffic lights / inset
		{89, 20},           // left scroll arrow
		{490, 20},          // right scroll arrow
		{520, 20},          // all-tabs button
		{624, 20},          // new tab button
		{666, 20},          // profiles button
		{800, 20},          // settings button
		{930, 20},          // trailing Viva window buttons
		{300, stripHeight}, // terminal starts below the strip
		{-1, 20},
		{960, 20},
	}
	for _, p := range blocked {
		if g.blankWindowMenuPoint(p.x, p.y) {
			t.Errorf("point (%v,%v) should not be blank window-menu area", p.x, p.y)
		}
	}
	// A tab scrolled out of the viewport no longer claims its clipped cell.
	g = stripGeometry{
		width:    400,
		viewport: gfx.Rect{X: 0, Y: 8, Width: 300, Height: 30},
		tabs:     []stripTabGeom{{rect: gfx.Rect{X: -100, Y: 8, Width: 120, Height: 30}}},
	}
	if !g.blankWindowMenuPoint(100, 20) {
		t.Error("clipped tab outside viewport should not block blank point inside viewport")
	}
}

func TestWindowMenuSafeWithoutNativeReference(t *testing.T) {
	var w Window
	w.minimizeWindow()
	w.requestWindowClose()
	w.closeWindowMenu()
	w.windowResized(gfx.Size{Width: 500, Height: 300})
	if w.winMenu != nil {
		t.Fatal("menu state survived without a native window")
	}
}
