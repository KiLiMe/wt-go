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
		{"C:\\Users\\me", true},
		{"https://example.com/a", false},
		{"mailto:me@example.com", false},
		{"hello", false},
		{"v1.2.3.4", false},
		{".gitignore", false},
	} {
		if got := looksLikePath(tc.word); got != tc.want {
			t.Errorf("looksLikePath(%q) = %v, want %v", tc.word, got, tc.want)
		}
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
