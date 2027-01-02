//go:build linux || darwin

package termview

import (
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/vivaui/viva/gfx"

	"vivaterm/internal/terminal"
	"vivaterm/internal/terminal/pty"
	"vivaterm/internal/terminal/vt"
)

func TestLooksLikePath(t *testing.T) {
	for _, tc := range []struct {
		word string
		want bool
	}{
		{"/tmp/file.txt", true},
		{"src/main.go", true},
		{"main.go", true},
		{"main.go:12", true},
		{"main.go:12:3", true},
		{"/tmp/main.go:12:3", true},
		{"C:\\Users\\me", true},
		{"C:\\src\\main.go:12:3", true},
		{"https://example.com/a", false},
		{"mailto:me@example.com", false},
		{"hello", false},
		{"v1.2.3.4", false},
		{".gitignore", false},
		{"main.go:", false},
	} {
		if got := looksLikePath(tc.word); got != tc.want {
			t.Errorf("looksLikePath(%q) = %v, want %v", tc.word, got, tc.want)
		}
	}
	if got := PathWithoutPlace("main.go:12:3"); got != "main.go" {
		t.Errorf("PathWithoutPlace = %q", got)
	}
	if got := PathWithoutPlace("./main.go:12:3:"); got != "./main.go" {
		t.Errorf("PathWithoutPlace trailing colon = %q", got)
	}
	if got := PathWithoutPlace("main.go:"); got != "main.go:" {
		t.Errorf("PathWithoutPlace bare colon = %q", got)
	}
	if got := PathWithoutPlace("C:\\src\\main.go:12:3:"); got != "C:\\src\\main.go" {
		t.Errorf("PathWithoutPlace drive = %q", got)
	}
}

func productionURLHit(row, at string) (linkHit, bool) {
	text := []rune(row)
	cols := make([]int, len(text))
	widths := make([]int, len(text))
	for i := range cols {
		cols[i], widths[i] = i, 1
	}
	byteAt := strings.Index(row, at)
	if byteAt < 0 {
		panic("missing target " + at + " in " + row)
	}
	target := len([]rune(row[:byteAt]))
	return urlAtLine(text, cols, widths, target)
}

func TestURLAtLineProduction(t *testing.T) {
	const want = "https://example.com/a"
	for _, tc := range []struct {
		row, at, want string
	}{
		{`"https://example.com/a"`, "example", want},
		{`'https://example.com/a'`, "example", want},
		{`<https://example.com/a>`, "example", want},
		{"`https://example.com/a`", "example", want},
		{"https://example.com/a.", "example", want},
		{"see (http://x.org/y), now", "x.org", "http://x.org/y"},
		{"https://u:p@example.com:8080/a_b~c%20d?x=1&y=2#frag;z,w!v$*q(r)[s]-./", "example", "https://u:p@example.com:8080/a_b~c%20d?x=1&y=2#frag;z,w!v$*q(r)[s]-./"},
		{"https://[::1]:8080/a", "::1", "https://[::1]:8080/a"},
		{"https://example.com/a+b", "example", "https://example.com/a+b"},
		{"HTTPS://Example.COM/A", "Example", "HTTPS://Example.COM/A"},
		{"file:///tmp/a", "tmp", "file:///tmp/a"},
		{"mailto:me@example.com", "me@", "mailto:me@example.com"},
		{"https://example.com/a中文", "example", "https://example.com/a"},
		{"https://例子.测试/a", "https", ""},
	} {
		hit, ok := productionURLHit(tc.row, tc.at)
		if tc.want == "" {
			if ok {
				t.Errorf("urlAtLine(%q) = %+v, want no URL", tc.row, hit)
			}
			continue
		}
		if !ok || hit.text != tc.want {
			t.Errorf("urlAtLine(%q at %q) = %+v ok=%v, want %q", tc.row, tc.at, hit, ok, tc.want)
		}
		if strings.ContainsAny(hit.text, "\"'<>\x60") {
			t.Errorf("urlAtLine(%q) included wrapper character: %q", tc.row, hit.text)
		}
	}
}

func TestPathAtRowProduction(t *testing.T) {
	const row = "see main.go:12:3 now"
	text := []rune(row)
	cols := make([]int, len(text))
	widths := make([]int, len(text))
	for i := range cols {
		cols[i], widths[i] = i, 1
	}
	hit, ok := pathAtLine(text, cols, widths, 6)
	if !ok || hit.text != "main.go:12:3" {
		t.Fatalf("pathAtLine = %+v ok=%v, want main.go:12:3", hit, ok)
	}
}

func TestLinkAt(t *testing.T) {
	cases := []struct {
		name, script, wait, link, kind string
		col                            int
	}{
		{"url", `printf 'see https://example.com/a now\r\n'; cat`, "https://example.com/a", "https://example.com/a", "url", 6},
		{"path", `printf 'open /tmp/x.txt now\r\n'; cat`, "/tmp/x.txt", "/tmp/x.txt", "path", 7},
		{"program", `printf '\033]8;;https://example.com\aCLICK\033]8;;\a\r\n'; cat`, "CLICK", "https://example.com", "program", 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s, err := terminal.Start(pty.Options{Path: "/bin/sh", Args: []string{"sh", "-c", tc.script}}, func() {})
			if errors.Is(err, os.ErrNotExist) && os.Getenv("VIVATERM_GHOSTTY_VT") == "" {
				t.Skip(err)
			}
			if err != nil {
				t.Fatal(err)
			}
			defer s.Close()
			deadline := time.Now().Add(5 * time.Second)
			for !strings.Contains(s.Contents(), tc.wait) {
				s.Drain()
				if time.Now().After(deadline) {
					t.Fatalf("timeout waiting for output, screen %q", s.Contents())
				}
				time.Sleep(time.Millisecond)
			}
			v := View{Session: s, Links: LinkSettings{Open: true, Program: true, URL: true, Path: true, Hover: true}}
			cols, rows := s.Size()
			hit := v.linkAt(tc.col, 0, 0, cols, rows)
			if !hit.ok || hit.kind != tc.kind || hit.text != tc.link {
				t.Fatalf("linkAt = %+v, want %s %s", hit, tc.kind, tc.link)
			}
		})
	}
}

func waitView(t *testing.T, s *terminal.Session, what string, ok func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !ok() {
		s.Drain()
		if time.Now().After(deadline) {
			t.Fatalf("timeout waiting for %s, screen %q", what, s.Contents())
		}
		time.Sleep(time.Millisecond)
	}
}

func startView(t *testing.T, script string) *terminal.Session {
	t.Helper()
	return startViewWith(t, script, terminal.Hooks{})
}

func startViewWith(t *testing.T, script string, hooks terminal.Hooks) *terminal.Session {
	t.Helper()
	s, err := terminal.StartWith(pty.Options{Path: "/bin/sh", Args: []string{"sh", "-c", script}}, hooks, func() {})
	if errors.Is(err, os.ErrNotExist) && os.Getenv("VIVATERM_GHOSTTY_VT") == "" {
		t.Skip(err)
	}
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	return s
}

func TestLinkAtMouseTrackingAndBounds(t *testing.T) {
	s := startView(t, `printf '\033[?1000h'; printf 'see https://example.com/a now\r\n'; cat`)
	waitView(t, s, "mouse tracking output", func() bool {
		return s.MouseTracking() && strings.Contains(s.Contents(), "https://example.com/a")
	})
	cols, rows := s.Size()
	v := View{Session: s, Links: LinkSettings{Open: true, Program: true, URL: true, Path: true, Hover: true}}
	if hit := v.linkAt(6, 0, 0, cols, rows); hit.ok {
		t.Fatalf("link highlighted while mouse reporting, without Shift: %+v", hit)
	}
	if hit := v.linkAt(6, 0, gfx.ModifierShift, cols, rows); !hit.ok || hit.kind != "url" {
		t.Fatalf("Shift did not give the link back: %+v ok=%v", hit, hit.ok)
	}
	// A point in the padding or outside the grid is not cell 0.
	v.cellW, v.cellH = 8, 16
	v.bounds = gfx.Rect{X: 10, Y: 10, Width: float32(cols * 8), Height: float32(rows * 16)}
	if hit := v.mouseLink(2, 2, gfx.ModifierShift); hit.ok {
		t.Fatalf("padding point hit link %+v", hit)
	}
	if hit := v.mouseLink(10+2*8, 10+2, gfx.ModifierShift); hit.ok {
		t.Fatalf("outside bounds hit link %+v", hit)
	}
	for _, c := range [][2]int{{-1, 0}, {cols, 0}, {0, -1}, {0, rows}} {
		if hit := v.linkAt(c[0], c[1], gfx.ModifierShift, cols, rows); hit.ok {
			t.Fatalf("out-of-grid %v hit link %+v", c, hit)
		}
	}
}

func TestCursorPointerTextAndOSC22(t *testing.T) {
	s := startView(t, "cat")
	v := View{Session: s, cellW: 8, cellH: 16, PointerText: false}
	if got := v.Cursor(); got != gfx.PointerCursorDefault {
		t.Fatalf("pointerText=false cursor = %v, want arrow", got)
	}
	v.PointerText = true
	if got := v.Cursor(); got != gfx.PointerCursorText {
		t.Fatalf("pointerText=true cursor = %v, want I-beam", got)
	}
	// Mouse reporting owns the pointer: arrow, and I-beam only with Shift.
	vt := startView(t, `printf '\033[?1000h'; cat`)
	waitView(t, vt, "mouse tracking", vt.MouseTracking)
	v2 := View{Session: vt, cellW: 8, cellH: 16, PointerText: true}
	if got := v2.Cursor(); got != gfx.PointerCursorDefault {
		t.Fatalf("reporting cursor = %v, want arrow", got)
	}
	v2.pointerMods = gfx.ModifierShift
	if got := v2.Cursor(); got != gfx.PointerCursorText {
		t.Fatalf("reporting shift cursor = %v, want I-beam", got)
	}
	// A real OSC 22 shape overrides the setting.
	vo := startView(t, `printf '\033]22;pointer\a'; cat`)
	waitView(t, vo, "OSC 22 pointer", func() bool { return vo.MouseShape() == 3 })
	v3 := View{Session: vo, cellW: 8, cellH: 16, PointerText: false}
	if got := v3.Cursor(); got != gfx.PointerCursorHand {
		t.Fatalf("OSC 22 cursor = %v, want hand", got)
	}
	// Explicit OSC 22 text (Ghostty shape 8), either named or the empty
	// reset, must override pointerText=false even though 8 is also the default
	// shape of a fresh terminal.
	for _, script := range []string{
		`printf '\033]22;text\a'; cat`,
		`printf '\033]22;\a'; cat`,
	} {
		vo8 := startView(t, script)
		waitView(t, vo8, "OSC 22 text", func() bool { return vo8.MouseShapeAsked() })
		v4 := View{Session: vo8, cellW: 8, cellH: 16, PointerText: false}
		if got := v4.Cursor(); got != gfx.PointerCursorText {
			t.Fatalf("explicit OSC 22 text (%q) cursor = %v, want I-beam", script, got)
		}
	}
	// libghostty keeps the OSC 22 pointer shape across RIS/Reset, so the
	// asked flag and the hand cursor must survive ESC c too.
	voRIS := startView(t, `printf '\033]22;pointer\a\033cDONE\r\n'; cat`)
	waitView(t, voRIS, "RIS after pointer", func() bool {
		return strings.Contains(voRIS.Contents(), "DONE") && voRIS.MouseShapeAsked()
	})
	if got := voRIS.MouseShape(); got != 3 {
		t.Fatalf("RIS reset OSC 22 shape to %d, want 3", got)
	}
	v5 := View{Session: voRIS, cellW: 8, cellH: 16, PointerText: false}
	if got := v5.Cursor(); got != gfx.PointerCursorHand {
		t.Fatalf("cursor after RIS = %v, want hand", got)
	}
	// An unknown OSC 22 shape is ignored by libghostty and must not override
	// the pointerText setting either.
	voBad := startView(t, `printf '\033]22;bogus\aDONE\r\n'; cat`)
	waitView(t, voBad, "invalid OSC 22", func() bool { return strings.Contains(voBad.Contents(), "DONE") })
	if voBad.MouseShapeAsked() {
		t.Fatal("invalid OSC 22 shape marked as asked")
	}
	v6 := View{Session: voBad, cellW: 8, cellH: 16, PointerText: false}
	if got := v6.Cursor(); got != gfx.PointerCursorDefault {
		t.Fatalf("cursor after invalid OSC 22 = %v, want default arrow", got)
	}
}

// TestPointerUpForwardedAfterOpeningLink covers both halves of the click: the
// link opens, and the session still receives the release so a previous
// selection gesture is not left stuck.
func TestPointerUpForwardedAfterOpeningLink(t *testing.T) {
	opened := false
	var presses, releases int
	s := startViewWith(t, `printf 'see https://example.com/a and words\r\n'; cat`, terminal.Hooks{
		OnPointer: func(action vt.MouseAction) {
			switch action {
			case vt.MousePress:
				presses++
			case vt.MouseRelease:
				releases++
			}
		},
	})
	waitView(t, s, "link row", func() bool { return strings.Contains(s.Contents(), "https://example.com/a") })
	v := View{
		Session: s,
		Links:   LinkSettings{Open: true, Program: true, URL: true, Path: true, Hover: true},
		OnOpenLink: func(kind, link, dir string) {
			opened = true
		},
		bounds: gfx.Rect{Width: 80 * 8, Height: 24 * 16},
		cellW:  8,
		cellH:  16,
	}
	x, y := float32(6*8+2), float32(8)
	v.Pointer(gfx.PointerEvent{Kind: gfx.PointerDown, Button: gfx.PointerButtonPrimary, X: x, Y: y})
	v.Pointer(gfx.PointerEvent{Kind: gfx.PointerUp, Button: gfx.PointerButtonPrimary, X: x, Y: y})
	if !opened {
		t.Fatal("link did not open")
	}
	if presses != 1 || releases != 1 {
		t.Fatalf("pointer forwarding: presses=%d releases=%d, want 1/1", presses, releases)
	}
	v.Pointer(gfx.PointerEvent{Kind: gfx.PointerMove, X: 20 * 8, Y: y})
	if releases != 1 {
		t.Fatalf("move sent %d releases, want still 1", releases)
	}
	if got := s.Selection(); got != "" {
		t.Fatalf("selection after link release = %q, want empty", got)
	}
}

func TestPathAtRowCases(t *testing.T) {
	cases := []struct {
		row, at, want string
	}{
		{`open "my file.txt" now`, "file", "my file.txt"},
		{`"my file.txt"`, "my", "my file.txt"},
		{"--out=build/app.js", "app", "build/app.js"},
		{"--out=build/app.js", "--out", ""},
		{"hello,foo.go", "foo", "foo.go"},
		{"hello,foo.go", "hello", ""},
		{"error: src/main.go:42:5: failed", "main", "src/main.go:42:5"},
		{"main.go:12:3: undefined: x", "main", "main.go:12:3"},
		{"./main.go:12:3: undefined: x", "main", "./main.go:12:3"},
		{`File "/tmp/my project/中文.go":13:2`, "project", "/tmp/my project/中文.go:13:2"},
		{`open "/tmp/my notes/a.md" now`, "notes", "/tmp/my notes/a.md"},
		{"已保存新版图标 (assets/branding/terminal-icon.png)，使用新版", "terminal", "assets/branding/terminal-icon.png"},
		{"已保存 (assets/icon_(copy).png)，继续", "icon", "assets/icon_(copy).png"},
		{"(../README.md),", "README", "../README.md"},
		{"Makefile:4", "Make", "Makefile:4"},
		{"main.go:0", "main", "main.go"},
		{"src/a.go:12:code", "a.go", "src/a.go:12"},
		{"PATH=/usr/bin:/sbin", "usr", "/usr/bin"},
		{"don't open src/a.go, it's broken", "src", "src/a.go"},
		{"don't open src/a.go, it's broken", "open", ""},
		{"say \" a/b.go \" twice", "a/b", "a/b.go"},
		{"meet at 12:30 today", "12", ""},
		{"and / or", "/", ""},
		{"version 1.2.3 ok", ".2", ""},
		{"OpenConsole.exe-amd64", "exe", ""},
		{`Read D:\dev\carrel\main.go`, "carrel", `D:\dev\carrel\main.go`},
		{"D:/dev/carrel/main.go:12:3: undefined: x", "main", "D:/dev/carrel/main.go:12:3"},
	}
	for _, tc := range cases {
		text := []rune(tc.row)
		cols := make([]int, len(text))
		for i := range cols {
			cols[i] = i
		}
		byteAt := strings.Index(tc.row, tc.at)
		if byteAt < 0 {
			t.Fatalf("bad case: %q missing %q", tc.row, tc.at)
		}
		target := len([]rune(tc.row[:byteAt]))
		hit, ok := pathAtRow(text, cols, target)
		got := ""
		if ok {
			got = hit.text
		}
		if got != tc.want {
			t.Errorf("pathAtRow(%q at %q) = %q, want %q", tc.row, tc.at, got, tc.want)
		}
	}
}

func TestURLAtRowTrimsSentencePunctuation(t *testing.T) {
	for _, tc := range []struct {
		row, at, want string
	}{
		{"see https://example.com: now", "example", "https://example.com"},
		{"(http://x.org/y),", "x.org", "http://x.org/y"},
		{"mailto:me@example.com!", "me@", "mailto:me@example.com"},
		{"https://example.com/a的说明", "example", "https://example.com/a"},
		{"https://example.com/a，然后", "example", "https://example.com/a"},
		{"https://example.com/a_(b)?q=1.", "example", "https://example.com/a_(b)?q=1"},
	} {
		text := []rune(tc.row)
		cols := make([]int, len(text))
		for i := range cols {
			cols[i] = i
		}
		byteAt := strings.Index(tc.row, tc.at)
		if byteAt < 0 {
			t.Fatalf("bad case: %q missing %q", tc.row, tc.at)
		}
		target := len([]rune(tc.row[:byteAt]))
		hit, ok := urlAtRow(text, cols, target)
		got := ""
		if ok {
			got = hit.text
		}
		if got != tc.want {
			t.Errorf("urlAtRow(%q at %q) = %q, want %q", tc.row, tc.at, got, tc.want)
		}
	}
	// The trailing colon is trimmed from the URL and is not part of its span.
	row := "see https://example.com: now"
	text := []rune(row)
	cols := make([]int, len(text))
	for i := range cols {
		cols[i] = i
	}
	if _, ok := urlAtRow(text, cols, strings.LastIndex(row, ":")); ok {
		t.Fatal("trailing colon was part of the URL span")
	}
}

func TestAdjustContrast(t *testing.T) {
	bg := gfx.RGB(20, 20, 20)
	fg := gfx.RGB(40, 40, 40)
	if ratio(fg, bg) >= 4.5 {
		t.Fatal("test colors already contrast")
	}
	got := adjustContrast(fg, bg, 4.5)
	if ratio(got, bg) < 4.49 {
		t.Fatalf("contrast = %v", ratio(got, bg))
	}
	if adjustContrast(fg, bg, 0) != fg {
		t.Fatal("zero minimum changed the color")
	}
}
