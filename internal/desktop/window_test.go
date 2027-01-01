//go:build linux || darwin

package desktop

import (
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/vivaui/viva/headless"

	"vivaterm/internal/store"
	"vivaterm/internal/sys"
	"vivaterm/locales"
)

func TestWindow(t *testing.T) {
	settings := store.Default()
	settings.MaxPanes = 3
	settings.ConfirmClose = store.ConfirmNever
	w, err := Open(settings, []string{"/bin/sh", "-c", `while read -r value; do printf 'got=%s\r\n' "$value"; done`})
	if errors.Is(err, os.ErrNotExist) && os.Getenv("VIVATERM_GHOSTTY_VT") == "" {
		t.Skip(err)
	}
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	s, err := headless.Open(w.Config(), nil, headless.Options{Scale: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		if w.err != nil {
			t.Fatal(w.err)
		}
	}
	check(s.Frame())
	tab, _ := w.tabs.Front()
	left := w.active()
	check(s.Keys("alt+shift+right"))
	check(s.Frame())
	right := w.active()
	if left == right || tab.Count() != 2 {
		t.Fatalf("split: %d", tab.Count())
	}
	check(s.Type("right"))
	check(s.Keys("enter"))
	check(s.Keys("alt+left"))
	if w.active() != left {
		t.Fatal("focus left")
	}
	check(s.Type("left"))
	check(s.Keys("enter"))
	for deadline := time.Now().Add(3 * time.Second); !strings.Contains(left.Session.Contents(), "got=left") || !strings.Contains(right.Session.Contents(), "got=right"); {
		check(s.Frame())
		if time.Now().After(deadline) {
			t.Fatalf("left %q right %q", left.Session.Contents(), right.Session.Contents())
		}
		time.Sleep(time.Millisecond)
	}
	check(s.Keys("ctrl+shift+f"))
	check(s.Type("got=left"))
	check(s.Frame())
	check(s.Frame())
	if w.prompt == nil || w.prompt.query != "got=left" {
		t.Fatalf("prompt %+v", w.prompt)
	}
	if st := left.Session.SearchStatus(); st.Total == 0 || st.Selected == 0 {
		t.Fatalf("search status = %+v, want match for got=left", st)
	}
	if sel := left.Session.Selection(); sel != "" {
		t.Fatalf("search created terminal selection %q", sel)
	}
	check(s.Keys("esc"))
	if w.prompt != nil {
		t.Fatal("dismiss find")
	}
	if st := left.Session.SearchStatus(); st.Total != 0 || st.Text != "" {
		t.Fatalf("find status survived close: %+v", st)
	}
	if spans := left.Session.SearchSpans(50, 9); len(spans) != 0 {
		t.Fatalf("find highlights survived close: %+v", spans)
	}
	s.Driver().SetClipboard("one\ntwo")
	check(s.Keys("cmd+v"))
	if !pumpUntil(t, s, func() bool { return w.question != nil }) {
		t.Fatal("multiline paste bypassed confirmation")
	}
	check(s.Frame())
	check(s.Keys("esc"))
	if w.question != nil {
		t.Fatal("paste cancel")
	}
	check(s.ClickLabel(locales.Settings()))
	check(s.Frame())
	if w.prefs == nil {
		t.Fatal("settings not open")
	}
	check(s.ClickLabel(locales.Appearance()))
	check(s.Frame())
	clickSetting(t, s, w, locales.FontSize()+" +")
	if w.settings.Font.Size != settings.Font.Size+1 {
		t.Fatalf("font size = %v", w.settings.Font.Size)
	}
	check(s.Keys("esc"))
	check(s.Frame())
	if w.prefs != nil || w.settings.Font.Size != settings.Font.Size {
		t.Fatal("settings cancel")
	}
	home := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", home)
	t.Setenv("HOME", home)
	path, err := sys.SettingsPath()
	check(err)
	if !strings.HasPrefix(path, home+string(os.PathSeparator)) {
		t.Fatal("unexpected test settings path")
	}
	check(s.ClickLabel(locales.Settings()))
	check(s.Frame())
	check(s.ClickLabel(locales.Language()))
	check(s.Frame())
	check(s.ClickLabel("English"))
	check(s.Frame())
	check(s.ClickLabel(locales.Save()))
	check(s.Frame())
	data, ok, err := sys.ReadSettings()
	check(err)
	if !ok {
		t.Fatal("settings were not saved")
	}
	saved, err := store.Parse(data)
	check(err)
	if saved.Language != "en" || w.prefs == nil {
		t.Fatalf("save settings: language=%q prefs=%v", saved.Language, w.prefs != nil)
	}
	check(s.Keys("esc"))
	check(s.Frame())
	if w.prefs != nil {
		t.Fatal("settings did not close")
	}
	check(s.Click(720, 150))
	if w.active() != right {
		t.Fatal("click focus")
	}
	check(s.Press(480, 160))
	check(s.Move(540, 160))
	check(s.Release(540, 160))
	if tab.Root.Share <= 0.51 {
		t.Errorf("divider drag: %f", tab.Root.Share)
	}
	check(s.Keys("alt+shift+down"))
	check(s.Keys("alt+shift+down"))
	if tab.Count() != 3 {
		t.Fatalf("pane limit %d", tab.Count())
	}
	check(s.Keys("ctrl+shift+w"))
	if tab.Count() != 2 {
		t.Fatal("close pane")
	}
	check(s.Keys("ctrl+shift+p"))
	check(s.Frame())
	check(s.Type("tab.new"))
	check(s.Frame())
	check(s.Keys("enter"))
	check(s.Frame())
	if len(w.tabs.Tabs) != 2 {
		t.Fatal("palette new tab")
	}
	check(s.Keys("ctrl+shift+q"))
	check(s.ClickLabel(locales.NewTab()))
	check(s.Frame())
	if len(w.tabs.Tabs) != 2 || w.tabs.Active != 1 {
		t.Fatal("add tab")
	}
	check(s.Keys("ctrl+shift+tab"))
	if w.tabs.Active != 0 {
		t.Fatal("previous tab")
	}
	check(s.Keys("ctrl+tab"))
	if w.tabs.Active != 1 {
		t.Fatal("next tab")
	}
	check(s.Keys("ctrl+shift+q"))
	if len(w.tabs.Tabs) != 1 || w.active() != right {
		t.Fatal("close tab")
	}
}

func TestReloadKeepsLastValidSettings(t *testing.T) {
	home := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", home)
	t.Setenv("HOME", home)
	path, err := sys.SettingsPath()
	if err != nil || !strings.HasPrefix(path, home+string(os.PathSeparator)) {
		t.Fatalf("unsafe test path %q: %v", path, err)
	}
	w := &Window{settings: store.Default()}
	w.preferences()
	next := w.settings.Clone()
	next.Font.Size++
	data, err := store.Marshal(next)
	if err != nil {
		t.Fatal(err)
	}
	if err = sys.WriteSettings(data); err != nil {
		t.Fatal(err)
	}
	w.reload()
	if w.settings.Font.Size != next.Font.Size {
		t.Fatal("external update not loaded")
	}
	// A dirty draft must not overwrite an external change.
	w.settings.Font.Size++
	other := next.Clone()
	other.Font.Size++
	data, err = store.Marshal(other)
	if err != nil {
		t.Fatal(err)
	}
	if err = sys.WriteSettings(data); err != nil {
		t.Fatal(err)
	}
	if err = w.save(); err == nil {
		t.Fatal("stale draft overwrote external changes")
	}
	if err = sys.WriteSettings([]byte("{")); err != nil {
		t.Fatal(err)
	}
	w.reload()
	if w.err != nil || w.badData != nil || w.prefs.note != locales.SettingsChangedNote() {
		t.Fatalf("dirty reload of invalid file: err=%v bad=%q note=%q", w.err, w.badData, w.prefs.note)
	}
	if w.settings.Font.Size != next.Font.Size+1 {
		t.Fatal("invalid settings replaced good settings")
	}
	if err = w.save(); err == nil {
		t.Fatal("dirty draft saved over invalid external edit")
	}
	data, _, _ = sys.ReadSettings()
	if string(data) != "{" {
		t.Fatalf("invalid external file overwritten: %q", data)
	}
}
