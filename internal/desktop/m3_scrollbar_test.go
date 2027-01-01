//go:build linux || darwin

package desktop

import (
	"strings"
	"testing"

	"github.com/vivaui/viva/gfx"

	"vivaterm/internal/store"
)

func scrollbackDesktopScript(n int) string {
	s := "i=0; while [ $i -lt " + itoa(n) + " ]; do printf 'line %03d\\r\\n' \"$i\"; i=$((i+1)); done; printf 'END\\r\\n'; cat"
	return s
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b []byte
	for n > 0 {
		b = append([]byte{byte('0' + n%10)}, b...)
		n /= 10
	}
	return string(b)
}

func TestWindowScrollbarHoverDragAndCancel(t *testing.T) {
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
	tab := w.tabs.Tabs[w.tabs.Active]
	pane := rectangle(tab.Layout(w.room).Panes[0].Rect)
	sb := view.Session.Scrollbar()
	if sb.Total <= sb.Len {
		t.Fatalf("scrollbar = %+v, want scrollback", sb)
	}
	innerH := pane.Height - 4
	thumbH := innerH * float32(sb.Len) / float32(sb.Total)
	if thumbH < 24 {
		thumbH = 24
	}
	if thumbH > innerH {
		thumbH = innerH
	}
	x := pane.X + pane.Width - 6
	thumbY := pane.Y + pane.Height - 2 - thumbH // at bottom
	y := thumbY + thumbH/2
	baseImg, err := s.Image()
	if err != nil {
		t.Fatal(err)
	}
	base := baseImg.RGBAAt(int(x), int(y))

	// Moving the pointer inside the terminal (from the global pointer hook)
	// shows the thumb at the right edge.
	if err := s.Move(pane.X+pane.Width/2, pane.Y+pane.Height/2); err != nil {
		t.Fatal(err)
	}
	if err := s.Frame(); err != nil {
		t.Fatal(err)
	}
	img, err := s.Image()
	if err != nil {
		t.Fatal(err)
	}
	px := img.RGBAAt(int(x), int(y))
	if px.R == base.R && px.G == base.G && px.B == base.B {
		t.Fatalf("scrollbar thumb not drawn on hover at %v,%v (pixel %+v base %+v)", x, y, px, base)
	}
	// Moving out of the terminal onto the tab strip hides it again.
	if err := s.Move(100, 10); err != nil {
		t.Fatal(err)
	}
	if err := s.Frame(); err != nil {
		t.Fatal(err)
	}
	img, err = s.Image()
	if err != nil {
		t.Fatal(err)
	}
	px = img.RGBAAt(int(x), int(y))
	if px.R != base.R || px.G != base.G || px.B != base.B {
		t.Fatalf("thumb remained after leaving terminal: %+v want %+v", px, base)
	}

	// Drag the thumb from the bottom to the top: the scrollbar takes the
	// pointer and no text selection or program mouse report is made.
	if err := s.Press(x, y); err != nil {
		t.Fatal(err)
	}
	if err := s.Move(x, pane.Y+4); err != nil {
		t.Fatal(err)
	}
	if err := s.Release(x, pane.Y+4); err != nil {
		t.Fatal(err)
	}
	if err := s.Frame(); err != nil {
		t.Fatal(err)
	}
	if got := view.Session.Scrollbar(); got.Offset != 0 {
		t.Fatalf("scrollbar drag to top offset = %d, want 0", got.Offset)
	}
	if sel := view.SelectionText(); sel != "" {
		t.Fatalf("scrollbar drag selected text %q", sel)
	}
	if view.ScrollbarHeld() {
		t.Fatal("scrollbar remained held after release")
	}

	// Cancel paths end a held drag: deactivate, focus loss, platform cancel
	// and pointer exit.
	cancelCases := []struct {
		name string
		run  func() error
	}{
		{"deactivate", func() error { return s.Driver().DeactivateWindow() }},
		{"focusLost", func() error { return s.Driver().LoseFocus() }},
		{"cancel", func() error { return s.Driver().Cancel() }},
		{"leave", func() error { return s.Driver().Leave() }},
	}
	for _, tc := range cancelCases {
		t.Run(tc.name, func(t *testing.T) {
			// Reset to bottom and start dragging the thumb.
			view.Session.Scroll(1000)
			if err := s.Frame(); err != nil {
				t.Fatal(err)
			}
			sb = view.Session.Scrollbar()
			thumbY = pane.Y + pane.Height - 2 - thumbH
			y = thumbY + thumbH/2
			if err := s.Move(x, y); err != nil {
				t.Fatal(err)
			}
			if err := s.Frame(); err != nil {
				t.Fatal(err)
			}
			if err := s.Press(x, y); err != nil {
				t.Fatal(err)
			}
			if err := s.Move(x, y-20); err != nil {
				t.Fatal(err)
			}
			if !view.ScrollbarHeld() {
				t.Fatal("drag did not hold scrollbar")
			}
			if err := tc.run(); err != nil {
				t.Fatal(err)
			}
			if err := s.Frame(); err != nil {
				t.Fatal(err)
			}
			if view.ScrollbarHeld() {
				t.Fatalf("%s left scrollbar drag held", tc.name)
			}
			// Release the matching platform press if it still exists.
			_ = s.Driver().Release(x, y-20, gfx.PointerButtonPrimary)
			if tc.name == "deactivate" {
				if err := s.Driver().ActivateWindow(); err != nil {
					t.Fatal(err)
				}
			}
		})
	}
}
