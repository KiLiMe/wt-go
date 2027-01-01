//go:build linux || darwin

package desktop

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/headless"

	"vivaterm/internal/action"
	"vivaterm/internal/store"
	"vivaterm/internal/sys"
	"vivaterm/locales"
)

func nodeWithID(s *headless.Session, id gfx.ID) (app.AccessNode, bool) {
	for _, n := range s.Access() {
		if n.ID == id && n.Bounds.Width > 0 && n.Bounds.Height > 0 {
			return n, true
		}
	}
	return app.AccessNode{}, false
}

func clickTabItem(t *testing.T, s *headless.Session, id gfx.ID) {
	t.Helper()
	n, ok := nodeWithID(s, id)
	if !ok {
		t.Fatalf("tab control %v not found", id)
	}
	clickNode(t, s, n)
}

func terminalFocused(s *headless.Session) bool {
	for _, n := range s.Access() {
		if n.Label == "Terminal" && n.Focused {
			return true
		}
	}
	return false
}

func focusedSettingsControls(s *headless.Session) []gfx.ID {
	var out []gfx.ID
	for _, n := range s.Access() {
		if n.Focused && n.Bounds.Y >= stripHeight-1 {
			out = append(out, n.ID)
		}
	}
	return out
}

func sameIDs(a, b []gfx.ID) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// TestTabSwitchRestoresTerminalFocus covers P1-1: switching away from the
// settings tab and back to a terminal must ask Viva for focus again, by click
// and by keyboard.
func TestTabSwitchRestoresTerminalFocus(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg := store.Default()
	cfg.Language = "en"
	w, s := openTest(t, cfg, "/bin/sh", "-c", `while IFS= read -r line; do printf 'got=%s\r\n' "$line"; done`)
	termTab := w.tabs.Tabs[0]
	termItem, _ := w.tabControlIDs(termTab)
	if !pumpUntil(t, s, func() bool { return terminalFocused(s) }) {
		t.Fatal("terminal was not focused after opening")
	}
	// Click path: gear -> terminal tab -> settings tab -> terminal tab.
	if err := s.ClickLabel(locales.Settings()); err != nil {
		t.Fatal(err)
	}
	s.Frame()
	if !w.showingSettings() {
		t.Fatal("gear did not open settings")
	}
	clickTabItem(t, s, termItem)
	if w.showingSettings() {
		t.Fatal("clicking terminal tab did not switch")
	}
	if !pumpUntil(t, s, func() bool { return terminalFocused(s) }) {
		t.Fatal("terminal not focused after clicking its tab")
	}
	if err := s.Type("second"); err != nil {
		t.Fatal(err)
	}
	if err := s.Keys("enter"); err != nil {
		t.Fatal(err)
	}
	if !pumpUntil(t, s, func() bool { return strings.Contains(w.active().Session.Contents(), "got=second") }) {
		t.Fatalf("typing after tab click: %q", w.active().Session.Contents())
	}
	settingsItem, _ := w.tabControlIDs(w.settingsTab)
	clickTabItem(t, s, settingsItem)
	if !w.showingSettings() {
		t.Fatal("clicking settings tab did not switch back")
	}
	clickTabItem(t, s, termItem)
	if w.showingSettings() {
		t.Fatal("second terminal click did not switch")
	}
	if !pumpUntil(t, s, func() bool { return terminalFocused(s) }) {
		t.Fatal("terminal not focused after clicking back again")
	}
	if err := s.Type("third"); err != nil {
		t.Fatal(err)
	}
	if err := s.Keys("enter"); err != nil {
		t.Fatal(err)
	}
	if !pumpUntil(t, s, func() bool { return strings.Contains(w.active().Session.Contents(), "got=third") }) {
		t.Fatalf("typing after second tab click: %q", w.active().Session.Contents())
	}
	// Keyboard path: settings -> Ctrl+Tab -> Ctrl+Shift+Tab -> Ctrl+Tab.
	w.dispatch(action.Settings, false)
	s.Frame()
	if !w.showingSettings() {
		t.Fatal("settings did not reopen")
	}
	if err := s.Keys("ctrl+tab"); err != nil {
		t.Fatal(err)
	}
	s.Frame()
	if w.showingSettings() || !pumpUntil(t, s, func() bool { return terminalFocused(s) }) {
		t.Fatal("ctrl+tab did not focus terminal")
	}
	if err := s.Keys("ctrl+shift+tab"); err != nil {
		t.Fatal(err)
	}
	s.Frame()
	if !w.showingSettings() {
		t.Fatal("ctrl+shift+tab did not switch back to settings")
	}
	if err := s.Keys("ctrl+tab"); err != nil {
		t.Fatal(err)
	}
	s.Frame()
	if w.showingSettings() || !pumpUntil(t, s, func() bool { return terminalFocused(s) }) {
		t.Fatal("terminal not focused after keyboard tab round trip")
	}
	if err := s.Type("fourth"); err != nil {
		t.Fatal(err)
	}
	if err := s.Keys("enter"); err != nil {
		t.Fatal(err)
	}
	if !pumpUntil(t, s, func() bool { return strings.Contains(w.active().Session.Contents(), "got=fourth") }) {
		t.Fatalf("typing after keyboard tab switch: %q", w.active().Session.Contents())
	}
}

// TestSettingsErrorsSurviveSettingsNavigation covers P2-1: entering and
// leaving the settings tab preserves E301 and E209; only a settings restore,
// deletion or save clears a settings.json error.
func TestSettingsErrorsSurviveSettingsNavigation(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg := store.Default()
	cfg.Language = "en"
	w, s := openTest(t, cfg, "/no/such/shell")
	if w.err == nil || !strings.Contains(w.err.Error(), "E301") {
		t.Fatalf("startup shell error = %v", w.err)
	}
	w.dispatch(action.Settings, false)
	s.Frame()
	if w.err == nil || !strings.Contains(w.err.Error(), "E301") {
		t.Fatalf("E301 cleared by opening settings: %v", w.err)
	}
	w.closePreferences()
	s.Frame()
	if w.err == nil || !strings.Contains(w.err.Error(), "E301") {
		t.Fatalf("E301 cleared by closing settings: %v", w.err)
	}
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	w2, s2 := openTest(t, cfg)
	t.Setenv("PATH", t.TempDir())
	w2.err = nil
	w2.openLink("url", "ftp://example.com/nope", "")
	if w2.err == nil || !strings.Contains(w2.err.Error(), "E209") {
		t.Fatalf("link error = %v", w2.err)
	}
	w2.dispatch(action.Settings, false)
	s2.Frame()
	if w2.err == nil || !strings.Contains(w2.err.Error(), "E209") {
		t.Fatalf("E209 cleared by opening settings: %v", w2.err)
	}
	w2.closePreferences()
	s2.Frame()
	if w2.err == nil || !strings.Contains(w2.err.Error(), "E209") {
		t.Fatalf("E209 cleared by closing settings: %v", w2.err)
	}
}

// TestCleanInvalidSettingsCanBeSavedOver covers P1-2's other half: a bad file
// that became a fact while the draft was clean may still be saved over.
func TestCleanInvalidSettingsCanBeSavedOver(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg := store.Default()
	cfg.Language = "en"
	initial, err := store.Marshal(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if err := writeSettingsForTest(initial); err != nil {
		t.Fatal(err)
	}
	w, s := openTest(t, cfg)
	w.settingsData = initial
	w.dispatch(action.Settings, false)
	s.Frame()
	if err := writeSettingsForTest([]byte("{")); err != nil {
		t.Fatal(err)
	}
	w.reload()
	if w.badData == nil || w.err == nil || w.prefs.note == "" {
		t.Fatalf("clean invalid reload: err=%v bad=%q note=%q", w.err, w.badData, w.prefs.note)
	}
	// The bad file is a fact from a clean state; after editing a draft, Save
	// may still replace it.
	s.ClickLabel(locales.Appearance())
	s.Frame()
	clickSetting(t, s, w, locales.FontSize()+" +")
	if err := w.save(); err != nil {
		t.Fatalf("save over clean bad file: %v", err)
	}
	data, _, _ := sys.ReadSettings()
	if _, err := store.Parse(data); err != nil {
		t.Fatalf("saved settings invalid: %q err=%v", data, err)
	}
	if w.badData != nil || w.err != nil {
		t.Fatalf("save left error: bad=%q err=%v", w.badData, w.err)
	}
}

// TestStartupBadSettingsArchivesAndOpensSettings covers P1-2/P2-7's startup
// path through loadStartupSettings/openStartupWindow: archive .bad-*, open the
// settings tab, preserve the error across close/reopen, and save over it.
func TestStartupBadSettingsArchivesAndOpensSettings(t *testing.T) {
	home := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", home)
	path, err := sys.SettingsPath()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := sys.WriteSettings([]byte("{")); err != nil {
		t.Fatal(err)
	}
	w, err := openStartupWindow("", []string{"/bin/sh", "-c", "cat"})
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	if w.prefs == nil || w.settingsTab == nil || !w.showingSettings() {
		t.Fatalf("bad startup file did not open settings tab: prefs=%v tab=%v", w.prefs != nil, w.settingsTab != nil)
	}
	if string(w.badData) != "{" || w.settingsData != nil {
		t.Fatalf("startup bad data: bad=%q data=%q", w.badData, w.settingsData)
	}
	if w.err == nil || !strings.Contains(w.err.Error(), "E201") {
		t.Fatalf("startup error = %v, want E201", w.err)
	}
	if w.prefs.note == "" {
		t.Fatal("startup bad file note is empty")
	}
	archives, err := filepath.Glob(filepath.Join(filepath.Dir(path), "settings.json.bad-*"))
	if err != nil || len(archives) == 0 {
		t.Fatalf("bad file archive missing: %v err=%v", archives, err)
	}
	if data, _ := os.ReadFile(archives[0]); string(data) != "{" {
		t.Fatalf("archive content = %q", data)
	}
	s, err := headless.Open(w.Config(), nil, headless.Options{Scale: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err := s.Frame(); err != nil {
		t.Fatal(err)
	}
	// Closing the settings tab while the file is still bad keeps E201/badData.
	w.closePreferences()
	s.Frame()
	if w.prefs != nil || w.badData == nil || w.err == nil || !strings.Contains(w.err.Error(), "E201") {
		t.Fatalf("close settings lost E201: prefs=%v bad=%q err=%v", w.prefs != nil, w.badData, w.err)
	}
	w.dispatch(action.Settings, false)
	s.Frame()
	clickSetting(t, s, w, locales.Save())
	s.Frame()
	if w.badData != nil || w.err != nil || w.prefs.note != locales.Saved() {
		t.Fatalf("save over startup bad file: bad=%q err=%v note=%q", w.badData, w.err, w.prefs.note)
	}
	data, _, _ := sys.ReadSettings()
	if _, err := store.Parse(data); err != nil {
		t.Fatalf("saved settings invalid: %q err=%v", data, err)
	}
}

// TestSettingsFaultCoexistsWithTransient covers P2-2: the settings.json fault
// is kept apart from E301/E209, survives closing/reopening the settings tab,
// and comes back in the bar and footer when the transient error clears.
func TestSettingsFaultCoexistsWithTransient(t *testing.T) {
	t.Run("E201 with E301", func(t *testing.T) {
		t.Setenv("XDG_CONFIG_HOME", t.TempDir())
		if err := sys.WriteSettings([]byte("{")); err != nil {
			t.Fatal(err)
		}
		w, err := openStartupWindow("", []string{"/no/such/shell"})
		if err != nil {
			t.Fatal(err)
		}
		defer w.Close()
		if string(w.badData) != "{" || w.fileErr == nil || !strings.Contains(w.fileErr.Error(), "E201") {
			t.Fatalf("startup bad file: bad=%q fileErr=%v", w.badData, w.fileErr)
		}
		if w.transientErr == nil || !strings.Contains(w.transientErr.Error(), "E301") {
			t.Fatalf("startup shell fault = %v", w.transientErr)
		}
		if w.err == nil || !strings.Contains(w.err.Error(), "E301") {
			t.Fatalf("bottom bar = %v, want E301", w.err)
		}
		if w.prefs == nil || !strings.Contains(w.prefs.note, "E201") {
			t.Fatalf("settings note = %v, want E201", w.prefs)
		}
		w.closePreferences()
		if w.prefs != nil || w.err == nil || !strings.Contains(w.err.Error(), "E301") {
			t.Fatalf("close settings: prefs=%v err=%v", w.prefs != nil, w.err)
		}
		w.dispatch(action.Settings, false)
		if w.prefs == nil || !strings.Contains(w.prefs.note, "E201") {
			t.Fatalf("reopened settings note = %v, want E201", w.prefs)
		}
		if w.err == nil || !strings.Contains(w.err.Error(), "E301") {
			t.Fatalf("reopen bottom bar = %v, want E301", w.err)
		}
		// Clearing the transient error restores E201 to the bar and note.
		w.setError(nil)
		if w.err == nil || !strings.Contains(w.err.Error(), "E201") {
			t.Fatalf("cleared transient left bar %v, want E201", w.err)
		}
		if w.prefs == nil || !strings.Contains(w.prefs.note, "E201") {
			t.Fatalf("cleared transient left note %v, want E201", w.prefs)
		}
		if err := w.save(); err != nil {
			t.Fatalf("save startup bad file after transient clear: %v", err)
		}
		if w.fileErr != nil || w.err != nil || w.badData != nil {
			t.Fatalf("save left error: file=%v err=%v bad=%q", w.fileErr, w.err, w.badData)
		}
	})

	t.Run("E201 with E209", func(t *testing.T) {
		t.Setenv("XDG_CONFIG_HOME", t.TempDir())
		cfg := store.Default()
		cfg.Language = "en"
		initial, err := store.Marshal(cfg)
		if err != nil {
			t.Fatal(err)
		}
		if err := writeSettingsForTest(initial); err != nil {
			t.Fatal(err)
		}
		w, s := openTest(t, cfg)
		w.settingsData = initial
		w.dispatch(action.Settings, false)
		s.Frame()
		if err := writeSettingsForTest([]byte("{")); err != nil {
			t.Fatal(err)
		}
		w.reload()
		if w.fileErr == nil || w.err == nil || !strings.Contains(w.err.Error(), "E201") || !strings.Contains(w.prefs.note, "E201") {
			t.Fatalf("clean invalid reload: file=%v err=%v note=%q", w.fileErr, w.err, w.prefs.note)
		}
		t.Setenv("PATH", t.TempDir())
		w.openLink("url", "ftp://example.com/nope", "")
		if w.transientErr == nil || !strings.Contains(w.transientErr.Error(), "E209") {
			t.Fatalf("link transient = %v", w.transientErr)
		}
		if w.err == nil || !strings.Contains(w.err.Error(), "E209") || !strings.Contains(w.prefs.note, "E209") {
			t.Fatalf("link error: err=%v note=%q", w.err, w.prefs.note)
		}
		w.setError(nil)
		if w.transientErr != nil {
			t.Fatalf("transient not cleared: %v", w.transientErr)
		}
		if w.err == nil || !strings.Contains(w.err.Error(), "E201") {
			t.Fatalf("cleared E209 left bar %v, want E201", w.err)
		}
		if !strings.Contains(w.prefs.note, "E201") {
			t.Fatalf("cleared E209 left note %q, want E201", w.prefs.note)
		}
		if w.fileErr == nil {
			t.Fatal("settings fault lost after clearing transient")
		}
	})
}

// TestDiscardAdoptsExternalAndAllowsSaveAfterReopen covers P1-3: Discard
// adopting a valid external file must also move w.settingsData, or reopening
// the settings tab compares against stale bytes and refuses every save.
func TestDiscardAdoptsExternalAndAllowsSaveAfterReopen(t *testing.T) {
	home := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", home)
	cfg := store.Default()
	cfg.Language = "en"
	initial, err := store.Marshal(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if err := writeSettingsForTest(initial); err != nil {
		t.Fatal(err)
	}
	w, s := openTest(t, cfg)
	w.settingsData = initial
	w.dispatch(action.Settings, false)
	s.Frame()
	clickSetting(t, s, w, locales.Appearance())
	clickSetting(t, s, w, locales.FontSize()+" +")
	external := cfg.Clone()
	external.TabWidth = "compact"
	external.Font.Size = 19
	extData, err := store.Marshal(external)
	if err != nil {
		t.Fatal(err)
	}
	if err := writeSettingsForTest(extData); err != nil {
		t.Fatal(err)
	}
	w.reload()
	if w.prefs.note != locales.SettingsChangedNote() {
		t.Fatalf("dirty reload note = %q", w.prefs.note)
	}
	clickSetting(t, s, w, locales.Discard())
	s.Frame()
	if !bytes.Equal(w.settingsData, extData) {
		t.Fatalf("discard did not move settingsData: %q want %q", w.settingsData, extData)
	}
	if w.settings.TabWidth != "compact" || w.settings.Font.Size != 19 {
		t.Fatalf("discard did not adopt external: %+v", w.settings)
	}
	// Close and reopen settings; don't discard happened twice with stale bytes.
	w.closePreferences()
	s.Frame()
	if w.prefs != nil {
		t.Fatal("settings did not close")
	}
	w.dispatch(action.Settings, false)
	s.Frame()
	if !bytes.Equal(w.prefs.baseData, extData) {
		t.Fatalf("reopened baseData = %q want %q", w.prefs.baseData, extData)
	}
	clickOption(t, s, w, locales.TabWidth(), locales.AllTheSame())
	clickSetting(t, s, w, locales.Save())
	if w.prefs.note != locales.Saved() {
		t.Fatalf("save after reopen note = %q", w.prefs.note)
	}
	data, _, _ := sys.ReadSettings()
	parsed, err := store.Parse(data)
	if err != nil || parsed.TabWidth != "equal" || parsed.Font.Size != 19 {
		t.Fatalf("saved = %+v err=%v", parsed, err)
	}
}

// TestSettingsDropdownPreventsStackedOverlays covers P1-5: a settings select
// menu and another overlay must never coexist, by key or by direct entry.
func TestSettingsDropdownPreventsStackedOverlays(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg := store.Default()
	cfg.Language = "en"
	w, s := openTest(t, cfg)
	w.dispatch(action.Settings, false)
	s.Frame()
	s.ClickLabel(locales.Appearance())
	s.Frame()
	clickSetting(t, s, w, locales.Theme())
	if w.prefs.popup == nil {
		t.Fatal("theme select did not open")
	}
	if err := s.Keys("ctrl+shift+p"); err != nil {
		t.Fatal(err)
	}
	s.Frame()
	if w.prefs.popup != nil && w.pal != nil {
		t.Fatalf("popup and palette stacked: popup=%+v pal=%v", w.prefs.popup, w.pal != nil)
	}
	if w.pal != nil {
		t.Fatal("shortcut opened palette over an open settings dropdown")
	}
	if err := s.Keys("esc"); err != nil {
		t.Fatal(err)
	}
	s.Frame()
	if w.prefs.popup != nil || w.pal != nil {
		t.Fatalf("escape left overlay: popup=%v pal=%v", w.prefs.popup != nil, w.pal != nil)
	}
	// Any other overlay entry through closeExclusive clears the dropdown.
	clickSetting(t, s, w, locales.Theme())
	if w.prefs.popup == nil {
		t.Fatal("theme select did not reopen")
	}
	w.openPalette()
	s.Frame()
	if w.pal == nil || w.prefs.popup != nil {
		t.Fatalf("openPalette left popup: pal=%v popup=%v", w.pal != nil, w.prefs.popup != nil)
	}
	w.closePalette()
	clickSetting(t, s, w, locales.Theme())
	w.ask(question{title: "q", body: "b", yes: "ok"})
	s.Frame()
	if w.question == nil || w.prefs.popup != nil {
		t.Fatalf("ask left popup: question=%v popup=%v", w.question != nil, w.prefs.popup != nil)
	}
	w.answer(false)
}

// TestSettingsTabMovesFocus covers P2-4: Tab/Shift+Tab are left to Viva's
// focus traversal instead of being swallowed by the settings key handler.
func TestSettingsTabMovesFocus(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg := store.Default()
	cfg.Language = "en"
	w, s := openTest(t, cfg)
	w.dispatch(action.Settings, false)
	s.Frame()
	before := focusedSettingsControls(s)
	if len(before) == 0 {
		// A canvas with no focused control should still give focus on Tab.
		before = nil
	}
	if err := s.Keys("tab"); err != nil {
		t.Fatal(err)
	}
	s.Frame()
	after := focusedSettingsControls(s)
	if len(after) == 0 {
		t.Fatal("Tab moved no focus on the settings page")
	}
	if sameIDs(before, after) {
		t.Fatalf("Tab did not change focus: %v", after)
	}
	if err := s.Keys("tab"); err != nil {
		t.Fatal(err)
	}
	s.Frame()
	next := focusedSettingsControls(s)
	if sameIDs(after, next) {
		t.Fatalf("second Tab did not change focus: %v", next)
	}
	if err := s.Keys("shift+tab"); err != nil {
		t.Fatal(err)
	}
	s.Frame()
	back := focusedSettingsControls(s)
	if sameIDs(next, back) {
		t.Fatalf("Shift+Tab did not change focus: %v", back)
	}
}

// TestPointerTextAppliesToNewTabsOnly covers P2-2: main reads pointerText when
// creating a terminal, not in apply/syncView.
func TestPointerTextAppliesToNewTabsOnly(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg := store.Default()
	cfg.Language = "en"
	cfg.PointerText = false
	w, s := openTest(t, cfg)
	old := w.active()
	if old == nil || old.PointerText {
		t.Fatal("initial view pointer text not false")
	}
	w.settings.PointerText = true
	w.apply(w.settings)
	if old.PointerText {
		t.Fatal("existing view changed its pointerText live")
	}
	if err := w.openTab(w.defaultProfile); err != nil {
		t.Fatal(err)
	}
	s.Frame()
	next := w.active()
	if next == old || !next.PointerText {
		t.Fatalf("new view pointerText = %v", next != nil && next.PointerText)
	}
}

func waitOpenCount(t *testing.T, logPath, want string, count int) {
	t.Helper()
	deadline := time.Now().Add(4 * time.Second)
	for {
		data, _ := os.ReadFile(logPath)
		got := 0
		for _, line := range strings.Split(string(data), "\n") {
			if strings.TrimSpace(line) == want {
				got++
			}
		}
		if got >= count {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("opener saw %q %d times, want %d; log %q", want, got, count, string(data))
		}
		time.Sleep(2 * time.Millisecond)
	}
}

// TestTrailingColonCompilerPathsOpen covers P1-6 through a real terminal
// click: ./main.go:12:3: and main.go:12:3: both open the file without place
// or compiler colon.
func TestTrailingColonCompilerPathsOpen(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	opened := stubOpener(t)
	dir := t.TempDir()
	file := filepath.Join(dir, "main.go")
	if err := os.WriteFile(file, []byte("package main\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg := store.Default()
	cfg.Language = "en"
	cfg.StartDirectory = dir
	cfg.Links = store.Links{Open: true, Program: true, URL: true, Path: true, Hover: true}
	w, s := openTest(t, cfg, "/bin/sh", "-c", `printf './main.go:12:3: undefined: x\r\nmain.go:12:3: error\r\n'; cat`)
	view := w.active()
	if !pumpUntil(t, s, func() bool { return strings.Contains(view.Session.Contents(), "main.go:12:3:") }) {
		t.Fatalf("shell output = %q", view.Session.Contents())
	}
	s.Frame()
	b := view.InnerBounds()
	cw, ch := view.CellSize()
	if err := s.Click(b.X+cw*2, b.Y+ch/2); err != nil {
		t.Fatal(err)
	}
	s.Frame()
	waitOpenCount(t, opened, file, 1)
	if err := s.Click(b.X+cw*2, b.Y+ch+ch/2); err != nil {
		t.Fatal(err)
	}
	s.Frame()
	waitOpenCount(t, opened, file, 2)
}
