package termview

import (
	"net/url"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"unicode/utf8"

	"github.com/vivaui/viva/gfx"
)

var (
	urlExpr   = regexp.MustCompile(`(?i)(?:https?|ftp)://[^\s"'<>]+|mailto:[^\s"'<>]+`)
	tokenExpr = regexp.MustCompile(`\S+`)
)

type linkHit struct {
	kind, text string
	start, end int // columns, inclusive
	ok         bool
}

// linkAt returns the link under a viewport cell, when the switches and the
// pointer gesture allow one. A program that asked for mouse events owns the
// pointer unless Shift hands it back, which is the same gesture that takes the
// mouse away from a program for selection.
func (v *View) linkAt(col, row int, mods gfx.Modifiers, cols, rows int) linkHit {
	if !v.Links.Open || cols <= 0 || rows <= 0 {
		return linkHit{}
	}
	if v.Session.MouseTracking() && mods&gfx.ModifierShift == 0 {
		return linkHit{}
	}
	if !v.Links.Hover && mods&gfx.ModifierControl == 0 {
		return linkHit{}
	}
	if col < 0 || col >= cols || row < 0 || row >= rows {
		return linkHit{}
	}
	if v.Links.Program {
		if uri := v.Session.HyperlinkAt(col, row); uri != "" {
			start, end := col, col
			for x := col - 1; x >= 0 && v.Session.HyperlinkAt(x, row) == uri; x-- {
				start = x
			}
			for x := col + 1; x < cols && v.Session.HyperlinkAt(x, row) == uri; x++ {
				end = x
			}
			return linkHit{kind: "program", text: uri, start: start, end: end, ok: true}
		}
	}
	if !v.Links.URL && !v.Links.Path {
		return linkHit{}
	}
	text, colsOf := v.Session.RowText(row)
	if len(text) == 0 || len(colsOf) == 0 {
		return linkHit{}
	}
	if v.Links.URL {
		if hit, ok := urlAtRow(text, colsOf, col); ok {
			return hit
		}
	}
	if v.Links.Path {
		if hit, ok := pathAtRow(text, colsOf, col); ok {
			return hit
		}
	}
	return linkHit{}
}

func matchRow(runes []rune, cols []int, target int, expr *regexp.Regexp, accept func(string) bool) (linkHit, bool) {
	var b strings.Builder
	byteRunes := make([]int, 0, len(runes))
	for i, r := range runes {
		var buf [4]byte
		n := utf8.EncodeRune(buf[:], r)
		for j := 0; j < n; j++ {
			byteRunes = append(byteRunes, i)
		}
		b.Write(buf[:n])
	}
	for _, loc := range expr.FindAllStringIndex(b.String(), -1) {
		if len(byteRunes) == 0 || loc[0] >= len(byteRunes) || loc[1] <= loc[0] {
			continue
		}
		start, end := byteRunes[loc[0]], byteRunes[min(loc[1]-1, len(byteRunes)-1)]
		token := string(runes[start : end+1])
		// Trim punctuation around a word without losing a :line suffix.
		for len(token) > 0 && strings.ContainsAny(token[:1], "([{<'\"") {
			start++
			token = string(runes[start : end+1])
		}
		for len(token) > 0 && strings.ContainsAny(token[len(token)-1:], ".,;!?)]}>'\"") {
			end--
			token = string(runes[start : end+1])
		}
		if start > end || !accept(token) {
			continue
		}
		if start >= len(cols) || end >= len(cols) {
			continue
		}
		c0, c1 := cols[start], cols[end]
		if target >= c0 && target <= c1 {
			return linkHit{text: token, start: c0, end: c1, ok: true}, true
		}
	}
	return linkHit{}, false
}

// PathWithoutPlace is a printed path with the ":line" or ":line:col" that
// follows it taken off, and a compiler's trailing colon after the place
// (main.go:12:3:). The colon after a drive letter is not a place, or a path on
// C: would lose its drive, and main.go: without a number is not a place.
func PathWithoutPlace(path string) string {
	s := path
	for {
		i := strings.LastIndexByte(s, ':')
		if i <= 1 {
			return s
		}
		tail := s[i+1:]
		if tail == "" {
			prev := s[:i]
			j := strings.LastIndexByte(prev, ':')
			if j > 1 && allDigits(prev[j+1:]) {
				s = prev
				continue
			}
			return s
		}
		if !allDigits(tail) {
			return s
		}
		s = s[:i]
	}
}

func allDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

// looksLikePath is the terminal's guess at a printed file path: a word with a
// directory separator or a file extension. URLs are not paths, and the place
// after a file name is not part of its extension.
func looksLikePath(word string) bool {
	if strings.Contains(word, "://") || strings.HasPrefix(strings.ToLower(word), "mailto:") {
		return false
	}
	word = PathWithoutPlace(word)
	if strings.ContainsAny(word, "/\\") {
		return true
	}
	if strings.Contains(word, ",") {
		return false
	}
	dot := strings.LastIndexByte(word, '.')
	if dot < 0 || dot == len(word)-1 {
		return false
	}
	ext := word[dot+1:]
	if len(ext) > 8 {
		return false
	}
	letter := false
	for _, r := range ext {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z':
			letter = true
		case r >= '0' && r <= '9':
		default:
			return false
		}
	}
	return letter
}

// mouseLink is the link under a window point, for a click that is not a drag.
// A point in the pane's padding is outside the grid: rounding it into cell 0
// would let a click on empty space open the first word of the row.
func (v *View) mouseLink(x, y float32, mods gfx.Modifiers) linkHit {
	if v.cellW <= 0 || v.cellH <= 0 || v.overScrollbar(x, y) {
		return linkHit{}
	}
	dx, dy := x-v.bounds.X, y-v.bounds.Y
	if dx < 0 || dy < 0 || dx >= v.bounds.Width || dy >= v.bounds.Height {
		return linkHit{}
	}
	cols, rows := v.Session.Size()
	col := int(dx / v.cellW)
	row := int(dy / v.cellH)
	if col < 0 || col >= cols || row < 0 || row >= rows {
		return linkHit{}
	}
	return v.linkAt(col, row, mods, cols, rows)
}

func (v *View) updateHover(cols, rows int) {
	v.hoverActive = false
	v.barHover = v.pointerIn && v.overScrollbar(v.pointerX, v.pointerY)
	if !v.pointerIn || v.cellW <= 0 || v.cellH <= 0 || v.barHover {
		return
	}
	x := v.pointerX - v.bounds.X
	y := v.pointerY - v.bounds.Y
	if x < 0 || y < 0 || x >= v.bounds.Width || y >= v.bounds.Height {
		return
	}
	col, row := int(x/v.cellW), int(y/v.cellH)
	hit := v.linkAt(col, row, v.pointerMods, cols, rows)
	if !hit.ok {
		return
	}
	v.hoverActive = true
	v.hoverKind, v.hoverText = hit.kind, hit.text
	v.hoverStart, v.hoverEnd, v.hoverRow = hit.start, hit.end, row
}

// directory is where a relative printed path resolves: the shell's reported
// working directory, else where the pane started.
func (v *View) directory() string {
	if pwd := strings.TrimSpace(v.Session.Pwd()); pwd != "" {
		if strings.HasPrefix(strings.ToLower(pwd), "file://") {
			if u, err := url.Parse(pwd); err == nil {
				pwd = u.Path
				if runtime.GOOS == "windows" && len(pwd) > 2 && pwd[0] == '/' && pwd[2] == ':' {
					pwd = pwd[1:]
				}
			}
		}
		if filepath.IsAbs(pwd) {
			return pwd
		}
	}
	return v.StartDir
}

// Directory is where the pane is: the shell's reported working directory, else
// where it started. A new tab or split made from this pane starts here.
func (v *View) Directory() string { return v.directory() }

// Cursor is the pointer shape over the terminal: a link's hand, the shape the
// program asked for with OSC 22, or the arrow/I-beam the pointer setting names.
// Mouse reporting owns the pointer until Shift returns it for selection.
func (v *View) Cursor() gfx.PointerCursor {
	if v.barHeld || (v.pointerIn && v.overScrollbar(v.pointerX, v.pointerY)) {
		return gfx.PointerCursorDefault
	}
	if v.hoverActive {
		return gfx.PointerCursorHand
	}
	if v.cellW <= 0 {
		return gfx.PointerCursorDefault
	}
	if v.Session.MouseTracking() {
		if v.pointerMods&gfx.ModifierShift != 0 {
			return gfx.PointerCursorText
		}
		return gfx.PointerCursorDefault
	}
	if v.Session.MouseShapeAsked() {
		return cursorShape(v.Session.MouseShape())
	}
	if v.PointerText {
		return gfx.PointerCursorText
	}
	return gfx.PointerCursorDefault
}

// cursorShape maps Ghostty's OSC 22 shapes to the nearest Viva cursor.
func cursorShape(shape int) gfx.PointerCursor {
	switch shape {
	case 3, 10, 11, 15, 1:
		return gfx.PointerCursorHand
	case 4, 5:
		return gfx.PointerCursorWait
	case 7:
		return gfx.PointerCursorCrosshair
	case 8, 9:
		return gfx.PointerCursorText
	case 13, 14:
		return gfx.PointerCursorNotAllowed
	case 16:
		return gfx.PointerCursorGrabbing
	case 18, 21, 23, 28:
		return gfx.PointerCursorResizeHorizontal
	case 19, 20, 22, 29:
		return gfx.PointerCursorResizeVertical
	case 24, 27, 30:
		return gfx.PointerCursorResizeNESW
	case 25, 26, 31:
		return gfx.PointerCursorResizeNWSE
	}
	return gfx.PointerCursorDefault
}
