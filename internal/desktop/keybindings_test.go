//go:build linux || darwin

package desktop

import (
	"testing"

	"vivaterm/internal/action"
	"vivaterm/internal/store"
	"vivaterm/locales"
)

func TestSettingsKeybindings(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg := store.Default()
	w, s := openTest(t, cfg)
	s.ClickLabel(locales.Settings())
	s.Frame()
	clickSetting(t, s, w, locales.Actions())
	if w.prefs.page != pageActions {
		t.Fatalf("page = %q", w.prefs.page)
	}
	// Numbered actions past the third start folded.
	if scrollTo(s, w, action.Title(action.GotoAction(4))) {
		t.Fatal("numbered action not folded")
	}
	w.prefs.offset[w.prefs.page] = 0
	s.Frame()
	clickSetting(t, s, w, locales.ShowNumbered(6))
	if !w.prefs.numbered {
		t.Fatal("numbered not expanded")
	}
	if !scrollTo(s, w, action.Title(action.GotoAction(4))) {
		t.Fatal("numbered action missing after expanding")
	}
	w.prefs.offset[w.prefs.page] = 0
	s.Frame()
	// Filter and record a key, replacing the action's old binding.
	clickSetting(t, s, w, locales.KeySearch())
	if err := s.Driver().SelectText(0, 10000); err != nil {
		t.Fatal(err)
	}
	if err := s.Type("tab.new"); err != nil {
		t.Fatal(err)
	}
	s.Frame()
	if w.prefs.keyFilter != "tab.new" {
		t.Fatalf("filter = %q", w.prefs.keyFilter)
	}
	clickSetting(t, s, w, action.Title(action.TabNew))
	if w.prefs.recording != action.TabNew {
		t.Fatalf("recording = %q", w.prefs.recording)
	}
	if err := s.Keys("ctrl+alt+x"); err != nil {
		t.Fatal(err)
	}
	s.Frame()
	if w.prefs.recording != "" {
		t.Fatal("recording did not stop")
	}
	got := keysOf(w.settings.Keybindings, action.TabNew)
	if len(got) != 1 || !sameChord(got[0], "ctrl+alt+x") {
		t.Fatalf("tab.new keys = %v", got)
	}
	if !w.actionChanged(action.TabNew) {
		t.Fatal("changed action not marked")
	}
	// Only-changed narrows the page.
	clickSetting(t, s, w, locales.OnlyChanged(0))
	if !w.prefs.onlyChanged {
		t.Fatal("only changed not toggled")
	}
	clickSetting(t, s, w, locales.OnlyChanged(0))
	if w.prefs.onlyChanged {
		t.Fatal("only changed not toggled off")
	}
	// Clash two actions on one key.
	setText(t, s, w, locales.KeySearch(), "tab.close")
	clickSetting(t, s, w, action.Title(action.TabClose))
	if err := s.Keys("ctrl+alt+x"); err != nil {
		t.Fatal(err)
	}
	s.Frame()
	if w.keyClashes()["ctrl+alt+x"] != 2 {
		t.Fatalf("clashes = %v", w.keyClashes())
	}
	if !s.HasText(locales.KeysConflict()) {
		t.Fatal("conflict warning not painted")
	}
	// Remove the binding.
	clickSetting(t, s, w, locales.Remove())
	if got := keysOf(w.settings.Keybindings, action.TabClose); len(got) != 0 {
		t.Fatalf("close keys = %v", got)
	}
	// Reset that action restores its default key.
	clickSetting(t, s, w, locales.ResetKey())
	if got := keysOf(w.settings.Keybindings, action.TabClose); len(got) != 1 || !sameChord(got[0], "ctrl+shift+q") {
		t.Fatalf("reset key = %v", got)
	}
	// Restore defaults resets everything.
	setText(t, s, w, locales.KeySearch(), "")
	clickSetting(t, s, w, locales.RestoreDefaults())
	want := store.DefaultKeybindings()
	if len(w.settings.Keybindings) != len(want) {
		t.Fatalf("restore defaults: %d bindings, want %d", len(w.settings.Keybindings), len(want))
	}
	// Save writes the keybindings back.
	clickSetting(t, s, w, locales.Save())
	data, ok, err := sysReadSettingsForTest()
	if err != nil || !ok {
		t.Fatalf("read: %v ok=%v", err, ok)
	}
	saved, err := store.Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	if len(saved.Keybindings) != len(want) {
		t.Fatalf("saved keybindings = %d", len(saved.Keybindings))
	}
}
