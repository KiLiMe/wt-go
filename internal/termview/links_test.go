//go:build linux || darwin

package termview

import (
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/vivaui/viva/gfx"

	"wtgo/internal/terminal"
	"wtgo/internal/terminal/pty"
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
	if got := PathWithoutPlace("C:\\src\\main.go:12"); got != "C:\\src\\main.go" {
		t.Errorf("PathWithoutPlace drive = %q", got)
	}
}

func TestMatchRowKeepsPlaceForDisplay(t *testing.T) {
	runes := []rune("at main.go:12:3 here")
	cols := make([]int, len(runes))
	for i := range cols {
		cols[i] = i
	}
	hit, ok := matchRow(runes, cols, 4, tokenExpr, looksLikePath)
	if !ok || hit.text != "main.go:12:3" {
		t.Fatalf("hit = %+v ok=%v, want original word with place", hit, ok)
	}
}

func TestMatchRow(t *testing.T) {
	runes := []rune("see https://example.com/a and /tmp/x.txt now")
	cols := make([]int, len(runes))
	for i := range cols {
		cols[i] = i
	}
	if _, ok := matchRow(runes, cols, 6, urlExpr, func(string) bool { return true }); !ok {
		t.Fatal("url not found")
	}
	hit, ok := matchRow(runes, cols, 31, tokenExpr, looksLikePath)
	if !ok || hit.text != "/tmp/x.txt" {
		t.Fatalf("path hit = %+v ok=%v", hit, ok)
	}
	if _, ok := matchRow(runes, cols, 2, tokenExpr, looksLikePath); ok {
		t.Fatal("plain word matched a path")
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
			if errors.Is(err, os.ErrNotExist) && os.Getenv("MYGO_GHOSTTY_VT") == "" {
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
	s, err := terminal.Start(pty.Options{Path: "/bin/sh", Args: []string{"sh", "-c", script}}, func() {})
	if errors.Is(err, os.ErrNotExist) && os.Getenv("MYGO_GHOSTTY_VT") == "" {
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
}

// TestPointerUpForwardedAfterOpeningLink covers both halves of the click: the
// link opens, and the session still receives the release so a previous
// selection gesture is not left stuck.
func TestPointerUpForwardedAfterOpeningLink(t *testing.T) {
	s := startView(t, `printf 'see https://example.com/a and words\r\n'; cat`)
	waitView(t, s, "link row", func() bool { return strings.Contains(s.Contents(), "https://example.com/a") })
	opened := false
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
	v.Pointer(gfx.PointerEvent{Kind: gfx.PointerMove, X: 20 * 8, Y: y})
	if got := s.Selection(); got != "" {
		t.Fatalf("selection after link release = %q, want empty", got)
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
