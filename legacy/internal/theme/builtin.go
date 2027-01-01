package theme

import (
	"github.com/egoist/mygo/plugins/terminal"
	myui "github.com/egoist/mygo/ui"

	"vivaterm/internal/palette"
)

func builtin(name string) *terminal.Theme {
	colors, ok := palette.Builtin(name)
	if !ok {
		return nil
	}
	rgb := func(c uint32) myui.Color { return myui.RGB(uint8(c>>16), uint8(c>>8), uint8(c)) }
	t := &terminal.Theme{Background: rgb(colors.Background), Foreground: rgb(colors.Foreground), Cursor: rgb(colors.Cursor), Selection: rgb(colors.Selection)}
	for i, c := range colors.Palette {
		t.Palette[i] = rgb(c)
	}
	return t
}
func BuiltinSchemes() []string { return palette.BuiltinSchemes() }
