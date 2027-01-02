//go:build linux || darwin

package desktop

import (
	"bytes"
	"errors"
	"log"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/headless"

	"vivaterm/internal/store"
	"vivaterm/locales"
)

func windowMenuBlankPoint(t *testing.T, w *Window) (float32, float32) {
	t.Helper()
	g := w.stripGeom
	x := (g.profiles.Right() + g.contentRight) / 2
	y := float32(19)
	if !g.blankWindowMenuPoint(x, y) {
		t.Fatalf("chosen strip point (%v,%v) is not blank: g=%+v", x, y, g)
	}
	return x, y
}

func rightClickWindowMenu(t *testing.T, w *Window, s *headless.Session) (float32, float32) {
	t.Helper()
	x, y := windowMenuBlankPoint(t, w)
	if err := s.RightClick(x, y); err != nil {
		t.Fatal(err)
	}
	if err := s.Frame(); err != nil {
		t.Fatal(err)
	}
	if w.winMenu == nil {
		t.Fatalf("right click at blank strip point (%v,%v) did not open the window menu", x, y)
	}
	if absF(w.winMenu.x-x) > 0.01 || absF(w.winMenu.y-y) > 0.01 {
		t.Fatalf("window menu at (%v,%v), want pointer (%v,%v)", w.winMenu.x, w.winMenu.y, x, y)
	}
	return x, y
}

func TestWindowMenuOpensFromBlankRightClickAndFlips(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg := store.Default()
	cfg.Language = "en"
	cfg.ConfirmClose = store.ConfirmNever
	w, s := openTest(t, cfg)

	x, y := rightClickWindowMenu(t, w, s)
	items := []struct {
		label    string
		disabled bool
	}{
		{locales.Restore(), true},
		{locales.Minimize(), false},
		{locales.Maximize(), true},
		{locales.CloseWindow(), false},
		{locales.Settings(), false},
	}
	lastY := float32(-1)
	for _, it := range items {
		n, ok := menuNode(t, s, it.label)
		if !ok {
			t.Fatalf("window menu item %q not found", it.label)
		}
		if n.Disabled != it.disabled {
			t.Fatalf("window menu item %q disabled=%v, want %v", it.label, n.Disabled, it.disabled)
		}
		if n.Bounds.X < 0 || n.Bounds.Y < 0 || n.Bounds.X+n.Bounds.Width > 960 || n.Bounds.Y+n.Bounds.Height > 600 {
			t.Fatalf("window menu item %q outside window: %+v", it.label, n.Bounds)
		}
		if n.Bounds.X < x || n.Bounds.Y < y {
			t.Fatalf("window menu item %q not placed at pointer (%v,%v): %+v", it.label, x, y, n.Bounds)
		}
		if lastY >= 0 && n.Bounds.Y <= lastY {
			t.Fatalf("window menu item %q out of order: y=%v after %v", it.label, n.Bounds.Y, lastY)
		}
		lastY = n.Bounds.Y
	}

	// Disabled Restore/Maximize cannot run or close the menu.
	for _, label := range []string{locales.Restore(), locales.Maximize()} {
		n, ok := menuNode(t, s, label)
		if !ok {
			t.Fatalf("disabled item %q missing", label)
		}
		clickNode(t, s, n)
		if w.winMenu == nil {
			t.Fatalf("clicking disabled %q closed the window menu", label)
		}
		if w.maximized || w.fullscreen || w.prefs != nil {
			t.Fatalf("clicking disabled %q performed a fake action", label)
		}
	}

	if err := s.Keys("esc"); err != nil {
		t.Fatal(err)
	}
	if err := s.Frame(); err != nil {
		t.Fatal(err)
	}
	if w.winMenu != nil {
		t.Fatal("Escape did not close the window menu")
	}
	if !pumpUntil(t, s, func() bool { return terminalFocused(s) }) {
		t.Fatal("terminal focus not restored after Escape")
	}

	// Opening in the dragRoom gap near the right edge flips left to stay
	// inside the window.
	g := w.stripGeom
	nearX := g.contentRight + 4
	nearY := float32(19)
	if !g.blankWindowMenuPoint(nearX, nearY) {
		t.Fatalf("dragRoom point (%v,%v) is not blank", nearX, nearY)
	}
	if err := s.RightClick(nearX, nearY); err != nil {
		t.Fatal(err)
	}
	if err := s.Frame(); err != nil {
		t.Fatal(err)
	}
	if w.winMenu == nil {
		t.Fatal("right click in dragRoom gap did not open the window menu")
	}
	n, ok := menuNode(t, s, locales.Minimize())
	if !ok {
		t.Fatal("window menu Minimize item missing near right edge")
	}
	if n.Bounds.X < 0 || n.Bounds.Y < 0 || n.Bounds.X+n.Bounds.Width > 960 || n.Bounds.Y+n.Bounds.Height > 600 {
		t.Fatalf("flipped window menu outside window: %+v", n.Bounds)
	}
	if n.Bounds.X+n.Bounds.Width > nearX+0.01 {
		t.Fatalf("window menu did not flip left of pointer %v: %+v", nearX, n.Bounds)
	}
	if err := s.Keys("esc"); err != nil {
		t.Fatal(err)
	}
	s.Frame()
}

func TestWindowMenuKeyboardAccessAndOutsideClick(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg := store.Default()
	cfg.Language = "en"
	cfg.ConfirmClose = store.ConfirmNever
	w, s := openTest(t, cfg)

	rightClickWindowMenu(t, w, s)
	if w.winMenu.selected != 1 {
		t.Fatalf("initial selection = %d, want first enabled Minimize at 1", w.winMenu.selected)
	}
	checkSelected := func(key string, want int) {
		t.Helper()
		if err := s.Keys(key); err != nil {
			t.Fatal(err)
		}
		if err := s.Frame(); err != nil {
			t.Fatal(err)
		}
		if w.winMenu == nil {
			t.Fatalf("%q closed the menu because selection was expected at %d", key, want)
		}
		if w.winMenu.selected != want {
			t.Fatalf("after %q selected=%d, want %d", key, w.winMenu.selected, want)
		}
	}
	checkSelected("down", 4) // skips disabled Maximize and separator
	checkSelected("down", 5) // Settings
	checkSelected("down", 1) // wraps, skipping disabled Restore
	checkSelected("up", 5)   // wraps backwards to Settings
	checkSelected("c", 4)    // access key picks Close Window
	checkSelected("s", 5)    // access key picks Settings
	if err := s.Keys("esc"); err != nil {
		t.Fatal(err)
	}
	if err := s.Frame(); err != nil {
		t.Fatal(err)
	}
	if w.winMenu != nil {
		t.Fatal("Escape did not close the window menu")
	}
	if !pumpUntil(t, s, func() bool { return terminalFocused(s) }) {
		t.Fatal("terminal focus not restored after keyboard close")
	}

	// A primary click on the terminal outside the menu dismisses it without
	// leaking into the terminal selection.
	rightClickWindowMenu(t, w, s)
	view := w.active()
	b := view.InnerBounds()
	if err := s.Click(b.X+b.Width/2, b.Y+b.Height-40); err != nil {
		t.Fatal(err)
	}
	if err := s.Frame(); err != nil {
		t.Fatal(err)
	}
	if w.winMenu != nil {
		t.Fatal("outside click did not close the window menu")
	}
	if got := view.SelectionText(); got != "" {
		t.Fatalf("outside click leaked a terminal selection: %q", got)
	}
	if !pumpUntil(t, s, func() bool { return terminalFocused(s) }) {
		t.Fatal("terminal focus not restored after outside click")
	}
}

func TestWindowMenuMinimizeAndSettingsActions(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg := store.Default()
	cfg.Language = "en"
	cfg.ConfirmClose = store.ConfirmNever
	w, s := openTest(t, cfg)

	minimized := 0
	w.MinimizeWindow = func() error {
		minimized++
		return nil
	}
	rightClickWindowMenu(t, w, s)
	clickMenuItem(t, w, s, locales.Minimize())
	if minimized != 1 {
		t.Fatalf("Minimize called %d times, want 1", minimized)
	}
	if w.winMenu != nil {
		t.Fatal("Minimize did not close the window menu")
	}
	if !pumpUntil(t, s, func() bool { return terminalFocused(s) }) {
		t.Fatal("terminal focus not restored after Minimize")
	}

	// A headless window has no native reference and no injected hook: the
	// enabled Minimize row must safely do nothing and still close the menu.
	w.MinimizeWindow = nil
	if w.native != nil {
		t.Fatal("headless test window unexpectedly has a native reference")
	}
	rightClickWindowMenu(t, w, s)
	clickMenuItem(t, w, s, locales.Minimize())
	if w.winMenu != nil {
		t.Fatal("Minimize without a native window left the menu open")
	}

	rightClickWindowMenu(t, w, s)
	if err := s.Keys("s"); err != nil {
		t.Fatal(err)
	}
	if err := s.Frame(); err != nil {
		t.Fatal(err)
	}
	if w.winMenu == nil || w.winMenu.selected != 5 {
		t.Fatalf("access key s did not select Settings: %+v", w.winMenu)
	}
	if err := s.Keys("enter"); err != nil {
		t.Fatal(err)
	}
	if err := s.Frame(); err != nil {
		t.Fatal(err)
	}
	if w.prefs == nil || w.settingsTab == nil {
		t.Fatal("Settings item did not open the settings tab")
	}
	if w.winMenu != nil {
		t.Fatal("window menu remained after Settings")
	}

	// A window menu opened while the settings tab is showing must suppress
	// the settings text editor in rawText.
	rightClickWindowMenu(t, w, s)
	if input := w.rawText(app.TextInputContext{}); input != nil {
		t.Fatal("settings text input returned while the window menu was open")
	}
	if err := s.Keys("esc"); err != nil {
		t.Fatal(err)
	}
	s.Frame()
}

func TestWindowMenuCloseWindowUsesConfirmation(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg := store.Default()
	cfg.Language = "en"
	cfg.ConfirmClose = store.ConfirmNever
	cfg.ConfirmCloseWindow = true
	w, s := openTest(t, cfg)
	if err := w.openTab(w.defaultProfile); err != nil {
		t.Fatal(err)
	}
	if err := s.Frame(); err != nil {
		t.Fatal(err)
	}
	if len(w.tabs.Tabs) != 2 {
		t.Fatalf("tabs = %d, want 2", len(w.tabs.Tabs))
	}
	closed := 0
	w.CloseWindow = func() { closed++ }

	rightClickWindowMenu(t, w, s)
	clickMenuItem(t, w, s, locales.CloseWindow())
	if closed != 0 || w.question == nil || w.question.title != locales.ConfirmCloseWindowTitle() {
		t.Fatalf("Close Window bypassed confirmation: closed=%d question=%+v", closed, w.question)
	}
	if w.winMenu != nil {
		t.Fatal("window menu remained while confirmation was showing")
	}
	if err := s.Keys("esc"); err != nil {
		t.Fatal(err)
	}
	if err := s.Frame(); err != nil {
		t.Fatal(err)
	}
	if w.question != nil || closed != 0 {
		t.Fatalf("cancelled close window: question=%v closed=%d", w.question, closed)
	}

	// The same confirmation path is reachable from keyboard access keys.
	rightClickWindowMenu(t, w, s)
	if err := s.Keys("c"); err != nil {
		t.Fatal(err)
	}
	if err := s.Frame(); err != nil {
		t.Fatal(err)
	}
	if err := s.Keys("enter"); err != nil {
		t.Fatal(err)
	}
	if err := s.Frame(); err != nil {
		t.Fatal(err)
	}
	if w.question == nil || w.question.title != locales.ConfirmCloseWindowTitle() || closed != 0 {
		t.Fatalf("keyboard Close Window did not ask first: closed=%d question=%+v", closed, w.question)
	}
	if err := s.Keys("enter"); err != nil {
		t.Fatal(err)
	}
	if err := s.Frame(); err != nil {
		t.Fatal(err)
	}
	if closed != 1 || w.question != nil {
		t.Fatalf("confirmed Close Window: closed=%d question=%+v", closed, w.question)
	}
}

func TestWindowMenuCloseWindowConfirmsUnsavedSettings(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg := store.Default()
	cfg.Language = "en"
	cfg.ConfirmClose = store.ConfirmNever
	w, s := openTest(t, cfg)

	w.preferences()
	if err := s.Frame(); err != nil {
		t.Fatal(err)
	}
	if err := s.ClickLabel(locales.Appearance()); err != nil {
		t.Fatal(err)
	}
	if err := s.Frame(); err != nil {
		t.Fatal(err)
	}
	clickSetting(t, s, w, locales.FontSize()+" +")
	if !w.prefsDirty() {
		t.Fatal("settings draft is not dirty")
	}
	closed := 0
	w.CloseWindow = func() { closed++ }

	rightClickWindowMenu(t, w, s)
	clickMenuItem(t, w, s, locales.CloseWindow())
	if closed != 0 || w.question == nil || w.question.title != locales.ConfirmCloseSettingsTitle() {
		t.Fatalf("Close Window bypassed unsaved settings confirmation: closed=%d question=%+v", closed, w.question)
	}
	if err := s.Keys("esc"); err != nil {
		t.Fatal(err)
	}
	if err := s.Frame(); err != nil {
		t.Fatal(err)
	}
	if closed != 0 || !w.prefsDirty() {
		t.Fatal("cancelled Close Window dropped the unsaved settings draft")
	}

	rightClickWindowMenu(t, w, s)
	clickMenuItem(t, w, s, locales.CloseWindow())
	if w.question == nil || w.question.title != locales.ConfirmCloseSettingsTitle() {
		t.Fatalf("Close Window did not ask again: %+v", w.question)
	}
	if err := s.Keys("enter"); err != nil {
		t.Fatal(err)
	}
	if err := s.Frame(); err != nil {
		t.Fatal(err)
	}
	if closed != 1 || w.prefsDirty() {
		t.Fatalf("confirmed Close Window: closed=%d dirty=%v", closed, w.prefsDirty())
	}
}

func TestWindowMenuExcludesTabsButtonsAndTerminal(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg := store.Default()
	cfg.Language = "en"
	cfg.RightClick = "menu"
	cfg.ConfirmClose = store.ConfirmNever
	w, s := openTest(t, cfg)

	assertNoWindowMenu := func(name string, x, y float32) {
		t.Helper()
		if err := s.RightClick(x, y); err != nil {
			t.Fatal(err)
		}
		if err := s.Frame(); err != nil {
			t.Fatal(err)
		}
		if w.winMenu != nil {
			t.Fatalf("right click on %s opened the window menu", name)
		}
	}
	closeOverlay := func() {
		t.Helper()
		if w.tabMenu != nil || w.termMenu != nil || w.menu {
			if err := s.Keys("esc"); err != nil {
				t.Fatal(err)
			}
			if err := s.Frame(); err != nil {
				t.Fatal(err)
			}
		}
	}

	g := w.stripGeom
	tg := g.tabs[0]
	if err := s.RightClick(tg.rect.X+tg.rect.Width/2, tg.rect.Y+tg.rect.Height/2); err != nil {
		t.Fatal(err)
	}
	if err := s.Frame(); err != nil {
		t.Fatal(err)
	}
	if w.tabMenu == nil || w.winMenu != nil {
		t.Fatalf("right click on tab: tabMenu=%v winMenu=%v", w.tabMenu != nil, w.winMenu != nil)
	}
	closeOverlay()

	view := w.active()
	b := view.InnerBounds()
	cw, ch := view.CellSize()
	if err := s.RightClick(b.X+cw*2, b.Y+ch/2); err != nil {
		t.Fatal(err)
	}
	if err := s.Frame(); err != nil {
		t.Fatal(err)
	}
	if w.termMenu == nil || w.winMenu != nil {
		t.Fatalf("right click on terminal: termMenu=%v winMenu=%v", w.termMenu != nil, w.winMenu != nil)
	}
	closeOverlay()

	g = w.stripGeom
	assertNoWindowMenu("new tab button", g.newTab.X+g.newTab.Width/2, g.newTab.Y+g.newTab.Height/2)
	assertNoWindowMenu("profiles button", g.profiles.X+g.profiles.Width/2, g.profiles.Y+g.profiles.Height/2)
	assertNoWindowMenu("settings button", g.settings.X+g.settings.Width/2, g.settings.Y+g.settings.Height/2)
	closeOverlay()
	if g.insetRight > 0 {
		assertNoWindowMenu("trailing window buttons", g.width-g.insetRight/2, 19)
	} else if g.insetLeft > 0 {
		assertNoWindowMenu("leading window buttons", g.insetLeft/2, 19)
	}
	if g.scrollControls {
		assertNoWindowMenu("left scroll button", g.leftArrow.X+g.leftArrow.Width/2, g.leftArrow.Y+g.leftArrow.Height/2)
		assertNoWindowMenu("right scroll button", g.rightArrow.X+g.rightArrow.Width/2, g.rightArrow.Y+g.rightArrow.Height/2)
		assertNoWindowMenu("all tabs button", g.allTabs.X+g.allTabs.Width/2, g.allTabs.Y+g.allTabs.Height/2)
	}

	// Existing button behavior still works.
	tabsBefore := len(w.tabs.Tabs)
	if err := s.Click(g.newTab.X+g.newTab.Width/2, g.newTab.Y+g.newTab.Height/2); err != nil {
		t.Fatal(err)
	}
	if err := s.Frame(); err != nil {
		t.Fatal(err)
	}
	if len(w.tabs.Tabs) != tabsBefore+1 {
		t.Fatalf("new tab button added %d tabs, want 1", len(w.tabs.Tabs)-tabsBefore)
	}
	g = w.stripGeom
	if err := s.Click(g.profiles.X+g.profiles.Width/2, g.profiles.Y+g.profiles.Height/2); err != nil {
		t.Fatal(err)
	}
	if err := s.Frame(); err != nil {
		t.Fatal(err)
	}
	if !w.menu {
		t.Fatal("profiles button did not open the profile menu")
	}
	closeOverlay()
	g = w.stripGeom
	if err := s.Click(g.settings.X+g.settings.Width/2, g.settings.Y+g.settings.Height/2); err != nil {
		t.Fatal(err)
	}
	if err := s.Frame(); err != nil {
		t.Fatal(err)
	}
	if w.prefs == nil {
		t.Fatal("settings button did not open the settings tab")
	}
}

func TestWindowMenuExcludesScrollControlsWhenOverflowing(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg := store.Default()
	cfg.Language = "en"
	cfg.ConfirmClose = store.ConfirmNever
	w, s := openTest(t, cfg)
	for i := 0; i < 14 && !(w.stripGeom.scrolls && w.stripGeom.scrollControls); i++ {
		if err := w.openTab(w.defaultProfile); err != nil {
			t.Fatal(err)
		}
		if err := s.Frame(); err != nil {
			t.Fatal(err)
		}
	}
	g := w.stripGeom
	if !g.scrolls || !g.scrollControls {
		t.Fatalf("tabs did not overflow into scroll controls: %+v", g)
	}
	for name, r := range map[string]gfx.Rect{
		"left":  g.leftArrow,
		"right": g.rightArrow,
		"all":   g.allTabs,
	} {
		if err := s.RightClick(r.X+r.Width/2, r.Y+r.Height/2); err != nil {
			t.Fatal(err)
		}
		if err := s.Frame(); err != nil {
			t.Fatal(err)
		}
		if w.winMenu != nil {
			t.Fatalf("right click on %s scroll control opened the window menu", name)
		}
	}
	nearX := g.contentRight + 4
	if !g.blankWindowMenuPoint(nearX, 19) {
		t.Fatalf("dragRoom point (%v,19) not blank with scroll controls", nearX)
	}
	if err := s.RightClick(nearX, 19); err != nil {
		t.Fatal(err)
	}
	if err := s.Frame(); err != nil {
		t.Fatal(err)
	}
	if w.winMenu == nil {
		t.Fatal("blank dragRoom right click did not open the window menu while tabs scrolled")
	}
}

func TestWindowMenuUniqueOverlayAndModal(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg := store.Default()
	cfg.Language = "en"
	cfg.ConfirmClose = store.ConfirmNever
	w, s := openTest(t, cfg)
	x, y := windowMenuBlankPoint(t, w)

	w.openWindowMenu(x, y)
	w.openTabMenu(0, 50, 50)
	if w.winMenu != nil || w.tabMenu == nil {
		t.Fatalf("tab menu did not replace window menu: win=%v tab=%v", w.winMenu != nil, w.tabMenu != nil)
	}
	w.openWindowMenu(x, y)
	if w.tabMenu != nil || w.winMenu == nil {
		t.Fatalf("window menu did not replace tab menu: win=%v tab=%v", w.winMenu != nil, w.tabMenu != nil)
	}
	w.openTerminalMenu(w.active(), 100, 100)
	if w.winMenu != nil || w.termMenu == nil {
		t.Fatalf("terminal menu did not replace window menu: win=%v term=%v", w.winMenu != nil, w.termMenu != nil)
	}
	w.closeTerminalMenu()
	w.openWindowMenu(x, y)
	w.openPalette()
	if w.winMenu != nil || w.pal == nil {
		t.Fatalf("palette did not replace window menu: win=%v pal=%v", w.winMenu != nil, w.pal != nil)
	}
	w.closePalette()
	w.openWindowMenu(x, y)
	w.ask(question{title: "q", body: "b", yes: "ok"})
	if w.winMenu != nil || w.question == nil {
		t.Fatalf("question did not replace window menu: win=%v question=%v", w.winMenu != nil, w.question != nil)
	}
	w.answer(false)

	// A real modal blocks the titlebar right click instead of stacking or
	// replacing the modal.
	w.ask(question{title: "modal", body: "body", yes: "ok"})
	if err := s.RightClick(x, y); err != nil {
		t.Fatal(err)
	}
	if err := s.Frame(); err != nil {
		t.Fatal(err)
	}
	if w.winMenu != nil {
		t.Fatal("window menu opened over a modal question")
	}
	if w.question == nil {
		t.Fatal("titlebar right click dismissed the modal question")
	}
	w.answer(false)
	s.Frame()

	// Opening another menu with the window menu open replaces it without
	// stacking, and global shortcuts stay captured by the open menu.
	if err := s.RightClick(x, y); err != nil {
		t.Fatal(err)
	}
	s.Frame()
	if w.winMenu == nil {
		t.Fatal("window menu did not reopen")
	}
	if err := s.Keys("ctrl+shift+p"); err != nil {
		t.Fatal(err)
	}
	s.Frame()
	if w.pal != nil {
		t.Fatal("global palette shortcut stacked over the window menu")
	}
	if w.winMenu == nil {
		t.Fatal("window menu closed on an unrelated shortcut")
	}
	s.Keys("esc")
	s.Frame()
}

func TestWindowMenuClosesOnDeactivateFocusLostResizeAndClose(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg := store.Default()
	cfg.Language = "en"
	cfg.ConfirmClose = store.ConfirmNever
	w, s := openTest(t, cfg)

	cases := []struct {
		name string
		run  func() error
	}{
		{"deactivate", s.Driver().DeactivateWindow},
		{"focus lost", s.Driver().LoseFocus},
		{"resize", func() error { return s.Resize(900, 580) }},
	}
	for _, tc := range cases {
		rightClickWindowMenu(t, w, s)
		if err := tc.run(); err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		if err := s.Frame(); err != nil {
			t.Fatal(err)
		}
		if w.winMenu != nil {
			t.Fatalf("%s did not close the window menu", tc.name)
		}
	}

	rightClickWindowMenu(t, w, s)
	w.Close()
	if w.winMenu != nil {
		t.Fatal("closing the window left the window menu open")
	}
}

// TestWindowMenuCloseWindowUsesWholeWindowPolicy covers the whole-window
// close policy shared with native close and Alt+F4: only an unsaved settings
// draft and confirmCloseWindow (with 2+ tabs) can prompt. confirmClose and its
// process-tree/running-program check belong to closing a tab or other tabs.
func TestWindowMenuCloseWindowUsesWholeWindowPolicy(t *testing.T) {
	cases := []struct {
		name          string
		tabs          int
		confirmWindow bool
	}{
		{"single tab ignores confirmClose", 1, true},
		{"multiple tabs ignore confirmClose without confirmCloseWindow", 2, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("XDG_CONFIG_HOME", t.TempDir())
			cfg := store.Default()
			cfg.Language = "en"
			cfg.ConfirmClose = store.ConfirmAlways
			cfg.ConfirmCloseWindow = tc.confirmWindow
			w, s := openTest(t, cfg)
			for i := 1; i < tc.tabs; i++ {
				if err := w.openTab(w.defaultProfile); err != nil {
					t.Fatal(err)
				}
			}
			if err := s.Frame(); err != nil {
				t.Fatal(err)
			}
			closed := 0
			w.CloseWindow = func() { closed++ }
			rightClickWindowMenu(t, w, s)
			clickMenuItem(t, w, s, locales.CloseWindow())
			if closed != 1 || w.question != nil {
				t.Fatalf("Close Window = closed %d question %+v, want direct close", closed, w.question)
			}
		})
	}
}

func TestWindowMenuMinimizeErrorLogged(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg := store.Default()
	cfg.Language = "en"
	cfg.ConfirmClose = store.ConfirmNever
	w, s := openTest(t, cfg)
	w.MinimizeWindow = func() error { return errors.New("minimize failed") }

	var buf bytes.Buffer
	old := log.Writer()
	log.SetOutput(&buf)
	defer log.SetOutput(old)

	rightClickWindowMenu(t, w, s)
	clickMenuItem(t, w, s, locales.Minimize())
	if !strings.Contains(buf.String(), "vivaterm: minimize window: minimize failed") {
		t.Fatalf("minimize error log = %q", buf.String())
	}
}

// TestRepeatAfterWindowMenuCloseIsSwallowed checks modalSwallow across the
// window menu's close path: a repeat of a printable key consumed by the menu
// must not reach the terminal, while a fresh press still does.
func TestRepeatAfterWindowMenuCloseIsSwallowed(t *testing.T) {
	f := openRepeatFixture(t)
	rightClickWindowMenu(t, f.w, f.s)
	if !f.sendKey(gfx.KeyEvent{Key: gfx.KeyUnknown, Text: "a"}) {
		t.Fatal("window menu did not consume printable a")
	}
	if err := f.s.Click(900, 550); err != nil {
		t.Fatal(err)
	}
	if err := f.s.Frame(); err != nil {
		t.Fatal(err)
	}
	if f.w.winMenu != nil {
		t.Fatal("outside click did not close the window menu")
	}
	if !f.sendKey(gfx.KeyEvent{Key: gfx.KeyUnknown, Text: "a", Repeat: true}) {
		t.Fatal("repeat a was not swallowed after window menu closed")
	}
	f.noLeak()
	if f.sendKey(gfx.KeyEvent{Key: gfx.KeyUnknown, Text: "a"}) {
		t.Fatal("fresh a was swallowed")
	}
	f.waitLeak("a")
}

// TestWindowMenuBlocksClipboardPromptUntilClosed covers the pending clipboard
// read prompt staying deferred while the window menu holds the keyboard and
// appearing once the menu closes.
func TestWindowMenuBlocksClipboardPromptUntilClosed(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg := store.Default()
	cfg.Language = "en"
	cfg.ClipboardRead = "ask"
	cfg.ConfirmClose = store.ConfirmNever
	dir := t.TempDir()
	goFile := filepath.Join(dir, "go")
	script := filepath.Join(dir, "query.sh")
	query := "\033]52;c;?\033\\"
	body := "#!/bin/sh\n" +
		"while [ ! -f " + shellQuotePath(goFile) + " ]; do sleep 0.01; done\n" +
		"stty raw -echo 2>/dev/null || true\n" +
		"printf " + shellQuotePath(query) + "\n" +
		"printf 'STILL-WORKING\\r\\n'\n" +
		"cat\n"
	if err := os.WriteFile(script, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
	w, s := openTest(t, cfg, "/bin/sh", script)
	view := w.active()
	rightClickWindowMenu(t, w, s)
	if err := os.WriteFile(goFile, []byte("1"), 0o644); err != nil {
		t.Fatal(err)
	}
	if !pumpUntil(t, s, func() bool { return view.Session.PendingClipboardCount() == 1 }) {
		t.Fatal("clipboard query did not become pending")
	}
	if err := s.Frame(); err != nil {
		t.Fatal(err)
	}
	if w.question != nil {
		t.Fatalf("clipboard prompt opened over the window menu: %+v", w.question)
	}
	if w.winMenu == nil {
		t.Fatal("window menu closed while the clipboard prompt was pending")
	}
	if err := s.Keys("esc"); err != nil {
		t.Fatal(err)
	}
	if !pumpUntil(t, s, func() bool {
		return w.winMenu == nil && w.question != nil && w.question.title == locales.ClipboardReadTitle()
	}) {
		t.Fatalf("clipboard prompt did not appear after menu close: menu=%v question=%+v", w.winMenu != nil, w.question)
	}
	if err := s.Keys("esc"); err != nil {
		t.Fatal(err)
	}
	s.Frame()
	if w.question != nil {
		t.Fatalf("Escape did not deny the clipboard prompt: %+v", w.question)
	}
}

func TestWindowMenuBlocksMultilinePasteConfirm(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg := store.Default()
	cfg.Language = "en"
	cfg.ConfirmClose = store.ConfirmNever
	cfg.PasteMultilineConfirm = true
	w, s := openTest(t, cfg, "/bin/sh", "-c", "while IFS= read -r line; do printf 'got=%s\\r\\n' \"$line\"; done")
	view := w.active()
	s.Driver().SetClipboard("one\ntwo\n")
	rightClickWindowMenu(t, w, s)
	if err := s.Keys("ctrl+shift+v"); err != nil {
		t.Fatal(err)
	}
	if err := s.Frame(); err != nil {
		t.Fatal(err)
	}
	if w.question != nil {
		t.Fatalf("paste confirmation opened over the window menu: %+v", w.question)
	}
	if w.winMenu == nil {
		t.Fatal("paste shortcut closed the window menu")
	}
	if strings.Contains(view.Session.Contents(), "got=one") {
		t.Fatalf("paste bypassed confirmation and menu: %q", view.Session.Contents())
	}
	if err := s.Keys("esc"); err != nil {
		t.Fatal(err)
	}
	s.Frame()
	if err := s.Keys("ctrl+shift+v"); err != nil {
		t.Fatal(err)
	}
	if !pumpUntil(t, s, func() bool {
		return w.question != nil && w.question.title == locales.ConfirmPasteTitle()
	}) {
		t.Fatalf("paste confirmation did not open after closing the menu: %+v", w.question)
	}
	if err := s.Keys("esc"); err != nil {
		t.Fatal(err)
	}
	s.Frame()
	if w.question != nil || strings.Contains(view.Session.Contents(), "got=one") {
		t.Fatalf("cancelled paste changed state: question=%v contents=%q", w.question != nil, view.Session.Contents())
	}
}
