//go:build linux || darwin

package vt

import (
	"strings"
	"testing"
)

func TestViewportPointOutsideViewport(t *testing.T) {
	loadLib(t)
	term, err := NewTerminal(22, 5, Effects{})
	if err != nil {
		t.Fatal(err)
	}
	defer term.Free()
	if err := term.Resize(22, 5, 8, 16); err != nil {
		t.Fatal(err)
	}
	text := strings.Repeat("0123456789", 12)
	term.Write([]byte(text))
	searchFor := func() *Search {
		s, err := NewSearch(term)
		if err != nil {
			t.Fatal(err)
		}
		s.SetText(text)
		s.Feed()
		for i := 0; i < 100; i++ {
			if s.Tick() == SearchComplete {
				break
			}
			s.Feed()
		}
		if !s.Select(false) {
			t.Fatal("whole wrapped string did not match")
		}
		return s
	}

	// At the bottom the start is above the viewport (shown=false); the end is
	// on viewport row 4, column 9.
	term.ScrollToBottom()
	s := searchFor()
	defer s.Free()
	if total := s.Total(); total != 1 {
		t.Fatalf("matches = %d, want 1", total)
	}
	m, ok := s.SelectedMatch()
	if !ok {
		t.Fatal("no selected match")
	}
	a, b := m.Ends()
	if _, _, shown := term.ViewportPoint(a); shown {
		t.Fatalf("match start above the viewport reported shown: %+v", a)
	}
	if x, y, shown := term.ViewportPoint(b); !shown || x != 9 || y != 4 {
		t.Fatalf("match end at bottom = (%d,%d,shown=%v), want (9,4,shown=true)", x, y, shown)
	}
	if y, found := term.ScreenRow(a); !found || y != 0 {
		t.Fatalf("screen row for match start = (%d,found=%v), want row 0", y, found)
	}
	s.Free()

	// At the top the start is visible; the end lies on the next screen row
	// below the viewport and keeps its coordinate but must report shown=false.
	term.ScrollToTop()
	s = searchFor()
	m, ok = s.SelectedMatch()
	if !ok {
		t.Fatal("no selected match at top")
	}
	a, b = m.Ends()
	if x, y, shown := term.ViewportPoint(a); !shown || x != 0 || y != 0 {
		t.Fatalf("match start at top = (%d,%d,shown=%v), want (0,0,shown=true)", x, y, shown)
	}
	if x, y, shown := term.ViewportPoint(b); shown || x != 9 || y != 5 {
		t.Fatalf("match end below the viewport = (%d,%d,shown=%v), want (9,5,shown=false)", x, y, shown)
	}
	if y, found := term.ScreenRow(b); !found || y != 5 {
		t.Fatalf("screen row for match end = (%d,found=%v), want row 5", y, found)
	}
}

func TestCellWideOutOfBoundsIsNarrow(t *testing.T) {
	loadLib(t)
	term, err := NewTerminal(10, 3, Effects{})
	if err != nil {
		t.Fatal(err)
	}
	defer term.Free()
	if err := term.Resize(10, 3, 8, 16); err != nil {
		t.Fatal(err)
	}
	term.Write([]byte("中a"))
	if got := term.CellWide(0, 0); got != WideChar {
		t.Fatalf("CellWide(0,0) = %v, want WideChar", got)
	}
	if got := term.CellWide(1, 0); got != SpacerTail {
		t.Fatalf("CellWide(1,0) = %v, want SpacerTail", got)
	}
	for _, p := range [][2]int{{-1, 0}, {0, -1}, {10, 0}, {0, 3}, {-1, -1}, {99, 99}} {
		if got := term.CellWide(p[0], p[1]); got != Narrow {
			t.Fatalf("CellWide(%d,%d) = %v, want Narrow out of bounds", p[0], p[1], got)
		}
	}
}
