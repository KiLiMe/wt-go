//go:build linux || darwin

package desktop

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/headless"

	"vivaterm/internal/store"
	"vivaterm/locales"
)

func menuNode(t *testing.T, s *headless.Session, label string) (app.AccessNode, bool) {
	t.Helper()
	for _, n := range s.Access() {
		if n.Label == label && n.Role == gfx.RoleMenuItem && n.Bounds.Width > 0 {
			return n, true
		}
	}
	return app.AccessNode{}, false
}

func clickMenuItem(t *testing.T, w *Window, s *headless.Session, label string) {
	t.Helper()
	n, ok := menuNode(t, s, label)
	if !ok {
		t.Fatalf("menu item %q not found", label)
	}
	clickNode(t, s, n)
}

// waitTerminalMenuSnapshot waits for the menu's asynchronous open-time
// clipboard read, which sets Paste's disabled state without blocking paint.
func waitTerminalMenuSnapshot(t *testing.T, w *Window, s *headless.Session) {
	t.Helper()
	if !pumpUntil(t, s, func() bool {
		return w.termMenu != nil && w.termMenu.snapshotDone
	}) {
		t.Fatal("terminal menu clipboard snapshot did not arrive")
	}
}

func shellQuotePath(s string) string {
	return "'" + strings.ReplaceAll(s, "'", "'\\''") + "'"
}

func TestTerminalContextMenuItemsAndActions(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg := store.Default()
	cfg.Language = "en"
	cfg.RightClick = "menu"
	cfg.ConfirmClose = store.ConfirmNever
	w, s := openTest(t, cfg, "/bin/sh", "-c", "printf 'hello world\\r\\nOLD-LINE\\r\\n'; while IFS= read -r line; do printf 'got=%s\\r\\n' \"$line\"; done")
	view := w.active()
	if !pumpUntil(t, s, func() bool { return strings.Contains(view.Session.Contents(), "hello world") }) {
		t.Fatalf("shell output: %q", view.Session.Contents())
	}
	s.Driver().SetClipboard("")
	b := view.InnerBounds()
	cw, ch := view.CellSize()
	y := b.Y + ch/2
	rightClickAt := func() {
		if err := s.RightClick(b.X+cw+2, y); err != nil {
			t.Fatal(err)
		}
		s.Frame()
		if w.termMenu == nil {
			t.Fatal("terminal menu did not open")
		}
		waitTerminalMenuSnapshot(t, w, s)
	}
	rightClickAt()
	if n, ok := menuNode(t, s, locales.Copy()); !ok || !n.Disabled {
		t.Fatalf("Copy without selection: %+v ok=%v", n, ok)
	}
	if n, ok := menuNode(t, s, locales.Paste()); !ok || !n.Disabled {
		t.Fatalf("Paste without clipboard: %+v ok=%v", n, ok)
	}
	if n, ok := menuNode(t, s, locales.SelectAll()); !ok || n.Disabled {
		t.Fatalf("Select All: %+v ok=%v", n, ok)
	}
	if n, ok := menuNode(t, s, locales.ClearTerminal()); !ok || n.Disabled {
		t.Fatalf("Clear Terminal: %+v ok=%v", n, ok)
	}
	if err := s.Keys("esc"); err != nil {
		t.Fatal(err)
	}
	s.Frame()
	if w.termMenu != nil {
		t.Fatal("Escape did not close the terminal menu")
	}
	if !pumpUntil(t, s, func() bool { return terminalFocused(s) }) {
		t.Fatal("terminal focus not restored after Escape")
	}
	if err := s.Type("after"); err != nil {
		t.Fatal(err)
	}
	if err := s.Keys("enter"); err != nil {
		t.Fatal(err)
	}
	if !pumpUntil(t, s, func() bool { return strings.Contains(view.Session.Contents(), "got=after") }) {
		t.Fatalf("typing after menu close: %q", view.Session.Contents())
	}

	// Select a word and copy it; the selection stays after Copy, as Ctrl+Shift+C.
	s.Press(b.X+1, y)
	s.Frame()
	s.Move(b.X+cw*5+2, y)
	s.Frame()
	s.Release(b.X+cw*5+2, y)
	s.Frame()
	s.Driver().SetClipboard("")
	rightClickAt()
	if n, ok := menuNode(t, s, locales.Copy()); !ok || n.Disabled {
		t.Fatalf("Copy with selection: %+v ok=%v", n, ok)
	}
	clickMenuItem(t, w, s, locales.Copy())
	if got := s.Driver().Clipboard(); got != "hello" {
		t.Fatalf("Copy clipboard = %q, want hello", got)
	}
	if got := view.SelectionText(); got != "hello" {
		t.Fatalf("Copy cleared the selection: %q", got)
	}
	if w.termMenu != nil {
		t.Fatal("menu remained after Copy")
	}
	if !pumpUntil(t, s, func() bool { return terminalFocused(s) }) {
		t.Fatal("terminal focus not restored after Copy")
	}

	// Paste uses the existing paste path.
	s.Driver().SetClipboard("pasted\n")
	rightClickAt()
	clickMenuItem(t, w, s, locales.Paste())
	if !pumpUntil(t, s, func() bool { return strings.Contains(view.Session.Contents(), "got=pasted") }) {
		t.Fatalf("Paste output: %q", view.Session.Contents())
	}

	// Select All includes the scrollback, and Clear Terminal clears the main
	// screen while leaving the shell running.
	rightClickAt()
	clickMenuItem(t, w, s, locales.SelectAll())
	if got := view.SelectionText(); !strings.Contains(got, "hello world") || !strings.Contains(got, "OLD-LINE") {
		t.Fatalf("Select All missed lines: %q", got)
	}
	rightClickAt()
	clickMenuItem(t, w, s, locales.ClearTerminal())
	if !pumpUntil(t, s, func() bool {
		text := view.Session.Contents()
		return !strings.Contains(text, "hello world") && !strings.Contains(text, "OLD-LINE")
	}) {
		t.Fatalf("Clear Terminal left old output: %q", view.Session.Contents())
	}
	if w.termMenu != nil {
		t.Fatal("menu remained after Clear Terminal")
	}
}

func TestTerminalContextMenuPasteMultilineConfirm(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg := store.Default()
	cfg.Language = "en"
	cfg.RightClick = "menu"
	cfg.ConfirmClose = store.ConfirmNever
	cfg.PasteMultilineConfirm = true
	w, s := openTest(t, cfg, "/bin/sh", "-c", "while IFS= read -r line; do printf 'got=%s\\r\\n' \"$line\"; done")
	view := w.active()
	s.Driver().SetClipboard("one\ntwo\n")
	b := view.InnerBounds()
	cw, ch := view.CellSize()
	if err := s.RightClick(b.X+cw*2, b.Y+ch/2); err != nil {
		t.Fatal(err)
	}
	s.Frame()
	waitTerminalMenuSnapshot(t, w, s)
	clickMenuItem(t, w, s, locales.Paste())
	if !pumpUntil(t, s, func() bool { return w.question != nil }) {
		t.Fatal("paste confirmation did not open")
	}
	if w.question.title != locales.ConfirmPasteTitle() {
		t.Fatalf("paste confirmation = %+v", w.question)
	}
	if strings.Contains(view.Session.Contents(), "got=one") {
		t.Fatal("multiline paste happened before confirmation")
	}
	yes, ok := findNode(s, locales.Paste(), gfx.RoleButton, 0)
	if !ok {
		t.Fatal("paste confirm button not found")
	}
	clickNode(t, s, yes)
	if !pumpUntil(t, s, func() bool {
		return strings.Contains(view.Session.Contents(), "got=one") && strings.Contains(view.Session.Contents(), "got=two")
	}) {
		t.Fatalf("multiline paste output: %q", view.Session.Contents())
	}
}

func TestTerminalContextMenuAltScreen(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg := store.Default()
	cfg.Language = "en"
	cfg.RightClick = "menu"
	cfg.ConfirmClose = store.ConfirmNever
	w, s := openTest(t, cfg, "/bin/sh", "-c", "printf '\\033[?1049h\\033[2JALT\\r\\n'; cat")
	view := w.active()
	if !pumpUntil(t, s, func() bool { return view.Session.AltScreen() }) {
		t.Fatal("alternate screen was not entered")
	}
	b := view.InnerBounds()
	cw, ch := view.CellSize()
	if err := s.RightClick(b.X+cw*2, b.Y+ch/2); err != nil {
		t.Fatal(err)
	}
	s.Frame()
	if w.termMenu == nil {
		t.Fatal("terminal menu did not open on alt screen")
	}
	if n, ok := menuNode(t, s, locales.ClearTerminal()); !ok || !n.Disabled {
		t.Fatalf("Clear Terminal on alt screen: %+v ok=%v", n, ok)
	}
	if err := s.Keys("esc"); err != nil {
		t.Fatal(err)
	}
	s.Frame()
	if w.termMenu != nil {
		t.Fatal("Escape did not close menu")
	}
}

func TestTerminalContextMenuKeyboardNavigation(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg := store.Default()
	cfg.Language = "en"
	cfg.RightClick = "menu"
	cfg.ConfirmClose = store.ConfirmNever
	w, s := openTest(t, cfg, "/bin/sh", "-c", "printf 'keyboard-select\\r\\n'; cat")
	view := w.active()
	if !pumpUntil(t, s, func() bool { return strings.Contains(view.Session.Contents(), "keyboard-select") }) {
		t.Fatalf("shell output: %q", view.Session.Contents())
	}
	s.Driver().SetClipboard("")
	b := view.InnerBounds()
	cw, ch := view.CellSize()
	if err := s.RightClick(b.X+cw*2, b.Y+ch/2); err != nil {
		t.Fatal(err)
	}
	s.Frame()
	waitTerminalMenuSnapshot(t, w, s)
	items := w.terminalMenuItems(w.termMenu)
	selectAll := -1
	for i, it := range items {
		if it.label == locales.SelectAll() {
			selectAll = i
		}
	}
	if selectAll < 0 || w.termMenu.selected != selectAll {
		t.Fatalf("initial selection = %d, want Select All %d (items %+v)", w.termMenu.selected, selectAll, items)
	}
	w.terminalMenuKey(gfx.KeyEvent{Key: gfx.KeyDown})
	if items[w.termMenu.selected].label != locales.ClearTerminal() {
		t.Fatalf("down selected %q", items[w.termMenu.selected].label)
	}
	w.terminalMenuKey(gfx.KeyEvent{Key: gfx.KeyUp})
	if w.termMenu.selected != selectAll {
		t.Fatalf("up selected %d, want %d", w.termMenu.selected, selectAll)
	}
	// First-letter navigation skips disabled Copy/Paste and finds Clear
	// Terminal, then Select All, through the headless key driver too.
	if err := s.Keys("c"); err != nil {
		t.Fatal(err)
	}
	s.Frame()
	if items[w.termMenu.selected].label != locales.ClearTerminal() {
		t.Fatalf("letter c selected %q", items[w.termMenu.selected].label)
	}
	if err := s.Keys("s"); err != nil {
		t.Fatal(err)
	}
	s.Frame()
	if w.termMenu.selected != selectAll {
		t.Fatalf("letter s selected %d, want %d", w.termMenu.selected, selectAll)
	}
	if err := s.Keys("down"); err != nil {
		t.Fatal(err)
	}
	s.Frame()
	if w.termMenu == nil || w.termMenu.selected != selectAll+2 {
		t.Fatalf("headless down: %+v", w.termMenu)
	}
	if err := s.Keys("up"); err != nil {
		t.Fatal(err)
	}
	s.Frame()
	if err := s.Keys("enter"); err != nil {
		t.Fatal(err)
	}
	s.Frame()
	if w.termMenu != nil {
		t.Fatal("Enter did not close menu")
	}
	if !strings.Contains(view.SelectionText(), "keyboard-select") {
		t.Fatalf("Enter on Select All selection = %q", view.SelectionText())
	}
	if !pumpUntil(t, s, func() bool { return terminalFocused(s) }) {
		t.Fatal("focus not restored after menu action")
	}
}

// TestTerminalContextMenuDoesNotLeakRightClick covers the menu policy owning
// both press and release even when the program asked for mouse reporting.
func TestTerminalContextMenuDoesNotLeakRightClick(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	dir := t.TempDir()
	leak := filepath.Join(dir, "leak")
	script := filepath.Join(dir, "mouse.sh")
	body := "#!/bin/sh\n" +
		"stty raw -echo 2>/dev/null || true\n" +
		"printf '\\033[?1000h\\033[?1006h'\n" +
		"dd bs=1 count=1 of=" + shellQuotePath(leak) + " 2>/dev/null\n"
	if err := os.WriteFile(script, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
	cfg := store.Default()
	cfg.Language = "en"
	cfg.RightClick = "menu"
	cfg.ConfirmClose = store.ConfirmNever
	w, s := openTest(t, cfg, "/bin/sh", script)
	view := w.active()
	if !pumpUntil(t, s, func() bool { return view.Session.MouseTracking() }) {
		t.Fatal("mouse reporting not enabled")
	}
	time.Sleep(30 * time.Millisecond) // let dd reach its read
	b := view.InnerBounds()
	cw, ch := view.CellSize()
	if err := s.RightClick(b.X+cw*2, b.Y+ch/2); err != nil {
		t.Fatal(err)
	}
	s.Frame()
	if w.termMenu == nil {
		t.Fatal("menu did not open")
	}
	time.Sleep(50 * time.Millisecond)
	if data, err := os.ReadFile(leak); err == nil && len(data) > 0 {
		t.Fatalf("right click leaked %q to the program", data)
	}
}

func TestTerminalContextMenuOutsideClickAndExclusion(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg := store.Default()
	cfg.Language = "en"
	cfg.RightClick = "menu"
	cfg.ConfirmClose = store.ConfirmNever
	w, s := openTest(t, cfg, "/bin/sh", "-c", "cat")
	view := w.active()
	b := view.InnerBounds()
	cw, ch := view.CellSize()
	if err := s.RightClick(b.X+cw*2, b.Y+ch/2); err != nil {
		t.Fatal(err)
	}
	s.Frame()
	if w.termMenu == nil {
		t.Fatal("menu did not open")
	}
	if err := s.Click(900, 550); err != nil {
		t.Fatal(err)
	}
	s.Frame()
	if w.termMenu != nil {
		t.Fatal("outside click did not close menu")
	}
	if !pumpUntil(t, s, func() bool { return terminalFocused(s) }) {
		t.Fatal("focus not restored after outside click")
	}
	w.openTerminalMenu(view, b.X+cw*2, b.Y+ch/2)
	w.openPalette()
	if w.termMenu != nil || w.pal == nil {
		t.Fatalf("palette did not replace terminal menu: term=%v pal=%v", w.termMenu != nil, w.pal != nil)
	}
	w.closePalette()
	w.openTerminalMenu(view, b.X+cw*2, b.Y+ch/2)
	w.ask(question{title: "q", body: "b", yes: "ok"})
	if w.termMenu != nil || w.question == nil {
		t.Fatalf("question did not replace terminal menu: term=%v q=%v", w.termMenu != nil, w.question != nil)
	}
	w.answer(false)
	w.openTabMenu(0, 10, 50)
	w.openTerminalMenu(view, b.X+cw*2, b.Y+ch/2)
	if w.tabMenu != nil || w.termMenu == nil {
		t.Fatalf("terminal menu did not replace tab menu: tab=%v term=%v", w.tabMenu != nil, w.termMenu != nil)
	}
}

// TestTerminalContextMenuFlipsInsideWindow covers a menu opened near the
// bottom-right corner: it flips above and left of the pointer and every item
// stays inside the window.
func TestTerminalContextMenuFlipsInsideWindow(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg := store.Default()
	cfg.Language = "en"
	cfg.RightClick = "menu"
	cfg.ConfirmClose = store.ConfirmNever
	w, s := openTest(t, cfg, "/bin/sh", "-c", "cat")
	view := w.active()
	b := view.InnerBounds()
	px, py := b.X+b.Width-2, b.Y+b.Height-2
	if err := s.RightClick(px, py); err != nil {
		t.Fatal(err)
	}
	s.Frame()
	if w.termMenu == nil {
		t.Fatal("menu did not open at the bottom-right corner")
	}
	n, ok := menuNode(t, s, locales.SelectAll())
	if !ok {
		t.Fatal("menu item missing")
	}
	if n.Bounds.X < 0 || n.Bounds.Y < 0 || n.Bounds.X+n.Bounds.Width > 960 || n.Bounds.Y+n.Bounds.Height > 600 {
		t.Fatalf("menu item outside window: %+v", n.Bounds)
	}
	if n.Bounds.X+n.Bounds.Width > px+1 || n.Bounds.Y+n.Bounds.Height > py+1 {
		t.Fatalf("menu did not flip left/above pointer (%v,%v): %+v", px, py, n.Bounds)
	}
}

// TestTerminalContextMenuShiftRightClick covers Shift+right-click while the
// program tracks the mouse: the menu policy still opens its menu.
func TestTerminalContextMenuShiftRightClick(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg := store.Default()
	cfg.Language = "en"
	cfg.RightClick = "menu"
	cfg.ConfirmClose = store.ConfirmNever
	w, s := openTest(t, cfg, "/bin/sh", "-c", "printf '\033[?1000h\033[?1006h'; cat")
	view := w.active()
	if !pumpUntil(t, s, func() bool { return view.Session.MouseTracking() }) {
		t.Fatal("mouse reporting not enabled")
	}
	b := view.InnerBounds()
	cw, ch := view.CellSize()
	if err := s.KeyDown("shift"); err != nil {
		t.Fatal(err)
	}
	if err := s.RightClick(b.X+cw*2, b.Y+ch/2); err != nil {
		t.Fatal(err)
	}
	s.Frame()
	_ = s.KeyUp("shift")
	if w.termMenu == nil {
		t.Fatal("Shift+right-click did not open the terminal menu")
	}
	if err := s.Keys("esc"); err != nil {
		t.Fatal(err)
	}
	s.Frame()
	if w.termMenu != nil {
		t.Fatal("Escape did not close the menu")
	}
}

// TestTerminalContextMenuPasteReadsCurrentClipboard covers the menu's paste:
// the disabled state is the clipboard snapshot at open time, while executing
// Paste reads the clipboard again.
func TestTerminalContextMenuPasteReadsCurrentClipboard(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg := store.Default()
	cfg.Language = "en"
	cfg.RightClick = "menu"
	cfg.ConfirmClose = store.ConfirmNever
	w, s := openTest(t, cfg, "/bin/sh", "-c", "while IFS= read -r line; do printf 'got=%s\r\n' \"$line\"; done")
	view := w.active()
	b := view.InnerBounds()
	cw, ch := view.CellSize()
	rightClick := func() {
		if err := s.RightClick(b.X+cw*2, b.Y+ch/2); err != nil {
			t.Fatal(err)
		}
		s.Frame()
		if w.termMenu == nil {
			t.Fatal("menu did not open")
		}
		waitTerminalMenuSnapshot(t, w, s)
	}
	s.Driver().SetClipboard("")
	rightClick()
	if n, ok := menuNode(t, s, locales.Paste()); !ok || !n.Disabled {
		t.Fatalf("Paste with empty clipboard: %+v ok=%v", n, ok)
	}
	// The open-time disabled state does not flip while this menu stays open.
	s.Driver().SetClipboard("during\n")
	s.Frame()
	if n, ok := menuNode(t, s, locales.Paste()); !ok || !n.Disabled {
		t.Fatalf("Paste disabled state changed while menu open: %+v ok=%v", n, ok)
	}
	if err := s.Keys("esc"); err != nil {
		t.Fatal(err)
	}
	s.Frame()
	s.Driver().SetClipboard("old\n")
	rightClick()
	s.Driver().SetClipboard("new\n")
	s.Frame()
	if n, ok := menuNode(t, s, locales.Paste()); !ok || n.Disabled {
		t.Fatalf("Paste with clipboard: %+v ok=%v", n, ok)
	}
	clickMenuItem(t, w, s, locales.Paste())
	if !pumpUntil(t, s, func() bool { return strings.Contains(view.Session.Contents(), "got=new") }) {
		t.Fatalf("Paste did not use current clipboard: %q", view.Session.Contents())
	}
	if strings.Contains(view.Session.Contents(), "got=old") {
		t.Fatalf("Paste used the stale clipboard: %q", view.Session.Contents())
	}
}
