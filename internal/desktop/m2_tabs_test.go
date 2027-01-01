//go:build linux || darwin

package desktop

import (
	"fmt"
	"image"
	"strings"
	"testing"
	"time"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/headless"

	"vivaterm/internal/action"
	"vivaterm/internal/pane"
	"vivaterm/internal/profile"
	"vivaterm/internal/store"
	"vivaterm/locales"
)

const stripReadScript = `while IFS= read -r line; do printf 'got=%s\r\n' "$line"; done`

func openStripWindow(t *testing.T, width, height int, cfg store.Settings) (*Window, *headless.Session) {
	t.Helper()
	cfg.Language = "en"
	cfg.ConfirmClose = store.ConfirmNever
	cfg.CloseOnLastTab = false
	w, s := openTest(t, cfg, "/bin/sh", "-c", stripReadScript)
	if err := s.Resize(width, height); err != nil {
		t.Fatal(err)
	}
	if err := s.Frame(); err != nil {
		t.Fatal(err)
	}
	return w, s
}

func nextDummyPaneID(w *Window) pane.ID {
	used := map[pane.ID]bool{}
	for _, tab := range w.tabs.Tabs {
		for _, id := range tab.IDs() {
			used[id] = true
		}
	}
	for id := pane.ID(10000); ; id++ {
		if !used[id] {
			return id
		}
	}
}

// newDummyTab makes a strip tab with a pane ID of its own (so its hit targets
// are unique) but no terminal view; activating it paints the empty window
// state safely.
func newDummyTab(w *Window, name string) *pane.Tab {
	root := &pane.Node{ID: nextDummyPaneID(w)}
	return &pane.Tab{Name: name, Root: root}
}

func addDummyTabs(w *Window, names ...string) []*pane.Tab {
	out := make([]*pane.Tab, 0, len(names))
	for _, name := range names {
		tab := newDummyTab(w, name)
		w.tabs.Tabs = append(w.tabs.Tabs, tab)
		out = append(out, tab)
	}
	return out
}

func tabOrder(w *Window) []string {
	out := make([]string, len(w.tabs.Tabs))
	for i, tab := range w.tabs.Tabs {
		out[i] = w.tabName(tab)
	}
	return out
}

func stripTabCenter(w *Window, i int) (float32, float32) {
	r := w.stripGeom.tabs[i].rect
	return r.X + r.Width/2, r.Y + r.Height/2
}

func countDiffRegion(a, b *image.RGBA, r gfx.Rect) int {
	if a == nil || b == nil {
		return 0
	}
	x0 := max(int(r.X), 0)
	y0 := max(int(r.Y), 0)
	x1 := min(int(r.X+r.Width), a.Bounds().Dx())
	y1 := min(int(r.Y+r.Height), a.Bounds().Dy())
	x1 = min(x1, b.Bounds().Dx())
	y1 = min(y1, b.Bounds().Dy())
	diff := 0
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			if a.RGBAAt(x, y) != b.RGBAAt(x, y) {
				diff++
			}
		}
	}
	return diff
}

func TestStripTabWidthsAndOverflowThreshold(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	w, s := openStripWindow(t, 900, 600, store.Default())
	w.tabs.Tabs[0].Name = "PowerShell 7"
	s.Frame()
	g := w.stripGeom
	if g.scrolls {
		t.Fatalf("one tab overflowed: max=%v", g.maxScroll)
	}
	if g.tabs[0].rect.Width != maxTabWidth {
		t.Fatalf("alone tab width = %v, want %v", g.tabs[0].rect.Width, maxTabWidth)
	}
	if _, ok := findNode(s, locales.AllTabs(), gfx.RoleButton, 0); ok {
		t.Fatal("All tabs button shows without overflow")
	}
	if _, ok := findNode(s, locales.ScrollTabsLeft(), gfx.RoleButton, 0); ok {
		t.Fatal("left scroll arrow shows without overflow")
	}

	addDummyTabs(w, "PowerShell 7", "PowerShell 7", "PowerShell 7", "PowerShell 7")
	s.Frame()
	g = w.stripGeom
	if g.scrolls {
		t.Fatalf("five tabs overflowed a 900 DIP strip: width=%v left=%v right=%v viewport=%v max=%v tab=%v", g.width, g.contentLeft, g.contentRight, g.viewport, g.maxScroll, g.tabs[0].rect.Width)
	}
	crowded := g.tabs[0].rect.Width
	if !(crowded < maxTabWidth && crowded >= minTabWidth) {
		t.Fatalf("five tabs width = %v, want inside [%v,%v]", crowded, minTabWidth, maxTabWidth)
	}
	// The next tab outgrows the narrow room left beside titlebar insets and
	// turns on the scroll controls.
	addDummyTabs(w, "PowerShell 7")
	s.Frame()
	g = w.stripGeom
	if !g.scrolls {
		t.Fatal("six tabs did not overflow a 900 DIP strip")
	}
	if g.tabs[0].rect.Width != minTabWidth {
		t.Fatalf("overflow tab width = %v, want min %v", g.tabs[0].rect.Width, minTabWidth)
	}
	if g.maxScroll <= 0 {
		t.Fatalf("overflow maxScroll = %v", g.maxScroll)
	}
	for _, label := range []string{locales.ScrollTabsLeft(), locales.ScrollTabsRight(), locales.AllTabs()} {
		if _, ok := findNode(s, label, gfx.RoleButton, 0); !ok {
			t.Fatalf("overflow missing %q button", label)
		}
	}
	// Fixed arrow/list/button geometry contracts.
	if g.leftArrow.X != g.contentLeft || g.viewport.X != g.leftArrow.Right() {
		t.Fatalf("left arrow/viewport = %v / %v", g.leftArrow, g.viewport)
	}
	if g.rightArrow.X != g.viewport.Right() {
		t.Fatalf("right arrow = %v after viewport %v", g.rightArrow, g.viewport)
	}
	if g.allTabs.X != g.rightArrow.Right()+stripDividerRoom {
		t.Fatalf("All tabs = %v after right arrow %v", g.allTabs, g.rightArrow)
	}
	if g.newTab.X != g.allTabs.Right()+stripDividerRoom+stripButtonsGap {
		t.Fatalf("new tab = %v after All tabs %v", g.newTab, g.allTabs)
	}
	if g.profiles.Right() != g.contentRight || g.settings.X-g.contentRight != stripDragGap {
		t.Fatalf("controls end %v contentRight %v settings %v drag gap %v", g.profiles.Right(), g.contentRight, g.settings, g.settings.X-g.contentRight)
	}
	if g.leftArrow.Y != 9 || g.newTab.Y != 9 || g.settings.Y != 10 {
		t.Fatalf("button Y positions left=%v new=%v settings=%v", g.leftArrow.Y, g.newTab.Y, g.settings.Y)
	}

	more := make([]string, 14)
	for i := range more {
		more[i] = "PowerShell 7"
	}
	addDummyTabs(w, more...)
	s.Frame()
	g = w.stripGeom
	if len(w.tabs.Tabs) != 20 || !g.scrolls || g.maxScroll <= 0 {
		t.Fatalf("20 tabs: n=%d scrolls=%v max=%v", len(w.tabs.Tabs), g.scrolls, g.maxScroll)
	}
	if g.tabs[0].rect.Width != minTabWidth {
		t.Fatalf("20 tabs width = %v", g.tabs[0].rect.Width)
	}
}

func TestStripCompactWidthsFollowNames(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg := store.Default()
	cfg.TabWidth = "compact"
	w, s := openStripWindow(t, 900, 600, cfg)
	w.tabs.Tabs[0].Name = "A"
	s.Frame()
	short := w.stripGeom.tabs[0].rect.Width
	if short != minTabWidth {
		t.Fatalf("compact short tab = %v, want %v", short, minTabWidth)
	}
	w.tabs.Tabs[0].Name = "A very long tab title that asks for the widest tab allowed"
	s.Frame()
	long := w.stripGeom.tabs[0].rect.Width
	if long <= short || long > maxTabWidth {
		t.Fatalf("compact long tab = %v after short %v (max %v)", long, short, maxTabWidth)
	}
	// Equal mode ignores the short name and takes the widest share.
	cfg.TabWidth = "equal"
	w2, s2 := openStripWindow(t, 900, 600, cfg)
	w2.tabs.Tabs[0].Name = "A"
	s2.Frame()
	if got := w2.stripGeom.tabs[0].rect.Width; got != maxTabWidth {
		t.Fatalf("equal short tab = %v, want %v", got, maxTabWidth)
	}
}

func TestStripButtonsStayPutAcrossActiveTab(t *testing.T) {
	names := []string{"PowerShell 7", "π - vivaterm", "长一点的标签名字在这里", "pwsh"}
	for _, width := range []int{520, 900, 1200} {
		t.Run(fmt.Sprintf("w%d", width), func(t *testing.T) {
			t.Setenv("XDG_CONFIG_HOME", t.TempDir())
			w, s := openStripWindow(t, width, 600, store.Default())
			w.tabs.Tabs[0].Name = names[0]
			addDummyTabs(w, names[1:]...)
			var wantNew, wantProfiles float32
			var firstOverflow bool
			for active := range names {
				w.activateTab(active)
				s.Frame()
				g := w.stripGeom
				if active == 0 {
					wantNew, wantProfiles = g.newTab.X, g.profiles.X
					firstOverflow = g.scrolls
				} else {
					if g.newTab.X != wantNew || g.profiles.X != wantProfiles {
						t.Fatalf("active %d moved buttons to (%v,%v), want (%v,%v)", active, g.newTab.X, g.profiles.X, wantNew, wantProfiles)
					}
					if g.scrolls != firstOverflow {
						t.Fatalf("active %d changed overflow from %v to %v", active, firstOverflow, g.scrolls)
					}
				}
				n, ok := nodeWithID(s, gfx.Item(1))
				if !ok || n.Bounds.X != g.newTab.X || n.Bounds.Width != g.newTab.Width {
					t.Fatalf("active %d new button node %+v vs geom %v", active, n, g.newTab)
				}
			}
			// With room to spare the buttons follow the tabs instead of the
			// far edge of the strip.
			if !firstOverflow {
				if wantProfiles > float32(width)*0.9 {
					t.Fatalf("buttons sit at %v in a %d DIP strip", wantProfiles, width)
				}
			}
		})
	}
}

func TestStripWheelAndScrollControls(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	w, s := openStripWindow(t, 900, 600, store.Default())
	w.tabs.Tabs[0].Name = "Tab 0"
	addDummyTabs(w, "Tab 1", "Tab 2", "Tab 3", "Tab 4", "Tab 5", "Tab 6", "Tab 7", "Tab 8", "Tab 9",
		"Tab 10", "Tab 11", "Tab 12", "Tab 13", "Tab 14", "Tab 15", "Tab 16", "Tab 17", "Tab 18", "Tab 19")
	w.tabStrip.reveal = 0
	s.Frame()
	g := w.stripGeom
	if !g.scrolls || g.maxScroll <= 0 {
		t.Fatalf("20 tabs did not overflow: %+v", g)
	}
	if w.tabStrip.scroll != 0 {
		t.Fatalf("initial scroll = %v", w.tabStrip.scroll)
	}
	left, ok := findNode(s, locales.ScrollTabsLeft(), gfx.RoleButton, 0)
	if !ok {
		t.Fatal("left arrow missing")
	}
	right, ok := findNode(s, locales.ScrollTabsRight(), gfx.RoleButton, 0)
	if !ok {
		t.Fatal("right arrow missing")
	}
	imgStart, err := s.Image()
	if err != nil {
		t.Fatal(err)
	}
	// The start arrow is faded and harmless at the start of the range.
	clickNode(t, s, left)
	if w.tabStrip.scroll != 0 {
		t.Fatalf("left arrow moved start offset to %v", w.tabStrip.scroll)
	}
	imgAfterRight, err := s.Image()
	if err != nil {
		t.Fatal(err)
	}
	if countDiffRegion(imgStart, imgAfterRight, g.leftArrow) == 0 {
		t.Fatal("left arrow did not fade at the start of the range")
	}
	// Right step moves by tabStep, then the left arrow moves back.
	clickNode(t, s, right)
	want := min(tabStep, g.maxScroll)
	if absF(w.tabStrip.scroll-want) > 0.01 {
		t.Fatalf("right arrow scroll = %v, want %v", w.tabStrip.scroll, want)
	}
	scrollAfterRight := w.tabStrip.scroll
	clickNode(t, s, left)
	wantBack := max(0, scrollAfterRight-tabStep)
	if absF(w.tabStrip.scroll-wantBack) > 0.01 {
		t.Fatalf("left arrow moved back to %v, want %v", w.tabStrip.scroll, wantBack)
	}
	// Right arrow at the end clamps.
	w.scrollTabs(g.maxScroll + 500)
	s.Frame()
	if w.tabStrip.scroll != g.maxScroll {
		t.Fatalf("scroll did not clamp to max: %v vs %v", w.tabStrip.scroll, g.maxScroll)
	}
	clickNode(t, s, right)
	if w.tabStrip.scroll != g.maxScroll {
		t.Fatalf("right arrow at end moved to %v, want %v", w.tabStrip.scroll, g.maxScroll)
	}

	// Wheel scrolls horizontally: DeltaX wins over DeltaY, positive moves
	// right, and Ctrl does not turn it into another action (legacy handler).
	w.scrollTabs(800)
	s.Frame()
	before := w.tabStrip.scroll
	if err := s.Scroll(gfx.ScrollEvent{X: 400, Y: 20, DeltaY: -99}); err != nil {
		t.Fatal(err)
	}
	s.Frame()
	if absF(w.tabStrip.scroll-(before-99)) > 0.01 {
		t.Fatalf("wheel DeltaY scroll = %v, want %v", w.tabStrip.scroll, before-99)
	}
	before = w.tabStrip.scroll
	if err := s.Scroll(gfx.ScrollEvent{X: 400, Y: 20, DeltaX: -50, DeltaY: 120}); err != nil {
		t.Fatal(err)
	}
	s.Frame()
	if absF(w.tabStrip.scroll-(before-50)) > 0.01 {
		t.Fatalf("wheel DeltaX scroll = %v, want %v", w.tabStrip.scroll, before-50)
	}
	// scrollMultiplier is a terminal wheel setting in legacy, not a strip one.
	w.settings.ScrollMultiplier = 2
	before = w.tabStrip.scroll
	if err := s.Scroll(gfx.ScrollEvent{X: 400, Y: 20, Modifiers: gfx.ModifierControl, DeltaY: -30}); err != nil {
		t.Fatal(err)
	}
	s.Frame()
	if absF(w.tabStrip.scroll-(before-30)) > 0.01 {
		t.Fatalf("strip wheel with Ctrl/multiplier = %v, want %v", w.tabStrip.scroll, before-30)
	}
	if w.tabs.Active != 0 {
		t.Fatalf("Ctrl+wheel changed the active tab to %d", w.tabs.Active)
	}
	// Clamp both ends.
	w.scrollTabs(-99999)
	s.Frame()
	if w.tabStrip.scroll != 0 {
		t.Fatalf("scroll did not clamp to zero: %v", w.tabStrip.scroll)
	}
	w.scrollTabs(99999)
	s.Frame()
	if w.tabStrip.scroll != w.stripGeom.maxScroll {
		t.Fatalf("scroll did not clamp to max: %v vs %v", w.tabStrip.scroll, w.stripGeom.maxScroll)
	}

	// A strip that fits does not scroll or show arrows.
	w2, s2 := openStripWindow(t, 900, 600, store.Default())
	w2.tabs.Tabs[0].Name = "One"
	addDummyTabs(w2, "Two")
	s2.Frame()
	if err := s2.Scroll(gfx.ScrollEvent{X: 300, Y: 20, DeltaY: -99}); err != nil {
		t.Fatal(err)
	}
	s2.Frame()
	if w2.tabStrip.scroll != 0 || w2.stripGeom.scrolls {
		t.Fatalf("fitting strip scrolled: %v", w2.tabStrip.scroll)
	}
}

func TestStripActiveReveal(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	w, s := openStripWindow(t, 900, 600, store.Default())
	w.tabs.Tabs[0].Name = "Tab 0"
	names := make([]string, 19)
	for i := range names {
		names[i] = fmt.Sprintf("Tab %d", i+1)
	}
	addDummyTabs(w, names...)
	w.tabStrip.reveal = 0
	s.Frame()
	if w.tabStrip.scroll != 0 {
		t.Fatalf("initial scroll = %v", w.tabStrip.scroll)
	}

	// Switching to the last tab reveals it.
	w.activateTab(19)
	s.Frame()
	if w.tabStrip.scroll <= 0 {
		t.Fatal("activate last tab did not reveal it")
	}
	g := w.stripGeom
	active := g.tabs[19].rect
	if vis := intersectRect(active, g.viewport); vis.Width < active.Width-0.5 {
		t.Fatalf("active last tab not visible: active=%v viewport=%v scroll=%v", active, g.viewport, w.tabStrip.scroll)
	}
	s.Frame()
	// After the reveal frames, manual scroll is left alone.
	w.scrollTabs(-200)
	s.Frame()
	away := w.tabStrip.scroll
	s.Frame()
	if w.tabStrip.scroll != away {
		t.Fatalf("reveal snapped scroll back from %v to %v", away, w.tabStrip.scroll)
	}

	// Ctrl+Tab repeat/wrap lands on the last tab and reveals it again.
	w.activateTab(0)
	s.Frame()
	w.tabStrip.reveal = 0
	s.Frame()
	if !w.dispatch(action.TabPrev, false) || w.tabs.Active != 19 {
		t.Fatalf("TabPrev active=%d", w.tabs.Active)
	}
	s.Frame()
	g = w.stripGeom
	active = g.tabs[19].rect
	if vis := intersectRect(active, g.viewport); vis.Width < active.Width-0.5 {
		t.Fatalf("TabPrev did not reveal active: %v", active)
	}

	// A new tab inserted at the end comes into view.
	s.Frame()
	w.tabStrip.reveal = 0
	w.scrollTabs(0)
	s.Frame()
	newTab := newDummyTab(w, "Newest")
	w.insertTab(newTab)
	s.Frame()
	g = w.stripGeom
	last := len(w.tabs.Tabs) - 1
	if w.tabs.Active != last {
		t.Fatalf("new tab active=%d, want %d", w.tabs.Active, last)
	}
	active = g.tabs[last].rect
	if vis := intersectRect(active, g.viewport); vis.Width < active.Width-0.5 {
		t.Fatalf("new tab not revealed: %+v", active)
	}

	// Closing the active last tab reveals the neighbor that takes over.
	w.closeTab(last)
	s.Frame()
	g = w.stripGeom
	active = g.tabs[len(w.tabs.Tabs)-1].rect
	if vis := intersectRect(active, g.viewport); vis.Width < active.Width-0.5 {
		t.Fatalf("neighbor after close not revealed: %+v", active)
	}

	// The '+' button opens a tab at the end and reveals it too.
	w.tabStrip.reveal = 0
	w.scrollTabs(0)
	s.Frame()
	count := len(w.tabs.Tabs)
	plusX := w.stripGeom.newTab.X + w.stripGeom.newTab.Width/2
	plusY := w.stripGeom.newTab.Y + w.stripGeom.newTab.Height/2
	if err := s.Click(plusX, plusY); err != nil {
		t.Fatal(err)
	}
	s.Frame()
	if len(w.tabs.Tabs) != count+1 || w.tabs.Active != count {
		t.Fatalf("'+' opened tabs=%d active=%d, want %d/%d", len(w.tabs.Tabs), w.tabs.Active, count+1, count)
	}
	g = w.stripGeom
	active = g.tabs[count].rect
	if vis := intersectRect(active, g.viewport); vis.Width < active.Width-0.5 {
		t.Fatalf("'+' tab not revealed: %+v", active)
	}
}

func TestStripTabDragReorderAndInput(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	w, s := openStripWindow(t, 900, 600, store.Default())
	w.tabs.Tabs[0].Name = "Alpha"
	alpha := w.tabs.Tabs[0]
	alphaView := w.views.Get(alpha.Focus.ID)
	for _, name := range []string{"Beta", "Gamma"} {
		if err := w.openTabIn(profile.Profile{Name: name, Command: "/bin/sh", Args: []string{"-c", stripReadScript}}, ""); err != nil {
			t.Fatal(err)
		}
	}
	s.Frame()
	if len(w.tabs.Tabs) != 3 || w.tabs.Active != 2 {
		t.Fatalf("setup tabs=%v active=%d", tabOrder(w), w.tabs.Active)
	}
	fromX, y := stripTabCenter(w, 0)
	toX, _ := stripTabCenter(w, 2)
	if err := s.Press(fromX, y); err != nil {
		t.Fatal(err)
	}
	if err := s.Move(toX, y); err != nil {
		t.Fatal(err)
	}
	if w.tabDrag == nil || !w.tabDrag.moved || w.tabDrag.drop != 2 {
		t.Fatalf("drag state = %+v", w.tabDrag)
	}
	if err := s.Release(toX, y); err != nil {
		t.Fatal(err)
	}
	s.Frame()
	if got := strings.Join(tabOrder(w), ","); got != "Beta,Gamma,Alpha" {
		t.Fatalf("drag order = %q", got)
	}
	if w.tabs.Active != 2 {
		t.Fatalf("moved tab active = %d, want 2", w.tabs.Active)
	}
	if got := w.currentTitle(); got != "Alpha" {
		t.Fatalf("title after drag = %q", got)
	}
	if !pumpUntil(t, s, func() bool { return terminalFocused(s) }) {
		t.Fatal("terminal focus not restored after drag reorder")
	}
	if err := s.Type("hello"); err != nil {
		t.Fatal(err)
	}
	if err := s.Keys("enter"); err != nil {
		t.Fatal(err)
	}
	if !pumpUntil(t, s, func() bool { return strings.Contains(alphaView.Session.Contents(), "got=hello") }) {
		t.Fatalf("input after drag did not reach moved terminal: %q", alphaView.Session.Contents())
	}

	// Dragging the active tab moves it back to the front while keeping it
	// active, its pane focus and its input target.
	s.Frame()
	focusBefore := w.focus
	fromX, y = stripTabCenter(w, 2)
	toX, _ = stripTabCenter(w, 0)
	if err := s.Press(fromX, y); err != nil {
		t.Fatal(err)
	}
	if err := s.Move(toX, y); err != nil {
		t.Fatal(err)
	}
	if err := s.Release(toX, y); err != nil {
		t.Fatal(err)
	}
	s.Frame()
	if got := strings.Join(tabOrder(w), ","); got != "Alpha,Beta,Gamma" {
		t.Fatalf("second drag order = %q", got)
	}
	if w.tabs.Active != 0 || w.focus != focusBefore {
		t.Fatalf("active=%d focus=%v, want 0/%v", w.tabs.Active, w.focus, focusBefore)
	}
	if !pumpUntil(t, s, func() bool { return terminalFocused(s) }) {
		t.Fatal("terminal lost focus after dragging active tab")
	}
	if err := s.Type("world"); err != nil {
		t.Fatal(err)
	}
	if err := s.Keys("enter"); err != nil {
		t.Fatal(err)
	}
	if !pumpUntil(t, s, func() bool { return strings.Contains(alphaView.Session.Contents(), "got=world") }) {
		t.Fatalf("input after active drag did not reach terminal: %q", alphaView.Session.Contents())
	}
}

func TestStripDragIndicatorThresholdAndCancel(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	w, s := openStripWindow(t, 900, 600, store.Default())
	w.tabs.Tabs[0].Name = "A"
	addDummyTabs(w, "B", "C", "D")
	s.Frame()
	imgBefore, err := s.Image()
	if err != nil {
		t.Fatal(err)
	}
	fromX, y := stripTabCenter(w, 0)
	toX, _ := stripTabCenter(w, 2)
	if err := s.Press(fromX, y); err != nil {
		t.Fatal(err)
	}
	if err := s.Move(toX, y); err != nil {
		t.Fatal(err)
	}
	s.Frame()
	if w.tabDrag == nil || w.tabDrag.drop != 2 {
		t.Fatalf("drag state = %+v", w.tabDrag)
	}
	imgDuring, err := s.Image()
	if err != nil {
		t.Fatal(err)
	}
	g := w.stripGeom
	indicatorZone := gfx.Rect{X: g.tabs[2].rect.Right() - 6, Y: 12, Width: 12, Height: 16}
	if countDiffRegion(imgBefore, imgDuring, indicatorZone) == 0 {
		t.Fatalf("no insertion indicator beside tab %v", g.tabs[2].rect)
	}
	// Dragging out of the strip cancels the move and the click.
	if err := s.Move(toX, stripHeight+30); err != nil {
		t.Fatal(err)
	}
	if err := s.Release(toX, stripHeight+30); err != nil {
		t.Fatal(err)
	}
	s.Frame()
	if got := strings.Join(tabOrder(w), ","); got != "A,B,C,D" {
		t.Fatalf("canceled drag reordered to %q", got)
	}
	if w.tabs.Active != 0 {
		t.Fatalf("canceled drag activated tab %d", w.tabs.Active)
	}

	// Fixed buttons are not drag sources: pressing the profile menu and
	// moving over a tab reorders nothing and starts no drag.
	bx := w.stripGeom.profiles.X + w.stripGeom.profiles.Width/2
	by := w.stripGeom.profiles.Y + w.stripGeom.profiles.Height/2
	if err := s.Press(bx, by); err != nil {
		t.Fatal(err)
	}
	if err := s.Move(fromX, y); err != nil {
		t.Fatal(err)
	}
	if w.tabDrag != nil {
		t.Fatalf("pressing a fixed button started a tab drag: %+v", w.tabDrag)
	}
	if err := s.Release(fromX, y); err != nil {
		t.Fatal(err)
	}
	s.Frame()
	if got := strings.Join(tabOrder(w), ","); got != "A,B,C,D" {
		t.Fatalf("fixed button press reordered to %q", got)
	}

	// Pressing an inactive tab and moving less than the threshold is a click.
	fromX, y = stripTabCenter(w, 1)
	if err := s.Press(fromX, y); err != nil {
		t.Fatal(err)
	}
	if err := s.Move(fromX+3, y+1); err != nil {
		t.Fatal(err)
	}
	if err := s.Release(fromX+3, y+1); err != nil {
		t.Fatal(err)
	}
	s.Frame()
	if w.tabs.Active != 1 {
		t.Fatalf("sub-threshold press active = %d, want 1", w.tabs.Active)
	}
	if got := strings.Join(tabOrder(w), ","); got != "A,B,C,D" {
		t.Fatalf("sub-threshold press reordered to %q", got)
	}

	// Dragging the first tab to the last and the last to the first.
	fromX, y = stripTabCenter(w, 0)
	toX, _ = stripTabCenter(w, 3)
	s.Press(fromX, y)
	s.Move(toX, y)
	s.Release(toX, y)
	s.Frame()
	if got := strings.Join(tabOrder(w), ","); got != "B,C,D,A" {
		t.Fatalf("first-to-last = %q", got)
	}
	if w.tabs.Active != 3 {
		t.Fatalf("first-to-last active = %d", w.tabs.Active)
	}
	fromX, y = stripTabCenter(w, 3)
	toX, _ = stripTabCenter(w, 0)
	s.Press(fromX, y)
	s.Move(toX, y)
	s.Release(toX, y)
	s.Frame()
	if got := strings.Join(tabOrder(w), ","); got != "A,B,C,D" {
		t.Fatalf("last-to-first = %q", got)
	}
	if w.tabs.Active != 0 {
		t.Fatalf("last-to-first active = %d", w.tabs.Active)
	}
}

func TestStripSingleTabAndSettingsDrag(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	w, s := openStripWindow(t, 900, 600, store.Default())
	w.tabs.Tabs[0].Name = "Only"
	s.Frame()
	x, y := stripTabCenter(w, 0)
	if err := s.Press(x, y); err != nil {
		t.Fatal(err)
	}
	if err := s.Move(x+100, y); err != nil {
		t.Fatal(err)
	}
	if err := s.Release(x+100, y); err != nil {
		t.Fatal(err)
	}
	s.Frame()
	if len(w.tabs.Tabs) != 1 || w.tabs.Active != 0 {
		t.Fatalf("single tab drag changed active/tabs: %d/%d", len(w.tabs.Tabs), w.tabs.Active)
	}

	// The settings tab participates in reordering like any other tab.
	if !w.dispatch(action.Settings, false) {
		t.Fatal("settings did not open")
	}
	s.Frame()
	if w.settingsTab == nil || w.tabs.Active != 1 || !w.showingSettings() {
		t.Fatalf("settings tab setup active=%d", w.tabs.Active)
	}
	fromX, y := stripTabCenter(w, 1)
	toX, _ := stripTabCenter(w, 0)
	if err := s.Press(fromX, y); err != nil {
		t.Fatal(err)
	}
	if err := s.Move(toX, y); err != nil {
		t.Fatal(err)
	}
	if err := s.Release(toX, y); err != nil {
		t.Fatal(err)
	}
	s.Frame()
	if w.tabs.Tabs[0] != w.settingsTab || w.tabs.Active != 0 || !w.showingSettings() {
		t.Fatalf("settings drag order=%v active=%d showing=%v", tabOrder(w), w.tabs.Active, w.showingSettings())
	}
}

func TestStripDragEdgeAutoScroll(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	w, s := openStripWindow(t, 900, 600, store.Default())
	w.tabs.Tabs[0].Name = "Tab 0"
	names := make([]string, 19)
	for i := range names {
		names[i] = fmt.Sprintf("Tab %d", i+1)
	}
	addDummyTabs(w, names...)
	w.tabStrip.reveal = 0
	s.Frame()
	g := w.stripGeom
	if !g.scrolls || g.maxScroll <= 0 || w.tabStrip.scroll != 0 {
		t.Fatalf("overflow setup scroll=%v max=%v", w.tabStrip.scroll, g.maxScroll)
	}
	fromX, y := stripTabCenter(w, 0)
	if err := s.Press(fromX, y); err != nil {
		t.Fatal(err)
	}
	edgeX := g.viewport.Right() - 4
	if err := s.Move(edgeX, y); err != nil {
		t.Fatal(err)
	}
	s.Frame()
	if w.tabStrip.scroll <= 0 {
		t.Fatal("drag at right edge did not scroll the tabs")
	}
	before := w.tabStrip.scroll
	if err := s.Advance(80 * time.Millisecond); err != nil {
		t.Fatal(err)
	}
	s.Frame()
	if w.tabStrip.scroll <= before {
		t.Fatalf("held edge did not keep scrolling: %v -> %v", before, w.tabStrip.scroll)
	}
	// Moving toward the left edge scrolls back.
	before = w.tabStrip.scroll
	if err := s.Move(g.viewport.X+4, y); err != nil {
		t.Fatal(err)
	}
	s.Frame()
	if w.tabStrip.scroll >= before {
		t.Fatalf("drag at left edge did not scroll back: %v -> %v", before, w.tabStrip.scroll)
	}
	if err := s.Release(g.viewport.X+4, y); err != nil {
		t.Fatal(err)
	}
	s.Frame()
}
