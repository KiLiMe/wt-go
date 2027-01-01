//go:build linux || darwin

package desktop

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vivaui/viva/gfx"

	"vivaterm/internal/store"
	"vivaterm/internal/sys"
	"vivaterm/locales"
)

func TestSettingsAdvanced(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg := store.Default()
	cfg.Profiles = nil
	w, s := openDefaultProfile(t, cfg)
	s.ClickLabel(locales.Settings())
	s.Frame()
	clickSetting(t, s, w, locales.Advanced())
	if w.prefs.page != pageAdvanced {
		t.Fatalf("page = %q", w.prefs.page)
	}
	// Open settings.json from the footer writes it when absent and opens it.
	if err := s.ClickLabel(locales.OpenSettingsFile()); err != nil {
		t.Fatal(err)
	}
	s.Frame()
	path, err := sys.SettingsPath()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(path, os.Getenv("XDG_CONFIG_HOME")) {
		t.Fatalf("settings path = %q", path)
	}
	if got, ok := s.Driver().LastOpenedPath(); !ok || got != path {
		t.Fatalf("opened path = %q ok=%v, want %q", got, ok, path)
	}
	// Re-probe the machine: the question is asked, then profiles are rewritten.
	clickSetting(t, s, w, locales.Probe())
	if w.question == nil {
		t.Fatal("probe confirmation missing")
	}
	if err := s.ClickLabel(locales.Probe()); err != nil {
		t.Fatalf("probe yes: %v", err)
	}
	s.Frame()
	if w.question != nil {
		t.Fatal("probe confirmation not dismissed")
	}
	if len(w.settings.Profiles) == 0 {
		t.Fatal("probe found no profiles")
	}
	if w.prefs.note != locales.ProbedNote() && w.prefs.note != locales.ProbeSameNote() {
		t.Fatalf("probe note = %q", w.prefs.note)
	}
	data, ok, err := sys.ReadSettings()
	if err != nil || !ok {
		t.Fatalf("read settings: %v ok=%v", err, ok)
	}
	saved, err := store.Parse(data)
	if err != nil || len(saved.Profiles) == 0 {
		t.Fatalf("saved profiles = %+v err=%v", saved.Profiles, err)
	}
	// Opening the two folders hands the paths to the desktop.
	var opens []string
	for _, n := range s.Access() {
		if n.Label == locales.Open() && n.Role == gfx.RoleButton {
			opens = append(opens, "")
			_ = opens
			clickNode(t, s, n)
			if got, ok := s.Driver().LastRevealedPath(); ok {
				opens[len(opens)-1] = got
			}
			s.Frame()
		}
	}
	if len(opens) < 2 {
		t.Fatalf("folder buttons = %v", opens)
	}
	configDir, _ := sys.ConfigDir()
	if opens[0] != configDir {
		t.Fatalf("settings folder = %q, want %q", opens[0], configDir)
	}
	exe, _ := sys.Executable()
	if opens[1] != filepath.Dir(exe) {
		t.Fatalf("program folder = %q, want %q", opens[1], filepath.Dir(exe))
	}
	// Delete settings and restart reaches the relaunch hook and drops the file.
	relaunched := false
	w.relaunch = func() error {
		relaunched = true
		return nil
	}
	clickSetting(t, s, w, locales.DeleteAndRestart())
	if w.question == nil {
		t.Fatal("delete confirmation missing")
	}
	if err := s.ClickLabel(locales.DeleteAndRestart()); err != nil {
		t.Fatalf("delete yes: %v", err)
	}
	s.Frame()
	if !relaunched {
		t.Fatal("relaunch not called")
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("settings still on disk: %v", err)
	}
}
