//go:build linux || darwin

package termview

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/headless"

	"vivaterm/internal/terminal"
	"vivaterm/internal/terminal/pty"
)

func openViewSized(t *testing.T, v *View, width, height int, script string) *headless.Session {
	t.Helper()
	s, err := terminal.Start(pty.Options{Path: "/bin/sh", Args: []string{"sh", "-c", script}}, func() {})
	if err != nil {
		t.Skip(err)
	}
	t.Cleanup(s.Close)
	v.Session = s
	var inv app.Invalidator
	config := v.Config(&inv)
	config.ClearColor = app.Color{Alpha: 1}
	win, err := headless.Open(config, nil, headless.Options{Scale: 1})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { win.Close() })
	if err := win.Resize(width, height); err != nil {
		t.Fatal(err)
	}
	if err := win.Frame(); err != nil {
		t.Fatal(err)
	}
	return win
}

func waitPaintedText(t *testing.T, v *View, win *headless.Session, want string) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !strings.Contains(v.Session.Contents(), want) {
		if time.Now().After(deadline) {
			t.Fatalf("timeout waiting for %q: %q", want, v.Session.Contents())
		}
		_ = win.Frame()
		time.Sleep(time.Millisecond)
	}
	if err := win.Frame(); err != nil {
		t.Fatal(err)
	}
}

func TestExtendPaddingCoversReverseCursorAndSpacerHead(t *testing.T) {
	const script = "stty raw -echo 2>/dev/null || true; printf 'READY\\r\\n'; cat"
	for _, mode := range []string{"extend", "always"} {
		v := &View{FontSize: 15, Background: 0x101010, PaddingX: 12, PaddingY: 10, PaddingColor: mode, Opacity: .5}
		win := openViewSized(t, v, 420, 240, script)
		waitPaintedText(t, v, win, "READY")
		cols, rows := v.Session.Size()
		// Reverse-video cells on the first and last row, and a wide character
		// that wraps at the end of the first row leaving a SpacerHead there.
		seq := fmt.Sprintf("\x1b[2J\x1b[H\x1b[7m \x1b[0m\x1b[1;%dHabcd中\x1b[%d;1H\x1b[7m \x1b[0m\x1b[?25l", cols-4, rows)
		v.Session.Text(seq, false)
		waitPaintedText(t, v, win, "abcd")
		_ = win.Frame()
		img, err := win.Image()
		if err != nil {
			t.Fatal(err)
		}
		b := v.InnerBounds()
		pane := v.paneBounds
		cw, _ := v.CellSize()
		base := [3]uint8{8, 8, 8} // #101010 at opacity .5
		at := func(x, y float32) [3]uint8 {
			c := img.RGBAAt(int(x), int(y))
			return [3]uint8{c.R, c.G, c.B}
		}
		topY := pane.Y + v.PaddingY/2
		bottomY := pane.Y + pane.Height - v.PaddingY/2
		if got := at(b.X+cw*.5, topY); got != base {
			t.Errorf("%s top reverse-cursor padding = %v, want base %v", mode, got, base)
		}
		if got := at(b.X+cw*.5, bottomY); got != base {
			t.Errorf("%s bottom reverse-cursor padding = %v, want base %v", mode, got, base)
		}
		if got := at(b.X+cw*(float32(cols)-.5), topY); got != base {
			t.Errorf("%s top SpacerHead padding = %v, want base %v", mode, got, base)
		}
	}
}

func TestViewRemainderUsesRenderBackground(t *testing.T) {
	const script = "printf '\\033]11;#102030\\033\\\\READY\\r\\n'; cat"
	for _, opacity := range []float32{1, .5, .3} {
		v := &View{FontSize: 15, Background: 0x204060, PaddingX: 10, PaddingY: 8, Opacity: opacity}
		win := openViewSized(t, v, 301, 180, script)
		waitPaintedText(t, v, win, "READY")
		_ = win.Frame()
		img, err := win.Image()
		if err != nil {
			t.Fatal(err)
		}
		b := v.InnerBounds()
		cw, ch := v.CellSize()
		cols, rows := int(b.Width/cw), int(b.Height/ch)
		remW, remH := b.Width-float32(cols)*cw, b.Height-float32(rows)*ch
		if remW <= .5 || remH <= .5 {
			t.Fatalf("setup remainders not fractional: width=%v height=%v", remW, remH)
		}
		want := [3]uint8{uint8(float32(0x10)*opacity + .5), uint8(float32(0x20)*opacity + .5), uint8(float32(0x30)*opacity + .5)}
		at := func(x, y float32) [3]uint8 {
			c := img.RGBAAt(int(x), int(y))
			return [3]uint8{c.R, c.G, c.B}
		}
		right := at(b.X+float32(cols)*cw+remW/2, b.Y+ch*1.5)
		bottom := at(b.X+cw*1.5, b.Y+float32(rows)*ch+remH/2)
		for name, got := range map[string][3]uint8{"right": right, "bottom": bottom} {
			for i := 0; i < 3; i++ {
				d := int(got[i]) - int(want[i])
				if d < -2 || d > 2 {
					t.Errorf("opacity %v %s remainder = %v, want render default %v", opacity, name, got, want)
					break
				}
			}
		}
	}
}
