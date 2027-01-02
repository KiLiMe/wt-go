//go:build linux || darwin

package desktop

import (
	"strings"
	"testing"

	"github.com/vivaui/viva/gfx"

	"vivaterm/internal/action"
	"vivaterm/internal/store"
	"vivaterm/locales"
)

func TestMacMenuTerminalEditActions(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg := store.Default()
	cfg.Language = "en"
	cfg.ConfirmClose = store.ConfirmNever
	w, s := openTest(t, cfg, "/bin/sh", "-c",
		"printf 'READY\\r\\nmenu-copy-demo\\r\\n'; while IFS= read -r line; do printf 'got=%s\\r\\n' \"$line\"; done")
	view := w.active()
	if !pumpUntil(t, s, func() bool { return strings.Contains(view.Session.Contents(), "menu-copy-demo") }) {
		t.Fatalf("shell output: %q", view.Session.Contents())
	}
	if !pumpUntil(t, s, func() bool { return terminalFocused(s) }) {
		t.Fatal("terminal did not take focus")
	}
	s.Frame()
	if !w.isTerminalTarget(w.lastFocused) {
		t.Fatalf("lastFocused = %v, want terminal target", w.lastFocused)
	}

	// Copy maps to the terminal selection/clipboard path.
	view.Session.SelectAll()
	s.Driver().SetClipboard("old")
	macMenuItem(t, w, locales.Edit(), locales.Copy()).OnSelect()
	if got := s.Driver().Clipboard(); !strings.Contains(got, "menu-copy-demo") {
		t.Fatalf("Edit Copy clipboard = %q, want terminal selection", got)
	}

	// Paste maps to the existing terminal paste path.
	s.Driver().SetClipboard("pasted\n")
	macMenuItem(t, w, locales.Edit(), locales.Paste()).OnSelect()
	if !pumpUntil(t, s, func() bool { return strings.Contains(view.Session.Contents(), "got=pasted") }) {
		t.Fatalf("Edit Paste output: %q", view.Session.Contents())
	}

	// Select All maps to the terminal select-all path.
	macMenuItem(t, w, locales.Edit(), locales.SelectAll()).OnSelect()
	if got := view.SelectionText(); !strings.Contains(got, "menu-copy-demo") {
		t.Fatalf("Edit Select All selection = %q", got)
	}

	// Undo/Redo/Cut belong to native text fields and are no-ops on a terminal.
	for _, label := range []string{locales.Undo(), locales.Redo(), locales.Cut()} {
		if res := macMenuItem(t, w, locales.Edit(), label).OnSelect(); res != (gfx.EventResult{}) {
			t.Fatalf("Edit %s on terminal returned %+v, want no-op", label, res)
		}
	}
}

func TestMacMenuFileActions(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg := store.Default()
	cfg.Language = "en"
	cfg.ConfirmClose = store.ConfirmNever
	cfg.ConfirmCloseWindow = false
	w, s := openTest(t, cfg)
	closed := 0
	w.CloseWindow = func() { closed++ }

	tabs := len(w.tabs.Tabs)
	macMenuItem(t, w, locales.File(), action.Title(action.TabNew)).OnSelect()
	if err := s.Frame(); err != nil {
		t.Fatal(err)
	}
	if len(w.tabs.Tabs) != tabs+1 {
		t.Fatalf("File New Tab changed tab count to %d, want %d", len(w.tabs.Tabs), tabs+1)
	}

	macMenuItem(t, w, locales.File(), locales.Settings()).OnSelect()
	if err := s.Frame(); err != nil {
		t.Fatal(err)
	}
	if w.prefs == nil || w.settingsTab == nil {
		t.Fatal("File Settings did not open the settings tab")
	}

	macMenuItem(t, w, locales.File(), locales.CloseWindow()).OnSelect()
	if closed != 1 || w.question != nil {
		t.Fatalf("File Close Window = closed %d question %+v, want direct close", closed, w.question)
	}
}

func TestMacMenuFileCloseAndCloseTabConfirm(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg := store.Default()
	cfg.Language = "en"
	cfg.ConfirmClose = store.ConfirmAlways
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

	// File > Close Window goes through requestClose's multi-tab confirmation.
	closeWindow := macMenuItem(t, w, locales.File(), locales.CloseWindow())
	closeWindow.OnSelect()
	if closed != 0 || w.question == nil || w.question.title != locales.ConfirmCloseWindowTitle() {
		t.Fatalf("File Close Window bypassed confirmation: closed=%d question=%+v", closed, w.question)
	}
	w.answer(false)
	s.Frame()
	closeWindow.OnSelect()
	if w.question == nil || w.question.title != locales.ConfirmCloseWindowTitle() {
		t.Fatalf("File Close Window did not ask again: %+v", w.question)
	}
	w.answer(true)
	if closed != 1 || w.question != nil {
		t.Fatalf("confirmed File Close Window: closed=%d question=%+v", closed, w.question)
	}

	// File > Close Tab goes through requestTab and its confirmClose question.
	tabs := len(w.tabs.Tabs)
	closeTab := macMenuItem(t, w, locales.File(), action.Title(action.TabClose))
	closeTab.OnSelect()
	if w.question == nil || w.question.title != locales.ConfirmCloseTabTitle() || len(w.tabs.Tabs) != tabs {
		t.Fatalf("File Close Tab bypassed confirmation: question=%+v tabs=%d", w.question, len(w.tabs.Tabs))
	}
	w.answer(false)
	s.Frame()
	if len(w.tabs.Tabs) != tabs {
		t.Fatal("cancelled File Close Tab closed a tab")
	}
	closeTab.OnSelect()
	if w.question == nil || w.question.title != locales.ConfirmCloseTabTitle() {
		t.Fatalf("File Close Tab did not ask again: %+v", w.question)
	}
	w.answer(true)
	s.Frame()
	if len(w.tabs.Tabs) != tabs-1 {
		t.Fatalf("confirmed File Close Tab left %d tabs, want %d", len(w.tabs.Tabs), tabs-1)
	}
}

func TestMacMenuFileActionsBlockedByModal(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg := store.Default()
	cfg.Language = "en"
	cfg.ConfirmClose = store.ConfirmNever
	cfg.ConfirmCloseWindow = false
	w, s := openTest(t, cfg)
	closed := 0
	w.CloseWindow = func() { closed++ }

	fileItems := func() []string {
		return []string{action.Title(action.TabNew), action.Title(action.TabClose), locales.CloseWindow(), locales.Settings()}
	}
	invokeBlocked := func(name string, tabs int, active int) {
		t.Helper()
		for _, label := range fileItems() {
			if res := macMenuItem(t, w, locales.File(), label).OnSelect(); res != (gfx.EventResult{}) {
				t.Fatalf("%s: File %s returned %+v, want blocked no-op", name, label, res)
			}
		}
		if len(w.tabs.Tabs) != tabs || w.tabs.Active != active {
			t.Fatalf("%s: tabs=%d active=%d, want %d/%d", name, len(w.tabs.Tabs), w.tabs.Active, tabs, active)
		}
		if closed != 0 {
			t.Fatalf("%s: Close Window ran while blocked", name)
		}
	}

	// Modal question.
	tabs, active := len(w.tabs.Tabs), w.tabs.Active
	w.ask(question{title: "modal", body: "body", yes: "ok"})
	invokeBlocked("question", tabs, active)
	if w.question == nil || w.prefs != nil {
		t.Fatalf("question modal changed: question=%v prefs=%v", w.question != nil, w.prefs != nil)
	}
	w.answer(false)
	s.Frame()

	// Rename dialog.
	w.beginRename(0)
	invokeBlocked("rename", tabs, active)
	if w.renaming == nil || w.prefs != nil {
		t.Fatalf("rename dialog changed: renaming=%v prefs=%v", w.renaming != nil, w.prefs != nil)
	}
	w.cancelRename()
	s.Frame()

	// Find prompt.
	w.openFind()
	invokeBlocked("find", tabs, active)
	if w.prompt == nil || w.prefs != nil {
		t.Fatalf("find prompt changed: prompt=%v prefs=%v", w.prompt != nil, w.prefs != nil)
	}
	w.dismiss()
	s.Frame()

	// Command palette.
	w.openPalette()
	invokeBlocked("palette", tabs, active)
	if w.pal == nil || w.prefs != nil {
		t.Fatalf("palette changed: pal=%v prefs=%v", w.pal != nil, w.prefs != nil)
	}
	w.closePalette()
	s.Frame()

	// Settings page with a select popup open.
	w.preferences()
	s.Frame()
	if w.prefs == nil {
		t.Fatal("settings did not open")
	}
	w.prefs.popup = &prefsPopup{kind: "test"}
	tabs, active = len(w.tabs.Tabs), w.tabs.Active
	invokeBlocked("settings popup", tabs, active)
	if w.prefs == nil || w.prefs.popup == nil {
		t.Fatal("settings popup was dismissed by a blocked File menu action")
	}
	w.prefs.popup = nil
	// Settings keybinding recording also blocks File actions.
	w.prefs.recording = "test"
	tabs, active = len(w.tabs.Tabs), w.tabs.Active
	invokeBlocked("settings recording", tabs, active)
	if w.prefs == nil || w.prefs.recording != "test" {
		t.Fatalf("settings recording changed: prefs=%v recording=%q", w.prefs != nil, w.prefs.recording)
	}
	w.prefs.recording = ""

	// A plain settings page has no popup or recording and still allows global
	// File actions, matching shortcutKey's modal rules.
	tabs = len(w.tabs.Tabs)
	macMenuItem(t, w, locales.File(), action.Title(action.TabNew)).OnSelect()
	s.Frame()
	if len(w.tabs.Tabs) != tabs+1 {
		t.Fatalf("File New Tab on plain settings changed tabs to %d, want %d", len(w.tabs.Tabs), tabs+1)
	}
	w.closePreferences()
	s.Frame()
}

func TestMacMenuEditDoesNotActOnTextContexts(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg := store.Default()
	cfg.Language = "en"
	cfg.ConfirmClose = store.ConfirmNever
	w, s := openTest(t, cfg, "/bin/sh", "-c", "printf 'menu-copy-demo\\r\\n'; cat")
	view := w.active()
	if !pumpUntil(t, s, func() bool { return strings.Contains(view.Session.Contents(), "menu-copy-demo") }) {
		t.Fatalf("shell output: %q", view.Session.Contents())
	}
	if !pumpUntil(t, s, func() bool { return terminalFocused(s) }) {
		t.Fatal("terminal did not take focus")
	}
	s.Frame()

	editItems := []string{locales.Undo(), locales.Redo(), locales.Cut(), locales.Copy(), locales.Paste(), locales.SelectAll()}
	invokeEdit := func(context string) {
		t.Helper()
		s.Driver().SetClipboard("sentinel\n")
		for _, label := range editItems {
			if res := macMenuItem(t, w, locales.Edit(), label).OnSelect(); res != (gfx.EventResult{}) {
				t.Fatalf("Edit %s in %s returned %+v, want no-op", label, context, res)
			}
		}
		if got := s.Driver().Clipboard(); got != "sentinel\n" {
			t.Fatalf("Edit menu in %s changed clipboard to %q", context, got)
		}
		if got := w.pendingPasteCount(); got != 0 {
			t.Fatalf("Edit menu in %s started %d paste(s)", context, got)
		}
		if strings.Contains(view.Session.Contents(), "sentinel") {
			t.Fatalf("Edit menu in %s pasted into the terminal", context)
		}
	}
	withContexts := func(phase string) {
		t.Helper()
		w.preferences()
		s.Frame()
		invokeEdit(phase + "/settings")
		if view.SelectionText() != "" && phase == "empty selection" {
			t.Fatalf("Edit Select All in settings selected %q", view.SelectionText())
		}
		w.closePreferences()
		s.Frame()

		w.openFind()
		s.Frame()
		invokeEdit(phase + "/find")
		w.dismiss()
		s.Frame()

		w.beginRename(0)
		s.Frame()
		invokeEdit(phase + "/rename")
		w.cancelRename()
		s.Frame()
	}

	// With an empty selection, even an unguarded Copy/Select All would show.
	if got := view.SelectionText(); got != "" {
		t.Fatalf("initial terminal selection = %q", got)
	}
	withContexts("empty selection")

	// With a non-empty selection, an unguarded Copy/Cut would overwrite the
	// sentinel clipboard.
	view.Session.SelectAll()
	withContexts("selected terminal")
}
