//go:build linux || darwin

package termview

import (
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/headless"

	"vivaterm/internal/terminal"
	"vivaterm/internal/terminal/pty"
	"vivaterm/internal/terminal/vt"
)

func openScrollbarView(t *testing.T, v *View, script string, scale float64, hooks terminal.Hooks) (*terminal.Session, *headless.Session) {
	t.Helper()
	if v.FontSize == 0 {
		v.FontSize = 15
	}
	s, err := terminal.StartWith(pty.Options{Path: "/bin/sh", Args: []string{"sh", "-c", script}}, hooks, func() {})
	if errors.Is(err, os.ErrNotExist) && os.Getenv("VIVATERM_GHOSTTY_VT") == "" {
		t.Skip(err)
	}
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	v.Session = s
	var inv app.Invalidator
	win, err := headless.Open(v.Config(&inv), nil, headless.Options{Scale: scale})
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
	return s, win
}

func waitViewText(t *testing.T, s *terminal.Session, win *headless.Session, want string) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !strings.Contains(s.Contents(), want) {
		if err := win.Frame(); err != nil {
			t.Fatal(err)
		}
		if time.Now().After(deadline) {
			t.Fatalf("timeout waiting for %q; screen %q", want, s.Contents())
		}
		time.Sleep(time.Millisecond)
	}
	if err := win.Frame(); err != nil {
		t.Fatal(err)
	}
}

func scrollbackScript(lines int) string {
	return "i=0; while [ $i -lt " + intString(lines) + " ]; do printf 'line %03d\\r\\n' \"$i\"; i=$((i+1)); done; printf 'END\\r\\n'; cat"
}

func intString(n int) string {
	if n == 0 {
		return "0"
	}
	var b []byte
	for n > 0 {
		b = append([]byte{byte('0' + n%10)}, b...)
		n /= 10
	}
	return string(b)
}

func TestScrollbarVisibilityAndThumbGeometry(t *testing.T) {
	v := &View{Background: 0x000000}
	s, win := openScrollbarView(t, v, scrollbackScript(80), 1, terminal.Hooks{})
	waitViewText(t, s, win, "END")
	if sb := s.Scrollbar(); sb.Total <= sb.Len {
		t.Fatalf("setup scrollbar = %+v, want scrollback", sb)
	}
	thumb, ok := v.currentThumb()
	if !ok {
		t.Fatal("no scrollbar thumb")
	}
	baseImg, err := win.Image()
	if err != nil {
		t.Fatal(err)
	}
	base := baseImg.RGBAAt(int(thumb.X+thumb.Width/2), int(thumb.Y+thumb.Height/2))
	// Pointer inside the terminal (center) shows the thumb at the right edge.
	v.HoverPointer(gfx.PointerEvent{Kind: gfx.PointerMove, X: 100, Y: 100})
	if err := win.Frame(); err != nil {
		t.Fatal(err)
	}
	if thumb.X < v.paneBounds.X+v.paneBounds.Width-12 || thumb.X+thumb.Width > v.paneBounds.X+v.paneBounds.Width {
		t.Fatalf("thumb %+v outside right strip of pane %+v", thumb, v.paneBounds)
	}
	if thumb.Height < 24 || thumb.Y+thumb.Height > v.paneBounds.Y+v.paneBounds.Height-2+0.01 {
		t.Fatalf("thumb %+v outside track", thumb)
	}
	// At the bottom the thumb's bottom is inset 2 DIPs from the pane bottom.
	if d := v.paneBounds.Y + v.paneBounds.Height - 2 - (thumb.Y + thumb.Height); d > 0.01 || d < -0.01 {
		t.Fatalf("thumb bottom inset = %v, want 2", d)
	}
	img, err := win.Image()
	if err != nil {
		t.Fatal(err)
	}
	px := img.RGBAAt(int(thumb.X+thumb.Width/2), int(thumb.Y+thumb.Height/2))
	if px.R == base.R && px.G == base.G && px.B == base.B {
		t.Fatalf("thumb pixel at %+v looks like plain background %+v", thumb, base)
	}
	// Pointer outside hides it again.
	v.HoverPointer(gfx.PointerEvent{Kind: gfx.PointerExit})
	if err := win.Frame(); err != nil {
		t.Fatal(err)
	}
	img, err = win.Image()
	if err != nil {
		t.Fatal(err)
	}
	px = img.RGBAAt(int(thumb.X+thumb.Width/2), int(thumb.Y+thumb.Height/2))
	if px.R != base.R || px.G != base.G || px.B != base.B {
		t.Fatalf("hidden thumb pixel = %+v, want background %+v", px, base)
	}

	// Scrolling above the bottom moves the thumb up.
	s.Scroll(-10)
	if err := win.Frame(); err != nil {
		t.Fatal(err)
	}
	v.HoverPointer(gfx.PointerEvent{Kind: gfx.PointerMove, X: 100, Y: 100})
	if err := win.Frame(); err != nil {
		t.Fatal(err)
	}
	moved, ok := v.currentThumb()
	if !ok || moved.Y >= thumb.Y {
		t.Fatalf("thumb did not move up after scroll: before=%+v after=%+v", thumb, moved)
	}
}

func TestScrollbarHiddenWithoutScrollback(t *testing.T) {
	v := &View{Background: 0x000000}
	s, win := openScrollbarView(t, v, "printf 'short\\r\\n'; cat", 1, terminal.Hooks{})
	waitViewText(t, s, win, "short")
	right := v.paneBounds.X + v.paneBounds.Width - 4
	v.HoverPointer(gfx.PointerEvent{Kind: gfx.PointerMove, X: right, Y: 20})
	if v.overScrollbar(right, 20) {
		t.Fatalf("scrollbar took pointer without scrollback: %+v", s.Scrollbar())
	}
	if _, ok := v.currentThumb(); ok {
		t.Fatal("thumb exists without scrollback")
	}
	if err := win.Frame(); err != nil {
		t.Fatal(err)
	}
	img, err := win.Image()
	if err != nil {
		t.Fatal(err)
	}
	px := img.RGBAAt(int(right), 20)
	if px.R != 22 || px.G != 24 || px.B != 29 {
		t.Fatalf("no-scrollback strip painted %+v, want terminal background", px)
	}
}

func TestScrollbarDragTrackClickAndNoSelectionOrMouseReport(t *testing.T) {
	pointerEvents := 0
	hooks := terminal.Hooks{OnPointer: func(vt.MouseAction) { pointerEvents++ }}
	v := &View{Background: 0x000000}
	s, win := openScrollbarView(t, v, "printf '\\033[?1000h\\033[?1006h'; "+scrollbackScript(80), 1, hooks)
	waitViewText(t, s, win, "END")
	if !s.MouseTracking() {
		t.Fatal("mouse reporting not enabled")
	}
	if err := win.Frame(); err != nil {
		t.Fatal(err)
	}
	sb := s.Scrollbar()
	thumb, ok := v.currentThumb()
	if !ok {
		t.Fatal("no thumb")
	}
	x := thumb.X + thumb.Width/2
	// Press on the thumb away from its top and release: no jump.
	y := thumb.Y + thumb.Height/2
	if err := win.Press(x, y); err != nil {
		t.Fatal(err)
	}
	if err := win.Release(x, y); err != nil {
		t.Fatal(err)
	}
	if err := win.Frame(); err != nil {
		t.Fatal(err)
	}
	if got := s.Scrollbar(); absInt(int(got.Offset)-int(sb.Offset)) > 1 {
		t.Fatalf("press on thumb jumped offset %d -> %d", sb.Offset, got.Offset)
	}
	// Drag from the thumb to the top of the track: offset goes to the top.
	thumb, _ = v.currentThumb()
	x = thumb.X + thumb.Width/2
	y = thumb.Y + thumb.Height - 2
	if err := win.Press(x, y); err != nil {
		t.Fatal(err)
	}
	if err := win.Move(x, v.paneBounds.Y+4); err != nil {
		t.Fatal(err)
	}
	if err := win.Release(x, v.paneBounds.Y+4); err != nil {
		t.Fatal(err)
	}
	if err := win.Frame(); err != nil {
		t.Fatal(err)
	}
	if got := s.Scrollbar(); got.Offset != 0 {
		t.Fatalf("drag to top offset = %d, want 0", got.Offset)
	}
	// Click the lower track: the thumb centers on the pointer and scrolls.
	y = v.paneBounds.Y + v.paneBounds.Height*3/4
	if err := win.Press(x, y); err != nil {
		t.Fatal(err)
	}
	if err := win.Release(x, y); err != nil {
		t.Fatal(err)
	}
	if err := win.Frame(); err != nil {
		t.Fatal(err)
	}
	got := s.Scrollbar()
	if got.Offset == 0 || got.Offset >= got.Total-got.Len {
		t.Fatalf("track click offset = %d, want interior of 0..%d", got.Offset, got.Total-got.Len)
	}
	thumb, _ = v.currentThumb()
	if center := thumb.Y + thumb.Height/2; abs32(center-y) > 2 {
		t.Fatalf("track click thumb center = %v, want pointer %v", center, y)
	}
	// Dragging far below the track clamps at the bottom.
	thumb, _ = v.currentThumb()
	if err := win.Press(x, thumb.Y+thumb.Height/2); err != nil {
		t.Fatal(err)
	}
	if err := win.Move(x, v.paneBounds.Y+v.paneBounds.Height+200); err != nil {
		t.Fatal(err)
	}
	if err := win.Release(x, v.paneBounds.Y+v.paneBounds.Height+200); err != nil {
		t.Fatal(err)
	}
	if err := win.Frame(); err != nil {
		t.Fatal(err)
	}
	got = s.Scrollbar()
	if got.Offset != got.Total-got.Len {
		t.Fatalf("drag past bottom offset = %d, want %d", got.Offset, got.Total-got.Len)
	}
	if pointerEvents != 0 {
		t.Fatalf("scrollbar drag sent %d pointer events to the program", pointerEvents)
	}
	if sel := s.Selection(); sel != "" {
		t.Fatalf("scrollbar drag created selection %q", sel)
	}
	if v.barHeld {
		t.Fatal("scrollbar drag did not end on release")
	}
}

func TestScrollbarSuppressesLinkHoverAndClick(t *testing.T) {
	// Put a URL at the right edge of a viewport that has scrollback.
	script := "i=0; while [ $i -lt 40 ]; do printf 'line %03d\\r\\n' \"$i\"; i=$((i+1)); done; " +
		"printf '\\033[8;1H                                              https://example.com/very/long/path/here\\r\\n'; cat"
	v := &View{Background: 0x000000, Links: LinkSettings{Open: true, URL: true, Hover: true}}
	opened := false
	v.OnOpenLink = func(kind, link, dir string) { opened = true }
	s, win := openScrollbarView(t, v, script, 1, terminal.Hooks{})
	waitViewText(t, s, win, "long/path/here")
	if sb := s.Scrollbar(); sb.Total <= sb.Len {
		t.Fatalf("link test lacks scrollback: %+v", sb)
	}
	right := v.paneBounds.X + v.paneBounds.Width - 6
	y := v.paneBounds.Y + 7*v.cellH + v.cellH/2
	v.HoverPointer(gfx.PointerEvent{Kind: gfx.PointerMove, X: right, Y: y})
	if err := win.Frame(); err != nil {
		t.Fatal(err)
	}
	if v.hoverActive {
		t.Fatal("link hovered under scrollbar strip")
	}
	v.Pointer(gfx.PointerEvent{Kind: gfx.PointerDown, Button: gfx.PointerButtonPrimary, X: right, Y: y})
	v.Pointer(gfx.PointerEvent{Kind: gfx.PointerUp, Button: gfx.PointerButtonPrimary, X: right, Y: y})
	if opened {
		t.Fatal("click over scrollbar strip opened a link")
	}
	if v.barHeld {
		t.Fatal("scrollbar drag stayed held after release")
	}
}

func TestScrollbarScaleHitAndDraw(t *testing.T) {
	for _, scale := range []float64{1.25, 2} {
		v := &View{Background: 0x000000}
		s, win := openScrollbarView(t, v, scrollbackScript(60), scale, terminal.Hooks{})
		waitViewText(t, s, win, "END")
		thumb, ok := scrollbarThumb(v.paneBounds, s.Scrollbar())
		if !ok {
			t.Fatalf("scale %v no thumb", scale)
		}
		x := thumb.X + thumb.Width/2
		v.HoverPointer(gfx.PointerEvent{Kind: gfx.PointerMove, X: x, Y: thumb.Y + thumb.Height/2})
		if err := win.Frame(); err != nil {
			t.Fatal(err)
		}
		img, err := win.Image()
		if err != nil {
			t.Fatal(err)
		}
		px := img.RGBAAt(int(x*float32(scale)), int((thumb.Y+thumb.Height/2)*float32(scale)))
		if px.R == 0 && px.G == 0 && px.B == 0 {
			t.Fatalf("scale %v thumb not drawn at logical center %v,%v", scale, x, thumb.Y+thumb.Height/2)
		}
		// A press on the thumb at fractional scale starts dragging; moving to
		// the top of the track scrolls to offset 0.
		if err := win.Press(x, thumb.Y+thumb.Height/2); err != nil {
			t.Fatal(err)
		}
		if err := win.Move(x, v.paneBounds.Y+4); err != nil {
			t.Fatal(err)
		}
		if err := win.Release(x, v.paneBounds.Y+4); err != nil {
			t.Fatal(err)
		}
		if err := win.Frame(); err != nil {
			t.Fatal(err)
		}
		if got := s.Scrollbar(); got.Offset != 0 {
			t.Fatalf("scale %v drag to top offset = %d, want 0", scale, got.Offset)
		}
	}
}

func TestScrollbarThumbTinyPane(t *testing.T) {
	sb := vt.Scrollbar{Total: 10, Offset: 0, Len: 3}
	for _, h := range []float32{0, 1, 2, 3, 4} {
		if _, ok := scrollbarThumb(gfx.Rect{X: 0, Y: 0, Width: 100, Height: h}, sb); ok {
			t.Fatalf("height %v produced a thumb, want none", h)
		}
	}
	thumb, ok := scrollbarThumb(gfx.Rect{X: 0, Y: 0, Width: 100, Height: 5}, sb)
	if !ok || thumb.Height <= 0 {
		t.Fatalf("height 5 thumb = %+v, ok=%v; want positive height", thumb, ok)
	}
}
