//go:build linux || darwin

package desktop

import (
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/headless"

	"vivaterm/internal/store"
	"vivaterm/internal/terminal"
	"vivaterm/internal/termview"
)

type paintFocusRecord struct {
	active    *termview.View
	prompt    *terminal.Session
	hasPrompt bool
}

// TestFindBarRebindsInFocusedPaint records the state after every paint and
// checks that a paint which moves focus to another pane never leaves the find
// bar pointing at the old pane's session.
func TestFindBarRebindsInFocusedPaint(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg := store.Default()
	cfg.Language = "en"
	cfg.ConfirmClose = store.ConfirmNever
	w, err := Open(cfg, []string{"/bin/sh", "-c", "printf 'needle\\r\\n'; cat"})
	if errors.Is(err, os.ErrNotExist) && os.Getenv("VIVATERM_GHOSTTY_VT") == "" {
		t.Skip(err)
	}
	if err != nil {
		t.Fatal(err)
	}
	var records []paintFocusRecord
	config := w.Config()
	config.Paint = func(c *gfx.Canvas, size gfx.Size) {
		w.paint(c, size)
		rec := paintFocusRecord{active: w.active()}
		if w.prompt != nil {
			rec.prompt, rec.hasPrompt = w.prompt.session, true
		}
		records = append(records, rec)
	}
	s, err := headless.Open(config, nil, headless.Options{Scale: 1})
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
	left := w.active()
	if left == nil || !pumpUntil(t, s, func() bool { return strings.Contains(left.Session.Contents(), "needle") }) {
		t.Fatal("left pane output missing")
	}
	if err := s.Keys("alt+shift+right"); err != nil {
		t.Fatal(err)
	}
	if err := s.Frame(); err != nil {
		t.Fatal(err)
	}
	right := w.active()
	if right == nil || right == left {
		t.Fatal("split did not focus the right pane")
	}
	if !pumpUntil(t, s, func() bool { return strings.Contains(right.Session.Contents(), "needle") }) {
		t.Fatal("right pane output missing")
	}
	if err := s.Keys("alt+left"); err != nil {
		t.Fatal(err)
	}
	if err := s.Frame(); err != nil {
		t.Fatal(err)
	}
	if w.active() != left {
		t.Fatal("left pane did not regain focus")
	}
	if err := s.Keys("ctrl+shift+f"); err != nil {
		t.Fatal(err)
	}
	if err := s.Type("needle"); err != nil {
		t.Fatal(err)
	}
	if err := s.Frame(); err != nil {
		t.Fatal(err)
	}
	if !pumpUntil(t, s, func() bool { return left.Session.SearchStatus().Selected > 0 }) {
		t.Fatalf("left search did not select: %+v", left.Session.SearchStatus())
	}
	records = records[:0]
	tab := w.tabs.Tabs[w.tabs.Active]
	var clickX, clickY float32
	if err := s.Frame(); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, place := range tab.Layout(w.room).Panes {
		if w.views.Get(place.Node.ID) == right {
			r := rectangle(place.Rect)
			clickX, clickY = r.X+r.Width/2, r.Y+r.Height/2
			found = true
			break
		}
	}
	if !found {
		t.Fatal("right pane geometry missing")
	}
	// Press alone triggers the paint that moves pane focus.
	if err := s.Press(clickX, clickY); err != nil {
		t.Fatal(err)
	}
	if len(records) == 0 {
		t.Fatal("press painted no frame")
	}
	sawRight := false
	for i, rec := range records {
		if rec.hasPrompt && rec.active != nil && rec.prompt != rec.active.Session {
			t.Fatalf("paint %d: focus=%p prompt session=%p; find bar lagged behind focus", i, rec.active.Session, rec.prompt)
		}
		if rec.hasPrompt && rec.active == right && rec.prompt == right.Session {
			sawRight = true
		}
	}
	if !sawRight {
		t.Fatal("press paint did not rebind the find bar to the right pane")
	}
	if w.active() != right || w.prompt == nil || w.prompt.session != right.Session {
		t.Fatalf("after press active=%p prompt=%+v", w.active(), w.prompt)
	}
	if st := left.Session.SearchStatus(); st.Text != "" || st.Total != 0 {
		t.Fatalf("old pane search survived the same paint: %+v", st)
	}
	if st := right.Session.SearchStatus(); st.Text != "needle" {
		t.Fatalf("new pane search text = %q, want needle", st.Text)
	}
	if err := s.Driver().Release(clickX, clickY, gfx.PointerButtonPrimary); err != nil {
		t.Fatal(err)
	}
	if err := s.Frame(); err != nil {
		t.Fatal(err)
	}
}
