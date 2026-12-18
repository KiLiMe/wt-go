package terminal

import (
	"time"

	"wtgo/internal/terminal/vt"
)

// Pointer coordinates are relative to the first cell, excluding pane padding.

func (s *Session) Pointer(action vt.MouseAction, button int, mods vt.Mods, x, y float32) error {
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
		return s.send(s.mouse.Encode(action, button, mods, x, y))
	}
	if button != vt.ButtonLeft && !s.selecting {
		return nil
	}
	col := min(s.cols-1, max(0, int(x)/s.cw))
	row := min(s.rows-1, max(0, int(y)/s.ch))
	ref, ok := s.screen.CellAt(col, row)
	if action == vt.MouseRelease && s.selecting {
		s.selecting = false
		if ok {
			s.gesture.Release(s.screen, &ref)
		} else {
			s.gesture.Release(s.screen, nil)
		}
		return nil
	}
	if !ok {
		return nil
	}
	switch action {
	case vt.MousePress:
		s.selecting = true
		if sel, ok := s.gesture.Press(s.screen, ref, float64(x), float64(y), uint64(time.Since(s.started))); ok {
			s.screen.SetSelection(&sel)
		} else {
			s.screen.SetSelection(nil)
		}
	case vt.MouseMotion:
		if s.selecting {
			geo := vt.Geometry{Columns: s.cols, CellWidth: s.cw, Height: s.rows * s.ch}
			if sel, ok := s.gesture.Drag(s.screen, ref, float64(x), float64(y), geo, mods&vt.ModAlt != 0); ok {
				s.screen.SetSelection(&sel)
			}
		}
	}
	return nil
}

func (s *Session) Selection() string { text, _ := s.screen.SelectionText(); return text }

func (s *Session) Wheel(rows int, mods vt.Mods, x, y float32) error {
	if !s.screen.MouseTracking() || mods&vt.ModShift != 0 {
		s.Scroll(rows)
		return nil
	}
	button := vt.WheelDown
	if rows < 0 {
		button = vt.WheelUp
		rows = -rows
	}
	s.mouse.Sync(s.screen, s.cols*s.cw, s.rows*s.ch, s.cw, s.ch, 0, 0, s.pressed != 0)
	for range min(rows, 64) {
		if err := s.send(s.mouse.Encode(vt.MousePress, button, mods, x, y)); err != nil {
			return err
		}
	}
	return nil
}
