//go:build linux || darwin

package termview

import (
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/headless"

	"vivaterm/internal/terminal"
	"vivaterm/internal/terminal/pty"
)

func TestShell(t *testing.T) {
	var inv app.Invalidator
	s, err := terminal.Start(pty.Options{Path: "/bin/sh", Args: []string{"sh", "-c", `read -r value; printf '\033[38;2;0;255;0mresult=%s\033[0m\r\n' "$value"; read -r end`}}, inv.Invalidate)
	if errors.Is(err, os.ErrNotExist) && os.Getenv("VIVATERM_GHOSTTY_VT") == "" {
		t.Skip(err)
	}
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	v := View{Session: s}
	win, err := headless.Open(v.Config(&inv), nil, headless.Options{Scale: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer win.Close()
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	check(win.Resize(640, 320))
	check(win.ClickLabel("Terminal"))
	check(win.Type("hello中文"))
	check(win.Keys("enter"))
	await := func(done func() bool) {
		t.Helper()
		deadline := time.Now().Add(5 * time.Second)
		for !done() {
			check(win.Frame())
			check(v.err)
			if time.Now().After(deadline) {
				t.Fatalf("timeout, screen %q", s.Contents())
			}
			time.Sleep(time.Millisecond)
		}
	}
	await(func() bool { return strings.Contains(s.Contents(), "result=hello中文") })
	check(win.Press(1, 10))
	check(win.Move(41, 10))
	check(win.Release(41, 10))
	check(win.Keys("ctrl+shift+c"))
	if got := win.Driver().Clipboard(); got != "hello" {
		t.Fatalf("selection %q, clipboard %q", s.Selection(), got)
	}
	img, err := win.Image()
	check(err)
	green := false
	for i := 0; i < len(img.Pix); i += 4 {
		if int(img.Pix[i+1]) > int(img.Pix[i])+25 {
			green = true
			break
		}
	}
	if !green {
		t.Fatal("missing green ANSI output")
	}
	check(win.Keys("enter"))
	await(s.Ended)
}
