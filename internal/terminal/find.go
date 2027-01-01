package terminal

import (
	"time"

	"vivaterm/internal/terminal/vt"
)

// SearchStatus is how a search of the terminal goes: what it looks for, how
// many matches were found so far, which one is selected (1-based, 0 none), and
// whether the scrollback still has more to scan.
type SearchStatus struct {
	Text            string
	Total, Selected int
	Searching       bool
}

// SearchSpan is a match's cells in the viewport: row y from column x0 to x1
// inclusive, selected when it is the selected match.
type SearchSpan struct {
	Row, X0, X1 int
	Selected    bool
}

// searchBudget bounds what one frame spends scanning the scrollback; a long
// scrollback continues in the frames after it.
const searchBudget = 3 * time.Millisecond

// Find starts or updates the terminal's search. The search highlights matches
// without touching the terminal's selection: copying and the pointer selection
// stay the user's own. An empty query ends the search and its highlights.
func (s *Session) Find(query string) error {
	if query == "" {
		s.endSearch()
		return nil
	}
	if s.search == nil {
		search, err := vt.NewSearch(s.screen)
		if err != nil {
			return err
		}
		s.search = search
	}
	if s.searchStatus.Text == query {
		return nil
	}
	s.search.SetText(query)
	s.searchStatus = SearchStatus{Text: query, Searching: true}
	s.searchPick = true
	s.searchBuf = s.searchBuf[:0]
	s.searchSpans = s.searchSpans[:0]
	return nil
}

// EndSearch ends the search and clears its highlights; the terminal's own
// selection is left as the user left it.
func (s *Session) EndSearch() { s.endSearch() }

func (s *Session) endSearch() {
	if s.search != nil {
		s.search.Free()
		s.search = nil
	}
	s.searchStatus = SearchStatus{}
	s.searchPick = false
	s.searchBuf = s.searchBuf[:0]
	s.searchSpans = s.searchSpans[:0]
}

// SearchStatus returns the search's state, reading it from the live search.
func (s *Session) SearchStatus() SearchStatus {
	if s.search != nil {
		s.updateSearchStatus()
	}
	return s.searchStatus
}

// NextMatch selects the next match toward older output, or toward newer
// output when back, wrapping around, and scrolls it into the middle of the
// viewport when it is not fully visible. It never changes the user's
// selection.
func (s *Session) NextMatch(back bool) {
	if s.search == nil {
		return
	}
	s.searchPick = false
	if !s.search.Select(back) {
		s.updateSearchStatus()
		return
	}
	s.showSelectedMatch()
	s.updateSearchStatus()
}

func (s *Session) showSelectedMatch() {
	if s.search == nil {
		return
	}
	match, ok := s.search.SelectedMatch()
	if !ok {
		return
	}
	a, b := match.Ends()
	_, rows := s.screen.Size()
	_, y0, ok0 := s.viewportCell(a)
	_, y1, ok1 := s.viewportCell(b)
	if ok0 && ok1 && y0 >= 0 && y0 < rows && y1 >= 0 && y1 < rows {
		return
	}
	if row, ok := s.screen.ScreenRow(a); ok {
		s.screen.ScrollToRow(row - rows/2)
	}
}

// viewportCell returns a cell's column and viewport row even when the cell is
// above or below the viewport. ViewportPoint stops at the active screen page
// and reports shown=false outside it; screen coordinates plus the scrollbar's
// viewport origin cover scrollback endpoints of wrapped matches too.
func (s *Session) viewportCell(ref *vt.GridRef) (x, y int, ok bool) {
	if x, y, shown := s.screen.ViewportPoint(ref); shown {
		return x, y, true
	}
	// The screen coordinate carries the row across scrollback; its column is
	// not the viewport column, and callers only use x when the cell itself is
	// shown, so an outside cell only needs the row.
	row, found := s.screen.ScreenRow(ref)
	if !found {
		return 0, 0, false
	}
	return 0, row - int(s.screen.Scrollbar().Offset), true
}

func sameSelection(a, b *vt.Selection) bool {
	a0, a1 := a.Ends()
	b0, b1 := b.Ends()
	return *a0 == *b0 && *a1 == *b1
}

// expandWideRow widens a match's visible row to cover both halves of a wide
// character when its edge lands on one.
func (s *Session) expandWideRow(y, x0, x1, cols int) (int, int) {
	if x1 < cols-1 && s.screen.CellWide(x1, y) == vt.WideChar {
		x1++
	}
	if x0 > 0 && s.screen.CellWide(x0, y) == vt.SpacerTail {
		x0--
	}
	return x0, x1
}

// driveSearch advances the search for a frame and refreshes its status,
// selecting the newest match once one is found.
func (s *Session) driveSearch() {
	if s.search == nil {
		return
	}
	s.search.Feed()
	deadline := time.Now().Add(searchBudget)
	for {
		status := s.search.Tick()
		if status == vt.SearchComplete {
			break
		}
		if status == vt.SearchFeedRequired {
			s.search.Feed()
		}
		if time.Now().After(deadline) {
			break
		}
	}
	if s.searchPick && s.search.Total() > 0 {
		s.searchPick = false
		if s.search.Select(false) {
			s.showSelectedMatch()
		}
	}
	s.updateSearchStatus()
}

func (s *Session) updateSearchStatus() {
	st := s.searchStatus
	st.Total = 0
	st.Selected = 0
	st.Searching = false
	if s.search != nil {
		st.Total = s.search.Total()
		st.Searching = s.search.Status() != vt.SearchComplete
		if i, ok := s.search.Selected(); ok {
			st.Selected = i + 1
		}
	}
	s.searchStatus = st
}

// Matches returns the selected match's 1-based index, the total found so far,
// and whether the search still has scrollback to scan. It advances a bounded
// slice of the search so callers can drive it without painting.
func (s *Session) Matches() (index, total int, pending bool) {
	if s.search == nil {
		return 0, 0, false
	}
	s.driveSearch()
	return s.searchStatus.Selected, s.searchStatus.Total, s.searchStatus.Searching
}

// SearchSpans returns the matches on the pages the current viewport shows, for
// painting all-match highlights. Matches that wrap across viewport edges are
// clipped to the rows and columns shown. The returned slice is reused by the
// next call.
func (s *Session) SearchSpans(cols, rows int) []SearchSpan {
	s.searchSpans = s.searchSpans[:0]
	if s.search == nil || s.searchStatus.Total == 0 || cols <= 0 || rows <= 0 {
		return s.searchSpans
	}
	s.search.Feed()
	s.searchBuf = s.search.ViewportMatches(s.searchBuf)
	var selectedMatch *vt.Selection
	if m, ok := s.search.SelectedMatch(); ok {
		selectedMatch = &m
	}
	appendClipped := func(m *vt.Selection) {
		a, b := m.Ends()
		x0, y0, ok0 := s.viewportCell(a)
		x1, y1, ok1 := s.viewportCell(b)
		if !ok0 || !ok1 {
			return
		}
		if y0 > y1 || (y0 == y1 && x0 > x1) {
			x0, y0, x1, y1 = x1, y1, x0, y0
		}
		if y0 == y1 {
			if y0 < 0 || y0 >= rows {
				return
			}
			rx0, rx1 := max(x0, 0), min(x1, cols-1)
			if rx0 > rx1 {
				return
			}
			rx0, rx1 = s.expandWideRow(y0, rx0, rx1, cols)
			s.searchSpans = append(s.searchSpans, SearchSpan{Row: y0, X0: rx0, X1: rx1, Selected: selectedMatch != nil && sameSelection(m, selectedMatch)})
			return
		}
		top, bottom := max(y0, 0), min(y1, rows-1)
		if top > bottom {
			return
		}
		selected := selectedMatch != nil && sameSelection(m, selectedMatch)
		for y := top; y <= bottom; y++ {
			rowX0, rowX1 := 0, cols-1
			if y == y0 {
				rowX0 = max(x0, 0)
			}
			if y == y1 {
				rowX1 = min(x1, cols-1)
			}
			if rowX0 > rowX1 {
				continue
			}
			rowX0, rowX1 = s.expandWideRow(y, rowX0, rowX1, cols)
			s.searchSpans = append(s.searchSpans, SearchSpan{Row: y, X0: rowX0, X1: rowX1, Selected: selected})
		}
	}
	for i := range s.searchBuf {
		appendClipped(&s.searchBuf[i])
	}
	return s.searchSpans
}
