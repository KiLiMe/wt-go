package terminal

import (
	"strconv"

	"vivaterm/internal/terminal/vt"
)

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

// ScrollPage scrolls the main screen's scrollback by pages, using the same
// page size as the legacy terminal (all rows but the cursor's), and reports
// whether the main screen took the scroll. A full-screen program's alternate
// screen has no scrollback to move.
func (s *Session) ScrollPage(pages int) bool {
	if s.screen == nil || s.screen.AltScreen() {
		return false
	}
	_, rows := s.Size()
	s.Scroll(pages * max(rows-1, 1))
	return true
}

// ScrollToTop scrolls the main screen to the top of the scrollback and reports
// whether it did. The alternate screen is left to the program.
func (s *Session) ScrollToTop() bool {
	if s.screen == nil || s.screen.AltScreen() {
		return false
	}
	s.screen.ScrollToTop()
	return true
}

// ScrollToBottom scrolls the main screen back to the active screen and reports
// whether it did. The alternate screen is left to the program.
func (s *Session) ScrollToBottom() bool {
	if s.screen == nil || s.screen.AltScreen() {
		return false
	}
	s.screen.ScrollToBottom()
	return true
}

// AltScroll sends arrow keys for a wheel notch when a full-screen program
// enabled alternate scroll (DEC mode 1007), as the legacy terminal did. Wheel
// modifiers are not applied to the arrow, matching Ghostty's alternate scroll.
func (s *Session) AltScroll(rows int) error {
	if s.screen == nil || s.keys == nil || rows == 0 {
		return nil
	}
	key, count := vt.KeyArrowDown, rows
	if rows < 0 {
		key, count = vt.KeyArrowUp, -rows
	}
	s.keys.Sync(s.screen, false)
	for range count {
		if err := s.send(s.keys.Encode(vt.KeyEvent{Action: vt.KeyPress, Key: key})); err != nil {
			return err
		}
	}
	return nil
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
