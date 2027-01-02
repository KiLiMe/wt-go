package desktop

import (
	"math"
	"strconv"
	"strings"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"

	"vivaterm/internal/palette"
	"vivaterm/internal/store"
)

// uiThemes are the scheme names the appearance page offers for the window's
// own theme, in the order it lists them. Any scheme a setting names is a
// theme; these are the ones the page suggests.
var uiThemes = []string{
	"Nord",
	"Catppuccin Mocha",
	"Catppuccin Latte",
	"Gruvbox Dark",
	"Gruvbox Light",
	"Rose Pine",
	"Rose Pine Dawn",
	"Kanagawa Wave",
	"Dracula",
	"Solarized Dark",
	"Solarized Light",
}

// chrome is the window's own palette: the surfaces, text and accents of the
// strip, dialogs and the settings page. It is separate from the terminal's
// colors so that a light window may hold a dark terminal without a seam.
type chrome struct {
	dark       bool
	background gfx.Color
	text       gfx.Color
	muted      gfx.Color
	surface    gfx.Color
	card       gfx.Color
	cardLine   gfx.Color
	hover      gfx.Color
	pressed    gfx.Color
	border     gfx.Color
	line       gfx.Color
	accent     gfx.Color
	accentText gfx.Color
	danger     gfx.Color
	warning    gfx.Color
	selection  gfx.Color
	input      gfx.Color
	terminalBg gfx.Color
	terminalFg gfx.Color
}

// resolveChrome builds the window palette from the settings and the terminal
// colors the settings resolve to. The appearance names a neutral theme of the
// desktop; a scheme name takes the scheme's colors and derives the surfaces
// from them.
func resolveChrome(s store.Settings, colors palette.Colors) chrome {
	name := strings.ToLower(strings.TrimSpace(s.Theme))
	if name == "" || name == "system" || name == "light" || name == "dark" {
		dark := name == "dark" || (name != "light" && systemDark())
		var base gfx.Theme
		if dark {
			base = gfx.DarkTheme()
		} else {
			base = gfx.LightTheme()
		}
		return chrome{
			dark:       dark,
			background: base.Background,
			text:       base.Foreground,
			muted:      base.MutedForeground,
			surface:    base.Card,
			card:       base.Background.Mix(base.Foreground, .07),
			cardLine:   base.Border,
			hover:      base.Hover,
			pressed:    base.Background.Mix(base.Foreground, .12),
			border:     base.Border,
			line:       base.Background.Mix(base.Foreground, .14),
			accent:     base.Primary,
			accentText: base.PrimaryForeground,
			danger:     base.Danger,
			warning:    base.WarningColor(),
			selection:  base.Selection,
			input:      base.Input,
			terminalBg: gfx.RGB24(colors.Background),
			terminalFg: gfx.RGB24(colors.Foreground),
		}
	}
	// A scheme used as the window theme: resolve that scheme, falling back to
	// the terminal colors when nothing knows the name.
	schemeColors := colors
	if named, ok := palette.ResolveNamed(s, s.Theme); ok {
		schemeColors = named
	}
	bg, fg := gfx.RGB24(schemeColors.Background), gfx.RGB24(schemeColors.Foreground)
	cursor := gfx.RGB24(schemeColors.Cursor)
	accent := gfx.RGB24(schemeColors.Palette[4])
	if !isColored(accent) {
		accent = cursor
	}
	if !isColored(accent) {
		accent = fg
	}
	c := chrome{
		dark:       luminance(bg) < .5,
		background: bg,
		text:       fg,
		muted:      fg.Mix(bg, .38),
		card:       bg.Mix(fg, .07),
		cardLine:   bg.Mix(fg, .14),
		hover:      bg.Mix(fg, .22),
		pressed:    bg.Mix(fg, .28),
		border:     bg.Mix(fg, .32),
		line:       bg.Mix(fg, .14),
		accent:     accent,
		accentText: readableOn(accent, bg, fg),
		danger:     gfx.RGB(0xe5, 0x48, 0x4d),
		warning:    gfx.RGB(0xf5, 0x9e, 0x0b),
		selection:  accent.WithAlpha(.3),
		input:      bg.Mix(fg, .15),
		terminalBg: gfx.RGB24(colors.Background),
		terminalFg: gfx.RGB24(colors.Foreground),
	}
	// The strip stands out behind a tab that carries the terminal's own
	// background, so its surface is brighter than a card's.
	c.surface = bg.Mix(fg, .16)
	return c
}

func systemDark() bool {
	return app.SystemAppearance() != app.AppearanceLight
}

func isColored(c gfx.Color) bool {
	hi, lo := c.Red, c.Red
	for _, v := range [2]float32{c.Green, c.Blue} {
		hi, lo = max(hi, v), min(lo, v)
	}
	return (hi-lo)*255 > 24
}

// readableOn picks the background or the text color, whichever reads better
// on top of c.
func readableOn(c, bg, fg gfx.Color) gfx.Color {
	if contrast(c, bg) >= contrast(c, fg) {
		return bg
	}
	return fg
}

func contrast(a, b gfx.Color) float64 {
	la, lb := luminance(a), luminance(b)
	if la < lb {
		la, lb = lb, la
	}
	return (la + .05) / (lb + .05)
}

func luminance(c gfx.Color) float64 {
	return .2126*linear(c.Red) + .7152*linear(c.Green) + .0722*linear(c.Blue)
}

func linear(v float32) float64 {
	f := float64(v)
	if f <= .04045 {
		return f / 12.92
	}
	return math.Pow((f+.055)/1.055, 2.4)
}

// withAlpha multiplies a color's alpha by factor, preserving any alpha the
// color already carries from the window opacity.
func withAlpha(c gfx.Color, factor float32) gfx.Color {
	c.Alpha *= factor
	return c
}

// withOpacity scales every color's alpha by the window's opacity.
func (c chrome) withOpacity(opacity float64) chrome {
	if opacity >= 1 || opacity <= 0 {
		return c
	}
	o := float32(opacity)
	fade := func(v gfx.Color) gfx.Color { v.Alpha *= o; return v }
	c.background, c.text, c.muted = fade(c.background), fade(c.text), fade(c.muted)
	c.surface, c.card, c.cardLine = fade(c.surface), fade(c.card), fade(c.cardLine)
	c.hover, c.pressed, c.border, c.line = fade(c.hover), fade(c.pressed), fade(c.border), fade(c.line)
	c.accent, c.accentText, c.danger, c.warning = fade(c.accent), fade(c.accentText), fade(c.danger), fade(c.warning)
	c.selection, c.input = fade(c.selection), fade(c.input)
	c.terminalBg, c.terminalFg = fade(c.terminalBg), fade(c.terminalFg)
	return c
}

// color parses a color setting (#rgb, #rgba, #rrggbb, #rrggbbaa) and reports
// whether it names one.
func colorOf(s string) (gfx.Color, bool) {
	s = strings.TrimSpace(s)
	if len(s) == 0 || s[0] != '#' {
		return gfx.Color{}, false
	}
	hex := s[1:]
	switch len(hex) {
	case 3, 4:
		var b strings.Builder
		b.Grow(len(hex) * 2)
		for i := 0; i < len(hex); i++ {
			b.WriteByte(hex[i])
			b.WriteByte(hex[i])
		}
		hex = b.String()
	case 6, 8:
	default:
		return gfx.Color{}, false
	}
	var r, g, bl, a uint64
	var err error
	if r, err = strconv.ParseUint(hex[:2], 16, 8); err != nil {
		return gfx.Color{}, false
	}
	if g, err = strconv.ParseUint(hex[2:4], 16, 8); err != nil {
		return gfx.Color{}, false
	}
	if bl, err = strconv.ParseUint(hex[4:6], 16, 8); err != nil {
		return gfx.Color{}, false
	}
	a = 255
	if len(hex) == 8 {
		if a, err = strconv.ParseUint(hex[6:8], 16, 8); err != nil {
			return gfx.Color{}, false
		}
	}
	return gfx.RGBA(uint8(r), uint8(g), uint8(bl), float32(a)/255), true
}

// schemeColors resolves the colors of a scheme by name, for swatches and the
// preview.
func schemeColors(s store.Settings, name string) (palette.Colors, bool) {
	return palette.ResolveNamed(s, name)
}
