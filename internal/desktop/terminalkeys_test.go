//go:build linux || darwin

package desktop

import (
	"runtime"
	"strings"
	"testing"

	"github.com/vivaui/viva/gfx"

	"vivaterm/internal/action"
	"vivaterm/internal/store"
	"vivaterm/locales"
)

func TestTerminalShortcutMapping(t *testing.T) {
	cases := []struct {
		goos, chord string
		want        terminalShortcut
	}{
		{"linux", "ctrl+shift+v", terminalShortcutPaste},
		{"linux", "shift+insert", terminalShortcutPaste},
		{"linux", "ctrl+insert", terminalShortcutCopy},
		{"linux", "ctrl+shift+a", terminalShortcutSelectAll},
		{"linux", "ctrl+shift+k", terminalShortcutClear},
		{"linux", "shift+pageup", terminalShortcutScrollPageUp},
		{"linux", "shift+pagedown", terminalShortcutScrollPageDown},
		{"linux", "shift+home", terminalShortcutScrollTop},
		{"linux", "shift+end", terminalShortcutScrollBottom},
		{"linux", "super+c", terminalShortcutNone},
		{"linux", "ctrl+shift+home", terminalShortcutNone},
		{"windows", "shift+pageup", terminalShortcutScrollPageUp},
		{"windows", "shift+home", terminalShortcutNone},
		{"windows", "ctrl+shift+home", terminalShortcutScrollTop},
		{"windows", "ctrl+shift+end", terminalShortcutScrollBottom},
		{"windows", "ctrl+shift+pageup", terminalShortcutScrollPageUp},
		{"darwin", "super+c", terminalShortcutCopy},
		{"darwin", "super+v", terminalShortcutPaste},
		{"darwin", "super+a", terminalShortcutSelectAll},
		{"darwin", "super+k", terminalShortcutClear},
		{"darwin", "super+pageup", terminalShortcutScrollPageUp},
		{"darwin", "super+home", terminalShortcutScrollTop},
		{"darwin", "super+end", terminalShortcutScrollBottom},
		{"darwin", "shift+pageup", terminalShortcutScrollPageUp},
		{"darwin", "shift+home", terminalShortcutNone},
	}
	for _, tc := range cases {
		if got := terminalShortcutFor(tc.goos, tc.chord); got != tc.want {
			t.Errorf("terminalShortcutFor(%q, %q) = %v, want %v", tc.goos, tc.chord, got, tc.want)
		}
	}
}

func TestTerminalShortcutCopyAndSelectAll(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg := store.Default()
	cfg.Language = "en"
	cfg.ConfirmClose = store.ConfirmNever
	w, s := openTest(t, cfg, "/bin/sh", "-c", "printf 'hello world\\r\\nOLD-LINE\\r\\n'; while IFS= read -r line; do printf 'got=%s\\r\\n' \"$line\"; done")
	view := w.active()
	if !pumpUntil(t, s, func() bool { return strings.Contains(view.Session.Contents(), "hello world") }) {
		t.Fatalf("shell output = %q", view.Session.Contents())
	}
	b := view.InnerBounds()
	cw, ch := view.CellSize()
	y := b.Y + ch/2
	if err := s.Press(b.X+1, y); err != nil {
		t.Fatal(err)
	}
	if err := s.Frame(); err != nil {
		t.Fatal(err)
	}
	if err := s.Move(b.X+cw*5+2, y); err != nil {
		t.Fatal(err)
	}
	if err := s.Frame(); err != nil {
		t.Fatal(err)
	}
	if err := s.Release(b.X+cw*5+2, y); err != nil {
		t.Fatal(err)
	}
	if err := s.Frame(); err != nil {
		t.Fatal(err)
	}
	if got := view.SelectionText(); got != "hello" {
		t.Fatalf("selection = %q, want hello", got)
	}

	s.Driver().SetClipboard("")
	if err := s.Keys("ctrl+insert"); err != nil {
		t.Fatal(err)
	}
	if got := s.Driver().Clipboard(); got != "hello" {
		t.Fatalf("Ctrl+Insert clipboard = %q, want hello", got)
	}
	if got := view.SelectionText(); got != "hello" {
		t.Fatalf("Ctrl+Insert changed selection to %q", got)
	}

	s.Driver().SetClipboard("")
	if err := s.Keys("ctrl+shift+c"); err != nil {
		t.Fatal(err)
	}
	if got := s.Driver().Clipboard(); got != "hello" {
		t.Fatalf("Ctrl+Shift+C clipboard = %q, want hello", got)
	}

	if runtime.GOOS == "darwin" {
		s.Driver().SetClipboard("")
		if err := s.Keys("cmd+c"); err != nil {
			t.Fatal(err)
		}
		if got := s.Driver().Clipboard(); got != "hello" {
			t.Fatalf("Cmd+C clipboard = %q, want hello", got)
		}
	}

	if err := s.Keys("ctrl+shift+a"); err != nil {
		t.Fatal(err)
	}
	if err := s.Frame(); err != nil {
		t.Fatal(err)
	}
	if got := view.SelectionText(); !strings.Contains(got, "hello world") || !strings.Contains(got, "OLD-LINE") {
		t.Fatalf("Ctrl+Shift+A selection = %q", got)
	}
}

func TestTerminalShortcutSelectAllCopyOnSelect(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg := store.Default()
	cfg.Language = "en"
	cfg.ConfirmClose = store.ConfirmNever
	cfg.CopyOnSelect = true
	w, s := openTest(t, cfg, "/bin/sh", "-c", "printf 'copy-all\\r\\n'; cat")
	view := w.active()
	if !pumpUntil(t, s, func() bool { return strings.Contains(view.Session.Contents(), "copy-all") }) {
		t.Fatalf("output = %q", view.Session.Contents())
	}
	s.Driver().SetClipboard("")
	if err := s.Keys("ctrl+shift+a"); err != nil {
		t.Fatal(err)
	}
	if got := s.Driver().Clipboard(); !strings.Contains(got, "copy-all") {
		t.Fatalf("CopyOnSelect select all clipboard = %q", got)
	}
}

func TestTerminalShortcutPasteAndMultilineGuard(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg := store.Default()
	cfg.Language = "en"
	cfg.ConfirmClose = store.ConfirmNever
	cfg.PasteMultilineConfirm = true
	w, s := openTest(t, cfg, "/bin/sh", "-c", "while IFS= read -r line; do printf 'got=%s\\r\\n' \"$line\"; done")
	view := w.active()
	s.Frame()
	s.Driver().SetClipboard("first\n")
	if err := s.Keys("ctrl+shift+v"); err != nil {
		t.Fatal(err)
	}
	if !pumpUntil(t, s, func() bool { return strings.Contains(view.Session.Contents(), "got=first") }) {
		t.Fatalf("Ctrl+Shift+V output = %q", view.Session.Contents())
	}
	s.Driver().SetClipboard("inserted\n")
	if err := s.Keys("shift+insert"); err != nil {
		t.Fatal(err)
	}
	if !pumpUntil(t, s, func() bool { return strings.Contains(view.Session.Contents(), "got=inserted") }) {
		t.Fatalf("Shift+Insert output = %q", view.Session.Contents())
	}

	if runtime.GOOS == "darwin" {
		s.Driver().SetClipboard("cmd-paste\n")
		if err := s.Keys("cmd+v"); err != nil {
			t.Fatal(err)
		}
		if !pumpUntil(t, s, func() bool { return strings.Contains(view.Session.Contents(), "got=cmd-paste") }) {
			t.Fatalf("Cmd+V output = %q", view.Session.Contents())
		}
	}

	s.Driver().SetClipboard("one\ntwo\n")
	if err := s.Keys("ctrl+shift+v"); err != nil {
		t.Fatal(err)
	}
	if w.question == nil || w.question.title != locales.ConfirmPasteTitle() {
		t.Fatalf("multiline paste confirmation = %+v", w.question)
	}
	if strings.Contains(view.Session.Contents(), "got=one") {
		t.Fatal("multiline paste happened before confirmation")
	}
	// The open confirmation must keep the shortcut from opening a second
	// paste prompt or pasting behind the dialog.
	if res := w.key(gfx.KeyEvent{Key: gfx.KeyUnknown, Text: "v", Modifiers: gfx.ModifierControl | gfx.ModifierShift}); !res.Handled {
		t.Fatal("paste shortcut was not swallowed by the paste confirmation")
	}
	if strings.Contains(view.Session.Contents(), "got=one") {
		t.Fatal("paste shortcut bypassed the confirmation")
	}
	yes, ok := findNode(s, locales.Paste(), gfx.RoleButton, 0)
	if !ok {
		t.Fatal("paste confirmation button not found")
	}
	clickNode(t, s, yes)
	if !pumpUntil(t, s, func() bool {
		text := view.Session.Contents()
		return strings.Contains(text, "got=one") && strings.Contains(text, "got=two")
	}) {
		t.Fatalf("multiline paste output = %q", view.Session.Contents())
	}
}

func TestTerminalShortcutClearKeepsShellRunning(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg := store.Default()
	cfg.Language = "en"
	cfg.ConfirmClose = store.ConfirmNever
	w, s := openTest(t, cfg, "/bin/sh", "-c", "printf 'OLD-LINE\\r\\n'; while IFS= read -r line; do printf 'got=%s\\r\\n' \"$line\"; done")
	view := w.active()
	if !pumpUntil(t, s, func() bool { return strings.Contains(view.Session.Contents(), "OLD-LINE") }) {
		t.Fatalf("shell output = %q", view.Session.Contents())
	}
	if err := s.Keys("ctrl+shift+k"); err != nil {
		t.Fatal(err)
	}
	if !pumpUntil(t, s, func() bool { return !strings.Contains(view.Session.Contents(), "OLD-LINE") }) {
		t.Fatalf("Ctrl+Shift+K left old output: %q", view.Session.Contents())
	}
	if err := s.Type("after"); err != nil {
		t.Fatal(err)
	}
	if err := s.Keys("enter"); err != nil {
		t.Fatal(err)
	}
	if !pumpUntil(t, s, func() bool { return strings.Contains(view.Session.Contents(), "got=after") }) {
		t.Fatalf("shell stopped after clear: %q", view.Session.Contents())
	}
}

func TestTerminalShortcutScrollback(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg := store.Default()
	cfg.Language = "en"
	cfg.ConfirmClose = store.ConfirmNever
	w, s := openTest(t, cfg, "/bin/sh", "-c", scrollbackDesktopScript(80))
	view := w.active()
	if !pumpUntil(t, s, func() bool { return strings.Contains(view.Session.Contents(), "END") }) {
		t.Fatalf("output = %q", view.Session.Contents())
	}
	if err := s.Frame(); err != nil {
		t.Fatal(err)
	}
	bottom := view.Session.Scrollbar().Offset
	if err := s.Keys("shift+pageup"); err != nil {
		t.Fatal(err)
	}
	if err := s.Frame(); err != nil {
		t.Fatal(err)
	}
	if got := view.Session.Scrollbar().Offset; got == bottom {
		t.Fatalf("Shift+PageUp did not move scrollback: offset %d", got)
	}
	topKey, bottomKey := "shift+home", "shift+end"
	if runtime.GOOS == "darwin" {
		topKey, bottomKey = "cmd+home", "cmd+end"
	}
	if err := s.Keys(topKey); err != nil {
		t.Fatal(err)
	}
	if err := s.Frame(); err != nil {
		t.Fatal(err)
	}
	if got := view.Session.Scrollbar().Offset; got != 0 {
		t.Fatalf("%s offset = %d, want top 0", topKey, got)
	}
	if err := s.Keys(bottomKey); err != nil {
		t.Fatal(err)
	}
	if err := s.Frame(); err != nil {
		t.Fatal(err)
	}
	if got := view.Session.Scrollbar().Offset; got != bottom {
		t.Fatalf("%s offset = %d, want bottom %d", bottomKey, got, bottom)
	}
}

func TestTerminalShortcutsStayOutOfModalsAndSettings(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg := store.Default()
	cfg.Language = "en"
	cfg.ConfirmClose = store.ConfirmNever
	w, s := openTest(t, cfg, "/bin/sh", "-c", "printf 'READY\\r\\n'; cat")
	view := w.active()
	if !pumpUntil(t, s, func() bool { return strings.Contains(view.Session.Contents(), "READY") }) {
		t.Fatalf("output = %q", view.Session.Contents())
	}
	s.Driver().SetClipboard("blocked")

	// An open palette owns the keyboard.
	w.openPalette()
	s.Frame()
	w.key(gfx.KeyEvent{Key: gfx.KeyUnknown, Text: "v", Modifiers: gfx.ModifierControl | gfx.ModifierShift})
	if w.pal == nil {
		t.Fatal("paste shortcut closed the palette")
	}
	if strings.Contains(view.Session.Contents(), "blocked") {
		t.Fatal("paste shortcut reached the terminal behind the palette")
	}
	w.closePalette()

	// The find prompt owns the keyboard too.
	w.openFind()
	s.Frame()
	w.key(gfx.KeyEvent{Key: gfx.KeyUnknown, Text: "a", Modifiers: gfx.ModifierControl | gfx.ModifierShift})
	if w.prompt == nil {
		t.Fatal("select-all shortcut closed the find bar")
	}
	if got := view.SelectionText(); got != "" {
		t.Fatalf("select-all shortcut selected behind the find bar: %q", got)
	}
	w.dismiss()

	// The settings tab is not a terminal: shortcuts must not touch the old view.
	w.preferences()
	s.Frame()
	w.key(gfx.KeyEvent{Key: gfx.KeyUnknown, Text: "a", Modifiers: gfx.ModifierControl | gfx.ModifierShift})
	if got := view.SelectionText(); got != "" {
		t.Fatalf("select-all shortcut reached the terminal under settings: %q", got)
	}
}

func TestTerminalShortcutDoesNotOverrideWindowKeybinding(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg := store.Default()
	cfg.Language = "en"
	cfg.ConfirmClose = store.ConfirmNever
	cfg.Keybindings = append(cfg.Keybindings, store.Keybinding{Key: "ctrl+shift+a", Action: action.TabNew})
	w, s := openTest(t, cfg, "/bin/sh", "-c", "cat")
	view := w.active()
	s.Frame()
	if err := s.Keys("ctrl+shift+a"); err != nil {
		t.Fatal(err)
	}
	if err := s.Frame(); err != nil {
		t.Fatal(err)
	}
	if len(w.tabs.Tabs) != 2 {
		t.Fatalf("tabs = %d, want window keybinding to open a tab", len(w.tabs.Tabs))
	}
	if got := view.SelectionText(); got != "" {
		t.Fatalf("terminal select-all won over the window keybinding: %q", got)
	}
}
