//go:build linux || darwin

package termview

import (
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/headless"

	"vivaterm/internal/terminal"
	"vivaterm/internal/terminal/pty"
)

// rawKeyScript makes the PTY raw so the bytes read are exactly what the view
// encoded, prints READY once it is ready, then returns the hex of count bytes.
func rawKeyScript(prefix string, count int) string {
	return fmt.Sprintf("stty raw -echo 2>/dev/null || true; printf '%s'; printf 'READY\\r\\n'; dd bs=1 count=%d 2>/dev/null | od -An -tx1; printf '\\r\\nDONE\\r\\n'", prefix, count)
}

func runRawKeyScript(t *testing.T, prefix string, count int, feed func(*View)) string {
	t.Helper()
	s := startView(t, rawKeyScript(prefix, count))
	waitView(t, s, "READY", func() bool { return strings.Contains(s.Contents(), "READY") })
	v := &View{Session: s}
	feed(v)
	waitView(t, s, "DONE", func() bool { return strings.Contains(s.Contents(), "DONE") })
	return strings.Join(strings.Fields(s.Contents()), "")
}

func TestKeyReleasesDefaultNoReleaseBytesAndIME(t *testing.T) {
	// Shift+a (A), Ctrl+c (0x03) and an IME commit ("你" in UTF-8): five bytes.
	// Modifier presses and every release must add nothing in the default mode.
	got := runRawKeyScript(t, "", 5, func(v *View) {
		input := v.Text(app.TextInputContext{Terminal: true})
		if input == nil || input.KeyReleases != keyReleases(runtime.GOOS, 0) {
			t.Fatalf("default terminal KeyReleases = %v, want %v", input != nil && input.KeyReleases, keyReleases(runtime.GOOS, 0))
		}
		v.Key(gfx.KeyEvent{Key: gfx.KeyShiftLeft, Modifiers: gfx.ModifierShift})
		v.Key(gfx.KeyEvent{Key: gfx.KeyUnknown, Modifiers: gfx.ModifierShift, Text: "a", Typed: "A"})
		v.Key(gfx.KeyEvent{Key: gfx.KeyUnknown, Modifiers: gfx.ModifierShift, Text: "a", Release: true})
		v.Key(gfx.KeyEvent{Key: gfx.KeyShiftLeft, Release: true})
		v.Key(gfx.KeyEvent{Key: gfx.KeyControlLeft, Modifiers: gfx.ModifierControl})
		v.Key(gfx.KeyEvent{Key: gfx.KeyUnknown, Modifiers: gfx.ModifierControl, Text: "c"})
		v.Key(gfx.KeyEvent{Key: gfx.KeyUnknown, Modifiers: gfx.ModifierControl, Text: "c", Release: true})
		v.Key(gfx.KeyEvent{Key: gfx.KeyControlLeft, Release: true})
		if _, err := input.OnEvent(app.TextEvent{Kind: app.TextInsert, Text: "你"}); err != nil {
			t.Fatal(err)
		}
	})
	want := "4103e4bda0"
	if !strings.Contains(got, want) {
		t.Fatalf("PTY bytes = %q, want hex %s", got, want)
	}
}

func TestKeyReleasesFollowKittyKeyboardEventTypes(t *testing.T) {
	t.Run("printable release", func(t *testing.T) {
		// CSI > 2 u asks for event types. The press is text, the release the
		// Kitty release sequence; no default-mode release was fabricated above.
		want := "a" + "\x1b[97;1:3u"
		got := runRawKeyScript(t, "\033[>2u", len(want), func(v *View) {
			v.Key(gfx.KeyEvent{Key: gfx.KeyUnknown, Text: "a", Typed: "a"})
			v.Key(gfx.KeyEvent{Key: gfx.KeyUnknown, Text: "a", Release: true})
		})
		if hexWant := hex.EncodeToString([]byte(want)); !strings.Contains(got, hexWant) {
			t.Fatalf("PTY bytes = %q, want hex %s", got, hexWant)
		}
	})
	t.Run("modifiers and orphan release", func(t *testing.T) {
		// CSI > 11 u asks for event types and all keys as escapes. An orphan
		// release must not reach the encoder; Shift is paired as a key.
		want := "\x1b[57441;2u" + "\x1b[57441;1:3u"
		got := runRawKeyScript(t, "\033[>11u", len(want), func(v *View) {
			v.Key(gfx.KeyEvent{Key: gfx.KeyUnknown, Text: "z", Release: true})
			v.Key(gfx.KeyEvent{Key: gfx.KeyShiftLeft, Modifiers: gfx.ModifierShift})
			v.Key(gfx.KeyEvent{Key: gfx.KeyShiftLeft, Release: true})
		})
		if hexWant := hex.EncodeToString([]byte(want)); !strings.Contains(got, hexWant) {
			t.Fatalf("PTY bytes = %q, want hex %s", got, hexWant)
		}
	})
}

// TestKeyReleasesThroughViva drives the real Viva keyboard path where
// KeyReleases defaults to true (Linux/Windows): printable keys are raw
// presses/releases and input-method text stays on the text event path
// without typing the letter twice. macOS defaults KeyReleases to false so
// printable input goes through Viva's text insertion path there; the Kitty
// flag release path is covered by TestKeyReleasesThroughVivaWithKittyFlags.
func TestKeyReleasesThroughViva(t *testing.T) {
	if runtime.GOOS == "darwin" {
		t.Skip("default macOS keeps KeyReleases off; Kitty release path is tested in TestKeyReleasesThroughVivaWithKittyFlags")
	}
	script := rawKeyScript("", 4) // Shift+a (A) + IME commit ("你")
	s, err := terminal.StartWith(pty.Options{Path: "/bin/sh", Args: []string{"sh", "-c", script}}, terminal.Hooks{}, func() {})
	if errors.Is(err, os.ErrNotExist) && os.Getenv("VIVATERM_GHOSTTY_VT") == "" {
		t.Skip(err)
	}
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	v := &View{Session: s}
	var inv app.Invalidator
	win, err := headless.Open(v.Config(&inv), nil, headless.Options{Scale: 1})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { win.Close() })
	if err := win.Resize(640, 320); err != nil {
		t.Fatal(err)
	}
	if err := win.ClickLabel("Terminal"); err != nil {
		t.Fatal(err)
	}
	waitHeadless(t, s, win, "READY")
	if err := win.KeyDown("shift"); err != nil {
		t.Fatal(err)
	}
	if err := win.KeyDown("A"); err != nil {
		t.Fatal(err)
	}
	if err := win.KeyUp("A"); err != nil {
		t.Fatal(err)
	}
	if err := win.KeyUp("shift"); err != nil {
		t.Fatal(err)
	}
	if err := win.Compose("ni"); err != nil {
		t.Fatal(err)
	}
	if err := win.Type("你"); err != nil {
		t.Fatal(err)
	}
	waitHeadless(t, s, win, "DONE")
	got := strings.Join(strings.Fields(s.Contents()), "")
	if want := "41e4bda0"; !strings.Contains(got, want) {
		t.Fatalf("PTY bytes = %q, want hex %s", got, want)
	}
}

// TestViewTextKeyReleasesUpdatesNextFrameOnDarwin checks the dynamic policy
// against Viva's headless driver: default macOS keeps KeyReleases off, and a
// program switching to Kitty event types turns it on on the next published
// frame. Linux/Windows always request releases, so the test is Darwin-only.
func TestViewTextKeyReleasesUpdatesNextFrameOnDarwin(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("dynamic KeyReleases is macOS-only")
	}
	script := "printf 'READY\\r\\n'; IFS= read -r line; printf '\\033[>2u'; printf 'GO\\r\\n'; cat"
	s, err := terminal.StartWith(pty.Options{Path: "/bin/sh", Args: []string{"sh", "-c", script}}, terminal.Hooks{}, func() {})
	if errors.Is(err, os.ErrNotExist) && os.Getenv("VIVATERM_GHOSTTY_VT") == "" {
		t.Skip(err)
	}
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	v := &View{Session: s}
	var inv app.Invalidator
	win, err := headless.Open(v.Config(&inv), nil, headless.Options{Scale: 1})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(win.Close)
	if err := win.Resize(640, 320); err != nil {
		t.Fatal(err)
	}
	if err := win.ClickLabel("Terminal"); err != nil {
		t.Fatal(err)
	}
	waitHeadless(t, s, win, "READY")
	if win.Driver().HoldsKeys() {
		t.Fatal("default macOS terminal requested KeyReleases")
	}
	if err := s.Text("go\n", false); err != nil {
		t.Fatal(err)
	}
	waitHeadless(t, s, win, "GO")
	if !win.Driver().HoldsKeys() {
		t.Fatal("Kitty event types did not update KeyReleases on the next frame")
	}
}

func TestKittyFlagsUseRawCSIU(t *testing.T) {
	// CSI > 9 u enables disambiguate plus "report all keys as escape codes":
	// a plain printable key must reach Ghostty's encoder and become CSI 97 u,
	// not bypass it as text.
	const want = "\x1b[97u"
	got := runRawKeyScript(t, "\033[>9u", len(want), func(v *View) {
		input := v.Text(app.TextInputContext{Terminal: true})
		if input == nil || !input.KeyReleases {
			t.Fatalf("Kitty flags 9 KeyReleases = %v, want true", input != nil && input.KeyReleases)
		}
		if input.AltSendsEscape != altSendsEscape(runtime.GOOS) {
			t.Fatalf("Kitty flags 9 AltSendsEscape = %v, want %v", input.AltSendsEscape, altSendsEscape(runtime.GOOS))
		}
		if v.Session.KittyKeyboardFlags() == 0 {
			t.Fatal("Kitty flags were not set")
		}
		v.Key(gfx.KeyEvent{Key: gfx.KeyUnknown, Text: "a", Typed: "a"})
	})
	if hexWant := hex.EncodeToString([]byte(want)); !strings.Contains(got, hexWant) {
		t.Fatalf("Kitty flags 9 PTY bytes = %q, want hex %s", got, hexWant)
	}
}

func TestKeyReleasesThroughVivaWithKittyFlags(t *testing.T) {
	// Flags 2 (event types) keep/enable KeyReleases on every platform,
	// including macOS's dynamic switch; the press is text and the release is
	// the Kitty release sequence through Viva.
	want := "a\x1b[97;1:3u"
	script := rawKeyScript("\033[>2u", len(want))
	s, err := terminal.StartWith(pty.Options{Path: "/bin/sh", Args: []string{"sh", "-c", script}}, terminal.Hooks{}, func() {})
	if errors.Is(err, os.ErrNotExist) && os.Getenv("VIVATERM_GHOSTTY_VT") == "" {
		t.Skip(err)
	}
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	v := &View{Session: s}
	var inv app.Invalidator
	win, err := headless.Open(v.Config(&inv), nil, headless.Options{Scale: 1})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(win.Close)
	if err := win.Resize(640, 320); err != nil {
		t.Fatal(err)
	}
	if err := win.ClickLabel("Terminal"); err != nil {
		t.Fatal(err)
	}
	waitHeadless(t, s, win, "READY")
	if !win.Driver().HoldsKeys() {
		t.Fatal("KeyReleases was not enabled after Kitty flags")
	}
	if err := win.KeyDown("a"); err != nil {
		t.Fatal(err)
	}
	if err := win.KeyUp("a"); err != nil {
		t.Fatal(err)
	}
	waitHeadless(t, s, win, "DONE")
	got := strings.Join(strings.Fields(s.Contents()), "")
	if hexWant := hex.EncodeToString([]byte(want)); !strings.Contains(got, hexWant) {
		t.Fatalf("PTY bytes = %q, want hex %s", got, hexWant)
	}
}

func waitHeadless(t *testing.T, s *terminal.Session, win *headless.Session, want string) {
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
