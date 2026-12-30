package terminal

import "strconv"

// AltScreen reports whether the alternate screen is active.
func (s *Session) AltScreen() bool {
	return s.screen != nil && s.screen.AltScreen()
}

// SelectAll selects the screen and its scrollback, returning the selected
// text. As main's Select All, it includes the scrollback.
func (s *Session) SelectAll() string {
	if s.screen == nil {
		return ""
	}
	if sel, ok := s.screen.SelectAll(); ok {
		s.screen.SetSelection(&sel)
	}
	text, _ := s.screen.SelectionText()
	return text
}

// ClearScreen clears the scrollback and the screen above the cursor's line,
// moving the cursor to the top of its line, as main's Clear Terminal does.
// The alternate screen belongs to a full-screen program and is left alone.
func (s *Session) ClearScreen() bool {
	if s.screen == nil || s.screen.AltScreen() {
		return false
	}
	s.screen.SetSelection(nil)
	s.screen.ScrollToBottom()
	x, y := s.screen.Cursor()
	seq := "[3J"
	if y > 0 {
		// Delete the rows above the cursor from the top, then move the
		// cursor back to its line, now the first row.
		seq += "[H[" + strconv.Itoa(y) + "M[1;" + strconv.Itoa(x+1) + "H"
	}
	s.screen.Write([]byte(seq))
	if s.process != nil {
		// ConPTY's console has its own screen, which must clear too or its
		// next frames draw the prompt where it used to be.
		_ = s.process.ClearScreen()
	}
	return true
}
