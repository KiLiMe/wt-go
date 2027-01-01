//go:build linux || darwin

package termview

import (
	"strings"
	"testing"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/headless"

	"vivaterm/internal/terminal"
)

// Actually use the existing openScrollbarView helper, which gives a headless
// window with a real PTY and resize.
func autoscrollFixture(t *testing.T, v *View, script string) (*terminal.Session, *headless.Session) {
	t.Helper()
	s, win := openScrollbarView(t, v, script, 1, terminal.Hooks{})
	waitViewText(t, s, win, "END")
	return s, win
}

func lineScript(n int) string {
	return "i=0; while [ $i -lt " + intString(n) + " ]; do printf 'L%02d-abcdefghij\\r\\n' \"$i\"; i=$((i+1)); done; printf 'END\\r\\n'; cat"
}

func TestSelectionAutoscrollTopBottomAndAnchor(t *testing.T) {
	v := &View{FontSize: 15, PaddingY: 20, Background: 0x000000}
	s, win := autoscrollFixture(t, v, lineScript(50))
	if sb := s.Scrollbar(); sb.Total <= sb.Len || sb.Offset == 0 {
		t.Fatalf("fixture scrollbar = %+v, want scrollback at bottom", sb)
	}
	if v.bounds.Y != 20 {
		t.Fatalf("inner bounds = %+v, want padding y 20", v.bounds)
	}
	anchorY := v.bounds.Y + 3*v.cellH + 5
	// Press and drag above the grid into the top padding.
	v.Pointer(gfx.PointerEvent{Kind: gfx.PointerDown, Button: gfx.PointerButtonPrimary, X: 1, Y: anchorY})
	v.Pointer(gfx.PointerEvent{Kind: gfx.PointerMove, X: 1, Y: 5})
	if !v.ticking {
		t.Fatal("drag above grid did not start autoscroll tick")
	}
	before := s.Scrollbar().Offset
	if err := win.Frame(); err != nil {
		t.Fatal(err)
	}
	sel0 := s.Selection()
	if sel0 == "" {
		t.Fatal("drag made no selection")
	}
	for i := 0; i < 3; i++ {
		if err := win.Advance(autoScrollInterval); err != nil {
			t.Fatal(err)
		}
		if err := win.Frame(); err != nil {
			t.Fatal(err)
		}
	}
	after := s.Scrollbar().Offset
	if after != before-3 {
		t.Fatalf("three ticks scrolled offset %d -> %d, want %d", before, after, before-3)
	}
	sel1 := s.Selection()
	if len(sel1) <= len(sel0) {
		t.Fatalf("autoscroll did not extend selection: %q -> %q", sel0, sel1)
	}
	if !strings.Contains(sel1, "L") {
		t.Fatalf("selection after scrolling lacks lines: %q", sel1)
	}
	// Moving back inside the grid stops ticking and leaves the selection.
	insideY := v.bounds.Y + 2*v.cellH + 5
	v.Pointer(gfx.PointerEvent{Kind: gfx.PointerMove, X: 1, Y: insideY})
	if v.ticking {
		t.Fatal("returning inside grid left ticking active")
	}
	stableOffset, stableSel := s.Scrollbar().Offset, s.Selection()
	if err := win.Advance(3 * autoScrollInterval); err != nil {
		t.Fatal(err)
	}
	if err := win.Frame(); err != nil {
		t.Fatal(err)
	}
	if s.Scrollbar().Offset != stableOffset || s.Selection() != stableSel {
		t.Fatalf("autoscroll continued after returning inside: offset %d->%d sel %q->%q", stableOffset, s.Scrollbar().Offset, stableSel, s.Selection())
	}

	// Drag above the top again until the scrollback boundary; ticking must stop
	// there rather than reschedule forever.
	v.Pointer(gfx.PointerEvent{Kind: gfx.PointerMove, X: 1, Y: 5})
	for i := 0; i < 100 && s.Scrollbar().Offset > 0; i++ {
		if err := win.Advance(autoScrollInterval); err != nil {
			t.Fatal(err)
		}
		if err := win.Frame(); err != nil {
			t.Fatal(err)
		}
	}
	if got := s.Scrollbar().Offset; got != 0 {
		t.Fatalf("offset at top = %d, want 0", got)
	}
	if v.ticking {
		t.Fatal("autoscroll kept ticking at the top boundary")
	}
	topSel := s.Selection()
	if err := win.Advance(5 * autoScrollInterval); err != nil {
		t.Fatal(err)
	}
	if err := win.Frame(); err != nil {
		t.Fatal(err)
	}
	if s.Selection() != topSel || s.Scrollbar().Offset != 0 {
		t.Fatal("autoscroll changed selection/offset after top boundary")
	}

	// Now drag below the grid into the bottom padding: scroll down one row per
	// tick until the bottom boundary.
	v.Pointer(gfx.PointerEvent{Kind: gfx.PointerMove, X: 1, Y: v.bounds.Y + 1*v.cellH + 5})
	// Re-anchor a new press inside the grid before dragging below it.
	v.Pointer(gfx.PointerEvent{Kind: gfx.PointerUp, Button: gfx.PointerButtonPrimary, X: 1, Y: v.bounds.Y + 1*v.cellH + 5})
	v.Pointer(gfx.PointerEvent{Kind: gfx.PointerDown, Button: gfx.PointerButtonPrimary, X: 1, Y: v.bounds.Y + 1*v.cellH + 5})
	v.Pointer(gfx.PointerEvent{Kind: gfx.PointerMove, X: 1, Y: v.paneBounds.Y + v.paneBounds.Height - 4})
	if !v.ticking {
		t.Fatal("drag below grid did not start autoscroll tick")
	}
	if err := win.Frame(); err != nil {
		t.Fatal(err)
	}
	if err := win.Advance(autoScrollInterval); err != nil {
		t.Fatal(err)
	}
	if err := win.Frame(); err != nil {
		t.Fatal(err)
	}
	if got := s.Scrollbar().Offset; got != 1 {
		t.Fatalf("one downward tick offset = %d, want 1", got)
	}
	for i := 0; i < 100 && v.ticking; i++ {
		if err := win.Advance(autoScrollInterval); err != nil {
			t.Fatal(err)
		}
		if err := win.Frame(); err != nil {
			t.Fatal(err)
		}
	}
	sb := s.Scrollbar()
	if sb.Offset != sb.Total-sb.Len {
		t.Fatalf("down autoscroll stopped at offset %d, want %d", sb.Offset, sb.Total-sb.Len)
	}
	if v.ticking {
		t.Fatal("autoscroll kept ticking at the bottom boundary")
	}
	v.Pointer(gfx.PointerEvent{Kind: gfx.PointerUp, Button: gfx.PointerButtonPrimary, X: 1, Y: v.paneBounds.Y + v.paneBounds.Height - 4})
	if v.ticking {
		t.Fatal("release left ticking")
	}
}

func TestSelectionAutoscrollCancelAndShiftExtension(t *testing.T) {
	v := &View{FontSize: 15, PaddingY: 20, Background: 0x000000}
	s, win := autoscrollFixture(t, v, lineScript(40))
	// Start a drag above the grid, then cancel it as a window cancel/overlay
	// would: ticking must stop and no further scroll happens.
	v.Pointer(gfx.PointerEvent{Kind: gfx.PointerDown, Button: gfx.PointerButtonPrimary, X: 1, Y: v.bounds.Y + 3*v.cellH + 5})
	v.Pointer(gfx.PointerEvent{Kind: gfx.PointerMove, X: 1, Y: 5})
	if err := win.Frame(); err != nil {
		t.Fatal(err)
	}
	if !v.ticking {
		t.Fatal("drag did not start ticking")
	}
	v.CancelPointer()
	if v.ticking {
		t.Fatal("CancelPointer left ticking")
	}
	off := s.Scrollbar().Offset
	if err := win.Advance(3 * autoScrollInterval); err != nil {
		t.Fatal(err)
	}
	if err := win.Frame(); err != nil {
		t.Fatal(err)
	}
	if s.Scrollbar().Offset != off {
		t.Fatalf("autoscroll ran after cancellation: %d -> %d", off, s.Scrollbar().Offset)
	}

	// Shift-drag extends an existing selection past the top edge and autoscrolls.
	v.Pointer(gfx.PointerEvent{Kind: gfx.PointerDown, Button: gfx.PointerButtonPrimary, X: 1, Y: v.bounds.Y + 4*v.cellH + 5})
	v.Pointer(gfx.PointerEvent{Kind: gfx.PointerMove, X: 40, Y: v.bounds.Y + 4*v.cellH + 5})
	v.Pointer(gfx.PointerEvent{Kind: gfx.PointerUp, Button: gfx.PointerButtonPrimary, X: 40, Y: v.bounds.Y + 4*v.cellH + 5})
	baseSel := s.Selection()
	if baseSel == "" {
		t.Fatal("no seed selection")
	}
	v.Pointer(gfx.PointerEvent{Kind: gfx.PointerDown, Button: gfx.PointerButtonPrimary, Modifiers: gfx.ModifierShift, X: 5, Y: v.bounds.Y + 2*v.cellH + 5})
	v.Pointer(gfx.PointerEvent{Kind: gfx.PointerMove, Modifiers: gfx.ModifierShift, X: 5, Y: 5})
	if !v.ticking {
		t.Fatal("Shift-drag past top did not tick")
	}
	if err := win.Frame(); err != nil {
		t.Fatal(err)
	}
	before := s.Scrollbar().Offset
	if err := win.Advance(autoScrollInterval); err != nil {
		t.Fatal(err)
	}
	if err := win.Frame(); err != nil {
		t.Fatal(err)
	}
	if s.Scrollbar().Offset != before-1 {
		t.Fatalf("Shift-drag tick offset %d -> %d", before, s.Scrollbar().Offset)
	}
	if s.Selection() == baseSel {
		t.Fatal("Shift-drag autoscroll did not extend selection")
	}
	v.Pointer(gfx.PointerEvent{Kind: gfx.PointerUp, Button: gfx.PointerButtonPrimary, Modifiers: gfx.ModifierShift, X: 5, Y: 5})
	if v.ticking {
		t.Fatal("Shift-drag release left ticking")
	}
}

func TestSelectionAutoscrollAltRectangleAndMouseTrackingShift(t *testing.T) {
	// Alt rectangle drag autoscrolls and keeps the rectangular column range.
	v := &View{FontSize: 15, PaddingY: 20, Background: 0x000000}
	s, win := autoscrollFixture(t, v, lineScript(40))
	v.Pointer(gfx.PointerEvent{Kind: gfx.PointerDown, Button: gfx.PointerButtonPrimary, Modifiers: gfx.ModifierAlt, X: 1, Y: v.bounds.Y + 2*v.cellH + 5})
	v.Pointer(gfx.PointerEvent{Kind: gfx.PointerMove, Modifiers: gfx.ModifierAlt, X: 2*v.cellW - 1, Y: 5})
	if !v.ticking {
		t.Fatal("Alt rectangle drag did not tick")
	}
	if err := win.Frame(); err != nil {
		t.Fatal(err)
	}
	if err := win.Advance(autoScrollInterval); err != nil {
		t.Fatal(err)
	}
	if err := win.Frame(); err != nil {
		t.Fatal(err)
	}
	sel := s.Selection()
	lines := strings.Split(strings.TrimSpace(sel), "\n")
	if len(lines) < 2 {
		t.Fatalf("rectangle selection did not span rows: %q", sel)
	}
	for _, line := range lines {
		if len([]rune(line)) > 2 {
			t.Fatalf("Alt rectangle selection leaked columns: %q", sel)
		}
	}
	v.Pointer(gfx.PointerEvent{Kind: gfx.PointerUp, Button: gfx.PointerButtonPrimary, Modifiers: gfx.ModifierAlt, X: 2*v.cellW - 1, Y: 5})

	// In mouse reporting mode Shift drags select and autoscroll.
	mouseScript := "printf '\\033[?1000h\\033[?1006h'; " + lineScript(40)
	v2 := &View{FontSize: 15, PaddingY: 20, Background: 0x000000}
	s2, win2 := openScrollbarView(t, v2, mouseScript, 1, terminal.Hooks{})
	waitViewText(t, s2, win2, "END")
	if !s2.MouseTracking() {
		t.Fatal("mouse tracking not enabled")
	}
	v2.Pointer(gfx.PointerEvent{Kind: gfx.PointerDown, Button: gfx.PointerButtonPrimary, Modifiers: gfx.ModifierShift, X: 1, Y: v2.bounds.Y + 2*v2.cellH + 5})
	v2.Pointer(gfx.PointerEvent{Kind: gfx.PointerMove, Modifiers: gfx.ModifierShift, X: 1, Y: 5})
	if !v2.ticking {
		t.Fatal("Shift mouse-tracking drag did not tick")
	}
	off := s2.Scrollbar().Offset
	if err := win2.Frame(); err != nil {
		t.Fatal(err)
	}
	if err := win2.Advance(autoScrollInterval); err != nil {
		t.Fatal(err)
	}
	if err := win2.Frame(); err != nil {
		t.Fatal(err)
	}
	if s2.Scrollbar().Offset != off-1 {
		t.Fatalf("mouse-tracking Shift autoscroll offset %d -> %d", off, s2.Scrollbar().Offset)
	}
	if !strings.Contains(s2.Selection(), "L") {
		t.Fatalf("mouse-tracking Shift selection = %q", s2.Selection())
	}
}

func TestAutoscrollNoScheduledFramesAfterReturn(t *testing.T) {
	v := &View{FontSize: 15, PaddingY: 20, Background: 0x000000}
	s, win := autoscrollFixture(t, v, lineScript(30))
	v.Pointer(gfx.PointerEvent{Kind: gfx.PointerDown, Button: gfx.PointerButtonPrimary, X: 1, Y: v.bounds.Y + 3*v.cellH + 5})
	v.Pointer(gfx.PointerEvent{Kind: gfx.PointerMove, X: 1, Y: 5})
	if err := win.Frame(); err != nil {
		t.Fatal(err)
	}
	// Return inside before the 40 ms deadline: no tick may happen on Advance.
	v.Pointer(gfx.PointerEvent{Kind: gfx.PointerMove, X: 1, Y: v.bounds.Y + 3*v.cellH + 5})
	off := s.Scrollbar().Offset
	sel := s.Selection()
	if err := win.Advance(10 * autoScrollInterval); err != nil {
		t.Fatal(err)
	}
	if err := win.Frame(); err != nil {
		t.Fatal(err)
	}
	if s.Scrollbar().Offset != off || s.Selection() != sel {
		t.Fatalf("returned drag still scrolled: %d->%d sel %q->%q", off, s.Scrollbar().Offset, sel, s.Selection())
	}
	if v.ticking {
		t.Fatal("ticking remained set after returning inside")
	}
	v.Pointer(gfx.PointerEvent{Kind: gfx.PointerUp, Button: gfx.PointerButtonPrimary, X: 1, Y: v.bounds.Y + 3*v.cellH + 5})
}

func TestSelectionAutoscrollStopsWhenWindowInactive(t *testing.T) {
	v := &View{FontSize: 15, PaddingY: 20, Background: 0x000000}
	s, win := autoscrollFixture(t, v, lineScript(40))
	v.Pointer(gfx.PointerEvent{Kind: gfx.PointerDown, Button: gfx.PointerButtonPrimary, X: 1, Y: v.bounds.Y + 3*v.cellH + 5})
	v.Pointer(gfx.PointerEvent{Kind: gfx.PointerMove, X: 1, Y: 5})
	if err := win.Frame(); err != nil {
		t.Fatal(err)
	}
	if err := win.Advance(autoScrollInterval); err != nil {
		t.Fatal(err)
	}
	if err := win.Frame(); err != nil {
		t.Fatal(err)
	}
	before := s.Scrollbar().Offset
	if err := win.Driver().DeactivateWindow(); err != nil {
		t.Fatal(err)
	}
	if err := win.Frame(); err != nil {
		t.Fatal(err)
	}
	if err := win.Advance(3 * autoScrollInterval); err != nil {
		t.Fatal(err)
	}
	if err := win.Frame(); err != nil {
		t.Fatal(err)
	}
	if got := s.Scrollbar().Offset; got != before {
		t.Fatalf("inactive window kept autoscrolling: %d -> %d", before, got)
	}
	if v.ticking {
		t.Fatal("inactive window left ticking set")
	}
	if err := win.Driver().ActivateWindow(); err != nil {
		t.Fatal(err)
	}
	v.Pointer(gfx.PointerEvent{Kind: gfx.PointerUp, Button: gfx.PointerButtonPrimary, X: 1, Y: 5})
}
