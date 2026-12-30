//go:build linux || darwin

package terminal

import (
	"strings"
	"testing"
	"time"

	"wtgo/internal/terminal/pty"
	"wtgo/internal/terminal/vt"
)

// TestSessionCloseDoesNotWaitForClosedStdio covers P1-4: a program that closes
// its stdio and ignores SIGHUP/TERM must not hold Session.Close for its own
// lifetime, and the exit waiter must still finish.
func TestSessionCloseDoesNotWaitForClosedStdio(t *testing.T) {
	s, err := Start(pty.Options{
		Path: "/bin/sh",
		Args: []string{"sh", "-c", `trap '' HUP TERM; exec 0<&- 1>&- 2>&-; sleep 5`},
	}, func() {})
	if err != nil {
		t.Skipf("shell unavailable: %v", err)
	}
	time.Sleep(250 * time.Millisecond)
	start := time.Now()
	s.Close()
	if d := time.Since(start); d > time.Second {
		t.Fatalf("Close took %v with a process that closed stdio", d)
	}
	deadline := time.Now().Add(time.Second)
	for !s.Ended() && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if !s.Ended() {
		t.Fatal("exit waiter did not finish after Close")
	}
}

// TestSessionExitCodeAfterExit covers that moving the wait out of Close still
// publishes the exit code before Ended becomes true.
func TestSessionExitCodeAfterExit(t *testing.T) {
	s, err := Start(pty.Options{Path: "/bin/sh", Args: []string{"sh", "-c", "exit 7"}}, func() {})
	if err != nil {
		t.Skipf("shell unavailable: %v", err)
	}
	defer s.Close()
	deadline := time.Now().Add(5 * time.Second)
	for !s.Ended() {
		s.Drain()
		if time.Now().After(deadline) {
			t.Fatal("shell did not end")
		}
		time.Sleep(time.Millisecond)
	}
	code, ok := s.ExitCode()
	if !ok || code != 7 {
		t.Fatalf("ExitCode = %d ok=%v, want 7", code, ok)
	}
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
	deadline := time.Now().Add(5 * time.Second)
	for !strings.Contains(s.Contents(), "hello world") {
		s.Drain()
		if time.Now().After(deadline) {
			t.Fatalf("shell output = %q", s.Contents())
		}
		time.Sleep(time.Millisecond)
	}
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
