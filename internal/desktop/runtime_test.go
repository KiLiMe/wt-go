//go:build linux || darwin

package desktop

import (
	"math"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/vivaui/viva/gfx"

	"vivaterm/internal/store"
	"vivaterm/locales"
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
	if view.RightClick != "paste" || !view.RightClickPriority {
		t.Fatalf("initial right-click policy = %q/%v", view.RightClick, view.RightClickPriority)
	}
	s.Driver().SetClipboard("pasted-text\n")
	if err := s.RightClickLabel("Terminal"); err != nil {
		t.Fatal(err)
	}
	if !pumpUntil(t, s, func() bool { return strings.Contains(view.Session.Contents(), "got=pasted-text") }) {
		t.Fatalf("right click paste: %q", view.Session.Contents())
	}
	// Changing rightClick applies to new tabs only, as the docs say.
	w.settings.RightClick = "copyOrPaste"
	w.settings.RightClickCopyPastePriority = false
	if err := w.openTab(w.defaultProfile); err != nil {
		t.Fatal(err)
	}
	s.Frame()
	view2 := w.active()
	if view2 == view {
		t.Fatal("new tab did not open")
	}
	if view.RightClick != "paste" || !view.RightClickPriority {
		t.Fatalf("existing view policy changed: %q/%v", view.RightClick, view.RightClickPriority)
	}
	if view2.RightClick != "copyOrPaste" || view2.RightClickPriority {
		t.Fatalf("new view policy = %q/%v", view2.RightClick, view2.RightClickPriority)
	}
	s.Driver().SetClipboard("second\n")
	if err := s.RightClickLabel("Terminal"); err != nil {
		t.Fatal(err)
	}
	if !pumpUntil(t, s, func() bool { return strings.Contains(view2.Session.Contents(), "got=second") }) {
		t.Fatalf("right click copyOrPaste: %q", view2.Session.Contents())
	}
	// nothing does not paste.
	w.settings.RightClick = "nothing"
	if err := w.openTab(w.defaultProfile); err != nil {
		t.Fatal(err)
	}
	s.Frame()
	view3 := w.active()
	if view3.RightClick != "nothing" || view3.RightClickPriority {
		t.Fatalf("third view policy = %q/%v", view3.RightClick, view3.RightClickPriority)
	}
	s.Driver().SetClipboard("third\n")
	s.RightClickLabel("Terminal")
	for i := 0; i < 5; i++ {
		s.Frame()
	}
	if strings.Contains(view3.Session.Contents(), "got=third") {
		t.Fatalf("right click nothing pasted: %q", view3.Session.Contents())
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

// stubOpener puts a fake desktop opener first on PATH and returns the file it
// appends each target to. The clipboard and URL driver in Viva only records
// app.OpenURL; the window deliberately uses internal/sys so ftp and mailto go
// through the desktop, which is what this stub observes.
func stubOpener(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	logPath := filepath.Join(dir, "opened.log")
	tool := "xdg-open"
	if runtime.GOOS == "darwin" {
		tool = "open"
	}
	quoted := "'" + strings.ReplaceAll(logPath, "'", "'\\''") + "'"
	script := "#!/bin/sh\nprintf '%s\\n' \"$1\" >> " + quoted + "\n"
	if err := os.WriteFile(filepath.Join(dir, tool), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	return logPath
}

func waitOpened(t *testing.T, logPath, want string) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for {
		data, _ := os.ReadFile(logPath)
		for _, line := range strings.Split(string(data), "\n") {
			if strings.TrimSpace(line) == want {
				return
			}
		}
		if time.Now().After(deadline) {
			t.Fatalf("opener never saw %q; log %q", want, string(data))
		}
		time.Sleep(2 * time.Millisecond)
	}
}

func TestOpenLink(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	opened := stubOpener(t)
	w, _ := openTest(t, store.Default())
	w.openLink("url", "https://example.com/page", "")
	waitOpened(t, opened, "https://example.com/page")
	// ftp and mailto go through the desktop too, not the UI toolkit's
	// http/https-only opener.
	w.openLink("url", "ftp://example.com/file", "")
	waitOpened(t, opened, "ftp://example.com/file")
	w.openLink("url", "mailto:me@example.com", "")
	waitOpened(t, opened, "mailto:me@example.com")
	file := filepath.Join(t.TempDir(), "note.txt")
	if err := os.WriteFile(file, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	w.openLink("path", file+":12:3", "")
	waitOpened(t, opened, file)
	// A missing path is not opened, and a relative one resolves against the
	// reported directory.
	before, _ := os.ReadFile(opened)
	w.openLink("path", "does-not-exist.txt", t.TempDir())
	after, _ := os.ReadFile(opened)
	if string(before) != string(after) {
		t.Fatalf("missing path was opened: %q", string(after))
	}
	relDir := t.TempDir()
	relFile := filepath.Join(relDir, "rel.txt")
	if err := os.WriteFile(relFile, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	w.openLink("path", "rel.txt", "file://"+relDir)
	waitOpened(t, opened, relFile)
	// A failure of the desktop opener is visible on the window, with its
	// fault code, not only in the log.
	t.Setenv("PATH", t.TempDir())
	w.err = nil
	w.openLink("url", "ftp://example.com/fail", "")
	if w.err == nil || !strings.Contains(w.err.Error(), "E209") {
		t.Fatalf("link failure err = %v, want E209", w.err)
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
	opened := stubOpener(t)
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
	waitOpened(t, opened, "https://example.com/a")
}
