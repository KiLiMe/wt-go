//go:build linux || darwin

package terminal

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"vivaterm/internal/terminal/pty"
	"vivaterm/internal/terminal/vt"
)

func waitContent(t *testing.T, s *Session, want string) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !strings.Contains(s.Contents(), want) {
		s.Drain()
		if time.Now().After(deadline) {
			t.Fatalf("timeout waiting for %q, screen %q", want, s.Contents())
		}
		time.Sleep(time.Millisecond)
	}
}

func waitEnded(t *testing.T, s *Session, within time.Duration) {
	t.Helper()
	deadline := time.Now().Add(within)
	for !s.Ended() && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if !s.Ended() {
		t.Fatalf("process did not end within %v", within)
	}
}

// TestSessionCloseDoesNotWaitForClosedStdio covers P1-4/P1: a program that
// closes its stdio and ignores SIGHUP/TERM must not hold Close for its own
// lifetime; Close returns immediately, and the process is killed only after
// the grace period.
func TestSessionCloseDoesNotWaitForClosedStdio(t *testing.T) {
	s, err := Start(pty.Options{
		Path: "/bin/sh",
		Args: []string{"sh", "-c", `trap '' HUP TERM; exec 0<&- 1>&- 2>&-; sleep 5`},
	}, func() {})
	if err != nil {
		t.Skipf("shell unavailable: %v", err)
	}
	s.closeGrace = 150 * time.Millisecond
	time.Sleep(250 * time.Millisecond)
	start := time.Now()
	s.Close()
	if d := time.Since(start); d > time.Second {
		t.Fatalf("Close took %v with a process that closed stdio", d)
	}
	// The stubborn process must survive the hangup until the grace timer.
	if s.Ended() {
		t.Fatal("process was killed immediately instead of after the grace period")
	}
	waitEnded(t, s, 1500*time.Millisecond)
	s.Close()
}

// TestSessionCloseGivesHUPGrace covers P1: Close closes the PTY first so a
// program can run its SIGHUP handler; only a process still alive after the
// grace period is killed. The grace timer must not delay Close itself.
func TestSessionCloseGivesHUPGrace(t *testing.T) {
	dir := t.TempDir()
	marker := filepath.Join(dir, "marker")
	s, err := Start(pty.Options{
		Path: "/bin/sh",
		Args: []string{"sh", "-c", `trap 'echo saved > marker; exit 0' HUP; echo ready; while :; do :; done`},
		Dir:  dir,
	}, func() {})
	if err != nil {
		t.Skipf("shell unavailable: %v", err)
	}
	defer s.Close()
	s.closeGrace = time.Second
	waitContent(t, s, "ready")
	start := time.Now()
	s.Close()
	if d := time.Since(start); d > 500*time.Millisecond {
		t.Fatalf("Close held for %v waiting on the hangup grace", d)
	}
	deadline := time.Now().Add(2 * time.Second)
	for {
		if b, err := os.ReadFile(marker); err == nil && strings.TrimSpace(string(b)) == "saved" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("HUP handler did not write marker within grace; screen %q", s.Contents())
		}
		time.Sleep(2 * time.Millisecond)
	}
	waitEnded(t, s, 2*time.Second)
	if code, ok := s.ExitCode(); !ok || code != 0 {
		t.Fatalf("HUP handler exit = %d ok=%v, want 0", code, ok)
	}
	// Close is idempotent.
	s.Close()
}

// TestSessionExitCodeAfterExit covers that moving the wait out of Close still
// publishes the exit code before Ended becomes true, and repeated Close is
// safe (the wait reaped the process, no zombie is left).
func TestSessionExitCodeAfterExit(t *testing.T) {
	s, err := Start(pty.Options{Path: "/bin/sh", Args: []string{"sh", "-c", "exit 3"}}, func() {})
	if err != nil {
		t.Skipf("shell unavailable: %v", err)
	}
	waitEnded(t, s, 5*time.Second)
	code, ok := s.ExitCode()
	if !ok || code != 3 {
		t.Fatalf("ExitCode = %d ok=%v, want 3", code, ok)
	}
	s.Close()
	s.Close()
}

func TestClampPointNearestGridEdge(t *testing.T) {
	s := &Session{cols: 80, rows: 24, cw: 8, ch: 16}
	if x, y := s.clampPoint(-5, -5); x != 0 || y != 0 {
		t.Fatalf("negative padding point = %v,%v, want 0,0", x, y)
	}
	if x, y := s.clampPoint(9999, 9999); x != 80*8-1 || y != 24*16-1 {
		t.Fatalf("past-grid point = %v,%v, want nearest edge", x, y)
	}
}

// A key that encodes nothing and a release sequence must not clear the user's
// selection or scroll the viewport back to the bottom.
func TestSessionKeyEmptyAndReleaseKeepSelectionAndScroll(t *testing.T) {
	script := "printf '\\033[>2u'; i=0; while [ $i -lt 10 ]; do printf 'line %s\\r\\n' \"$i\"; i=$((i+1)); done; cat"
	s, err := Start(pty.Options{Path: "/bin/sh", Args: []string{"sh", "-c", script}, Cols: 80, Rows: 5}, func() {})
	if err != nil {
		t.Skipf("shell unavailable: %v", err)
	}
	defer s.Close()
	waitContent(t, s, "line 9")
	if got := s.SelectAll(); !strings.Contains(got, "line 0") || !strings.Contains(got, "line 9") {
		t.Fatalf("SelectAll = %q", got)
	}
	s.Scroll(-100)
	if sb := s.Scrollbar(); sb.Total <= sb.Len || sb.Offset != 0 {
		t.Fatalf("scroll setup = %+v, want scrollback at top", sb)
	}
	if err := s.Key(vt.KeyEvent{Action: vt.KeyPress, Key: vt.KeyUnidentified}); err != nil {
		t.Fatal(err)
	}
	if s.Selection() == "" || s.Scrollbar().Offset != 0 {
		t.Fatalf("empty key cleared selection or scrolled: selection %q scrollbar %+v", s.Selection(), s.Scrollbar())
	}
	if err := s.Key(vt.KeyEvent{Action: vt.KeyRelease, Key: vt.KeyA, Unshifted: 'a'}); err != nil {
		t.Fatal(err)
	}
	if s.Selection() == "" || s.Scrollbar().Offset != 0 {
		t.Fatalf("release cleared selection or scrolled: selection %q scrollbar %+v", s.Selection(), s.Scrollbar())
	}
}

// A new session turns grapheme clusters on as its mode default, and RIS and
// Reset come back to that default rather than turning it off.
func TestSessionGraphemeDefault(t *testing.T) {
	s, err := Start(pty.Options{Path: "/bin/sh", Args: []string{"sh", "-c", "cat"}}, func() {})
	if err != nil {
		t.Skipf("shell unavailable: %v", err)
	}
	defer s.Close()
	if !s.screen.Mode(vt.ModeGraphemes) {
		t.Fatal("grapheme mode is not on in a new session")
	}
	s.screen.Write([]byte("\x1b[?2027l"))
	if s.screen.Mode(vt.ModeGraphemes) {
		t.Fatal("DEC mode 2027 reset did not turn grapheme mode off")
	}
	s.screen.Write([]byte("\x1bc"))
	if !s.screen.Mode(vt.ModeGraphemes) {
		t.Fatal("RIS did not restore the default grapheme mode")
	}
	s.screen.Write([]byte("\x1b[?2027l"))
	s.screen.Reset()
	if !s.screen.Mode(vt.ModeGraphemes) {
		t.Fatal("Reset did not restore the default grapheme mode")
	}
}

// TestPointerPaddingDoesNotStartSelection covers P2-5: a press in the pane's
// padding is outside the grid and must not start a selection at cell (0,0).
func TestPointerPaddingDoesNotStartSelection(t *testing.T) {
	s, err := Start(pty.Options{
		Path: "/bin/sh",
		Args: []string{"sh", "-c", `printf 'hello world\r\n'; cat`},
	}, func() {})
	if err != nil {
		t.Skipf("shell unavailable: %v", err)
	}
	defer s.Close()
	waitContent(t, s, "hello world")
	if err := s.Pointer(vt.MousePress, vt.ButtonLeft, 0, -4, -4); err != nil {
		t.Fatal(err)
	}
	if err := s.Pointer(vt.MouseMotion, vt.ButtonNone, 0, 40, 8); err != nil {
		t.Fatal(err)
	}
	if err := s.Pointer(vt.MouseRelease, vt.ButtonLeft, 0, 40, 8); err != nil {
		t.Fatal(err)
	}
	if got := s.Selection(); got != "" {
		t.Fatalf("padding press selected %q, want empty", got)
	}
}

// TestSessionResizeReportsDevicePixels covers that Resize gives Ghostty the
// device-pixel cell size: the window size report (CSI 14 t) must return
// cols*cw by rows*ch in device pixels, which is also what the PTY gets.
func TestSessionResizeReportsDevicePixels(t *testing.T) {
	dir := t.TempDir()
	script := filepath.Join(dir, "size.sh")
	body := "#!/bin/sh\nprintf 'READY\\n'\nread _\nstty raw -echo 2>/dev/null || true\nprintf '\\033[14t'\ndd bs=1 count=12 2>/dev/null | od -An -tx1\ncat\n"
	if err := os.WriteFile(script, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
	s, err := Start(pty.Options{Path: "/bin/sh", Args: []string{"sh", script}}, func() {})
	if err != nil {
		t.Skipf("shell unavailable: %v", err)
	}
	defer s.Close()
	waitContent(t, s, "READY")
	if err := s.Resize(10, 5, 15, 44); err != nil {
		t.Fatal(err)
	}
	if err := s.Text("\n", false); err != nil {
		t.Fatal(err)
	}
	// CSI 4;height;width t: 5*44=220, 10*15=150.
	waitContent(t, s, "1b 5b 34 3b 32 32 30 3b 31 35 30 74")
}
