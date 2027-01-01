//go:build linux || darwin

package desktop

import (
	"strings"
	"testing"
	"time"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/headless"

	"vivaterm/internal/store"
	"vivaterm/internal/termview"
)

func openDesktopAutoscroll(t *testing.T) (*Window, *headless.Session, *termview.View) {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg := store.Default()
	cfg.Language = "en"
	cfg.ConfirmClose = store.ConfirmNever
	w, s := openTest(t, cfg, "/bin/sh", "-c", scrollbackDesktopScript(80))
	view := w.active()
	if !pumpUntil(t, s, func() bool { return strings.Contains(view.Session.Contents(), "END") }) {
		t.Fatalf("output = %q", view.Session.Contents())
	}
	if err := s.Frame(); err != nil {
		t.Fatal(err)
	}
	return w, s, view
}

// startDesktopSelectionDrag presses in the terminal and drags above it (into
// the title strip) to start selection autoscroll upward.
func startDesktopSelectionDrag(t *testing.T, s *headless.Session, v *termview.View) (float32, float32) {
	t.Helper()
	inner := v.InnerBounds()
	cw, ch := v.CellSize()
	x := inner.X + 2*cw + 2
	y := inner.Y + 3*ch + 5
	if err := s.Press(x, y); err != nil {
		t.Fatal(err)
	}
	if err := s.Move(x, 5); err != nil {
		t.Fatal(err)
	}
	if err := s.Frame(); err != nil {
		t.Fatal(err)
	}
	return x, y
}

func advance40(t *testing.T, s *headless.Session) {
	t.Helper()
	if err := s.Advance(40 * time.Millisecond); err != nil {
		t.Fatal(err)
	}
	if err := s.Frame(); err != nil {
		t.Fatal(err)
	}
}

func TestDesktopSelectionAutoscrollTicksAndStops(t *testing.T) {
	cases := []struct {
		name   string
		action func(t *testing.T, w *Window, s *headless.Session, v *termview.View, x, y float32)
	}{
		{"release", func(t *testing.T, w *Window, s *headless.Session, v *termview.View, x, y float32) {
			if err := s.Release(x, 5); err != nil {
				t.Fatal(err)
			}
		}},
		{"deactivate", func(t *testing.T, w *Window, s *headless.Session, v *termview.View, x, y float32) {
			if err := s.Driver().DeactivateWindow(); err != nil {
				t.Fatal(err)
			}
		}},
		{"focusLost", func(t *testing.T, w *Window, s *headless.Session, v *termview.View, x, y float32) {
			if err := s.Driver().LoseFocus(); err != nil {
				t.Fatal(err)
			}
		}},
		{"cancel", func(t *testing.T, w *Window, s *headless.Session, v *termview.View, x, y float32) {
			if err := s.Driver().Cancel(); err != nil {
				t.Fatal(err)
			}
		}},
		{"overlay", func(t *testing.T, w *Window, s *headless.Session, v *termview.View, x, y float32) {
			w.openFind()
		}},
		{"tabSwitch", func(t *testing.T, w *Window, s *headless.Session, v *termview.View, x, y float32) {
			if err := w.openTab(w.defaultProfile); err != nil {
				t.Fatal(err)
			}
			w.activateTab(0)
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w, s, v := openDesktopAutoscroll(t)
			if tc.name == "tabSwitch" {
				if err := w.openTab(w.defaultProfile); err != nil {
					t.Fatal(err)
				}
				w.activateTab(0)
				if err := s.Frame(); err != nil {
					t.Fatal(err)
				}
				v = w.active()
			}
			x, y := startDesktopSelectionDrag(t, s, v)
			before := v.Session.Scrollbar().Offset
			advance40(t, s)
			after := v.Session.Scrollbar().Offset
			if after != before-1 {
				t.Fatalf("one 40ms tick scrolled offset %d -> %d, want %d", before, after, before-1)
			}
			tc.action(t, w, s, v, x, y)
			if err := s.Frame(); err != nil {
				t.Fatal(err)
			}
			stopped := v.Session.Scrollbar().Offset
			advance40(t, s)
			advance40(t, s)
			if got := v.Session.Scrollbar().Offset; got != stopped {
				t.Fatalf("%s did not stop autoscroll: offset %d -> %d", tc.name, stopped, got)
			}
			// Clean up the platform press and any settings/find state.
			_ = s.Driver().Release(x, 5, gfx.PointerButtonPrimary)
			if tc.name == "deactivate" {
				_ = s.Driver().ActivateWindow()
			}
			if tc.name == "overlay" {
				w.dismiss()
			}
		})
	}
}

func TestDesktopCursorLeavesScrollbarDuringSelectionDrag(t *testing.T) {
	w, s, v := openDesktopAutoscroll(t)
	inner := v.InnerBounds()
	cw, ch := v.CellSize()
	if err := s.Press(inner.X+2*cw+2, inner.Y+3*ch+5); err != nil {
		t.Fatal(err)
	}
	// Drag above the terminal into the strip.
	if err := s.Move(inner.X+2*cw+2, 5); err != nil {
		t.Fatal(err)
	}
	if err := s.Frame(); err != nil {
		t.Fatal(err)
	}
	before := v.Session.Scrollbar().Offset
	advance40(t, s)
	if got := v.Session.Scrollbar().Offset; got != before-1 {
		t.Fatalf("autoscroll did not run before cancel: %d -> %d", before, got)
	}
	if err := s.Driver().Cancel(); err != nil {
		t.Fatal(err)
	}
	if err := s.Frame(); err != nil {
		t.Fatal(err)
	}
	stopped := v.Session.Scrollbar().Offset
	advance40(t, s)
	advance40(t, s)
	if got := v.Session.Scrollbar().Offset; got != stopped {
		t.Fatalf("PointerCancel left autoscroll running: %d -> %d", stopped, got)
	}
	_ = s.Driver().Release(inner.X+2*cw+2, 5, gfx.PointerButtonPrimary)
	_ = w
}
