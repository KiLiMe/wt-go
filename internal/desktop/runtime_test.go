//go:build linux || darwin

package desktop

import (
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/vivaui/viva/gfx"

	"wtgo/internal/store"
	"wtgo/locales"
)

func pumpUntil(t *testing.T, s interface {
	Frame() error
}, done func() bool) bool {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for {
		if done() {
			return true
		}
		if err := s.Frame(); err != nil {
			t.Fatal(err)
		}
		if time.Now().After(deadline) {
			return false
		}
		time.Sleep(2 * time.Millisecond)
	}
}

func TestOpacityRuntime(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg := store.Default()
	w, s := openTest(t, cfg)
	if !w.Config().Transparent {
		t.Fatal("window is not transparent-capable")
	}
	if w.Config().WindowTransparency() {
		t.Fatal("opacity 1 asked for transparency")
	}
	w.settings.BackgroundOpacity = .5
	w.apply(w.settings)
	s.Frame()
	if !w.Config().WindowTransparency() {
		t.Fatal("opacity .5 did not ask for transparency")
	}
	if math.Abs(float64(w.ui.background.Alpha-.5)) > .001 {
		t.Fatalf("ui alpha = %v", w.ui.background.Alpha)
	}
	if math.Abs(float64(w.active().Opacity-.5)) > .001 {
		t.Fatalf("view opacity = %v", w.active().Opacity)
	}
}

func TestRightClickPastes(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg := store.Default()
	cfg.RightClick = "paste"
	cfg.ConfirmClose = store.ConfirmNever
	w, s := openTest(t, cfg, "/bin/sh", "-c", `while IFS= read -r line; do printf 'got=%s\r\n' "$line"; done`)
	view := w.active()
	s.Driver().SetClipboard("pasted-text\n")
	if err := s.RightClickLabel("Terminal"); err != nil {
		t.Fatal(err)
	}
	if !pumpUntil(t, s, func() bool { return strings.Contains(view.Session.Contents(), "got=pasted-text") }) {
		t.Fatalf("right click paste: %q", view.Session.Contents())
	}
	// copyOrPaste with no selection pastes as well.
	w.settings.RightClick = "copyOrPaste"
	s.Driver().SetClipboard("second\n")
	if err := s.RightClickLabel("Terminal"); err != nil {
		t.Fatal(err)
	}
	if !pumpUntil(t, s, func() bool { return strings.Contains(view.Session.Contents(), "got=second") }) {
		t.Fatalf("right click copyOrPaste: %q", view.Session.Contents())
	}
	// nothing does not paste.
	w.settings.RightClick = "nothing"
	s.Driver().SetClipboard("third\n")
	s.RightClickLabel("Terminal")
	for i := 0; i < 5; i++ {
		s.Frame()
	}
	if strings.Contains(view.Session.Contents(), "got=third") {
		t.Fatalf("right click nothing pasted: %q", view.Session.Contents())
	}
}

// osc52Hello writes "hello" through OSC 52, then prints a visible marker the
// test can wait for before asserting the clipboard.
const osc52Hello = "sleep .05; printf '\\033]52;c;aGVsbG8=\\033\\\\'; printf 'done\\r\\n'; cat"

func TestClipboardWriteDenied(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg := store.Default()
	cfg.ClipboardWrite = "deny"
	w, deny := openTest(t, cfg, "/bin/sh", "-c", osc52Hello)
	view := w.active()
	if !pumpUntil(t, deny, func() bool { return strings.Contains(view.Session.Contents(), "done") }) {
		t.Fatalf("shell output: %q", view.Session.Contents())
	}
	if got := deny.Driver().Clipboard(); got != "" {
		t.Fatalf("denied clipboard write stored %q", got)
	}
}

func TestClipboardWriteAllowed(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg := store.Default()
	cfg.ClipboardWrite = "allow"
	w, allow := openTest(t, cfg, "/bin/sh", "-c", osc52Hello)
	view := w.active()
	if !pumpUntil(t, allow, func() bool { return strings.Contains(view.Session.Contents(), "done") }) {
		t.Fatalf("shell output: %q", view.Session.Contents())
	}
	if got := allow.Driver().Clipboard(); got != "hello" {
		t.Fatalf("allowed clipboard write got %q", got)
	}
}

func TestOpenLink(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg := store.Default()
	w, s := openTest(t, cfg)
	w.openLink("url", "https://example.com/page", "")
	if got, ok := s.Driver().LastOpenedURL(); !ok || got != "https://example.com/page" {
		t.Fatalf("url = %q ok=%v", got, ok)
	}
	file := filepath.Join(t.TempDir(), "note.txt")
	if err := os.WriteFile(file, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	w.openLink("path", file+":12:3", "")
	if got, ok := s.Driver().LastOpenedPath(); !ok || got != file {
		t.Fatalf("path = %q ok=%v, want %q", got, ok, file)
	}
	// A missing path is not opened, and a relative one resolves against the
	// reported directory.
	w.openLink("path", "does-not-exist.txt", t.TempDir())
	if got, _ := s.Driver().LastOpenedPath(); got != file {
		t.Fatalf("missing path opened %q", got)
	}
	relDir := t.TempDir()
	relFile := filepath.Join(relDir, "rel.txt")
	if err := os.WriteFile(relFile, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	w.openLink("path", "rel.txt", "file://"+relDir)
	if got, ok := s.Driver().LastOpenedPath(); !ok || got != relFile {
		t.Fatalf("relative path = %q ok=%v, want %q", got, ok, relFile)
	}
}

func TestSettingsTargetsHiddenProfileBadge(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg := testProfileSettings()
	cfg.Profiles[1].Hidden = true
	w, s := openDefaultProfile(t, cfg)
	s.ClickLabel(locales.Settings())
	s.Frame()
	clickSetting(t, s, w, locales.Profiles())
	if !s.HasText(locales.HiddenProfile()) {
		t.Fatal("hidden badge missing")
	}
	// The list still holds hidden profiles; selecting one shows its hidden
	// switch checked.
	clickSetting(t, s, w, "Custom")
	if w.prefs.editingID != "profile-1" {
		t.Fatalf("editing = %q", w.prefs.editingID)
	}
	scrollTo(s, w, locales.Hidden())
	if n, ok := findNode(s, locales.Hidden(), gfx.RoleSwitch, 0); !ok || !n.Checked {
		t.Fatalf("hidden switch not checked: %+v ok=%v", n, ok)
	}
}

func TestCopyOnSelect(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg := store.Default()
	cfg.CopyOnSelect = true
	cfg.ConfirmClose = store.ConfirmNever
	w, s := openTest(t, cfg, "/bin/sh", "-c", `printf 'hello world\r\n'; cat`)
	view := w.active()
	if !pumpUntil(t, s, func() bool { return strings.Contains(view.Session.Contents(), "hello") }) {
		t.Fatalf("shell output: %q", view.Session.Contents())
	}
	s.Frame()
	b := view.InnerBounds()
	cw, ch := view.CellSize()
	y := b.Y + ch/2
	s.Press(b.X+1, y)
	s.Frame()
	s.Move(b.X+cw*5+2, y)
	s.Frame()
	s.Release(b.X+cw*5+2, y)
	s.Frame()
	if got := s.Driver().Clipboard(); got != "hello" {
		t.Fatalf("copy on select clipboard = %q (selection %q)", got, view.SelectionText())
	}
	// Right click with copy copies a selection even when paste would otherwise
	// be the action.
	w.settings.RightClick = "copy"
	s.Driver().SetClipboard("")
	s.Press(b.X+1, y)
	s.Frame()
	s.Move(b.X+cw*5+2, y)
	s.Frame()
	s.Release(b.X+cw*5+2, y)
	s.Frame()
	s.Driver().SetClipboard("")
	s.RightClick(b.X+cw+2, y)
	s.Frame()
	// copyOnSelect also copied on release; the right-click copy does too.
	if got := s.Driver().Clipboard(); got != "hello" {
		t.Fatalf("right click copy clipboard = %q", got)
	}
}

func TestLinkClickOpensURL(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg := store.Default()
	cfg.Links = store.Links{Open: true, Program: true, URL: true, Path: true, Hover: true}
	w, s := openTest(t, cfg, "/bin/sh", "-c", `printf 'https://example.com/a\r\n'; cat`)
	view := w.active()
	if !pumpUntil(t, s, func() bool { return strings.Contains(view.Session.Contents(), "https://example.com/a") }) {
		t.Fatalf("shell output: %q", view.Session.Contents())
	}
	s.Frame()
	b := view.InnerBounds()
	cw, ch := view.CellSize()
	if err := s.Click(b.X+cw*3, b.Y+ch/2); err != nil {
		t.Fatal(err)
	}
	s.Frame()
	if got, ok := s.Driver().LastOpenedURL(); !ok || got != "https://example.com/a" {
		t.Fatalf("clicked link opened %q ok=%v", got, ok)
	}
}
