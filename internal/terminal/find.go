package terminal

import (
	"time"

	"wtgo/internal/terminal/vt"
)

// Find keeps the native search tied to the lifetime of its terminal.

func (s *Session) Find(query string) error {
	if s.search != nil {
		s.search.Free()
		s.search = nil
	}
	s.screen.SetSelection(nil)
	if query == "" {
		return nil
	}
	search, err := vt.NewSearch(s.screen)
	if err != nil {
		return err
	}
	s.search = search
	search.SetText(query)
	return nil
}

func (s *Session) NextMatch(back bool) {
	if s.search == nil || !s.search.Select(back) {
		return
	}
	match, ok := s.search.SelectedMatch()
	if !ok {
		return
	}
	a, b := match.Ends()
	_, first, shown := s.screen.ViewportPoint(a)
	_, last, endShown := s.screen.ViewportPoint(b)
	if !shown || !endShown || first >= s.rows || last >= s.rows {
		if row, ok := s.screen.ScreenRow(a); ok {
			s.screen.ScrollToRow(row - s.rows/2)
		}
	}
	s.screen.SetSelection(&match)
}

// Matches limits work per frame so long scrollback never blocks the UI loop.

func (s *Session) Matches() (index, total int, pending bool) {
	if s.search == nil {
		return 0, 0, false
	}
	deadline := time.Now().Add(3 * time.Millisecond)
	s.search.Feed()
	for time.Now().Before(deadline) {
		status := s.search.Tick()
		if status == vt.SearchComplete {
			break
		}
		if status == vt.SearchFeedRequired {
			s.search.Feed()
		}
	}
	total = s.search.Total()
	if _, ok := s.search.Selected(); !ok && total > 0 {
		s.NextMatch(false)
	}
	if n, ok := s.search.Selected(); ok {
		index = n + 1
	}
	return index, total, s.search.Status() != vt.SearchComplete
}
