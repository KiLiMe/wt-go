//go:build linux || darwin

package terminal

import (
	"strings"
	"testing"
	"time"

	"vivaterm/internal/terminal/pty"
	"vivaterm/internal/terminal/vt"
)

func TestSearchStatusSpansAndShowSelected(t *testing.T) {
	script := "i=0; while [ $i -lt 60 ]; do " +
		"if [ $((i%5)) -eq 0 ]; then printf 'needle row %s\\r\\n' \"$i\"; else printf 'plain row %s\\r\\n' \"$i\"; fi; " +
		"i=$((i+1)); done; printf 'DONE\\r\\n'; cat"
	s, err := Start(pty.Options{Path: "/bin/sh", Args: []string{"sh", "-c", script}}, func() {})
	if err != nil {
		t.Skipf("shell unavailable: %v", err)
	}
	defer s.Close()
	waitContent(t, s, "DONE")
	if err := s.Find("needle"); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for {
		_, total, busy := s.Matches()
		if !busy {
			if total != 12 {
				t.Fatalf("search total = %d, want 12", total)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("search did not finish")
		}
		time.Sleep(time.Millisecond)
	}
	st := s.SearchStatus()
	if st.Text != "needle" || st.Total != 12 || st.Selected == 0 || st.Searching {
		t.Fatalf("status = %+v", st)
	}
	cols, rows := s.Size()
	spans := s.SearchSpans(cols, rows)
	if len(spans) == 0 {
		t.Fatal("no viewport spans")
	}
	// Select older matches until the viewport scrolls; NextMatch must scroll
	// the selected match to the middle of the viewport.
	scrolled := false
	var selRow int
	for i := 0; i < 16; i++ {
		before := s.Scrollbar().Offset
		s.NextMatch(false)
		spans = s.SearchSpans(cols, rows)
		selRow = -1
		for _, sp := range spans {
			if sp.Selected {
				selRow = sp.Row
			}
		}
		if s.Scrollbar().Offset != before {
			scrolled = true
			break
		}
	}
	if !scrolled {
		t.Fatal("selecting older matches never scrolled the viewport")
	}
	if selRow < 0 {
		t.Fatalf("selected match is not visible after show: spans=%+v", spans)
	}
	if selRow != rows/2 && selRow != rows/2-1 && selRow != rows/2+1 {
		t.Fatalf("selected match row = %d, want near viewport middle %d", selRow, rows/2)
	}
}

func TestSearchLeavesUserSelectionAlone(t *testing.T) {
	script := "printf 'alpha needle beta\\r\\n'; cat"
	s, err := Start(pty.Options{Path: "/bin/sh", Args: []string{"sh", "-c", script}}, func() {})
	if err != nil {
		t.Skipf("shell unavailable: %v", err)
	}
	defer s.Close()
	waitContent(t, s, "alpha needle beta")
	// Select "alpha" with the pointer.
	if err := s.Pointer(vt.MousePress, vt.ButtonLeft, 0, 1, 8); err != nil {
		t.Fatal(err)
	}
	if err := s.Pointer(vt.MouseMotion, vt.ButtonNone, 0, 5*8-1, 8); err != nil {
		t.Fatal(err)
	}
	if err := s.Pointer(vt.MouseRelease, vt.ButtonLeft, 0, 5*8-1, 8); err != nil {
		t.Fatal(err)
	}
	selected := s.Selection()
	if !strings.Contains(selected, "alpha") {
		t.Fatalf("setup selection = %q", selected)
	}
	if err := s.Find("needle"); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 1000; i++ {
		if _, _, busy := s.Matches(); !busy {
			break
		}
	}
	s.NextMatch(false)
	if got := s.Selection(); got != selected {
		t.Fatalf("search changed user selection %q -> %q", selected, got)
	}
	if err := s.Find(""); err != nil {
		t.Fatal(err)
	}
	if got := s.Selection(); got != selected {
		t.Fatalf("closing search changed user selection %q -> %q", selected, got)
	}
	if st := s.SearchStatus(); st.Text != "" || st.Total != 0 {
		t.Fatalf("search status after close = %+v", st)
	}
}
