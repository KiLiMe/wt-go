package terminal

import (
	"vivaterm/internal/palette"
	"vivaterm/internal/terminal/vt"
)

func rgb(c uint32) vt.RGB { return vt.RGB{R: uint8(c >> 16), G: uint8(c >> 8), B: uint8(c)} }
func (s *Session) SetColors(colors palette.Colors) {
	defaults := s.screen.Colors(true)
	cursor := rgb(colors.Cursor)
	for i, c := range colors.Palette {
		defaults.Palette[i] = rgb(c)
	}
	s.screen.SetColors(rgb(colors.Foreground), rgb(colors.Background), &cursor, &defaults.Palette)
}

func (s *Session) SetCursor(shape string, blink bool) {
	style := vt.CursorBar
	switch shape {
	case "block":
		style = vt.CursorBlock
	case "underline":
		style = vt.CursorUnderline
	}
	s.screen.SetDefaultCursor(style, blink)
}
