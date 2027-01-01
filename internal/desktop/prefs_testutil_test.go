//go:build linux || darwin

package desktop

import (
	"errors"
	"os"
	"testing"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/headless"

	"vivaterm/internal/store"
)

// openTest opens a window on a tiny shell and a headless Viva session.
func openTest(t *testing.T, cfg store.Settings, args ...string) (*Window, *headless.Session) {
	t.Helper()
	if len(args) == 0 {
		args = []string{"/bin/sh", "-c", "cat"}
	}
	return openWindowTest(t, cfg, args)
}

func openDefaultProfile(t *testing.T, cfg store.Settings) (*Window, *headless.Session) {
	t.Helper()
	return openWindowTest(t, cfg, nil)
}

func openWindowTest(t *testing.T, cfg store.Settings, args []string) (*Window, *headless.Session) {
	t.Helper()
	w, err := Open(cfg, args)
	if errors.Is(err, os.ErrNotExist) && os.Getenv("VIVATERM_GHOSTTY_VT") == "" {
		t.Skip(err)
	}
	if err != nil {
		t.Fatal(err)
	}
	s, err := headless.Open(w.Config(), nil, headless.Options{Scale: 1})
	if err != nil {
		w.Close()
		t.Fatal(err)
	}
	t.Cleanup(func() {
		s.Close()
		w.Close()
	})
	if err := s.Frame(); err != nil {
		t.Fatal(err)
	}
	return w, s
}

// settingNode finds a labeled control of the settings page below the tab
// strip. The strip is part of the window now, so a tab named like a profile
// or the settings title itself shares labels with controls below it.
func settingNode(s *headless.Session, label string) (app.AccessNode, bool) {
	for _, n := range s.Access() {
		if n.Label == label && n.Bounds.Width > 0 && n.Bounds.Height > 0 && n.Bounds.Y >= stripHeight-1 {
			return n, true
		}
	}
	return app.AccessNode{}, false
}

// scrollTo brings a control of the settings page into view, using the page's
// own wheel handling, and returns whether it became reachable.
func scrollTo(s *headless.Session, w *Window, label string) bool {
	if _, ok := settingNode(s, label); ok {
		return true
	}
	if w.prefs == nil {
		return false
	}
	w.prefs.offset[w.prefs.page] = 0
	_ = s.Frame()
	if _, ok := settingNode(s, label); ok {
		return true
	}
	body := w.prefs.bodyRect
	x, y := body.X+body.Width/2, body.Y+body.Height/2
	for i := 0; i < 120; i++ {
		before := w.prefs.offset[w.prefs.page]
		_ = s.Scroll(gfx.ScrollEvent{X: x, Y: y, DeltaY: 120})
		_ = s.Frame()
		if _, ok := settingNode(s, label); ok {
			return true
		}
		if w.prefs.offset[w.prefs.page] == before {
			break
		}
	}
	return false
}

func clickSetting(t *testing.T, s *headless.Session, w *Window, label string) {
	t.Helper()
	if !scrollTo(s, w, label) {
		t.Fatalf("settings control %q is not reachable", label)
	}
	n, ok := settingNode(s, label)
	if !ok {
		t.Fatalf("settings control %q has no node", label)
	}
	clickNode(t, s, n)
}

func findNode(s *headless.Session, label string, role gfx.Role, nth int) (app.AccessNode, bool) {
	seen := 0
	for _, n := range s.Access() {
		if n.Label != label {
			continue
		}
		if role != 0 && n.Role != role {
			continue
		}
		if seen == nth {
			return n, true
		}
		seen++
	}
	return app.AccessNode{}, false
}

func clickNode(t *testing.T, s *headless.Session, n app.AccessNode) {
	t.Helper()
	if err := s.Click(n.Bounds.X+n.Bounds.Width/2, n.Bounds.Y+n.Bounds.Height/2); err != nil {
		t.Fatal(err)
	}
	if err := s.Frame(); err != nil {
		t.Fatal(err)
	}
}

func clickNth(t *testing.T, s *headless.Session, label string, role gfx.Role, nth int) {
	t.Helper()
	n, ok := findNode(s, label, role, nth)
	if !ok {
		t.Fatalf("no node %q role %v #%d", label, role, nth)
	}
	clickNode(t, s, n)
}

func setText(t *testing.T, s *headless.Session, w *Window, label, text string) {
	t.Helper()
	clickSetting(t, s, w, label)
	if err := s.Driver().SelectText(0, 10000); err != nil {
		t.Fatal(err)
	}
	if text != "" {
		if err := s.Type(text); err != nil {
			t.Fatal(err)
		}
	} else {
		// Select-all then Backspace clears a field.
		if err := s.Keys("backspace"); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.Frame(); err != nil {
		t.Fatal(err)
	}
}

func clickOption(t *testing.T, s *headless.Session, w *Window, control, option string) {
	t.Helper()
	clickSetting(t, s, w, control)
	clickSetting(t, s, w, option)
}

func clickWidest(t *testing.T, s *headless.Session, label string) {
	t.Helper()
	var best app.AccessNode
	found := false
	for _, n := range s.Access() {
		if n.Label != label || n.Role != gfx.RoleButton {
			continue
		}
		if !found || n.Bounds.Width > best.Bounds.Width {
			best, found = n, true
		}
	}
	if !found {
		t.Fatalf("no button %q", label)
	}
	clickNode(t, s, best)
}
