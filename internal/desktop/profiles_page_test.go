//go:build linux || darwin

package desktop

import (
	"strings"
	"testing"

	"github.com/vivaui/viva/gfx"

	"vivaterm/internal/profile"
	"vivaterm/internal/store"
	"vivaterm/locales"
)

func testProfileSettings() store.Settings {
	cfg := store.Default()
	cfg.DefaultProfile = "sh"
	cfg.Profiles = []store.Profile{
		{ID: "sh", Name: "sh", Command: "/bin/sh", Color: "#b0b0b0", Discovered: true},
		{ID: "profile-1", Name: "Custom", Command: "/bin/sh", Args: []string{"-i", "-l"}, Color: "#123456"},
	}
	return cfg
}

func TestSettingsProfiles(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg := testProfileSettings()
	w, s := openDefaultProfile(t, cfg)
	tab, _ := w.tabs.Front()
	s.ClickLabel(locales.Settings())
	s.Frame()
	clickSetting(t, s, w, locales.Profiles())
	if w.prefs.editingID != "sh" {
		t.Fatalf("editing = %q", w.prefs.editingID)
	}
	// Rename, directory and color edit the profile live and follow to the tab.
	setText(t, s, w, locales.Name(), "My Shell")
	if w.settings.Profiles[0].Name != "My Shell" || tab.ProfileName != "My Shell" {
		t.Fatalf("name = %q tab=%q", w.settings.Profiles[0].Name, tab.ProfileName)
	}
	setText(t, s, w, locales.StartDirectory(), "/tmp")
	if w.settings.Profiles[0].Dir != "/tmp" {
		t.Fatalf("dir = %q", w.settings.Profiles[0].Dir)
	}
	setText(t, s, w, locales.IconColor(), "#ff0000")
	if w.settings.Profiles[0].Color != "#ff0000" || tab.Color != "#ff0000" {
		t.Fatalf("color = %q tab=%q", w.settings.Profiles[0].Color, tab.Color)
	}
	// The command of a discovered profile is read-only.
	if !scrollTo(s, w, locales.CommandLine()) {
		t.Fatal("command field not reachable")
	}
	if cmd, ok := findNode(s, locales.CommandLine(), gfx.RoleTextField, 0); !ok || !cmd.ReadOnly {
		t.Fatalf("discovered command readonly=%v ok=%v", cmd.ReadOnly, ok)
	}
	// Icon presets, a character glyph, and back to automatic.
	var gnu profile.Preset
	for _, preset := range profile.Presets() {
		if preset.Key == "bash:gnu" {
			gnu = preset
		}
	}
	label := gnu.Shape + " · " + gnu.Name
	clickSetting(t, s, w, label)
	if w.settings.Profiles[0].Icon != gnu.Key || tab.Icon != gnu.Key {
		t.Fatalf("icon = %q tab=%q", w.settings.Profiles[0].Icon, tab.Icon)
	}
	setText(t, s, w, locales.IconGlyph(), "★")
	if w.settings.Profiles[0].Icon != "★" {
		t.Fatalf("glyph icon = %q", w.settings.Profiles[0].Icon)
	}
	clickSetting(t, s, w, locales.IconAuto())
	if w.settings.Profiles[0].Icon != "" {
		t.Fatalf("auto icon = %q", w.settings.Profiles[0].Icon)
	}
	// Select the custom profile and edit its arguments.
	clickSetting(t, s, w, "Custom")
	if w.prefs.editingID != "profile-1" {
		t.Fatalf("editing = %q", w.prefs.editingID)
	}
	setText(t, s, w, locales.Arguments()+" 1", "-x")
	if got := w.settings.Profiles[1].Args[0]; got != "-x" {
		t.Fatalf("arg0 = %q", got)
	}
	clickSetting(t, s, w, locales.Arguments()+" +")
	if len(w.settings.Profiles[1].Args) != 3 {
		t.Fatalf("args after add = %v", w.settings.Profiles[1].Args)
	}
	clickNth(t, s, locales.Remove(), gfx.RoleButton, 0)
	if len(w.settings.Profiles[1].Args) != 2 || w.settings.Profiles[1].Args[0] != "-l" {
		t.Fatalf("args after remove = %v", w.settings.Profiles[1].Args)
	}
	// Hidden toggle and duplicate.
	if !scrollTo(s, w, locales.Hidden()) {
		t.Fatal("hidden field not reachable")
	}
	if n, ok := findNode(s, locales.Hidden(), gfx.RoleSwitch, 0); ok {
		clickNode(t, s, n)
		if !w.settings.Profiles[1].Hidden {
			t.Fatal("hide switch")
		}
		clickNode(t, s, n)
		if w.settings.Profiles[1].Hidden {
			t.Fatal("unhide switch")
		}
	} else {
		t.Fatal("hidden switch missing")
	}
	clickSetting(t, s, w, locales.Duplicate())
	if len(w.settings.Profiles) != 3 || w.prefs.editingID == "profile-1" {
		t.Fatalf("duplicate profiles=%d editing=%q", len(w.settings.Profiles), w.prefs.editingID)
	}
	dup := w.currentProfile()
	if dup == nil || dup.Name != "Custom"+" "+locales.CopySuffix() || dup.Discovered {
		t.Fatalf("duplicate = %+v", dup)
	}
	// Reset the discovered profile through the probe.
	clickSetting(t, s, w, "My Shell")
	if w.prefs.editingID != "sh" {
		t.Fatalf("editing = %q", w.prefs.editingID)
	}
	clickSetting(t, s, w, locales.ResetProfile())
	if p := &w.settings.Profiles[0]; p.Discovered && (p.Name == "My Shell" || p.Color == "#ff0000") {
		t.Fatalf("reset did not restore: %+v", *p)
	}
	if w.prefs.note == "" {
		t.Fatal("reset note is empty")
	}
	// Delete the duplicate (the widest Remove button is the profile's).
	dupID := "profile-2"
	if dup != nil {
		dupID = dup.ID
	}
	clickSetting(t, s, w, dup.Name)
	scrollTo(s, w, locales.Duplicate())
	clickWidest(t, s, locales.Remove())
	if w.profileByID(dupID) != nil {
		t.Fatal("duplicate not removed")
	}
	// Save writes the profiles back to settings.json.
	clickSetting(t, s, w, locales.Save())
	data, ok, err := sysReadSettingsForTest()
	if err != nil || !ok {
		t.Fatalf("read: %v ok=%v", err, ok)
	}
	saved, err := store.Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	if len(saved.Profiles) != 2 || saved.Profiles[1].Args[0] != "-l" {
		t.Fatalf("saved profiles = %+v", saved.Profiles)
	}
}

func TestResetMissingProfileHides(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg := testProfileSettings()
	cfg.Profiles = append(cfg.Profiles, store.Profile{
		ID: "nosuchshell", Name: "Gone", Command: "/bin/sh", Discovered: true, Color: "#123456",
	})
	w, s := openDefaultProfile(t, cfg)
	s.ClickLabel(locales.Settings())
	s.Frame()
	clickSetting(t, s, w, locales.Profiles())
	clickSetting(t, s, w, "Gone")
	clickSetting(t, s, w, locales.ResetProfile())
	p := w.profileByID("nosuchshell")
	if p == nil || !p.Hidden {
		t.Fatalf("missing profile not hidden: %+v", p)
	}
	if w.prefs.note == "" || !strings.Contains(w.prefs.note, "Gone") {
		t.Fatalf("note = %q", w.prefs.note)
	}
}
