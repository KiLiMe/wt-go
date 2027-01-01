// Package palette resolves terminal colors without depending on either renderer.
package palette

import (
	"strconv"
	"strings"

	"vivaterm/internal/store"
)

type ghosttyTheme struct {
	name   string
	colors [22]uint32
}

// Colors are the terminal's own colors, as programs see them.
type Colors struct {
	Background, Foreground, Cursor, Selection uint32
	Palette                                   [16]uint32
}

func parse(s string, fallback uint32) uint32 {
	s = strings.TrimSpace(s)
	if !strings.HasPrefix(s, "#") {
		return fallback
	}
	s = s[1:]
	switch len(s) {
	case 3, 4:
		s = string([]byte{s[0], s[0], s[1], s[1], s[2], s[2]})
	case 6, 8:
		s = s[:6]
	default:
		return fallback
	}
	n, err := strconv.ParseUint(s, 16, 24)
	if err != nil {
		return fallback
	}
	return uint32(n)
}

func Builtin(name string) (Colors, bool) {
	sc := builtin(name)
	if sc == nil {
		return Colors{}, false
	}
	c := Colors{Background: parse(sc.background, 0), Foreground: parse(sc.foreground, 0), Cursor: parse(sc.cursor, 0), Selection: parse(sc.selection, 0)}
	for i, v := range sc.palette {
		c.Palette[i] = parse(v, 0)
	}
	return c, true
}

// ResolveNamed resolves a scheme by name: a custom scheme overrides one of the
// same name that this program or Ghostty ships, and a name nothing knows
// reports false with the default colors. It is what a window theme named after
// a scheme needs, without pretending the terminal's own color scheme moved.
func ResolveNamed(s store.Settings, name string) (Colors, bool) {
	if strings.TrimSpace(name) == "" {
		return Colors{}, false
	}
	known := false
	var c Colors
	if b, ok := Builtin(name); ok {
		c, known = b, true
	} else {
		for _, g := range ghosttyThemes {
			if strings.EqualFold(g.name, name) {
				c = Colors{Background: g.colors[16], Foreground: g.colors[17], Cursor: g.colors[18], Selection: g.colors[20]}
				copy(c.Palette[:], g.colors[:16])
				known = true
				break
			}
		}
	}
	for _, sc := range s.Schemes {
		if !strings.EqualFold(sc.Name, name) {
			continue
		}
		if !known {
			// A custom scheme with no shipped twin starts from the dark default
			// and writes only the colors it names.
			c, _ = Builtin("Campbell")
			known = true
		}
		c.Background = parse(sc.Background, c.Background)
		c.Foreground = parse(sc.Foreground, c.Foreground)
		c.Cursor = parse(sc.Cursor, c.Cursor)
		c.Selection = parse(sc.Selection, c.Selection)
		for i := range min(len(sc.Palette), 16) {
			c.Palette[i] = parse(sc.Palette[i], c.Palette[i])
		}
		break
	}
	return c, known
}

func Resolve(s store.Settings) Colors {
	c, ok := Builtin(s.ColorScheme)
	if !ok {
		c, _ = Builtin("Campbell")
		if s.Theme == "light" {
			c.Background, c.Foreground, c.Cursor = 0xffffff, 0x202020, 0x202020
		}
		for _, g := range ghosttyThemes {
			if strings.EqualFold(g.name, s.ColorScheme) {
				c.Background, c.Foreground, c.Cursor, c.Selection = g.colors[16], g.colors[17], g.colors[18], g.colors[20]
				copy(c.Palette[:], g.colors[:16])
				break
			}
		}
	}
	for _, sc := range s.Schemes {
		if strings.EqualFold(sc.Name, s.ColorScheme) {
			c.Background = parse(sc.Background, c.Background)
			c.Foreground = parse(sc.Foreground, c.Foreground)
			c.Cursor = parse(sc.Cursor, c.Cursor)
			c.Selection = parse(sc.Selection, c.Selection)
			for i := range min(len(sc.Palette), 16) {
				c.Palette[i] = parse(sc.Palette[i], c.Palette[i])
			}
			break
		}
	}
	return c
}

func Names(settings store.Settings) []string {
	var names []string
	seen := map[string]bool{}
	add := func(name string) {
		key := strings.ToLower(name)
		if key != "" && !seen[key] {
			seen[key] = true
			names = append(names, name)
		}
	}
	for _, s := range settings.Schemes {
		add(s.Name)
	}
	for _, name := range BuiltinSchemes() {
		add(name)
	}
	for _, s := range ghosttyThemes {
		add(s.name)
	}
	return names
}

// Mark resolves a profile's optional color against the current scheme.
func Mark(value string, fallback uint32) uint32 { return parse(value, fallback) }
