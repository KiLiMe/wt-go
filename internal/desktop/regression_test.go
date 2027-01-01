//go:build linux || darwin

package desktop

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/vivaui/viva/gfx"

	"vivaterm/internal/action"
	"vivaterm/internal/layout"
	"vivaterm/internal/profile"
	"vivaterm/internal/store"
	"vivaterm/internal/sys"
	"vivaterm/locales"
)

// TestBadSettingsCanBeSavedOver covers D1: a file that was invalid when the
// window started is the exact bad content seen, so Save may replace it.
func TestBadSettingsCanBeSavedOver(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	bad := []byte("{")
	if err := sys.WriteSettings(bad); err != nil {
		t.Fatal(err)
	}
	cfg := store.Default()
	cfg.Language = "en"
	w, s := openTest(t, cfg)
	w.badData = bad
	w.settingsData = nil
	if !w.dispatch(action.Settings, false) {
		t.Fatal("settings action")
	}
	s.Frame()
	clickOption(t, s, w, locales.TabWidth(), locales.AllTheSame())
	clickSetting(t, s, w, locales.Save())
	data, ok, err := sys.ReadSettings()
	if err != nil || !ok {
		t.Fatalf("read: %v ok=%v", err, ok)
	}
	parsed, err := store.Parse(data)
	if err != nil || parsed.TabWidth != "equal" {
		t.Fatalf("bad file not replaced: %q err=%v", data, err)
	}
	if w.badData != nil || w.err != nil {
		t.Fatalf("bad data still remembered: bad=%q err=%v", w.badData, w.err)
	}
	// Changing the bad content to some other bad content is an external edit.
	if err := sys.WriteSettings([]byte("{\"font\"")); err != nil {
		t.Fatal(err)
	}
	clickOption(t, s, w, locales.TabWidth(), locales.AsWideAsName())
	clickSetting(t, s, w, locales.Save())
	if w.prefs.note != locales.SettingsChangedNote() {
		t.Fatalf("other bad content note = %q", w.prefs.note)
	}
	data, _, _ = sys.ReadSettings()
	if string(data) != "{\"font\"" {
		t.Fatalf("other bad content overwritten: %q", data)
	}
}

func TestSettingsTabLifecycleAndShortcuts(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg := store.Default()
	cfg.Language = "en"
	w, s := openTest(t, cfg)
	if err := s.ClickLabel(locales.Settings()); err != nil {
		t.Fatal(err)
	}
	s.Frame()
	if w.settingsTab == nil || w.prefs == nil || !w.showingSettings() || len(w.tabs.Tabs) != 2 {
		t.Fatalf("settings tab not open: tabs=%d prefs=%v", len(w.tabs.Tabs), w.prefs != nil)
	}
	if got := w.tabName(w.settingsTab); got != locales.Settings() {
		t.Fatalf("settings tab name = %q", got)
	}
	s.ClickLabel(locales.Appearance())
	s.Frame()
	clickSetting(t, s, w, locales.FontSize()+" +")
	page := w.prefs.page
	size := w.settings.Font.Size
	prefs := w.prefs
	// Switching to the terminal tab keeps the draft and the page.
	w.dispatch(action.TabNext, false)
	s.Frame()
	if w.showingSettings() || w.prefs != prefs || w.prefs.page != page || w.settings.Font.Size != size {
		t.Fatalf("switching away lost draft: showing=%v page=%q size=%v", w.showingSettings(), w.prefs.page, w.settings.Font.Size)
	}
	// settings.open from the palette only switches back, without rebuilding.
	w.dispatch(action.Palette, false)
	s.Frame()
	if w.pal == nil {
		t.Fatal("palette did not open")
	}
	if err := s.Type("settings.open"); err != nil {
		t.Fatal(err)
	}
	s.Frame()
	if err := s.Keys("enter"); err != nil {
		t.Fatal(err)
	}
	s.Frame()
	if !w.showingSettings() || w.prefs != prefs || w.prefs.page != page || w.settings.Font.Size != size {
		t.Fatalf("settings.open rebuilt draft: showing=%v same=%v page=%q size=%v", w.showingSettings(), w.prefs == prefs, w.prefs.page, w.settings.Font.Size)
	}
	// Global shortcuts stay live while a settings text field has focus.
	clickSetting(t, s, w, locales.General())
	clickSetting(t, s, w, locales.StartDirectory())
	if err := s.Keys("ctrl+shift+p"); err != nil {
		t.Fatal(err)
	}
	s.Frame()
	if w.pal == nil {
		t.Fatal("palette shortcut died while settings text field was focused")
	}
	if err := s.Keys("esc"); err != nil {
		t.Fatal(err)
	}
	s.Frame()
	// Closing the dirty settings tab asks first.
	idx := w.tabs.Index(w.settingsTab)
	w.requestTab(idx)
	if w.question == nil || w.question.title != locales.ConfirmCloseSettingsTitle() {
		t.Fatalf("dirty close question = %+v", w.question)
	}
	w.answer(false)
	s.Frame()
	if w.settingsTab == nil || !w.prefsDirty() {
		t.Fatal("cancelled close lost the settings draft")
	}
	w.requestTab(idx)
	w.answer(true)
	s.Frame()
	if w.settingsTab != nil || w.prefs != nil || w.settings.Font.Size != cfg.Font.Size {
		t.Fatalf("confirmed close did not roll back: prefs=%v size=%v", w.prefs != nil, w.settings.Font.Size)
	}
	// Closing the window with a dirty draft asks about the settings first.
	w.dispatch(action.Settings, false)
	s.Frame()
	s.ClickLabel(locales.Appearance())
	s.Frame()
	clickSetting(t, s, w, locales.FontSize()+" +")
	allowed := false
	w.requestClose(func() { allowed = true })
	if w.question == nil || w.question.title != locales.ConfirmCloseSettingsTitle() {
		t.Fatalf("window close dirty question = %+v", w.question)
	}
	w.answer(false)
	if allowed || !w.prefsDirty() {
		t.Fatalf("cancelled window close allowed=%v dirty=%v", allowed, w.prefsDirty())
	}
	w.requestClose(func() { allowed = true })
	w.answer(true)
	if !allowed || w.prefsDirty() {
		t.Fatalf("confirmed window close allowed=%v dirty=%v", allowed, w.prefsDirty())
	}
}

func TestActionsWithNoTabs(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg := store.Default()
	cfg.Language = "en"
	w, s := openTest(t, cfg)
	w.closeTab(0)
	s.Frame()
	if len(w.tabs.Tabs) != 0 {
		t.Fatalf("tabs = %d", len(w.tabs.Tabs))
	}
	if w.dispatch(action.Find, false) {
		t.Fatal("find should need a tab")
	}
	if !w.dispatch(action.Palette, false) || w.pal == nil {
		t.Fatal("palette action failed with no tabs")
	}
	s.Frame()
	w.closePalette()
	if !w.dispatch(action.About, false) || w.about == nil {
		t.Fatal("about action failed with no tabs")
	}
	w.closeAbout()
	if !w.dispatch(action.Settings, false) || w.prefs == nil || w.settingsTab == nil {
		t.Fatal("settings action failed with no tabs")
	}
	s.Frame()
}

func TestSettingsSearchMatchesKeysAndPages(t *testing.T) {
	cfg := store.Default()
	cfg.Language = "en"
	w := &Window{settings: cfg}
	_ = w
	cases := []struct {
		query, key string
		page       string
	}{
		{"font.weight", "font.weight", pageAppearance},
		{"gpuAcceleration", "gpuAcceleration", pageAppearance},
		{"gpu", "gpuAcceleration", pageAppearance},
		{"加速", "gpuAcceleration", pageAppearance},
		{"startDirectory", "startDirectory", pageGeneral},
		{"cursorBlink", "cursorBlink", pageAppearance},
		{"profile.args", "profile.args", pageProfiles},
		{"profile.icon", "profile.icon", pageProfiles},
		{"appearance", "", pageAppearance},
		{"外观", "", pageAppearance},
		{"general", "", pageGeneral},
		{"profile.icon", "profile.icon", pageProfiles},
	}
	for _, tc := range cases {
		hits := searchSettingsIndex(tc.query)
		found := false
		for _, h := range hits {
			if tc.key != "" && h.key == tc.key && (tc.page == "" || h.page == tc.page) {
				found = true
				break
			}
			if tc.key == "" && tc.page != "" && h.page == tc.page {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("search %q found no hit for key=%q page=%q: %+v", tc.query, tc.key, tc.page, hits)
		}
	}
	// A field label finds its own setting too.
	hits := searchSettingsIndex(locales.FontWeight())
	if len(hits) == 0 || hits[0].key != "font.weight" {
		t.Fatalf("font weight label search = %+v", hits)
	}
}

func TestSettingsSearchNarrowAndRevealOffset(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg := store.Default()
	cfg.Language = "en"
	w, s := openTest(t, cfg)
	w.dispatch(action.Settings, false)
	s.Frame()
	if err := s.Resize(360, 300); err != nil {
		t.Fatal(err)
	}
	s.Frame()
	clickSetting(t, s, w, locales.SearchSettings())
	if err := s.Type("font.weight"); err != nil {
		t.Fatal(err)
	}
	s.Frame()
	n, ok := settingNode(s, locales.FontWeight())
	if !ok {
		t.Fatal("narrow settings search rendered no hit list")
	}
	clickNode(t, s, n)
	s.Frame()
	if w.prefs.page != pageAppearance || w.prefs.revealKey != "font.weight" || w.prefs.search != "" {
		t.Fatalf("narrow hit reveal: page=%q key=%q search=%q", w.prefs.page, w.prefs.revealKey, w.prefs.search)
	}
	// A revealed row lands at the top margin of the body, not a whole body
	// height lower from subtracting body.Y twice. A fresh window keeps the
	// layout stable for the coordinate check.
	w2, s2 := openTest(t, cfg)
	w2.dispatch(action.Settings, false)
	s2.Frame()
	if err := s2.Resize(800, 300); err != nil {
		t.Fatal(err)
	}
	s2.Frame()
	s2.Frame()
	w2.revealSetting(pageInteraction, "clipboardRead")
	s2.Frame()
	body := w2.prefs.bodyRect
	row, ok := settingNode(s2, locales.ClipboardRead())
	if !ok {
		t.Fatal("clipboard read row not drawn after reveal")
	}
	if row.Bounds.Y < body.Y-1 || row.Bounds.Y+row.Bounds.Height > body.Y+body.Height+2 {
		t.Fatalf("revealed row outside body: row=%+v body=%+v", row.Bounds, body)
	}
	if row.Bounds.Y > body.Y+135 {
		t.Fatalf("revealed row at %v, want near body top %v", row.Bounds.Y, body.Y)
	}
	// Profile args and icon reveal keys match the page's row keys.
	w2.revealSetting(pageProfiles, "profile.icon")
	s2.Frame()
	if w2.prefs.page != pageProfiles || w2.prefs.revealKey != "profile.icon" {
		t.Fatalf("profile icon reveal: page=%q key=%q", w2.prefs.page, w2.prefs.revealKey)
	}
}

func collectRunning(t *testing.T, w *Window, tabIdx int, want string) tabActivity {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		var act tabActivity
		if tabIdx >= 0 && tabIdx < len(w.tabs.Tabs) {
			act = w.activity(w.tabs.Tabs[tabIdx], w.processList())
		}
		for _, name := range act.programs {
			if strings.Contains(name, want) {
				return act
			}
		}
		if time.Now().After(deadline) {
			t.Fatalf("timeout waiting for %q in tab activity: %+v", want, act)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func TestCloseOthersConfirmsOnceAndNamesPrograms(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg := store.Default()
	cfg.Language = "en"
	cfg.ConfirmClose = store.ConfirmRunning
	cfg.CloseOnLastTab = false
	w, s := openTest(t, cfg, "/bin/sh", "-c", "sleep 30; cat")
	busyTab, _ := w.tabs.Front()
	collectRunning(t, w, w.tabs.Index(busyTab), "sleep")
	if err := w.openTabIn(profile.Profile{Name: "Idle", Command: "/bin/sh", Args: []string{"-c", "cat"}}, ""); err != nil {
		t.Fatal(err)
	}
	s.Frame()
	idleTab, _ := w.tabs.Front()
	idleIdx := w.tabs.Index(idleTab)
	// Open the tab context menu and choose Close Other Tabs through the UI.
	if err := s.RightClickLabel(w.tabName(idleTab)); err != nil {
		t.Fatalf("right click idle tab: %v", err)
	}
	s.Frame()
	if w.tabMenu == nil {
		t.Fatal("tab menu did not open")
	}
	if err := s.ClickLabel(locales.CloseOtherTabs()); err != nil {
		t.Fatalf("click close other tabs: %v", err)
	}
	s.Frame()
	if w.question == nil || w.question.title != locales.ConfirmCloseOthersTitle() {
		t.Fatalf("close others question = %+v", w.question)
	}
	if !strings.Contains(w.question.body, "sleep") {
		t.Fatalf("close others body = %q, want the running program named", w.question.body)
	}
	w.answer(false)
	s.Frame()
	if len(w.tabs.Tabs) != 2 {
		t.Fatal("cancelled close others still closed tabs")
	}
	w.requestCloseOtherTabs(idleIdx)
	w.answer(true)
	s.Frame()
	if len(w.tabs.Tabs) != 1 || w.tabs.Tabs[0] != idleTab {
		t.Fatalf("close others left tabs %d", len(w.tabs.Tabs))
	}
	// requestTab uses the same close text, not the profile name.
	if err := w.openTabIn(profile.Profile{Name: "Runner", Command: "/bin/sh", Args: []string{"-c", "sleep 30; cat"}}, ""); err != nil {
		t.Fatal(err)
	}
	s.Frame()
	runner, _ := w.tabs.Front()
	collectRunning(t, w, w.tabs.Index(runner), "sleep")
	w.requestTab(w.tabs.Index(runner))
	if w.question == nil || w.question.title != locales.ConfirmCloseTabTitle() {
		t.Fatalf("close tab question = %+v", w.question)
	}
	if !strings.Contains(w.question.body, "sleep") {
		t.Fatalf("close tab body = %q, want running program", w.question.body)
	}
	w.answer(false)
}

func TestCloseTextKinds(t *testing.T) {
	w := &Window{settings: store.Default()}
	busy := tabActivity{act: sys.Busy, programs: []string{"make"}}
	unknown := tabActivity{act: sys.Unknown}
	idle := tabActivity{}
	if got := w.closeText(busy, closeTabTexts); got != locales.CloseRunning("make") {
		t.Fatalf("running = %q", got)
	}
	if got := w.closeText(unknown, closeTabTexts); got != locales.TabUnsureText() {
		t.Fatalf("unknown = %q", got)
	}
	if got := w.closeText(idle, closeTabTexts); got != locales.TabRunningText() {
		t.Fatalf("idle = %q", got)
	}
	if got := w.closeText(unknown, closeOthersTexts); got != locales.OthersUnsureText() {
		t.Fatalf("unsure others = %q", got)
	}
	if got := w.closeText(idle, closeOthersTexts); got != locales.OthersRunningText() {
		t.Fatalf("running others = %q", got)
	}
	w.settings.ConfirmClose = store.ConfirmAlways
	if got := w.closeText(idle, closeTabTexts); got != locales.TabAlwaysText() {
		t.Fatalf("always tab = %q", got)
	}
	if got := w.closeText(idle, closeOthersTexts); got != locales.OthersAlwaysText() {
		t.Fatalf("always others = %q", got)
	}
}

func TestTabMenuKeyboardAndSingleTabDisabled(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg := store.Default()
	cfg.Language = "en"
	cfg.CloseOnLastTab = false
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
		case locales.CloseOtherTabs():
			if !it.disabled {
				t.Fatal("close other tabs enabled with one tab")
			}
		case locales.CloseTab():
			closeItem = i
		}
	}
	if dup < 0 || closeItem < 0 {
		t.Fatalf("menu items = %+v", items)
	}
	// Up/down skip the separator and disabled items.
	w.tabMenuKey(gfx.KeyEvent{Key: gfx.KeyDown})
	if w.tabMenu.selected != dup {
		t.Fatalf("down selected %d, want %d", w.tabMenu.selected, dup)
	}
	w.tabMenuKey(gfx.KeyEvent{Key: gfx.KeyDown})
	if w.tabMenu.selected != closeItem {
		t.Fatalf("second down selected %d, want %d (disabled close others skipped)", w.tabMenu.selected, closeItem)
	}
	w.tabMenuKey(gfx.KeyEvent{Key: gfx.KeyUp})
	if w.tabMenu.selected != dup {
		t.Fatalf("up selected %d, want %d", w.tabMenu.selected, dup)
	}
	// First-letter navigation finds Rename.
	w.tabMenuKey(gfx.KeyEvent{Text: "r"})
	if w.tabMenu.selected != 0 || items[0].label != locales.Rename() {
		t.Fatalf("letter r selected %d (%q)", w.tabMenu.selected, items[w.tabMenu.selected].label)
	}
	// Enter runs the selected item: Rename opens the rename dialog.
	w.key(gfx.KeyEvent{Key: gfx.KeyEnter})
	s.Frame()
	if w.renaming == nil || w.tabMenu != nil {
		t.Fatalf("enter on rename: renaming=%v menu=%v", w.renaming != nil, w.tabMenu != nil)
	}
	w.cancelRename()
	w.openTabMenu(0, 10, 50)
	w.tabMenuKey(gfx.KeyEvent{Text: "c"})
	if w.tabMenu.selected != closeItem {
		t.Fatalf("letter c selected %d, want close %d", w.tabMenu.selected, closeItem)
	}
	w.key(gfx.KeyEvent{Key: gfx.KeyEscape})
	if w.tabMenu != nil {
		t.Fatal("escape did not close the tab menu")
	}
	// The same navigation works through the headless key driver.
	w.openTabMenu(0, 10, 50)
	s.Frame()
	if err := s.Keys("down"); err != nil {
		t.Fatal(err)
	}
	s.Frame()
	if w.tabMenu == nil || w.tabMenu.selected != dup {
		t.Fatalf("headless down: menu=%+v", w.tabMenu)
	}
	if err := s.Keys("esc"); err != nil {
		t.Fatal(err)
	}
	s.Frame()
	if w.tabMenu != nil {
		t.Fatal("headless escape did not close the tab menu")
	}
}

func TestShortcutNormalization(t *testing.T) {
	w := &Window{settings: store.Default()}
	w.settings.Keybindings = []store.Keybinding{{Key: "shift+alt+right", Action: action.PaneSplitRight}}
	if w.actionChanged(action.PaneSplitRight) {
		t.Fatal("shift+alt+right marked changed against default alt+shift+right")
	}
	w.settings.Keybindings = append(w.settings.Keybindings, store.Keybinding{Key: "alt+shift+right", Action: action.TabNew})
	if got := w.keyClashes()[normalizeChord("alt+shift+right")]; got != 2 {
		t.Fatalf("normalized clash count = %d, map %v", got, w.keyClashes())
	}
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg := store.Default()
	cfg.Language = "en"
	cfg.Keybindings = []store.Keybinding{
		{Key: "shift+alt+right", Action: action.PaneSplitRight},
		{Key: "alt+shift+right", Action: action.TabNew},
	}
	h, s := openTest(t, cfg)
	h.dispatch(action.Settings, false)
	s.Frame()
	clickSetting(t, s, h, locales.Actions())
	s.Frame()
	if !s.HasText(locales.KeysConflict()) {
		t.Fatal("normalized conflict not painted")
	}
}

func TestDiscardResetsProfileSelectionAndColour(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg := testProfileSettings()
	cfg.Language = "en"
	w, s := openDefaultProfile(t, cfg)
	tab, _ := w.tabs.Front()
	w.dispatch(action.Settings, false)
	s.Frame()
	clickSetting(t, s, w, locales.Profiles())
	setText(t, s, w, locales.IconColor(), "")
	if w.settings.Profiles[0].Color != "" || tab.Color != "" {
		t.Fatalf("cleared colour: profile=%q tab=%q", w.settings.Profiles[0].Color, tab.Color)
	}
	clickSetting(t, s, w, locales.AddProfile())
	if w.prefs.editingID == "sh" {
		t.Fatal("add did not select the new profile")
	}
	clickSetting(t, s, w, locales.Discard())
	s.Frame()
	if w.prefs.editingID != "sh" {
		t.Fatalf("discard kept stale editing id %q", w.prefs.editingID)
	}
	if tab.Color != "#b0b0b0" {
		t.Fatalf("discard did not restore tab colour: %q", tab.Color)
	}
}

func TestDuplicateAndSplitInheritPaneDirectory(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg := store.Default()
	cfg.Language = "en"
	dir := t.TempDir()
	script := fmt.Sprintf("printf '\\033]7;file://%s\\a'; cat", filepath.ToSlash(dir))
	w, s := openTest(t, cfg, "/bin/sh", "-c", script)
	if !pumpUntil(t, s, func() bool { return w.active() != nil && w.active().Directory() == dir }) {
		t.Fatalf("shell did not report %q, got %q", dir, w.active().Directory())
	}
	other := t.TempDir()
	w.settings.StartDirectory = other
	w.duplicateTab(0)
	s.Frame()
	dup := w.active()
	if dup == nil || dup.StartDir != dir {
		t.Fatalf("duplicate StartDir = %q, want %q", func() string {
			if dup == nil {
				return "<nil>"
			}
			return dup.StartDir
		}(), dir)
	}
	// Split the original tab, whose focused pane reported dir; the settings'
	// start directory must not override the focused pane's cwd.
	w.tabs.Active = 0
	s.Frame()
	if err := w.split(layout.SideBySide); err != nil {
		t.Fatal(err)
	}
	s.Frame()
	split := w.active()
	if split == nil || split.StartDir != dir {
		t.Fatalf("split StartDir = %q, want %q", func() string {
			if split == nil {
				return "<nil>"
			}
			return split.StartDir
		}(), dir)
	}
}

func TestAboutUsesVivaLabelAndExitTitleShowsCode(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg := store.Default()
	cfg.Language = "en"
	cfg.ConfirmClose = store.ConfirmNever
	w, s := openTest(t, cfg, "/bin/sh", "-c", "exit 7")
	tab, _ := w.tabs.Front()
	if !pumpUntil(t, s, func() bool {
		v := w.active()
		if v == nil || !v.Session.Ended() {
			return false
		}
		_, ok := v.Session.ExitCode()
		return ok
	}) {
		t.Fatal("shell did not end with an exit code")
	}
	if code, ok := w.active().Session.ExitCode(); !ok || code != 7 {
		t.Fatalf("exit code = %d ok=%v", code, ok)
	}
	want := " - " + locales.TabExited() + " (7)"
	if got := w.tabName(tab); !strings.HasSuffix(got, want) {
		t.Fatalf("tab name = %q, want suffix %q", got, want)
	}
	w.openAbout()
	s.Frame()
	var labels []string
	for _, line := range aboutLines(w.about) {
		labels = append(labels, line.label)
	}
	if !strings.Contains(strings.Join(labels, "\n"), locales.AboutViva()) {
		t.Fatalf("about labels = %v, want %q", labels, locales.AboutViva())
	}
	if strings.Contains(strings.Join(labels, "\n"), locales.AboutMygo()) {
		t.Fatalf("about still labels the framework mygo: %v", labels)
	}
}

func TestWindowCloseDraftProtectionAndDiscardCache(t *testing.T) {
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
	// Discard must clear the scheme caches populated by copying a scheme.
	s.ClickLabel(locales.Appearance())
	s.Frame()
	clickSetting(t, s, w, locales.SchemeCopy())
	if len(w.settings.Schemes) != 1 {
		t.Fatalf("scheme copy = %+v", w.settings.Schemes)
	}
	s.Frame()
	custom := w.settings.Schemes[0].Name
	if !containsString(w.schemeList(), custom) {
		t.Fatalf("scheme list missing copy: %v", w.schemeList())
	}
	clickSetting(t, s, w, locales.Discard())
	s.Frame()
	if containsString(w.schemeList(), custom) {
		t.Fatalf("discard kept stale scheme cache: %v", w.schemeList())
	}
	// A clean external reload picks up a new scheme and clears the cache.
	external := cfg.Clone()
	external.Schemes = append(external.Schemes, store.Scheme{Name: "External"})
	data, err := store.Marshal(external)
	if err != nil {
		t.Fatal(err)
	}
	_ = writeSettingsForTest(data)
	w.reload()
	s.Frame()
	if !containsString(w.schemeList(), "External") {
		t.Fatalf("reload kept stale scheme cache: %v", w.schemeList())
	}
	// Watch reload cleanup: an invalid file under a dirty draft is an
	// external edit (not badData), so Save must refuse and keep the bytes;
	// a valid restore or deletion clears the conflict note and keeps the
	// draft.
	clickSetting(t, s, w, locales.FontSize()+" +")
	draftSize := w.settings.Font.Size
	baseData := append([]byte(nil), w.prefs.baseData...)
	if err := writeSettingsForTest([]byte("{")); err != nil {
		t.Fatal(err)
	}
	w.reload()
	if w.err != nil || w.badData != nil || w.prefs.note != locales.SettingsChangedNote() {
		t.Fatalf("dirty invalid reload: err=%v bad=%q note=%q", w.err, w.badData, w.prefs.note)
	}
	if err := w.save(); err == nil {
		t.Fatal("dirty draft saved over invalid external file")
	}
	data, _, _ = sys.ReadSettings()
	if string(data) != "{" {
		t.Fatalf("invalid external file overwritten: %q", data)
	}
	if w.prefs.note != locales.SettingsChangedNote() {
		t.Fatalf("refused save note = %q", w.prefs.note)
	}
	if err := writeSettingsForTest(baseData); err != nil {
		t.Fatal(err)
	}
	w.reload()
	if w.err != nil || w.badData != nil || w.prefs.note != "" {
		t.Fatalf("valid restore kept error: err=%v bad=%q note=%q", w.err, w.badData, w.prefs.note)
	}
	if w.settings.Font.Size != draftSize {
		t.Fatal("valid restore overwrote the dirty draft")
	}
	if err := writeSettingsForTest([]byte("{")); err != nil {
		t.Fatal(err)
	}
	w.reload()
	if err := sys.RemoveSettings(); err != nil {
		t.Fatal(err)
	}
	w.reload()
	if w.err != nil || w.badData != nil || w.prefs.note != "" {
		t.Fatalf("deleted file kept error: err=%v bad=%q note=%q", w.err, w.badData, w.prefs.note)
	}
	if w.settings.Font.Size != draftSize {
		t.Fatal("deleted file changed the dirty draft")
	}
	// A changed valid file while the draft is dirty is noted visibly.
	changed := cfg.Clone()
	changed.TabWidth = "compact"
	data, _ = store.Marshal(changed)
	_ = writeSettingsForTest(data)
	w.reload()
	if w.prefs.note != locales.SettingsChangedNote() {
		t.Fatalf("dirty reload note = %q", w.prefs.note)
	}
}

func containsString(list []string, want string) bool {
	for _, v := range list {
		if v == want {
			return true
		}
	}
	return false
}

func TestStartupReadErrorFallsBackToDefaults(t *testing.T) {
	blocker := filepath.Join(t.TempDir(), "not-a-dir")
	if err := os.WriteFile(blocker, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("XDG_CONFIG_HOME", blocker)
	settings, data, bad, err := loadStartupSettings()
	if err == nil {
		t.Fatal("config read error was swallowed")
	}
	if data != nil || bad != nil {
		t.Fatalf("read error data=%q bad=%q", data, bad)
	}
	if settings.Theme != store.Default().Theme || settings.Font.Size != store.Default().Font.Size {
		t.Fatalf("read error did not keep defaults: %+v", settings)
	}
}

func TestStartupShellFailureKeepsWindow(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg := store.Default()
	cfg.Language = "en"
	w, s := openTest(t, cfg, "/no/such/shell")
	if len(w.tabs.Tabs) != 0 {
		t.Fatalf("tabs = %d, want empty window", len(w.tabs.Tabs))
	}
	if w.err == nil || !strings.Contains(w.err.Error(), "E301") {
		t.Fatalf("startup failure err = %v, want E301", w.err)
	}
	if !s.HasText(locales.NewTab()) {
		t.Fatal("empty window has no New Tab action")
	}
	if !s.HasText("E301") {
		t.Fatal("window notice does not show the fault")
	}
}

func TestProfileIconClearingKeepsPreset(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg := testProfileSettings()
	cfg.Language = "en"
	w, s := openDefaultProfile(t, cfg)
	w.dispatch(action.Settings, false)
	s.Frame()
	clickSetting(t, s, w, locales.Profiles())
	var preset profile.Preset
	for _, p := range profile.Presets() {
		if p.Key == "bash:gnu" {
			preset = p
		}
	}
	clickSetting(t, s, w, preset.Shape+" · "+preset.Name)
	if got := w.settings.Profiles[0].Icon; got != preset.Key {
		t.Fatalf("preset icon = %q", got)
	}
	setText(t, s, w, locales.IconGlyph(), "★")
	if got := w.settings.Profiles[0].Icon; got != "★" {
		t.Fatalf("glyph icon = %q", got)
	}
	setText(t, s, w, locales.IconGlyph(), "")
	if got := w.settings.Profiles[0].Icon; got != preset.Key {
		t.Fatalf("clearing glyph icon = %q, want previous preset %q", got, preset.Key)
	}
	clickSetting(t, s, w, locales.IconAuto())
	setText(t, s, w, locales.IconGlyph(), "★")
	setText(t, s, w, locales.IconGlyph(), "")
	if got := w.settings.Profiles[0].Icon; got != "" {
		t.Fatalf("clearing glyph without shape = %q, want automatic", got)
	}
}
