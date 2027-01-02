//go:build linux || darwin

package desktop

import (
	"encoding/json"
	"errors"
	"os"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/vivaui/viva/gfx"

	"vivaterm/internal/action"
	"vivaterm/internal/cli"
	"vivaterm/internal/store"
	"vivaterm/internal/sys"
	"vivaterm/locales"
)

func TestAboutOverlay(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg := store.Default()
	w, s := openTest(t, cfg)
	if !w.dispatch(action.About, false) {
		t.Fatal("about action not handled")
	}
	s.Frame()
	if w.about == nil {
		t.Fatal("about did not open")
	}
	if !s.HasText("vivaterm") || !s.HasText(cli.About().Label()) {
		t.Fatalf("about is missing its version: %q", cli.About().Label())
	}
	if !s.HasText(locales.AboutRuntime()) || !s.HasText(locales.AboutMode()) || !s.HasText("MIT") {
		t.Fatal("about is missing its rows")
	}
	settingsPath, _ := sys.SettingsPath()
	if settingsPath != "" && !s.HasText(settingsPath) {
		t.Fatalf("about did not show the settings path %q", settingsPath)
	}
	if err := s.ClickLabel(locales.ProjectPage()); err != nil {
		t.Fatalf("project button: %v", err)
	}
	s.Frame()
	url, ok := s.Driver().LastOpenedURL()
	if !ok || url != projectPage {
		t.Fatalf("opened url = %q ok=%v", url, ok)
	}
	if err := s.ClickLabel(locales.Close()); err != nil {
		t.Fatal(err)
	}
	s.Frame()
	if w.about != nil {
		t.Fatal("about did not close")
	}
	w.dispatch(action.About, false)
	s.Frame()
	if w.about == nil {
		t.Fatal("about did not reopen")
	}
	if err := s.Keys("esc"); err != nil {
		t.Fatal(err)
	}
	s.Frame()
	if w.about != nil {
		t.Fatal("escape did not close about")
	}
}

func TestFramesReadout(t *testing.T) {
	times := []time.Duration{10 * time.Millisecond, 20 * time.Millisecond, 10 * time.Millisecond}
	got := rate(times)
	if got == nil || got.count != 3 || got.longest != 20*time.Millisecond {
		t.Fatalf("rate = %+v", got)
	}
	if got.lowest < 49 || got.lowest > 51 || got.average < 74 || got.average > 76 {
		t.Fatalf("rates = %+v", got)
	}
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg := store.Default()
	w, s := openTest(t, cfg)
	if !w.dispatch(action.Frames, false) || !w.showFrames {
		t.Fatal("frames did not turn on")
	}
	for i := 0; i < 3; i++ {
		s.Frame()
	}
	if w.meter.count == 0 {
		t.Fatal("meter saw no frames")
	}
	texts := strings.Join(s.Texts(), "\n")
	if !strings.Contains(texts, "fps") || !strings.Contains(texts, "ms") || !strings.Contains(texts, locales.FramesAverage()) {
		t.Fatalf("readout texts:\n%s", texts)
	}
	w.dispatch(action.Frames, false)
	s.Frame()
	if w.showFrames || w.meter.count != 0 {
		t.Fatalf("frames did not turn off: %v count=%d", w.showFrames, w.meter.count)
	}
}

func TestPaletteEnhanced(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg := testProfileSettings()
	cfg.Language = "en"
	w, s := openDefaultProfile(t, cfg)
	if !w.dispatch(action.TabNew, false) {
		t.Fatal("tab new")
	}
	s.Frame()
	if len(w.tabs.Tabs) != 2 {
		t.Fatalf("tabs = %d", len(w.tabs.Tabs))
	}
	if !w.dispatch(action.Palette, false) || w.pal == nil {
		t.Fatal("palette did not open")
	}
	s.Frame()
	commands := w.paletteCommands()
	want := map[string]bool{action.About: false, action.Frames: false, action.GotoAction(1): false, action.GotoAction(2): false, action.ProfileAction(1): false}
	for _, c := range commands {
		if _, ok := want[c.action]; ok {
			want[c.action] = true
		}
		if c.key == "" && c.action == action.TabNew {
			t.Fatal("tab.new has no key shown")
		}
	}
	for id, seen := range want {
		if !seen {
			t.Fatalf("palette missing %q", id)
		}
	}
	// Direct id and fuzzy title filtering.
	if err := s.Type("newtab"); err != nil {
		t.Fatal(err)
	}
	s.Frame()
	matched := w.paletteMatched()
	if len(matched) == 0 || matched[0].action != action.TabNew {
		t.Fatalf("fuzzy matched = %+v query=%q", matched, w.pal.editor.String())
	}
	if err := s.Driver().SelectText(0, 10000); err != nil {
		t.Fatal(err)
	}
	if err := s.Type("tab.new"); err != nil {
		t.Fatal(err)
	}
	s.Frame()
	matched = w.paletteMatched()
	if len(matched) == 0 || matched[0].action != action.TabNew {
		t.Fatalf("id matched = %+v", matched)
	}
	if err := s.Driver().SelectText(0, 10000); err != nil {
		t.Fatal(err)
	}
	if err := s.Type("tab"); err != nil {
		t.Fatal(err)
	}
	s.Frame()
	if len(w.paletteMatched()) < 2 {
		t.Fatalf("expected several matches for tab: %+v", w.paletteMatched())
	}
	if err := s.Keys("down"); err != nil {
		t.Fatal(err)
	}
	s.Frame()
	if w.pal == nil || w.pal.selected != 1 {
		t.Fatalf("down did not move selection: %+v", w.pal)
	}
	if err := s.Keys("up"); err != nil {
		t.Fatal(err)
	}
	s.Frame()
	if w.pal.selected != 0 {
		t.Fatalf("up did not move selection: %d", w.pal.selected)
	}
	if err := s.Keys("enter"); err != nil {
		t.Fatal(err)
	}
	s.Frame()
	if w.pal != nil || len(w.tabs.Tabs) != 3 {
		t.Fatalf("palette run: pal=%v tabs=%d", w.pal != nil, len(w.tabs.Tabs))
	}
	// The built-in frame rate command toggles the readout.
	w.dispatch(action.Palette, false)
	s.Frame()
	if err := s.Type("frame"); err != nil {
		t.Fatal(err)
	}
	s.Frame()
	if err := s.Keys("enter"); err != nil {
		t.Fatal(err)
	}
	s.Frame()
	if !w.showFrames {
		t.Fatal("palette frame command did not toggle frames")
	}
	// Clicking a row runs it too.
	w.dispatch(action.Palette, false)
	s.Frame()
	if err := s.Type("about"); err != nil {
		t.Fatal(err)
	}
	s.Frame()
	item := w.paletteMatched()[0]
	if err := s.ClickLabel(item.title); err != nil {
		t.Fatalf("click palette row: %v", err)
	}
	s.Frame()
	if w.about == nil || w.pal != nil {
		t.Fatalf("palette click: about=%v pal=%v", w.about != nil, w.pal != nil)
	}
}

func TestRenameTab(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg := testProfileSettings()
	w, s := openDefaultProfile(t, cfg)
	tab, _ := w.tabs.Front()
	name := w.tabName(tab)
	if name == "" {
		t.Fatal("tab has no name")
	}
	if err := s.RightClickLabel(name); err != nil {
		t.Fatalf("right click tab %q: %v", name, err)
	}
	s.Frame()
	if w.tabMenu == nil {
		t.Fatal("tab menu did not open")
	}
	if err := s.ClickLabel(locales.Rename()); err != nil {
		t.Fatalf("rename item: %v", err)
	}
	s.Frame()
	if w.renaming == nil {
		t.Fatal("rename dialog did not open")
	}
	if err := s.Type("Build"); err != nil {
		t.Fatal(err)
	}
	s.Frame()
	if err := s.Keys("enter"); err != nil {
		t.Fatal(err)
	}
	s.Frame()
	if tab.Name != "Build" || w.renaming != nil {
		t.Fatalf("name = %q renaming=%v", tab.Name, w.renaming != nil)
	}
	if !s.HasText("Build") {
		t.Fatal("strip did not show the new name")
	}
	// Clearing the name gives the tab back to its profile and terminal.
	s.RightClickLabel("Build")
	s.Frame()
	s.ClickLabel(locales.Rename())
	s.Frame()
	if err := s.Driver().SelectText(0, 100); err != nil {
		t.Fatal(err)
	}
	if err := s.Keys("backspace"); err != nil {
		t.Fatal(err)
	}
	s.Frame()
	if err := s.Keys("enter"); err != nil {
		t.Fatal(err)
	}
	s.Frame()
	if tab.Name != "" {
		t.Fatalf("clearing name left %q", tab.Name)
	}
	// Escape cancels a rename without changing the tab.
	before := tab.Name
	w.beginRename(0)
	s.Frame()
	if err := s.Type("Nope"); err != nil {
		t.Fatal(err)
	}
	if err := s.Keys("esc"); err != nil {
		t.Fatal(err)
	}
	s.Frame()
	if w.renaming != nil || tab.Name != before {
		t.Fatalf("cancel rename: renaming=%v name=%q", w.renaming != nil, tab.Name)
	}
}

func TestTabLabelPriority(t *testing.T) {
	cases := []struct{ name, title, profile, runs, want string }{
		{"Manual", "ShellTitle", "Bash", "bash", "Manual"},
		{"", "/bin/bash", "Bash", "bash", "Bash"},
		{"", "/usr/bin/pwsh.exe", "PowerShell 7", "", "PowerShell 7"},
		{"", "", "Profile", "zsh", "Profile"},
		{"", "", "", "zsh", "zsh"},
		{"", "Editor - file.cs", "Bash", "", "Editor - file.cs"},
	}
	for _, tc := range cases {
		if got := tabLabel(tc.name, tc.title, tc.profile, tc.runs); got != tc.want {
			t.Errorf("tabLabel(%q,%q,%q,%q) = %q, want %q", tc.name, tc.title, tc.profile, tc.runs, got, tc.want)
		}
	}
}

func TestWindowState(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	raw := []byte("{\"main\":{\"x\":120,\"y\":80,\"width\":800,\"height\":500,\"maximized\":true}}")
	if err := sys.WriteWindowState(raw); err != nil {
		t.Fatal(err)
	}
	w, err := OpenAt(store.Default(), []string{"/bin/sh", "-c", "cat"}, "")
	if errors.Is(err, os.ErrNotExist) && os.Getenv("VIVATERM_GHOSTTY_VT") == "" {
		t.Skip(err)
	}
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	cfg := w.Config()
	wantMax := windowMaximizeSupported(runtime.GOOS)
	if cfg.Width != 800 || cfg.Height != 500 || cfg.Maximized != wantMax || cfg.Origin == nil || cfg.Origin.X != 120 || cfg.Origin.Y != 80 {
		t.Fatalf("config geometry = %dx%d max=%v origin=%+v (want max=%v)", cfg.Width, cfg.Height, cfg.Maximized, cfg.Origin, wantMax)
	}
	w.maximizedChanged(false)
	w.frameChanged(gfx.Rect{X: 30, Y: 40, Width: 900, Height: 620})
	w.Close()
	var states windowStates
	data, ok, err := sys.ReadWindowState()
	if err != nil || !ok {
		t.Fatalf("read state: %v ok=%v", err, ok)
	}
	if err := json.Unmarshal(data, &states); err != nil {
		t.Fatal(err)
	}
	got := states["main"]
	if got.X != 30 || got.Y != 40 || got.Width != 900 || got.Height != 620 || got.Maximized {
		t.Fatalf("saved state = %+v", got)
	}
	// A damaged file opens at the default size.
	if err := sys.WriteWindowState([]byte("{")); err != nil {
		t.Fatal(err)
	}
	w2, err := OpenAt(store.Default(), []string{"/bin/sh", "-c", "cat"}, "")
	if err != nil {
		t.Fatal(err)
	}
	defer w2.Close()
	cfg = w2.Config()
	if cfg.Width != 960 || cfg.Height != 600 || cfg.Origin != nil || cfg.Maximized {
		t.Fatalf("damaged state config = %dx%d origin=%+v", cfg.Width, cfg.Height, cfg.Origin)
	}
}
