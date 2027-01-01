//go:build linux || darwin

package desktop

import (
	"strings"
	"testing"
	"time"

	"github.com/vivaui/viva/gfx"

	"vivaterm/internal/store"
	"vivaterm/internal/terminal"
	"vivaterm/locales"
)

// TestFindScheduledFramePaintsCompletedHighlights drives a search long enough
// to span many frames. While it scans, the prompt must ask for the next frame;
// the frame that finishes the search must paint the newly found highlights
// without an extra manual Frame.
func TestFindScheduledFramePaintsCompletedHighlights(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg := store.Default()
	cfg.Language = "en"
	cfg.ConfirmClose = store.ConfirmNever
	cfg.ScrollbackMB = 64
	// Blank padding keeps the visible rows sparse enough for the offscreen
	// renderer's text-label budget while still filling the scrollback.
	line := strings.Repeat(" ", 400) + "needle"
	script := "yes '" + line + "' | head -n 12000; printf '\\033]0;DONE\\007'; printf 'END\\r\\n'; cat"
	w, s := openTest(t, cfg, "/bin/sh", "-c", script)
	view := w.active()
	if !pumpUntil(t, s, func() bool { return view.Session.Title() == "DONE" }) {
		t.Fatalf("setup output missing: %+v", view.Session.Scrollbar())
	}
	if err := s.Frame(); err != nil {
		t.Fatal(err)
	}
	// Start from the top so the oldest rows, which the search reaches last,
	// are the ones painted by the frame that finishes the scan.
	view.Session.Scroll(-1_000_000)
	if err := s.Frame(); err != nil {
		t.Fatal(err)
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
	st := view.Session.SearchStatus()
	if st.Searching {
		// The prompt must ask for the next frame; drive only scheduled frames
		// from here, with no manual Frame, until the search completes.
		if !s.Transitioning() {
			t.Fatal("find prompt did not request the next frame while searching")
		}
		// showSelectedMatch may have moved the viewport to the selected match;
		// put it back on the oldest rows before the scheduled frame paints.
		view.Session.Scroll(-1_000_000)
		for i := 0; i < 512 && view.Session.SearchStatus().Searching; i++ {
			if err := s.Advance(16 * time.Millisecond); err != nil {
				t.Fatal(err)
			}
		}
		st = view.Session.SearchStatus()
		if st.Searching {
			t.Fatalf("scheduled frames did not finish search: %+v", st)
		}
	} else {
		// Completed on the first frame: one manual paint puts the completed
		// highlights on the already scrolled top viewport.
		view.Session.Scroll(-1_000_000)
		if err := s.Frame(); err != nil {
			t.Fatal(err)
		}
		st = view.Session.SearchStatus()
	}
	if st.Searching || st.Total == 0 {
		t.Fatalf("scheduled frames did not finish search: %+v", st)
	}
	if _, ok := findNode(s, locales.FindPosition(st.Selected, st.Total), gfx.RoleStatus, 0); !ok {
		t.Fatalf("final frame did not repaint status %q", locales.FindPosition(st.Selected, st.Total))
	}
	cols, rows := view.Session.Size()
	spans := view.Session.SearchSpans(cols, rows)
	if len(spans) == 0 {
		t.Fatalf("no spans in top viewport after complete search: offset=%d total=%d", view.Session.Scrollbar().Offset, st.Total)
	}
	b := view.InnerBounds()
	cw, ch := view.CellSize()
	var target *terminal.SearchSpan
	for i := range spans {
		sp := spans[i]
		if sp.Selected || sp.Row < 0 || sp.Row >= rows {
			continue
		}
		// Stay left of the find prompt overlay.
		x := b.X + float32(sp.X0)*cw
		if x+2 >= w.prompt.bounds.X {
			continue
		}
		target = &sp
		break
	}
	if target == nil {
		t.Fatalf("no non-selected top span left of prompt %+v: spans=%+v", w.prompt.bounds, spans)
	}
	img, err := s.Image()
	if err != nil {
		t.Fatal(err)
	}
	px := img.RGBAAt(int(b.X+float32(target.X0)*cw+1), int(b.Y+float32(target.Row)*ch+1))
	if px.R != 0xff || px.G != 0xe0 || px.B != 0x82 {
		t.Fatalf("completed search highlight for span %+v = %+v, want yellow ffe082", *target, px)
	}
}
