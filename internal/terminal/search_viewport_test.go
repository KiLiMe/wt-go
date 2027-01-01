//go:build linux || darwin

package terminal

import (
	"errors"
	"os"
	"strings"
	"testing"

	"vivaterm/internal/terminal/native"
	"vivaterm/internal/terminal/vt"
)

func loadSearchVT(t *testing.T) {
	t.Helper()
	path, err := native.Find()
	if errors.Is(err, os.ErrNotExist) && os.Getenv("VIVATERM_GHOSTTY_VT") == "" {
		t.Skip(err)
	}
	if err != nil {
		t.Fatal(err)
	}
	if err := vt.Load(path); err != nil {
		t.Fatal(err)
	}
}

func searchFixture(t *testing.T, cols, rows int, content string) (*Session, *vt.Terminal) {
	t.Helper()
	loadSearchVT(t)
	term, err := vt.NewTerminal(cols, rows, vt.Effects{})
	if err != nil {
		t.Fatal(err)
	}
	if err := term.Resize(cols, rows, 8, 16); err != nil {
		term.Free()
		t.Fatal(err)
	}
	if content != "" {
		term.Write([]byte(content))
	}
	s := &Session{screen: term}
	t.Cleanup(func() {
		s.EndSearch()
		term.Free()
	})
	return s, term
}

func paceSearch(t *testing.T, s *Session) SearchStatus {
	t.Helper()
	for i := 0; i < 1000; i++ {
		s.driveSearch()
		st := s.SearchStatus()
		if !st.Searching {
			return st
		}
	}
	t.Fatal("search did not finish")
	return SearchStatus{}
}

func TestSearchSpansLongWrappedMatchClipsToViewport(t *testing.T) {
	content := strings.Repeat("0123456789", 12) // 120 cells: 6 rows of 22
	s, term := searchFixture(t, 22, 5, content)
	if err := s.Find(content); err != nil {
		t.Fatal(err)
	}
	st := paceSearch(t, s)
	if st.Total != 1 || st.Selected != 1 {
		t.Fatalf("status = %+v, want one selected match", st)
	}
	// showSelectedMatch scrolls the match start into view, so the viewport is
	// at the top and the match's last row is below it.
	if off := term.Scrollbar().Offset; off != 0 {
		t.Fatalf("viewport offset = %d, want 0 after showing match start", off)
	}
	spans := s.SearchSpans(22, 5)
	if len(spans) != 5 {
		t.Fatalf("spans = %+v, want all 5 viewport rows", spans)
	}
	for i, sp := range spans {
		if !sp.Selected {
			t.Fatalf("span %d not selected: %+v", i, sp)
		}
		if sp.Row != i || sp.X0 != 0 || sp.X1 != 21 {
			t.Fatalf("span %d = %+v, want row %d full width 0..21 (end below viewport)", i, sp, i)
		}
	}
}

func TestSearchSpansPartialAndFullViewportCoverage(t *testing.T) {
	// 120 cells: 6 rows. Scrolled one row down, the match starts above the
	// viewport and ends visibly at row 4, column 9.
	partialContent := strings.Repeat("0123456789", 12)
	s, term := searchFixture(t, 22, 5, partialContent)
	if err := s.Find(partialContent); err != nil {
		t.Fatal(err)
	}
	paceSearch(t, s)
	term.ScrollToRow(1)
	spans := s.SearchSpans(22, 5)
	if len(spans) != 5 {
		t.Fatalf("partial spans = %+v, want 5 rows", spans)
	}
	for i, sp := range spans {
		if !sp.Selected || sp.Row != i || sp.X0 != 0 {
			t.Fatalf("partial span %d = %+v", i, sp)
		}
		wantX1 := 21
		if i == 4 {
			wantX1 = 9
		}
		if sp.X1 != wantX1 {
			t.Fatalf("partial span %d X1 = %d, want %d (start above viewport, end visible)", i, sp.X1, wantX1)
		}
	}
	// showSelectedMatch sees the start above the viewport and scrolls back to
	// the match rather than leaving the partially hidden match where it is.
	s.showSelectedMatch()
	if off := term.Scrollbar().Offset; off != 0 {
		t.Fatalf("showSelectedMatch left offset=%d, want 0", off)
	}

	// A match longer than the viewport with both ends out of bounds: every
	// visible row is full width.
	coveringContent := strings.Repeat("abcdefghijklmnopqrstuvwxyz", 8) // 208 cells
	s2, term2 := searchFixture(t, 22, 5, coveringContent)
	if err := s2.Find(coveringContent); err != nil {
		t.Fatal(err)
	}
	paceSearch(t, s2)
	term2.ScrollToRow(2)
	spans = s2.SearchSpans(22, 5)
	if len(spans) != 5 {
		t.Fatalf("covering spans = %+v, want 5 rows", spans)
	}
	for i, sp := range spans {
		if !sp.Selected || sp.Row != i || sp.X0 != 0 || sp.X1 != 21 {
			t.Fatalf("covering span %d = %+v, want full width", i, sp)
		}
	}
}

func TestSearchSpansWideCharactersAcrossRows(t *testing.T) {
	// Four wide characters (8 cells) on a 6-column terminal: three fill row 0,
	// the fourth occupies columns 0-1 of row 1.
	s, _ := searchFixture(t, 6, 3, "中中中中")
	if err := s.Find("中中中中"); err != nil {
		t.Fatal(err)
	}
	st := paceSearch(t, s)
	if st.Total != 1 || st.Selected != 1 {
		t.Fatalf("wide status = %+v", st)
	}
	spans := s.SearchSpans(6, 3)
	if len(spans) != 2 {
		t.Fatalf("wide spans = %+v, want rows 0 and 1", spans)
	}
	if sp := spans[0]; sp.Row != 0 || sp.X0 != 0 || sp.X1 != 5 || !sp.Selected {
		t.Fatalf("wide row 0 = %+v, want full width selected", sp)
	}
	if sp := spans[1]; sp.Row != 1 || sp.X0 != 0 || sp.X1 != 1 || !sp.Selected {
		t.Fatalf("wide row 1 = %+v, want columns 0..1 selected (tail included)", sp)
	}

	// A match that ends on a wide character includes its spacer tail even on
	// a single row.
	s2, _ := searchFixture(t, 10, 3, "a中b")
	if err := s2.Find("中"); err != nil {
		t.Fatal(err)
	}
	paceSearch(t, s2)
	span := s2.SearchSpans(10, 3)
	if len(span) != 1 || span[0].X0 != 1 || span[0].X1 != 2 {
		t.Fatalf("wide single span = %+v, want columns 1..2", span)
	}
}

func TestSearchSpansScrollbackColumns(t *testing.T) {
	// Each line has a prefix before the match; once the viewport is at the
	// top the visible matches live on scrollback pages, where their columns
	// must still be reported rather than falling back to column zero.
	content := strings.Repeat("ab needle\r\n", 20)
	s, term := searchFixture(t, 22, 5, content)
	if err := s.Find("needle"); err != nil {
		t.Fatal(err)
	}
	st := paceSearch(t, s)
	if st.Total < 20 {
		t.Fatalf("total = %d, want at least 20 matches", st.Total)
	}
	term.ScrollToTop()
	spans := s.SearchSpans(22, 5)
	if len(spans) == 0 {
		t.Fatal("no top scrollback spans")
	}
	for _, sp := range spans {
		if sp.X0 != 3 || sp.X1 != 8 {
			t.Fatalf("scrollback span = %+v, want match at columns 3..8", sp)
		}
	}
}
