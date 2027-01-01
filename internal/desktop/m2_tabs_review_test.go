//go:build linux || darwin

package desktop

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/headless"

	"vivaterm/internal/action"
	"vivaterm/internal/palette"
	"vivaterm/internal/store"
	"vivaterm/locales"
)

func TestRepeatAfterAboutShiftEnterIsSwallowed(t *testing.T) {
	f := openRepeatFixture(t)
	f.w.openAbout()
	f.s.Frame()
	if f.w.about == nil {
		t.Fatal("About did not open")
	}
	// Shift+Enter closes About while Enter stays held; Shift is then released
	// before the repeat arrives with no modifiers.
	if !f.sendKey(gfx.KeyEvent{Key: gfx.KeyEnter, Modifiers: gfx.ModifierShift}) {
		t.Fatal("Shift+Enter did not close About")
	}
	if f.w.about != nil {
		t.Fatal("About stayed open")
	}
	if !f.sendKey(gfx.KeyEvent{Key: gfx.KeyEnter, Repeat: true}) {
		t.Fatal("Enter repeat after Shift release was not swallowed")
	}
	f.noLeak()
	// A fresh Enter clears the stale swallow and reaches the terminal.
	f.sendKey(gfx.KeyEvent{Key: gfx.KeyEnter})
	f.waitLeak("\r")
}

func TestRepeatAfterPaletteCtrlNIsSwallowed(t *testing.T) {
	f := openRepeatFixture(t)
	f.w.openPalette()
	f.s.Frame()
	if f.w.pal == nil || len(f.w.paletteMatched()) < 2 {
		t.Fatal("palette did not open with multiple commands")
	}
	if !f.sendKey(gfx.KeyEvent{Key: gfx.KeyUnknown, Text: "n", Modifiers: gfx.ModifierControl, Repeat: true}) {
		t.Fatal("Ctrl+N did not navigate the palette")
	}
	if f.w.pal == nil || f.w.pal.selected == 0 {
		t.Fatalf("palette selection = %+v", f.w.pal)
	}
	if err := f.s.Click(900, 550); err != nil {
		t.Fatal(err)
	}
	f.s.Frame()
	if f.w.pal != nil {
		t.Fatal("palette did not close")
	}
	if !pumpUntil(t, f.s, func() bool { return terminalFocused(f.s) }) {
		t.Fatal("terminal focus was not restored after palette closed")
	}
	// Ctrl released: the plain n repeat must still be swallowed.
	if !f.sendKey(gfx.KeyEvent{Key: gfx.KeyUnknown, Text: "n", Repeat: true}) {
		t.Fatal("plain n repeat after Ctrl release was not swallowed")
	}
	f.noLeak()
	if f.sendKey(gfx.KeyEvent{Key: gfx.KeyUnknown, Text: "n"}) {
		t.Fatal("fresh n was still swallowed")
	}
	f.waitLeak("n")
}

func TestRepeatAfterSettingsShiftTabIsSwallowed(t *testing.T) {
	f := openRepeatFixture(t)
	f.w.dispatch(action.Settings, false)
	f.s.Frame()
	if !f.w.showingSettings() {
		t.Fatal("settings did not open")
	}
	if res := f.w.key(gfx.KeyEvent{Key: gfx.KeyTab, Modifiers: gfx.ModifierShift}); res.Handled {
		t.Fatal("Shift+Tab focus traversal should be left to Viva")
	}
	if err := f.s.ClickLabel(locales.Cancel()); err != nil {
		t.Fatal(err)
	}
	f.s.Frame()
	if f.w.showingSettings() {
		t.Fatal("settings did not close")
	}
	if !pumpUntil(t, f.s, func() bool { return terminalFocused(f.s) }) {
		t.Fatal("terminal focus was not restored after settings closed")
	}
	if !f.sendKey(gfx.KeyEvent{Key: gfx.KeyTab, Repeat: true}) {
		t.Fatal("Tab repeat after Shift release was not swallowed")
	}
	f.noLeak()
	// Fresh Tab clears the stale entry and reaches the terminal.
	f.sendKey(gfx.KeyEvent{Key: gfx.KeyTab})
	f.waitLeak("\t")
}

func TestModalSwallowDoesNotMatchAddedModifier(t *testing.T) {
	f := openRepeatFixture(t)
	f.w.dispatch(action.Settings, false)
	f.s.Frame()
	if !f.w.showingSettings() {
		t.Fatal("settings did not open")
	}
	// Record a plain Tab traversal while settings is in front.
	if f.w.key(gfx.KeyEvent{Key: gfx.KeyTab}).Handled {
		t.Fatal("plain Tab should be unhandled")
	}
	// A fresh Ctrl+Tab still runs the global action and switches to the
	// terminal; the plain Tab entry is promoted when the context changes.
	if !f.w.key(gfx.KeyEvent{Key: gfx.KeyTab, Modifiers: gfx.ModifierControl}).Handled {
		t.Fatal("Ctrl+Tab did not run the global shortcut")
	}
	f.s.Frame()
	if f.w.showingSettings() {
		t.Fatal("Ctrl+Tab did not switch away from settings")
	}
	// Adding Ctrl must not match the stored plain Tab subset; Ctrl+Tab keeps
	// repeating and switches back to settings.
	if !f.w.key(gfx.KeyEvent{Key: gfx.KeyTab, Modifiers: gfx.ModifierControl, Repeat: true}).Handled {
		t.Fatal("Ctrl+Tab repeat was consumed unexpectedly")
	}
	f.s.Frame()
	if !f.w.showingSettings() {
		t.Fatal("plain Tab swallow wrongly ate Ctrl+Tab repeat")
	}
}

func TestTabDragCanceledByTabChangesAndOverlays(t *testing.T) {
	t.Run("closeTab", func(t *testing.T) {
		t.Setenv("XDG_CONFIG_HOME", t.TempDir())
		w, s := openStripWindow(t, 900, 600, store.Default())
		w.tabs.Tabs[0].Name = "Tab0"
		addDummyTabs(w, "Tab1", "Tab2", "Tab3")
		s.Frame()
		fromX, y := stripTabCenter(w, 0)
		toX, _ := stripTabCenter(w, 2)
		if err := s.Press(fromX, y); err != nil {
			t.Fatal(err)
		}
		if err := s.Move(toX, y); err != nil {
			t.Fatal(err)
		}
		if w.tabDrag == nil {
			t.Fatal("drag did not start")
		}
		w.closeTab(0)
		if w.tabDrag != nil {
			t.Fatalf("closeTab left drag state %+v", w.tabDrag)
		}
		if err := s.Release(toX, y); err != nil {
			t.Fatal(err)
		}
		s.Frame()
		if got := strings.Join(tabOrder(w), ","); got != "Tab1,Tab2,Tab3" {
			t.Fatalf("release after closeTab reordered to %q", got)
		}
	})
	t.Run("insertFirst", func(t *testing.T) {
		t.Setenv("XDG_CONFIG_HOME", t.TempDir())
		cfg := store.Default()
		cfg.NewTabPosition = "first"
		w, s := openStripWindow(t, 900, 600, cfg)
		w.tabs.Tabs[0].Name = "A"
		addDummyTabs(w, "B", "C", "D")
		s.Frame()
		fromX, y := stripTabCenter(w, 0)
		toX, _ := stripTabCenter(w, 2)
		s.Press(fromX, y)
		s.Move(toX, y)
		if w.tabDrag == nil {
			t.Fatal("drag did not start")
		}
		w.insertTab(newDummyTab(w, "NEW"))
		if w.tabDrag != nil {
			t.Fatalf("insertTab left drag state %+v", w.tabDrag)
		}
		s.Release(toX, y)
		s.Frame()
		if got := strings.Join(tabOrder(w), ","); got != "NEW,A,B,C,D" {
			t.Fatalf("release after insertTab reordered to %q", got)
		}
	})
	t.Run("paletteAndFind", func(t *testing.T) {
		t.Setenv("XDG_CONFIG_HOME", t.TempDir())
		w, s := openStripWindow(t, 900, 600, store.Default())
		w.tabs.Tabs[0].Name = "A"
		addDummyTabs(w, "B", "C", "D")
		s.Frame()
		fromX, y := stripTabCenter(w, 0)
		toX, _ := stripTabCenter(w, 2)
		s.Press(fromX, y)
		s.Move(toX, y)
		w.openPalette()
		if w.tabDrag != nil {
			t.Fatalf("openPalette left drag state %+v", w.tabDrag)
		}
		s.Release(toX, y)
		s.Frame()
		if got := strings.Join(tabOrder(w), ","); got != "A,B,C,D" || w.tabs.Active != 0 {
			t.Fatalf("release after palette reordered to %q active=%d", got, w.tabs.Active)
		}
		if w.pal == nil {
			t.Fatal("palette did not stay open")
		}
		w.closePalette()
		s.Frame()
		// Find bar dismisses drag state as well.
		s.Press(fromX, y)
		s.Move(toX, y)
		w.openFind()
		if w.tabDrag != nil {
			t.Fatalf("openFind left drag state %+v", w.tabDrag)
		}
		s.Release(toX, y)
		s.Frame()
		if got := strings.Join(tabOrder(w), ","); got != "A,B,C,D" {
			t.Fatalf("release after find reordered to %q", got)
		}
	})
	t.Run("closeOtherTabs", func(t *testing.T) {
		t.Setenv("XDG_CONFIG_HOME", t.TempDir())
		w, s := openStripWindow(t, 900, 600, store.Default())
		w.tabs.Tabs[0].Name = "A"
		addDummyTabs(w, "B", "C", "D")
		s.Frame()
		fromX, y := stripTabCenter(w, 0)
		toX, _ := stripTabCenter(w, 2)
		s.Press(fromX, y)
		s.Move(toX, y)
		w.closeOtherTabs(1)
		if w.tabDrag != nil {
			t.Fatalf("closeOtherTabs left drag state %+v", w.tabDrag)
		}
		s.Release(toX, y)
		s.Frame()
		if got := strings.Join(tabOrder(w), ","); got != "B" {
			t.Fatalf("release after closeOtherTabs reordered to %q", got)
		}
	})
}

func tabsSlicePtr(w *Window) *stripTabGeom {
	if len(w.stripGeom.tabs) == 0 {
		return nil
	}
	return &w.stripGeom.tabs[0]
}

func TestStripDragAutoScrollUpdatesDropAndStopsAtLimit(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	w, s := openStripWindow(t, 900, 600, store.Default())
	w.tabs.Tabs[0].Name = "Tab0"
	names := make([]string, 19)
	for i := range names {
		names[i] = fmt.Sprintf("Tab %d", i+1)
	}
	addDummyTabs(w, names...)
	w.activateTab(1) // a dummy active tab avoids cursor-blink frame timers
	w.tabStrip.reveal = 0
	s.Frame()
	g := w.stripGeom
	if !g.scrollControls || g.maxScroll <= 0 {
		t.Fatalf("fixture did not overflow with scroll controls: %+v", g)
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
	if w.tabDrag == nil || !w.tabDrag.moved || w.tabStrip.scroll <= 0 {
		t.Fatalf("edge move did not start scrolling: drag=%+v scroll=%v", w.tabDrag, w.tabStrip.scroll)
	}
	drop0 := w.tabDrag.drop
	if err := s.Advance(64 * time.Millisecond); err != nil {
		t.Fatal(err)
	}
	s.Frame()
	if w.tabDrag == nil || w.tabDrag.drop == drop0 {
		t.Fatalf("auto-scroll did not update drop: before=%d after=%+v", drop0, w.tabDrag)
	}
	if got := tabDropIndex(&w.stripGeom, edgeX); w.tabDrag.drop != got {
		t.Fatalf("drop = %d, want %d at pointer", w.tabDrag.drop, got)
	}
	expectedDrop := w.tabDrag.drop
	if err := s.Release(edgeX, y); err != nil {
		t.Fatal(err)
	}
	s.Frame()
	if w.tabs.Tabs[expectedDrop].Name != "Tab0" {
		t.Fatalf("release dropped Tab0 at %q, want index %d", tabOrder(w), expectedDrop)
	}

	// At the scroll limit no further timer frame may be scheduled.
	w2, s2 := openStripWindow(t, 900, 600, store.Default())
	w2.tabs.Tabs[0].Name = "Tab0"
	addDummyTabs(w2, names...)
	w2.activateTab(1)
	w2.tabStrip.reveal = 0
	s2.Frame()
	g2 := w2.stripGeom
	fromX2, y2 := stripTabCenter(w2, 0)
	s2.Press(fromX2, y2)
	edgeX2 := g2.viewport.Right() - 4
	s2.Move(edgeX2, y2)
	s2.Frame()
	w2.scrollTabs(w2.tabStrip.maxScroll + 100)
	s2.Move(edgeX2, y2)
	s2.Frame()
	if w2.tabDrag == nil || w2.tabStrip.scroll != w2.tabStrip.maxScroll {
		t.Fatalf("setup at limit drag=%+v scroll=%v max=%v", w2.tabDrag, w2.tabStrip.scroll, w2.tabStrip.maxScroll)
	}
	if err := s2.Advance(100 * time.Millisecond); err != nil {
		t.Fatal(err)
	}
	// Without a scheduled frame the paint allocates no new geometry slice.
	ptr := tabsSlicePtr(w2)
	if err := s2.Frame(); err != nil {
		t.Fatal(err)
	}
	_ = ptr
	// Paint once now, then ensure advancing time schedules no extra frame.
	ptr = tabsSlicePtr(w2)
	if err := s2.Advance(100 * time.Millisecond); err != nil {
		t.Fatal(err)
	}
	if tabsSlicePtr(w2) != ptr {
		t.Fatal("drag at scroll limit kept scheduling 16ms frames")
	}
	s2.Release(edgeX2, y2)
	s2.Frame()
}

func rectsOverlap(a, b gfx.Rect) bool {
	if a.Width <= 0 || a.Height <= 0 || b.Width <= 0 || b.Height <= 0 {
		return false
	}
	return a.X < b.Right() && b.X < a.Right() && a.Y < b.Bottom() && b.Y < a.Bottom()
}

func TestStripNarrowWindowsStayUsable(t *testing.T) {
	if dragRoom != 56 || stripDragGap != 20 {
		t.Fatalf("dragRoom=%v gap=%v, want 56/20", dragRoom, stripDragGap)
	}
	if minWindowWidth != 483 {
		t.Fatalf("minWindowWidth = %d, want 483", minWindowWidth)
	}
	for _, width := range []int{320, 400, minWindowWidth} {
		t.Run(fmt.Sprintf("w%d", width), func(t *testing.T) {
			t.Setenv("XDG_CONFIG_HOME", t.TempDir())
			w, s := openStripWindow(t, width, 600, store.Default())
			if w.Config().MinWidth != minWindowWidth {
				t.Fatalf("Config.MinWidth = %d, want %d", w.Config().MinWidth, minWindowWidth)
			}
			w.tabs.Tabs[0].Name = "Tab0"
			names := make([]string, 19)
			for i := range names {
				names[i] = fmt.Sprintf("Tab %d", i+1)
			}
			addDummyTabs(w, names...)
			w.tabStrip.reveal = 0
			s.Frame()
			g := w.stripGeom
			if g.viewport.Width <= 0 {
				t.Fatalf("width %d collapsed viewport: %+v", width, g)
			}
			visible := false
			for _, tg := range g.tabs {
				if vis := intersectRect(tg.rect, g.viewport); vis.Width > 0 && vis.Height > 0 {
					visible = true
					break
				}
			}
			if !visible {
				t.Fatalf("width %d has no visible tab", width)
			}
			if gap := g.settings.X - g.contentRight; gap != stripDragGap {
				t.Fatalf("width %d drag gap = %v, want %v", width, gap, stripDragGap)
			}
			rects := []struct {
				name string
				r    gfx.Rect
			}{
				{"viewport", g.viewport},
				{"newTab", g.newTab},
				{"profiles", g.profiles},
				{"settings", g.settings},
			}
			if g.scrollControls {
				rects = append(rects,
					struct {
						name string
						r    gfx.Rect
					}{"leftArrow", g.leftArrow},
					struct {
						name string
						r    gfx.Rect
					}{"rightArrow", g.rightArrow},
					struct {
						name string
						r    gfx.Rect
					}{"allTabs", g.allTabs},
				)
			}
			for i := range rects {
				for j := i + 1; j < len(rects); j++ {
					if rectsOverlap(rects[i].r, rects[j].r) {
						t.Fatalf("width %d overlaps %s %v and %s %v", width, rects[i].name, rects[i].r, rects[j].name, rects[j].r)
					}
				}
			}
			hitAt := func(r gfx.Rect, label string, want gfx.ID) {
				t.Helper()
				id, ok := s.Driver().HitTest(r.X+r.Width/2, r.Y+r.Height/2)
				if !ok || id != want {
					t.Fatalf("width %d %s hit = %v (%v), want %v", width, label, id, ok, want)
				}
			}
			hitAt(g.settings, "settings", controlID(300))
			hitAt(g.profiles, "profiles", controlID(301))
			hitAt(g.newTab, "new tab", gfx.Item(1))
			// At least one visible tab takes a hit in its visible clip.
			for _, tg := range g.tabs {
				if vis := intersectRect(tg.rect, g.viewport); vis.Width > 0 && vis.Height > 0 {
					item, _ := w.tabControlIDs(w.tabs.Tabs[tg.index])
					x := vis.X + min(vis.Width/2, float32(12))
					id, ok := s.Driver().HitTest(x, vis.Y+vis.Height/2)
					if !ok || id != item {
						t.Fatalf("width %d visible tab hit = %v (%v), want %v", width, id, ok, item)
					}
					break
				}
			}
			switch width {
			case 320:
				if g.scrollControls {
					t.Fatal("width 320 should use the no-arrow fallback")
				}
				if _, ok := findNode(s, locales.ScrollTabsLeft(), gfx.RoleButton, 0); ok {
					t.Fatal("width 320 drew scroll arrows")
				}
			case 400:
				if !g.scrollControls {
					t.Fatal("width 400 should show scroll controls")
				}
				if _, ok := findNode(s, locales.AllTabs(), gfx.RoleButton, 0); !ok {
					t.Fatal("width 400 missing All tabs button")
				}
			case minWindowWidth:
				if !g.scrollControls || g.viewport.Width < minTabWidth {
					t.Fatalf("min width viewport = %v controls=%v, want >= %v", g.viewport.Width, g.scrollControls, minTabWidth)
				}
			}
		})
	}
}

func TestStripWheelBlockedByTabAndTerminalMenus(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	w, s := openStripWindow(t, 900, 600, store.Default())
	w.tabs.Tabs[0].Name = "Tab0"
	names := make([]string, 19)
	for i := range names {
		names[i] = fmt.Sprintf("Tab %d", i+1)
	}
	addDummyTabs(w, names...)
	w.activateTab(1)
	w.tabStrip.reveal = 0
	s.Frame()
	w.scrollTabs(200)
	s.Frame()
	before := w.tabStrip.scroll

	w.openTabMenu(0, 120, 22)
	s.Frame()
	if w.tabMenu == nil {
		t.Fatal("tab menu did not open")
	}
	if err := s.Scroll(gfx.ScrollEvent{X: 500, Y: 22, DeltaY: -99}); err != nil {
		t.Fatal(err)
	}
	s.Frame()
	if w.tabStrip.scroll != before || w.tabMenu == nil {
		t.Fatalf("tab menu scroll moved strip to %v (was %v) or closed menu=%v", w.tabStrip.scroll, before, w.tabMenu != nil)
	}
	w.closeTabMenu()
	s.Frame()

	// Terminal context menu swallows wheel too.
	w.activateTab(0)
	w.scrollTabs(150)
	s.Frame()
	before = w.tabStrip.scroll
	view := w.active()
	if view == nil {
		t.Fatal("active terminal missing")
	}
	w.openTerminalMenu(view, 200, 100)
	s.Frame()
	if w.termMenu == nil {
		t.Fatal("terminal menu did not open")
	}
	if err := s.Scroll(gfx.ScrollEvent{X: 500, Y: 22, DeltaY: -99}); err != nil {
		t.Fatal(err)
	}
	s.Frame()
	if w.tabStrip.scroll != before || w.termMenu == nil {
		t.Fatalf("terminal menu scroll moved strip to %v (was %v) or closed menu=%v", w.tabStrip.scroll, before, w.termMenu != nil)
	}
}

func openSettingsOverflow(t *testing.T) (*Window, *headless.Session, gfx.ID) {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	w, s := openStripWindow(t, 900, 600, store.Default())
	if !w.dispatch(action.Settings, false) {
		t.Fatal("settings did not open")
	}
	s.Frame()
	clickSetting(t, s, w, locales.SearchSettings())
	s.Frame()
	focused := focusedSettingsControls(s)
	if len(focused) == 0 {
		t.Fatal("settings search field did not focus")
	}
	searchID := focused[0]
	addDummyTabs(w, tabsListTestNames...)
	s.Frame()
	if !w.stripGeom.scrollControls {
		t.Fatal("fixture did not overflow")
	}
	return w, s, searchID
}

func waitSettingsFocus(t *testing.T, s *headless.Session, want gfx.ID) {
	t.Helper()
	if !pumpUntil(t, s, func() bool {
		ids := focusedSettingsControls(s)
		return len(ids) > 0 && (want.IsZero() || ids[0] == want)
	}) {
		t.Fatalf("settings focus did not return to %v; got %v", want, focusedSettingsControls(s))
	}
}

func TestTabsListRestoresSettingsFocus(t *testing.T) {
	t.Run("escape", func(t *testing.T) {
		w, s, searchID := openSettingsOverflow(t)
		openTabsListOverlay(t, w, s)
		if err := s.Keys("esc"); err != nil {
			t.Fatal(err)
		}
		s.Frame()
		if w.tabsList != nil {
			t.Fatal("Esc did not close the list")
		}
		waitSettingsFocus(t, s, searchID)
		if err := s.Type("q"); err != nil {
			t.Fatal(err)
		}
		s.Frame()
		if w.prefs.search != "q" {
			t.Fatalf("typed q into unfocused settings search: %q", w.prefs.search)
		}
	})
	t.Run("selectSettingsRow", func(t *testing.T) {
		w, s, searchID := openSettingsOverflow(t)
		openTabsListOverlay(t, w, s)
		if err := s.Type("settings"); err != nil {
			t.Fatal(err)
		}
		s.Frame()
		row, ok := findNode(s, locales.Settings(), gfx.RoleMenuItem, 0)
		if !ok {
			t.Fatalf("settings row missing: %v", rowNodes(s))
		}
		clickNode(t, s, row)
		if w.tabsList != nil || !w.showingSettings() {
			t.Fatalf("settings row close list=%v showing=%v", w.tabsList != nil, w.showingSettings())
		}
		waitSettingsFocus(t, s, searchID)
		if err := s.Type("z"); err != nil {
			t.Fatal(err)
		}
		s.Frame()
		if w.prefs.search != "z" {
			t.Fatalf("typed z into unfocused settings search: %q", w.prefs.search)
		}
	})
	t.Run("returnFromTerminal", func(t *testing.T) {
		w, s, searchID := openSettingsOverflow(t)
		// Give the settings search focus a frame to be recorded, then switch
		// to the terminal before opening the list.
		s.Frame()
		if !w.dispatch(action.TabPrev, false) {
			t.Fatal("could not switch to terminal")
		}
		s.Frame()
		if w.showingSettings() {
			t.Fatal("switch to terminal failed")
		}
		openTabsListOverlay(t, w, s)
		if err := s.Type("settings"); err != nil {
			t.Fatal(err)
		}
		s.Frame()
		row, ok := findNode(s, locales.Settings(), gfx.RoleMenuItem, 0)
		if !ok {
			t.Fatalf("settings row missing: %v", rowNodes(s))
		}
		clickNode(t, s, row)
		if w.tabsList != nil || !w.showingSettings() {
			t.Fatalf("return settings list=%v showing=%v", w.tabsList != nil, w.showingSettings())
		}
		waitSettingsFocus(t, s, searchID)
		if err := s.Type("y"); err != nil {
			t.Fatal(err)
		}
		s.Frame()
		if w.prefs.search != "y" {
			t.Fatalf("typed y into unfocused settings search: %q", w.prefs.search)
		}
	})
}

func TestTabsListFilterResetsOnlyOnTextChange(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	w, s := openStripWindow(t, 900, 600, store.Default())
	w.tabs.Tabs[0].Name = "PowerShell 7"
	addDummyTabs(w, tabsListTestNames...)
	s.Frame()
	openTabsListOverlay(t, w, s)
	l := w.tabsList
	input := w.tabsListText()
	if input == nil {
		t.Fatal("tabs list has no text input")
	}
	if _, err := input.OnEvent(app.TextEvent{Kind: app.TextInsert, Text: "abc"}); err != nil {
		t.Fatal(err)
	}
	if l.editor.String() != "abc" {
		t.Fatalf("filter = %q", l.editor.String())
	}
	l.selected = 3
	l.scroll = 50
	l.reveal = false
	if _, err := input.OnEvent(app.TextEvent{Kind: app.TextSetSelection, Selection: app.TextRange{Start: 1, End: 2}}); err != nil {
		t.Fatal(err)
	}
	if l.selected != 3 || l.scroll != 50 || l.reveal {
		t.Fatalf("selection event reset state: selected=%d scroll=%v reveal=%v", l.selected, l.scroll, l.reveal)
	}
	if _, err := input.OnEvent(app.TextEvent{Kind: app.TextUnmark}); err != nil {
		t.Fatal(err)
	}
	if l.selected != 3 || l.scroll != 50 || l.reveal {
		t.Fatalf("unmark event reset state: selected=%d scroll=%v reveal=%v", l.selected, l.scroll, l.reveal)
	}
	if _, err := input.OnEvent(app.TextEvent{Kind: app.TextInsert, Text: "d"}); err != nil {
		t.Fatal(err)
	}
	if l.editor.String() == "abc" || l.selected != 0 || l.scroll != 0 || !l.reveal {
		t.Fatalf("text change did not reset filter state: text=%q selected=%d scroll=%v reveal=%v", l.editor.String(), l.selected, l.scroll, l.reveal)
	}
}

func TestStripCloseVisibilityAndActiveInk(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg := store.Default()
	cfg.Language = "en"
	cfg.Theme = "light"
	cfg.ColorScheme = "Dracula"
	cfg.TabWidth = "equal"
	w, s := openStripWindow(t, 900, 600, cfg)
	w.tabs.Tabs[0].Name = "PowerShell 7"
	addDummyTabs(w, "Second")
	// Park the pointer off the strip so no tab is hovered.
	if err := s.Move(450, 300); err != nil {
		t.Fatal(err)
	}
	s.Frame()
	countClose := func() int {
		n := 0
		for _, node := range s.Access() {
			if node.Role == gfx.RoleButton && node.Label == locales.CloseTab() {
				n++
			}
		}
		return n
	}
	if got := countClose(); got != 1 {
		t.Fatalf("close buttons with no hover = %d, want 1 (active only)", got)
	}
	secondX, secondY := stripTabCenter(w, 1)
	if err := s.Move(secondX, secondY); err != nil {
		t.Fatal(err)
	}
	s.Frame()
	if got := countClose(); got != 2 {
		t.Fatalf("close buttons with hovered tab = %d, want 2", got)
	}
	// Tab width stays reserved for the hidden close button.
	if err := s.Move(450, 300); err != nil {
		t.Fatal(err)
	}
	s.Frame()
	widthNoHover := w.stripGeom.tabs[1].rect.Width
	s.Move(secondX, secondY)
	s.Frame()
	if w.stripGeom.tabs[1].rect.Width != widthNoHover {
		t.Fatalf("tab width changed on hover: %v vs %v", w.stripGeom.tabs[1].rect.Width, widthNoHover)
	}

	// Active terminal tab text takes the terminal foreground, not chrome text.
	colors := palette.Resolve(cfg)
	fg := colors.Foreground
	want := [3]uint8{uint8(fg >> 16), uint8(fg >> 8), uint8(fg)}
	itemID, _ := w.tabControlIDs(w.tabs.Tabs[0])
	node, ok := nodeWithID(s, itemID)
	if !ok {
		t.Fatal("active tab node missing")
	}
	img, err := s.Image()
	if err != nil {
		t.Fatal(err)
	}
	if !regionHasPalette(t, img, node.Bounds.X+30, 12, max(10, node.Bounds.Width-66), 22, [][3]uint8{want}) {
		t.Fatalf("active tab name lacks terminal foreground palette %v near %+v", want, node.Bounds)
	}
}

func TestStripInactivePresetDims(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg := testProfileSettings()
	cfg.Language = "en"
	cfg.Theme = "light"
	cfg.ColorScheme = "Dracula"
	cfg.Profiles[0].Icon = "bash:ubuntu"
	w, s := openDefaultProfile(t, cfg)
	if err := w.openTabIn(w.defaultProfile, ""); err != nil {
		t.Fatal(err)
	}
	s.Frame()
	if len(w.tabs.Tabs) != 2 || w.tabs.Active != 1 {
		t.Fatalf("tabs=%d active=%d", len(w.tabs.Tabs), w.tabs.Active)
	}
	if err := s.Move(450, 300); err != nil {
		t.Fatal(err)
	}
	s.Frame()
	img, err := s.Image()
	if err != nil {
		t.Fatal(err)
	}
	g := w.stripGeom
	mark := func(i int) gfx.Rect {
		r := g.tabs[i].rect
		return gfx.Rect{X: r.X + 9, Y: r.Y + 7, Width: 16, Height: 16}
	}
	active := mark(1)
	inactive := mark(0)
	// Find an opaque preset pixel in the active mark (hue from the Ubuntu
	// preset) and check the inverted alpha dims it toward the light surface.
	paletteColors := [][3]uint8{{0x5e, 0x27, 0x50}, {0xe9, 0x54, 0x20}}
	found := false
	for dy := 0; dy < 16 && !found; dy++ {
		for dx := 0; dx < 16 && !found; dx++ {
			c := img.RGBAAt(int(active.X)+dx, int(active.Y)+dy)
			match := false
			for _, want := range paletteColors {
				if absInt(int(c.R)-int(want[0])) <= 12 && absInt(int(c.G)-int(want[1])) <= 12 && absInt(int(c.B)-int(want[2])) <= 12 {
					match = true
					break
				}
			}
			if !match {
				continue
			}
			ic := img.RGBAAt(int(inactive.X)+dx, int(inactive.Y)+dy)
			if ic == c {
				t.Fatalf("inactive preset pixel at %d,%d stayed opaque %v", dx, dy, c)
			}
			// Alpha 0.85 over a light strip surface brightens the blended pixel.
			if int(ic.R)+int(ic.G)+int(ic.B) <= int(c.R)+int(c.G)+int(c.B)+8 {
				t.Fatalf("inactive preset pixel %v not dimmed from active %v", ic, c)
			}
			found = true
		}
	}
	if !found {
		t.Fatal("no solid Ubuntu preset pixel found in active mark")
	}
}

func openDragInterruptFixture(t *testing.T) (*Window, *headless.Session, float32, float32) {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	w, s := openStripWindow(t, 900, 600, store.Default())
	w.tabs.Tabs[0].Name = "Tab0"
	names := make([]string, 19)
	for i := range names {
		names[i] = fmt.Sprintf("Tab %d", i+1)
	}
	addDummyTabs(w, names...)
	w.activateTab(1) // dummy active avoids terminal cursor-blink timers
	w.tabStrip.reveal = 0
	s.Frame()
	g := w.stripGeom
	fromX, y := stripTabCenter(w, 0)
	if err := s.Press(fromX, y); err != nil {
		t.Fatal(err)
	}
	edgeX := g.viewport.Right() - 4
	if err := s.Move(edgeX, y); err != nil {
		t.Fatal(err)
	}
	s.Frame()
	if w.tabDrag == nil || !w.tabDrag.moved || w.tabStrip.scroll <= 0 {
		t.Fatalf("drag did not reach edge: drag=%+v scroll=%v", w.tabDrag, w.tabStrip.scroll)
	}
	return w, s, edgeX, y
}

func checkDragInterrupted(t *testing.T, w *Window, s *headless.Session, edgeX, y float32) {
	t.Helper()
	if w.tabDrag != nil {
		t.Fatalf("drag survived interruption: %+v", w.tabDrag)
	}
	// Drain the one delayed frame Viva already scheduled before the press was
	// canceled; after that no timer may keep repainting or scrolling.
	if err := s.Advance(tabAutoInterval); err != nil {
		t.Fatal(err)
	}
	scroll := w.tabStrip.scroll
	ptr := tabsSlicePtr(w)
	if err := s.Advance(160 * time.Millisecond); err != nil {
		t.Fatal(err)
	}
	if w.tabDrag != nil || w.tabStrip.scroll != scroll {
		t.Fatalf("after interruption drag=%+v scroll=%v (was %v)", w.tabDrag, w.tabStrip.scroll, scroll)
	}
	if tabsSlicePtr(w) != ptr {
		t.Fatal("interrupted drag kept scheduling timer frames")
	}
	// A new click and drag work normally once the window is active again.
	if err := s.Driver().ActivateWindow(); err != nil {
		t.Fatal(err)
	}
	w.scrollTabs(0)
	s.Frame()
	clickX, clickY := stripTabCenter(w, 2)
	if err := s.Click(clickX, clickY); err != nil {
		t.Fatal(err)
	}
	s.Frame()
	if w.tabs.Active != 2 {
		t.Fatalf("click after interruption active=%d, want 2", w.tabs.Active)
	}
	before := strings.Join(tabOrder(w), ",")
	fromX, rowY := stripTabCenter(w, 0)
	toX, _ := stripTabCenter(w, 2)
	if err := s.Press(fromX, rowY); err != nil {
		t.Fatal(err)
	}
	if err := s.Move(toX, rowY); err != nil {
		t.Fatal(err)
	}
	if w.tabDrag == nil {
		t.Fatal("new drag did not start after interruption")
	}
	if err := s.Release(toX, rowY); err != nil {
		t.Fatal(err)
	}
	s.Frame()
	if w.tabDrag != nil {
		t.Fatal("new drag did not finish after interruption")
	}
	if after := strings.Join(tabOrder(w), ","); after == before {
		t.Fatalf("new drag did not reorder: %q", after)
	}
	_ = edgeX
	_ = y
}

func TestStripDragCanceledByDeactivate(t *testing.T) {
	w, s, edgeX, y := openDragInterruptFixture(t)
	if err := s.Driver().DeactivateWindow(); err != nil {
		t.Fatal(err)
	}
	s.Frame()
	checkDragInterrupted(t, w, s, edgeX, y)
}

func TestStripDragCanceledByFocusLoss(t *testing.T) {
	w, s, edgeX, y := openDragInterruptFixture(t)
	if err := s.Driver().LoseFocus(); err != nil {
		t.Fatal(err)
	}
	s.Frame()
	checkDragInterrupted(t, w, s, edgeX, y)
}

func TestStripDragCanceledByPlatformCancel(t *testing.T) {
	w, s, edgeX, y := openDragInterruptFixture(t)
	if err := s.Driver().Cancel(); err != nil {
		t.Fatal(err)
	}
	s.Frame()
	checkDragInterrupted(t, w, s, edgeX, y)
}

func TestStripDragSurvivesSourceScrolledOutOfView(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	w, s := openStripWindow(t, 900, 600, store.Default())
	w.tabs.Tabs[0].Name = "Tab0"
	names := make([]string, 19)
	for i := range names {
		names[i] = fmt.Sprintf("Tab %d", i+1)
	}
	addDummyTabs(w, names...)
	w.activateTab(1)
	w.tabStrip.reveal = 0
	s.Frame()
	g := w.stripGeom
	fromX, y := stripTabCenter(w, 0)
	s.Press(fromX, y)
	edgeX := g.viewport.Right() - 4
	s.Move(edgeX, y)
	s.Frame()
	if w.tabDrag == nil {
		t.Fatal("drag did not start")
	}
	// Scroll the source tab completely out of view while the press remains
	// captured, then move/release over a visible tab.
	w.scrollTabs(w.tabStrip.maxScroll + 100)
	s.Frame()
	if w.tabDrag == nil {
		t.Fatal("ordinary paint canceled drag whose source is offscreen")
	}
	g = w.stripGeom
	dropX := g.viewport.X + 30
	if err := s.Move(dropX, y); err != nil {
		t.Fatal(err)
	}
	drop := tabDropIndex(&w.stripGeom, dropX)
	if drop <= 0 {
		t.Fatalf("drop index = %d", drop)
	}
	if err := s.Release(dropX, y); err != nil {
		t.Fatal(err)
	}
	s.Frame()
	if w.tabDrag != nil {
		t.Fatal("release did not finish offscreen-source drag")
	}
	if w.tabs.Tabs[drop].Name != "Tab0" {
		t.Fatalf("offscreen-source drop placed Tab0 at %v", tabOrder(w))
	}
}

func rgbOf(c gfx.Color) [3]uint8 {
	to := func(v float32) uint8 {
		cl := min(max(v, 0), 1)
		return uint8(cl*255 + .5)
	}
	return [3]uint8{to(c.Red), to(c.Green), to(c.Blue)}
}

func pixelMatches(p [3]uint8, want [3]uint8, tol int) bool {
	return absInt(int(p[0])-int(want[0])) <= tol &&
		absInt(int(p[1])-int(want[1])) <= tol &&
		absInt(int(p[2])-int(want[2])) <= tol
}

func TestActiveSettingsTabUsesThemeBackground(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg := store.Default()
	cfg.Language = "en"
	cfg.Theme = "light"
	cfg.ColorScheme = "Dracula"
	w, s := openStripWindow(t, 900, 600, cfg)
	if !w.dispatch(action.Settings, false) {
		t.Fatal("settings did not open")
	}
	s.Frame()
	idx := w.tabs.Index(w.settingsTab)
	if idx < 0 {
		t.Fatal("settings tab missing")
	}
	tabGeom := w.stripGeom.tabs[idx]
	if tabGeom.rect.Width <= 20 {
		t.Fatalf("settings tab width = %v", tabGeom.rect.Width)
	}
	img, err := s.Image()
	if err != nil {
		t.Fatal(err)
	}
	colors := palette.Resolve(cfg)
	ch := resolveChrome(cfg, colors)
	want := rgbOf(ch.background)
	// Top-center of the active settings tab is empty chrome background.
	tabPixel := img.RGBAAt(int(tabGeom.rect.X+tabGeom.rect.Width/2), int(tabGeom.rect.Y+3))
	tabRGB := [3]uint8{tabPixel.R, tabPixel.G, tabPixel.B}
	if !pixelMatches(tabRGB, want, 3) {
		t.Fatalf("active settings tab background = %v, want theme background %v", tabRGB, want)
	}
	terminalBg := [3]uint8{uint8(colors.Background >> 16), uint8(colors.Background >> 8), uint8(colors.Background)}
	if pixelMatches(tabRGB, terminalBg, 3) {
		t.Fatalf("active settings tab still uses terminal background %v", terminalBg)
	}
	// The gap between settings navigation and body is the same page chrome.
	page := img.RGBAAt(230, stripHeight+5)
	pageRGB := [3]uint8{page.R, page.G, page.B}
	if !pixelMatches(pageRGB, want, 3) {
		t.Fatalf("settings page background = %v, want %v", pageRGB, want)
	}
	if !pixelMatches(tabRGB, pageRGB, 2) {
		t.Fatalf("settings tab %v does not meet page chrome %v", tabRGB, pageRGB)
	}
}

func TestTabsListInactiveIconsDim(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg := testProfileSettings()
	cfg.Language = "en"
	cfg.Theme = "light"
	cfg.ColorScheme = "Dracula"
	cfg.Profiles[0].Icon = "bash:ubuntu"
	w, s := openDefaultProfile(t, cfg)
	w.tabs.Tabs[0].Name = "ActiveTab"
	if err := w.openTabIn(w.defaultProfile, ""); err != nil {
		t.Fatal(err)
	}
	w.tabs.Tabs[1].Name = "InactiveTab"
	w.activateTab(0)
	addDummyTabs(w, "A", "B", "C", "D", "E")
	s.Frame()
	if !w.stripGeom.scrollControls {
		t.Fatal("fixture did not overflow")
	}
	openTabsListOverlay(t, w, s)
	if err := s.Type("Tab"); err != nil {
		t.Fatal(err)
	}
	s.Frame()
	activeNode, ok := findNode(s, "ActiveTab", gfx.RoleMenuItem, 0)
	if !ok {
		t.Fatalf("active row missing: %v", rowNodes(s))
	}
	inactiveNode, ok := findNode(s, "InactiveTab", gfx.RoleMenuItem, 0)
	if !ok {
		t.Fatalf("inactive row missing: %v", rowNodes(s))
	}
	img, err := s.Image()
	if err != nil {
		t.Fatal(err)
	}
	markAt := func(n app.AccessNode) gfx.Rect {
		return gfx.Rect{X: n.Bounds.X + 38, Y: n.Bounds.Y + (n.Bounds.Height-16)/2, Width: 16, Height: 16}
	}
	activeMark, inactiveMark := markAt(activeNode), markAt(inactiveNode)
	paletteColors := [][3]uint8{{0x5e, 0x27, 0x50}, {0xe9, 0x54, 0x20}}
	found := false
	for dy := 0; dy < 16 && !found; dy++ {
		for dx := 0; dx < 16 && !found; dx++ {
			c := img.RGBAAt(int(activeMark.X)+dx, int(activeMark.Y)+dy)
			activeRGB := [3]uint8{c.R, c.G, c.B}
			match := false
			for _, want := range paletteColors {
				if pixelMatches(activeRGB, want, 12) {
					match = true
					break
				}
			}
			if !match {
				continue
			}
			ic := img.RGBAAt(int(inactiveMark.X)+dx, int(inactiveMark.Y)+dy)
			if ic == c {
				t.Fatalf("inactive row preset pixel stayed opaque %v at %d,%d", c, dx, dy)
			}
			if int(ic.R)+int(ic.G)+int(ic.B) <= int(c.R)+int(c.G)+int(c.B)+8 {
				t.Fatalf("inactive row pixel %v not dimmed from active %v", ic, c)
			}
			found = true
		}
	}
	if !found {
		t.Fatal("no solid preset pixel found in active row mark")
	}
}

func TestStripActiveCloseColors(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg := store.Default()
	cfg.Language = "en"
	cfg.Theme = "light"
	cfg.ColorScheme = "Dracula"
	cfg.TabWidth = "equal"
	w, s := openStripWindow(t, 900, 600, cfg)
	w.tabs.Tabs[0].Name = "PowerShell 7"
	addDummyTabs(w, "Second")
	if err := s.Move(450, 300); err != nil {
		t.Fatal(err)
	}
	s.Frame()
	colors := palette.Resolve(cfg)
	ch := resolveChrome(cfg, colors)
	termFG := rgbOf(gfx.RGB24(colors.Foreground))
	termBG := rgbOf(gfx.RGB24(colors.Background))
	activeClose, ok := findNode(s, locales.CloseTab(), gfx.RoleButton, 0)
	if !ok {
		t.Fatal("active terminal close button missing")
	}
	img, err := s.Image()
	if err != nil {
		t.Fatal(err)
	}
	if !regionHasPalette(t, img, activeClose.Bounds.X+5, activeClose.Bounds.Y+5, 16, 16, [][3]uint8{termFG}) {
		t.Fatalf("active terminal close icon lacks terminal foreground %v", termFG)
	}
	// Hover background is 16% of the terminal foreground over the terminal tab.
	bx, by := activeClose.Bounds.X+activeClose.Bounds.Width/2, activeClose.Bounds.Y+activeClose.Bounds.Height/2
	if err := s.Move(bx, by); err != nil {
		t.Fatal(err)
	}
	s.Frame()
	hoverImg, err := s.Image()
	if err != nil {
		t.Fatal(err)
	}
	px := hoverImg.RGBAAt(int(activeClose.Bounds.X+3), int(activeClose.Bounds.Y+13))
	got := [3]uint8{px.R, px.G, px.B}
	want := [3]uint8{
		uint8(float32(termBG[0])*.84 + float32(termFG[0])*.16),
		uint8(float32(termBG[1])*.84 + float32(termFG[1])*.16),
		uint8(float32(termBG[2])*.84 + float32(termFG[2])*.16),
	}
	if !pixelMatches(got, want, 12) {
		t.Fatalf("active terminal close hover = %v, want terminal foreground 16%% blend %v", got, want)
	}
	if pixelMatches(got, termBG, 4) {
		t.Fatalf("active terminal close hover did not paint: %v", got)
	}

	// The active settings tab uses the theme text and the same 16% hover
	// alpha over its chrome background, as legacy face.Foreground does.
	if !w.dispatch(action.Settings, false) {
		t.Fatal("settings did not open")
	}
	if err := s.Move(450, 300); err != nil {
		t.Fatal(err)
	}
	s.Frame()
	settingsClose, ok := findNode(s, locales.CloseTab(), gfx.RoleButton, 0)
	if !ok {
		t.Fatal("active settings close button missing")
	}
	img, err = s.Image()
	if err != nil {
		t.Fatal(err)
	}
	themeText := rgbOf(ch.text)
	if !regionHasPalette(t, img, settingsClose.Bounds.X+5, settingsClose.Bounds.Y+5, 16, 16, [][3]uint8{themeText}) {
		t.Fatalf("active settings close icon lacks theme text %v", themeText)
	}
	if err := s.Move(settingsClose.Bounds.X+settingsClose.Bounds.Width/2, settingsClose.Bounds.Y+settingsClose.Bounds.Height/2); err != nil {
		t.Fatal(err)
	}
	s.Frame()
	hoverImg, err = s.Image()
	if err != nil {
		t.Fatal(err)
	}
	px = hoverImg.RGBAAt(int(settingsClose.Bounds.X+3), int(settingsClose.Bounds.Y+13))
	got = [3]uint8{px.R, px.G, px.B}
	settingsBG := rgbOf(ch.background)
	wantSettings := [3]uint8{
		uint8(float32(settingsBG[0])*.84 + float32(themeText[0])*.16),
		uint8(float32(settingsBG[1])*.84 + float32(themeText[1])*.16),
		uint8(float32(settingsBG[2])*.84 + float32(themeText[2])*.16),
	}
	if !pixelMatches(got, wantSettings, 10) {
		t.Fatalf("active settings close hover = %v, want theme text 16%% blend %v", got, wantSettings)
	}
	if pixelMatches(got, rgbOf(ch.hover), 4) {
		t.Fatalf("active settings close hover used theme hover %v instead of theme text 16%%", rgbOf(ch.hover))
	}
	if pixelMatches(got, termFG, 4) {
		t.Fatalf("active settings close hover used terminal foreground %v (got %v)", termFG, got)
	}
}
