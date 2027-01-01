//go:build linux || darwin

package desktop

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/vivaui/viva/gfx"

	"vivaterm/internal/action"
	"vivaterm/internal/layout"
	"vivaterm/internal/store"
	"vivaterm/locales"
)

// TestPalettePrintableRepeatNotSwallowed covers P1-2: while the palette is
// open, printable keys (including repeats) must fall through to the native
// editor; Ctrl+N/P repeats still move the selection.
func TestPalettePrintableRepeatNotSwallowed(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg := store.Default()
	cfg.Language = "en"
	w, s := openTest(t, cfg)
	w.openPalette()
	s.Frame()
	if w.pal == nil {
		t.Fatal("palette did not open")
	}
	if len(w.paletteMatched()) < 3 {
		t.Fatalf("palette matched only %d items", len(w.paletteMatched()))
	}
	w.pal.selected = 0
	if res := w.shortcutKey(gfx.KeyEvent{Key: gfx.KeyUnknown, Text: "n", Modifiers: gfx.ModifierControl, Repeat: true}); !res.Handled || w.pal.selected != 1 {
		t.Fatalf("Ctrl+N repeat: handled=%v selected=%d, want true/1", res.Handled, w.pal.selected)
	}
	if res := w.shortcutKey(gfx.KeyEvent{Key: gfx.KeyUnknown, Text: "n", Modifiers: gfx.ModifierControl, Repeat: true}); !res.Handled || w.pal.selected != 2 {
		t.Fatalf("second Ctrl+N repeat: handled=%v selected=%d, want true/2", res.Handled, w.pal.selected)
	}
	if res := w.shortcutKey(gfx.KeyEvent{Key: gfx.KeyUnknown, Text: "p", Modifiers: gfx.ModifierControl, Repeat: true}); !res.Handled || w.pal.selected != 1 {
		t.Fatalf("Ctrl+P repeat: handled=%v selected=%d, want true/1", res.Handled, w.pal.selected)
	}
	w.pal.selected = 0
	w.key(gfx.KeyEvent{Key: gfx.KeyDown, Repeat: true})
	if w.pal.selected != 1 {
		t.Fatalf("Down repeat selected %d, want 1", w.pal.selected)
	}
	w.key(gfx.KeyEvent{Key: gfx.KeyDown, Repeat: true})
	if w.pal.selected != 2 {
		t.Fatalf("second Down repeat selected %d, want 2", w.pal.selected)
	}
	before := w.pal
	w.key(gfx.KeyEvent{Key: gfx.KeyEnter, Repeat: true})
	if w.pal != before {
		t.Fatal("Enter repeat activated the palette")
	}
	for _, repeat := range []bool{false, true} {
		if res := w.shortcutKey(gfx.KeyEvent{Key: gfx.KeyUnknown, Text: "a", Repeat: repeat}); res.Handled {
			t.Fatalf("printable repeat=%v was handled instead of going to the editor", repeat)
		}
	}
	if err := s.Type("ab"); err != nil {
		t.Fatal(err)
	}
	s.Frame()
	if got := w.pal.editor.String(); got != "ab" {
		t.Fatalf("palette query = %q, want ab", got)
	}
}

func TestTerminalMenuNavigationRepeats(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg := store.Default()
	cfg.Language = "en"
	cfg.RightClick = "menu"
	cfg.ConfirmClose = store.ConfirmNever
	w, s := openTest(t, cfg, "/bin/sh", "-c", "cat")
	s.Driver().SetClipboard("x\n")
	w.setClipboardCache(true, true)
	view := w.active()
	b := view.InnerBounds()
	cw, ch := view.CellSize()
	w.openTerminalMenu(view, b.X+cw*2, b.Y+ch/2)
	s.Frame()
	if w.termMenu == nil {
		t.Fatal("terminal menu did not open")
	}
	waitTerminalMenuSnapshot(t, w, s)
	items := w.terminalMenuItems(w.termMenu)
	enabled := func(label string) int {
		for i, it := range items {
			if it.label == label {
				return i
			}
		}
		return -1
	}
	paste, selectAll, clear := enabled(locales.Paste()), enabled(locales.SelectAll()), enabled(locales.ClearTerminal())
	if w.termMenu.selected != paste {
		t.Fatalf("initial selected = %d, want Paste %d", w.termMenu.selected, paste)
	}
	w.key(gfx.KeyEvent{Key: gfx.KeyDown})
	if w.termMenu.selected != selectAll {
		t.Fatalf("Down selected %d, want Select All %d", w.termMenu.selected, selectAll)
	}
	w.key(gfx.KeyEvent{Key: gfx.KeyDown, Repeat: true})
	if w.termMenu.selected != clear {
		t.Fatalf("second Down repeat selected %d, want Clear %d", w.termMenu.selected, clear)
	}
	w.key(gfx.KeyEvent{Key: gfx.KeyUp, Repeat: true})
	if w.termMenu.selected != selectAll {
		t.Fatalf("Up repeat selected %d, want Select All %d", w.termMenu.selected, selectAll)
	}
	before := w.termMenu
	w.key(gfx.KeyEvent{Key: gfx.KeyEnter, Repeat: true})
	if w.termMenu != before {
		t.Fatal("Enter repeat activated/closed the terminal menu")
	}
	w.key(gfx.KeyEvent{Key: gfx.KeyEscape})
	if w.termMenu != nil {
		t.Fatal("Escape did not close terminal menu")
	}
}

func TestTabMenuNavigationRepeats(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg := store.Default()
	cfg.Language = "en"
	cfg.ConfirmClose = store.ConfirmNever
	w, s := openTest(t, cfg)
	w.openTabMenu(0, 10, 50)
	s.Frame()
	if w.tabMenu == nil {
		t.Fatal("tab menu did not open")
	}
	items := w.tabMenuItems(w.tabMenu)
	dup, closeItem := -1, -1
	for i, it := range items {
		switch it.label {
		case locales.DuplicateTab():
			dup = i
		case locales.CloseTab():
			closeItem = i
		}
	}
	if w.tabMenu.selected != 0 {
		t.Fatalf("tab menu initial selected = %d", w.tabMenu.selected)
	}
	w.key(gfx.KeyEvent{Key: gfx.KeyDown, Repeat: true})
	if w.tabMenu.selected != dup {
		t.Fatalf("tab menu Down repeat selected %d, want %d", w.tabMenu.selected, dup)
	}
	w.key(gfx.KeyEvent{Key: gfx.KeyDown, Repeat: true})
	if w.tabMenu.selected != closeItem {
		t.Fatalf("second tab menu Down repeat selected %d, want %d", w.tabMenu.selected, closeItem)
	}
	before := w.tabMenu
	w.key(gfx.KeyEvent{Key: gfx.KeyEnter, Repeat: true})
	if w.tabMenu != before {
		t.Fatal("Enter repeat activated the tab menu")
	}
	w.key(gfx.KeyEvent{Key: gfx.KeyEscape})
	s.Frame()
	if w.tabMenu != nil {
		t.Fatal("Escape did not close tab menu")
	}
}

func TestProfileMenuNavigationRepeats(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg := store.Default()
	cfg.Language = "en"
	w, s := openTest(t, cfg)
	if err := s.ClickLabel(locales.Profiles()); err != nil {
		t.Fatal(err)
	}
	s.Frame()
	if !w.menu {
		t.Fatal("profile menu did not open")
	}
	w.menuIndex = 0
	w.key(gfx.KeyEvent{Key: gfx.KeyDown, Repeat: true})
	if w.menuIndex != 1 {
		t.Fatalf("profile menu Down repeat index = %d, want 1", w.menuIndex)
	}
	w.key(gfx.KeyEvent{Key: gfx.KeyEnter, Repeat: true})
	if !w.menu || w.menuIndex != 1 {
		t.Fatalf("profile Enter repeat: menu=%v index=%d", w.menu, w.menuIndex)
	}
	w.key(gfx.KeyEvent{Key: gfx.KeyEscape})
	s.Frame()
	if w.menu {
		t.Fatal("Escape did not close profile menu")
	}
}

func TestSettingsDropdownNavigationRepeats(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg := store.Default()
	cfg.Language = "en"
	w, s := openTest(t, cfg)
	w.dispatch(action.Settings, false)
	s.Frame()
	clickSetting(t, s, w, locales.Appearance())
	clickSetting(t, s, w, locales.Theme())
	s.Frame()
	if w.prefs.popup == nil {
		t.Fatal("theme dropdown did not open")
	}
	if len(w.prefs.popup.options) < 3 {
		t.Fatalf("theme options = %d", len(w.prefs.popup.options))
	}
	w.prefs.popup.selected = 0
	w.key(gfx.KeyEvent{Key: gfx.KeyDown, Repeat: true})
	if w.prefs.popup.selected != 1 {
		t.Fatalf("dropdown Down repeat selected %d, want 1", w.prefs.popup.selected)
	}
	w.key(gfx.KeyEvent{Key: gfx.KeyDown, Repeat: true})
	if w.prefs.popup.selected != 2 {
		t.Fatalf("second dropdown Down repeat selected %d, want 2", w.prefs.popup.selected)
	}
	w.key(gfx.KeyEvent{Key: gfx.KeyUp, Repeat: true})
	if w.prefs.popup.selected != 1 {
		t.Fatalf("dropdown Up repeat selected %d, want 1", w.prefs.popup.selected)
	}
	popup := w.prefs.popup
	w.key(gfx.KeyEvent{Key: gfx.KeyEnter, Repeat: true})
	if w.prefs.popup != popup {
		t.Fatal("Enter repeat activated and closed the dropdown")
	}
	w.key(gfx.KeyEvent{Key: gfx.KeyEnter})
	if w.prefs.popup != nil {
		t.Fatal("fresh Enter did not pick a dropdown option")
	}
}

func TestClickAllowRestoresTerminalFocus(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg := store.Default()
	cfg.Language = "en"
	cfg.ClipboardRead = "ask"
	cfg.ConfirmClose = store.ConfirmNever
	w, s := openTest(t, cfg, "/bin/sh", "-c", "printf '\033]52;c;?\033\\'; cat")
	s.Driver().SetClipboard("hello")
	view := w.active()
	if !pumpUntil(t, s, func() bool { return w.question != nil }) {
		t.Fatal("clipboard prompt did not open")
	}
	allow, ok := findNode(s, locales.Allow(), gfx.RoleButton, 0)
	if !ok {
		t.Fatal("Allow button not found")
	}
	clickNode(t, s, allow)
	if !pumpUntil(t, s, func() bool { return terminalFocused(s) }) {
		t.Fatal("terminal focus was not restored after Allow")
	}
	if err := s.Type("z"); err != nil {
		t.Fatalf("typing after Allow: %v", err)
	}
	if !pumpUntil(t, s, func() bool { return strings.Contains(view.Session.Contents(), "z") }) {
		t.Fatalf("terminal did not receive z after Allow: %q", view.Session.Contents())
	}
}

func TestClickConfirmOkRestoresTerminalFocus(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg := store.Default()
	cfg.Language = "en"
	w, s := openTest(t, cfg, "/bin/sh", "-c", "printf 'READY\r\n'; cat")
	view := w.active()
	if !pumpUntil(t, s, func() bool { return strings.Contains(view.Session.Contents(), "READY") }) {
		t.Fatal("shell did not start")
	}
	w.ask(question{title: "q", body: "b", yes: locales.Ok()})
	s.Frame()
	ok, found := findNode(s, locales.Ok(), gfx.RoleButton, 0)
	if !found {
		t.Fatal("OK button not found")
	}
	clickNode(t, s, ok)
	if !pumpUntil(t, s, func() bool { return terminalFocused(s) }) {
		t.Fatal("terminal focus was not restored after OK")
	}
	if err := s.Type("z"); err != nil {
		t.Fatalf("typing after OK: %v", err)
	}
	if !pumpUntil(t, s, func() bool { return strings.Contains(view.Session.Contents(), "z") }) {
		t.Fatalf("terminal did not receive z after OK: %q", view.Session.Contents())
	}
}

func TestPaletteBackdropCloseRestoresTerminalFocus(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg := store.Default()
	cfg.Language = "en"
	w, s := openTest(t, cfg, "/bin/sh", "-c", "printf 'READY\r\n'; cat")
	view := w.active()
	if !pumpUntil(t, s, func() bool { return strings.Contains(view.Session.Contents(), "READY") }) {
		t.Fatal("shell did not start")
	}
	w.openPalette()
	s.Frame()
	if err := s.Click(900, 550); err != nil {
		t.Fatal(err)
	}
	s.Frame()
	if w.pal != nil {
		t.Fatal("palette did not close")
	}
	if !pumpUntil(t, s, func() bool { return terminalFocused(s) }) {
		t.Fatal("terminal focus was not restored after palette backdrop click")
	}
	if err := s.Type("z"); err != nil {
		t.Fatalf("typing after palette close: %v", err)
	}
	if !pumpUntil(t, s, func() bool { return strings.Contains(view.Session.Contents(), "z") }) {
		t.Fatalf("terminal did not receive z after palette close: %q", view.Session.Contents())
	}
}

func TestTerminalRepeatsStillWorkWithoutModal(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg := store.Default()
	cfg.Language = "en"
	w, s := openTest(t, cfg, "/bin/sh", "-c", "while IFS= read -r line; do printf 'got=%s\r\n' \"$line\"; done")
	view := w.active()
	s.Frame()
	// A repeat Enter with no modal reaches the shell after the initial press.
	w.key(gfx.KeyEvent{Key: gfx.KeyEnter})
	if !pumpUntil(t, s, func() bool { return strings.Count(view.Session.Contents(), "got=") >= 1 }) {
		t.Fatalf("initial Enter did not reach shell: %q", view.Session.Contents())
	}
	w.key(gfx.KeyEvent{Key: gfx.KeyEnter, Repeat: true})
	if !pumpUntil(t, s, func() bool { return strings.Count(view.Session.Contents(), "got=") >= 2 }) {
		t.Fatalf("repeat Enter did not reach shell: %q", view.Session.Contents())
	}
	w.key(gfx.KeyEvent{Key: gfx.KeyEnter, Release: true})
	if err := s.Type("aa"); err != nil {
		t.Fatal(err)
	}
	if err := s.Keys("enter"); err != nil {
		t.Fatal(err)
	}
	if !pumpUntil(t, s, func() bool { return strings.Contains(view.Session.Contents(), "got=aa") }) {
		t.Fatalf("typed characters after repeat did not reach shell: %q", view.Session.Contents())
	}
}

func TestTerminalArrowRepeatReachesProgram(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	dir := t.TempDir()
	leak := filepath.Join(dir, "arrow")
	script := filepath.Join(dir, "arrow.sh")
	body := "#!/bin/sh\n" +
		"stty raw -echo 2>/dev/null || true\n" +
		"printf 'READY\\r\\n'\n" +
		"dd bs=3 count=2 of=" + shellQuotePath(leak) + " 2>/dev/null\n" +
		"sleep 1\n"
	if err := os.WriteFile(script, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
	cfg := store.Default()
	cfg.Language = "en"
	w, s := openTest(t, cfg, "/bin/sh", script)
	view := w.active()
	if !pumpUntil(t, s, func() bool { return strings.Contains(view.Session.Contents(), "READY") }) {
		t.Fatalf("arrow script did not start: %q", view.Session.Contents())
	}
	time.Sleep(25 * time.Millisecond)
	w.key(gfx.KeyEvent{Key: gfx.KeyDown})
	w.key(gfx.KeyEvent{Key: gfx.KeyDown, Repeat: true})
	deadline := time.Now().Add(3 * time.Second)
	for {
		if data, err := os.ReadFile(leak); err == nil && string(data) == "\x1b[B\x1b[B" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("terminal Down repeat did not reach the program: %q", view.Session.Contents())
		}
		time.Sleep(2 * time.Millisecond)
	}
}

func TestCtrlTabAndPaneFocusRepeatsStillWork(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg := store.Default()
	cfg.Language = "en"
	w, s := openTest(t, cfg, "/bin/sh", "-c", "cat")
	s.Frame()
	// Ctrl+Tab is a repeating action.
	w.dispatch(action.Settings, false)
	s.Frame()
	if !w.showingSettings() {
		t.Fatal("settings did not open")
	}
	w.key(gfx.KeyEvent{Key: gfx.KeyTab, Modifiers: gfx.ModifierControl, Repeat: true})
	s.Frame()
	if w.showingSettings() {
		t.Fatal("Ctrl+Tab repeat did not move to the terminal tab")
	}
	// The repeat keeps cycling after leaving settings; leaving settings does
	// not mark the global shortcut key as consumed by a modal.
	w.key(gfx.KeyEvent{Key: gfx.KeyTab, Modifiers: gfx.ModifierControl, Repeat: true})
	s.Frame()
	if !w.showingSettings() {
		t.Fatal("second Ctrl+Tab repeat did not return to the settings tab")
	}
	w.key(gfx.KeyEvent{Key: gfx.KeyTab, Modifiers: gfx.ModifierControl, Repeat: true})
	s.Frame()
	if w.showingSettings() {
		t.Fatal("third Ctrl+Tab repeat did not move back to the terminal")
	}
	// Alt+Right/Left repeated moves pane focus.
	if err := w.split(layout.SideBySide); err != nil {
		t.Fatal(err)
	}
	s.Frame()
	tab, ok := w.tabs.Front()
	if !ok || tab.Count() != 2 {
		t.Fatalf("split panes = %d", tab.Count())
	}
	before := tab.Focus.ID
	geo := tab.Layout(w.room)
	var cur, other layout.Rect
	for _, place := range geo.Panes {
		if place.Node.ID == before {
			cur = place.Rect
		} else {
			other = place.Rect
		}
	}
	key := gfx.KeyRight
	if other.X < cur.X {
		key = gfx.KeyLeft
	}
	w.key(gfx.KeyEvent{Key: key, Modifiers: gfx.ModifierAlt, Repeat: true})
	s.Frame()
	if tab.Focus.ID == before {
		t.Fatalf("Alt+%v repeat did not move pane focus", key)
	}
}
