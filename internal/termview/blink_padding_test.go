//go:build linux || darwin

package termview

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/headless"

	"vivaterm/internal/terminal"
	"vivaterm/internal/terminal/pty"
)

func openViewSession(t *testing.T, v *View, script string) *headless.Session {
	t.Helper()
	s, err := terminal.Start(pty.Options{Path: "/bin/sh", Args: []string{"sh", "-c", script}}, func() {})
	if errors.Is(err, os.ErrNotExist) && os.Getenv("VIVATERM_GHOSTTY_VT") == "" {
		t.Skip(err)
	}
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	v.Session = s
	var inv app.Invalidator
	win, err := headless.Open(v.Config(&inv), nil, headless.Options{Scale: 1})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { win.Close() })
	if err := win.Resize(400, 200); err != nil {
		t.Fatal(err)
	}
	if err := win.Frame(); err != nil {
		t.Fatal(err)
	}
	return win
}

func TestCursorBlinkAnimation(t *testing.T) {
	s, err := terminal.Start(pty.Options{Path: "/bin/sh", Args: []string{"sh", "-c", "printf 'x'; cat"}}, func() {})
	if errors.Is(err, os.ErrNotExist) && os.Getenv("VIVATERM_GHOSTTY_VT") == "" {
		t.Skip(err)
	}
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	// Block cursor with default blink: Ghostty reports Blinking for it.
	s.SetCursor("block", true)
	v := &View{Session: s, FontSize: 13}
	var inv app.Invalidator
	win, err := headless.Open(v.Config(&inv), nil, headless.Options{Scale: 1})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { win.Close() })
	if err := win.Resize(400, 200); err != nil {
		t.Fatal(err)
	}
	if err := win.Frame(); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for {
		frame, ferr := s.Frame()
		if ferr != nil {
			t.Fatal(ferr)
		}
		if frame.Cursor().Blinking && frame.Cursor().Visible {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("cursor never reported blinking: %+v", frame.Cursor())
		}
		_ = win.Frame()
		time.Sleep(time.Millisecond)
	}
	_ = win.ClickLabel("Terminal")
	if err := win.Frame(); err != nil {
		t.Fatal(err)
	}
	if v.blinkHidden {
		t.Fatal("cursor hidden in the first blink half")
	}
	if !v.blinkPending {
		t.Fatal("blinking cursor did not schedule the next frame")
	}
	if err := win.Advance(cursorBlinkPeriod); err != nil {
		t.Fatal(err)
	}
	if !v.blinkHidden {
		t.Fatal("cursor did not hide after one blink period")
	}
	if err := win.Advance(cursorBlinkPeriod); err != nil {
		t.Fatal(err)
	}
	if v.blinkHidden {
		t.Fatal("cursor did not return after two blink periods")
	}
	// An inactive window does not blink and leaves the cursor steady.
	if err := win.Driver().DeactivateWindow(); err != nil {
		t.Fatal(err)
	}
	if err := win.Frame(); err != nil {
		t.Fatal(err)
	}
	if v.blinkHidden {
		t.Fatal("inactive window hid the cursor")
	}
	if v.blinkPending {
		t.Fatal("inactive window still scheduled blink frames")
	}
	if err := win.Advance(cursorBlinkPeriod); err != nil {
		t.Fatal(err)
	}
	if v.blinkHidden {
		t.Fatal("inactive window started blinking on the clock")
	}
}

func colorNear(got, want [3]uint8) bool {
	d := func(a, b uint8) int {
		if a > b {
			return int(a - b)
		}
		return int(b - a)
	}
	return d(got[0], want[0]) <= 3 && d(got[1], want[1]) <= 3 && d(got[2], want[2]) <= 3
}

func TestPaddingColorModes(t *testing.T) {
	bg := [3]uint8{0x10, 0x10, 0x10}
	for _, tc := range []struct {
		mode string
		// suggest says which grid pixel the padding beside each row should
		// match: "bg" for the pane background, "red"/"green" for the row.
		row0, row1 string
	}{
		{"background", "bg", "bg"},
		{"extend", "red", "bg"},
		{"always", "red", "green"},
	} {
		t.Run(tc.mode, func(t *testing.T) {
			gate := filepath.Join(t.TempDir(), "go")
			script := "while [ ! -f " + gate + " ]; do sleep 0.01; done; " +
				"printf '\033[41m\033[2K\033[0m'; printf '\033[2;1H\033[42mab\033[0m'; printf '\033[?25l'; cat"
			v := &View{FontSize: 13, PaddingX: 12, PaddingY: 10, PaddingColor: tc.mode, Background: 0x101010}
			win := openViewSession(t, v, script)
			if err := os.WriteFile(gate, []byte("1"), 0o644); err != nil {
				t.Fatal(err)
			}
			deadline := time.Now().Add(5 * time.Second)
			for !strings.Contains(v.Session.Contents(), "ab") {
				if time.Now().After(deadline) {
					t.Fatalf("timeout, screen %q", v.Session.Contents())
				}
				_ = win.Frame()
				time.Sleep(time.Millisecond)
			}
			_ = win.Frame()
			img, err := win.Image()
			if err != nil {
				t.Fatal(err)
			}
			b := v.InnerBounds()
			_, ch := v.CellSize()
			cell := func(x, y int) [3]uint8 {
				c := img.RGBAAt(x, y)
				return [3]uint8{c.R, c.G, c.B}
			}
			// The grid row0 is red, row1 begins green; compare padding with
			// those real pixels instead of guessing the palette values.
			_ = b
			y0, y1 := int(b.Y+ch/2), int(b.Y+ch*1.5)
			gridRed := cell(int(b.X)+2, y0)
			gridGreen := cell(int(b.X)+2, y1)
			gridDefault := cell(int(b.X)+100, y1)
			if gridRed == bg || gridRed == gridGreen {
				t.Fatalf("grid row0 = %v gridGreen=%v bg=%v bounds=%+v ch=%v contents=%q", gridRed, gridGreen, bg, b, ch, v.Session.Contents())
			}
			if gridGreen == bg || gridGreen == gridRed {
				t.Fatalf("grid row1 = %v, want a custom green", gridGreen)
			}
			want := func(kind string) [3]uint8 {
				switch kind {
				case "red":
					return gridRed
				case "green":
					return gridGreen
				}
				return bg
			}
			if got := cell(3, y0); !colorNear(got, want(tc.row0)) {
				t.Fatalf("left padding row0 = %v, want %v", got, want(tc.row0))
			}
			if got := cell(3, y1); !colorNear(got, want(tc.row1)) {
				t.Fatalf("left padding row1 = %v, want %v", got, want(tc.row1))
			}
			if got := cell(390, y1); tc.mode == "always" {
				// The last cell of row1 is default; always extends that
				// neighbor background into the padding as well.
				if !colorNear(got, gridDefault) {
					t.Fatalf("right padding row1 = %v, want grid default %v", got, gridDefault)
				}
			}
			if got := cell(200, 3); tc.mode != "background" {
				if !colorNear(got, gridRed) {
					t.Fatalf("top padding = %v, want %v", got, gridRed)
				}
			}
		})
	}
}

func TestCursorBlinkDisabledStaysSteady(t *testing.T) {
	s, err := terminal.Start(pty.Options{Path: "/bin/sh", Args: []string{"sh", "-c", "printf 'x'; cat"}}, func() {})
	if errors.Is(err, os.ErrNotExist) && os.Getenv("VIVATERM_GHOSTTY_VT") == "" {
		t.Skip(err)
	}
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	s.SetCursor("block", false)
	v := &View{Session: s, FontSize: 13}
	var inv app.Invalidator
	win, err := headless.Open(v.Config(&inv), nil, headless.Options{Scale: 1})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { win.Close() })
	if err := win.Resize(400, 200); err != nil {
		t.Fatal(err)
	}
	if err := win.ClickLabel("Terminal"); err != nil {
		t.Fatal(err)
	}
	if err := win.Frame(); err != nil {
		t.Fatal(err)
	}
	if v.blinkPending {
		t.Fatal("disabled blink scheduled a frame")
	}
	for range 3 {
		if err := win.Advance(cursorBlinkPeriod); err != nil {
			t.Fatal(err)
		}
		if v.blinkHidden || v.blinkPending {
			t.Fatal("cursor blinked with cursorBlink disabled")
		}
	}
}

func TestCursorBlinkStopsWhenProcessExits(t *testing.T) {
	gate := filepath.Join(t.TempDir(), "go")
	script := "printf 'x'; while [ ! -f " + gate + " ]; do sleep 0.01; done; exit 0"
	s, err := terminal.Start(pty.Options{Path: "/bin/sh", Args: []string{"sh", "-c", script}}, func() {})
	if errors.Is(err, os.ErrNotExist) && os.Getenv("VIVATERM_GHOSTTY_VT") == "" {
		t.Skip(err)
	}
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	s.SetCursor("block", true)
	v := &View{Session: s, FontSize: 13}
	var inv app.Invalidator
	win, err := headless.Open(v.Config(&inv), nil, headless.Options{Scale: 1})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { win.Close() })
	if err := win.Resize(400, 200); err != nil {
		t.Fatal(err)
	}
	if err := win.ClickLabel("Terminal"); err != nil {
		t.Fatal(err)
	}
	if err := win.Frame(); err != nil {
		t.Fatal(err)
	}
	if !v.blinkPending {
		t.Fatal("blinking cursor did not schedule a frame before exit")
	}
	if err := os.WriteFile(gate, []byte("1"), 0o644); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for !s.Ended() {
		if err := win.Frame(); err != nil {
			t.Fatal(err)
		}
		if time.Now().After(deadline) {
			t.Fatalf("program did not exit; screen %q", s.Contents())
		}
		time.Sleep(time.Millisecond)
	}
	if err := win.Frame(); err != nil {
		t.Fatal(err)
	}
	if v.blinkPending || v.blinkHidden {
		t.Fatalf("ended session still blinks: pending=%v hidden=%v", v.blinkPending, v.blinkHidden)
	}
	for range 3 {
		if err := win.Advance(cursorBlinkPeriod); err != nil {
			t.Fatal(err)
		}
		if v.blinkPending || v.blinkHidden {
			t.Fatalf("ended session scheduled a blink frame: pending=%v hidden=%v", v.blinkPending, v.blinkHidden)
		}
	}
	// The exit notice strip is still drawn while the cursor does not blink.
	img, err := win.Image()
	if err != nil {
		t.Fatal(err)
	}
	b := v.InnerBounds()
	_, ch := v.CellSize()
	c := img.RGBAAt(int(b.X+b.Width-4), int(b.Y+b.Height-ch/2))
	if absInt(int(c.R)-0x32) > 6 || absInt(int(c.G)-0x36) > 6 || absInt(int(c.B)-0x40) > 6 {
		t.Fatalf("exit strip pixel = %v, want the exit bar color", [3]uint8{c.R, c.G, c.B})
	}
}

func TestPaddingMergedInverseSpanExtends(t *testing.T) {
	gate := filepath.Join(t.TempDir(), "go")
	script := "while [ ! -f " + gate + " ]; do sleep 0.01; done; " +
		"printf '\\033[48;2;220;222;228m\\033[2K\\033[0m'; " +
		"printf '\\033[1;1H\\033[7m \\033[0m'; " +
		"printf '\\033[3;1Hready'; " +
		"printf '\\033[?25l'; cat"
	v := &View{FontSize: 13, PaddingX: 12, PaddingY: 10, PaddingColor: "extend", Background: 0x101010}
	win := openViewSession(t, v, script)
	if err := os.WriteFile(gate, []byte("1"), 0o644); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for !strings.Contains(v.Session.Contents(), "ready") {
		if time.Now().After(deadline) {
			t.Fatalf("timeout, screen %q", v.Session.Contents())
		}
		_ = win.Frame()
		time.Sleep(time.Millisecond)
	}
	_ = win.Frame()
	img, err := win.Image()
	if err != nil {
		t.Fatal(err)
	}
	b := v.InnerBounds()
	cw, ch := v.CellSize()
	cell := func(x, y int) [3]uint8 {
		c := img.RGBAAt(x, y)
		return [3]uint8{c.R, c.G, c.B}
	}
	y0 := int(b.Y + ch/2)
	grid := cell(int(b.X+cw*2), y0)
	if !colorNear(grid, [3]uint8{220, 222, 228}) {
		t.Fatalf("grid row background = %v, want the merged inverse color", grid)
	}
	// The inverse cell at column 0 has the same background as its neighbor;
	// after merging the span is extendable, as main's row cache does.
	if got := cell(3, y0); !colorNear(got, grid) {
		t.Fatalf("left padding = %v, want merged span color %v", got, grid)
	}
}

func absInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}
