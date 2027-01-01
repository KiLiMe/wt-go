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
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/headless"

	"vivaterm/internal/palette"
	"vivaterm/internal/terminal"
	"vivaterm/internal/terminal/pty"
)

func TestBlockCursorSolidFillAndTextColor(t *testing.T) {
	dir := t.TempDir()
	b0 := []byte("abc\x1b[5;1H")
	b1 := []byte("MARK\x1b[1;2H")
	f0, f1 := filepath.Join(dir, "b0"), filepath.Join(dir, "b1")
	if err := os.WriteFile(f0, b0, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(f1, b1, 0o644); err != nil {
		t.Fatal(err)
	}
	script := filepath.Join(dir, "run.sh")
	body := "#!/bin/sh\ncat " + imageShellQuote(f0) + "\nprintf 'READY\\n'\nread _\ncat " + imageShellQuote(f1) + "\nread _\n"
	if err := os.WriteFile(script, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
	s, err := terminal.Start(pty.Options{Path: "/bin/sh", Args: []string{"sh", script}}, func() {})
	if errors.Is(err, os.ErrNotExist) && os.Getenv("VIVATERM_GHOSTTY_VT") == "" {
		t.Skip(err)
	}
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	s.SetColors(palette.Colors{Background: 0x000000, Foreground: 0xffffff, Cursor: 0xff0000})
	s.SetCursor("block", false)
	v := &View{Session: s, FontSize: 15}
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
	await := func(marker string) {
		t.Helper()
		deadline := time.Now().Add(5 * time.Second)
		for !strings.Contains(s.Contents(), marker) {
			if err := win.Frame(); err != nil {
				t.Fatal(err)
			}
			if time.Now().After(deadline) {
				t.Fatalf("timeout waiting for %q; screen %q", marker, s.Contents())
			}
			time.Sleep(time.Millisecond)
		}
	}
	await("READY")
	if err := s.Text("go\n", false); err != nil {
		t.Fatal(err)
	}
	await("MARK")
	if err := win.Frame(); err != nil {
		t.Fatal(err)
	}
	b := v.InnerBounds()
	cw, ch := v.CellSize()
	cell := gfx.Rect{X: b.X + cw, Y: b.Y, Width: cw, Height: ch}
	if v.cursor != cell {
		t.Fatalf("cursor rect = %+v, want cell %+v", v.cursor, cell)
	}
	img, err := win.Image()
	if err != nil {
		t.Fatal(err)
	}
	at := func(x, y int) [3]uint8 {
		r, g, b, _ := img.At(x, y).RGBA()
		return [3]uint8{uint8(r >> 8), uint8(g >> 8), uint8(b >> 8)}
	}
	// The cell behind the block is solid cursor color (red), not a translucent
	// foreground tint over the terminal background.
	if got := at(int(cell.X+1), int(cell.Y+1)); got != [3]uint8{255, 0, 0} {
		t.Fatalf("block cursor fill pixel = %v, want solid red", got)
	}
	var red, dark, light int
	for y := int(cell.Y); y < int(cell.Y+cell.Height); y++ {
		for x := int(cell.X); x < int(cell.X+cell.Width); x++ {
			c := at(x, y)
			if c[0] > 200 && c[1] < 60 && c[2] < 60 {
				red++
			}
			if c[0] < 60 && c[1] < 40 && c[2] < 40 {
				dark++
			}
			if c[0] > 100 && c[1] > 100 && c[2] > 100 {
				light++
			}
		}
	}
	if red == 0 {
		t.Fatal("block cursor cell has no solid cursor fill")
	}
	if dark == 0 {
		t.Fatal("block cursor text was not drawn in the cursor text color")
	}
	if light != 0 {
		t.Fatalf("block cursor cell still shows normal light foreground text (%d pixels)", light)
	}
}
