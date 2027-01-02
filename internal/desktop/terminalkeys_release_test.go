//go:build linux || darwin

package desktop

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/headless"

	"vivaterm/internal/pane"
	"vivaterm/internal/profile"
	"vivaterm/internal/store"
	"vivaterm/internal/termview"
)

// writeKeyLogScript writes a raw-mode script that logs stdin bytes to logPath.
// Each session must use its own logPath: two panes running the same script
// would truncate each other's log when cat opens it.
func writeKeyLogScript(t *testing.T, logPath string) string {
	t.Helper()
	script := filepath.Join(t.TempDir(), "keys.sh")
	body := "#!/bin/sh\nstty raw -echo 2>/dev/null || true\nprintf '\\033[>2u'\nprintf 'READY\\r\\n'\nexec cat > " + shellQuotePath(logPath) + "\n"
	if err := os.WriteFile(script, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
	return script
}

func openKeyLogTerminal(t *testing.T, cfg store.Settings, logPath string) (*Window, *headless.Session, *termview.View) {
	t.Helper()
	script := writeKeyLogScript(t, logPath)
	w, s := openTest(t, cfg, "/bin/sh", script)
	view := w.active()
	if !pumpUntil(t, s, func() bool {
		return view != nil && strings.Contains(view.Session.Contents(), "READY")
	}) {
		t.Fatalf("key log terminal did not start: %q", view.Session.Contents())
	}
	waitKeyLogReady(t, logPath)
	return w, s, view
}

// waitKeyLogReady waits until the shell has redirected cat to the log file.
// After that no other process reads the PTY, so bytes sent by the test queue
// in the kernel until cat consumes them.
func waitKeyLogReady(t *testing.T, path string) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		if info, err := os.Stat(path); err == nil && info.Mode().IsRegular() {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("key log %q was not opened", path)
		}
		time.Sleep(time.Millisecond)
	}
}

func waitKeyLogContains(t *testing.T, path, want string) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		data, err := os.ReadFile(path)
		if err == nil && strings.Contains(string(data), want) {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("timeout waiting for %q in key log %q (err %v)", want, data, err)
		}
		time.Sleep(time.Millisecond)
	}
}

func waitKeyLogEquals(t *testing.T, path, want string) {
	t.Helper()
	waitKeyLogContains(t, path, want)
	if data, err := os.ReadFile(path); err != nil || string(data) != want {
		t.Fatalf("key log = %q (err %v), want %q", data, err, want)
	}
}

func TestTerminalKeyReleaseClearedAcrossContexts(t *testing.T) {
	cfg := store.Default()
	cfg.Language = "en"
	cfg.ConfirmClose = store.ConfirmNever

	cases := []struct {
		name  string
		enter func(t *testing.T, w *Window, s *headless.Session, v *termview.View)
	}{
		{
			name: "switch tab",
			enter: func(t *testing.T, w *Window, _ *headless.Session, _ *termview.View) {
				if err := w.openTabIn(profile.Profile{Name: "Second", Command: "/bin/sh", Args: []string{"-c", "cat"}}, ""); err != nil {
					t.Fatal(err)
				}
			},
		},
		{
			name: "open settings",
			enter: func(t *testing.T, w *Window, _ *headless.Session, _ *termview.View) {
				w.preferences()
			},
		},
		{
			name: "open menu",
			enter: func(t *testing.T, w *Window, _ *headless.Session, v *termview.View) {
				w.openTerminalMenu(v, 20, 20)
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			logPath := filepath.Join(t.TempDir(), "keys.bin")
			w, s, view := openKeyLogTerminal(t, cfg, logPath)
			origTab := w.tabs.Tabs[w.tabs.Active]

			// Hold c under Kitty event types: the press is one byte in the log.
			w.key(gfx.KeyEvent{Key: gfx.KeyUnknown, Text: "c", Typed: "c"})
			waitKeyLogContains(t, logPath, "c")

			tc.enter(t, w, s, view)
			if err := s.Frame(); err != nil {
				t.Fatal(err)
			}
			// A delayed release still reaching the old view must already be
			// dropped here; the return below must not be what makes this pass.
			view.Key(gfx.KeyEvent{Key: gfx.KeyUnknown, Text: "c", Release: true})
			// The release happens in the new context and must not pair with the
			// old press.
			w.key(gfx.KeyEvent{Key: gfx.KeyUnknown, Text: "c", Release: true})

			if w.termMenu != nil {
				w.closeTerminalMenu()
			}
			for i, tab := range w.tabs.Tabs {
				if tab == origTab {
					w.activateTab(i)
					break
				}
			}
			if err := s.Frame(); err != nil {
				t.Fatal(err)
			}
			// A handled shortcut's own release must not revive the old press.
			mods := gfx.ModifierControl | gfx.ModifierShift
			w.key(gfx.KeyEvent{Key: gfx.KeyUnknown, Text: "c", Modifiers: mods})
			w.key(gfx.KeyEvent{Key: gfx.KeyUnknown, Text: "c", Modifiers: mods, Release: true})
			if err := s.Frame(); err != nil {
				t.Fatal(err)
			}
			w.key(gfx.KeyEvent{Key: gfx.KeyUnknown, Text: "x", Typed: "x"})
			waitKeyLogEquals(t, logPath, "cx")
		})
	}
}

func openTwoKeyLogTabs(t *testing.T, cfg store.Settings, logA, logB string) (*Window, *headless.Session, *termview.View, *termview.View, *pane.Tab, *pane.Tab) {
	t.Helper()
	w, s, viewA := openKeyLogTerminal(t, cfg, logA)
	tabA := w.tabs.Tabs[w.tabs.Active]
	scriptB := writeKeyLogScript(t, logB)
	if err := w.openTabIn(profile.Profile{Name: "B", Command: "/bin/sh", Args: []string{scriptB}}, ""); err != nil {
		t.Fatal(err)
	}
	viewB := w.active()
	tabB := w.tabs.Tabs[w.tabs.Active]
	if !pumpUntil(t, s, func() bool {
		return viewB != nil && strings.Contains(viewB.Session.Contents(), "READY")
	}) {
		t.Fatalf("second terminal did not start: %q", viewB.Session.Contents())
	}
	waitKeyLogReady(t, logB)
	for i, tab := range w.tabs.Tabs {
		if tab == tabA {
			w.activateTab(i)
			break
		}
	}
	if err := s.Frame(); err != nil {
		t.Fatal(err)
	}
	if w.active() != viewA {
		t.Fatal("first terminal is not active after restoring its tab")
	}
	return w, s, viewA, viewB, tabA, tabB
}

func dragTab(t *testing.T, w *Window, s *headless.Session, from, to int) {
	t.Helper()
	if err := s.Frame(); err != nil {
		t.Fatal(err)
	}
	fromX, y := stripTabCenter(w, from)
	toX, _ := stripTabCenter(w, to)
	if err := s.Press(fromX, y); err != nil {
		t.Fatal(err)
	}
	if err := s.Move(toX, y); err != nil {
		t.Fatal(err)
	}
	if err := s.Release(toX, y); err != nil {
		t.Fatal(err)
	}
	if err := s.Frame(); err != nil {
		t.Fatal(err)
	}
}

func TestTerminalCloseBackgroundTabKeepsHeldKey(t *testing.T) {
	cfg := store.Default()
	cfg.Language = "en"
	cfg.ConfirmClose = store.ConfirmNever
	logA := filepath.Join(t.TempDir(), "a.bin")
	logB := filepath.Join(t.TempDir(), "b.bin")
	w, _, viewA, _, tabA, tabB := openTwoKeyLogTabs(t, cfg, logA, logB)
	w.key(gfx.KeyEvent{Key: gfx.KeyUnknown, Text: "c", Typed: "c"})
	waitKeyLogContains(t, logA, "c")
	bg := -1
	for i, tab := range w.tabs.Tabs {
		if tab == tabB {
			bg = i
			break
		}
	}
	if bg < 0 || bg == w.tabs.Active {
		t.Fatalf("background tab index = %d, active = %d", bg, w.tabs.Active)
	}
	w.closeTab(bg)
	if w.active() != viewA || w.tabs.Tabs[w.tabs.Active] != tabA {
		t.Fatal("closing a background tab changed the active terminal")
	}
	w.key(gfx.KeyEvent{Key: gfx.KeyUnknown, Text: "c", Release: true})
	w.key(gfx.KeyEvent{Key: gfx.KeyUnknown, Text: "x", Typed: "x"})
	waitKeyLogEquals(t, logA, "c\x1b[99;1:3ux")
}

func TestTerminalTabDragReorderKeyTracking(t *testing.T) {
	cfg := store.Default()
	cfg.Language = "en"
	cfg.ConfirmClose = store.ConfirmNever

	t.Run("background tab in front clears held key", func(t *testing.T) {
		logA := filepath.Join(t.TempDir(), "a.bin")
		logB := filepath.Join(t.TempDir(), "b.bin")
		w, s, viewA, _, tabA, tabB := openTwoKeyLogTabs(t, cfg, logA, logB)
		w.key(gfx.KeyEvent{Key: gfx.KeyUnknown, Text: "c", Typed: "c"})
		waitKeyLogContains(t, logA, "c")

		dragTab(t, w, s, 1, 0)
		if w.tabs.Active != 0 || w.tabs.Tabs[0] != tabB {
			t.Fatalf("after drag: active=%d tabs=%v, want B in front", w.tabs.Active, tabOrder(w))
		}
		// A delayed release reaching the old background view must be dropped.
		viewA.Key(gfx.KeyEvent{Key: gfx.KeyUnknown, Text: "c", Release: true})
		// The new active view never saw the press: release and repeat both drop.
		w.key(gfx.KeyEvent{Key: gfx.KeyUnknown, Text: "c", Release: true})
		w.key(gfx.KeyEvent{Key: gfx.KeyUnknown, Text: "c", Typed: "c", Repeat: true})
		w.key(gfx.KeyEvent{Key: gfx.KeyUnknown, Text: "x", Typed: "x"})
		waitKeyLogEquals(t, logB, "x")

		idxA := -1
		for i, tab := range w.tabs.Tabs {
			if tab == tabA {
				idxA = i
				break
			}
		}
		if idxA < 0 {
			t.Fatal("first tab disappeared after drag")
		}
		w.activateTab(idxA)
		if err := s.Frame(); err != nil {
			t.Fatal(err)
		}
		w.key(gfx.KeyEvent{Key: gfx.KeyUnknown, Text: "x", Typed: "x"})
		waitKeyLogEquals(t, logA, "cx")
	})

	t.Run("moving the active tab keeps the held pair", func(t *testing.T) {
		logA := filepath.Join(t.TempDir(), "a.bin")
		logB := filepath.Join(t.TempDir(), "b.bin")
		w, s, viewA, _, tabA, _ := openTwoKeyLogTabs(t, cfg, logA, logB)
		w.key(gfx.KeyEvent{Key: gfx.KeyUnknown, Text: "c", Typed: "c"})
		waitKeyLogContains(t, logA, "c")

		dragTab(t, w, s, 0, 1)
		if w.tabs.Active != 1 || w.tabs.Tabs[1] != tabA || w.active() != viewA {
			t.Fatalf("after active drag: active=%d tabs=%v", w.tabs.Active, tabOrder(w))
		}
		w.key(gfx.KeyEvent{Key: gfx.KeyUnknown, Text: "c", Release: true})
		w.key(gfx.KeyEvent{Key: gfx.KeyUnknown, Text: "x", Typed: "x"})
		waitKeyLogEquals(t, logA, "c\x1b[99;1:3ux")
	})
}

func TestTerminalHeldKeySwitchTabRepeatDropped(t *testing.T) {
	cfg := store.Default()
	cfg.Language = "en"
	cfg.ConfirmClose = store.ConfirmNever

	log1 := filepath.Join(t.TempDir(), "first.bin")
	w, s, _ := openKeyLogTerminal(t, cfg, log1)
	w.key(gfx.KeyEvent{Key: gfx.KeyUnknown, Text: "c", Typed: "c"})
	waitKeyLogContains(t, log1, "c")

	log2 := filepath.Join(t.TempDir(), "second.bin")
	script := writeKeyLogScript(t, log2)
	if err := w.openTabIn(profile.Profile{Name: "Second", Command: "/bin/sh", Args: []string{script}}, ""); err != nil {
		t.Fatal(err)
	}
	second := w.active()
	if !pumpUntil(t, s, func() bool {
		return second != nil && strings.Contains(second.Session.Contents(), "READY")
	}) {
		t.Fatalf("second terminal did not start: %q", second.Session.Contents())
	}
	waitKeyLogReady(t, log2)
	// A repeat for the old view's held key must not reach the new terminal.
	w.key(gfx.KeyEvent{Key: gfx.KeyUnknown, Text: "c", Typed: "c", Repeat: true})
	w.key(gfx.KeyEvent{Key: gfx.KeyUnknown, Text: "x", Typed: "x"})
	waitKeyLogEquals(t, log2, "x")
	if data, err := os.ReadFile(log1); err != nil || string(data) != "c" {
		t.Fatalf("first terminal key log = %q (err %v), want %q", data, err, "c")
	}
}

func TestTerminalFocusLossAndDeactivationClearHeldKeys(t *testing.T) {
	cfg := store.Default()
	cfg.Language = "en"
	cfg.ConfirmClose = store.ConfirmNever

	cases := []struct {
		name string
		lose func(*headless.Session) error
	}{
		{"focus lost", func(s *headless.Session) error { return s.LoseFocus() }},
		{"window deactivated", func(s *headless.Session) error { return s.Driver().DeactivateWindow() }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			logPath := filepath.Join(t.TempDir(), "keys.bin")
			w, s, _ := openKeyLogTerminal(t, cfg, logPath)
			w.key(gfx.KeyEvent{Key: gfx.KeyUnknown, Text: "c", Typed: "c"})
			waitKeyLogContains(t, logPath, "c")
			if err := tc.lose(s); err != nil {
				t.Fatal(err)
			}
			w.key(gfx.KeyEvent{Key: gfx.KeyUnknown, Text: "c", Release: true})
			w.key(gfx.KeyEvent{Key: gfx.KeyUnknown, Text: "x", Typed: "x"})
			waitKeyLogEquals(t, logPath, "cx")
		})
	}
}

func TestTerminalUnmatchedRepeatDropped(t *testing.T) {
	cfg := store.Default()
	cfg.Language = "en"
	cfg.ConfirmClose = store.ConfirmNever
	logPath := filepath.Join(t.TempDir(), "keys.bin")
	w, _, _ := openKeyLogTerminal(t, cfg, logPath)
	w.key(gfx.KeyEvent{Key: gfx.KeyUnknown, Text: "r", Typed: "r", Repeat: true})
	w.key(gfx.KeyEvent{Key: gfx.KeyUnknown, Text: "x", Typed: "x"})
	waitKeyLogEquals(t, logPath, "x")
}
