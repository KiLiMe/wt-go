//go:build linux || darwin

package termview

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/vivaui/viva/gfx"
)

func waitScrollLog(t *testing.T, path string, ok func(string) bool) string {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		data, err := os.ReadFile(path)
		if err == nil && ok(string(data)) {
			return string(data)
		}
		if time.Now().After(deadline) {
			t.Fatalf("timeout waiting for scroll log %q (err %v)", data, err)
		}
		time.Sleep(time.Millisecond)
	}
}

func TestWheelDiscretePreciseAndPages(t *testing.T) {
	s := startView(t, "i=0; while [ $i -lt 100 ]; do printf 'line %03d\\r\\n' \"$i\"; i=$((i+1)); done; printf 'END\\r\\n'; cat")
	waitView(t, s, "scrollback output", func() bool { return strings.Contains(s.Contents(), "END") })
	v := &View{Session: s, ScrollMultiplier: 1}
	offset := func() int { return int(s.Scrollbar().Offset) }
	bottom := offset()
	if bottom < 30 {
		t.Fatalf("scrollback setup = %+v, want enough history", s.Scrollbar())
	}

	// One discrete notch is three rows regardless of the cell height.
	v.Scroll(gfx.ScrollEvent{X: 10, Y: 10, DeltaY: -48})
	if got := offset(); got != bottom-3 {
		t.Fatalf("discrete notch at 16 DIP cells = %d, want %d", got, bottom-3)
	}
	v.cursor.Height = 32
	v.Scroll(gfx.ScrollEvent{X: 10, Y: 10, DeltaY: -48})
	if got := offset(); got != bottom-6 {
		t.Fatalf("discrete notch at 32 DIP cells = %d, want %d", got, bottom-6)
	}
	v.ScrollMultiplier = 2
	v.Scroll(gfx.ScrollEvent{X: 10, Y: 10, DeltaY: -48})
	if got := offset(); got != bottom-12 {
		t.Fatalf("discrete notch with multiplier 2 = %d, want %d", got, bottom-12)
	}

	// Fractions of a notch carry over.
	s.Scroll(1000)
	v.wheel = 0
	v.cursor.Height = 16
	v.ScrollMultiplier = .5
	v.Scroll(gfx.ScrollEvent{X: 10, Y: 10, DeltaY: -48})
	if got := offset(); got != bottom-1 {
		t.Fatalf("first half-multiplier notch = %d, want %d", got, bottom-1)
	}
	v.Scroll(gfx.ScrollEvent{X: 10, Y: 10, DeltaY: -48})
	if got := offset(); got != bottom-3 {
		t.Fatalf("second half-multiplier notch = %d, want %d", got, bottom-3)
	}

	// Precise scrolling converts distance by the cell height and precision multiplier.
	s.Scroll(1000)
	v.wheel = 0
	v.cursor.Height = 20
	v.ScrollMultiplier = 1
	v.Scroll(gfx.ScrollEvent{X: 10, Y: 10, DeltaY: -60, Precise: true})
	if got := offset(); got != bottom-3 {
		t.Fatalf("precise 60 DIP at 20 DIP cells = %d, want %d", got, bottom-3)
	}
	s.Scroll(1000)
	v.wheel = 0
	v.ScrollMultiplier = 2
	v.Scroll(gfx.ScrollEvent{X: 10, Y: 10, DeltaY: -60, Precise: true})
	if got := offset(); got != bottom-6 {
		t.Fatalf("precise multiplier 2 = %d, want %d", got, bottom-6)
	}

	// One page notch moves rows-1 lines, preserving context. scrollMultiplier
	// is still 2 from above; Pages bypasses it.
	_, rows := s.Size()
	page := rows - 1
	s.Scroll(1000)
	res := v.Scroll(gfx.ScrollEvent{X: 10, Y: 10, DeltaY: -100, Pages: -1})
	if !res.Handled || offset() != bottom-page {
		t.Fatalf("page up = %d handled %v, want %d", offset(), res.Handled, bottom-page)
	}
	v.Scroll(gfx.ScrollEvent{X: 10, Y: 10, DeltaY: 100, Pages: 1})
	if got := offset(); got != bottom {
		t.Fatalf("page down = %d, want %d", got, bottom)
	}
}

func TestWheelHorizontalAndMouseTracking(t *testing.T) {
	logPath := filepath.Join(t.TempDir(), "mouse.bin")
	script := "stty raw -echo 2>/dev/null || true; printf '\\033[?1049h'; printf '\\033[?1000h\\033[?1006h'; printf 'READY\\r\\n'; exec cat > '" + logPath + "'"
	s := startView(t, script)
	waitView(t, s, "mouse reporting", func() bool {
		return s.AltScreen() && s.MouseTracking() && strings.Contains(s.Contents(), "READY")
	})
	waitScrollLog(t, logPath, func(string) bool { return true })
	v := &View{Session: s, ScrollMultiplier: 1}

	// A sideways wheel goes to a program tracking the mouse, including in the
	// alternate screen, as buttons 6 and 7.
	if res := v.Scroll(gfx.ScrollEvent{X: 8, Y: 8, DeltaX: 48}); !res.Handled {
		t.Fatal("tracked horizontal wheel was not consumed")
	}
	waitScrollLog(t, logPath, func(got string) bool { return strings.Count(got, "\x1b[<67;") >= 3 })
	if res := v.Scroll(gfx.ScrollEvent{X: 8, Y: 8, DeltaX: -48}); !res.Handled {
		t.Fatal("tracked horizontal left wheel was not consumed")
	}
	waitScrollLog(t, logPath, func(got string) bool { return strings.Count(got, "\x1b[<66;") >= 3 })

	// A vertical wheel is still a mouse report on an alternate screen that has
	// alternate scroll enabled; mouse tracking takes precedence over mode 1007.
	if res := v.Scroll(gfx.ScrollEvent{X: 8, Y: 8, DeltaY: -48}); !res.Handled {
		t.Fatal("tracked vertical wheel was not consumed")
	}
	waitScrollLog(t, logPath, func(got string) bool { return strings.Count(got, "\x1b[<64;") >= 3 })
	got := waitScrollLog(t, logPath, func(got string) bool { return strings.Count(got, "\x1b[<64;") >= 3 })
	if strings.Contains(got, "\x1b[A") {
		t.Fatalf("mouse wheel also sent alternate-scroll arrows: %q", got)
	}

	// Shift keeps a sideways gesture for the surrounding handler: it is
	// unhandled and sends no mouse report.
	if res := v.Scroll(gfx.ScrollEvent{X: 8, Y: 8, DeltaX: 48, Modifiers: gfx.ModifierShift}); res.Handled {
		t.Fatal("Shift+horizontal scroll over mouse tracking was consumed")
	}
	time.Sleep(5 * time.Millisecond)
	if data, _ := os.ReadFile(logPath); string(data) != got {
		t.Fatalf("Shift+horizontal scroll sent mouse bytes: %q, want %q", data, got)
	}

	// Horizontal Pages sends one wheel report per page, bypassing multiplier.
	v.ScrollMultiplier = 2
	rightBefore := strings.Count(got, "\x1b[<67;")
	if res := v.Scroll(gfx.ScrollEvent{X: 8, Y: 8, DeltaX: 100, Pages: 1}); !res.Handled {
		t.Fatal("horizontal page notch was not consumed")
	}
	got = waitScrollLog(t, logPath, func(got string) bool { return strings.Count(got, "\x1b[<67;") >= rightBefore+1 })
	if strings.Count(got, "\x1b[<67;") != rightBefore+1 {
		t.Fatalf("horizontal page notch sent %d right reports, want 1", strings.Count(got, "\x1b[<67;")-rightBefore)
	}
	leftBefore := strings.Count(got, "\x1b[<66;")
	if res := v.Scroll(gfx.ScrollEvent{X: 8, Y: 8, DeltaX: -100, Pages: -1}); !res.Handled {
		t.Fatal("horizontal backward page notch was not consumed")
	}
	got = waitScrollLog(t, logPath, func(got string) bool { return strings.Count(got, "\x1b[<66;") >= leftBefore+1 })
	if strings.Count(got, "\x1b[<66;") != leftBefore+1 {
		t.Fatalf("horizontal page notch sent %d left reports, want 1", strings.Count(got, "\x1b[<66;")-leftBefore)
	}

	// Without mouse tracking a sideways gesture passes through unhandled and
	// does not scroll the terminal vertically.
	s2 := startView(t, "printf 'READY\\r\\n'; cat")
	waitView(t, s2, "plain terminal", func() bool { return strings.Contains(s2.Contents(), "READY") })
	v2 := &View{Session: s2, ScrollMultiplier: 1}
	before := s2.Scrollbar().Offset
	if res := v2.Scroll(gfx.ScrollEvent{X: 8, Y: 8, DeltaX: 48}); res.Handled {
		t.Fatal("untracked horizontal scroll was swallowed")
	}
	if s2.Scrollbar().Offset != before {
		t.Fatal("horizontal scroll moved the terminal's vertical scrollback")
	}
}

func TestAltScreenWheelArrowsAndModeOff(t *testing.T) {
	logPath := filepath.Join(t.TempDir(), "alt.bin")
	s := startView(t, "stty raw -echo 2>/dev/null || true; printf '\\033[?1049h'; printf 'READY\\r\\n'; exec cat > '"+logPath+"'")
	waitView(t, s, "alternate screen", func() bool { return s.AltScreen() && strings.Contains(s.Contents(), "READY") })
	waitScrollLog(t, logPath, func(string) bool { return true })
	v := &View{Session: s, ScrollMultiplier: 1}

	// Mode 1007 is on by default in Ghostty's alternate screen. Arrow keys are
	// sent without the wheel's modifiers, matching the legacy terminal.
	v.Scroll(gfx.ScrollEvent{X: 8, Y: 8, DeltaY: -48, Modifiers: gfx.ModifierShift})
	up := "\x1b[A\x1b[A\x1b[A"
	waitScrollLog(t, logPath, func(got string) bool { return got == up })
	v.Scroll(gfx.ScrollEvent{X: 8, Y: 8, DeltaY: 48})
	both := up + "\x1b[B\x1b[B\x1b[B"
	waitScrollLog(t, logPath, func(got string) bool { return got == both })

	// Application cursor keys make alternate-scroll arrows use ESC O A/B.
	logCursor := filepath.Join(t.TempDir(), "altcursor.bin")
	s3 := startView(t, "stty raw -echo 2>/dev/null || true; printf '\\033[?1049h\\033[?1h'; printf 'READY\\r\\n'; exec cat > '"+logCursor+"'")
	waitView(t, s3, "alternate screen with cursor keys", func() bool { return s3.AltScreen() && strings.Contains(s3.Contents(), "READY") })
	waitScrollLog(t, logCursor, func(string) bool { return true })
	v3 := &View{Session: s3, ScrollMultiplier: 1}
	v3.Scroll(gfx.ScrollEvent{X: 8, Y: 8, DeltaY: -48})
	cursorUp := "\x1bOA\x1bOA\x1bOA"
	waitScrollLog(t, logCursor, func(got string) bool { return got == cursorUp })
	v3.Scroll(gfx.ScrollEvent{X: 8, Y: 8, DeltaY: 48})
	cursorBoth := cursorUp + "\x1bOB\x1bOB\x1bOB"
	waitScrollLog(t, logCursor, func(got string) bool { return got == cursorBoth })

	// With mode 1007 off the alternate screen receives neither arrows nor
	// scrollback movement; a later typed key reaches it alone.
	logOff := filepath.Join(t.TempDir(), "altoff.bin")
	s2 := startView(t, "stty raw -echo 2>/dev/null || true; printf '\\033[?1049h\\033[?1007l'; printf 'READY\\r\\n'; exec cat > '"+logOff+"'")
	waitView(t, s2, "alternate screen without alt scroll", func() bool { return s2.AltScreen() && strings.Contains(s2.Contents(), "READY") })
	waitScrollLog(t, logOff, func(string) bool { return true })
	v2 := &View{Session: s2, ScrollMultiplier: 1}
	v2.Scroll(gfx.ScrollEvent{X: 8, Y: 8, DeltaY: -48})
	v2.Key(gfx.KeyEvent{Key: gfx.KeyUnknown, Text: "x", Typed: "x"})
	waitScrollLog(t, logOff, func(got string) bool { return got == "x" })
}

func TestWheelZoomLocalFont(t *testing.T) {
	s := startView(t, "cat")
	zoomMods := gfx.ModifierControl
	if runtime.GOOS == "darwin" {
		zoomMods = gfx.ModifierMeta
	}
	v := &View{Session: s, FontSize: 16, ScrollMultiplier: 1}
	if res := v.Scroll(gfx.ScrollEvent{DeltaY: -48, Modifiers: zoomMods}); !res.Handled || v.EffectiveFontSize() != 17 {
		t.Fatalf("wheel zoom in = %v (handled %v), want 17", v.EffectiveFontSize(), res.Handled)
	}
	v.Scroll(gfx.ScrollEvent{DeltaY: 48, Modifiers: zoomMods})
	if v.EffectiveFontSize() != 16 {
		t.Fatalf("wheel zoom out = %v, want 16", v.EffectiveFontSize())
	}
	// A precise gesture accumulates 40 DIPs per step, including momentum.
	for range 6 {
		v.Scroll(gfx.ScrollEvent{DeltaY: -15, Precise: true, Modifiers: zoomMods})
	}
	if v.EffectiveFontSize() != 18 {
		t.Fatalf("precise wheel zoom = %v, want 18", v.EffectiveFontSize())
	}
	if !v.ResetFontZoom() || v.EffectiveFontSize() != 16 {
		t.Fatalf("reset zoom = %v, want 16", v.EffectiveFontSize())
	}
	// Viva v0.7.2 native wheel callbacks leave ScrollPhase zero; these
	// synthetic Finger/Momentum events only exercise the View's momentum
	// handoff, not native touchpad momentum.
	v.zoomWheel = 0
	v.Scroll(gfx.ScrollEvent{DeltaY: -40, Precise: true, Modifiers: zoomMods, Phase: gfx.ScrollPhaseFinger})
	v.Scroll(gfx.ScrollEvent{DeltaY: -40, Precise: true, Phase: gfx.ScrollPhaseMomentum})
	if v.EffectiveFontSize() != 18 {
		t.Fatalf("momentum kept zoom = %v, want 18", v.EffectiveFontSize())
	}
}
