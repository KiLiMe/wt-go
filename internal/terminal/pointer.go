package terminal

import (
	"time"

	"vivaterm/internal/terminal/vt"
)

// Pointer coordinates are relative to the first cell, excluding pane padding.

func (s *Session) clampPoint(x, y float32) (float32, float32) {
	if s.cols <= 0 || s.rows <= 0 || s.cw <= 0 || s.ch <= 0 {
		return 0, 0
	}
	maxX := float32(s.cols*s.cw) - 1
	maxY := float32(s.rows*s.ch) - 1
	return min(max(x, 0), maxX), min(max(y, 0), maxY)
}

func (s *Session) inGrid(x, y float32) bool {
	return s.cw > 0 && s.ch > 0 &&
		x >= 0 && y >= 0 &&
		x < float32(s.cols*s.cw) && y < float32(s.rows*s.ch)
}

func (s *Session) Pointer(action vt.MouseAction, button int, mods vt.Mods, x, y float32) error {
	if s.onPointer != nil {
		s.onPointer(action)
	}
	if s.screen.MouseTracking() && mods&vt.ModShift == 0 && !s.selecting {
		if action == vt.MousePress {
			s.pressed = button
		}
		if action == vt.MouseMotion {
			button = s.pressed
		}
		s.mouse.Sync(s.screen, s.cols*s.cw, s.rows*s.ch, s.cw, s.ch, 0, 0, s.pressed != 0)
		if action == vt.MouseRelease {
			s.pressed = 0
		}
		// A report in the pane's padding names the nearest cell inside the
		// grid, not a negative or past-the-end cell the program cannot use.
		rx, ry := s.clampPoint(x, y)
		return s.send(s.mouse.Encode(action, button, mods, rx, ry))
	}
	if button != vt.ButtonLeft && !s.selecting {
		return nil
	}
	// A press in the padding starts no selection at cell (0,0); a drag that
	// already began inside the grid continues along the nearest edge.
	if action == vt.MousePress && !s.inGrid(x, y) {
		return nil
	}
	if s.cols <= 0 || s.rows <= 0 || s.cw <= 0 || s.ch <= 0 {
		return nil
	}
	col := min(s.cols-1, max(0, int(x)/s.cw))
	row := min(s.rows-1, max(0, int(y)/s.ch))
	ref, ok := s.screen.CellAt(col, row)
	if action == vt.MouseRelease && s.selecting {
		extending := s.extending
		s.selecting, s.extending, s.selectingRect = false, false, false
		if !extending {
			if ok {
				s.gesture.Release(s.screen, &ref)
			} else {
				s.gesture.Release(s.screen, nil)
			}
		}
		return nil
	}
	if !ok {
		return nil
	}
	switch action {
	case vt.MousePress:
		s.selecting = true
		s.extending = false
		s.selectingRect = mods&vt.ModAlt != 0
		s.pointerX, s.pointerY = x, y
		if mods&vt.ModShift != 0 && s.screen.ExtendSelection(ref) {
			s.extending = true
			s.gesture.Reset(s.screen)
			return nil
		}
		if sel, ok := s.gesture.Press(s.screen, ref, float64(x), float64(y), uint64(time.Since(s.started))); ok {
			s.screen.SetSelection(&sel)
		} else {
			s.screen.SetSelection(nil)
		}
	case vt.MouseMotion:
		if s.selecting {
			s.pointerX, s.pointerY = x, y
			s.selectingRect = mods&vt.ModAlt != 0
			if s.extending {
				s.screen.ExtendSelection(ref)
				return nil
			}
			geo := vt.Geometry{Columns: s.cols, CellWidth: s.cw, Height: s.rows * s.ch}
			if sel, ok := s.gesture.Drag(s.screen, ref, float64(x), float64(y), geo, s.selectingRect); ok {
				s.screen.SetSelection(&sel)
			}
		}
	}
	return nil
}

// AutoscrollDir reports which way a selection drag past the grid edge asks to
// scroll: -1 above the grid, +1 below it, 0 inside or not selecting.
func (s *Session) AutoscrollDir() int {
	if !s.selecting {
		return 0
	}
	if s.extending {
		switch {
		case s.pointerY < 0:
			return -1
		case s.pointerY >= float32(s.rows*s.ch):
			return 1
		}
		return 0
	}
	return s.gesture.Autoscroll(s.screen)
}

// CanAutoscroll reports whether the viewport has somewhere to scroll toward
// dir; at an end the drag must stop ticking rather than reschedule frames.
func (s *Session) CanAutoscroll(dir int) bool {
	sb := s.Scrollbar()
	switch {
	case dir < 0:
		return sb.Offset > 0
	case dir > 0:
		return sb.Offset < sb.Total-sb.Len
	}
	return false
}

// AutoScrollTick scrolls one row in the drag's direction and extends the
// selection with the pointer's new position, keeping its anchor. It reports
// whether it scrolled and updated the selection.
func (s *Session) AutoScrollTick() bool {
	dir := s.AutoscrollDir()
	if dir == 0 || !s.CanAutoscroll(dir) {
		return false
	}
	col := min(s.cols-1, max(0, int(s.pointerX)/s.cw))
	row := min(s.rows-1, max(0, int(s.pointerY)/s.ch))
	if s.extending {
		before := s.Scrollbar().Offset
		s.screen.ScrollBy(dir)
		if s.Scrollbar().Offset == before {
			return false
		}
		if ref, ok := s.screen.CellAt(col, row); ok {
			s.screen.ExtendSelection(ref)
		}
		return true
	}
	// Ghostty's auto-tick event performs the viewport scroll itself; calling
	// ScrollBy as well would move two rows per 40 ms step.
	before := s.Scrollbar().Offset
	geo := vt.Geometry{Columns: s.cols, CellWidth: s.cw, Height: s.rows * s.ch}
	if sel, ok := s.gesture.Tick(s.screen, col, row, float64(s.pointerX), float64(s.pointerY), geo, s.selectingRect); ok {
		s.screen.SetSelection(&sel)
	}
	return s.Scrollbar().Offset != before
}

// CancelPointer ends any in-progress pointer drag without changing the
// selection the user already made.
func (s *Session) CancelPointer() {
	s.selecting, s.extending, s.selectingRect = false, false, false
	s.pressed = 0
}

func (s *Session) Selection() string { text, _ := s.screen.SelectionText(); return text }

// Wheel handles a vertical wheel gesture in rows: a program tracking the
// mouse receives wheel reports, a full-screen program in alternate-scroll
// mode 1007 receives arrow keys, and otherwise the scrollback moves. Shift
// keeps the wheel for the terminal when the program tracks the mouse.
func (s *Session) Wheel(rows int, mods vt.Mods, x, y float32) error {
	if s.screen == nil || rows == 0 {
		return nil
	}
	if s.screen.MouseTracking() && mods&vt.ModShift == 0 {
		return s.WheelAxis(rows, false, mods, x, y)
	}
	if s.screen.AltScreen() && s.screen.Mode(vt.ModeAltScroll) {
		return s.AltScroll(rows)
	}
	s.Scroll(rows)
	return nil
}

// WheelAxis sends wheel reports for one axis to a program that tracks the
// mouse: buttons 4/5 vertically and 6/7 horizontally. rows' sign is positive
// down or right, matching Viva's scroll deltas.
func (s *Session) WheelAxis(rows int, horizontal bool, mods vt.Mods, x, y float32) error {
	if s.screen == nil || s.mouse == nil || rows == 0 {
		return nil
	}
	direction := 1
	if rows < 0 {
		direction = -1
		rows = -rows
	}
	button := vt.WheelDown
	if horizontal {
		button = vt.WheelRight
		if direction < 0 {
			button = vt.WheelLeft
		}
	} else if direction < 0 {
		button = vt.WheelUp
	}
	s.mouse.Sync(s.screen, s.cols*s.cw, s.rows*s.ch, s.cw, s.ch, 0, 0, s.pressed != 0)
	rx, ry := s.clampPoint(x, y)
	for range min(rows, 64) {
		if err := s.send(s.mouse.Encode(vt.MousePress, button, mods, rx, ry)); err != nil {
			return err
		}
	}
	return nil
}
