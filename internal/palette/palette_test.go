package palette

import (
	"testing"

	"vivaterm/internal/store"
)

func TestSchemes(t *testing.T) {
	if len(ghosttyThemes) != 617 || len(BuiltinSchemes()) != 7 {
		t.Fatal("incomplete palette catalog")
	}
	s := store.Default()
	s.ColorScheme = "campbell"
	s.Schemes = []store.Scheme{{Name: "Campbell", Background: "#abc", Palette: []string{"#345678"}}}
	colors := Resolve(s)
	if colors.Background != 0xaabbcc || colors.Palette[0] != 0x345678 || colors.Palette[1] != 0xc50f1f {
		t.Fatalf("overrides: %+v", colors)
	}
	s.ColorScheme = "Dracula"
	if Resolve(s).Background == 0x0c0c0c {
		t.Fatal("missing Ghostty palette")
	}
}
