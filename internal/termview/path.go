package termview

import (
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// urlPattern finds URLs programs print as text. Its explicit printable ASCII
// class excludes whitespace, double quote, single quote, angle brackets and
// backtick, and stops before non-ASCII prose following a URL with no space.
var urlPattern = regexp.MustCompile(`(?i)(?:(?:https?|ftp|file)://|mailto:)[\x21\x23-\x26\x28-\x3b\x3d\x3f-\x5f\x61-\x7e]+`)

// proseDelimiters end a path printed in Chinese or Japanese prose, which puts
// no space around it; a quoted path may hold them.
const proseDelimiters = "，。；：！？、（）【】《》「」『』"

// pathToken finds what may be a file path programs print as text, unquoted: a
// run of anything but spaces, quotes and proseDelimiters.
var pathToken = regexp.MustCompile(`[^\s"'<>\x60` + proseDelimiters + `]+`)

// pathInToken finds a path inside a token that is not one as a whole, as
// main.go:12 in grep's main.go:12:code, build/app.js in --out=build/app.js or
// /usr/bin in PATH=/usr/bin:/bin.
var pathInToken = regexp.MustCompile(`(?:(?:~|\.{1,2})?/[^\s:]+|[\p{L}\p{N}_.@+-]+(?:/[\p{L}\p{N}_.@+-]+)+/?)(?::\d+(?::\d+)?)?|[\p{L}\p{N}_@+-][\p{L}\p{N}_.@+-]*\.[\p{L}\p{N}_]+(?::\d+(?::\d+)?)?`)

// drive starts a Windows path at a drive, as D:\dev or D:/dev. Its colon is
// the path's, not a place's.
var drive = regexp.MustCompile(`^[A-Za-z]:[\\/]`)

// windowsPath starts a Windows path, at a drive or a UNC server whose
// backslashes are separators.
var windowsPath = regexp.MustCompile(`^(?:[A-Za-z]:|\\\\[^\\/\s]+)[\\/]`)

// quotedPlace finds the place after a quoted path, as "main.py":12.
var quotedPlace = regexp.MustCompile(`^:\d+(?::\d+)?`)

// pathPlace finds the place in the file a path ends with: :line or :line:col
// (compilers, grep), (line,col) (TypeScript, MSBuild), or #Lline or #LlineCcol
// (GitHub).
var pathPlace = regexp.MustCompile(`:(\d+)(?::(\d+))?:?$|\((\d+)(?:,(\d+))?\)$|#L(\d+)(?:C(\d+))?$`)

func derivedWidths(cols []int) []int {
	widths := make([]int, len(cols))
	for i := range cols {
		widths[i] = 1
		if i+1 < len(cols) && cols[i+1] > cols[i] {
			widths[i] = cols[i+1] - cols[i]
		}
	}
	return widths
}

func runeSpan(cols []int, target, start, end int) (int, int, bool) {
	return runeSpanWide(cols, derivedWidths(cols), target, start, end)
}

// runeSpanWide maps a rune interval to the linear cell span it covers,
// including the tail columns of wide characters, and reports whether target
// (also a linear cell index) falls inside it.
func runeSpanWide(cols, widths []int, target, start, end int) (int, int, bool) {
	if start < 0 || end <= start || end > len(cols) || len(widths) != len(cols) {
		return 0, 0, false
	}
	c0 := cols[start]
	c1 := cols[start] + max(widths[start], 1) - 1
	for i := start + 1; i < end; i++ {
		if hi := cols[i] + max(widths[i], 1) - 1; hi > c1 {
			c1 = hi
		}
	}
	if target >= c0 && target <= c1 {
		return c0, c1, true
	}
	return 0, 0, false
}

// urlAtRow returns the URL at column target of a row, with punctuation that
// ends the sentence rather than the URL trimmed off.
func urlAtRow(text []rune, cols []int, target int) (linkHit, bool) {
	return urlAtLine(text, cols, derivedWidths(cols), target)
}

func urlAtLine(text []rune, cols, widths []int, target int) (linkHit, bool) {
	s := string(text)
	for _, m := range urlPattern.FindAllStringIndex(s, -1) {
		u := trimURL(s[m[0]:m[1]])
		if u == "" {
			continue
		}
		start := utf8.RuneCountInString(s[:m[0]])
		end := start + utf8.RuneCountInString(u)
		if c0, c1, ok := runeSpanWide(cols, widths, target, start, end); ok {
			return linkHit{kind: "url", text: u, start: c0, end: c1, ok: true}, true
		}
	}
	return linkHit{}, false
}

// trimURL trims what likely ends the sentence around a URL rather than the
// URL: punctuation, and closing brackets the URL did not open.
func trimURL(u string) string {
	for len(u) > 0 {
		switch last := u[len(u)-1]; last {
		case '.', ',', ';', ':', '!', '?':
			u = u[:len(u)-1]
			continue
		case ')', ']', '}':
			open := map[byte]string{')': "(", ']': "[", '}': "{"}[last]
			if strings.Count(u, open) < strings.Count(u, string(last)) {
				u = u[:len(u)-1]
				continue
			}
		}
		return u
	}
	return u
}

// pathAtRow returns the printed file path at column target, handling quoted
// paths with spaces, paths embedded in an option or punctuation, and the
// :line(:col) place compilers append.
func pathAtRow(text []rune, cols []int, target int) (linkHit, bool) {
	return pathAtLine(text, cols, derivedWidths(cols), target)
}

func pathAtLine(text []rune, cols, widths []int, target int) (linkHit, bool) {
	s := string(text)
	span := func(a, b int) (int, int, bool) {
		if b <= a {
			return 0, 0, false
		}
		start := utf8.RuneCountInString(s[:a])
		end := start + utf8.RuneCountInString(s[a:b])
		return runeSpanWide(cols, widths, target, start, end)
	}
	// A quoted path first, as it may hold spaces and what the tokens below
	// would split on.
	for i := 0; i < len(s); i++ {
		a, b := quotedAt(s, i)
		if b < 0 {
			continue
		}
		p, pa, pb := pathOf(s[a:b])
		if p == "" {
			continue
		}
		if x0, x1, ok := span(a+pa, a+pb); ok {
			return linkHit{kind: "path", text: p, start: x0, end: x1, ok: true}, true
		}
		i = b - 1
	}
	for _, m := range pathToken.FindAllStringIndex(s, -1) {
		tok := s[m[0]:m[1]]
		// A URL belongs to the URL parser; do not offer its host as a path
		// when URLs are disabled or the click lands on punctuation.
		if strings.Contains(tok, "://") || strings.HasPrefix(strings.ToLower(tok), "mailto:") {
			continue
		}
		if p, a, b := pathOf(tok); p != "" {
			if x0, x1, ok := span(m[0]+a, m[0]+b); ok {
				return linkHit{kind: "path", text: p, start: x0, end: x1, ok: true}, true
			}
			continue
		}
		for _, n := range pathInToken.FindAllStringIndex(tok, -1) {
			// A match touching a word on either side is a piece of that word,
			// not a path of its own.
			if n[0] > 0 && wordByte(tok[n[0]-1]) || n[1] < len(tok) && wordByte(tok[n[1]]) {
				continue
			}
			if p, a, b := pathOf(tok[n[0]:n[1]]); p != "" {
				if x0, x1, ok := span(m[0]+n[0]+a, m[0]+n[0]+b); ok {
					return linkHit{kind: "path", text: p, start: x0, end: x1, ok: true}, true
				}
			}
		}
	}
	return linkHit{}, false
}

// quotedAt returns the bytes a up to b of a quoted run that opens at byte i,
// including the place after it, or b < 0. A quote between letters or digits,
// as in don't, is an apostrophe and opens or closes nothing, and the inside of
// a quoted path neither starts nor ends with a space.
func quotedAt(s string, i int) (a, b int) {
	q := s[i]
	if q != '"' && q != '\'' || i > 0 && isAlnum(s[i-1]) {
		return 0, -1
	}
	j := strings.IndexByte(s[i+1:], q)
	if j < 0 {
		return 0, -1
	}
	j += i + 1
	inner := s[i+1 : j]
	if inner == "" || strings.ContainsAny(inner, "\r\n") || strings.TrimSpace(inner) != inner {
		return 0, -1
	}
	b = j + 1
	b += len(quotedPlace.FindString(s[b:]))
	if b < len(s) && isAlnum(s[b]) {
		return 0, -1
	}
	return i, b
}

func isAlnum(c byte) bool {
	return isLetter(c) || '0' <= c && c <= '9'
}

func isLetter(c byte) bool {
	return 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z'
}

// kind reports whether s, what follows the last dot of a name, reads as the
// kind of file a program prints: a letter, then letters or digits, short. A
// version is not one, and neither is a platform.
func kind(s string) bool {
	if len(s) == 0 || len(s) > 8 || !isLetter(s[0]) {
		return false
	}
	for i := 1; i < len(s); i++ {
		if !isAlnum(s[i]) {
			return false
		}
	}
	return true
}

// wordByte reports whether c continues a word, so that a path found inside a
// token must not touch one: the name in OpenConsole.exe-amd64 ends at -amd64.
func wordByte(c byte) bool {
	return isAlnum(c) || c == '-' || c == '_' || c == '@' || c == '+'
}

// pathOf returns the path a token or quoted run prints and the bytes a up to
// b it shows in, or "".
func pathOf(tok string) (path string, a, b int) {
	if tok == "" {
		return "", 0, 0
	}
	a, b = 0, len(tok)
	quoted := tok[0] == '"' || tok[0] == '\''
	if !quoted {
		// Brackets and emphasis around a path are not part of it, nor is the
		// call a path is the argument of, as write(notes.md); a bracket the
		// path opens is, as icon_(copy).png.
		a = len(tok) - len(strings.TrimLeft(tok, "([{*"))
		// The name of an option or a variable the path is the value of, as
		// --out=build/app.js or PATH=/usr/bin, is not part of it.
		if i := strings.IndexByte(tok[a:], '='); i >= 0 && !strings.Contains(tok[a:a+i], "/") {
			a += i + 1
		}
		b = a + len(balanced(tok[a:]))
		if strings.HasSuffix(tok[a:b], ")") && !pathPlace.MatchString(tok[a:b]) {
			if i := opening(tok[a:b]); i > 0 {
				a, b = a+i+1, b-1
			}
		}
		for b > a && strings.IndexByte(",;.!?]", tok[b-1]) >= 0 {
			b--
		}
		if !pathPlace.MatchString(tok[a:b]) {
			b = a + len(trimURL(tok[a:b]))
		}
		if b <= a {
			return "", 0, 0
		}
	}
	name, line, col := tok[a:b], 0, 0
	if loc := pathPlace.FindStringSubmatchIndex(name); loc != nil {
		place := name
		name = place[:loc[0]]
		for i := 2; i < len(loc); i += 4 {
			if loc[i] >= 0 {
				line, _ = strconv.Atoi(place[loc[i]:loc[i+1]])
				if loc[i+2] >= 0 {
					col, _ = strconv.Atoi(place[loc[i+2]:loc[i+3]])
				}
				break
			}
		}
		if strings.HasSuffix(place, ":") {
			b-- // the colon after main.go:12:3: ends a compiler's location
		}
	}
	if quoted {
		name = name[1 : len(name)-1]
	}
	// An unquoted comma with no directory separator is prose punctuation, as
	// in hello,foo.go: let pathInToken find foo.go after it instead of taking
	// the whole word.
	if !quoted && strings.Contains(name, ",") && !strings.ContainsAny(name, "/\\") {
		return "", 0, 0
	}
	// A path holds a colon only after its drive.
	rest := name
	if drive.MatchString(name) {
		rest = name[2:]
	}
	if name == "" || strings.ContainsAny(rest, ":\x00\r\n") ||
		strings.IndexFunc(name, func(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }) < 0 {
		return "", 0, 0
	}
	// Words are not paths: a name without a separator takes a letter, and a
	// file kind after its last dot or a line, so that version 1.2.3, 12:30 and
	// OpenConsole.exe-amd64 are none.
	separators := "/"
	if windowsPath.MatchString(name) {
		separators = `/\`
	}
	if !strings.ContainsAny(name, separators) {
		dot := strings.LastIndexByte(name, '.')
		if strings.IndexFunc(name, unicode.IsLetter) < 0 || line == 0 && (dot < 0 || !kind(name[dot+1:])) {
			return "", 0, 0
		}
	}
	path = name
	if line > 0 {
		path += ":" + strconv.Itoa(line)
		if col > 0 {
			path += ":" + strconv.Itoa(col)
		}
	}
	return path, a, b
}

// balanced returns s up to a closing bracket it did not open, as the ) of
// "(image.png)已保存".
func balanced(s string) string {
	var depth [3]int
	for i, r := range s {
		if k := strings.IndexRune("([{", r); k >= 0 {
			depth[k]++
		} else if k := strings.IndexRune(")]}", r); k >= 0 {
			if depth[k] == 0 {
				return s[:i]
			}
			depth[k]--
		}
	}
	return s
}

// opening returns the index of the ( that opens the ) s ends with, or -1.
func opening(s string) int {
	depth := 0
	for i := len(s) - 1; i >= 0; i-- {
		switch s[i] {
		case ')':
			depth++
		case '(':
			if depth--; depth == 0 {
				return i
			}
		}
	}
	return -1
}
